/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import {
  Activity, Ban, CreditCard, Link2, BarChart3, FileText, Layers, MailSearch, Workflow, Globe, Hash, KeyRound, Webhook, LayoutDashboard, Megaphone, Settings, Users, Zap, type LucideIcon,
} from 'lucide-react';

export interface NavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  match?: string[];
  superAdmin?: boolean;
  keywords?: string;
  inSettings?: boolean;
}

export const navGroups: { label: string | null; items: NavItem[] }[] = [
  { label: null, items: [{ href: '/dashboard/', label: 'Overview', icon: LayoutDashboard, keywords: 'home dashboard' }] },
  {
    label: 'Sending',
    items: [
      { href: '/campaigns/', label: 'Broadcasts', icon: Megaphone, match: ['/campaigns', '/emails'], keywords: 'campaigns emails newsletter' },
      { href: '/transactional/', label: 'Transactional', icon: Zap, keywords: 'api messages otp receipts' },
      { href: '/analytics/', label: 'Analytics', icon: BarChart3, keywords: 'stats reports rates delivery open click bounce' },
      { href: '/deliveries/', label: 'Deliveries', icon: MailSearch, keywords: 'search failed bounced spam logs delivery' },
      { href: '/activity/', label: 'Activity', icon: Activity, keywords: 'events logs delivered bounced' },
    ],
  },
  {
    label: 'Audience',
    items: [
      { href: '/contacts/', label: 'Contacts', icon: Users, keywords: 'subscribers people import' },
      { href: '/segments/', label: 'Segments', icon: Layers, keywords: 'groups filters rules audience' },
      { href: '/topics/', label: 'Topics', icon: Hash, keywords: 'preferences preference centre subscriptions' },
      { href: '/suppressions/', label: 'Suppressions', icon: Ban, keywords: 'blocklist unsubscribed bounces' },
    ],
  },
  {
    label: 'Automation',
    items: [
      { href: '/templates/', label: 'Templates', icon: FileText, keywords: 'reusable layouts variables editor' },
      { href: '/workflows/', label: 'Workflows', icon: Workflow, keywords: 'automation events triggers drip onboarding' },
    ],
  },
  {
    label: 'Configuration',
    items: [
      { href: '/domains/', label: 'Domains', icon: Globe, keywords: 'dns dkim spf identities' },
      { href: '/webhooks/', label: 'Webhooks', icon: Webhook, keywords: 'events sync callbacks integrations' },
      { href: '/connectors/', label: 'Connectors', icon: Link2, keywords: 'mcp ai agents claude chatgpt cursor cli oauth connect approvals' },
      { href: '/keys/', label: 'API keys', icon: KeyRound, superAdmin: true, keywords: 'tokens api' },
      { href: '/billing/', label: 'Billing', icon: CreditCard, inSettings: true, keywords: 'plan subscription invoices receipts payment upgrade razorpay gst' },
      { href: '/settings/', label: 'Settings', icon: Settings, keywords: 'plan usage re-engagement account' },
    ],
  },
];

export function isActive(pathname: string, item: NavItem) {
  if (item.href === '/') return pathname === '/';
  return (item.match || [item.href.replace(/\/$/, '')]).some((m) => pathname.startsWith(m));
}

export function currentItem(pathname: string) {
  for (const group of navGroups) {
    for (const item of group.items) if (isActive(pathname, item)) return { group: group.label, item };
  }
  return null;
}

export const settingsSections: { tab: string; label: string; href: string }[] = [
  { tab: 'general', label: 'General', href: '/settings/' },
  { tab: 'billing', label: 'Billing', href: '/billing/' },
  { tab: 'team', label: 'Team', href: '/settings/?tab=team' },
  { tab: 'alerts', label: 'Alerts', href: '/settings/?tab=alerts' },
  { tab: 'reengagement', label: 'Re-engagement', href: '/settings/?tab=reengagement' },
  { tab: 'smtp', label: 'SMTP', href: '/settings/?tab=smtp' },
  { tab: 'data', label: 'Data', href: '/settings/?tab=data' },
  { tab: 'account', label: 'Account', href: '/settings/?tab=account' },
];

export function inSettings(pathname: string): boolean {
  return pathname.startsWith('/settings') || pathname.startsWith('/billing');
}

export function settingsTab(pathname: string, tab: unknown): string {
  if (pathname.startsWith('/billing')) return 'billing';
  return typeof tab === 'string' && settingsSections.some((s) => s.tab === tab) ? tab : 'general';
}
