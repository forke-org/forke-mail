// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package workspaces

import (
	"context"

	"forkemail/internal/db"
	"forkemail/internal/plans"
)

func PurchasedEmails(ctx context.Context, q db.Querier, workspaceID string) (int, error) {
	var credits int
	err := q.QueryRow(ctx, `
        SELECT COALESCE(sum(emails), 0) FROM billing_email_addons
        WHERE workspace_id = $1 AND status = 'paid' AND month_start = date_trunc('month', now() AT TIME ZONE 'UTC')::date
    `, workspaceID).Scan(&credits)
	return credits, err
}

func MonthlyAllowance(ctx context.Context, q db.Querier, workspaceID string, spec plans.Spec) (int, error) {
	if spec.MaxAddonEmails() == 0 {
		return spec.MonthlyEmails, nil
	}
	purchased, err := PurchasedEmails(ctx, q, workspaceID)
	return spec.MonthlyEmails + min(purchased, spec.MaxAddonEmails()), err
}
