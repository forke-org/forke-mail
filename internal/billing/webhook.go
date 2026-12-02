// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"forkemail/internal/httpx"
	"forkemail/internal/plans"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Webhook struct {
	Pool          *pgxpool.Pool
	WebhookSecret string
}

type webhookEnvelope struct {
	Event   string `json:"event"`
	Payload struct {
		Subscription struct {
			Entity Subscription `json:"entity"`
		} `json:"subscription"`
		Payment struct {
			Entity struct {
				ID          string `json:"id"`
				Amount      int    `json:"amount"`
				Currency    string `json:"currency"`
				InvoiceID   string `json:"invoice_id"`
				Description string `json:"description"`
			} `json:"entity"`
		} `json:"payment"`
	} `json:"payload"`
}

func (wh *Webhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if wh.WebhookSecret == "" {
		httpx.Error(w, http.StatusServiceUnavailable, "webhook_not_configured")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body")
		return
	}
	sig := r.Header.Get("X-Razorpay-Signature")
	if !VerifyWebhookSignature(raw, sig, wh.WebhookSecret) {
		httpx.Error(w, http.StatusUnauthorized, "invalid_signature")
		return
	}

	var env webhookEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json")
		return
	}
	eventID := strings.TrimSpace(r.Header.Get("X-Razorpay-Event-Id"))
	if eventID == "" {
		sum := sha256.Sum256(raw)
		eventID = "sha256:" + hex.EncodeToString(sum[:])
	}

	duplicate := false
	err = pgx.BeginFunc(r.Context(), wh.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			INSERT INTO razorpay_webhook_events (event_id, event_type, payload)
			VALUES ($1, $2, $3::jsonb) ON CONFLICT (event_id) DO NOTHING`,
			eventID, env.Event, string(raw))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			duplicate = true
			return nil
		}
		return wh.handleEvent(r.Context(), tx, env)
	})
	if err != nil {
		slog.Error("razorpay webhook failed", "event", env.Event, "event_id", eventID, "err", err)
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "duplicate": duplicate})
}

func (wh *Webhook) handleEvent(ctx context.Context, tx pgx.Tx, env webhookEnvelope) error {
	sub := env.Payload.Subscription.Entity
	payID := env.Payload.Payment.Entity.ID

	switch env.Event {
	case "subscription.authenticated", "subscription.activated":
		if sub.Notes["workspace_id"] != "" {
			_, err := applySubscription(ctx, tx, sub, payID, env.Event == "subscription.activated" && payID != "")
			return err
		}
		if sub.ID != "" {
			_, err := tx.Exec(ctx, `UPDATE workspaces SET subscription_status = 'active' WHERE razorpay_subscription_id = $1`, sub.ID)
			return err
		}
	case "subscription.charged":
		if sub.Notes["workspace_id"] != "" {
			_, err := applySubscription(ctx, tx, sub, payID, payID != "")
			return err
		}
		if sub.ID != "" {
			var periodStart, periodEnd *time.Time
			if sub.CurrentStart > 0 {
				t := time.Unix(sub.CurrentStart, 0).UTC()
				periodStart = &t
			}
			if sub.CurrentEnd > 0 {
				t := time.Unix(sub.CurrentEnd, 0).UTC()
				periodEnd = &t
			}
			_, err := tx.Exec(ctx, `
				UPDATE workspaces SET subscription_status = 'active', cancel_at_period_end = false,
					current_period_start = COALESCE($2, current_period_start),
					current_period_end = COALESCE($3, current_period_end)
				WHERE razorpay_subscription_id = $1`, sub.ID, periodStart, periodEnd)
			return err
		}
	case "subscription.pending":
		if sub.ID != "" {
			_, err := tx.Exec(ctx, `UPDATE workspaces SET subscription_status = 'pending' WHERE razorpay_subscription_id = $1`, sub.ID)
			return err
		}
	case "subscription.halted":
		if sub.ID != "" {
			var ws, plan string
			err := tx.QueryRow(ctx, `
				WITH prev AS (SELECT id, plan FROM workspaces WHERE razorpay_subscription_id = $1 FOR UPDATE)
				UPDATE workspaces w SET plan = 'free', daily_limit = 100, rate_limit_per_sec = 5,
					subscription_status = 'halted', cancel_at_period_end = false, dedicated_ip = false
				FROM prev WHERE w.id = prev.id RETURNING w.id, prev.plan`, sub.ID).Scan(&ws, &plan)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if ws != "" {
				if err := Enqueue(ctx, tx, ws, NoticeSubscriptionHalted, "halt:"+sub.ID, map[string]string{"plan_name": plans.For(plan).Name}); err != nil {
					return err
				}
			}
			_, err = tx.Exec(ctx, `
				UPDATE workspaces SET dedicated_ip = false, razorpay_ip_subscription_id = NULL
				WHERE razorpay_ip_subscription_id = $1`, sub.ID)
			return err
		}
	case "subscription.cancelled", "subscription.completed":
		if sub.ID != "" {
			var periodEnded bool
			if sub.CurrentEnd > 0 {
				periodEnded = time.Unix(sub.CurrentEnd, 0).UTC().Before(time.Now().UTC())
			} else {
				periodEnded = true
			}
			if periodEnded {
				var ws, plan string
				err := tx.QueryRow(ctx, `
					WITH prev AS (SELECT id, plan FROM workspaces WHERE razorpay_subscription_id = $1 FOR UPDATE)
					UPDATE workspaces w SET plan = 'free', daily_limit = 100, rate_limit_per_sec = 5,
						subscription_status = $2, cancel_at_period_end = false, dedicated_ip = false, razorpay_subscription_id = NULL
					FROM prev WHERE w.id = prev.id RETURNING w.id, prev.plan`, sub.ID, strings.TrimPrefix(env.Event, "subscription.")).Scan(&ws, &plan)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if ws != "" {
					if err := Enqueue(ctx, tx, ws, NoticeSubscriptionEnded, "end:"+sub.ID, map[string]string{"plan_name": plans.For(plan).Name}); err != nil {
						return err
					}
				}
			} else {
				var ws, plan string
				var periodEnd *time.Time
				err := tx.QueryRow(ctx, `
					UPDATE workspaces SET subscription_status = $2, cancel_at_period_end = true
					WHERE razorpay_subscription_id = $1 RETURNING id, plan, current_period_end`, sub.ID, strings.TrimPrefix(env.Event, "subscription.")).Scan(&ws, &plan, &periodEnd)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if ws != "" {
					if err := Enqueue(ctx, tx, ws, NoticeCancellationScheduled, "cancel:"+sub.ID, map[string]string{
						"plan_name": plans.For(plan).Name, "period_end": FormatDate(periodEnd),
					}); err != nil {
						return err
					}
				}
			}
			_, err := tx.Exec(ctx, `
				UPDATE workspaces SET dedicated_ip = false, razorpay_ip_subscription_id = NULL
				WHERE razorpay_ip_subscription_id = $1`, sub.ID)
			return err
		}
	case "payment.failed":
		if sub.ID != "" && payID != "" {
			var ws, plan, currency string
			err := tx.QueryRow(ctx, `SELECT id, plan, billing_currency FROM workspaces WHERE razorpay_subscription_id = $1`, sub.ID).Scan(&ws, &plan, &currency)
			if err == nil {
				if currency != plans.CurrencyINR && currency != plans.CurrencyUSD {
					currency = plans.CurrencyUSD
				}
				if err := insertInvoice(ctx, tx, ws, "subscription", plan, currency, 0, 0, env.Payload.Payment.Entity.Amount, 0, "", nil, nil, payID, "failed"); err != nil {
					return err
				}
				return Enqueue(ctx, tx, ws, NoticePaymentFailed, "fail:"+payID, map[string]string{
					"plan_name": plans.For(plan).Name, "amount": FormatMoney(currency, env.Payload.Payment.Entity.Amount),
				})
			}
		}
	}
	return nil
}
