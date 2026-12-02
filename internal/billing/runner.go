// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"forkemail/internal/plans"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Runner struct {
	Pool   *pgxpool.Pool
	Client Client
}

func (r Runner) Run(ctx context.Context) {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	r.Tick(ctx)

	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.Tick(ctx)
		}
	}
}

func (r Runner) Tick(ctx context.Context) {
	if err := r.ExpireTrials(ctx); err != nil && ctx.Err() == nil {
		slog.Error("billing expire trials", "err", err)
	}
	if err := r.ExpireCancelledPeriods(ctx); err != nil && ctx.Err() == nil {
		slog.Error("billing expire cancelled periods", "err", err)
	}
	if err := r.BillPreviousMonthOverages(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
		slog.Error("billing overages", "err", err)
	}
	if err := r.NotifyUsage(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
		slog.Error("billing usage notices", "err", err)
	}
}

func (r Runner) ExpireTrials(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, trial_ends_at FROM workspaces
			WHERE plan = 'pro' AND razorpay_subscription_id IS NULL AND NOT platform
				AND trial_ends_at > now() AND trial_ends_at <= now() + interval '3 days'`)
		if err != nil {
			return err
		}
		ending, err := pgx.CollectRows(rows, pgx.RowToStructByPos[trialRow])
		if err != nil {
			return err
		}
		for _, t := range ending {
			if err := Enqueue(ctx, tx, t.ID, NoticeTrialEnding, "trial-ending:"+t.ID+":"+FormatDate(&t.EndsAt), map[string]string{
				"trial_end": FormatDate(&t.EndsAt), "plan_name": plans.For(plans.PlanPro).Name,
			}); err != nil {
				return err
			}
		}
		rows, err = tx.Query(ctx, `
			UPDATE workspaces
			SET plan = 'free', daily_limit = 100, rate_limit_per_sec = 5, trial_ends_at = NULL
			WHERE plan = 'pro' AND trial_ends_at IS NOT NULL AND trial_ends_at <= now() AND razorpay_subscription_id IS NULL
			RETURNING id, now()`)
		if err != nil {
			return err
		}
		ended, err := pgx.CollectRows(rows, pgx.RowToStructByPos[trialRow])
		if err != nil {
			return err
		}
		for _, t := range ended {
			if err := Enqueue(ctx, tx, t.ID, NoticeTrialEnded, "trial-ended:"+t.ID+":"+FormatDate(&t.EndsAt), map[string]string{
				"plan_name": plans.For(plans.PlanPro).Name,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

type trialRow struct {
	ID     string
	EndsAt time.Time
}

func (r Runner) ExpireCancelledPeriods(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH prev AS (
				SELECT id, plan, current_period_end FROM workspaces
				WHERE cancel_at_period_end AND current_period_end IS NOT NULL AND current_period_end <= now()
				FOR UPDATE
			)
			UPDATE workspaces w
			SET plan = 'free', daily_limit = 100, rate_limit_per_sec = 5,
				cancel_at_period_end = false, dedicated_ip = false,
				razorpay_subscription_id = NULL, razorpay_ip_subscription_id = NULL,
				subscription_status = 'cancelled'
			FROM prev WHERE w.id = prev.id
			RETURNING w.id, prev.plan, prev.current_period_end`)
		if err != nil {
			return err
		}
		type endedRow struct {
			ID, Plan string
			End      time.Time
		}
		ended, err := pgx.CollectRows(rows, pgx.RowToStructByPos[endedRow])
		if err != nil {
			return err
		}
		for _, e := range ended {
			if err := Enqueue(ctx, tx, e.ID, NoticeSubscriptionEnded, "end:"+e.ID+":"+FormatDate(&e.End), map[string]string{
				"plan_name": plans.For(e.Plan).Name,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Runner) NotifyUsage(ctx context.Context, now time.Time) error {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	nextMonth := monthStart.AddDate(0, 1, 0)
	period := monthStart.Format("2006-01")
	rows, err := r.Pool.Query(ctx, `
		SELECT w.id, w.plan, w.billing_currency, COALESCE(SUM(u.sent_count), 0)::int
		FROM workspaces w JOIN usage_daily u ON u.workspace_id = w.id
		WHERE NOT w.platform AND w.plan IN ('free', 'starter', 'pro', 'scale') AND u.date >= $1::date
		GROUP BY w.id, w.plan, w.billing_currency`, monthStart.Format("2006-01-02"))
	if err != nil {
		return err
	}
	type usageRow struct {
		ID, Plan, Currency string
		Sent               int
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[usageRow])
	if err != nil {
		return err
	}
	for _, u := range list {
		spec := plans.For(u.Plan)
		ceiling := spec.MonthlyCeiling()
		if ceiling <= 0 {
			continue
		}
		data := map[string]string{
			"plan_name": spec.Name, "used": groupThousands(u.Sent), "included": groupThousands(spec.MonthlyEmails),
			"ceiling": groupThousands(ceiling), "reset_date": FormatDate(&nextMonth),
		}
		switch {
		case u.Sent >= ceiling:
			err = Enqueue(ctx, r.Pool, u.ID, NoticeUsageLimit, "usage-limit:"+u.ID+":"+period, data)
		case spec.OverageAllowed && u.Sent >= spec.MonthlyEmails:
			_, _, _, per1k := plans.OverageCharge(u.Plan, u.Currency, 1000)
			data["overage_rate"] = FormatMoney(u.Currency, per1k) + " per 1,000"
			err = Enqueue(ctx, r.Pool, u.ID, NoticeUsageExtra, "usage-extra:"+u.ID+":"+period, data)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r Runner) BillPreviousMonthOverages(ctx context.Context, now time.Time) error {
	thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	prevMonthStart := thisMonthStart.AddDate(0, -1, 0)
	periodKey := prevMonthStart.Format("2006-01")

	rows, err := r.Pool.Query(ctx, `
		SELECT w.id, w.plan, w.billing_currency, w.razorpay_subscription_id, COALESCE(SUM(u.sent_count), 0)::int
		FROM workspaces w
		JOIN usage_daily u ON u.workspace_id = w.id
		WHERE w.plan IN ('starter', 'pro', 'scale')
			AND NOT w.platform
			AND u.date >= $1::date AND u.date < $2::date
			AND NOT EXISTS (
				SELECT 1 FROM billing_invoices i
				WHERE i.workspace_id = w.id AND i.kind = 'overage' AND i.period_key = $3
			)
		GROUP BY w.id, w.plan, w.billing_currency, w.razorpay_subscription_id`,
		prevMonthStart.Format("2006-01-02"), thisMonthStart.Format("2006-01-02"), periodKey)
	if err != nil {
		return err
	}
	type candidate struct {
		ws, plan, currency string
		subID              *string
		sent               int
	}
	var list []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.ws, &c.plan, &c.currency, &c.subID, &c.sent); err != nil {
			rows.Close()
			return err
		}
		list = append(list, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, c := range list {
		spec := plans.For(c.plan)
		if !spec.OverageAllowed || spec.MonthlyEmails <= 0 || c.sent <= spec.MonthlyEmails {
			continue
		}
		extra := c.sent - spec.MonthlyEmails
		units, base, gst, total := plans.OverageCharge(c.plan, c.currency, extra)
		if total <= 0 {
			continue
		}
		err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
			var locked bool
			if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext('forke-mail-overage:' || $1 || ':' || $2))`, c.ws, periodKey).Scan(&locked); err != nil || !locked {
				return err
			}
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM billing_invoices WHERE workspace_id = $1 AND kind = 'overage' AND period_key = $2)`, c.ws, periodKey).Scan(&exists); err != nil || exists {
				return err
			}
			addonID := ""
			status := "pending"
			if c.subID != nil && *c.subID != "" && r.Client != nil {
				desc := fmt.Sprintf("Extra emails (%d emails / %d x 1,000) for %s", extra, units, periodKey)
				id, addonErr := r.Client.CreateAddon(ctx, *c.subID, "Forke Mail extra emails ("+periodKey+")", total, c.currency, desc)
				if addonErr != nil {
					slog.Warn("razorpay overage addon failed", "workspace_id", c.ws, "period", periodKey, "err", addonErr)
				} else {
					addonID = id
					status = "paid"
				}
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO billing_invoices (workspace_id, kind, plan, currency, base_amount_minor, gst_amount_minor, total_amount_minor, extra_emails, period_key, period_start, period_end, razorpay_addon_id, status)
				VALUES ($1, 'overage', $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12)
				ON CONFLICT DO NOTHING`,
				c.ws, c.plan, c.currency, base, gst, total, extra, periodKey, prevMonthStart, thisMonthStart, addonID, status)
			return err
		})
		if err != nil {
			slog.Error("record overage invoice", "workspace_id", c.ws, "period", periodKey, "err", err)
		}
	}
	return nil
}
