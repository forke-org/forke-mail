// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"log/slog"
	"time"

	"forkemail/internal/plans"
	"forkemail/internal/workspaces"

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
	payments := time.NewTicker(time.Minute)
	defer payments.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.Tick(ctx)
		case <-payments.C:
			r.reconcileAddons(ctx)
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

	if err := r.NotifyUsage(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
		slog.Error("billing usage notices", "err", err)
	}
}

func (r Runner) reconcileAddons(ctx context.Context) {
	if client, ok := r.Client.(paymentLinks); ok {
		if err := reconcileEmailAddons(ctx, r.Pool, client, ""); err != nil && ctx.Err() == nil {
			slog.Error("billing email add-ons", "err", err)
		}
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
		SELECT w.id, w.plan, COALESCE(SUM(u.sent_count), 0)::int
		FROM workspaces w JOIN usage_daily u ON u.workspace_id = w.id
		WHERE NOT w.platform AND w.plan IN ('free', 'starter', 'pro', 'scale') AND u.date >= $1::date
		GROUP BY w.id, w.plan`, monthStart.Format("2006-01-02"))
	if err != nil {
		return err
	}
	type usageRow struct {
		ID, Plan string
		Sent     int
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[usageRow])
	if err != nil {
		return err
	}
	for _, u := range list {
		spec := plans.For(u.Plan)
		ceiling, err := workspaces.MonthlyAllowance(ctx, r.Pool, u.ID, spec)
		if err != nil {
			return err
		}
		if ceiling <= 0 || u.Sent < ceiling {
			continue
		}
		data := map[string]string{
			"plan_name": spec.Name, "used": groupThousands(u.Sent), "included": groupThousands(spec.MonthlyEmails),
			"ceiling": groupThousands(ceiling), "reset_date": FormatDate(&nextMonth),
		}
		if err := Enqueue(ctx, r.Pool, u.ID, NoticeUsageLimit, "usage-limit:"+u.ID+":"+period, data); err != nil {
			return err
		}
	}
	return nil
}
