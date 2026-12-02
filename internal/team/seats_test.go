// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package team

import (
	"context"
	"errors"
	"testing"

	"forkemail/internal/db/dbtest"

	"github.com/jackc/pgx/v5"
)

func TestSeatLimitsCountPendingInvites(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	workspace := dbtest.Workspace(t, pool, "free", 0)
	dbtest.Exec(t, pool, `
        INSERT INTO users (workspace_id, name, email, password_hash, role)
        VALUES ($1, 'Owner', $1::uuid::text || '@example.test', 'test', 'super_admin')
    `, workspace)
	check := func(email string, invites bool, want error) {
		t.Helper()
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			limit, err := lockTeam(ctx, tx, workspace)
			if err != nil {
				return err
			}
			return checkSeats(ctx, tx, workspace, limit, email, invites)
		})
		if !errors.Is(err, want) {
			t.Fatalf("seat check for %s = %v, want %v", email, err, want)
		}
	}
	check("new@example.test", true, errTeamLimit)
	dbtest.Exec(t, pool, "UPDATE workspaces SET plan = 'starter' WHERE id = $1", workspace)
	check("new@example.test", true, nil)
	dbtest.Exec(t, pool, `
        INSERT INTO team_invites (workspace_id, email, role, token_hash, expires_at)
        VALUES ($1, 'new@example.test', 'admin', $1::uuid::text, now() + interval '1 day')
    `, workspace)
	check("another@example.test", true, errTeamLimit)
	check("new@example.test", true, nil)
	check("", false, nil)
	dbtest.Exec(t, pool, "UPDATE workspaces SET plan = 'free' WHERE id = $1", workspace)
	check("", false, errTeamLimit)
}
