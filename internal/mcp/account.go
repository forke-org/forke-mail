// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type accountView struct {
	Workspace struct {
		Name      string `json:"name"`
		PlanName  string `json:"plan_name"`
		PlanTrial bool   `json:"plan_trial"`
	} `json:"workspace"`
	Quota struct {
		Used      int64  `json:"workspace_sent_this_month"`
		Included  int    `json:"plan_monthly_limit"`
		Extra     int64  `json:"extra_emails_this_month"`
		Remaining *int64 `json:"remaining_this_month"`
		ResetsOn  string `json:"resets_on"`
	} `json:"quota"`
	Billing struct {
		TrialEndsAt      *time.Time `json:"trial_ends_at"`
		CurrentPeriodEnd *time.Time `json:"current_period_end"`
		CancelAtEnd      bool       `json:"cancel_at_period_end"`
		ManageURL        string     `json:"manage_url"`
	} `json:"billing"`
}

func accountSummary(raw json.RawMessage) string {
	var a accountView
	if json.Unmarshal(raw, &a) != nil || a.Workspace.Name == "" {
		return ""
	}
	plan := a.Workspace.PlanName
	if a.Workspace.PlanTrial {
		plan += " trial"
		if a.Billing.TrialEndsAt != nil {
			plan += " (ends " + a.Billing.TrialEndsAt.UTC().Format("2 Jan 2006") + ")"
		}
	}
	parts := []string{fmt.Sprintf("Project %s on the %s plan.", a.Workspace.Name, plan)}
	usage := fmt.Sprintf("%s emails sent this month", count(a.Quota.Used))
	if a.Quota.Included > 0 {
		usage += fmt.Sprintf(" of %s included", count(int64(a.Quota.Included)))
	}
	if a.Quota.Extra > 0 {
		usage += fmt.Sprintf(", %s of them extra", count(a.Quota.Extra))
	}
	parts = append(parts, usage+".")
	if a.Quota.Remaining != nil {
		parts = append(parts, fmt.Sprintf("%s left until %s.", count(*a.Quota.Remaining), a.Quota.ResetsOn))
	} else {
		parts = append(parts, "No monthly cap.")
	}
	if a.Billing.CurrentPeriodEnd != nil && !a.Workspace.PlanTrial {
		verb := "Renews"
		if a.Billing.CancelAtEnd {
			verb = "Ends"
		}
		parts = append(parts, fmt.Sprintf("%s %s.", verb, a.Billing.CurrentPeriodEnd.UTC().Format("2 Jan 2006")))
	}
	if a.Billing.ManageURL != "" {
		parts = append(parts, "Billing: "+a.Billing.ManageURL)
	}
	return strings.Join(parts, " ")
}

func count(n int64) string {
	s := fmt.Sprint(n)
	if n < 1000 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	b.WriteString(s[:lead])
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
