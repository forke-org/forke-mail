// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package workspaces

import (
	"math"
	"net/http"
	"strings"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/httpx"
	"forkemail/internal/plans"
	"forkemail/internal/ratelimit"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	Pool           *pgxpool.Pool
	APILimit       func(plan string) ratelimit.Rule
	GlobalSendRate func() float64
	TrialSendRate  float64
	BaseURL        string
}

type meResponse struct {
	User       *meUser      `json:"user"`
	Workspace  meWorkspace  `json:"workspace"`
	Key        *meKey       `json:"key"`
	Domains    []string     `json:"domains"`
	Quota      meQuota      `json:"quota"`
	Billing    meBilling    `json:"billing"`
	RateLimits meRateLimits `json:"rate_limits"`
	Warmup     Warmup       `json:"warmup"`
}

type meWorkspace struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Plan          string  `json:"plan"`
	PlanName      string  `json:"plan_name"`
	PlanTrial     bool    `json:"plan_trial"`
	Status        string  `json:"status"`
	SendingPaused bool    `json:"sending_paused"`
	PauseReason   *string `json:"pause_reason"`
	Platform      bool    `json:"platform"`
}

type meUser struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type meKey struct {
	Scope  string `json:"scope"`
	Prefix string `json:"prefix"`
}

type meQuota struct {
	TrialUsed          int    `json:"trial_used"`
	TrialLimit         int    `json:"trial_limit"`
	DailyLimit         int    `json:"daily_limit"`
	SentToday          int    `json:"sent_today"`
	SentMonth          int64  `json:"sent_this_month"`
	MonthLimit         int64  `json:"monthly_limit"`
	WorkspaceSentMonth int64  `json:"workspace_sent_this_month"`
	PlanMonthlyLimit   int    `json:"plan_monthly_limit"`
	PlanMonthlyCeiling int    `json:"plan_monthly_ceiling"`
	ExtraEmailsMonth   int64  `json:"extra_emails_this_month"`
	RemainingMonth     *int64 `json:"remaining_this_month"`
	ResetsOn           string `json:"resets_on"`
}

type meBilling struct {
	Cycle              string     `json:"billing_cycle"`
	Currency           string     `json:"billing_currency"`
	Country            string     `json:"billing_country"`
	SubscriptionStatus string     `json:"subscription_status"`
	TrialEndsAt        *time.Time `json:"trial_ends_at"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end"`
	CancelAtPeriodEnd  bool       `json:"cancel_at_period_end"`
	DedicatedIP        bool       `json:"dedicated_ip"`
	MaxTeamMembers     int        `json:"max_team_members"`
	MaxContacts        int        `json:"max_contacts"`
	MaxDomains         int        `json:"max_domains"`
	MaxWebhooks        int        `json:"max_webhooks"`
	RetentionDays      int        `json:"retention_days"`
	OverageAllowed     bool       `json:"overage_allowed"`
	OverageUSDPer1k    int        `json:"overage_usd_per_1k_cents"`
	OverageINRPer1k    int        `json:"overage_inr_per_1k_paise"`
	ManageURL          string     `json:"manage_url"`
}

