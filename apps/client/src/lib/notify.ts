import type { SubscriptionNotify } from '../types/subscription.type';

export const NOTIFY_MODES: readonly SubscriptionNotify[] = ['all', 'live', 'none'];

/** What a set of subscriptions agrees on: their common mode, `mixed` when they differ, nothing when there are none. */
export type NotifyState = SubscriptionNotify | 'mixed' | undefined;

export function notifyState(subscriptions: readonly { notify: SubscriptionNotify }[]): NotifyState {
  if (subscriptions.length === 0) {
    return undefined;
  }
  const first = subscriptions[0].notify;
  return subscriptions.every((subscription) => subscription.notify === first) ? first : 'mixed';
}

/** The subscriptions a mode really changes, with the mode each had: what a change writes and what taking it back writes. */
export function notifyChange(
  subscriptions: readonly { id: string; notify: SubscriptionNotify }[],
  notify: SubscriptionNotify,
): { ids: string[]; previous: ReadonlyMap<string, SubscriptionNotify> } {
  const changed = subscriptions.filter((subscription) => subscription.notify !== notify);
  return { ids: changed.map((subscription) => subscription.id), previous: new Map(changed.map((subscription) => [subscription.id, subscription.notify])) };
}
