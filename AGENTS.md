# AGENTS.md

This file gives AI coding agents and new contributors the context they need without reading the whole codebase. `README.md` covers setup and operation for humans; this file covers architecture, invariants and conventions. Keep it accurate when you change behaviour.

## What this is

Forke Mail is a multi-tenant email service with two sending paths: broadcasts (campaigns) and transactional (one-to-one API sends).

- **Tenancy.** A workspace (tenant) has users, API keys, contacts, tags, suppressions, sending identities, campaigns, and emails inside campaigns.
- **Launch.** Launching an email snapshots its audience into per-recipient rows.
- **Sending.** A background worker sends each recipient through a `Sender`: `log` locally, `smtp` (OCI Email Delivery or any relay) or Amazon SES in production.
- **Sign-in.** There is no public sign-up. Forke admins sign in with their Forke credentials (`internal/forke` reads Forke's `admins` table); `super_admin` and `admin` become session scopes.
- **App API.** `/api/forke-mail/*` (`internal/compatapi`) exposes a small, simple API (emails, audiences, contacts, broadcasts) translated onto the native handlers. Forke's apps use it with one key.
- **Transactional.** `POST /api/transactional` accepts one message, checks idempotency and dedupe, and hands it to a priority dispatcher that preempts broadcast lanes on the shared SES limiter.
- **Feedback.** SES delivery, bounce and complaint events arrive over SNS at `/webhooks/ses` and update recipients, suppressions and workspace reputation.

The whole system is one Go binary: API, embedded Next.js static dashboard, unsubscribe pages, tracking endpoints, webhook and background workers. PostgreSQL is the only stateful dependency.

## Commands

```sh
docker compose up -d                                   # Postgres 17 on :5433 (db forkemail + forkemail_test)
(cd frontend && npm ci && npm run build)               # static export to frontend/out (embedded by frontend/frontend.go)
set -a && . ./.env && set +a && go run ./cmd/server    # migrations run on startup
cd frontend && npm run dev                             # dashboard dev server :3000, proxies /api to :8080

TEST_DATABASE_URL="postgres://forkemail:forkemail@localhost:5433/forkemail_test?sslmode=disable" go test ./...
gofmt -l cmd internal migrations frontend              # must print nothing
go vet ./...

go run ./cmd/sescheck                                  # SES account/identity/config-set/topic status
go run ./cmd/sesbootstrap                              # idempotent SES config set + SNS topic + webhook subscription

curl -X POST "localhost:8080/dev/seed?reset=true" -H "X-Seed-Token: $SEED_TOKEN"     # dev only, wipes data
curl -X POST localhost:8080/dev/ses-event -H "X-Seed-Token: $SEED_TOKEN" -d '<SES event JSON>'  # dev only
```

DB-backed tests skip when `TEST_DATABASE_URL` is unset. They create their own workspaces via `dbtest.Workspace` and clean up after themselves, so they are safe to run against a shared test DB.

## Hard rules (project conventions)

1. **No comments anywhere.** This covers `.go`, `.js`, `.css`, `.html` and `.sql`. The only exceptions are the license header at the top of every file (copy it from any existing file in the same language) and tool directives: `//go:embed` and goose's `-- +goose Up/Down`. Make code self-explanatory with names instead.
2. **Keep it simple.** Do not add an ORM, Redis, message brokers or new frameworks. Use plain SQL through pgx v5, chi for routing, `x/time/rate` for limiters, and goose for migrations.
3. **Never edit existing migrations.** Every schema change goes in a new `migrations/0000N_name.sql` with both Up and Down. Postgres auto-names constraints `<table>_<column>_check`; drop and re-add them by those names.
4. **Fix root causes.** No dead code, no speculative abstractions, small files, one concept per file. `deadcode -test ./...` must stay clean.
5. **Secrets never leave the process.** Never log, return or render AWS credentials, API keys, passwords, session tokens, seed tokens or request bodies. The request logger only records the method, route pattern, status, duration, `workspace_id` and `key_prefix`.
6. **Every query is tenant scoped.** Filter by `workspace_id`, and return 404 (never 403) for IDs belonging to another workspace.
7. **Every new authenticated route needs an entry in `internal/auth/scopes.go`.** Unlisted routes are denied.
8. Match the surrounding style. Errors are JSON `{"error":"snake_case_code"}` via `httpx.Error`, and unexpected errors go through `httpx.Internal`, which logs them and returns `internal_error`.

## Repository map

| Path | Responsibility |
|---|---|
| `cmd/server/main.go` | loads config, connects, migrates, picks the sender driver, starts background tasks (worker, sweeper, limiter janitors, and with SES the account monitor and identity poller), graceful shutdown |
| `cmd/server/routes.go` | router: middleware chain, authenticated API group, public group, `/healthz`, `/webhooks/ses` (only when SES is configured), `/dev/*` (development only) |
| `cmd/sesbootstrap`, `cmd/sescheck` | operator CLIs (see README) |
| `cmd/forke-mail` | the public CLI: login, init, send, call, mcp |
| `cmd/registrypublish` | publishes `server.json` to the official MCP Registry as `space.forke/mail` (DNS-verified key in `~/.config/forke/mcp-registry.key`); bump `version` in `server.json` before each publish |
| `internal/mcp`, `internal/oauth` | MCP server, tools, safety gates, discovery files; OAuth authorization server and connected apps |
| `internal/config` | env parsing and validation (`Load`, `LoadAWS`, `ValidateBaseURL`). Startup fails on invalid config |
| `internal/accounts` | `Login` (Forke `Directory` when `FORKE_DATABASE_URL` is set, else local bcrypt users for development), `ForkeWorkspace`/`UpsertAdmin` (link a Forke admin to a local user by `forke_admin_id`), `Passwords.Verify` (Forke or local password re-check), logout, `CreateWorkspace`, `AddVerifiedIdentity`, `CreateUser` |
| `internal/forke` | `Directory` over Forke's database: `Authenticate` (email or username + bcrypt, timing-equalized), `CheckPassword`, `Role` (live role; `ErrInactive` when disabled, uninvited or not an admin role) |
| `internal/relay` | SMTP `Sender` (STARTTLS/TLS/none, PLAIN auth, `classify` reply codes → `sender.Action`), `Build` (MIME with `X-Forke-*` headers, plain text derived from HTML), `Quota` (rolling 24 h + calendar month caps → `Worker.SetLimits`), `Identities` (allow-list from `SMTP_ALLOWED_SENDERS`) |
| `internal/compatapi` | `/api/forke-mail` handlers. They call the native handlers through `delegate` (same identity, rewritten body and path id) and translate errors to `{statusCode,name,message}`. Audiences are tags; broadcasts are emails in a campaign named after the broadcast |
| `internal/auth` | `GenerateKey`/`HashKey` (`fm_live_` + 64 hex, SHA-256, 12-char prefix), sessions (`fm_session` cookie, hashed in `sessions`; users linked to a Forke admin re-read their role through `AdminRoles` on every request and lose all sessions when inactive), `Authenticator.Middleware` (Bearer key first, then cookie; session mutations must pass `httpx.SameOrigin`), `Authorize` + `routeScopes` |
| `internal/httpx` | JSON encode/decode (strict, 1 MB), `PathID`/`ValidID`/`Page`, security headers + CSP, recover, logger, body limit, `SameOrigin`, `TokenMatches` (constant time) |
| `internal/ratelimit` | token-bucket `Store` with a janitor, per-key/per-IP middleware, `FailureGuard` for auth failures, `IPResolver` (`X-Forwarded-For` only from `TRUSTED_PROXY`) |
| `internal/contacts` | contact list/delete, CSV parse (`ParseCSV`, 50k-row cap), `Import` (never reactivates blocked or suppressed contacts; can attach tags and add contacts to a draft email's audience), tags, `Suppress`, suppression handlers |
| `internal/campaigns` | campaign CRUD (a campaign is a named group of emails) |
| `internal/emails` | email CRUD, `Audience` (all / tags / contacts), `audienceMatch` SQL shared by size and `Snapshot`, `checkDomain`, `send` (launch), pause/resume, report, recipients, messages |
| `internal/sender` | `Worker` (per-workspace lanes + global limiter; `AcquireUrgent`/`waitBulk` give transactional sends strict priority, see `priority.go`), `Claim`/`Unclaim` (SKIP LOCKED), `process` (per-recipient send path), `Render` (merge fields, unsubscribe footer and headers; `{{unsubscribe_url}}` in the body replaces the footer), `LogSender` (+ `Simulate` synthetic SES events), `Limits`/idle logic, `RunSweeper` |
| `internal/ses` | `Sender` (SESv2 `SendEmail`, SDK retries off), `Classify` (SES error → `sender.Action`), `Account` (GetAccount every 10 min → `Worker.SetLimits`, `Mode()`), `Identities` (create/get/delete email identity) |
| `internal/sns` | `Message`, `StringToSign`, `Verifier.Verify` (cert URL allowlist `https://sns.<region>.amazonaws.com/…pem`, cert cache, SignatureVersion 1 = SHA1 and 2 = SHA256, topic check), `Verifier.Confirm`. `snstest` has the test signer |
| `internal/feedback` | `Event` (SES event JSON model), `Processor.Handle` (dedupe + apply in one transaction), reputation guard, `Webhook` handler, `DevHandler` |
| `internal/transactional` | `Handler` (send/list/get/stats), `accept` (advisory lock, `Idempotency-Key` replay, 60 s content dedupe, sendable checks, quota reserve, insert), `Dispatcher` (8 workers fed by `Notify` + 1 s poller + stuck sweeper), `process` (recheck, `AcquireUrgent`, render, send, retry/fail), `Tracker` (HMAC open/click tokens, HTML instrumentation), `TrackHandler` (`/t/o/{token}`, `/t/c/{token}`) |
| `internal/domains` | `Verified` (shared from-address check), identity handlers, `ValidName`, `DNSRecords`, `Refresh`/`save` (SES status → local status), `RunPoller` (pending identities every 60 s), `Identities` interface + `Local` (log driver: instantly verified) |
| `internal/events` | `Record` (insert into `email_events`), activity list, dashboard (includes `sending_mode`) |
| `internal/workspaces` | `/api/me`, `Reserve`/`Release` (atomic trial and daily quota), `SendRate` |
| `internal/keys` | API key list/create/rotate/revoke (password required; trial workspaces cannot create `full_access`) |
| `internal/unsub` | `Signer` (HMAC token `base64url(ws:contact:email).base64url(mac)`, strict base64), confirm page + POST (one-click) |
| `internal/seed` | dev seed: Forke (paid, `full_access`), Acme Trial (100), Beta Trial (5) |
| `internal/db` | `Connect`, `Migrate` (goose provider over the embedded FS), `Health`, `Querier`; `dbtest` holds test helpers and fixtures |
| `migrations/` | `00001` workspaces/users/sessions/keys/domains · `00002` contacts/tags/suppressions · `00003` campaigns/emails/audience/recipients · `00004` message_logs/events/usage/webhook_endpoints · `00005` SES columns, pause reasons, suppression source, processed SNS messages · `00006` customer webhook outbox · `00007` transactional_messages, `email_events.message_id`, opened/clicked, nullable `message_logs` targets · `00008` webhook retention · `00009` webhook payloads carry `message_id` · `00010` global `sent_at` indexes for relay quotas · `00011` Forke admin link and roles on `users` · `00012` `emails.reply_to` · … · `00030` status update notifications · `00031` key mode, `test` transactional status, OAuth clients/codes/grants, agent approvals · `00032` drops agent approvals · `00033` billing (Razorpay subscriptions, invoices, webhook events) · `00034` billing_notifications |
| `frontend/` | Next.js 16 pages router in TypeScript, Tailwind CSS v4, static export, React 19, TanStack Table v8, lucide icons. `lib/api.ts` (fetch wrapper + error messages), `lib/session.tsx` (auth state, role flags, upgrade modal), `lib/types.ts` (API shapes), `components/ui.tsx` (design system), `components/Layout.tsx` + `nav.ts` + `CommandMenu.tsx` (app shell), `pages/` (one page per route). Theme tokens live in `styles/globals.css`; `public/theme.js` sets the theme before paint; `public/app.css` styles only the Go preference centre page |

## Data model (key columns only)

- **`workspaces`**
  - `plan` (`paid`|`trial`), `status`, `daily_limit`, `rate_limit_per_sec`, `trial_send_limit`, `trial_sent_count`
  - `sending_paused` + `pause_reason` (`bounce_rate_exceeded`|`complaint_rate_exceeded`). A check constraint keeps them consistent.
- **`users`** (unique `lower(email)`; `role` `super_admin`|`admin`; `forke_admin_id` unique when set; `password_hash` is null for Forke-linked users), **`sessions`** (`token_hash` PK), **`api_keys`** (`scope`, `prefix`, `key_hash`, `revoked_at`).
- **`domains`**: the sending identities.
  - `kind` (`domain`|`email`), `status` (`pending`|`verified`|`failed`), `ses_status`, `dkim_tokens[]`, `verified_at`, `last_checked_at`.
  - `name` is **globally unique** on `lower(name)`, because an SES identity is account-wide.
- **`contacts`**: unique `(workspace_id, lower(email))`. `status` is `active`|`unsubscribed`|`bounced`|`complained`|`invalid`.
- **`tags`**, **`contact_tags`**.
- **`suppressions`**: unique `(workspace_id, lower(email))`.
  - `reason`: `unsubscribed`|`bounced`|`complained`|`manual`.
  - `source`: `unsubscribe_link`|`ses_bounce`|`ses_complaint`|`manual`|`import`.
  - `detail` is jsonb.
- **`campaigns`**: unique `(workspace_id, lower(name))`.
- **`emails`**
  - `campaign_id`, `subject`, `from_name`, `from_address`, `reply_to`, `html`, `text`, `audience_all`.
  - `status`: `draft`|`scheduled`|`sending`|`paused`|`done`. `scheduled` is accepted by launch, but nothing sets it yet.
  - `pause_reason`: `manual`|`trial_quota_exhausted`|`daily_limit_reached`|`ses_sending_paused`|`identity_not_verified`|`reputation`. Constraint: `(status = 'paused') = (pause_reason IS NOT NULL)`.
- **`email_tags`**, **`email_contacts`**: the saved audience of an email.
- **`email_recipients`**: the per-recipient send state.
  - `status`: `pending`|`sending`|`sent`|`failed`|`skipped`. Also `attempts`, `next_attempt_at`, `claimed_at`, `last_error`.
  - `ses_message_id` is unique when not null.
  - `sent_at`, `delivered_at`, `bounced_at`, `bounce_type`, `complained_at`, `unsubscribed_at`.
  - Unique `(email_id, contact_id)`.
- **`transactional_messages`**: one row per transactional send.
  - `status`: `queued`|`sending`|`sent`|`failed`. Also `attempts`, `next_attempt_at`, `claimed_at`, `last_error`, `ses_message_id` (unique when not null).
  - `idempotency_key` (unique per workspace when not null) + `request_hash`; `fingerprint` (sha256 of recipient, sender, reply-to, subject, bodies) for content dedupe.
  - `quota_day`/`quota_trial` record the reservation so failures can release it.
  - Outcomes: `sent_at`, `delivered_at`, `bounced_at`, `bounce_type`, `complained_at`, `opened_at`/`open_count`, `clicked_at`/`click_count`. `html` is stored unmodified; tracking is applied at render time.
- **`email_events`**: an append-only log.
  - `type`: `queued`, `sent`, `delivered`, `bounced`, `soft_bounced`, `complained`, `unsubscribed`, `failed`, `rejected`, `delayed`, `sending_paused`, `reputation_warning`, `opened`, `clicked`.
  - Either `email_id` + `recipient_id` (broadcast) or `message_id` (transactional). Also `detail` jsonb, `ses_message_id`.
- **`message_logs`**: rendered messages written by `LogSender`. Exactly one of `recipient_id` or `message_id` is set.
- **`usage_daily`**: `(workspace_id, date, sent_count)` for daily limits.
- **`processed_sns_messages`**: `sns_message_id` PK, the webhook dedupe.
- **`webhook_endpoints`**: customer HTTPS endpoints; the secret column contains workspace-bound AES-GCM ciphertext for newly managed endpoints. Legacy endpoints migrate disabled and require signing-secret rotation. A trigger on email_events atomically creates webhook_deliveries, including events inserted directly by campaign launch.
- **`webhook_deliveries`**: PostgreSQL outbox with HMAC signing, leases, bounded retries and seven-day finished-history retention. internal/webhooks owns endpoint management, URL/network protection, encryption and dispatch. WEBHOOK_ENCRYPTION_KEY enables dispatch; missing configuration disables creation/rotation.

Intern 3 extensions are registered in cmd/server/developer.go. Domain diagnostics live in internal/domains/dns.go; GET /api/domains/{id}/dns is independent of SES identity verification. Custom MAIL FROM is a DNS preview, not provider configuration. Full API examples and signing contracts are in docs/developer-quickstart.md and docs/openapi.yaml.

**Report counts** come from `email_recipients`: status counts plus `COUNT(delivered_at)`, `COUNT(bounced_at)`, `COUNT(complained_at)` and `COUNT(unsubscribed_at)`. They do not come from `email_events`.

## Projects, teams and automation

- **Projects.** A user can belong to several workspaces through `workspace_members` (role per project). `users.workspace_id` is the home project and a trigger keeps its membership in sync. `sessions.workspace_id` holds the active project; `/api/projects/switch` changes it. `workspaces.platform` marks Forke's own project: only Forke admins land in it, and it cannot be renamed, reset, suspended or deleted. Never identify it by name.
- **Danger zone.** `/api/projects/current` rename, `/reset` (keeps keys, domains, webhooks, team and suppressions), `/delete` (needs another project to move to), `/leave`. `/api/account` profile, password and delete (blocked while the user is the only owner of a shared project). `accounts.RemoveMember` and `accounts.DeleteWorkspace` re-home users whose home project goes away.
- **Templates.** `templates` with `{{variables}}`; transactional sends accept `template_id` + `data` (HTML-escaped in the body).
- **Events and contact data.** `POST /api/events` upserts the contact, merges `contacts.data` (max 100 keys), adds optional `tags` (created when missing), records `contact_events` and starts workflows.
- **Segments.** Rules compile to parameterised SQL only in `internal/segments` (fields and operators are allow-listed). Membership is materialised in `segment_contacts` and refreshed on save and before an email's audience is sized or snapshotted; `email_segments` adds segments to broadcast audiences.
- **Analytics.** `GET /api/analytics?days=1|7|30|90&stream=all|transactional|broadcast` counts by `sent_at` over `email_recipients` and `transactional_messages`, with the previous period, a daily series and a by-stream split.
- **SMTP submission.** `internal/smtpserver` (emersion/go-smtp) listens on `SMTP_SERVER_ADDR` (STARTTLS) and `SMTP_SERVER_TLS_ADDR` (implicit TLS) only when `SMTP_SERVER_CERT`/`SMTP_SERVER_KEY` are set; the certificate is reloaded when the file changes. Username `forke`, password an API key whose scope may `POST /api/transactional`; login is refused before TLS and failures are rate limited per IP. Each message (max 1 MB, 50 recipients, no attachments) is parsed and accepted through `transactional.Service` per recipient with idempotency key `smtp-<sha256>-<to>`.
- **Abuse protection.** Free credits belong to the person: new projects start with none and owners move credits with `POST /api/projects/credits`. New projects (`warmup_until`, 14 days) get a growing daily broadcast cap enforced at launch (`workspaces.LoadWarmup`). Permanent bounces go into `global_bounces`, which every send path checks. CSV imports run `Parsed.Check`/`Clean` (typos always dropped, role and disposable addresses unless `keep_risky`). Broadcasts are scored by SpamAssassin (`SPAMD_ADDR`, block at `SPAM_BLOCK_SCORE`) before launch, except on the platform project. `guard.Guard` checks account-wide bounce and complaint rates every 5 minutes; when it trips, `platform_guard.active` makes `workspace_held(ws)` true for non-platform projects that are warming up or have under 5,000 sends, which the worker, `Claim` and launch respect. Admins clear it through `/api/platform/guard/clear`.
- **Public status.** `GET /api/public/status` (`internal/events`) returns delivery windows plus `components`: transactional, broadcasts, workflows, webhooks and email_events are judged from how long due work has waited (`threshold.judge`), smtp from config. `internal/statusmail` handles status-update emails: `POST /api/public/status/subscribe` (form field `email`) sends a signed confirm link, `/status/confirm/{token}` tags the contact `Status subscribers` in `ALERT_WORKSPACE_ID`, `/status/unsubscribe/{token}` removes the tag. When `STATUS_SOURCE_URL` is set, `statusmail.Notifier` reads the monitor's `incidents` every 5 minutes and emails subscribers once per incident opened and resolved (`status_notifications`).
- **AI agents (MCP, OAuth, CLI).** `internal/mcp` serves `/mcp` (JSON-RPC over Streamable HTTP, JSON responses). Tools are thin wrappers that call the same API routes through an internal router (`registerAPI` in `cmd/server/routes.go` mounted on `agentAPI` behind `auth.Authorize` only), so scopes and handlers are shared. Every tool call is classified by `guard.go`: `Safe` runs, `Confirm` returns a 10-minute HMAC `confirm_token` bound to principal, tool and exact arguments, `Serious` is the same chat confirmation marked can't be undone (permanent changes and anything about credits), `Blocked` refuses. There is no browser approval step; confirmation happens in the agent's chat. Test keys skip confirmation for sends. Anything involving money must be `Serious`. `internal/oauth` is the authorization server: discovery under `/.well-known/`, dynamic client registration, consent at `/oauth/authorize` (session cookie, CSP `form-action` widened to the client's redirect origin), PKCE S256 codes, `fm_oauth_` access tokens (1 h) and rotating refresh tokens (60 days) in `oauth_grants`. OAuth tokens are accepted only at `/mcp` (`Authenticator.IdentifyBearer`, `Identity.Delegated`); delegated identities may create keys without a password. `cmd/forke-mail` is the CLI (browser login with a loopback redirect, `mcp` stdio bridge, terminal confirmations, approval polling); releases come from `v*` tags through GoReleaser (`.goreleaser.yaml`, `.github/workflows/cli-release.yml`): archives, deb/rpm/apk packages, checksums and build attestations for every platform, with notes built by `scripts/release-notes.sh` from the matching `cmd/forke-mail/CHANGELOG.md` section (write a highlight plus ✨ Features / 🐛 Fixes / 📚 Docs & Chores before tagging; the script adds the commit list and compare link). Pushing a changelog edit to main rewrites the latest release's notes (`cli-release-notes.yml`). `/install.sh` downloads and checksum-verifies the latest archive. `/llms.txt` is `internal/mcp/docs.md` with the live tool table; human docs live in forke-marketing under `app/(marketing)/docs/mail-content.tsx` and `/docs/agents` redirects there. Consent and approval pages use `/ember.js` (a framework-free port of forke-marketing's `GradientASCII`) and `/dropdown.js`.
- **System emails use templates.** Status confirmations (`status-subscribe-confirm`) and incident updates (`status-incident`) are sent as Forke Mail templates from the platform project. Their designs live in forke-admin `lib/email.ts` and are pushed with `npx tsx scripts/sync-mail-templates.ts` there; a missing template means those emails fail.
- **Test keys.** `api_keys.mode` is `live` or `test` (`fm_test_…`). Test sends are stored as `transactional_messages.status = 'test'` with no quota reservation, events or delivery, and test keys cannot launch broadcasts.
- **Billing emails.** Billing events queue a row in `billing_notifications` (`billing.Enqueue`, unique `dedupe_key`) inside the same transaction: checkout/renewal payments (`subscription_started`, `payment_receipt`, `dedicated_ip_active`), Razorpay `payment.failed`, `subscription.halted`, cancellation scheduled and ended, trial ending (3 days before) and ended, and reaching the available monthly allowance (`usage_limit`). `billing.Notifier` sends them every 30 s to the project's `super_admin` members as Forke Mail templates named `billing-<kind>` from `ALERT_WORKSPACE_ID`; the designs live in forke-admin `lib/email.ts`.
- **Prepaid extra emails.** Active Indie, Team and Business subscriptions can buy up to 20% of their monthly allowance in blocks of 1,000. Razorpay Payment Links expire before the monthly reset. The billing worker and dashboard reconcile captured payments with `billing_email_addons` (migration 00035) and record a paid invoice once. Sending counts only confirmed purchases for the current UTC month.
- **GST.** India GST is charged only when `GST_REGISTERED=true` (`plans.ChargeIndiaGST`, set at startup): `plans.IndiaGST`/`GSTRate` return 0 otherwise, so prices, invoices, receipts and the checkout show no GST. The dashboard mirrors it with `INDIA_GST_RATE` in `frontend/lib/plans.ts`; change both together, and point the `RAZORPAY_PLAN_*_INR` IDs at plans whose amounts match `plans.Price`.
- **Workflows.** Trigger event plus linear `wait` / `send` steps. `workflows.Runner` claims due `workflow_runs` with SKIP LOCKED and sends through `transactional.Service` with idempotency key `wf-<run>-<step>`.

## Core flows

### Request pipeline

`httpx.Logger → Recover → SecurityHeaders → LimitBody`. Then one of three paths:

- **API group:** `Authenticator.Middleware → per-key rate limit → auth.Authorize`.
  - Scope principals are `super_admin`, `admin` (sessions, from the user's role), `full_access` and `sending_access`.
  - `auth.FromContext(ctx)` gives `Identity{UserID, KeyID, KeyPrefix, Scope, WorkspaceID, Plan}`.
- **Public group:** per-IP limit, covering signup (with an extra hourly limit), login, unsubscribe, tracking (`/t/o/*`, `/t/c/*`), the dev routes and the static frontend.
- **`/webhooks/ses` and `/healthz`:** attached directly to the router, with no rate limiting.

### Launch (`emails.send`, `POST /api/emails/{id}/send`)

Runs in one transaction:
1. Lock the email; it must be `draft` or `scheduled`.
2. `checkDomain`.
3. `Snapshot` inserts the recipients matching `audienceMatch`: active, not suppressed, and in the email's audience. If there are none: `422 no_eligible_recipients`.
4. Refuse if the workspace is `sending_paused` (`409`).
5. Refuse trial workspaces whose remaining quota is smaller than the recipient count (`402`).
6. Record `queued` events and set the email to `sending`.

### Worker (`sender.Worker`)

Every second:
- Mark emails `done` once they have no pending or sending recipients.
- Start a lane for each active, non-paused workspace that has `sending` emails.

Each lane runs a limiter at `workspaces.SendRate`: `min(configured or trial rate, 70% of the global rate)`. The global rate is `SEND_RATE_PER_SEC` with the log driver, or SES `MaxSendRate` with SES.

`process` handles one claimed recipient:
1. Wait on the limiters.
2. `loadState`: re-check the workspace, email and contact status and **the suppression list**. A blocked recipient is marked `skipped` with `recipient_blocked`.
3. `workspaces.Reserve`. If the trial quota or daily limit is exhausted, the email is paused.
4. `Render` the message and `Sender.Send` it with a 30 s timeout.
5. On success, `complete` marks the recipient sent and records a `sent` event. If the sender implements `Simulator` (the log driver), `Simulate` then emits synthetic SES events.
6. On failure, `classify` takes the `*SendError` (anything else counts as `UnknownOutcome`) and `handleFailure` acts on it. Quota is released for every action except `UnknownOutcome`.

| Action | Effect |
|---|---|
| `Retry` | back to `pending`, with backoff of `5s·2^attempts`; `failed` after 5 attempts |
| `Fail` | recipient `failed` with the reason in `last_error` |
| `PauseSending` | unclaim the recipient, pause the email `ses_sending_paused`, and `holdSending` the whole worker for 10 minutes |
| `PauseIdentity` | recipient `failed`, email paused `identity_not_verified` |
| `UnknownOutcome` | recipient `failed` with `unknown_outcome`, never retried |

**API errors never create suppressions.** Only feedback events and unsubscribes do.

The worker also idles while `holdUntil` is in the future, or while SES `SentLast24Hours` plus local sends since the last check is at least 90% of `Max24HourSend` (values ≤ 0 mean unlimited). Separately, the sweeper resets rows that have been `sending` for more than 5 minutes back to `pending`.

### Transactional (`internal/transactional`)

`accept` runs in the request transaction:
1. Take a `pg_advisory_xact_lock` on the idempotency key, or on the content fingerprint when there is no key.
2. With a key, a row from the last 24 h with the same `request_hash` is replayed (`200`, `Idempotent-Replayed: true`). A different hash returns `409 idempotency_key_reused`. Older rows have their key cleared.
3. Without a key, a non-failed row with the same fingerprint from the last 60 s is replayed as `duplicate_content`.
4. `checkSendable`: the workspace must be `active` and not `sending_paused`. The recipient must not be suppressed for `bounced`, `complained` or `manual` (**`unsubscribed` does not block transactional mail**). `domains.Verified` must pass.
5. `workspaces.Reserve` runs inside the same transaction (a savepoint), then the row is inserted and a `queued` event recorded.

After the commit, `Dispatcher.Notify(id)` does a non-blocking channel send. Workers `claimOne` that ID; the 1 s poller `claimDue`s the rest with SKIP LOCKED.

`process`:
1. Fail as `expired` if older than 1 h, or on an inactive or paused workspace or a suppressed recipient. These failures release the quota.
2. `Gate.AcquireUrgent`. A worker hold or full SES 24 h quota requeues the message for 30 s without counting an attempt.
3. Render, with no unsubscribe footer or headers. `Tracker.Instrument` runs only when tracking is enabled.
4. Send with a 30 s timeout. On success, mark the message `sent`, record `sent` with `dispatch_ms` and `send_ms`, and run `Simulate` for the log driver.
5. On failure:
   - `Retry`: back to `queued` after `1s·2^attempts`; `failed` after 5 attempts.
   - `PauseSending`: `HoldSending`, then requeue.
   - `UnknownOutcome`: `failed`, quota kept, never retried.
   - Anything else: `failed`, quota released.

The sweeper fails rows that have been `sending` for more than 5 min as `unknown_outcome`. Unlike broadcasts, they are never reset to pending.

**Priority.** `waitBulk` (broadcast lanes) only takes a global token via `Allow()` when `urgentWaiting == 0`. `AcquireUrgent` reserves with `Wait`. Broadcasts idle at 90 % of the SES daily quota; urgent sends continue to 100 %.

**Tracking.** Tokens are `base64url(payload).base64url(hmac)`, keyed by HMAC(`UNSUBSCRIBE_SECRET`, "forke-mail-transactional-tracking"). Open payloads are `o\n<id>` and click payloads are `c\n<id>\n<url>`, and only `http(s)` targets are accepted. Gmail and Yahoo image proxies (`GoogleImageProxy`, `YahooMailProxy`) fetch the pixel only when a person opens the email, so they count as opens but never as clicks. Other automated agents (scanners, link checkers, empty UA) still get the GIF or redirect but are not counted. The first counted open records an `opened` event; every counted click records `clicked` with the URL.

### SES classification (`ses.Classify`)

| SES error | Action |
|---|---|
| `TooManyRequestsException`, `LimitExceededException`, `Throttling*` | `Retry` |
| `*SendingPausedException`, `AccountSendingPaused`, `ConfigurationSetSendingPaused`, `AccountSuspendedException` | `PauseSending` |
| `MailFromDomainNotVerifiedException`, `NotFoundException` | `PauseIdentity` |
| `MessageRejected` | `Fail` (`message_rejected: <msg>`) |
| any other response with HTTP ≥ 500 | `Retry` |
| any other response | `Fail` (`ses_error: <code>`) |
| no response (network error, timeout) | `UnknownOutcome` |

### Feedback (`feedback.Processor.Handle(ctx, snsMessageID, raw)`)

Runs in one transaction:
1. If an SNS message ID is present, insert it into `processed_sns_messages`. On conflict, return `duplicate`.
2. Parse the event (`eventType`, falling back to `notificationType`). Invalid JSON or an unhandled type returns `ignored`.
3. `findRecipient` looks up `email_recipients`, then `transactional_messages`, by `ses_message_id = mail.messageId FOR UPDATE`. If neither has it: `unknown_message`.
4. Cross-check the tags that are present against the expected set: `workspace_id` + `email_id` + `recipient_id` for broadcasts, `workspace_id` + `message_id` for transactional. A mismatch or an unexpected tag returns `tag_mismatch`.
5. Apply the event:

| Event | Effect |
|---|---|
| `Delivery` | `delivered_at` |
| `Bounce` with `bounceType` `Permanent` | `bounced_at` + `bounce_type`, `Suppress` (`bounced`/`ses_bounce`, which also sets the contact status), event, `checkReputation` |
| other bounce types | `soft_bounced` event only |
| `Complaint` | `complained_at`, `Suppress` (`complained`/`ses_complaint`), event, `checkReputation` |
| `Reject` | recipient `failed` |
| `DeliveryDelay` | `delayed` event |

The webhook returns 200 for every verified message, including duplicates, unknown message IDs and tag mismatches. Processing errors return 500 so SNS retries, verification failures return 403 with no detail, and malformed JSON returns 400. `SubscriptionConfirmation` is confirmed by GETting `SubscribeURL`, which must pass the same host allowlist; redirects are not followed.

`checkReputation` computes the 30-day `COUNT(*)`, `COUNT(bounced_at)` and `COUNT(complained_at)` over broadcast recipients and transactional messages with `sent_at`. If `Thresholds.Evaluate` returns a reason:
- set `workspaces.sending_paused`, only if it isn't already set;
- pause the workspace's `sending` emails with `reputation`;
- record a workspace-level `sending_paused` event.

Clearing the pause is manual (SQL).

Below the pause limits, `Thresholds.Warn` (`WARN_BOUNCE_RATE`, default 2%; `WARN_COMPLAINT_RATE`, default 0.05%) sets `workspaces.reputation_warned_at` at most once per 24 h and records a `reputation_warning` event. Both warnings and pauses insert a `workspace_alerts` row. `internal/alerts.Notifier` sends each pending row by email to the workspace's users (as a transactional message from `ALERT_WORKSPACE_ID`, `ALERT_FROM`) and to `workspaces.alert_slack_url` (only `https://hooks.slack.com/` links), then sets `notified_at`. `GET/PUT /api/settings/alerts` manages the settings. Workspace webhook events carry the alert detail in `data`.

### Suppression checkpoints

Suppressions are enforced at three points:
1. `audienceMatch`, at snapshot and audience size;
2. `loadState`, before each send;
3. `contacts.Import`, which skips suppressed addresses and never updates non-active contacts.

`DELETE /api/suppressions/{id}` also reactivates a contact whose status is `unsubscribed`, `bounced` or `complained`.

### Identities

`POST /api/domains`:
1. Inserts the row inside a transaction. The global unique index rejects duplicates with `409 identity_taken`.
2. Calls `Identities.Create`. On `AlreadyExists`, it falls back to `Get`.
3. Saves the tokens and status, then commits.

Local status is `verified` iff SES reports `VerifiedForSendingStatus`, `failed` for `FAILED`/`NOT_FOUND`, and `pending` otherwise. `checkDomain` accepts a from address when the workspace has a verified identity where either:
- `kind = 'domain'` and the name equals the address's domain, or
- `kind = 'email'` and the name equals the full address.

### Unsubscribe

`GET /unsubscribe/{token}` shows a confirmation page. `POST` (the button, or a mail client's one-click `List-Unsubscribe-Post`) does the following:
- `Suppress` with `unsubscribe_link`;
- set `email_recipients.unsubscribed_at`;
- record an `unsubscribed` event.

Links use `PUBLIC_BASE_URL`.

## Scopes

`internal/auth/scopes.go` maps `"METHOD /pattern"` to the allowed principals.

| Principal set | Allowed |
|---|---|
| `superAdminOnly` | API key management |
| `sessions` (`super_admin` + `admin`) | logout |
| `manage` (`super_admin` + `full_access`) | add/remove domains, create/update/delete/rotate webhooks, remove suppressions |
| `workspace` (`super_admin` + `admin` + `full_access`) | dashboard, events, transactional list and stats, contacts read and write, tags, campaign create/read/update, email update/delete/pause/resume/messages/recipients, domains, suppressions |
| `anyone` (+ `sending_access`) | `GET /api/me`, contact import, `GET /api/campaigns`, create an email in a campaign, `GET` an email, send, report, `POST /api/transactional`, `GET /api/transactional/{id}` |

## Frontend notes

- **Build.** The production build is `next build --webpack` with `output: 'export'`. Webpack, not Turbopack, because the strict CSP forbids inline scripts. `trailingSlash: true`, so page links look like `/emails/edit/?id=…`.
- **Auth state.** All data fetching goes through `lib/api.ts` (`api<T>(method, path, body)`). A 401 signs the user out, a 429 shows a toast, and a 402 opens the upgrade modal. Add a human message for each new error code to `messages` in `lib/api.ts`.
- **Session.** `lib/session.tsx` exposes `me` (from `/api/me`), `trial`, `exhausted`, `superAdmin`, `canManage` (super admin or full access key, mirrors the `manage` scope), `refreshMe` and `showUpgrade`. Hide actions the role cannot perform instead of letting them fail. `me.domains` is the list of **verified** identity names; a name containing `@` is a single email identity, which the email editor's From field handles.
- **Tables.** Every table uses `components/DataTable.tsx` (TanStack Table): client-side or server-side pagination via the `server` prop, sorting and row selection.
- **Styling.** Tailwind CSS v4 utilities over semantic tokens (`bg-surface`, `text-muted`, `bg-accent`, …) defined in `styles/globals.css` for light and `[data-theme=dark]` (dark is the default). The look follows the Cloudflare dashboard (grouped sidebar, breadcrumb top bar, dense tables) in the Forke landing page's look (warm `#151414` background, dashed rails with junction squares, small 4–8 px radii, accent `#FF7A00` with dark button text) and Geist fonts, which are self-hosted by `next/font`. Build UI from `components/ui.tsx` rather than one-off styles. `npx tsc --noEmit` must pass.
- **Request logging.** `pages/emails/edit.tsx` logs each broadcast request payload with `console.log('[forke] request', …)`. This is intentional; keep it.
- **Embedding.** Run `npm run build` after frontend changes, because the Go binary embeds `frontend/out`.

## Recipes

- **New authenticated endpoint.** Write the handler in the right `internal/<domain>` package, register it in `cmd/server/routes.go`, add it to `routeScopes`, and extend `internal/auth/scopes_test.go`.
- **New column or enum value.** Add a new migration. For an enum value, drop and re-add the check constraint. Update the Go structs and scans, and the frontend badges in `components/ui.tsx` if the value is shown.
- **New event type.** Add it to:
  - the `email_events_type_check` constraint (new migration);
  - `events.types` in `internal/events/handler.go`;
  - the filter list in `frontend/pages/activity.tsx`;
  - badge tones in `components/ui.tsx`.
- **New email pause reason.** Add it to:
  - the `emails_pause_reason_check` constraint (new migration);
  - the place that sets it;
  - `pauseReasons`, and `noResume` if resuming makes no sense, in `frontend/pages/emails/view.tsx`.
- **Another sender.** Implement `sender.Sender` and return a `*sender.SendError` with the right `Action` for every failure, then select it in `cmd/server/main.go`.
- **Testing SES behaviour without AWS.** Fake the narrow client interfaces in `internal/ses` (`sendAPI`, `accountAPI`, `identityAPI`), use `snstest.NewSigner` for signed SNS messages, and use `/dev/ses-event` or `Processor.Handle` for events.

## Gotchas

- `.env` holds real credentials and is gitignored. Never commit it or print its values.
- Run `sesbootstrap` twice on a fresh setup: once to create the topic and get `SNS_TOPIC_ARN` into `.env`, and again after restarting the server so it can confirm the subscription.
- When `PUBLIC_BASE_URL` is https, session cookies are `Secure`. Over plain `http://localhost`, Safari drops them.
- The free ngrok URL changes on every restart. When it does, update `PUBLIC_BASE_URL`, restart the server and rerun `sesbootstrap`.
- Rate limiters and the SES send limiter live in memory per process. Run a single sending instance, or account for multiplication.
- Under the SES driver, signup and seed create no fake domains. Under the log driver they do, and those fake names (e.g. `forke.space`) occupy the global identity namespace in that database.
- Migrations take a Postgres session advisory lock (goose `SessionLocker`), so parallel test packages and several server instances starting together migrate one at a time.
- Content dedupe means two identical transactional requests without an `Idempotency-Key` within 60 s send once. Callers that really want two identical sends must use distinct keys.
- `go:embed all:out` needs `frontend/out` to exist. `frontend/out/.keep` is committed so a fresh clone compiles before the dashboard is built; it then serves an empty UI.

## Public content and llms-full.txt

When a change adds or removes a public page or changes public wording, update the canonical text that feeds `https://www.forke.space/llms-full.txt`. In a repository outside forke-marketing, include the corresponding forke-marketing update in the same release. Keep the published wording and a canonical URL, and leave drafts, private routes, user data, and repeated interface chrome outside the export.

Published blogs and changelog entries are read automatically from the same published records as the site. Canonical docs articles are read automatically from the docs catalog. For any other public page or copy that the export does not derive, update `forke-marketing/app/llms-full.txt/route.ts` as part of the change. Check the rendered feed for the full text and its source URL. For layout-only marketing changes flagged by CI, use the `llms-content-unchanged` PR label after verifying the public wording is unchanged.