type meRateLimits struct {
	APIPerSecond  float64 `json:"api_per_second"`
	APIBurst      int     `json:"api_burst"`
	SendPerSecond float64 `json:"send_per_second"`
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	id := auth.FromContext(r.Context())
	resp := meResponse{}
	if id.UserID != "" {
		resp.User = &meUser{Role: id.Role}
		if err := h.Pool.QueryRow(r.Context(), `SELECT name, email FROM users WHERE id = $1`, id.UserID).Scan(&resp.User.Name, &resp.User.Email); err != nil {
			httpx.Internal(w, r, err)
			return
		}
	} else {
		resp.Key = &meKey{Scope: id.Scope, Prefix: id.KeyPrefix}
	}
	var configuredRate int
	err := h.Pool.QueryRow(r.Context(), `
		SELECT w.id, w.name, w.plan, w.status, w.sending_paused, w.pause_reason, w.platform,
			w.trial_sent_count, w.trial_send_limit, w.daily_limit, w.rate_limit_per_sec,
			w.billing_cycle, w.billing_currency, w.billing_country, w.subscription_status,
			w.trial_ends_at, w.current_period_end, w.cancel_at_period_end, w.dedicated_ip,
			COALESCE((SELECT sent_count FROM usage_daily u WHERE u.workspace_id = w.id AND u.date = current_date), 0)
		FROM workspaces w WHERE w.id = $1`, id.WorkspaceID,
	).Scan(&resp.Workspace.ID, &resp.Workspace.Name, &resp.Workspace.Plan, &resp.Workspace.Status,
		&resp.Workspace.SendingPaused, &resp.Workspace.PauseReason, &resp.Workspace.Platform,
		&resp.Quota.TrialUsed, &resp.Quota.TrialLimit, &resp.Quota.DailyLimit, &configuredRate,
		&resp.Billing.Cycle, &resp.Billing.Currency, &resp.Billing.Country, &resp.Billing.SubscriptionStatus,
		&resp.Billing.TrialEndsAt, &resp.Billing.CurrentPeriodEnd, &resp.Billing.CancelAtPeriodEnd, &resp.Billing.DedicatedIP,
		&resp.Quota.SentToday)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if resp.Warmup, err = LoadWarmup(r.Context(), h.Pool, id.WorkspaceID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	spec := plans.For(resp.Workspace.Plan)
	if resp.Quota.DailyLimit == 0 && spec.DailyLimit > 0 {
		resp.Quota.DailyLimit = spec.DailyLimit
	}
	resp.Quota.PlanMonthlyLimit = spec.MonthlyEmails
	resp.Quota.PlanMonthlyCeiling, err = MonthlyAllowance(r.Context(), h.Pool, id.WorkspaceID, spec)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	resp.Workspace.PlanName = spec.Name
	resp.Workspace.PlanTrial = resp.Workspace.Plan == plans.PlanPro && resp.Billing.TrialEndsAt != nil
	_, overageUSD, _, _ := plans.OverageCharge(resp.Workspace.Plan, plans.CurrencyUSD, 1000)
	_, overageINR, _, _ := plans.OverageCharge(resp.Workspace.Plan, plans.CurrencyINR, 1000)
	resp.Billing.OverageUSDPer1k = overageUSD
	resp.Billing.OverageINRPer1k = overageINR
	resp.Billing.MaxTeamMembers = spec.MaxTeamMembers
	resp.Billing.MaxContacts = spec.MaxContacts
	resp.Billing.MaxDomains = spec.MaxDomains
	resp.Billing.MaxWebhooks = spec.MaxWebhooks
	resp.Billing.RetentionDays = spec.RetentionDays
	resp.Billing.OverageAllowed = spec.OverageAllowed
	if spec.DedicatedIPIncluded {
		resp.Billing.DedicatedIP = true
	}

	resp.Quota.MonthLimit = MonthlyLimit()
	if resp.Quota.SentMonth, err = MonthlyUsage(r.Context(), h.Pool); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if resp.Quota.WorkspaceSentMonth, err = WorkspaceMonthlyUsage(r.Context(), h.Pool, id.WorkspaceID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	resp.fillMonth(time.Now().UTC())
	resp.Billing.ManageURL = strings.TrimRight(h.BaseURL, "/") + "/billing/"
	rows, err := h.Pool.Query(r.Context(), `
		SELECT name FROM domains WHERE workspace_id = $1 AND status = 'verified' ORDER BY name`, id.WorkspaceID)
	if err == nil {
		resp.Domains, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	rule := h.APILimit(resp.Workspace.Plan)
	resp.RateLimits = meRateLimits{
		APIPerSecond:  rule.PerSecond,
		APIBurst:      rule.Burst,
		SendPerSecond: math.Round(SendRate(resp.Workspace.Plan, configuredRate, h.GlobalSendRate(), h.TrialSendRate)*1000) / 1000,
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func (resp *meResponse) fillMonth(now time.Time) {
	next := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	resp.Quota.ResetsOn = next.Format("2006-01-02")
	used := resp.Quota.WorkspaceSentMonth
	if included := int64(resp.Quota.PlanMonthlyLimit); resp.Billing.OverageAllowed && included > 0 && used > included {
		resp.Quota.ExtraEmailsMonth = used - included
	}
	switch {
	case resp.Workspace.Plan == plans.PlanTrial:
		left := int64(max(resp.Quota.TrialLimit-resp.Quota.TrialUsed, 0))
		resp.Quota.RemainingMonth = &left
	case resp.Quota.PlanMonthlyCeiling > 0:
		left := max(int64(resp.Quota.PlanMonthlyCeiling)-used, 0)
		resp.Quota.RemainingMonth = &left
	}
}
