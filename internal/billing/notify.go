// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/plans"
	"forkemail/internal/transactional"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	NoticeSubscriptionStarted   = "subscription_started"
	NoticePaymentReceipt        = "payment_receipt"
	NoticePaymentFailed         = "payment_failed"
	NoticeSubscriptionHalted    = "subscription_halted"
	NoticeCancellationScheduled = "cancellation_scheduled"
	NoticeSubscriptionEnded     = "subscription_ended"
	NoticeTrialEnding           = "trial_ending"
	NoticeTrialEnded            = "trial_ended"
	NoticeUsageExtra            = "usage_extra"
	NoticeUsageLimit            = "usage_limit"
	NoticeDedicatedIPActive     = "dedicated_ip_active"
)

const maxNoticeAttempts = 5

func TemplateFor(kind string) string {
	return "billing-" + strings.ReplaceAll(kind, "_", "-")
}

type dbExec interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func Enqueue(ctx context.Context, db dbExec, workspaceID, kind, dedupeKey string, data map[string]string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO billing_notifications (workspace_id, kind, dedupe_key, data)
		VALUES ($1, $2, $3, $4) ON CONFLICT (dedupe_key) DO NOTHING`,
		workspaceID, kind, dedupeKey, data)
	return err
}

type Mailer interface {
	Accept(ctx context.Context, who auth.Identity, key string, req transactional.Submission) (transactional.Acceptance, error)
}

type Notifier struct {
	Pool        *pgxpool.Pool
	Mail        Mailer
	WorkspaceID string
	From        string
	AppURL      string
}

type notice struct {
	ID          int64
	WorkspaceID string
	Kind        string
	Data        map[string]string
	Workspace   string
	Attempts    int
}

func (n *Notifier) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := n.Once(ctx); err != nil && ctx.Err() == nil {
			slog.Error("billing notifications", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (n *Notifier) Once(ctx context.Context) (int, error) {
	if n.Mail == nil || n.WorkspaceID == "" || n.From == "" {
		return 0, nil
	}
	tx, err := n.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT b.id, b.workspace_id, b.kind, b.data, w.name, b.attempts
		FROM billing_notifications b JOIN workspaces w ON w.id = b.workspace_id
		WHERE b.sent_at IS NULL AND b.attempts < $1
		ORDER BY b.id LIMIT 20 FOR UPDATE OF b SKIP LOCKED`, maxNoticeAttempts)
	if err != nil {
		return 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (notice, error) {
		var x notice
		err := r.Scan(&x.ID, &x.WorkspaceID, &x.Kind, &x.Data, &x.Workspace, &x.Attempts)
		return x, err
	})
	if err != nil || len(list) == 0 {
		return 0, err
	}
	for _, x := range list {
		if sendErr := n.deliver(ctx, tx, x); sendErr != nil {
			slog.Warn("billing notification", "id", x.ID, "workspace_id", x.WorkspaceID, "kind", x.Kind, "err", sendErr)
			if _, err := tx.Exec(ctx, `UPDATE billing_notifications SET attempts = attempts + 1, last_error = $2 WHERE id = $1`, x.ID, sendErr.Error()); err != nil {
				return 0, err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE billing_notifications SET sent_at = now(), attempts = attempts + 1, last_error = NULL WHERE id = $1`, x.ID); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit(ctx)
}

type recipient struct {
	Name, Email string
}

func (n *Notifier) deliver(ctx context.Context, tx pgx.Tx, x notice) error {
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(NULLIF(u.name, ''), split_part(u.email, '@', 1)), u.email
		FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = $1 AND m.role = 'super_admin'
		ORDER BY m.created_at LIMIT 10`, x.WorkspaceID)
	if err != nil {
		return err
	}
	people, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (recipient, error) {
		var p recipient
		err := r.Scan(&p.Name, &p.Email)
		return p, err
	})
	if err != nil {
		return err
	}
	if len(people) == 0 {
		return nil
	}
	for _, p := range people {
		data := map[string]string{
			"name":        firstName(p.Name),
			"project":     x.Workspace,
			"billing_url": strings.TrimRight(n.AppURL, "/") + "/settings/?tab=billing",
			"pricing_url": strings.TrimRight(n.AppURL, "/") + "/pricing/",
		}
		for k, v := range x.Data {
			data[k] = v
		}
		_, err := n.Mail.Accept(ctx, auth.Identity{WorkspaceID: n.WorkspaceID}, fmt.Sprintf("billing-%d-%s", x.ID, p.Email), transactional.Submission{
			To: p.Email, FromName: "Forke Mail", FromAddress: n.From, Template: TemplateFor(x.Kind), Data: data,
			Tags: map[string]string{"category": "billing"},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func firstName(full string) string {
	full = strings.TrimSpace(full)
	if i := strings.IndexByte(full, ' '); i > 0 {
		return full[:i]
	}
	return full
}

func FormatMoney(currency string, minor int) string {
	symbol := "$"
	if currency == plans.CurrencyINR {
		symbol = "₹"
	}
	whole := minor / 100
	frac := minor % 100
	if frac < 0 {
		frac = -frac
	}
	return fmt.Sprintf("%s%s.%02d", symbol, groupThousands(whole), frac)
}

func groupThousands(v int) string {
	s := strconv.Itoa(v)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
	}
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func FormatDate(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2 Jan 2006")
}

func amountLabel(currency string, total, gst int) string {
	if currency == plans.CurrencyINR && gst > 0 {
		return FormatMoney(currency, total) + " (incl. " + FormatMoney(currency, gst) + " GST)"
	}
	return FormatMoney(currency, total)
}

func cycleLabel(cycle string) string {
	if cycle == plans.CycleYearly {
		return "Yearly"
	}
	return "Monthly"
}
