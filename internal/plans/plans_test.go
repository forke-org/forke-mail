// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package plans

import "testing"

func TestPricingAndGST(t *testing.T) {
	ChargeIndiaGST = true
	defer func() { ChargeIndiaGST = false }()
	cases := []struct {
		plan, cycle, currency string
		base, gst, total      int
	}{
		{PlanStarter, CycleMonthly, CurrencyINR, 70000, 12600, 82600},
		{PlanStarter, CycleYearly, CurrencyINR, 700000, 126000, 826000},
		{PlanPro, CycleMonthly, CurrencyINR, 150000, 27000, 177000},
		{PlanPro, CycleYearly, CurrencyINR, 1500000, 270000, 1770000},
		{PlanScale, CycleMonthly, CurrencyINR, 750000, 135000, 885000},
		{PlanScale, CycleYearly, CurrencyINR, 7500000, 1350000, 8850000},
		{PlanStarter, CycleMonthly, CurrencyUSD, 700, 0, 700},
		{PlanPro, CycleYearly, CurrencyUSD, 15000, 0, 15000},
		{PlanScale, CycleMonthly, CurrencyUSD, 7500, 0, 7500},
	}
	for _, tc := range cases {
		base, gst, total := Price(tc.plan, tc.cycle, tc.currency)
		if base != tc.base || gst != tc.gst || total != tc.total {
			t.Fatalf("%s/%s/%s = (%d,%d,%d), want (%d,%d,%d)", tc.plan, tc.cycle, tc.currency, base, gst, total, tc.base, tc.gst, tc.total)
		}
	}
}

func TestOverageCharge(t *testing.T) {
	ChargeIndiaGST = true
	defer func() { ChargeIndiaGST = false }()
	units, base, gst, total := OverageCharge(PlanPro, CurrencyINR, 2500)
	if units != 3 || base != 21000 || gst != 3780 || total != 24780 {
		t.Fatalf("INR overage = (%d,%d,%d,%d)", units, base, gst, total)
	}
	units, base, gst, total = OverageCharge(PlanStarter, CurrencyUSD, 1001)
	if units != 2 || base != 140 || gst != 0 || total != 140 {
		t.Fatalf("USD overage = (%d,%d,%d,%d)", units, base, gst, total)
	}
	units, base, _, _ = OverageCharge(PlanFree, CurrencyUSD, 500)
	if units != 0 || base != 0 {
		t.Fatalf("free plan should not allow overage")
	}
}

func TestMonthlyCeiling(t *testing.T) {
	cases := map[string]int{PlanFree: 3000, PlanStarter: 40000, PlanPro: 120000, PlanScale: 400000}
	for plan, want := range cases {
		if got := For(plan).MonthlyCeiling(); got != want {
			t.Errorf("%s ceiling = %d, want %d", plan, got, want)
		}
	}
}

func TestNoGSTWhenNotRegistered(t *testing.T) {
	ChargeIndiaGST = false
	base, gst, total := Price(PlanStarter, CycleMonthly, CurrencyINR)
	if base != 70000 || gst != 0 || total != 70000 || GSTRate() != 0 {
		t.Fatalf("got (%d,%d,%d) rate %d, want (70000,0,70000) rate 0", base, gst, total, GSTRate())
	}
}
