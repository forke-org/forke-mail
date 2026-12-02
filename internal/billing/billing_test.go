// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"forkemail/internal/auth"
	"forkemail/internal/config"
	"forkemail/internal/db/dbtest"
	"forkemail/internal/plans"
)

func signHMAC(payload, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestSignatures(t *testing.T) {
	secret := "test_secret_123"
	sig := signHMAC("pay_abc|sub_123", secret)
	if !VerifyCheckoutSignature("pay_abc", "sub_123", sig, secret) {
		t.Fatal("expected valid checkout signature")
	}
	if VerifyCheckoutSignature("pay_abc", "sub_999", sig, secret) {
		t.Fatal("expected tampered checkout signature to fail")
	}

	body := []byte(`{"event":"subscription.activated"}`)
	wsig := signHMAC(string(body), "wh_sec")
	if !VerifyWebhookSignature(body, wsig, "wh_sec") {
		t.Fatal("expected valid webhook signature")
	}
	if VerifyWebhookSignature(body, "bad", "wh_sec") {
		t.Fatal("expected invalid webhook signature to fail")
	}
}

func TestWebhookIdempotencyAndActivation(t *testing.T) {
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "pro", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET trial_ends_at = now() + interval '14 days' WHERE id = $1`, ws)

	secret := "wh_test_secret"
	payload := `{
		"event": "subscription.activated",
		"payload": {
			"subscription": {
				"entity": {
					"id": "sub_test_1",
					"plan_id": "plan_test_1",
					"status": "active",
					"current_start": 1796000000,
					"current_end": 1798592000,
					"notes": {"workspace_id": "` + ws + `", "plan": "pro", "cycle": "monthly", "currency": "INR", "kind": "subscription"}
				}
			},
			"payment": {"entity": {"id": "pay_test_1"}}
		}
	}`
	sig := signHMAC(payload, secret)
	wh := &Webhook{Pool: pool, WebhookSecret: secret}

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/razorpay", bytes.NewBufferString(payload))
		req.Header.Set("X-Razorpay-Signature", sig)
		req.Header.Set("X-Razorpay-Event-Id", "evt_unique_1")
		rec := httptest.NewRecorder()
		wh.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %d status %d: %s", i, rec.Code, rec.Body.String())
		}
	}

	if got := dbtest.QueryString(t, pool, `SELECT plan || ':' || billing_currency || ':' || subscription_status FROM workspaces WHERE id = $1`, ws); got != "pro:INR:active" {
		t.Fatalf("workspace state = %s", got)
	}
	if got := dbtest.QueryString(t, pool, `SELECT COUNT(*)::text FROM billing_invoices WHERE workspace_id = $1`, ws); got != "1" {
		t.Fatalf("invoice count = %s, want 1", got)
	}
}

func TestTrialExpiryAndOverageBilling(t *testing.T) {
	plans.ChargeIndiaGST = true
	defer func() { plans.ChargeIndiaGST = false }()
	pool := dbtest.Pool(t)
	wsTrial := dbtest.Workspace(t, pool, "pro", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET trial_ends_at = now() - interval '1 hour' WHERE id = $1`, wsTrial)

	wsScale := dbtest.Workspace(t, pool, "scale", 0)
	dbtest.Exec(t, pool, `UPDATE workspaces SET billing_currency = 'INR' WHERE id = $1`, wsScale)
	now := time.Now().UTC()
	prev := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 5)
	dbtest.Exec(t, pool, `INSERT INTO usage_daily (workspace_id, date, sent_count) VALUES ($1, $2::date, 202500)`, wsScale, prev.Format("2006-01-02"))

	runner := Runner{Pool: pool}
	if err := runner.ExpireTrials(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := dbtest.QueryString(t, pool, `SELECT plan || ':' || daily_limit::text FROM workspaces WHERE id = $1`, wsTrial); got != "free:100" {
		t.Fatalf("expired trial state = %s", got)
	}
	if err := runner.BillPreviousMonthOverages(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	// 2,500 extra emails = 3 units * Rs 70 = Rs 210 + 18% GST = Rs 247.80 (24780 paise)
	if got := dbtest.QueryString(t, pool, `SELECT extra_emails::text || ':' || total_amount_minor::text FROM billing_invoices WHERE workspace_id = $1 AND kind = 'overage'`, wsScale); got != "2500:24780" {
		t.Fatalf("overage invoice = %s", got)
	}
	if got := plans.For(plans.PlanScale).MaxWebhooks; got != 20 {
		t.Fatalf("scale max webhooks = %d", got)
	}
}

type mockClient struct {
	sub Subscription
}

func (m *mockClient) CreateCustomer(_ context.Context, _, _ string) (string, error) {
	return "cust_mock_1", nil
}
func (m *mockClient) CreateSubscription(_ context.Context, planID, customerID string, _ int, notes map[string]string) (Subscription, error) {
	m.sub = Subscription{ID: "sub_mock_1", PlanID: planID, CustomerID: customerID, Status: "created", Notes: notes}
	return m.sub, nil
}
func (m *mockClient) FetchSubscription(_ context.Context, _ string) (Subscription, error) {
	s := m.sub
	s.Status = "active"
	s.CurrentStart = 1796000000
	s.CurrentEnd = 1798592000
	return s, nil
}
func (m *mockClient) CancelSubscription(_ context.Context, subID string, _ bool) (Subscription, error) {
	return Subscription{ID: subID, Status: "cancelled"}, nil
}
func (m *mockClient) CreateAddon(_ context.Context, _, _ string, _ int, _, _ string) (string, error) {
	return "ao_mock_1", nil
}

func TestSubscribeAndVerifyHandler(t *testing.T) {
	plans.ChargeIndiaGST = true
	defer func() { plans.ChargeIndiaGST = false }()
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "free", 0)
	h := &Handler{
		Pool: pool,
		Cfg: config.Razorpay{
			KeyID:     "rzp_test_key",
			KeySecret: "rzp_test_secret",
			Plans:     map[string]string{"pro:monthly:INR": "plan_pro_inr"},
		},
		Client: &mockClient{},
	}

	withAuth := func(req *http.Request) *http.Request {
		return req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{WorkspaceID: ws, Role: "super_admin"}))
	}

	subReq := withAuth(httptest.NewRequest(http.MethodPost, "/api/billing/subscribe", bytes.NewBufferString(`{"plan":"pro","cycle":"monthly","currency":"INR","country":"IN"}`)))
	subRec := httptest.NewRecorder()
	h.Subscribe(subRec, subReq)
	if subRec.Code != http.StatusOK {
		t.Fatalf("subscribe %d: %s", subRec.Code, subRec.Body.String())
	}
	var subResp struct {
		SubscriptionID string `json:"subscription_id"`
		BaseAmount     int    `json:"base_amount"`
		GSTAmount      int    `json:"gst_amount"`
		TotalAmount    int    `json:"total_amount"`
	}
	if err := json.Unmarshal(subRec.Body.Bytes(), &subResp); err != nil {
		t.Fatal(err)
	}
	if subResp.BaseAmount != 150000 || subResp.GSTAmount != 27000 || subResp.TotalAmount != 177000 {
		t.Fatalf("unexpected INR+GST amounts: %+v", subResp)
	}

	sig := signHMAC("pay_mock_1|"+subResp.SubscriptionID, "rzp_test_secret")
	verBody := `{"razorpay_payment_id":"pay_mock_1","razorpay_subscription_id":"` + subResp.SubscriptionID + `","razorpay_signature":"` + sig + `"}`
	verReq := withAuth(httptest.NewRequest(http.MethodPost, "/api/billing/verify", bytes.NewBufferString(verBody)))
	verRec := httptest.NewRecorder()
	h.Verify(verRec, verReq)
	if verRec.Code != http.StatusOK {
		t.Fatalf("verify %d: %s", verRec.Code, verRec.Body.String())
	}

	if got := dbtest.QueryString(t, pool, `SELECT plan || ':' || billing_currency || ':' || subscription_status FROM workspaces WHERE id = $1`, ws); got != "pro:INR:active" {
		t.Fatalf("workspace after verify = %s", got)
	}
}

func TestDetectCountry(t *testing.T) {
	reqIN := httptest.NewRequest(http.MethodGet, "/api/public/pricing", nil)
	reqIN.Header.Set("CF-IPCountry", "IN")
	if got := DetectCountry(reqIN); got != "IN" {
		t.Fatalf("CF-IPCountry IN = %q", got)
	}
	reqUS := httptest.NewRequest(http.MethodGet, "/api/public/pricing", nil)
	reqUS.Header.Set("CF-IPCountry", "US")
	if got := DetectCountry(reqUS); got != "US" {
		t.Fatalf("CF-IPCountry US = %q", got)
	}
	reqLang := httptest.NewRequest(http.MethodGet, "/api/public/pricing", nil)
	reqLang.Header.Set("Accept-Language", "en-IN,en;q=0.9")
	if got := DetectCountry(reqLang); got != "IN" {
		t.Fatalf("Accept-Language en-IN = %q", got)
	}
}
