/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import { INDIA_GST_RATE, INR_LABEL, indiaGST, inrWithTax } from '../lib/plans';
import clsx from 'clsx';
import { Check } from 'lucide-react';
import Link from 'next/link';
import { useEffect, useState } from 'react';
import { formatMoney, isIndiaVisitor } from '../lib/razorpay';
import { number } from '../lib/format';
import type { PlanSpec } from '../lib/types';

export const fallbackPlans: PlanSpec[] = [
  { id: 'free', name: 'Hobby', paid: false, self_serve: true, monthly_emails: 3000, daily_limit: 100, max_team_members: 1, max_contacts: 1000, max_domains: 3, max_webhooks: 1, retention_days: 30, overage_allowed: false, overage_usd_per_1k_cents: 0, overage_inr_per_1k_paise: 0, dedicated_ip_eligible: false, dedicated_ip_included: false, monthly_usd_cents: 0, yearly_usd_cents: 0, monthly_inr_base_paise: 0, yearly_inr_base_paise: 0, dedicated_ip_usd_cents: 0, dedicated_ip_inr_base_paise: 0 },
  { id: 'starter', name: 'Indie', paid: true, self_serve: true, monthly_emails: 20000, daily_limit: 0, max_team_members: 2, max_contacts: 5000, max_domains: 5, max_webhooks: 3, retention_days: 30, overage_allowed: true, overage_usd_per_1k_cents: 70, overage_inr_per_1k_paise: 7000, monthly_usd_cents: 700, yearly_usd_cents: 7000, monthly_inr_base_paise: 70000, yearly_inr_base_paise: 700000, dedicated_ip_eligible: false, dedicated_ip_included: false, dedicated_ip_usd_cents: 0, dedicated_ip_inr_base_paise: 0 },
  { id: 'pro', name: 'Team', paid: true, self_serve: true, monthly_emails: 60000, daily_limit: 0, max_team_members: 5, max_contacts: 15000, max_domains: 20, max_webhooks: 10, retention_days: 60, overage_allowed: true, overage_usd_per_1k_cents: 70, overage_inr_per_1k_paise: 7000, monthly_usd_cents: 1500, yearly_usd_cents: 15000, monthly_inr_base_paise: 150000, yearly_inr_base_paise: 1500000, dedicated_ip_eligible: false, dedicated_ip_included: false, dedicated_ip_usd_cents: 0, dedicated_ip_inr_base_paise: 0 },
  { id: 'scale', name: 'Business', paid: true, self_serve: true, monthly_emails: 200000, daily_limit: 0, max_team_members: 100, max_contacts: 75000, max_domains: 1000, max_webhooks: 20, retention_days: 90, overage_allowed: true, overage_usd_per_1k_cents: 70, overage_inr_per_1k_paise: 7000, dedicated_ip_eligible: true, dedicated_ip_included: false, monthly_usd_cents: 7500, yearly_usd_cents: 75000, monthly_inr_base_paise: 750000, yearly_inr_base_paise: 7500000, dedicated_ip_usd_cents: 3000, dedicated_ip_inr_base_paise: 300000 },
  { id: 'enterprise', name: 'Enterprise', paid: true, self_serve: false, monthly_emails: 0, daily_limit: 0, max_team_members: 0, max_contacts: 0, max_domains: 0, max_webhooks: 0, retention_days: 90, overage_allowed: true, overage_usd_per_1k_cents: 70, overage_inr_per_1k_paise: 7000, dedicated_ip_eligible: true, dedicated_ip_included: true, monthly_usd_cents: 0, yearly_usd_cents: 0, monthly_inr_base_paise: 0, yearly_inr_base_paise: 0, dedicated_ip_usd_cents: 0, dedicated_ip_inr_base_paise: 0 },
];

