import { useCallback, useMemo, useState, useSyncExternalStore } from 'react';
import { useNotifications } from '@/components/notifications';
import { notifyState } from '@/lib/notify';
import { changeNotify } from '@/lib/notify-writes';
import { useI18n } from '@/providers/i18n-provider';
import { useUndo } from '@/providers/undo-provider';
import type { SubscriptionNotify, SubscriptionRecord } from '@/types';

const listeners = new Set<() => void>();
let queue: Promise<void> = Promise.resolve();
let saving = 0;

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function setSaving(delta: number) {
  saving += delta;
  for (const listener of listeners) {
    listener();
  }
}

function save(write: () => Promise<void>): Promise<void> {
  setSaving(1);
  const run = queue.then(write);
  queue = run.catch(() => {});
  return run.finally(() => setSaving(-1));
}

/**
 * The notification mode of some subscriptions of the active profile (one channel's, or every channel of a collection) and the
 * way to change it for all of them. The change shows at once; it offers an Undo, and `failed` is raised when the server refused it.
 */
export function useNotify(subscriptions: readonly SubscriptionRecord[], name: string) {
  const { t } = useI18n();
  const offerUndo = useUndo();
  const { refresh } = useNotifications();
  const pending = useSyncExternalStore(subscribe, () => saving > 0);
  const [failed, setFailed] = useState(false);
  const state = useMemo(() => notifyState(subscriptions), [subscriptions]);
  const change = useCallback(
    async (mode: SubscriptionNotify) => {
      if (saving > 0) {
        return;
      }
      setFailed(false);
      try {
        await save(async () => {
          const undo = await changeNotify(subscriptions, mode);
          refresh();
          offerUndo(t('notify.changed', { name, mode: t(`notify.${mode}`) }), () =>
            save(async () => {
              await undo();
              refresh();
            }),
          );
        });
      } catch {
        setFailed(true);
      }
    },
    [subscriptions, name, offerUndo, refresh, t],
  );
  return { state, change, pending, failed, dismissError: () => setFailed(false) };
}
