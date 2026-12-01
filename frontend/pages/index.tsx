/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import clsx from 'clsx';
import { Gauge, Megaphone, Send, Users, Zap } from 'lucide-react';
import { useRouter } from 'next/router';
import { useEffect, useMemo, useState } from 'react';
import DataTable, { Columns, Strong } from '../components/DataTable';
import { QuickStart, SetupBanner, useGoal } from '../components/QuickStart';
import { Badge, ButtonLink, Card, Meter, PageHeader, Skeleton, Stat } from '../components/ui';
import { api } from '../lib/api';
import { formatDate, number, percent, rate } from '../lib/format';
import { useMe, useSession } from '../lib/session';
import type { ApiKey, Dashboard } from '../lib/types';
import { useLoad } from '../lib/useLoad';

const sendingModes = {
  log: { label: 'Test mode', tone: 'blue' as const },
  sandbox: { label: 'Sandbox', tone: 'amber' as const },
  production: { label: 'Live', tone: 'green' as const },
};

const breakdown: [string, string, string][] = [
  ['delivered', 'Delivered', 'bg-success'],
  ['opened', 'Opened', 'bg-accent'],
  ['clicked', 'Clicked', 'bg-[#ffa347]'],
  ['unsubscribed', 'Unsubscribed', 'bg-warning'],
  ['bounced', 'Bounced', 'bg-danger'],
  ['complained', 'Complained', 'bg-danger'],
];

