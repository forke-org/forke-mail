// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/db/dbtest"
	"forkemail/internal/workspaces"
)

type addonClient struct {
	Client
	paymentLinks
}

func TestPrepaidAddonCheckout(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "starter", 0)
	dbtest.Exec(t, pool, `
        UPDATE workspaces SET razorpay_subscription_id = 'sub_order', subscription_status = 'active',
            current_period_end = now() + interval '30 days', billing_currency = 'INR' WHERE id = $1`, ws)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/payment_links" {
			t.Errorf("unexpected Razorpay request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var body struct {
			Amount   int    `json:"amount"`
			Currency string `json:"currency"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Amount != 21000 || body.Currency != "INR" {
			t.Errorf("unexpected purchase amount: %+v (%v)", body, err)
		}
		_, _ = io.WriteString(w, `{"id":"plink_addon","short_url":"https://rzp.io/i/addon","amount":21000,"currency":"INR"}`)
	}))
	defer server.Close()
	client := NewRazorpayClient("test-key", "test-secret")
	client.BaseURL = server.URL
	h := Handler{Pool: pool, BaseURL: "https://mail.forke.space", Client: &addonClient{Client: &mockClient{}, paymentLinks: client}}
	buy := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/billing/email-addons", strings.NewReader(body))
		r = r.WithContext(auth.WithIdentity(ctx, auth.Identity{WorkspaceID: ws, UserID: "owner", Role: "super_admin"}))
		h.BuyEmails(w, r)
		return w
	}
	_, end := addonMonth(time.Now())
	if time.Until(end) < 5*time.Minute {
		t.Skip("purchase window is closing")
	}
	if w := buy(`{"blocks":5}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "email_addon_limit") {
		t.Fatalf("over cap: %d %s", w.Code, w.Body.String())
	}
	if w := buy(`{"blocks":3}`); w.Code != http.StatusCreated {
		t.Fatalf("buy: %d %s", w.Code, w.Body.String())
	}
	if w := buy(`{"blocks":2}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "email_addon_payment_pending") {
		t.Fatalf("parallel checkout: %d %s", w.Code, w.Body.String())
	}
	if credits, err := workspaces.PurchasedEmails(ctx, pool, ws); err != nil || credits != 0 {
		t.Fatalf("pending credits = %d, error = %v", credits, err)
	}
	var link paymentLink
	if err := json.Unmarshal([]byte(`{"id":"plink_addon","status":"paid","amount":21000,"amount_paid":21000,"currency":"INR","payments":[{"payment_id":"pay_addon","status":"captured","amount":21000}]}`), &link); err != nil {
		t.Fatal(err)
	}
	link.AmountPaid--
	if err := settleEmailAddon(ctx, pool, link); err == nil {
		t.Fatal("accepted mismatched payment")
	}
	link.AmountPaid++
	for range 2 {
		if err := settleEmailAddon(ctx, pool, link); err != nil {
			t.Fatal(err)
		}
	}
	if credits, err := workspaces.PurchasedEmails(ctx, pool, ws); err != nil || credits != 3000 {
		t.Fatalf("paid credits = %d, error = %v", credits, err)
	}
	if got := dbtest.QueryString(t, pool, `SELECT count(*)::text FROM billing_invoices WHERE workspace_id = $1 AND razorpay_payment_id = 'pay_addon'`, ws); got != "1" {
		t.Fatalf("invoice count = %s", got)
	}
	if w := buy(`{"blocks":2}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "email_addon_limit") {
		t.Fatalf("cumulative cap: %d %s", w.Code, w.Body.String())
	}
	dbtest.Exec(t, pool, `UPDATE billing_email_addons SET month_start = month_start - interval '1 month' WHERE workspace_id = $1`, ws)
	if credits, err := workspaces.PurchasedEmails(ctx, pool, ws); err != nil || credits != 0 {
		t.Fatalf("expired credits = %d, error = %v", credits, err)
	}
}
