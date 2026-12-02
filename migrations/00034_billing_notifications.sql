-- Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
-- Source-Available License (Non-Commercial / Fair Source).
-- Open for inspection, learning, and non-commercial development.
-- Commercial use, hosting, or resale without authorization is strictly prohibited.

-- +goose Up
CREATE TABLE billing_notifications (
    id bigserial PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN (
        'subscription_started', 'payment_receipt', 'payment_failed', 'subscription_halted',
        'cancellation_scheduled', 'subscription_ended', 'trial_ending', 'trial_ended',
        'usage_extra', 'usage_limit', 'dedicated_ip_active'
    )),
    dedupe_key text NOT NULL UNIQUE,
    data jsonb NOT NULL DEFAULT '{}'::jsonb,
    attempts integer NOT NULL DEFAULT 0,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz
);

CREATE INDEX billing_notifications_pending ON billing_notifications (created_at) WHERE sent_at IS NULL;

CREATE SEQUENCE billing_invoice_number_seq;
ALTER TABLE billing_invoices ADD COLUMN invoice_number bigint NOT NULL DEFAULT nextval('billing_invoice_number_seq');
ALTER SEQUENCE billing_invoice_number_seq OWNED BY billing_invoices.invoice_number;
CREATE UNIQUE INDEX billing_invoices_invoice_number_key ON billing_invoices (invoice_number);

-- +goose Down
ALTER TABLE billing_invoices DROP COLUMN invoice_number;
DROP TABLE billing_notifications;
