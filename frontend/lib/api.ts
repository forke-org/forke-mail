/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

type QuotaBody = { error?: string; required?: number; remaining?: number };

const handlers = {
  unauthorized: () => {},
  rateLimited: (_seconds: string | number) => {},
  quota: (_body: QuotaBody | null) => {},
};

export function setApiHandlers(next: Partial<typeof handlers>) {
  Object.assign(handlers, next);
}

export class ApiError extends Error {
  status: number;
  body: Record<string, any>;
  constructor(status: number, body: Record<string, any> | null) {
    super((body && body.error) || `HTTP ${status}`);
    this.status = status;
    this.body = body || {};
  }
}

export async function api<T = any>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, headers: {}, credentials: 'same-origin' };
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' };
    init.body = JSON.stringify(body);
  }
  const res = await fetch(path, init);
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (res.status === 401 && !path.startsWith('/api/auth/')) handlers.unauthorized();
  if (res.status === 429) handlers.rateLimited(res.headers.get('Retry-After') || (data && data.retry_after) || 1);
  if (res.status === 402) handlers.quota(data);
  if (!res.ok) throw new ApiError(res.status, data);
  return data as T;
}

const messages: Record<string, string> = {
  invalid_credentials: 'Incorrect email, username or password, or this account is not active.',
  email_taken: 'An account with this email already exists.',
  invalid_password: 'Password must be 8 to 72 characters.',
  invalid_email: 'Enter a valid email address.',
  invite_invalid: 'This invite link has expired or was already used.',
  team_managed_by_forke: 'Forke admins manage this team from the Forke admin panel.',
  cannot_remove_yourself: 'You cannot remove yourself.',
  invite_email_failed: 'The invite was saved but the email could not be sent. Try again.',
  invalid_role: 'Pick a role.',
  invalid_group: 'Each group needs at least one rule, up to 10, and groups can’t contain groups.',
  invalid_exit_event: 'The stop event must be a valid event name and different from the trigger.',
  platform_protection: 'Forke Mail is protecting deliverability across all senders right now, so broadcasts from new projects are on hold for a short while. Transactional email still sends. Try again later.',
  content_flagged: 'This email looks like spam to filters. Open Spam check to see why.',
  not_enough_credits: 'This project does not have that many credits left.',
  invalid_amount: 'Enter a whole number of credits.',
  segment_name_taken: 'A segment with this name already exists.',
  invalid_field: 'One of the rules uses a field that does not exist.',
  invalid_op: 'One of the rules uses a condition that does not fit its field.',
  invalid_value: 'One of the rules is missing a valid value.',
  invalid_days: 'Days must be between 1 and 3650.',
  too_many_rules: 'A segment can have up to 20 rules.',
  invalid_event: 'Event names use letters, numbers, dots, dashes, colons or underscores.',
  invalid_wait: 'Waits must be between 1 minute and 90 days.',
  invalid_template: 'Pick a template for every email step.',
  workflow_needs_steps: 'Add at least one step before turning the workflow on.',
  too_many_steps: 'A workflow can have up to 20 steps.',
  invalid_step: 'One of the steps is not valid.',
  invalid_segment_ids: 'One of the segments no longer exists.',
  only_project: 'This is your only project. To remove it, delete your account in Settings → Account.',
  last_owner: 'Make someone else an owner first. A project with other members needs an owner.',
  confirmation_mismatch: 'The name you typed does not match.',
  account_managed_by_forke: 'Forke admin accounts are managed from the Forke admin panel.',
  template_name_taken: 'A template with this name already exists.',
  template_not_found: 'That template does not exist in this project.',
  invalid_kind: 'Pick a template type.',
  too_many_projects: 'You have reached the project limit. Ask Forke to raise it.',
  already_member: 'That person is already in this project.',
  invalid_username: 'Usernames are 3 to 32 characters: lowercase letters, numbers, dots, dashes or underscores.',
  username_taken: 'That username is taken. Try another.',
  invalid_workspace_name: 'Enter a workspace name.',
  workspace_name_reserved: 'That workspace name is reserved. Pick another.',
  weak_password: 'Use a password of at least 10 characters.',
  invalid_name: 'Enter a name.',
  incorrect_password: 'That password is incorrect.',
  insufficient_scope: 'You do not have permission for that action.',
  forbidden: 'You do not have permission for that action.',
  from_domain_not_verified: 'The from address must use one of your verified domains or email addresses.',
  workspace_sending_paused: 'Sending is paused for this workspace because of its bounce or complaint rate.',
  invalid_identity: 'Enter a valid domain such as mail.example.com, or a valid email address.',
  identity_taken: 'That domain or address is already registered.',
  ses_request_failed: 'The email provider rejected the request. Try again in a moment.',
  invalid_from_address: 'Enter a valid from address.',
  invalid_subject: 'Enter a subject.',
  invalid_slack_url: 'Paste a Slack incoming webhook link. It starts with https://hooks.slack.com/.',
  missing_body: 'Write some content for your email.',
  trial_cannot_create_full_access_key: 'Trial workspaces can only create sending access keys.',
  last_full_access_key: 'You cannot revoke the last full access key.',
  no_eligible_recipients: 'This audience has no active contacts to send to.',
  email_not_draft: 'Only drafts can be changed.',
  campaign_exists: 'A campaign with this name already exists.',
  tag_exists: 'That tag already exists.',
  rate_limited: 'Too many requests. Slow down a little.',
  too_many_rows: 'That file has more than 50,000 rows.',
  body_too_large: 'That file is larger than 5 MB.',
  not_found: 'Not found.',
  invalid_to: 'Enter a valid recipient address.',
  invalid_reply_to: 'Enter a valid reply-to address.',
  invalid_tags: 'Tags must be letters, numbers, dashes or underscores (up to 10).',
  tracking_requires_html: 'Open and click tracking need an HTML body.',
  recipient_suppressed: 'That address hard bounced, complained or was suppressed manually, so it cannot be emailed.',
  idempotency_key_reused: 'That idempotency key was already used with a different message.',
  invalid_idempotency_key: 'The idempotency key must be 1 to 256 printable characters.',
  daily_limit_reached: 'The daily send limit for this workspace has been reached.',
  monthly_limit_reached: 'The monthly sending cap has been reached. Sending resumes on the 1st.',
  workspace_inactive: 'This workspace is not active.',
  invalid_topic: 'Topic keys are lowercase letters, numbers, dashes or underscores (up to 40).',
  invalid_label: 'Enter a label of up to 60 characters.',
  html_needs_a_link: 'The email needs at least one https link so a click can count as activity.',
  invalid_inactive_days: 'Inactive days must be between 30 and 730.',
  invalid_grace_days: 'Grace days must be between 7 and 90.',
  invalid_min_broadcasts: 'Minimum broadcasts must be between 1 and 50.',
  webhooks_not_configured: 'Webhooks are not configured on this server (WEBHOOK_ENCRYPTION_KEY is missing).',
  invalid_webhook_url: 'Enter a public https URL on port 443.',
  unsafe_webhook_destination: 'That URL points to a private or blocked network address.',
  webhook_dns_unavailable: 'That hostname could not be resolved.',
  invalid_webhook_events: 'Choose at least one event.',
  webhook_endpoint_limit: 'This workspace has reached its plan webhook endpoint limit.',
  email_addon_requires_subscription: 'An active paid subscription is required to buy extra emails.',
  email_addon_period_ending: 'The current sending window is ending. Try again after it resets.',
  email_addon_payment_pending: 'An extra-email payment is already open. Complete it or wait for it to expire.',
  team_member_limit: 'All seats on this plan are reserved. Remove a teammate, cancel a pending invitation, or upgrade.',
  email_addon_limit: 'That purchase exceeds the remaining extra-email allowance for this month.',
  plan_monthly_limit_reached: 'You have reached this month\'s email limit for your plan. Buy extra emails if eligible, upgrade, or wait for your allowance to reset.',
  contact_limit_reached: 'Your workspace has reached the contact limit for its current plan. Upgrade to add more contacts.',
  domain_limit_reached: 'Your workspace has reached the sending domain limit for its current plan. Upgrade to add more domains.',
  invalid_gstin: 'Enter a valid 15-character Indian GSTIN.',
  invalid_country: 'Enter a 2-letter country code (e.g. IN or US).',
  currency_not_configured: 'This billing currency is not enabled in Razorpay yet.',
  billing_not_configured: 'Billing is not configured on this server yet.',
  razorpay_request_failed: 'Could not reach Razorpay. Please try again in a moment.',
  dedicated_ip_requires_scale: 'Dedicated IP add-on is available on the Business plan.',
  no_active_subscription: 'There is no active Razorpay subscription on this workspace.',
  invalid_signature: 'Payment verification failed. Contact support if you were charged.',
  csv_invalid: 'That file is not a valid CSV.',
  invalid_csv: 'That file is not a valid CSV.',
  missing_csv: 'Choose a CSV file first.',
};

export function describeError(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Network error. Check your connection.';
  if (err.message === 'trial_quota_exceeded') {
    return `This email needs ${err.body.required} sends but your trial has ${err.body.remaining} left.`;
  }
  if (err.message === 'warmup_limit') {
    return `New projects warm up for 14 days to protect deliverability. Today (day ${err.body.day}) you can send ${Number(err.body.remaining).toLocaleString()} more broadcast emails, and this one needs ${Number(err.body.required).toLocaleString()}. Send it to a smaller segment today, or tomorrow when the limit grows.`;
  }
  if (err.message === 'monthly_limit_insufficient') {
    return `This email needs ${Number(err.body.required).toLocaleString()} sends but only ${Number(err.body.remaining).toLocaleString()} are left this month.`;
  }
  return messages[err.message] || err.message.replace(/_/g, ' ');
}
