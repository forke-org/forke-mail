/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

export type Role = 'super_admin' | 'admin';

export type PlanID = 'trial' | 'paid' | 'free' | 'starter' | 'pro' | 'scale' | 'enterprise';

export interface Me {
  user: { name: string; email: string; role: Role } | null;
  key: { scope: string; prefix: string } | null;
  workspace: {
    id: string;
    name: string;
    plan: PlanID;
    status: string;
    platform: boolean;
    sending_paused: boolean;
    pause_reason: string | null;
  };
  domains: string[];
  quota: {
    trial_used: number;
    trial_limit: number;
    daily_limit: number;
    sent_today: number;
    sent_this_month: number;
    monthly_limit: number;
    workspace_sent_this_month: number;
    plan_monthly_limit: number;
    plan_monthly_ceiling: number;
    extra_emails_this_month: number;
    remaining_this_month: number | null;
    resets_on: string;
  };
  billing: {
    billing_cycle: 'monthly' | 'yearly';
    billing_currency: 'USD' | 'INR';
    billing_country: string;
    subscription_status: string;
    trial_ends_at: string | null;
    current_period_end: string | null;
    cancel_at_period_end: boolean;
    dedicated_ip: boolean;
    max_team_members: number;
    max_contacts: number;
    max_domains: number;
    max_webhooks: number;
    retention_days: number;
    overage_allowed: boolean;
  };
  rate_limits: { api_per_second: number; api_burst: number; send_per_second: number };
  warmup: { active: boolean; day: number; cap: number; used_today: number; ends_at: string | null };
}

export interface PlanSpec {
  id: PlanID;
  name: string;
  paid: boolean;
  self_serve: boolean;
  monthly_emails: number;
  daily_limit: number;
  max_team_members: number;
  max_contacts: number;
  max_domains: number;
  max_webhooks: number;
  retention_days: number;
  overage_allowed: boolean;
  overage_usd_per_1k_cents: number;
  overage_inr_per_1k_paise: number;
  dedicated_ip_eligible: boolean;
  dedicated_ip_included: boolean;
  monthly_usd_cents: number;
  yearly_usd_cents: number;
  monthly_inr_base_paise: number;
  yearly_inr_base_paise: number;
  dedicated_ip_usd_cents: number;
  dedicated_ip_inr_base_paise: number;
}

export interface BillingInvoice {
  invoice_number: string;
  id: string;
  kind: 'subscription' | 'overage' | 'dedicated_ip';
  plan: string;
  currency: 'USD' | 'INR';
  base_amount_minor: number;
  gst_amount_minor: number;
  total_amount_minor: number;
  extra_emails: number;
  period_key: string | null;
  period_start: string | null;
  period_end: string | null;
  razorpay_payment_id: string | null;
  status: string;
  created_at: string;
}

export interface BillingState {
  plan: PlanID;
  plan_spec: PlanSpec;
  billing_cycle: 'monthly' | 'yearly';
  billing_currency: 'USD' | 'INR';
  billing_country: string;
  gstin: string;
  gst_rate: number;
  subscription_status: string;
  has_subscription: boolean;
  has_dedicated_ip_sub: boolean;
  trial_ends_at: string | null;
  current_period_start: string | null;
  current_period_end: string | null;
  cancel_at_period_end: boolean;
  dedicated_ip: boolean;
  usage: {
    sent_this_month: number;
    monthly_limit: number;
    daily_limit: number;
    contacts: number;
    max_contacts: number;
    domains: number;
    max_domains: number;
    webhooks: number;
    max_webhooks: number;
    retention_days: number;
    extra_emails: number;
  };
  email_addons: {
    enabled: boolean;
    purchased: number;
    max_emails: number;
    price_per_block: number;
    expires_at: string;
    checkout_url: string;
  };
  razorpay: {
    enabled: boolean;
    inr_ready: boolean;
    usd_ready: boolean;
    dedicated_ip_inr: boolean;
    dedicated_ip_usd: boolean;
  };
  plans: PlanSpec[];
  invoices: BillingInvoice[];
  detected_country?: string;
}

export interface Audience {
  all: boolean;
  tag_ids: string[];
  contact_ids: string[];
  segment_ids?: string[];
  size?: number;
}

export interface SegmentRule { field: string; op: string; value: string; days?: number; rules?: SegmentRule[] }

