/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import { planLabel, planTone, INDIA_GST_RATE, INR_LABEL, indiaGST, inrWithTax } from '../lib/plans';
import clsx from 'clsx';
import { Check, CreditCard, Download, Globe, Receipt, Server, ShieldCheck } from 'lucide-react';
import { FormEvent, useEffect, useState } from 'react';
import { api, describeError } from '../lib/api';
import { formatDate, number } from '../lib/format';
import { formatMoney, isIndiaVisitor, openRazorpayCheckout, type CheckoutSession, type RazorpayResponse } from '../lib/razorpay';
import { Modal } from './Modal';
import { useSession } from '../lib/session';
import { useToast } from '../lib/toast';
import type { BillingState, PlanSpec } from '../lib/types';
import { useLoad } from '../lib/useLoad';
import { Badge, Button, ButtonLink, Callout, Card, DefinitionRow, Field, FormError, Input, Loading, Meter } from './ui';

function planAmount(plan: PlanSpec, cycle: 'monthly' | 'yearly', currency: 'USD' | 'INR') {
  if (!plan.paid || !plan.self_serve) return { base: 0, fullYearBase: 0, gst: 0, total: 0 };
  if (currency === 'INR') {
    const base = cycle === 'yearly' ? plan.yearly_inr_base_paise : plan.monthly_inr_base_paise;
    const fullYearBase = cycle === 'yearly' ? plan.monthly_inr_base_paise * 12 : 0;
    const gst = indiaGST(base);
    return { base, fullYearBase, gst, total: base + gst };
  }
  const base = cycle === 'yearly' ? plan.yearly_usd_cents : plan.monthly_usd_cents;
  const fullYearBase = cycle === 'yearly' ? plan.monthly_usd_cents * 12 : 0;
  return { base, fullYearBase, gst: 0, total: base };
}

function daysLeft(iso: string | null): number {
  if (!iso) return 0;
  const diff = new Date(iso).getTime() - Date.now();
  return Math.max(0, Math.ceil(diff / 86_400_000));
}

