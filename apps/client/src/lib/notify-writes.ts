import { subscriptionCollection } from '@/collections/subscription.collection';
import { notifyChange } from '@/lib/notify';
import type { SubscriptionNotify, SubscriptionRecord } from '@/types';

type UndoAction = () => Promise<void>;

async function write(modes: ReadonlyMap<string, SubscriptionNotify>): Promise<void> {
  if (modes.size === 0) {
    return;
  }
  await subscriptionCollection.update([...modes.keys()], (drafts) => {
    for (const draft of drafts) {
      draft.notify = modes.get(draft.id) ?? draft.notify;
    }
  }).isPersisted.promise;
}

/** Sets the notification mode of subscriptions (the collection applies it at once and the server confirms); the result takes it back. */
export async function changeNotify(subscriptions: readonly Pick<SubscriptionRecord, 'id' | 'notify'>[], notify: SubscriptionNotify): Promise<UndoAction> {
  const { ids, previous } = notifyChange(subscriptions, notify);
  await write(new Map(ids.map((id) => [id, notify])));
  return () => write(previous);
}