export interface Segment {
  id: string;
  name: string;
  match: 'all' | 'any';
  rules: SegmentRule[];
  size: number;
  refreshed_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface WorkflowStep { type: 'wait' | 'send'; minutes?: number; template_id?: string; from_address?: string; from_name?: string; reply_to?: string }

export interface Workflow {
  id: string;
  name: string;
  trigger_event: string;
  exit_event: string;
  steps: WorkflowStep[];
  enabled: boolean;
  allow_reentry: boolean;
  running: number;
  completed: number;
  created_at: string;
  updated_at: string;
}

export interface DataUsage { name: string; count: number; last_seen?: string; used_by: string[] }

export interface Email {
  id: string;
  campaign_id: string;
  campaign_name: string;
  subject: string;
  from_name: string;
  from_address: string;
  reply_to: string;
  topic: string | null;
  html: string;
  text: string;
  status: string;
  pause_reason: string | null;
  started_at: string | null;
  finished_at: string | null;
  created_at: string;
  recipients: number;
  processed: number;
  audience: Audience;
}

export interface Campaign {
  id: string;
  name: string;
  description: string;
  emails: number;
  sent: number;
  last_email_at: string | null;
  created_at: string;
}

export interface Contact {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  status: string;
  tags: string[];
  created_at: string;
}

export interface Tag {
  id: string;
  name: string;
  contacts: number;
}

export interface Topic {
  key: string;
  label: string;
}

export interface Report {
  id: string;
  status: string;
  pause_reason: string | null;
  total: number;
  progress: number;
  counts: Record<'pending' | 'sent' | 'delivered' | 'bounced' | 'complained' | 'unsubscribed' | 'failed' | 'skipped' | 'opened' | 'clicked', number>;
}

export interface Recipient {
  id: string;
  email: string;
  status: string;
  attempts: number;
  sent_at: string | null;
  delivered_at: string | null;
  bounced_at: string | null;
  complained_at: string | null;
  unsubscribed_at: string | null;
  opened_at?: string | null;
  clicked_at?: string | null;
  last_error: string | null;
}

export interface Suppression {
  id: string;
  email: string;
  reason: string;
  source: string;
  created_at: string;
}

export interface EventRow {
  id: number;
  email_id: string | null;
  message_id: string | null;
  subject: string | null;
  campaign_name: string | null;
  recipient: string | null;
  type: string;
  detail: Record<string, unknown> | null;
  created_at: string;
}

export interface DnsRecord {
  type: string;
  name: string;
  value: string;
}

export interface Domain {
  id: string;
  name: string;
  kind: 'domain' | 'email';
  status: string;
  ses_status: string | null;
  last_checked_at: string | null;
  created_at: string;
  records: DnsRecord[];
}

export interface ApiKey {
  id: string;
  name: string;
  prefix: string;
  scope: string;
  mode: 'live' | 'test';
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
}

export interface TransactionalMessage {
  id: string;
  to: string;
  subject: string;
  from_name: string;
  from_address: string;
  status: string;
  attempts: number;
  dispatch_ms: number | null;
  last_error: string | null;
  track_opens: boolean;
  track_clicks: boolean;
  open_count: number;
  click_count: number;
  delivered_at: string | null;
  bounced_at: string | null;
  complained_at: string | null;
  opened_at: string | null;
  clicked_at: string | null;
  created_at: string;
  html?: string;
  text?: string;
  tags?: Record<string, string>;
  replayed?: boolean;
  events?: { type: string; detail: Record<string, unknown> | null; created_at: string }[];
}

export interface TransactionalStats {
  sent: number;
  failed: number;
  queued: number;
  sending: number;
  delivered: number;
  bounced: number;
  complained: number;
  opened: number;
  clicked: number;
  tracked_opens: number;
  tracked_clicks: number;
  dispatch: { p50_ms: number | null; p95_ms: number | null; p99_ms: number | null };
}

export interface Dashboard {
  sending_mode: 'log' | 'sandbox' | 'production';
  contacts: number;
  active_contacts: number;
  campaigns: number;
  emails_sent: number;
  sent_today: number;
  sent_last_7_days: number;
  events_last_7_days: Record<string, number>;
  recent_emails: { id: string; subject: string; campaign_name: string; status: string; recipients: number; created_at: string }[];
}

export interface Reengagement {
  enabled: boolean;
  from_name: string;
  from_address: string;
  reply_to: string;
  subject: string;
  html: string;
  inactive_days: number;
  grace_days: number;
  min_broadcasts: number;
}

export interface Webhook {
  id: string;
  url: string;
  events: string[];
  enabled: boolean;
  secret_version: number;
  created_at: string;
}

export interface WebhookDelivery {
  id: string;
  event_id: string;
  status: string;
  attempts: number;
  response_code: number | null;
  last_error: string | null;
  next_attempt_at: string;
  created_at: string;
  finished_at: string | null;
}

export interface AlertSettings {
  emails: boolean;
  slack_url: string;
  recent: { kind: 'reputation_warning' | 'sending_paused'; subject: string; created_at: string; detail: Record<string, unknown> }[];
  thresholds: { warn_bounce_rate: number; warn_complaint_rate: number; pause_bounce_rate: number; pause_complaint_rate: number };
}

export interface Delivery {
  kind: 'broadcast' | 'transactional';
  id: string;
  email_id: string | null;
  to: string;
  subject: string;
  status: string;
  reason: string | null;
  at: string;
  delivered_at: string | null;
}

export interface EmailTemplate {
  id: string;
  name: string;
  kind: 'transactional' | 'marketing';
  subject: string;
  html: string;
  text: string;
  variables: string[];
  created_at: string;
  updated_at: string;
}
