import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { retainSubsets } from '@/lib/shared-subsets';
import { subscriptionFilter } from '@/lib/subscription-filter';
import type { VideoRecord } from '@/types';
import type { VideoCollection } from './video.collection';

function createVideoCollection(filter: string): VideoCollection {
  return createCollection(
    retainSubsets(
      pocketbaseCollectionOptions({
        recordService: pb.collection<VideoRecord>('videos'),
        syncMode: 'on-demand',
        options: { filter },
      }),
    ),
  );
}

const scopes = new Map<string, VideoCollection>();

export function subscribedVideoCollection(userId: string, collectionId?: string): VideoCollection {
  const key = `${userId}|${collectionId ?? ''}`;
  let collection = scopes.get(key);
  if (!collection) {
    collection = createVideoCollection(subscriptionFilter(userId, collectionId));
    scopes.set(key, collection);
  }
  return collection;
}

export async function refetchSubscribedVideos(): Promise<void> {
  await Promise.all([...scopes.values()].map((collection) => collection.utils.refetch().catch(() => {})));
}
