// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package workspaces

import (
	"testing"
	"time"

	"forkemail/internal/plans"
)

func TestFillMonth(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

	paid := meResponse{}
	paid.Workspace.Plan = plans.PlanStarter
	spec := plans.For(plans.PlanStarter)
	paid.Quota.PlanMonthlyLimit = spec.MonthlyEmails
	paid.Quota.PlanMonthlyCeiling = spec.MonthlyCeiling()
	paid.Billing.OverageAllowed = spec.OverageAllowed
	paid.Quota.WorkspaceSentMonth = 25000
	paid.fillMonth(now)
	if paid.Quota.ExtraEmailsMonth != 5000 || paid.Quota.RemainingMonth == nil || *paid.Quota.RemainingMonth != 15000 || paid.Quota.ResetsOn != "2027-01-01" {
		t.Fatalf("paid month = extra %d remaining %v resets %s", paid.Quota.ExtraEmailsMonth, paid.Quota.RemainingMonth, paid.Quota.ResetsOn)
	}

	trial := meResponse{}
	trial.Workspace.Plan = plans.PlanTrial
	trial.Quota.TrialLimit, trial.Quota.TrialUsed = 3000, 3200
	trial.fillMonth(now)
	if trial.Quota.RemainingMonth == nil || *trial.Quota.RemainingMonth != 0 {
		t.Fatalf("trial remaining = %v", trial.Quota.RemainingMonth)
	}

	unlimited := meResponse{}
	unlimited.Workspace.Plan = plans.PlanPaid
	unlimited.fillMonth(now)
	if unlimited.Quota.RemainingMonth != nil {
		t.Fatalf("unlimited remaining = %v, want nil", *unlimited.Quota.RemainingMonth)
	}
}
