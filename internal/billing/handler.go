// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/config"
	"forkemail/internal/httpx"
	"forkemail/internal/plans"
	"forkemail/internal/workspaces"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var gstinPattern = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

type Handler struct {
	Pool    *pgxpool.Pool
	Cfg     config.Razorpay
	Client  Client
	BaseURL string
}

type InvoiceView struct {
	ID               string     `json:"id"`
	Kind             string     `json:"kind"`
	Plan             string     `json:"plan"`
	Currency         string     `json:"currency"`
	BaseAmountMinor  int        `json:"base_amount_minor"`
	GSTAmountMinor   int        `json:"gst_amount_minor"`
	TotalAmountMinor int        `json:"total_amount_minor"`
	ExtraEmails      int        `json:"extra_emails"`
	PeriodKey        *string    `json:"period_key"`
	PeriodStart      *time.Time `json:"period_start"`
	PeriodEnd        *time.Time `json:"period_end"`
	RazorpayPayID    *string    `json:"razorpay_payment_id"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	Number           int64      `json:"-"`
	InvoiceNumber    string     `json:"invoice_number"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	who := auth.FromContext(r.Context())
	ws := who.WorkspaceID
	if client, ok := h.Client.(paymentLinks); ok && who.UserID != "" && canManageBilling(who) {
		_ = reconcileEmailAddons(r.Context(), h.Pool, client, ws)
	}
	var (
		plan, cycle, currency, country, gstin, subStatus string
		trialEndsAt, periodStart, periodEnd              *time.Time
		cancelAtEnd, dedicatedIP                         bool
		subID, ipSubID                                   *string
		dailyLimit                                       int
	)
	err := h.Pool.QueryRow(r.Context(), `
		SELECT plan, billing_cycle, billing_currency, billing_country, gstin, subscription_status,
			trial_ends_at, current_period_start, current_period_end, cancel_at_period_end, dedicated_ip,
			razorpay_subscription_id, razorpay_ip_subscription_id, daily_limit
		FROM workspaces WHERE id = $1`, ws).Scan(
		&plan, &cycle, &currency, &country, &gstin, &subStatus,
		&trialEndsAt, &periodStart, &periodEnd, &cancelAtEnd, &dedicatedIP,
		&subID, &ipSubID, &dailyLimit,
	)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	sentMonth, err := workspaces.WorkspaceMonthlyUsage(r.Context(), h.Pool, ws)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	var contactsCount, domainsCount, webhooksCount int
	if err := h.Pool.QueryRow(r.Context(), `
		SELECT
			(SELECT COUNT(*) FROM contacts WHERE workspace_id = $1 AND status = 'active'),
			(SELECT COUNT(*) FROM domains WHERE workspace_id = $1),
			(SELECT COUNT(*) FROM webhook_endpoints WHERE workspace_id = $1)`, ws).
		Scan(&contactsCount, &domainsCount, &webhooksCount); err != nil {
		httpx.Internal(w, r, err)
		return
	}

	spec := plans.For(plan)
	extraEmails := 0
	if spec.OverageAllowed && spec.MonthlyEmails > 0 && int(sentMonth) > spec.MonthlyEmails {
		extraEmails = int(sentMonth) - spec.MonthlyEmails
	}
	purchased, err := workspaces.PurchasedEmails(r.Context(), h.Pool, ws)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	var pendingURL string
	if who.UserID != "" && canManageBilling(who) {
		err = h.Pool.QueryRow(r.Context(), `
			SELECT checkout_url FROM billing_email_addons
			WHERE workspace_id = $1 AND status = 'pending' AND expires_at > now()
			ORDER BY expires_at DESC LIMIT 1
		`, ws).Scan(&pendingURL)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.Internal(w, r, err)
			return
		}
	}
	_, _, _, pricePerBlock := plans.OverageCharge(plan, currency, 1000)
	_, monthEnd := addonMonth(time.Now())
	_, paymentLinksReady := h.Client.(paymentLinks)

	rows, err := h.Pool.Query(r.Context(), `
		SELECT id, kind, plan, currency, base_amount_minor, gst_amount_minor, total_amount_minor, extra_emails,
			period_key, period_start, period_end, razorpay_payment_id, status, created_at, invoice_number, ''
		FROM billing_invoices WHERE workspace_id = $1 ORDER BY created_at DESC LIMIT 200`, ws)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	invoices, err := pgx.CollectRows(rows, pgx.RowToStructByPos[InvoiceView])
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	for i := range invoices {
		invoices[i].InvoiceNumber = InvoiceNumber(invoices[i].Number)
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"plan":                 plan,
		"plan_spec":            spec,
		"billing_cycle":        cycle,
		"billing_currency":     currency,
		"billing_country":      country,
		"gstin":                gstin,
		"gst_rate":             plans.GSTRate(),
		"subscription_status":  subStatus,
		"has_subscription":     subID != nil && *subID != "",
		"has_dedicated_ip_sub": ipSubID != nil && *ipSubID != "",
		"trial_ends_at":        trialEndsAt,
		"current_period_start": periodStart,
		"current_period_end":   periodEnd,
		"cancel_at_period_end": cancelAtEnd,
		"dedicated_ip":         dedicatedIP || spec.DedicatedIPIncluded,
		"usage": map[string]any{
			"sent_this_month": sentMonth,
			"monthly_limit":   spec.MonthlyEmails,
			"daily_limit":     max(dailyLimit, spec.DailyLimit),
			"contacts":        contactsCount,
			"max_contacts":    spec.MaxContacts,
			"domains":         domainsCount,
			"max_domains":     spec.MaxDomains,
			"webhooks":        webhooksCount,
			"max_webhooks":    spec.MaxWebhooks,
			"retention_days":  spec.RetentionDays,
			"extra_emails":    extraEmails,
		},
		"email_addons": map[string]any{
			"enabled":         paymentLinksReady && subID != nil && subStatus == "active" && trialEndsAt == nil && spec.MaxAddonEmails() > 0,
			"purchased":       purchased,
			"max_emails":      spec.MaxAddonEmails(),
			"price_per_block": pricePerBlock,
			"expires_at":      monthEnd,
			"checkout_url":    pendingURL,
		},
		"razorpay": map[string]any{
			"enabled":          h.Cfg.Enabled(),
			"inr_ready":        h.Cfg.CurrencyReady(plans.CurrencyINR),
			"usd_ready":        h.Cfg.CurrencyReady(plans.CurrencyUSD),
			"dedicated_ip_inr": h.Cfg.DedicatedIPPlanID(plans.CurrencyINR) != "",
			"dedicated_ip_usd": h.Cfg.DedicatedIPPlanID(plans.CurrencyUSD) != "",
		},
		"plans":            plans.Catalog(),
		"invoices":         invoices,
		"detected_country": DetectCountry(r),
	})
}

