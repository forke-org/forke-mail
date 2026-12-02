/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import BillingSettings from '../components/BillingSettings';
import { PageHeader } from '../components/ui';

export default function Billing() {
  return (
    <>
      <PageHeader title="Billing" description="Your plan, usage, payment details and every invoice, ready to download as a PDF." />
      <BillingSettings />
    </>
  );
}
