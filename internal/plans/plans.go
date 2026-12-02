// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package plans

import "strings"

const (
	PlanTrial      = "trial"
	PlanPaid       = "paid"
	PlanFree       = "free"
	PlanStarter    = "starter"
	PlanPro        = "pro"
	PlanScale      = "scale"
	PlanEnterprise = "enterprise"

	CycleMonthly = "monthly"
	CycleYearly  = "yearly"

	CurrencyUSD = "USD"
	CurrencyINR = "INR"

	IndiaGSTRate = 18

	TrialDays = 14
)

// Spec defines the limits and pricing for a Forke Mail plan.
// Zero values for Max* limits mean unlimited (except DailyLimit=0 means no daily cap).
type Spec struct {
	ID                     string `json:"id"`
	Name                   string `json:"name"`
	Paid                   bool   `json:"paid"`
	SelfServe              bool   `json:"self_serve"`
	MonthlyEmails          int    `json:"monthly_emails"`
	DailyLimit             int    `json:"daily_limit"`
	MaxContacts            int    `json:"max_contacts"`
	MaxDomains             int    `json:"max_domains"`
	MaxTeamMembers         int    `json:"max_team_members"`
	MaxWebhooks            int    `json:"max_webhooks"`
	RetentionDays          int    `json:"retention_days"`
	OverageAllowed         bool   `json:"overage_allowed"`
	OverageUSDPer1kCents   int    `json:"overage_usd_per_1k_cents"`
	OverageINRPer1kPaise   int    `json:"overage_inr_per_1k_paise"`
	DedicatedIPEligible    bool   `json:"dedicated_ip_eligible"`
	DedicatedIPIncluded    bool   `json:"dedicated_ip_included"`
	MonthlyUSDCents        int    `json:"monthly_usd_cents"`
	YearlyUSDCents         int    `json:"yearly_usd_cents"`
	MonthlyINRBasePaise    int    `json:"monthly_inr_base_paise"`
	YearlyINRBasePaise     int    `json:"yearly_inr_base_paise"`
	DedicatedIPUSDCents    int    `json:"dedicated_ip_usd_cents"`
	DedicatedIPINRPaise    int    `json:"dedicated_ip_inr_base_paise"`
	DefaultRateLimitPerSec int    `json:"default_rate_limit_per_sec"`
}

var catalog = map[string]Spec{
	PlanFree: {
		ID:                     PlanFree,
		Name:                   "Hobby",
		Paid:                   false,
		SelfServe:              true,
		MonthlyEmails:          3000,
		DailyLimit:             100,
		MaxContacts:            1000,
		MaxDomains:             3,
		MaxTeamMembers:         1,
		MaxWebhooks:            1,
		RetentionDays:          30,
		OverageAllowed:         false,
		DefaultRateLimitPerSec: 5,
	},
	PlanStarter: {
		ID:                     PlanStarter,
		Name:                   "Indie",
		Paid:                   true,
		SelfServe:              true,
		MonthlyEmails:          20000,
		DailyLimit:             0,
		MaxContacts:            5000,
		MaxDomains:             5,
		MaxTeamMembers:         2,
		MaxWebhooks:            3,
		RetentionDays:          30,
		OverageAllowed:         true,
		OverageUSDPer1kCents:   70,
		OverageINRPer1kPaise:   7000,
		MonthlyUSDCents:        700,
		YearlyUSDCents:         7000,
		MonthlyINRBasePaise:    70000,
		YearlyINRBasePaise:     700000,
		DefaultRateLimitPerSec: 14,
	},
	PlanPro: {
		ID:                     PlanPro,
		Name:                   "Team",
		Paid:                   true,
		SelfServe:              true,
		MonthlyEmails:          60000,
		DailyLimit:             0,
		MaxContacts:            15000,
		MaxDomains:             20,
		MaxTeamMembers:         5,
		MaxWebhooks:            10,
		RetentionDays:          60,
		OverageAllowed:         true,
		OverageUSDPer1kCents:   70,
		OverageINRPer1kPaise:   7000,
		MonthlyUSDCents:        1500,
		YearlyUSDCents:         15000,
		MonthlyINRBasePaise:    150000,
		YearlyINRBasePaise:     1500000,
		DefaultRateLimitPerSec: 20,
	},
	PlanScale: {
		ID:                     PlanScale,
		Name:                   "Business",
		Paid:                   true,
		SelfServe:              true,
		MonthlyEmails:          200000,
		DailyLimit:             0,
		MaxContacts:            75000,
		MaxDomains:             1000,
		MaxTeamMembers:         100,
		MaxWebhooks:            20,
		RetentionDays:          90,
		OverageAllowed:         true,
		OverageUSDPer1kCents:   70,
		OverageINRPer1kPaise:   7000,
		DedicatedIPEligible:    true,
		DedicatedIPUSDCents:    3000,
		DedicatedIPINRPaise:    300000,
		MonthlyUSDCents:        7500,
		YearlyUSDCents:         75000,
		MonthlyINRBasePaise:    750000,
		YearlyINRBasePaise:     7500000,
		DefaultRateLimitPerSec: 40,
	},
	PlanEnterprise: {
		ID:                     PlanEnterprise,
		Name:                   "Enterprise",
		Paid:                   true,
		SelfServe:              false,
		MonthlyEmails:          0,
		DailyLimit:             0,
		MaxContacts:            0,
		MaxDomains:             0,
		MaxWebhooks:            0,
		RetentionDays:          90,
		OverageAllowed:         true,
		OverageUSDPer1kCents:   70,
		OverageINRPer1kPaise:   7000,
		DedicatedIPEligible:    true,
		DedicatedIPIncluded:    true,
		DefaultRateLimitPerSec: 50,
	},
	// Legacy plan names preserved for existing admin controls and integration tests.
	PlanPaid: {
		ID:                     PlanPaid,
		Name:                   "Enterprise",
		Paid:                   true,
		SelfServe:              false,
		MonthlyEmails:          0,
		DailyLimit:             0,
		MaxContacts:            0,
		MaxDomains:             0,
		MaxWebhooks:            10,
		RetentionDays:          90,
		OverageAllowed:         true,
		OverageUSDPer1kCents:   70,
		OverageINRPer1kPaise:   7000,
		DefaultRateLimitPerSec: 14,
	},
	PlanTrial: {
		ID:                     PlanTrial,
		Name:                   "Trial",
		Paid:                   false,
		SelfServe:              false,
		MonthlyEmails:          0,
		DailyLimit:             0,
		MaxContacts:            1000,
		MaxDomains:             3,
		MaxTeamMembers:         1,
		MaxWebhooks:            10,
		RetentionDays:          30,
		OverageAllowed:         false,
		DefaultRateLimitPerSec: 5,
	},
}

