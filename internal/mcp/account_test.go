// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package mcp

import "testing"

func TestAccountSummary(t *testing.T) {
	raw := []byte(`{"workspace":{"name":"Acme","plan_name":"Indie","plan_trial":false},
		"quota":{"workspace_sent_this_month":25000,"plan_monthly_limit":20000,"extra_emails_this_month":5000,"remaining_this_month":15000,"resets_on":"2027-01-01"},
		"billing":{"current_period_end":"2027-01-02T00:00:00Z","cancel_at_period_end":false,"manage_url":"https://mail.forke.space/billing/"}}`)
	want := "Project Acme on the Indie plan. 25,000 emails sent this month of 20,000 included, 5,000 of them extra. 15,000 left until 2027-01-01. Renews 2 Jan 2027. Billing: https://mail.forke.space/billing/"
	if got := accountSummary(raw); got != want {
		t.Fatalf("summary =\n%s\nwant\n%s", got, want)
	}
}
