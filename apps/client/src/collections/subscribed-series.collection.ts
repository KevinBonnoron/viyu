import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { SeriesRecord } from '@/types/series.type';
import type { SeriesCollection } from './series.collection';

function createSeriesCollection(userId: string): SeriesCollection {
  // `@request.auth` is for collection rules only: a filter the client sends names the account.
  return createCollection(
    shareSubsets(
      pocketbaseCollectionOptions({
        recordService: pb.collection<SeriesRecord>('series'),
        syncMode: 'on-demand',
        options: { filter: pb.filter('channel.subscriptions_via_channel.user ?= {:user}', { user: userId }) },
      }),
    ),
  );
}

const accounts = new Map<string, SeriesCollection>();

/** The series of the channels `userId` is subscribed to, in one request through the subscriptions' back-relation. */
export function subscribedSeriesCollection(userId: string): SeriesCollection {
  let collection = accounts.get(userId);
  if (!collection) {
    collection = createSeriesCollection(userId);
    accounts.set(userId, collection);
  }
  return collection;
}

/** Reloads what the live queries show: the subscriptions changed, so series may have left or joined the account's set. */
export async function refetchSubscribedSeries(): Promise<void> {
  await Promise.all([...accounts.values()].map((collection) => collection.utils.refetch().catch(() => {})));
}