// DetectCountry infers a 2-letter ISO country code from CDN/proxy headers or Accept-Language.
func DetectCountry(r *http.Request) string {
	for _, h := range []string{"CF-IPCountry", "X-Country-Code", "X-Vercel-IP-Country", "X-AppEngine-Country"} {
		v := strings.ToUpper(strings.TrimSpace(r.Header.Get(h)))
		if len(v) == 2 && v != "XX" && v != "T1" {
			return v
		}
	}
	al := strings.ToLower(r.Header.Get("Accept-Language"))
	for _, token := range strings.Split(al, ",") {
		lang := strings.TrimSpace(strings.SplitN(token, ";", 2)[0])
		if strings.HasSuffix(lang, "-in") || lang == "hi" || lang == "ta" || lang == "te" || lang == "kn" || lang == "ml" || lang == "bn" || lang == "mr" || lang == "gu" || lang == "pa" || lang == "or" {
			return "IN"
		}
	}
	return ""
}

func (h *Handler) UpdateTax(w http.ResponseWriter, r *http.Request) {
	id := auth.FromContext(r.Context())
	if !canManageBilling(id) {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	var body struct {
		Country string `json:"country"`
		GSTIN   string `json:"gstin"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	country := strings.ToUpper(strings.TrimSpace(body.Country))
	gstin := strings.ToUpper(strings.TrimSpace(body.GSTIN))
	if len(country) > 2 {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_country")
		return
	}
	if gstin != "" && !gstinPattern.MatchString(gstin) {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_gstin")
		return
	}
	currency := plans.CurrencyUSD
	if country == "IN" {
		currency = plans.CurrencyINR
	}
	if _, err := h.Pool.Exec(r.Context(), `
		UPDATE workspaces SET billing_country = $2, gstin = $3,
			billing_currency = CASE WHEN razorpay_subscription_id IS NULL THEN $4 ELSE billing_currency END
		WHERE id = $1`, id.WorkspaceID, country, gstin, currency); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"country": country, "gstin": gstin, "currency": currency})
}

func (h *Handler) Subscribe(w http.ResponseWriter, r *http.Request) {
	id := auth.FromContext(r.Context())
	if !canManageBilling(id) {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	if !h.Cfg.Enabled() || h.Client == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "billing_not_configured")
		return
	}
	var body struct {
		Plan     string `json:"plan"`
		Cycle    string `json:"cycle"`
		Currency string `json:"currency"`
		Country  string `json:"country"`
		GSTIN    string `json:"gstin"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	plan := strings.ToLower(strings.TrimSpace(body.Plan))
	cycle := strings.ToLower(strings.TrimSpace(body.Cycle))
	country := strings.ToUpper(strings.TrimSpace(body.Country))
	gstin := strings.ToUpper(strings.TrimSpace(body.GSTIN))
	currency := strings.ToUpper(strings.TrimSpace(body.Currency))
	if cycle == "" {
		cycle = plans.CycleMonthly
	}
	if country == "IN" {
		currency = plans.CurrencyINR
	} else if currency == "" {
		currency = plans.CurrencyUSD
	}

	spec := plans.For(plan)
	if !spec.SelfServe || !spec.Paid {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_plan")
		return
	}
	if cycle != plans.CycleMonthly && cycle != plans.CycleYearly {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_cycle")
		return
	}
	if currency != plans.CurrencyINR && currency != plans.CurrencyUSD {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_currency")
		return
	}
	if gstin != "" && !gstinPattern.MatchString(gstin) {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_gstin")
		return
	}
	planID := h.Cfg.PlanID(plan, cycle, currency)
	if planID == "" {
		httpx.Error(w, http.StatusUnprocessableEntity, "currency_not_configured")
		return
	}

	customerID, wsName, email, err := h.ensureCustomer(r.Context(), id, country, gstin)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "razorpay_request_failed")
		slog.Error("razorpay customer", "workspace_id", id.WorkspaceID, "err", err)
		return
	}
	totalCount := 120
	if cycle == plans.CycleYearly {
		totalCount = 10
	}
	notes := map[string]string{
		"workspace_id": id.WorkspaceID,
		"plan":         plan,
		"cycle":        cycle,
		"currency":     currency,
		"country":      country,
		"gstin":        gstin,
		"kind":         "subscription",
	}
	sub, err := h.Client.CreateSubscription(r.Context(), planID, customerID, totalCount, notes)
	if err != nil {
		slog.Error("razorpay create subscription", "workspace_id", id.WorkspaceID, "plan_id", planID, "err", err)
		httpx.Error(w, http.StatusBadGateway, "razorpay_request_failed")
		return
	}

	base, gst, total := plans.Price(plan, cycle, currency)
	gstRate := 0
	if currency == plans.CurrencyINR {
		gstRate = plans.GSTRate()
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"key_id":          h.Cfg.KeyID,
		"subscription_id": sub.ID,
		"plan":            plan,
		"plan_name":       spec.Name,
		"cycle":           cycle,
		"currency":        currency,
		"base_amount":     base,
		"gst_amount":      gst,
		"total_amount":    total,
		"gst_rate":        gstRate,
		"name":            "Forke Mail",
		"description":     spec.Name + " (" + cycle + ")",
		"prefill": map[string]string{
			"name":  wsName,
			"email": email,
		},
	})
}

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	id := auth.FromContext(r.Context())
	if !canManageBilling(id) {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	if !h.Cfg.Enabled() || h.Client == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "billing_not_configured")
		return
	}
	var body struct {
		PaymentID      string `json:"razorpay_payment_id"`
		SubscriptionID string `json:"razorpay_subscription_id"`
		Signature      string `json:"razorpay_signature"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if !VerifyCheckoutSignature(body.PaymentID, body.SubscriptionID, body.Signature, h.Cfg.KeySecret) {
		httpx.Error(w, http.StatusBadRequest, "invalid_signature")
		return
	}
	sub, err := h.Client.FetchSubscription(r.Context(), body.SubscriptionID)
	if err != nil {
		slog.Error("razorpay fetch subscription", "sub_id", body.SubscriptionID, "err", err)
		httpx.Error(w, http.StatusBadGateway, "razorpay_request_failed")
		return
	}
	if sub.Notes["workspace_id"] != id.WorkspaceID {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	var prevSubID string
	err = pgx.BeginFunc(r.Context(), h.Pool, func(tx pgx.Tx) error {
		var e error
		prevSubID, e = applySubscription(r.Context(), tx, sub, body.PaymentID, true)
		return e
	})
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if prevSubID != "" && prevSubID != sub.ID {
		if _, cancelErr := h.Client.CancelSubscription(r.Context(), prevSubID, false); cancelErr != nil {
			slog.Warn("cancel replaced subscription", "old_sub_id", prevSubID, "err", cancelErr)
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "plan": sub.Notes["plan"], "subscription_id": sub.ID})
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := auth.FromContext(r.Context())
	if !canManageBilling(id) {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	var subID *string
	var plan string
	var trialEndsAt *time.Time
	if err := h.Pool.QueryRow(r.Context(), `
		SELECT razorpay_subscription_id, plan, trial_ends_at FROM workspaces WHERE id = $1`, id.WorkspaceID).
		Scan(&subID, &plan, &trialEndsAt); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if subID == nil || *subID == "" {
		if plan == plans.PlanPro && trialEndsAt != nil {
			if _, err := h.Pool.Exec(r.Context(), `
				UPDATE workspaces SET plan = 'free', daily_limit = 100, rate_limit_per_sec = 5, trial_ends_at = NULL, cancel_at_period_end = false
				WHERE id = $1`, id.WorkspaceID); err != nil {
				httpx.Internal(w, r, err)
				return
			}
			httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "plan": plans.PlanFree})
			return
		}
		httpx.Error(w, http.StatusConflict, "no_active_subscription")
		return
	}
	if !h.Cfg.Enabled() || h.Client == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "billing_not_configured")
		return
	}
	if _, err := h.Client.CancelSubscription(r.Context(), *subID, true); err != nil {
		slog.Error("razorpay cancel subscription", "sub_id", *subID, "err", err)
		httpx.Error(w, http.StatusBadGateway, "razorpay_request_failed")
		return
	}
	var periodEnd *time.Time
	if err := h.Pool.QueryRow(r.Context(), `UPDATE workspaces SET cancel_at_period_end = true WHERE id = $1 RETURNING current_period_end`, id.WorkspaceID).Scan(&periodEnd); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if err := Enqueue(r.Context(), h.Pool, id.WorkspaceID, NoticeCancellationScheduled, "cancel:"+*subID, map[string]string{
		"plan_name": plans.For(plan).Name, "period_end": FormatDate(periodEnd),
	}); err != nil {
		slog.Warn("queue cancellation email", "workspace_id", id.WorkspaceID, "err", err)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "cancel_at_period_end": true})
}

func (h *Handler) DedicatedIP(w http.ResponseWriter, r *http.Request) {
	id := auth.FromContext(r.Context())
	if !canManageBilling(id) {
		httpx.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	var body struct {
		Enabled  bool   `json:"enabled"`
		Currency string `json:"currency"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	var plan, currency, country, gstin string
	var ipSubID *string
	if err := h.Pool.QueryRow(r.Context(), `
		SELECT plan, billing_currency, billing_country, gstin, razorpay_ip_subscription_id
		FROM workspaces WHERE id = $1`, id.WorkspaceID).
		Scan(&plan, &currency, &country, &gstin, &ipSubID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if plan != plans.PlanScale && plan != plans.PlanEnterprise {
		httpx.Error(w, http.StatusConflict, "dedicated_ip_requires_scale")
		return
	}
	if !body.Enabled {
		if ipSubID != nil && *ipSubID != "" && h.Cfg.Enabled() && h.Client != nil {
			if _, err := h.Client.CancelSubscription(r.Context(), *ipSubID, false); err != nil {
				slog.Warn("cancel dedicated ip sub", "sub_id", *ipSubID, "err", err)
			}
		}
		if _, err := h.Pool.Exec(r.Context(), `
			UPDATE workspaces SET dedicated_ip = false, razorpay_ip_subscription_id = NULL WHERE id = $1`, id.WorkspaceID); err != nil {
			httpx.Internal(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "dedicated_ip": false})
		return
	}
	if !h.Cfg.Enabled() || h.Client == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "billing_not_configured")
		return
	}
	if c := strings.ToUpper(strings.TrimSpace(body.Currency)); c == plans.CurrencyINR || c == plans.CurrencyUSD {
		currency = c
	}
	planID := h.Cfg.DedicatedIPPlanID(currency)
	if planID == "" {
		httpx.Error(w, http.StatusUnprocessableEntity, "currency_not_configured")
		return
	}
	customerID, wsName, email, err := h.ensureCustomer(r.Context(), id, country, gstin)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "razorpay_request_failed")
		return
	}
	sub, err := h.Client.CreateSubscription(r.Context(), planID, customerID, 120, map[string]string{
		"workspace_id": id.WorkspaceID,
		"plan":         plan,
		"currency":     currency,
		"kind":         "dedicated_ip",
	})
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "razorpay_request_failed")
		return
	}
	base, gst, total := plans.DedicatedIPPrice(currency)
	gstRate := 0
	if currency == plans.CurrencyINR {
		gstRate = plans.GSTRate()
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"key_id":          h.Cfg.KeyID,
		"subscription_id": sub.ID,
		"kind":            "dedicated_ip",
		"currency":        currency,
		"base_amount":     base,
		"gst_amount":      gst,
		"total_amount":    total,
		"gst_rate":        gstRate,
		"name":            "Forke Mail",
		"description":     "Dedicated IP add-on (monthly)",
		"prefill": map[string]string{
			"name":  wsName,
			"email": email,
		},
	})
}

