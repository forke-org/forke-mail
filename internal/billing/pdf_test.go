// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"bytes"
	"os"
	"testing"
)

func TestRenderInvoicePDF(t *testing.T) {
	pdf := renderInvoicePDF(invoiceDoc{
		Title: "TAX INVOICE", Number: "FM-000042", Date: "2 Dec 2026", Status: "PAID",
		From:     []string{"Forke", "Registered business address", "support@forke.space"},
		BillTo:   []string{"Razorpay Review", "owner@example.com", "Country IN", "GSTIN 22AAAAA0000A1Z5"},
		Lines:    []invoiceLine{{Description: "Forke Mail Team plan (monthly)", Detail: "Service period 2 Dec 2026 to 2 Jan 2027", Amount: "INR 1,500.00"}},
		Subtotal: "INR 1,500.00", TaxLabel: "GST (18%)", Tax: "INR 270.00", Total: "INR 1,770.00",
		PaymentID: "pay_Q8x2Lm4Tz9", Footer: "Computer-generated invoice from Forke. Questions: support@forke.space",
	})
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatal("not a PDF")
	}
	if !bytes.Contains(pdf, []byte("(FM-000042)")) {
		t.Fatal("invoice number missing")
	}
	if out := os.Getenv("INVOICE_PDF_OUT"); out != "" {
		_ = os.WriteFile(out, pdf, 0o644)
	}
}
