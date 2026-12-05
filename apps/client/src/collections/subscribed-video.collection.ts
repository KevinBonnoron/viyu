import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { VideoRecord } from '@/types';
import type { VideoCollection } from './video.collection';

/**
 * The `videos` of the channels an account is subscribed to: PocketBase resolves the subscriptions through the back-relation,
 * so one request pages the timeline whatever the number of subscriptions. (`@request.auth` is for collection rules only: a filter
 * the client sends names the account.) The filter also reaches the realtime subscription, so a collection only receives videos of its own scope.
 */
function createVideoCollection(filter: string): VideoCollection {
  return createCollection(
    shareSubsets(
      pocketbaseCollectionOptions({
        recordService: pb.collection<VideoRecord>('videos'),
        syncMode: 'on-demand',
        options: { filter },
      }),
    ),
  );
}

const scopes = new Map<string, VideoCollection>();

/**
 * The videos of the subscriptions of `userId`, or only of those filed in one of its collections (`collectionId`; ids
 * are unique per account, so the match cannot reach another account's subscription). One collection per scope, created once.
 */
export function subscribedVideoCollection(userId: string, collectionId?: string): VideoCollection {
  const key = `${userId}|${collectionId ?? ''}`;
  let collection = scopes.get(key);
  if (!collection) {
    const subscribed = pb.filter('channel.subscriptions_via_channel.user ?= {:user}', { user: userId });
    collection = createVideoCollection(
      collectionId
        ? `${subscribed} && ${pb.filter('channel.subscriptions_via_channel.collections ?~ {:collection}', { collection: collectionId })}`
        : subscribed,
    );
    scopes.set(key, collection);
  }
  return collection;
}

/** Reloads what the live queries show of every scope after the subscriptions changed: videos already loaded may be out of their scope now, and those of a new subscription were stored before the collection could receive them. */
export async function refetchSubscribedVideos(): Promise<void> {
  await Promise.all([...scopes.values()].map((collection) => collection.utils.refetch().catch(() => {})));
}
