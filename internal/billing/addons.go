// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/httpx"
	"forkemail/internal/plans"
	"forkemail/internal/workspaces"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type paymentLink struct {
	ID         string `json:"id"`
	URL        string `json:"short_url"`
	Status     string `json:"status"`
	Currency   string `json:"currency"`
	Amount     int    `json:"amount"`
	AmountPaid int    `json:"amount_paid"`
	Payments   []struct {
		ID     string `json:"payment_id"`
		Status string `json:"status"`
		Amount int    `json:"amount"`
	} `json:"payments"`
}

type paymentLinks interface {
	CreatePaymentLink(context.Context, int, string, string, string, time.Time) (paymentLink, error)
	FetchPaymentLink(context.Context, string) (paymentLink, error)
}

func (c *RazorpayClient) CreatePaymentLink(ctx context.Context, amount int, currency, description, callback string, expires time.Time) (paymentLink, error) {
	var link paymentLink
	err := c.do(ctx, http.MethodPost, "/payment_links", map[string]any{
		"amount": amount, "currency": currency, "description": description,
		"expire_by": expires.Unix(), "callback_url": callback, "callback_method": "get",
		"accept_partial": false, "reminder_enable": false,
	}, &link)
	if err == nil {
		u, parseErr := url.Parse(link.URL)
		if parseErr != nil || u.Scheme != "https" || u.Hostname() == "" || link.ID == "" || link.Amount != amount || link.Currency != currency {
			err = errors.New("invalid Razorpay payment link")
		}
	}
	return link, err
}

func (c *RazorpayClient) FetchPaymentLink(ctx context.Context, id string) (paymentLink, error) {
	var link paymentLink
	err := c.do(ctx, http.MethodGet, "/payment_links/"+url.PathEscape(id), nil, &link)
	return link, err
}

func addonMonth(now time.Time) (time.Time, time.Time) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

func (h *Handler) BuyEmails(w http.ResponseWriter, r *http.Request) {
	who := auth.FromContext(r.Context())
	if who.UserID == "" || !canManageBilling(who) {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	client, ok := h.Client.(paymentLinks)
	if !ok || h.BaseURL == "" {
		httpx.Error(w, http.StatusServiceUnavailable, "billing_not_configured")
		return
	}
	var body struct {
		Blocks int `json:"blocks"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	var checkout string
	var issue string
	err := pgx.BeginFunc(r.Context(), h.Pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		var plan, currency, status string
		var subID, trialEnd bool
		var periodEnd *time.Time
		if err := tx.QueryRow(ctx, `
            SELECT plan, billing_currency, subscription_status, razorpay_subscription_id IS NOT NULL,
                trial_ends_at IS NOT NULL, current_period_end
            FROM workspaces WHERE id = $1 FOR UPDATE
        `, who.WorkspaceID).Scan(&plan, &currency, &status, &subID, &trialEnd, &periodEnd); err != nil {
			return err
		}
		spec := plans.For(plan)
		if spec.MaxAddonEmails() == 0 || !subID || trialEnd || status != "active" || periodEnd == nil {
			issue = "email_addon_requires_subscription"
			return nil
		}
		now := time.Now()
		start, end := addonMonth(now)
		expires := minTime(end, minTime(*periodEnd, now.Add(30*time.Minute))).Truncate(time.Second)
		if expires.Sub(now) < 5*time.Minute {
			issue = "email_addon_period_ending"
			return nil
		}
		var pending bool
		err := tx.QueryRow(ctx, `
            SELECT checkout_url FROM billing_email_addons
            WHERE workspace_id = $1 AND month_start = $2::date AND status = 'pending'
            ORDER BY expires_at DESC LIMIT 1
        `, who.WorkspaceID, start.Format(time.DateOnly)).Scan(&pending)
		if err == nil {
			issue = "email_addon_payment_pending"
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		purchased, err := workspaces.PurchasedEmails(ctx, tx, who.WorkspaceID)
		if err != nil {
			return err
		}
		if body.Blocks < 1 || body.Blocks > (spec.MaxAddonEmails()-purchased)/1000 {
			issue = "email_addon_limit"
			return nil
		}
		emails := body.Blocks * 1000
		_, base, gst, total := plans.OverageCharge(plan, currency, emails)
		link, err := client.CreatePaymentLink(ctx, total, currency, fmt.Sprintf("Forke Mail: %s extra emails for %s (UTC)", groupThousands(emails), start.Format("January 2006")), h.BaseURL+"/billing/", expires)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
            INSERT INTO billing_email_addons (workspace_id, link_id, checkout_url, plan, month_start, expires_at, emails, currency, base_amount, gst_amount, total_amount)
            VALUES ($1,$2,$3,$4,$5::date,$6,$7,$8,$9,$10,$11)
        `, who.WorkspaceID, link.ID, link.URL, plan, start.Format(time.DateOnly), expires, emails, currency, base, gst, total)
		checkout = link.URL
		return err
	})
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if issue != "" {
		httpx.Error(w, http.StatusConflict, issue)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"checkout_url": checkout})
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func reconcileEmailAddons(ctx context.Context, pool *pgxpool.Pool, client paymentLinks, workspaceID string) error {
	rows, err := pool.Query(ctx, `
        SELECT link_id FROM billing_email_addons
        WHERE status = 'pending' AND ($1 = '' OR workspace_id::text = $1)
        ORDER BY expires_at DESC LIMIT 100
    `, workspaceID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		link, err := client.FetchPaymentLink(ctx, id)
		if err == nil && link.ID == id {
			err = settleEmailAddon(ctx, pool, link)
		}
		if err != nil {
			slog.Warn("reconcile email add-on", "link_id", id, "error", err)
		}
	}
	return nil
}

func settleEmailAddon(ctx context.Context, pool *pgxpool.Pool, link paymentLink) error {
	if link.Status == "expired" || link.Status == "cancelled" {
		_, err := pool.Exec(ctx, "UPDATE billing_email_addons SET status = 'closed' WHERE link_id = $1 AND status = 'pending'", link.ID)
		return err
	}
	if link.Status != "paid" {
		return nil
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var ws, plan, currency string
		var start time.Time
		var emails, base, gst, total int
		err := tx.QueryRow(ctx, `
            SELECT workspace_id, plan, currency, month_start, emails, base_amount, gst_amount, total_amount
            FROM billing_email_addons WHERE link_id = $1 AND status = 'pending' FOR UPDATE
        `, link.ID).Scan(&ws, &plan, &currency, &start, &emails, &base, &gst, &total)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if total != link.Amount || total != link.AmountPaid || currency != link.Currency {
			return errors.New("Razorpay add-on payment differs from purchase")
		}
		var paymentID string
		for _, payment := range link.Payments {
			if payment.Status == "captured" && payment.Amount == total {
				paymentID = payment.ID
				break
			}
		}
		if paymentID == "" {
			return errors.New("captured add-on payment is missing")
		}
		end := start.AddDate(0, 1, 0)
		if err := insertInvoice(ctx, tx, ws, "overage", plan, currency, base, gst, total, emails, "", &start, &end, paymentID, "paid"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE billing_email_addons SET status = 'paid' WHERE link_id = $1", link.ID)
		return err
	})
}
