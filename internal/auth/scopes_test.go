// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package auth

import "testing"

func TestScopeTable(t *testing.T) {
	cases := []struct {
		scope, route string
		want         bool
	}{
		{SuperAdmin, "POST /api/keys", true},
		{Admin, "POST /api/keys", false},
		{Admin, "GET /api/keys", false},
		{Admin, "POST /api/auth/logout", true},
		{FullAccess, "POST /api/auth/logout", false},
		{FullAccess, "POST /api/keys", false},
		{SendingAccess, "GET /api/keys", false},
		{SendingAccess, "POST /api/contacts/import", true},
		{SendingAccess, "POST /api/emails/{id}/send", true},
		{SendingAccess, "GET /api/contacts", false},
		{SendingAccess, "DELETE /api/contacts/{id}", false},
		{FullAccess, "GET /api/contacts", true},
		{FullAccess, "GET /api/unknown", false},
		{SendingAccess, "GET /api/unknown", false},
		{FullAccess, "PUT /api/me", false},
		{"", "GET /api/me", false},
		{FullAccess, "POST /api/domains", true},
		{SuperAdmin, "POST /api/domains", true},
		{Admin, "POST /api/domains", false},
		{Admin, "GET /api/domains", true},
		{Admin, "DELETE /api/suppressions/{id}", false},
		{Admin, "POST /api/suppressions", true},
		{Admin, "POST /api/emails/{id}/send", true},
		{Admin, "POST /api/transactional", true},
		{SendingAccess, "POST /api/domains", false},
		{SendingAccess, "GET /api/domains", false},
		{FullAccess, "DELETE /api/suppressions/{id}", true},
		{SendingAccess, "DELETE /api/suppressions/{id}", false},
		{SendingAccess, "POST /api/suppressions/import", false},
		{SendingAccess, "POST /api/transactional", true},
		{SendingAccess, "GET /api/transactional/{id}", true},
		{SendingAccess, "GET /api/transactional", false},
		{SendingAccess, "GET /api/transactional/stats", false},
		{FullAccess, "GET /api/transactional/stats", true},
		{SuperAdmin, "POST /api/billing/subscribe", true},
		{Admin, "GET /api/billing", true},
		{Admin, "POST /api/billing/subscribe", false},
		{SendingAccess, "GET /api/billing", false},
	}
	for _, c := range cases {
		if got := Allowed(c.scope, c.route); got != c.want {
			t.Errorf("Allowed(%q, %q) = %v, want %v", c.scope, c.route, got, c.want)
		}
	}
}
