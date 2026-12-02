// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/httpx"
	"forkemail/internal/plans"

	"github.com/jackc/pgx/v5"
)

func InvoiceNumber(n int64) string {
	return fmt.Sprintf("FM-%06d", n)
}

func pdfMoney(currency string, minor int) string {
	return currency + " " + strings.TrimLeft(FormatMoney(plans.CurrencyUSD, minor), "$")
}

func (h *Handler) InvoicePDF(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ws := auth.FromContext(r.Context()).WorkspaceID
	var (
		number                          int64
		kind, plan, currency, status    string
		base, gst, total, extra         int
		periodKey, paymentID            *string
		periodStart, periodEnd          *time.Time
		createdAt                       time.Time
		wsName, country, gstin, billing string
	)
	err := h.Pool.QueryRow(r.Context(), `
		SELECT i.invoice_number, i.kind, i.plan, i.currency, i.status, i.base_amount_minor, i.gst_amount_minor,
			i.total_amount_minor, i.extra_emails, i.period_key, i.razorpay_payment_id, i.period_start, i.period_end, i.created_at,
			w.name, w.billing_country, w.gstin,
			COALESCE((SELECT u.email FROM workspace_members m JOIN users u ON u.id = m.user_id
				WHERE m.workspace_id = w.id AND m.role = 'super_admin' ORDER BY m.created_at LIMIT 1), '')
		FROM billing_invoices i JOIN workspaces w ON w.id = i.workspace_id
		WHERE i.id = $1 AND i.workspace_id = $2`, id, ws).Scan(
		&number, &kind, &plan, &currency, &status, &base, &gst, &total, &extra, &periodKey, &paymentID,
		&periodStart, &periodEnd, &createdAt, &wsName, &country, &gstin, &billing)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if status == "failed" {
		httpx.Error(w, http.StatusConflict, "invoice_not_paid")
		return
	}

	seller := h.Cfg.Seller
	title := "INVOICE"
	if currency == plans.CurrencyINR && seller.GSTIN != "" {
		title = "TAX INVOICE"
	}
	from := []string{seller.Name}
	for _, l := range strings.Split(seller.Address, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			from = append(from, l)
		}
	}
	if seller.GSTIN != "" {
		from = append(from, "GSTIN "+seller.GSTIN)
	}
	from = append(from, seller.Email)
	to := []string{wsName}
	if billing != "" {
		to = append(to, billing)
	}
	if country != "" {
		to = append(to, "Country "+country)
	}
	if gstin != "" {
		to = append(to, "GSTIN "+gstin)
	}

	spec := plans.For(plan)
	period := ""
	if periodStart != nil && periodEnd != nil {
		period = "Service period " + FormatDate(periodStart) + " to " + FormatDate(periodEnd)
	}
	var line invoiceLine
	switch kind {
	case "overage":
		units, _, _, _ := plans.OverageCharge(plan, currency, extra)
		key := ""
		if periodStart != nil {
			key = periodStart.UTC().Format("2006-01")
		}
		if periodKey != nil {
			key = *periodKey
		}
		line = invoiceLine{
			Description: "Forke Mail extra emails",
			Detail:      fmt.Sprintf("%s extra emails (%d x 1,000) on the %s plan, %s", groupThousands(extra), units, spec.Name, key),
		}
	case "dedicated_ip":
		line = invoiceLine{Description: "Forke Mail dedicated IP add-on (monthly)", Detail: period}
	default:
		cycle := "monthly"
		if periodStart != nil && periodEnd != nil && periodEnd.Sub(*periodStart) > 40*24*time.Hour {
			cycle = "yearly"
		}
		line = invoiceLine{Description: fmt.Sprintf("Forke Mail %s plan (%s)", spec.Name, cycle), Detail: period}
	}
	line.Amount = pdfMoney(currency, base)

	doc := invoiceDoc{
		Title:    title,
		Number:   InvoiceNumber(number),
		Date:     FormatDate(&createdAt),
		Status:   strings.ToUpper(status),
		From:     from,
		BillTo:   to,
		Lines:    []invoiceLine{line},
		Subtotal: pdfMoney(currency, base),
		Total:    pdfMoney(currency, total),
		Footer:   "Computer-generated invoice from " + seller.Name + ". Questions: " + seller.Email,
	}
	if gst > 0 {
		doc.TaxLabel = fmt.Sprintf("GST (%d%%)", plans.IndiaGSTRate)
		doc.Tax = pdfMoney(currency, gst)
	}
	if paymentID != nil {
		doc.PaymentID = *paymentID
	}
	pdf := renderInvoicePDF(doc)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="forke-mail-invoice-`+doc.Number+`.pdf"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(pdf)
}