export default function BillingSettings() {
  const toast = useToast();
  const { canManage, refreshMe } = useSession();
  const [state, reload] = useLoad(() => api<BillingState>('GET', '/api/billing'), []);
  const [cycle, setCycle] = useState<'monthly' | 'yearly'>('monthly');
  const [currency, setCurrency] = useState<'USD' | 'INR'>('USD');
  const [country, setCountry] = useState('');
  const [gstin, setGstin] = useState('');
  const [busyPlan, setBusyPlan] = useState<string | null>(null);
  const [addonBlocks, setAddonBlocks] = useState(1);
  const [savingTax, setSavingTax] = useState(false);
  const [error, setError] = useState('');
  const [review, setReview] = useState<{ session: CheckoutSession; onPaid: (resp: RazorpayResponse) => Promise<void> } | null>(null);

  useEffect(() => {
    if (!state.data) return;
    setCycle(state.data.billing_cycle || 'monthly');
    const indiaVisitor = isIndiaVisitor(state.data.billing_country || state.data.detected_country);
    const resolvedCountry = state.data.billing_country || (indiaVisitor ? 'IN' : '');
    setCountry(resolvedCountry);
    if (state.data.has_subscription && state.data.billing_currency) {
      setCurrency(state.data.billing_currency);
    } else {
      setCurrency(indiaVisitor ? 'INR' : 'USD');
    }
    setGstin(state.data.gstin || '');
  }, [state.data]);

  if (state.error) return <Card><p className="text-sm text-danger">{state.error}</p></Card>;
  if (!state.data) return <Loading />;

  const d = state.data;
  const addon = d.email_addons;
  const addonBlocksLeft = Math.max(0, Math.floor((addon.max_emails - addon.purchased) / 1000));
  const selectedBlocks = Math.min(addonBlocks, addonBlocksLeft);
  const nextPlan = [...d.plans]
    .filter((p) => p.paid && p.self_serve && p.monthly_emails > d.plan_spec.monthly_emails)
    .sort((a, b) => a.monthly_emails - b.monthly_emails)[0];
  const nextPlanTotal = nextPlan ? planAmount(nextPlan, 'monthly', d.billing_currency).total : 0;
  const currentMonthly = planAmount(d.plan_spec, 'monthly', d.billing_currency).total;

  const buyAddon = async () => {
    setBusyPlan('email-addon');
    setError('');
    try {
      const purchase = await api<{ checkout_url: string }>('POST', '/api/billing/email-addons', { blocks: selectedBlocks });
      window.location.assign(purchase.checkout_url);
    } catch (err) {
      setError(describeError(err));
      setBusyPlan(null);
      reload();
    }
  };

  const inTrial = d.plan === 'pro' && Boolean(d.trial_ends_at) && !d.has_subscription;
  const trialDays = daysLeft(d.trial_ends_at);
  const currencyReady = currency === 'INR' ? d.razorpay.inr_ready : d.razorpay.usd_ready;
  const ipReady = currency === 'INR' ? d.razorpay.dedicated_ip_inr : d.razorpay.dedicated_ip_usd;
  const indiaFirst = isIndiaVisitor(d.billing_country || d.detected_country);
  const currencyOrder: Array<{ id: 'INR' | 'USD'; label: string }> = indiaFirst
    ? [{ id: 'INR', label: INR_LABEL }, { id: 'USD', label: 'International (USD)' }]
    : [{ id: 'USD', label: 'International (USD)' }, { id: 'INR', label: INR_LABEL }];

  const saveTax = async (e: FormEvent) => {
    e.preventDefault();
    setSavingTax(true);
    setError('');
    try {
      const res = await api<{ country: string; gstin: string; currency: 'USD' | 'INR' }>('PUT', '/api/billing/tax', {
        country: country.trim().toUpperCase(),
        gstin: gstin.trim().toUpperCase(),
      });
      setCountry(res.country);
      setGstin(res.gstin);
      setCurrency(res.country === 'IN' ? 'INR' : currency);
      toast('Billing & tax settings saved.', 'success');
      reload();
    } catch (err) {
      setError(describeError(err));
    } finally {
      setSavingTax(false);
    }
  };


  const subscribe = async (planId: string) => {
    setBusyPlan(planId);
    setError('');
    try {
      const session = await api<CheckoutSession>('POST', '/api/billing/subscribe', {
        plan: planId,
        cycle,
        currency,
        country: country.trim().toUpperCase(),
        gstin: gstin.trim().toUpperCase(),
      });
      setReview({
        session,
        onPaid: async (resp) => {
          try {
            await api('POST', '/api/billing/verify', resp);
            toast(`Upgraded to ${session.plan_name ?? planId} plan.`, 'success');
            await refreshMe();
            reload();
          } catch (verifyErr) {
            setError(describeError(verifyErr));
          } finally {
            setBusyPlan(null);
          }
        },
      });
    } catch (err) {
      setError(describeError(err));
      setBusyPlan(null);
    }
  };

  const closeReview = () => {
    setReview(null);
    setBusyPlan(null);
  };

  const pay = async () => {
    if (!review) return;
    const { session, onPaid } = review;
    setReview(null);
    try {
      await openRazorpayCheckout(session, onPaid, () => setBusyPlan(null));
    } catch (err) {
      setError(describeError(err));
      setBusyPlan(null);
    }
  };

  const cancelSub = async () => {
    setBusyPlan('cancel');
    setError('');
    try {
      await api('POST', '/api/billing/cancel');
      toast(inTrial ? 'Moved workspace to the Hobby plan.' : 'Subscription will cancel at the end of this billing period.', 'success');
      await refreshMe();
      reload();
    } catch (err) {
      setError(describeError(err));
    } finally {
      setBusyPlan(null);
    }
  };

  const toggleDedicatedIP = async (enabled: boolean) => {
    setBusyPlan('dedicated_ip');
    setError('');
    try {
      if (!enabled) {
        await api('POST', '/api/billing/dedicated-ip', { enabled: false });
        toast('Dedicated IP add-on cancelled.', 'success');
        await refreshMe();
        reload();
        setBusyPlan(null);
        return;
      }
      const session = await api<CheckoutSession>('POST', '/api/billing/dedicated-ip', { enabled: true, currency });
      setReview({
        session,
        onPaid: async (resp) => {
          try {
            await api('POST', '/api/billing/verify', resp);
            toast('Dedicated IP add-on activated.', 'success');
            await refreshMe();
            reload();
          } catch (verifyErr) {
            setError(describeError(verifyErr));
          } finally {
            setBusyPlan(null);
          }
        },
      });
    } catch (err) {
      setError(describeError(err));
      setBusyPlan(null);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      {review ? <CheckoutReview session={review.session} onClose={closeReview} onPay={pay} /> : null}
      {inTrial ? (
        <Callout tone="accent" title={`Team trial active · ${trialDays} day${trialDays === 1 ? '' : 's'} remaining`}>
          You have full Team limits (60,000 emails/month, 15,000 contacts, 20 domains, 10 webhooks, 60-day retention) until{' '}
          {d.trial_ends_at ? formatDate(d.trial_ends_at) : 'the trial ends'}. If you don&apos;t upgrade, your workspace moves to Hobby automatically and keeps working.
        </Callout>
      ) : null}

      {d.cancel_at_period_end && d.current_period_end ? (
        <Callout tone="warn" title="Subscription cancels at period end">
          Your {d.plan_spec.name} plan stays active until {formatDate(d.current_period_end)}, then moves to Hobby.
        </Callout>
      ) : null}

      <Card
        title="Current plan & allowance"
        icon={CreditCard}
        actions={
          <div className="flex items-center gap-2">
            <Badge tone={planTone(d.plan)}>{planLabel(d.plan, Boolean(d.trial_ends_at) && d.plan === 'pro')}</Badge>
            {d.has_subscription ? <Badge value={d.subscription_status} /> : null}
          </div>
        }
      >
        <div className="grid gap-5 md:grid-cols-4">
          <div>
            <div className="text-[13px] text-muted">Emails this month</div>
            <div className="mt-1 text-2xl font-semibold text-ink tabular-nums">{number(d.usage.sent_this_month)}</div>
            <div className="mb-2 text-xs text-muted">
              {d.usage.monthly_limit > 0 ? `of ${number(d.usage.monthly_limit)} included` : 'Custom allowance'}
            </div>
            {d.usage.monthly_limit > 0 ? <Meter value={Math.min(d.usage.sent_this_month, d.usage.monthly_limit)} max={d.usage.monthly_limit} /> : null}
            {d.usage.extra_emails > 0 ? (
              <div className="mt-2 text-xs text-accent-ink">
                {number(d.usage.extra_emails)} extra emails used
              </div>
            ) : null}
          </div>
          <div>
            <div className="text-[13px] text-muted">Broadcast contacts</div>
            <div className="mt-1 text-2xl font-semibold text-ink tabular-nums">{number(d.usage.contacts)}</div>
            <div className="mb-2 text-xs text-muted">{d.usage.max_contacts > 0 ? `of ${number(d.usage.max_contacts)} limit` : 'Custom'}</div>
            {d.usage.max_contacts > 0 ? <Meter value={d.usage.contacts} max={d.usage.max_contacts} /> : null}
          </div>
          <div>
            <div className="text-[13px] text-muted">Sending domains</div>
            <div className="mt-1 text-2xl font-semibold text-ink tabular-nums">{number(d.usage.domains)}</div>
            <div className="mb-2 text-xs text-muted">{d.usage.max_domains > 0 ? `of ${number(d.usage.max_domains)} limit` : 'Custom'}</div>
            {d.usage.max_domains > 0 ? <Meter value={d.usage.domains} max={d.usage.max_domains} /> : null}
          </div>
          <div>
            <div className="text-[13px] text-muted">Webhooks &amp; retention</div>
            <div className="mt-1 text-2xl font-semibold text-ink tabular-nums">
              {number(d.usage.webhooks)}
              <span className="text-sm font-normal text-muted">{d.usage.max_webhooks > 0 ? ` / ${number(d.usage.max_webhooks)}` : ''}</span>
            </div>
            <div className="text-xs text-muted">{d.usage.retention_days}-day data retention</div>
          </div>
        </div>
        {(d.has_subscription || inTrial) && !d.cancel_at_period_end && canManage ? (
          <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
            <span className="text-xs text-muted">
              {d.current_period_end ? `Current period ends ${formatDate(d.current_period_end)}. ` : ''}
              {addon.max_emails > 0 ? 'Buy extra emails in Billing when you need more than your included allowance.' : d.plan === 'free' ? 'The Hobby plan pauses at 3,000 emails/month or 100/day.' : ''}
            </span>
            <Button size="sm" onClick={cancelSub} loading={busyPlan === 'cancel'}>
              {inTrial ? 'End Team trial early' : 'Cancel at period end'}
            </Button>
          </div>
        ) : null}
      </Card>

      <Card
        title="Choose a plan"
        icon={ShieldCheck}
        description="Every plan includes Email API, SMTP, broadcasts, templates, workflows, webhooks, CLI & MCP."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <div className="inline-flex rounded-[6px] bg-surface-3 p-0.5 text-xs">
              {currencyOrder.map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setCurrency(opt.id)}
                  className={clsx('cursor-pointer rounded-[4px] px-2.5 py-1 font-medium transition', currency === opt.id ? 'bg-surface text-ink shadow-xs' : 'text-muted hover:text-ink')}
                >
                  {opt.label}
                </button>
              ))}
            </div>
            <div className="inline-flex rounded-[6px] bg-surface-3 p-0.5 text-xs">
              <button type="button" onClick={() => setCycle('monthly')} className={clsx('cursor-pointer rounded-[4px] px-2.5 py-1 font-medium transition', cycle === 'monthly' ? 'bg-surface text-ink shadow-xs' : 'text-muted hover:text-ink')}>
                Monthly
              </button>
              <button type="button" onClick={() => setCycle('yearly')} className={clsx('cursor-pointer rounded-[4px] px-2.5 py-1 font-medium transition', cycle === 'yearly' ? 'bg-surface text-ink shadow-xs' : 'text-muted hover:text-ink')}>
                Yearly (2 mo free)
              </button>
            </div>
          </div>
        }
      >
        {!d.razorpay.enabled ? (
          <div className="mb-4">
            <Callout tone="warn" title="Razorpay keys not configured">
              Add RAZORPAY_KEY_ID and RAZORPAY_KEY_SECRET in your environment to enable self-serve checkout.
            </Callout>
          </div>
        ) : !currencyReady ? (
          <div className="mb-4">
            <Callout tone="warn" title={`${currency} plans are not active yet`}>
              {currency === 'USD'
                ? `International USD payments are pending activation in Razorpay. Switch to ${INR_LABEL} to test checkout right now.`
                : 'INR Razorpay plan IDs are missing from server configuration.'}
            </Callout>
          </div>
        ) : null}

        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {d.plans.filter((p) => p.id !== 'enterprise').map((p) => {
            const amt = planAmount(p, cycle, currency);
            const isCurrent = d.plan === p.id && (!inTrial || p.id !== 'pro') && d.billing_cycle === cycle && (p.id === 'free' || d.has_subscription);
            const isCurrentTrial = d.plan === p.id && inTrial;
            const highlight = p.id === 'pro';
            return (
              <div
                key={p.id}
                className={clsx(
                  'flex flex-col justify-between rounded-[8px] border p-4',
                  highlight ? 'border-accent/50 bg-accent-soft/30' : 'border-line bg-surface-2',
                )}
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold text-ink">{p.name}</span>
                    {p.id === 'pro' ? <Badge tone="accent" dot={false}>Most popular</Badge> : null}
                    {isCurrentTrial ? <Badge value="trial" /> : null}
                  </div>
                  <div className="mt-3 flex flex-wrap items-baseline gap-1.5">
                    {p.paid && cycle === 'yearly' && amt.fullYearBase > amt.base ? (
                      <s className="text-base font-normal text-faint tabular-nums">{formatMoney(amt.fullYearBase, currency)}</s>
                    ) : null}
                    <span className="text-2xl font-semibold text-ink tabular-nums">
                      {p.paid ? formatMoney(amt.base, currency) : formatMoney(0, currency)}
                    </span>
                    <span className="text-xs text-muted">/ {cycle === 'yearly' ? 'yr' : 'mo'}</span>
                  </div>
                  {p.paid && currency === 'INR' && amt.gst > 0 ? (
                    <p className="mt-1 text-[11.5px] text-muted tabular-nums">
                      + {INDIA_GST_RATE}% GST ({formatMoney(amt.gst, 'INR')}) = <span className="font-medium text-ink">{formatMoney(amt.total, 'INR')}</span>
                    </p>
                  ) : (
                    <p className="mt-1 text-[11.5px] text-muted">
                      {p.paid ? 'Excludes applicable taxes' : 'Free forever · no card needed'}
                    </p>
                  )}

                  <ul className="mt-4 flex flex-col gap-1.5 border-t border-line pt-3 text-xs text-ink-2">
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{number(p.monthly_emails)} emails / month</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{p.max_team_members === 1 ? 'Owner only' : p.max_team_members > 1 ? `${number(p.max_team_members)} team seats including owner` : 'Custom team seats'}</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{p.daily_limit > 0 ? `${number(p.daily_limit)} / day cap` : 'No daily limit'}</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{number(p.max_contacts)} contacts</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{number(p.max_domains)} sending domains</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{number(p.max_webhooks)} webhook endpoint{p.max_webhooks === 1 ? '' : 's'}</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{p.retention_days}-day data retention</li>
                    {p.self_serve && p.overage_allowed ? (
                      <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" /><span>Up to {number(p.monthly_emails / 5)} prepaid extras at <span className="whitespace-nowrap">{currency === 'INR' ? '₹70' : '$0.70'}/1,000</span></span></li>
                    ) : null}
                  </ul>
                </div>

                <div className="mt-5">
                  {p.id === 'free' ? (
                    <Button className="w-full" disabled>
                      {d.plan === 'free' ? 'Current plan' : 'Default fallback'}
                    </Button>
                  ) : (
                    <Button
                      variant={highlight ? 'primary' : 'secondary'}
                      className="w-full"
                      disabled={!canManage || !d.razorpay.enabled || !currencyReady || isCurrent}
                      loading={busyPlan === p.id}
                      onClick={() => subscribe(p.id)}
                    >
                      {isCurrent ? 'Current plan' : isCurrentTrial ? 'Subscribe to Team' : `Choose ${p.name}`}
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </div>

        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-[8px] border border-dashed border-line bg-surface-2 px-4 py-3 text-xs">
          <div>
            <span className="font-semibold text-ink">Enterprise</span>
            <span className="text-muted"> · Custom volume and team seats, dedicated IPs, custom retention and SLA.</span>
          </div>
          <ButtonLink size="sm" href="mailto:support@forke.space?subject=Forke%20Mail%20Enterprise">Talk to support@forke.space</ButtonLink>
        </div>
      </Card>

      {d.plan === 'scale' || d.plan === 'enterprise' ? (
        <Card
          title="Dedicated IP add-on"
          icon={Server}
          description={`Send from your own dedicated IP address on Business ($30/mo USD or ${inrWithTax('₹3,000/mo')} INR).`}
          actions={<Badge value={d.dedicated_ip ? 'active' : 'draft'}>{d.dedicated_ip ? 'Enabled' : 'Not enabled'}</Badge>}
        >
          <div className="flex flex-wrap items-center justify-between gap-4">
            <p className="text-xs text-muted">
              {d.dedicated_ip
                ? 'Dedicated IP is active on this workspace.'
                : 'Add a dedicated sending IP billed monthly alongside your Business plan.'}
            </p>
            {d.plan === 'scale' && canManage ? (
              d.dedicated_ip ? (
                <Button size="sm" onClick={() => toggleDedicatedIP(false)} loading={busyPlan === 'dedicated_ip'}>Remove Dedicated IP</Button>
              ) : (
                <Button size="sm" variant="primary" disabled={!ipReady} onClick={() => toggleDedicatedIP(true)} loading={busyPlan === 'dedicated_ip'}>
                  Add Dedicated IP ({currency === 'INR' ? inrWithTax('₹3,000/mo') : '$30/mo'})
                </Button>
              )
            ) : null}
          </div>
        </Card>
      ) : null}

      <Card title="Billing region & tax details" icon={Globe} description={INDIA_GST_RATE > 0 ? `Customers in India are billed in INR with ${INDIA_GST_RATE}% GST shown separately; international customers are billed in USD.` : 'Customers in India are billed in INR; international customers are billed in USD.'}>
        <form onSubmit={saveTax} className="grid gap-4 sm:grid-cols-[160px_minmax(0,1fr)_auto] sm:items-end">
          <Field label="Country code" hint="2-letter ISO (IN, US, GB...)">
            <Input
              maxLength={2}
              value={country}
              disabled={!canManage}
              onChange={(e) => {
                const next = e.target.value.toUpperCase();
                setCountry(next);
                if (next === 'IN') setCurrency('INR');
              }}
              placeholder="IN"
            />
          </Field>
          <Field label="GSTIN (optional, India)" hint="Shown on your invoices if provided.">
            <Input value={gstin} disabled={!canManage} onChange={(e) => setGstin(e.target.value.toUpperCase())} placeholder="22AAAAA0000A1Z5" />
          </Field>
          {canManage ? <Button type="submit" loading={savingTax}>Save tax info</Button> : null}
        </form>
      </Card>

      <FormError>{error}</FormError>

      {(addon.enabled || addon.checkout_url || addon.purchased > 0) ? (
        <Card title="Extra emails" icon={CreditCard} description="Prepaid in blocks of 1,000, up to 20% of your plan’s monthly allowance.">
          <DefinitionRow label="Monthly add-on cap">{number(addon.max_emails)} emails</DefinitionRow>
          <DefinitionRow label="Purchased this month">{number(addon.purchased)} emails</DefinitionRow>
          <DefinitionRow label="Expires">{new Date(addon.expires_at).toISOString().slice(0, 10)} at 00:00 UTC</DefinitionRow>
          {addon.checkout_url ? (
            <div className="mt-4 flex flex-wrap gap-2">
              <ButtonLink href={addon.checkout_url} variant="primary" className="h-9">Continue to Razorpay</ButtonLink>
              <Button className="h-9" onClick={reload}>Check payment</Button>
            </div>
          ) : addon.enabled && canManage && addonBlocksLeft > 0 ? (
            <>
              <div className="mt-4 flex flex-wrap items-end gap-3">
                <div className="min-w-48 flex-1">
                  <label htmlFor="extra-email-quantity" className="flex justify-between gap-3 text-sm font-medium text-ink">
                    <span>Extra emails</span><span className="tabular-nums">{number(selectedBlocks * 1000)}</span>
                  </label>
                  <input id="extra-email-quantity" type="range" min={1} max={addonBlocksLeft} step={1}
                    value={selectedBlocks} aria-valuetext={`${number(selectedBlocks * 1000)} emails`}
                    disabled={addonBlocksLeft === 1 || Boolean(busyPlan)}
                    onChange={(e) => setAddonBlocks(Number(e.target.value))}
                    className="mt-1 block h-8 w-full accent-accent" />
                  <div className="flex justify-between gap-3 text-xs tabular-nums text-muted">
                    <span>1,000</span><span>{number(addonBlocksLeft * 1000)} left to buy</span>
                  </div>
                </div>
                <Button className="h-9" variant="primary" onClick={buyAddon} loading={busyPlan === 'email-addon'} disabled={Boolean(busyPlan)}>
                  Pay {formatMoney(selectedBlocks * addon.price_per_block, d.billing_currency)}
                </Button>
              </div>
              <p className="mt-2 text-xs text-muted">Extra emails are available after payment and expire at the monthly reset. An active paid plan is required to use them.</p>
              {nextPlan && d.billing_cycle === 'monthly' && nextPlanTotal < currentMonthly + selectedBlocks * addon.price_per_block ? (
                <p className="mt-2 text-xs text-muted">{nextPlan.name} includes {number(nextPlan.monthly_emails)} emails for {formatMoney(nextPlanTotal, d.billing_currency)}/mo. Switching plans starts a new billing period.</p>
              ) : null}
            </>
          ) : null}
        </Card>
      ) : null}

      <Card title="Invoices" icon={Receipt} flush={d.invoices.length > 0}>
        {d.invoices.length === 0 ? (
          <p className="text-[13px] text-muted">No charges recorded yet.</p>
        ) : (
          <div className="divide-y divide-line">
            {d.invoices.map((inv) => (
              <div key={inv.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 text-[13px]">
                <div className="flex items-center gap-2.5">
                  <Badge value={inv.status} />
                  <div>
                    <div className="font-medium text-ink">
                      <span className="mr-2 font-mono text-[12px] text-muted">{inv.invoice_number}</span>
                      {inv.kind === 'overage' ? 'Extra emails' : inv.kind === 'dedicated_ip' ? 'Dedicated IP' : `${planLabel(inv.plan)} plan`}
                      {inv.extra_emails > 0 ? ` (${number(inv.extra_emails)} extra emails)` : ''}
                    </div>
                    <div className="text-xs text-muted">
                      {formatDate(inv.created_at)}
                      {inv.period_key ? ` · Period ${inv.period_key}` : ''}
                      {inv.gst_amount_minor > 0 ? ` · Base ${formatMoney(inv.base_amount_minor, inv.currency)} + GST ${formatMoney(inv.gst_amount_minor, inv.currency)}` : ''}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-3">
                  <div className="font-semibold text-ink tabular-nums">{formatMoney(inv.total_amount_minor, inv.currency)}</div>
                  {inv.status !== 'failed' ? (
                    <a
                      href={`/api/billing/invoices/${inv.id}/pdf`}
                      download
                      className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line bg-surface px-2.5 text-xs font-medium text-ink hover:bg-surface-3"
                    >
                      <Download className="size-3.5" />PDF
                    </a>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card title="Policies & support">
        <DefinitionRow label="Terms & conditions"><a className="text-accent-ink hover:underline" href="https://www.forke.space/terms" target="_blank" rel="noreferrer">forke.space/terms</a></DefinitionRow>
        <DefinitionRow label="Privacy policy"><a className="text-accent-ink hover:underline" href="https://www.forke.space/privacy" target="_blank" rel="noreferrer">forke.space/privacy</a></DefinitionRow>
        <DefinitionRow label="Refund & cancellation"><a className="text-accent-ink hover:underline" href="https://www.forke.space/refund" target="_blank" rel="noreferrer">forke.space/refund</a></DefinitionRow>
        <DefinitionRow label="Support email"><a className="text-accent-ink hover:underline" href="mailto:support@forke.space">support@forke.space</a></DefinitionRow>
      </Card>
    </div>
  );
}

function CheckoutReview({ session, onClose, onPay }: { session: CheckoutSession; onClose: () => void; onPay: () => void }) {
  const currency = session.currency;
  const total = session.total_amount ?? 0;
  const gst = session.gst_amount ?? 0;
  const base = session.base_amount ?? total;
  const yearly = session.cycle === 'yearly';
  const title = session.kind === 'dedicated_ip' ? 'Dedicated IP add-on' : `${session.plan_name ?? 'Forke Mail'} plan`;
  return (
    <Modal
      title="Review your plan"
      description="Check the details, then continue to Razorpay to pay securely."
      onClose={onClose}
      footer={
        <div className="flex w-full items-center justify-end gap-2">
          <Button className="h-9" onClick={onClose}>Cancel</Button>
          <Button className="h-9" variant="primary" icon={ShieldCheck} onClick={onPay}>Continue to payment</Button>
        </div>
      }
    >
      <div className="flex items-baseline justify-between gap-4">
        <div>
          <div className="text-sm font-semibold text-ink">{title}</div>
          <div className="mt-0.5 text-[13px] text-muted">Billed {yearly ? 'yearly' : 'monthly'}</div>
        </div>
        <div className="text-right">
          <div className="text-2xl font-semibold tracking-tight text-ink tabular-nums">{formatMoney(total, currency)}</div>
          <div className="text-[12px] text-muted">per {yearly ? 'year' : 'month'}</div>
        </div>
      </div>
      <div className="mt-4 rounded-lg border border-line px-4">
        <DefinitionRow label="Price">{formatMoney(base, currency)}</DefinitionRow>
        {gst > 0 ? <DefinitionRow label={`GST (${session.gst_rate ?? 18}%)`}>{formatMoney(gst, currency)}</DefinitionRow> : null}
        <DefinitionRow label="Due today"><span className="font-semibold tabular-nums">{formatMoney(total, currency)}</span></DefinitionRow>
        <DefinitionRow label="Renews">Every {yearly ? 'year' : 'month'} until you cancel</DefinitionRow>
      </div>
      <ul className="mt-4 flex flex-col gap-2 text-[13px] text-muted">
        <li className="flex items-start gap-2"><Check className="mt-0.5 size-3.5 shrink-0 text-accent" />Cancel anytime from Billing. Your plan stays active until the end of the period you paid for.</li>
        <li className="flex items-start gap-2"><Check className="mt-0.5 size-3.5 shrink-0 text-accent" />A receipt is emailed to you after every payment.</li>
        <li className="flex items-start gap-2"><Check className="mt-0.5 size-3.5 shrink-0 text-accent" />Payments are processed by Razorpay. Forke never sees your card or UPI details.</li>
      </ul>
    </Modal>
  );
}
