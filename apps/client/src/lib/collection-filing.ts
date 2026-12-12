import { subscriptionCollection } from '@/collections/subscription.collection';
import type { MembershipChange } from '@/lib/collection-rows';
import { writeMembership } from '@/lib/membership-writes';

type UndoAction = () => Promise<void>;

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
}

export async function changeMembership(change: MembershipChange): Promise<UndoAction> {
  await write(change);
  return () => write({ ...change, member: !change.member });
}