func (h *Handler) ensureCustomer(ctx context.Context, id auth.Identity, country, gstin string) (customerID, name, email string, err error) {
	var existing *string
	if err := h.Pool.QueryRow(ctx, `SELECT razorpay_customer_id, name FROM workspaces WHERE id = $1`, id.WorkspaceID).Scan(&existing, &name); err != nil {
		return "", "", "", err
	}
	if id.UserID != "" {
		_ = h.Pool.QueryRow(ctx, `SELECT name, email FROM users WHERE id = $1`, id.UserID).Scan(&name, &email)
	}
	if email == "" {
		_ = h.Pool.QueryRow(ctx, `
			SELECT u.name, u.email FROM workspace_members m JOIN users u ON u.id = m.user_id
			WHERE m.workspace_id = $1 ORDER BY m.role = 'super_admin' DESC, m.created_at LIMIT 1`, id.WorkspaceID).Scan(&name, &email)
	}
	if existing != nil && *existing != "" {
		if country != "" || gstin != "" {
			_, _ = h.Pool.Exec(ctx, `UPDATE workspaces SET billing_country = $2, gstin = $3 WHERE id = $1`, id.WorkspaceID, country, gstin)
		}
		return *existing, name, email, nil
	}
	custID, err := h.Client.CreateCustomer(ctx, name, email)
	if err != nil {
		return "", "", "", err
	}
	if _, err := h.Pool.Exec(ctx, `
		UPDATE workspaces SET razorpay_customer_id = $2, billing_country = CASE WHEN $3 <> '' THEN $3 ELSE billing_country END,
			gstin = CASE WHEN $4 <> '' THEN $4 ELSE gstin END
		WHERE id = $1`, id.WorkspaceID, custID, country, gstin); err != nil {
		return "", "", "", err
	}
	return custID, name, email, nil
}

