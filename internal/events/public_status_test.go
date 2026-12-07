// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package events

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"forkemail/internal/db/dbtest"
)

func TestPublicStatusWindows(t *testing.T) {
	pool := dbtest.Pool(t)
	ws := dbtest.Workspace(t, pool, "paid", 0)
	dbtest.Exec(t, pool, `
		INSERT INTO transactional_messages (workspace_id, request_hash, fingerprint, to_address, from_address, subject, status, sent_at)
		SELECT $1, age, age, 'recipient@example.com', 'sender@example.com', 'Fixture', 'sent', now() - age::interval
		FROM unnest(ARRAY['1 hour', '10 days', '60 days', '120 days']) AS ages(age)`, ws)
	dbtest.Exec(t, pool, `
		INSERT INTO transactional_messages (workspace_id, request_hash, fingerprint, to_address, from_address, subject, status, sent_at)
		VALUES ($1, 'test', 'test', 'recipient@example.com', 'sender@example.com', 'Fixture', 'test', now())`, ws)

	w := httptest.NewRecorder()
	(&PublicStatus{Pool: pool}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/public/status", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body)
	}
	var report statusReport
	if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"24h": 1, "7d": 1, "30d": 2, "90d": 3, "all": 4} {
		if got := report.Windows[name].Sent; got != want {
			t.Errorf("%s sent = %d, want %d", name, got, want)
		}
	}
}
