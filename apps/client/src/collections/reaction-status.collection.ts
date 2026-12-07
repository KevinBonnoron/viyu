import { type Collection, createCollection } from '@tanstack/react-db';
import { type PocketbaseCollectionUtils, pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import type { ReactionStatusRecord } from '@/types';

export type ReactionStatusCollection = Collection<ReactionStatusRecord, string, PocketbaseCollectionUtils>;

const accounts = new Map<string, ReactionStatusCollection>();
const listeners = new Set<() => void>();
let generation = 0;

export function reactionStatusCollection(userId: string): ReactionStatusCollection {
  let collection = accounts.get(userId);
  if (!collection) {
    collection = createCollection(
      pocketbaseCollectionOptions({
        recordService: pb.collection<ReactionStatusRecord>('video_reactions'),
        options: { filter: pb.filter('user = {:user}', { user: userId }), fields: 'id,user,video,reaction,created' },
        gcTime: 0,
      }),
    );
    accounts.set(userId, collection);
  }
  return collection;
}

// Cleaning up a collection a live query still reads puts that query in a fatal error: the failed one goes once nothing reads it.
function retire(collection: ReactionStatusCollection): void {
  if (collection.subscriberCount === 0) {
    void collection.cleanup();
    return;
  }
  const stop = collection.on('subscribers:change', ({ subscriberCount }) => {
    if (subscriberCount === 0) {
      stop();
      void collection.cleanup();
    }
  });
}

/** Replaces the collection of `userId` when its load failed; every query built with `reactionStatusGeneration` in its key moves to the new one. */
export function reloadReactionStatus(userId: string): void {
  const failed = accounts.get(userId);
  if (failed?.status !== 'error') {
    return;
  }
  accounts.delete(userId);
  retire(failed);
  generation += 1;
  for (const listener of listeners) {
    listener();
  }
}

export function reactionStatusGeneration(): number {
  return generation;
}

export function onReactionStatusReload(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
