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
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultRazorpayBaseURL = "https://api.razorpay.com/v1"

type Subscription struct {
	ID           string            `json:"id"`
	PlanID       string            `json:"plan_id"`
	CustomerID   string            `json:"customer_id"`
	Status       string            `json:"status"`
	CurrentStart int64             `json:"current_start"`
	CurrentEnd   int64             `json:"current_end"`
	ChargeAt     int64             `json:"charge_at"`
	Notes        map[string]string `json:"notes"`
}

type Client interface {
	CreateCustomer(ctx context.Context, name, email string) (string, error)
	CreateSubscription(ctx context.Context, planID, customerID string, totalCount int, notes map[string]string) (Subscription, error)
	FetchSubscription(ctx context.Context, subID string) (Subscription, error)
	CancelSubscription(ctx context.Context, subID string, atCycleEnd bool) (Subscription, error)
	CreateAddon(ctx context.Context, subID, name string, amountMinor int, currency, description string) (string, error)
}

type RazorpayClient struct {
	KeyID     string
	KeySecret string
	BaseURL   string
	HTTP      *http.Client
}

func NewRazorpayClient(keyID, keySecret string) *RazorpayClient {
	return &RazorpayClient{
		KeyID:     keyID,
		KeySecret: keySecret,
		BaseURL:   defaultRazorpayBaseURL,
		HTTP:      &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *RazorpayClient) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = defaultRazorpayBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.KeyID, c.KeySecret)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var apiErr struct {
			Error struct {
				Code        string `json:"code"`
				Description string `json:"description"`
			} `json:"error"`
		}
		_ = json.Unmarshal(respBytes, &apiErr)
		if apiErr.Error.Description != "" {
			return fmt.Errorf("razorpay %s (%d): %s", apiErr.Error.Code, res.StatusCode, apiErr.Error.Description)
		}
		return fmt.Errorf("razorpay http %d: %s", res.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

func (c *RazorpayClient) CreateCustomer(ctx context.Context, name, email string) (string, error) {
	payload := map[string]any{
		"name":          name,
		"email":         email,
		"fail_existing": "0",
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/customers", payload, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *RazorpayClient) CreateSubscription(ctx context.Context, planID, customerID string, totalCount int, notes map[string]string) (Subscription, error) {
	payload := map[string]any{
		"plan_id":         planID,
		"total_count":     totalCount,
		"quantity":        1,
		"customer_notify": 1,
		"notes":           notes,
	}
	if customerID != "" {
		payload["customer_id"] = customerID
	}
	var sub Subscription
	err := c.do(ctx, http.MethodPost, "/subscriptions", payload, &sub)
	return sub, err
}

func (c *RazorpayClient) FetchSubscription(ctx context.Context, subID string) (Subscription, error) {
	var sub Subscription
	err := c.do(ctx, http.MethodGet, "/subscriptions/"+subID, nil, &sub)
	return sub, err
}

func (c *RazorpayClient) CancelSubscription(ctx context.Context, subID string, atCycleEnd bool) (Subscription, error) {
	flag := 0
	if atCycleEnd {
		flag = 1
	}
	var sub Subscription
	err := c.do(ctx, http.MethodPost, "/subscriptions/"+subID+"/cancel", map[string]int{"cancel_at_cycle_end": flag}, &sub)
	return sub, err
}

func (c *RazorpayClient) CreateAddon(ctx context.Context, subID, name string, amountMinor int, currency, description string) (string, error) {
	payload := map[string]any{
		"item": map[string]any{
			"name":        name,
			"amount":      amountMinor,
			"currency":    currency,
			"description": description,
		},
		"quantity": 1,
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/subscriptions/"+subID+"/addons", payload, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// VerifyCheckoutSignature validates HMAC-SHA256(razorpay_payment_id + "|" + razorpay_subscription_id, keySecret).
func VerifyCheckoutSignature(paymentID, subscriptionID, signature, keySecret string) bool {
	if paymentID == "" || subscriptionID == "" || signature == "" || keySecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(keySecret))
	mac.Write([]byte(paymentID + "|" + subscriptionID))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(signature))))
}

// VerifyWebhookSignature validates X-Razorpay-Signature against the raw webhook request body.
func VerifyWebhookSignature(rawBody []byte, signature, webhookSecret string) bool {
	if len(rawBody) == 0 || signature == "" || webhookSecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(signature))))
}
