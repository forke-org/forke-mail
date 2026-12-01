-- Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
-- Source-Available License (Non-Commercial / Fair Source).
-- Open for inspection, learning, and non-commercial development.
-- Commercial use, hosting, or resale without authorization is strictly prohibited.

-- +goose Up
ALTER TABLE workspaces DROP CONSTRAINT workspaces_plan_check;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_plan_check
    CHECK (plan IN ('trial', 'paid', 'free', 'starter', 'pro', 'scale', 'enterprise'));

ALTER TABLE workspaces
    ADD COLUMN billing_cycle text NOT NULL DEFAULT 'monthly' CHECK (billing_cycle IN ('monthly', 'yearly')),
    ADD COLUMN billing_currency text NOT NULL DEFAULT 'USD' CHECK (billing_currency IN ('USD', 'INR')),
    ADD COLUMN billing_country text NOT NULL DEFAULT '',
    ADD COLUMN gstin text NOT NULL DEFAULT '',
    ADD COLUMN trial_ends_at timestamptz,
    ADD COLUMN current_period_start timestamptz,
    ADD COLUMN current_period_end timestamptz,
    ADD COLUMN cancel_at_period_end boolean NOT NULL DEFAULT false,
    ADD COLUMN dedicated_ip boolean NOT NULL DEFAULT false,
    ADD COLUMN razorpay_customer_id text,
    ADD COLUMN razorpay_subscription_id text,
    ADD COLUMN razorpay_ip_subscription_id text,
    ADD COLUMN razorpay_plan_id text,
    ADD COLUMN subscription_status text NOT NULL DEFAULT 'none'
        CHECK (subscription_status IN ('none', 'created', 'authenticated', 'active', 'pending', 'halted', 'cancelled', 'completed'));

CREATE INDEX workspaces_trial_ends_idx ON workspaces (trial_ends_at) WHERE trial_ends_at IS NOT NULL;
CREATE INDEX workspaces_razorpay_sub_idx ON workspaces (razorpay_subscription_id) WHERE razorpay_subscription_id IS NOT NULL;
CREATE INDEX workspaces_razorpay_ip_sub_idx ON workspaces (razorpay_ip_subscription_id) WHERE razorpay_ip_subscription_id IS NOT NULL;

CREATE TABLE razorpay_webhook_events (
    event_id text PRIMARY KEY,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE billing_invoices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('subscription', 'overage', 'dedicated_ip')),
    plan text NOT NULL,
    currency text NOT NULL CHECK (currency IN ('USD', 'INR')),
    base_amount_minor integer NOT NULL CHECK (base_amount_minor >= 0),
    gst_amount_minor integer NOT NULL DEFAULT 0 CHECK (gst_amount_minor >= 0),
    total_amount_minor integer NOT NULL CHECK (total_amount_minor >= 0),
    extra_emails integer NOT NULL DEFAULT 0 CHECK (extra_emails >= 0),
    period_key text,
    period_start timestamptz,
    period_end timestamptz,
    razorpay_payment_id text,
    razorpay_invoice_id text,
    razorpay_addon_id text,
    status text NOT NULL DEFAULT 'paid' CHECK (status IN ('pending', 'paid', 'failed')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX billing_invoices_workspace_idx ON billing_invoices (workspace_id, created_at DESC);
CREATE UNIQUE INDEX billing_invoices_overage_period_key ON billing_invoices (workspace_id, kind, period_key)
    WHERE period_key IS NOT NULL;
CREATE UNIQUE INDEX billing_invoices_payment_id_key ON billing_invoices (razorpay_payment_id)
    WHERE razorpay_payment_id IS NOT NULL;

-- +goose Down
DROP TABLE billing_invoices;
DROP TABLE razorpay_webhook_events;
DROP INDEX workspaces_razorpay_ip_sub_idx;
DROP INDEX workspaces_razorpay_sub_idx;
DROP INDEX workspaces_trial_ends_idx;
ALTER TABLE workspaces
    DROP COLUMN subscription_status,
    DROP COLUMN razorpay_plan_id,
    DROP COLUMN razorpay_ip_subscription_id,
    DROP COLUMN razorpay_subscription_id,
    DROP COLUMN razorpay_customer_id,
    DROP COLUMN dedicated_ip,
    DROP COLUMN cancel_at_period_end,
    DROP COLUMN current_period_end,
    DROP COLUMN current_period_start,
    DROP COLUMN trial_ends_at,
    DROP COLUMN gstin,
    DROP COLUMN billing_country,
    DROP COLUMN billing_currency,
    DROP COLUMN billing_cycle;
UPDATE workspaces SET plan = CASE WHEN plan = 'free' OR plan = 'trial' THEN 'trial' ELSE 'paid' END;
ALTER TABLE workspaces DROP CONSTRAINT workspaces_plan_check;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_plan_check CHECK (plan IN ('paid', 'trial'));