export default function Overview() {
  const router = useRouter();
  const me = useMe();
  const { trial, proTrial, superAdmin } = useSession();
  const [state] = useLoad(() => Promise.all([
    api<Dashboard>('GET', '/api/dashboard'),
    superAdmin ? api<{ keys: ApiKey[] }>('GET', '/api/keys') : Promise.resolve(null),
  ]), [superAdmin]);
  const [d, keys] = state.data || [null, null];

  const columns = useMemo<Columns<Dashboard['recent_emails'][number]>>(() => [
    { accessorKey: 'subject', header: 'Email', cell: ({ row }) => <Strong sub={row.original.campaign_name}>{row.original.subject}</Strong> },
    { accessorKey: 'status', header: 'Status', cell: ({ getValue }) => <Badge value={getValue()} /> },
    { accessorKey: 'recipients', header: 'Recipients', meta: { className: 'text-right' }, cell: ({ getValue }) => <span className="tabular-nums">{number(getValue())}</span> },
    { accessorKey: 'created_at', header: 'Created', cell: ({ getValue }) => <span className="text-muted">{formatDate(getValue())}</span> },
  ], []);

  const [goal, setGoal] = useGoal(me.workspace.id);
  const setupKey = `forke-mail-setup-${me.workspace.id}`;
  const [setupHidden, setSetupHidden] = useState(true);
  useEffect(() => {
    const state = window.localStorage.getItem(setupKey);
    setSetupHidden(state === 'done' || state === 'hidden');
  }, [setupKey]);
  useEffect(() => {
    if (!d || window.localStorage.getItem(setupKey)) return;
    if (me.domains.length === 0 && d.emails_sent === 0 && d.sent_last_7_days === 0) {
      window.localStorage.setItem(setupKey, 'seen');
      router.replace('/setup/');
    }
  }, [d, me.domains.length, router, setupKey]);
  const hideSetup = () => {
    window.localStorage.setItem(setupKey, 'hidden');
    setSetupHidden(true);
  };

  const events = d?.events_last_7_days || {};
  const delivered = events.delivered || 0;
  const maxEvent = Math.max(1, ...breakdown.map(([k]) => events[k] || 0));
  const { sent_this_month: month, monthly_limit: monthLimit, workspace_sent_this_month: wsMonth, plan_monthly_limit: planLimit } = me.quota;
  const first = me.user ? me.user.name.split(' ')[0] : me.workspace.name;
  const cap = planLimit > 0 ? planLimit : monthLimit;
  const sentMonth = planLimit > 0 ? wsMonth : month;

  return (
    <>
      <PageHeader
        title={`Welcome back, ${first}`}
        description={`${me.workspace.name} · ${trial ? 'Trial' : proTrial ? 'Pro (14-day trial)' : me.workspace.plan.charAt(0).toUpperCase() + me.workspace.plan.slice(1)} workspace`}
        meta={d ? <Badge value={sendingModes[d.sending_mode].label} tone={sendingModes[d.sending_mode].tone} /> : null}
        actions={(
          <>
            <ButtonLink href="/transactional/?test=1" icon={Zap}>Send test</ButtonLink>
            <ButtonLink href="/campaigns/" variant="primary" icon={Megaphone}>New broadcast</ButtonLink>
          </>
        )}
      />
      {d && !goal && !setupHidden && (me.domains.length === 0 || d.emails_sent === 0) ? <SetupBanner onDismiss={hideSetup} /> : null}
      {d && goal ? (
        <QuickStart goal={goal} domains={me.domains} hasKey={Boolean(keys && keys.keys.length)} canKeys={superAdmin} contacts={d.contacts}
          sent={d.sent_last_7_days + d.emails_sent} campaigns={d.campaigns} email={me.user?.email || 'you@example.com'} onChange={() => setGoal(null)} />
      ) : null}
      {me.warmup.active ? (
        <Card title={`Warm-up · day ${me.warmup.day} of 14`} className="mb-6" description="New projects start with a growing daily broadcast limit so inbox providers learn to trust your domain. Transactional email is never limited by warm-up."
          actions={<span className="text-[13px] text-muted tabular-nums">{number(me.warmup.used_today)} / {number(me.warmup.cap)} today</span>}>
          <Meter value={me.warmup.used_today} max={me.warmup.cap} tone="accent" />
          <p className="mt-3 text-xs text-muted">Limit grows 200 → 500 → 1,000 → 2,000 → 5,000 a day{me.warmup.ends_at ? `, and ends on ${formatDate(me.warmup.ends_at)}` : ''}.</p>
        </Card>
      ) : null}
      <div className="mb-6 grid grid-cols-2 gap-px overflow-hidden rounded-[8px] bg-line shadow-card lg:grid-cols-4">
        <Stat icon={Users} tone="accent" label="Contacts" value={d ? number(d.contacts) : <Skeleton className="h-8 w-16" />} hint={d ? `${number(d.active_contacts)} active` : ' '} />
        <Stat icon={Send} tone="blue" label="Sent today" value={d ? number(d.sent_today) : <Skeleton className="h-8 w-16" />} hint={d ? `${number(d.sent_last_7_days)} in the last 7 days` : ' '} />
        <Stat icon={Megaphone} tone="green" label="Delivery rate" value={d ? percent(delivered, d.sent_last_7_days) : <Skeleton className="h-8 w-16" />} hint="Last 7 days" />
        {trial
          ? <Stat icon={Gauge} tone="amber" label="Trial sends left" value={number(Math.max(0, me.quota.trial_limit - me.quota.trial_used))} hint={`of ${number(me.quota.trial_limit)}`} />
          : <Stat icon={Gauge} tone="amber" label="Sent this month" value={number(sentMonth)} hint={cap > 0 ? `of ${number(cap)} allowance` : 'No monthly cap'}>{cap > 0 ? <Meter value={Math.min(sentMonth, cap)} max={cap} className="mt-2" /> : null}</Stat>}
      </div>
      <div className="mb-6 grid gap-4 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
        <Card title="Engagement" description="Events recorded in the last 7 days">
          <div className="flex flex-col gap-3.5">
            {breakdown.map(([key, label, color]) => {
              const n = events[key] || 0;
              return (
                <div key={key} className="grid grid-cols-[110px_minmax(0,1fr)_64px] items-center gap-3 text-[13px]">
                  <span className="text-ink-2">{label}</span>
                  <div className="h-2 overflow-hidden rounded-[2px] bg-surface-3">
                    <div className={clsx('h-full rounded-[2px] transition-[width] duration-700', color)} style={{ width: d ? `${Math.max(n ? 2 : 0, (n / maxEvent) * 100)}%` : '0%' }} />
                  </div>
                  <span className="text-right text-ink tabular-nums">{d ? number(n) : '-'}</span>
                </div>
              );
            })}
          </div>
        </Card>
        <Card title="Sending limits" description="How fast and how much this workspace can send">
          <div className="flex flex-col">
            <div className="flex items-center justify-between border-b border-line pb-3 text-[13px]"><span className="text-muted">Send rate</span><span className="text-ink tabular-nums">{rate(me.rate_limits.send_per_second)} / second</span></div>
            <div className="flex items-center justify-between border-b border-line py-3 text-[13px]"><span className="text-muted">Daily limit</span><span className="text-ink tabular-nums">{me.quota.daily_limit > 0 ? number(me.quota.daily_limit) : 'Unlimited'}</span></div>
            <div className="flex items-center justify-between border-b border-line py-3 text-[13px]"><span className="text-muted">Monthly cap</span><span className="text-ink tabular-nums">{monthLimit > 0 ? number(monthLimit) : 'None'}</span></div>
            <div className="flex items-center justify-between pt-3 text-[13px]"><span className="text-muted">Verified identities</span><span className="text-ink tabular-nums">{me.domains.length}</span></div>
          </div>
        </Card>
      </div>
      <Card title="Recent broadcasts" flush actions={<ButtonLink size="sm" variant="ghost" href="/campaigns/">View all</ButtonLink>}>
        <DataTable
          columns={columns}
          data={d ? d.recent_emails : null}
          error={state.error}
          noun="emails"
          onRowClick={(e) => router.push(e.status === 'draft' ? `/emails/edit/?id=${e.id}` : `/emails/view/?id=${e.id}`)}
          empty={{ title: 'No broadcasts yet', hint: 'Create a campaign and write your first email.' }}
        />
      </Card>
    </>
  );
}
