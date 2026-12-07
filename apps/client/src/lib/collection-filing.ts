import { subscriptionCollection } from '@/collections/subscription.collection';
import type { MembershipChange } from '@/lib/collection-rows';
import { writeMembership } from '@/lib/membership-writes';

type UndoAction = () => Promise<void>;

const listeners = new Set<(collection: string) => void>();

export function onMembershipChange(listener: (collection: string) => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

async function write({ collection, member, subscriptionIds }: MembershipChange): Promise<void> {
  await writeMembership(
    () =>
      subscriptionCollection.update([...subscriptionIds], (drafts) => {
        for (const draft of drafts) {
          const current = draft.collections ?? [];
          draft.collections = member ? (current.includes(collection) ? current : [...current, collection]) : current.filter((id) => id !== collection);
        }
      }).isPersisted.promise,
  );
  for (const listener of listeners) {
    listener(collection);
  }
}

export async function changeMembership(change: MembershipChange): Promise<UndoAction> {
  await write(change);
  return () => write({ ...change, member: !change.member });
}
