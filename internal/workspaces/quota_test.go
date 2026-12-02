// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package workspaces

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"forkemail/internal/db/dbtest"
)

func TestTrialQuotaNeverExceededUnderConcurrency(t *testing.T) {
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "trial", 25)
	var granted, exhausted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := Reserve(context.Background(), pool, ws)
			switch {
			case err == nil:
				granted.Add(1)
			case errors.Is(err, ErrTrialQuotaExhausted):
				exhausted.Add(1)
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if granted.Load() != 25 || exhausted.Load() != 75 {
		t.Fatalf("granted %d, exhausted %d", granted.Load(), exhausted.Load())
	}
	if got := dbtest.QueryString(t, pool, `SELECT trial_sent_count::text FROM workspaces WHERE id = $1`, ws); got != "25" {
		t.Fatalf("trial_sent_count = %s", got)
	}
}

func TestReleaseReturnsQuota(t *testing.T) {
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "trial", 1)
	res, err := Reserve(context.Background(), pool, ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Reserve(context.Background(), pool, ws); !errors.Is(err, ErrTrialQuotaExhausted) {
		t.Fatalf("got %v, want exhausted", err)
	}
	if err := Release(context.Background(), pool, res); err != nil {
		t.Fatal(err)
	}
	if _, err := Reserve(context.Background(), pool, ws); err != nil {
		t.Fatalf("reserve after release: %v", err)
	}
}

func TestPaidDailyLimit(t *testing.T) {
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "paid", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET daily_limit = 2 WHERE id = $1`, ws)
	for i := 0; i < 2; i++ {
		if _, err := Reserve(context.Background(), pool, ws); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Reserve(context.Background(), pool, ws); !errors.Is(err, ErrDailyLimitReached) {
		t.Fatalf("got %v, want daily limit", err)
	}
}

func TestFreePlanDailyAndMonthlyLimits(t *testing.T) {
	pool := dbtest.Pool(t)
	// Test daily cap (100/day) on Free plan.
	wsDaily := dbtest.Workspace(t, pool, "free", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET daily_limit = 0 WHERE id = $1`, wsDaily)
	dbtest.Exec(t, pool, `
		INSERT INTO usage_daily (workspace_id, date, sent_count)
		VALUES ($1, current_date, 100)`, wsDaily)
	if _, err := Reserve(context.Background(), pool, wsDaily); !errors.Is(err, ErrDailyLimitReached) {
		t.Fatalf("101st daily reserve = %v, want ErrDailyLimitReached", err)
	}

	// Test monthly cap (3,000/mo) on Free plan.
	wsMonth := dbtest.Workspace(t, pool, "free", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET daily_limit = 5000 WHERE id = $1`, wsMonth)
	dbtest.Exec(t, pool, `
		INSERT INTO usage_daily (workspace_id, date, sent_count)
		VALUES ($1, current_date, 2999)`, wsMonth)
	if _, err := Reserve(context.Background(), pool, wsMonth); err != nil {
		t.Fatalf("3000th reserve failed: %v", err)
	}
	if _, err := Reserve(context.Background(), pool, wsMonth); !errors.Is(err, ErrPlanMonthlyLimitReached) {
		t.Fatalf("3001st reserve = %v, want ErrPlanMonthlyLimitReached", err)
	}
}

func TestPaidPlanRequiresPrepaidExtraEmails(t *testing.T) {
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "starter", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET daily_limit = 0 WHERE id = $1`, ws)
	dbtest.Exec(t, pool, `
		INSERT INTO usage_daily (workspace_id, date, sent_count)
		VALUES ($1, current_date, 20000)`, ws)
	if _, err := Reserve(context.Background(), pool, ws); !errors.Is(err, ErrPlanMonthlyLimitReached) {
		t.Fatalf("send without prepaid extra emails = %v", err)
	}
	dbtest.Exec(t, pool, `
		INSERT INTO billing_email_addons (workspace_id, link_id, checkout_url, plan, month_start, expires_at, emails, currency, base_amount, gst_amount, total_amount, status)
		VALUES ($1, $1::uuid::text, '', 'starter', date_trunc('month', now() AT TIME ZONE 'UTC')::date, now(), 1000, 'INR', 7000, 0, 7000, 'pending')`, ws)
	if _, err := Reserve(context.Background(), pool, ws); !errors.Is(err, ErrPlanMonthlyLimitReached) {
		t.Fatalf("send with pending payment = %v", err)
	}
	dbtest.Exec(t, pool, `UPDATE billing_email_addons SET status = 'paid' WHERE workspace_id = $1`, ws)
	if _, err := Reserve(context.Background(), pool, ws); err != nil {
		t.Fatalf("send with paid extra emails = %v", err)
	}
	dbtest.Exec(t, pool, `UPDATE usage_daily SET sent_count = 21000 WHERE workspace_id = $1`, ws)
	if _, err := Reserve(context.Background(), pool, ws); !errors.Is(err, ErrPlanMonthlyLimitReached) {
		t.Fatalf("send beyond prepaid allowance = %v", err)
	}
}
