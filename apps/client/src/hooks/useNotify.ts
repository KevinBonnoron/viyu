import { useCallback, useMemo, useState } from 'react';
import { notifyState } from '@/lib/notify';
import { changeNotify } from '@/lib/notify-writes';
import { useI18n } from '@/providers/i18n-provider';
import { useUndo } from '@/providers/undo-provider';
import type { SubscriptionNotify, SubscriptionRecord } from '@/types';

/**
 * The notification mode of some subscriptions of the active profile (one channel's, or every channel of a collection) and the
 * way to change it for all of them. The change shows at once; it offers an Undo, and `failed` is raised when the server refused it.
 */
export function useNotify(subscriptions: readonly SubscriptionRecord[], name: string) {
  const { t } = useI18n();
  const offerUndo = useUndo();
  const [failed, setFailed] = useState(false);
  const state = useMemo(() => notifyState(subscriptions), [subscriptions]);
  const change = useCallback(
    async (mode: SubscriptionNotify) => {
      setFailed(false);
      try {
        const undo = await changeNotify(subscriptions, mode);
        offerUndo(t('notify.changed', { name, mode: t(`notify.${mode}`) }), undo);
      } catch {
        setFailed(true);
      }
    },
    [subscriptions, name, offerUndo, t],
  );
  return { state, change, failed, dismissError: () => setFailed(false) };
}