// For returns the plan specification for a workspace plan, defaulting to free.
func For(plan string) Spec {
	if s, ok := catalog[strings.ToLower(strings.TrimSpace(plan))]; ok {
		return s
	}
	return catalog[PlanFree]
}

// Valid reports whether plan is a recognized workspace plan name.
func Valid(plan string) bool {
	_, ok := catalog[strings.ToLower(strings.TrimSpace(plan))]
	return ok
}

// Catalog returns the public pricing plans in display order.
func Catalog() []Spec {
	return []Spec{
		catalog[PlanFree],
		catalog[PlanStarter],
		catalog[PlanPro],
		catalog[PlanScale],
		catalog[PlanEnterprise],
	}
}

// IsPaid reports whether plan is a paid (or unlimited legacy paid) tier.
func IsPaid(plan string) bool {
	return For(plan).Paid
}

var ChargeIndiaGST bool

func IndiaGST(base int) int {
	if !ChargeIndiaGST {
		return 0
	}
	return (base * IndiaGSTRate) / 100
}

func GSTRate() int {
	if !ChargeIndiaGST {
		return 0
	}
	return IndiaGSTRate
}

// Price computes base, GST, and total minor units (cents or paise) for a plan, cycle, and currency.
func (s Spec) MaxAddonEmails() int {
	if !s.SelfServe || !s.OverageAllowed {
		return 0
	}
	return s.MonthlyEmails / 5 / 1000 * 1000
}

func (s Spec) MonthlyCeiling() int {
	return s.MonthlyEmails + s.MaxAddonEmails()
}

func Price(plan, cycle, currency string) (base, gst, total int) {
	s := For(plan)
	if !s.SelfServe || !s.Paid {
		return 0, 0, 0
	}
	if currency == CurrencyINR {
		if cycle == CycleYearly {
			base = s.YearlyINRBasePaise
		} else {
			base = s.MonthlyINRBasePaise
		}
		gst = IndiaGST(base)
		return base, gst, base + gst
	}
	if cycle == CycleYearly {
		base = s.YearlyUSDCents
	} else {
		base = s.MonthlyUSDCents
	}
	return base, 0, base
}

// DedicatedIPPrice computes base, GST, and total minor units per month for Dedicated IP.
func DedicatedIPPrice(currency string) (base, gst, total int) {
	s := catalog[PlanScale]
	if currency == CurrencyINR {
		base = s.DedicatedIPINRPaise
		gst = IndiaGST(base)
		return base, gst, base + gst
	}
	return s.DedicatedIPUSDCents, 0, s.DedicatedIPUSDCents
}

// OverageCharge computes billable 1,000-email blocks and minor-unit amounts for extra emails.
func OverageCharge(plan, currency string, extraEmails int) (units, base, gst, total int) {
	s := For(plan)
	if !s.OverageAllowed || extraEmails <= 0 {
		return 0, 0, 0, 0
	}
	units = (extraEmails + 999) / 1000
	if currency == CurrencyINR {
		base = units * s.OverageINRPer1kPaise
		gst = IndiaGST(base)
		return units, base, gst, base + gst
	}
	base = units * s.OverageUSDPer1kCents
	return units, base, 0, base
}