export default function PublicPricing() {
  const [plans, setPlans] = useState<PlanSpec[]>(fallbackPlans);
  const [cycle, setCycle] = useState<'monthly' | 'yearly'>('monthly');
  const [currency, setCurrency] = useState<'USD' | 'INR'>('USD');
  const [indiaFirst, setIndiaFirst] = useState(false);

  useEffect(() => {
    const localIndia = isIndiaVisitor();
    setIndiaFirst(localIndia);
    setCurrency(localIndia ? 'INR' : 'USD');

    fetch('/api/public/pricing')
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d?.plans?.length) setPlans(d.plans);
        if (d?.detected_country) {
          const isIN = isIndiaVisitor(d.detected_country);
          setIndiaFirst(isIN);
          setCurrency(isIN ? 'INR' : 'USD');
        }
      })
      .catch(() => {});
  }, []);

  const priceFor = (p: PlanSpec) => {
    if (!p.paid || !p.self_serve) return { base: 0, fullYearBase: 0, gst: 0, total: 0 };
    if (currency === 'INR') {
      const base = cycle === 'yearly' ? p.yearly_inr_base_paise : p.monthly_inr_base_paise;
      const fullYearBase = cycle === 'yearly' ? p.monthly_inr_base_paise * 12 : 0;
      const gst = indiaGST(base);
      return { base, fullYearBase, gst, total: base + gst };
    }
    const base = cycle === 'yearly' ? p.yearly_usd_cents : p.monthly_usd_cents;
    const fullYearBase = cycle === 'yearly' ? p.monthly_usd_cents * 12 : 0;
    return { base, fullYearBase, gst: 0, total: base };
  };

  const currencyOrder: Array<{ id: 'INR' | 'USD'; label: string }> = indiaFirst
    ? [{ id: 'INR', label: INR_LABEL }, { id: 'USD', label: 'USD ($)' }]
    : [{ id: 'USD', label: 'USD ($)' }, { id: 'INR', label: INR_LABEL }];

  return (
    <section id="pricing" aria-labelledby="pricing-title" className="mail-rail scroll-mt-24 py-24">
        <div className="flex flex-col items-center gap-6 text-center">
          <div>
            <p className="font-mono text-xs tracking-[0.12em] text-accent uppercase">Pricing &amp; plans</p>
            <h2 id="pricing-title" className="mail-section-title">Start free. Scale when you need to.</h2>
            <p className="mx-auto mt-4 max-w-xl text-base leading-7 text-muted">
              Forke Mail handles transactional email and broadcasts in one allowance. New accounts start with a 14-day Team trial, then move to Hobby if you don&apos;t upgrade.
            </p>
          </div>
          <div className="flex flex-wrap items-center justify-center gap-2">
            <div className="inline-flex rounded-[6px] bg-surface-3 p-0.5 text-xs">
              {currencyOrder.map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  aria-pressed={currency === opt.id}
                  onClick={() => setCurrency(opt.id)}
                  className={clsx('cursor-pointer rounded-[4px] px-3 py-1.5 font-medium', currency === opt.id ? 'bg-surface text-ink shadow-xs' : 'text-muted')}
                >
                  {opt.label}
                </button>
              ))}
            </div>
            <div className="inline-flex rounded-[6px] bg-surface-3 p-0.5 text-xs">
              <button type="button" aria-pressed={cycle === 'monthly'} onClick={() => setCycle('monthly')} className={clsx('cursor-pointer rounded-[4px] px-3 py-1.5 font-medium', cycle === 'monthly' ? 'bg-surface text-ink shadow-xs' : 'text-muted')}>Monthly</button>
              <button type="button" aria-pressed={cycle === 'yearly'} onClick={() => setCycle('yearly')} className={clsx('cursor-pointer rounded-[4px] px-3 py-1.5 font-medium', cycle === 'yearly' ? 'bg-surface text-ink shadow-xs' : 'text-muted')}>Yearly (2 months free)</button>
            </div>
          </div>
        </div>

        <div className="mt-10 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {plans.filter((p) => p.id !== 'enterprise').map((p) => {
            const amt = priceFor(p);
            const hl = p.id === 'pro';
            return (
              <div key={p.id} className={clsx('flex flex-col justify-between rounded-xl border p-5 xl:p-6', hl ? 'border-accent/50 bg-surface' : 'border-line bg-surface')}>
                <div>
                  <div className="flex items-center justify-between">
                    <h2 className="text-base font-semibold">{p.name}</h2>
                  </div>
                  <div className="mt-4 flex flex-wrap items-baseline gap-1.5">
                    {p.paid && cycle === 'yearly' && amt.fullYearBase > amt.base ? (
                      <s className="text-lg font-normal text-faint tabular-nums">{formatMoney(amt.fullYearBase, currency)}</s>
                    ) : null}
                    <span className="text-[2.4rem] font-medium tracking-[-0.06em] tabular-nums">{p.paid ? formatMoney(amt.base, currency) : formatMoney(0, currency)}</span>
                    <span className="text-xs text-muted">/ {cycle === 'yearly' ? 'year' : 'mo'}</span>
                  </div>
                  <p className="mt-1 text-xs text-muted">
                    {p.paid && currency === 'INR' && amt.gst > 0
                      ? `+ ${INDIA_GST_RATE}% GST (${formatMoney(amt.gst, 'INR')}) = ${formatMoney(amt.total, 'INR')}`
                      : p.paid ? (currency === 'INR' ? 'Billed in INR' : 'Exclusive of applicable taxes') : 'Free forever'}
                  </p>
                  <ul className="mt-5 flex flex-col gap-2 border-t border-line pt-4 text-xs text-ink-2">
                    <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />{number(p.monthly_emails)} emails / month</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 shrink-0 text-accent" />{p.max_team_members === 1 ? 'Owner only' : p.max_team_members > 1 ? `${number(p.max_team_members)} team seats including owner` : 'Custom team seats'}</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />{p.daily_limit > 0 ? `${number(p.daily_limit)} / day limit` : 'No daily limit'}</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />{number(p.max_contacts)} contacts</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />{number(p.max_domains)} sending domains</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />{number(p.max_webhooks)} webhook endpoint{p.max_webhooks === 1 ? '' : 's'}</li>
                    <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />{p.retention_days}-day data retention</li>
                    {p.self_serve && p.overage_allowed ? (
                      <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" /><span>Up to {number(p.monthly_emails / 5)} prepaid extras at <span className="whitespace-nowrap">{formatMoney(currency === 'INR' ? p.overage_inr_per_1k_paise : p.overage_usd_per_1k_cents, currency)}/1,000</span></span></li>
                    ) : null}
                    {p.dedicated_ip_eligible ? (
                      <li className="flex items-center gap-2"><Check className="size-3.5 text-accent" />Dedicated IP: {currency === 'INR' ? inrWithTax('₹3,000/mo') : '$30/mo'}</li>
                    ) : null}
                  </ul>
                </div>
                <Link
                  href="/login/?access=1"
                  className={clsx('mt-6 flex min-h-10 items-center justify-center rounded-lg px-3 text-center text-xs font-medium', hl ? 'bg-accent text-[#1a0a00]' : 'bg-surface-3 text-ink hover:bg-line')}
                >
                  Request early access
                </Link>
              </div>
            );
          })}
        </div>

        <div className="mt-6 flex flex-wrap items-center justify-between gap-4 rounded-[10px] border border-dashed border-line bg-surface p-5 text-sm">
          <div>
            <span className="font-semibold">Enterprise</span>
            <span className="text-muted"> · Custom volume and team seats, dedicated IPs included, custom retention and tailored agreement.</span>
          </div>
          <a href="mailto:support@forke.space" className="font-medium text-accent-ink hover:underline">support@forke.space</a>
        </div>
    </section>
  );
}
