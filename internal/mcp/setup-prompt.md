# Set up Forke Mail in this repository

Inspect this codebase and integrate Forke Mail cleanly with minimal changes.

## Step 1: Audit the existing codebase

1. Search for any existing email sending code, packages, or environment variables (`resend`, `nodemailer`, `@sendgrid/mail`, `postmark`, `@aws-sdk/client-ses`, `SMTP_`, `EMAIL_`, `MAIL_`).
2. Identify every place the app sends transactional emails (welcome, auth codes, password resets, receipts, notifications) or marketing/broadcast emails.
3. Read `https://mail.forke.space/skill.md` and `https://mail.forke.space/openapi.json` before writing integration code.

## Step 2: Propose the integration plan

Summarize for the user:
- Which existing email files or routes will be updated (or created if none exist yet).
- Whether to use the HTTP API (`POST https://mail.forke.space/api/transactional`), the CLI (`forke-mail`), or the MCP connector (`https://mail.forke.space/mcp`).
- Required environment variable: `FORKE_MAIL_API_KEY` (use a `fm_test_…` test key locally and never commit `.env`).

## Step 3: Implement the minimal change

1. Ensure `.env` is in `.gitignore` and add a placeholder `FORKE_MAIL_API_KEY=` to `.env.example` (if present).
2. If connected to Forke Mail MCP, call `get_account` to inspect the workspace and verified domains, and create a test key with `create_api_key` (`mode: "test"`). Otherwise ask the user to run `forke-mail init` or paste a `fm_test_…` key into `.env`.
3. Add a small server-side `sendEmail` helper that calls `POST https://mail.forke.space/api/transactional` with:
   - `Authorization: Bearer ${FORKE_MAIL_API_KEY}`
   - `Content-Type: application/json`
   - `Idempotency-Key` derived from the event/entity ID
   - Typed error handling for `402`, `422` (`from_domain_not_verified`, `recipient_suppressed`), and `429` (`Retry-After`).
4. Replace or wire the transactional call sites to use `sendEmail`. Keep sends strictly server-side.

## Step 4: Verify with a test send

1. Trigger one test email using the `fm_test_…` key and confirm the API returns HTTP `202` and `status: "test"` (via response or `GET /api/transactional/{id}`).
2. Verify that repeating the same `Idempotency-Key` replays cleanly (`Idempotent-Replayed: true`).
3. Report to the user what was changed, the test message ID, and the two production steps remaining (verify the sending domain under Domains and set a `fm_live_…` `FORKE_MAIL_API_KEY` in production).