func applySubscription(ctx context.Context, tx pgx.Tx, sub Subscription, paymentID string, recordInvoice bool) (prevSubID string, err error) {
	ws := sub.Notes["workspace_id"]
	if ws == "" {
		return "", errors.New("missing workspace_id note")
	}
	var periodStart, periodEnd *time.Time
	if sub.CurrentStart > 0 {
		t := time.Unix(sub.CurrentStart, 0).UTC()
		periodStart = &t
	}
	if sub.CurrentEnd > 0 {
		t := time.Unix(sub.CurrentEnd, 0).UTC()
		periodEnd = &t
	}
	currency := sub.Notes["currency"]
	if currency != plans.CurrencyINR && currency != plans.CurrencyUSD {
		currency = plans.CurrencyUSD
	}

	if sub.Notes["kind"] == "dedicated_ip" {
		if _, err := tx.Exec(ctx, `
			UPDATE workspaces SET dedicated_ip = true, razorpay_ip_subscription_id = $2 WHERE id = $1`, ws, sub.ID); err != nil {
			return "", err
		}
		if recordInvoice {
			base, gst, total := plans.DedicatedIPPrice(currency)
			if err := insertInvoice(ctx, tx, ws, "dedicated_ip", sub.Notes["plan"], currency, base, gst, total, 0, "", periodStart, periodEnd, paymentID, "paid"); err != nil {
				return "", err
			}
			if err := Enqueue(ctx, tx, ws, NoticeDedicatedIPActive, "ip:"+sub.ID+":"+paymentID, map[string]string{
				"amount": amountLabel(currency, total, gst), "next_renewal": FormatDate(periodEnd), "payment_id": paymentID,
			}); err != nil {
				return "", err
			}
		}
		return "", nil
	}

	plan := sub.Notes["plan"]
	if !plans.Valid(plan) {
		return "", errors.New("invalid plan note")
	}
	cycle := sub.Notes["cycle"]
	if cycle != plans.CycleYearly {
		cycle = plans.CycleMonthly
	}
	spec := plans.For(plan)

	var currentSub *string
	if err := tx.QueryRow(ctx, `SELECT razorpay_subscription_id FROM workspaces WHERE id = $1 FOR UPDATE`, ws).Scan(&currentSub); err != nil {
		return "", err
	}
	if currentSub != nil && *currentSub != "" && *currentSub != sub.ID {
		prevSubID = *currentSub
	}

	status := sub.Status
	if status == "" || status == "created" {
		status = "active"
	}
	if _, err := tx.Exec(ctx, `
		UPDATE workspaces SET
			plan = $2,
			billing_cycle = $3,
			billing_currency = $4,
			razorpay_plan_id = $5,
			razorpay_subscription_id = $6,
			subscription_status = $7,
			trial_ends_at = NULL,
			daily_limit = $8,
			rate_limit_per_sec = $9,
			cancel_at_period_end = false,
			current_period_start = COALESCE($10, current_period_start, now()),
			current_period_end = COALESCE($11, current_period_end)
		WHERE id = $1`,
		ws, plan, cycle, currency, sub.PlanID, sub.ID, status, spec.DailyLimit, spec.DefaultRateLimitPerSec, periodStart, periodEnd); err != nil {
		return "", err
	}

	if recordInvoice {
		base, gst, total := plans.Price(plan, cycle, currency)
		if err := insertInvoice(ctx, tx, ws, "subscription", plan, currency, base, gst, total, 0, "", periodStart, periodEnd, paymentID, "paid"); err != nil {
			return "", err
		}
		kind := NoticePaymentReceipt
		if currentSub == nil || *currentSub != sub.ID {
			kind = NoticeSubscriptionStarted
		}
		dedupe := "pay:" + paymentID
		if paymentID == "" {
			dedupe = "sub:" + sub.ID + ":" + FormatDate(periodStart)
		}
		if err := Enqueue(ctx, tx, ws, kind, dedupe, map[string]string{
			"plan_name": spec.Name, "cycle": cycleLabel(cycle), "amount": amountLabel(currency, total, gst),
			"next_renewal": FormatDate(periodEnd), "payment_id": paymentID,
			"monthly_emails": groupThousands(spec.MonthlyEmails),
		}); err != nil {
			return "", err
		}
	}
	return prevSubID, nil
}

func insertInvoice(ctx context.Context, tx pgx.Tx, ws, kind, plan, currency string, base, gst, total, extra int, periodKey string, start, end *time.Time, paymentID, status string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO billing_invoices (workspace_id, kind, plan, currency, base_amount_minor, gst_amount_minor, total_amount_minor, extra_emails, period_key, period_start, period_end, razorpay_payment_id, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, NULLIF($12, ''), $13)
		ON CONFLICT DO NOTHING`,
		ws, kind, plan, currency, base, gst, total, extra, periodKey, start, end, paymentID, status)
	return err
}

func canManageBilling(id auth.Identity) bool {
	return id.Role == "super_admin" || id.Scope == auth.FullAccess
}
