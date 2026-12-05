// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).

package access

import (
	"net/http"

	"forkemail/internal/httpx"
)

const activationQuery = `
	WITH cohort AS (
		SELECT workspace_id, min(joined_at) AS joined_at
		FROM access_requests
		JOIN workspaces ON workspaces.id = access_requests.workspace_id
		WHERE access_requests.status = 'joined' AND NOT workspaces.platform
		GROUP BY workspace_id
		HAVING min(joined_at) >= now() - interval '30 days'
		   AND min(joined_at) <= now() - interval '7 days'
	)
	SELECT count(*), count(*) FILTER (WHERE
		EXISTS (SELECT 1 FROM transactional_messages AS message
			WHERE message.workspace_id = cohort.workspace_id AND message.status = 'sent'
				AND message.sent_at >= cohort.joined_at AND message.sent_at < cohort.joined_at + interval '7 days')
		OR EXISTS (SELECT 1 FROM email_recipients AS recipient
			WHERE recipient.workspace_id = cohort.workspace_id
				AND recipient.sent_at >= cohort.joined_at AND recipient.sent_at < cohort.joined_at + interval '7 days')
	)
	FROM cohort
`

func (p *Platform) Activation(w http.ResponseWriter, r *http.Request) {
	var joined, activated int
	if err := p.Pool.QueryRow(r.Context(), activationQuery).Scan(&joined, &activated); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"joined": joined, "activated": activated})
}
