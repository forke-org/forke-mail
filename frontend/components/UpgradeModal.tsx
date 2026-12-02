/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import { useSession } from '../lib/session';
import { Modal } from './Modal';
import { Button, ButtonLink, Meter } from './ui';

export default function UpgradeModal() {
  const { upgrade, hideUpgrade, me, trial, freePlan } = useSession();
  if (!upgrade || !me) return null;
  const used = trial ? me.quota.trial_used : me.quota.workspace_sent_this_month;
  const limit = trial ? me.quota.trial_limit : me.quota.plan_monthly_limit;
  const needed = upgrade.required ? ` This action needs ${upgrade.required} and you have ${upgrade.remaining ?? 0} left.` : '';
  return (
    <Modal
      title={freePlan ? 'You reached your Hobby plan limit' : "You've reached your plan limit"}
      onClose={hideUpgrade}
      footer={(
        <>
          <Button onClick={hideUpgrade}>Not now</Button>
          <ButtonLink variant="primary" href="/settings/?tab=billing" onClick={hideUpgrade}>View plans &amp; upgrade</ButtonLink>
        </>
      )}
    >
      <p className="text-sm leading-relaxed text-ink-2">
        {trial
          ? `Trial workspaces can send ${limit} emails in total. You have used ${used}.${needed}`
          : freePlan
            ? `The Hobby plan includes ${limit.toLocaleString()} emails/month (100/day), 1,000 contacts, 3 domains, and 1 webhook.${needed}`
            : `Your current plan limit has been reached.${needed}`}
      </p>
      {limit > 0 ? <Meter value={Math.min(used, limit)} max={limit} className="h-2" /> : null}
      <p className="text-xs text-muted">Upgrade to Indie, Team or Business to raise your limits and keep sending without daily caps.</p>
    </Modal>
  );
}
