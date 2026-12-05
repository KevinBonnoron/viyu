import { type Collection, createCollection } from '@tanstack/react-db';
import { type PocketbaseCollectionUtils, pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import type { ReactionStatusRecord } from '@/types';

/** An account's reactions as the statuses read them: no expanded videos, only the fields a status needs (and `created`, which orders the likes). */
export type ReactionStatusCollection = Collection<ReactionStatusRecord, string, PocketbaseCollectionUtils>;

const accounts = new Map<string, ReactionStatusCollection>();

/**
 * All the reactions of `userId`, loaded once (the whole list is small) and kept current by realtime: every list's statuses and the
 * "latest like" read it locally. It is never released, so a session loads it once. Writes go through `videoReactionCollection`;
 * the realtime events bring them here. (`@request.auth` is for collection rules only: a filter the client sends names the account.)
 */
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
