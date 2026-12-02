/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

export interface CheckoutSession {
  key_id: string;
  subscription_id: string;
  currency: 'USD' | 'INR';
  name: string;
  description: string;
  prefill?: { name?: string; email?: string };
  kind?: 'dedicated_ip';
  plan_name?: string;
  cycle?: 'monthly' | 'yearly';
  base_amount?: number;
  gst_amount?: number;
  total_amount?: number;
  gst_rate?: number;
}

export interface RazorpayResponse {
  razorpay_payment_id: string;
  razorpay_subscription_id: string;
  razorpay_signature: string;
}

declare global {
  interface Window {
    Razorpay?: new (options: Record<string, unknown>) => { open: () => void };
  }
}

let scriptPromise: Promise<void> | null = null;

export function loadRazorpayScript(): Promise<void> {
  if (typeof window === 'undefined') return Promise.reject(new Error('No browser window'));
  if (window.Razorpay) return Promise.resolve();
  if (scriptPromise) return scriptPromise;
  scriptPromise = new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = 'https://checkout.razorpay.com/v1/checkout.js';
    s.async = true;
    s.onload = () => resolve();
    s.onerror = () => {
      scriptPromise = null;
      reject(new Error('Failed to load Razorpay Checkout'));
    };
    document.head.appendChild(s);
  });
  return scriptPromise;
}

export async function openRazorpayCheckout(
  session: CheckoutSession,
  onSuccess: (res: RazorpayResponse) => Promise<void> | void,
  onDismiss?: () => void,
) {
  await loadRazorpayScript();
  const RazorpayCtor = window.Razorpay;
  if (!RazorpayCtor) throw new Error('Razorpay Checkout unavailable');
  const rzp = new RazorpayCtor({
    key: session.key_id,
    subscription_id: session.subscription_id,
    name: session.name,
    description: session.description,
    prefill: session.prefill,
    image: `${window.location.origin}/forke-mark.png`,
    theme: { color: '#1a1919', backdrop_color: '#0b0908' },
    modal: {
      ondismiss: () => onDismiss?.(),
      confirm_close: true,
      animation: true,
    },
    handler: (resp: RazorpayResponse) => {
      void onSuccess(resp);
    },
  });
  rzp.open();
}

export function formatMoney(minor: number, currency: 'USD' | 'INR'): string {
  const major = minor / 100;
  if (currency === 'INR') {
    return new Intl.NumberFormat('en-IN', {
      style: 'currency',
      currency: 'INR',
      maximumFractionDigits: minor % 100 === 0 ? 0 : 2,
    }).format(major);
  }
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: 'USD',
    maximumFractionDigits: minor % 100 === 0 ? 0 : 2,
  }).format(major);
}

export function isIndiaVisitor(serverCountry?: string): boolean {
  const c = (serverCountry || '').toUpperCase();
  if (c === 'IN') return true;
  if (c && c !== 'XX' && c !== 'T1') return false;
  if (typeof window === 'undefined') return false;
  try {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
    if (tz === 'Asia/Kolkata' || tz === 'Asia/Calcutta') return true;
  } catch {}
  return (navigator.language || '').toLowerCase().endsWith('-in');
}
