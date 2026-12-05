---
name: forke-mail
description: Send and manage email with Forke Mail. Use when integrating transactional email (welcome, OTPs, password resets, receipts), templates, broadcasts, webhooks, contacts, workflows, domains, or migrating from Resend, SendGrid, Postmark, or Amazon SES.
---

# Forke Mail

Forke Mail is an email platform for developers and AI agents at `https://mail.forke.space`. Transactional email, broadcasts, templates, contacts, events, segments, workflows, webhooks, a CLI, and an MCP server share one workspace and sending allowance.

## Choose the right interface

- **HTTP API (`https://mail.forke.space/api`):** Use inside application backends (`fetch`, server actions, workers, cron jobs). Authenticate with `Authorization: Bearer $FORKE_MAIL_API_KEY`.
- **MCP server (`https://mail.forke.space/mcp`):** Use when an AI coding agent or assistant is setting up domains, inspecting deliveries, managing templates, or sending a test email interactively. Risky actions require chat confirmation via `confirm_token`.
- **CLI (`forke-mail`):** Use for terminal workflows, `forke-mail init`, local stdio MCP (`forke-mail mcp`), and scripted test sends.

## Non-negotiable rules

- Read `FORKE_MAIL_API_KEY` from the environment. Never hard-code, log, or commit keys; ensure `.env` is in `.gitignore`.
- Never send email or expose `FORKE_MAIL_API_KEY` from client-side browser code.
- Use a **test key** (`fm_test_…`) during development and CI. Test sends run full validation and appear in Deliveries with `status: "test"`, never deliver to real inboxes, never require a verified domain, and consume zero credits.
- Switch to a **live key** (`fm_live_…`) only in production after verifying your sending domain (`POST /api/domains` + DNS check).
- Always pass an `Idempotency-Key` header on `POST /api/transactional` built from the business event (e.g. `welcome/${userId}`, `receipt/${orderId}`). Retries within 24 hours replay the original response without sending twice. Reusing the same key with a different payload returns `409 idempotency_key_reused`.
- Keep transactional and marketing templates separated (`kind: "transactional"` vs `"marketing"`). Marketing broadcasts must keep `{{unsubscribe_url}}`.

## Send transactional email

```ts
const response = await fetch('https://mail.forke.space/api/transactional', {
  method: 'POST',
  headers: {
    Authorization: `Bearer ${process.env.FORKE_MAIL_API_KEY}`,
    'Content-Type': 'application/json',
    'Idempotency-Key': `welcome/${user.id}`,
  },
  body: JSON.stringify({
    to: user.email,
    from_name: 'Acme',
    from_address: 'hi@acme.com',
    template: 'welcome',
    data: { name: user.name },
  }),
})

if (!response.ok) {
  const err = await response.json().catch(() => ({ error: 'unknown_error' }))
  throw new Error(`Forke Mail (${response.status}): ${err.error}`)
}

const message = await response.json()
```

### Templates and variables

- Create reusable templates via `POST /api/templates` with `name`, `kind` (`transactional` or `marketing`), `subject`, and `html`/`text`.
- Use `{{name}}` for HTML-escaped variables, `{{{html}}}` for raw HTML, and `{{date}}` for today's date.
- Send by `template` (name) or `template_id` (UUID) with `data`.

## Domains and DNS verification

1. Add a sending domain (`POST /api/domains` with `{"name": "acme.com", "kind": "domain"}`) to receive DKIM CNAMEs, SPF, and DMARC records.
2. Inspect exact live DNS propagation with `GET /api/domains/{id}/dns`.
3. Trigger verification with `POST /api/domains/{id}/verify`.

## Webhooks and error handling

- Register HTTPS webhook endpoints with `POST /api/webhooks` for events such as `email.delivered`, `email.bounced`, `email.complained`, `email.opened`, and `email.clicked`. Store the one-time signing secret securely and verify HMAC signatures on incoming payloads.
- Handle standard `{"error": "snake_case_code"}` errors:
  - `401`: missing or revoked key.
  - `402` (`trial_quota_exceeded` / plan limit): out of sending allowance.
  - `409` (`idempotency_key_reused` / `identity_taken`): conflicting idempotency payload or duplicate identity.
  - `422` (`from_domain_not_verified` / `recipient_suppressed`): unverified live sender or suppressed recipient.
  - `429`: rate limit exceeded; respect the `Retry-After` header.

## Verify your integration

1. Confirm `FORKE_MAIL_API_KEY` starts with `fm_test_` in local `.env` and `.env` is gitignored.
2. Send one test email via `POST /api/transactional` and verify HTTP `202` with `status: "test"` (or `GET /api/transactional/{id}`).
3. Confirm retries with the same `Idempotency-Key` return `200` with `Idempotent-Replayed: true`.
4. Before going live, confirm the production domain shows `verified` via `GET /api/domains` and production env uses an `fm_live_` key.

## Discovery resources

- OpenAPI spec: `https://mail.forke.space/openapi.json`
- Full guide: `https://mail.forke.space/llms-full.txt`
- Compact index: `https://mail.forke.space/llms.txt`
- Setup prompt: `https://mail.forke.space/setup-prompt.md`
- Public pricing: `https://mail.forke.space/api/public/pricing`
- Service status: `https://status.forke.space/status.json`
