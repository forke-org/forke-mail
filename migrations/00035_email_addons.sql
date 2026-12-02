-- Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
-- Source-Available License (Non-Commercial / Fair Source).
-- Open for inspection, learning, and non-commercial development.
-- Commercial use, hosting, or resale without authorization is strictly prohibited.


-- +goose Up
CREATE TABLE billing_email_addons (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    link_id text PRIMARY KEY,
    checkout_url text NOT NULL,
    plan text NOT NULL,
    month_start date NOT NULL,
    expires_at timestamptz NOT NULL,
    emails integer NOT NULL CHECK (emails > 0 AND emails % 1000 = 0),
    currency text NOT NULL CHECK (currency IN ('INR', 'USD')),
    base_amount integer NOT NULL,
    gst_amount integer NOT NULL,
    total_amount integer NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'closed'))
);
CREATE INDEX billing_email_addons_workspace_month ON billing_email_addons (workspace_id, month_start);
CREATE INDEX billing_email_addons_pending ON billing_email_addons (expires_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE billing_email_addons;
