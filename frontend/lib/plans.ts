/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

export const PLAN_NAMES: Record<string, string> = {
  free: 'Hobby',
  starter: 'Indie',
  pro: 'Team',
  scale: 'Business',
  enterprise: 'Enterprise',
  paid: 'Enterprise',
  trial: 'Trial',
};

export function planLabel(plan: string, proTrial = false): string {
  const name = PLAN_NAMES[plan] ?? plan.charAt(0).toUpperCase() + plan.slice(1);
  return proTrial ? `${name} trial` : name;
}

export function planTone(plan: string): 'neutral' | 'accent' | 'green' {
  if (plan === 'free' || plan === 'trial') return 'neutral';
  return 'accent';
}

export const INDIA_GST_RATE = 0;

export const INR_LABEL = INDIA_GST_RATE > 0 ? `India (INR + ${INDIA_GST_RATE}% GST)` : 'India (INR)';

export function indiaGST(base: number): number {
  return Math.floor((base * INDIA_GST_RATE) / 100);
}

export function inrWithTax(amount: string): string {
  return INDIA_GST_RATE > 0 ? `${amount} + GST` : amount;
}
