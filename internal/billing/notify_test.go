// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import "testing"

func TestFormatMoney(t *testing.T) {
	cases := map[string]struct {
		currency string
		minor    int
	}{
		"₹826.00":     {"INR", 82600},
		"₹17,700.00":  {"INR", 1770000},
		"₹123,456.78": {"INR", 12345678},
		"$7.00":       {"USD", 700},
		"$0.70":       {"USD", 70},
	}
	for want, c := range cases {
		if got := FormatMoney(c.currency, c.minor); got != want {
			t.Errorf("FormatMoney(%s, %d) = %q, want %q", c.currency, c.minor, got, want)
		}
	}
}

func TestTemplateFor(t *testing.T) {
	if got := TemplateFor(NoticePaymentFailed); got != "billing-payment-failed" {
		t.Fatalf("TemplateFor = %q", got)
	}
}
