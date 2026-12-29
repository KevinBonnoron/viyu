import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { retainSubsets } from '@/lib/shared-subsets';
import { subscriptionFilter } from '@/lib/subscription-filter';
import type { SeriesRecord } from '@/types/series.type';
import type { SeriesCollection } from './series.collection';

function createSeriesCollection(userId: string): SeriesCollection {
  return createCollection(
    retainSubsets(
      pocketbaseCollectionOptions({
        recordService: pb.collection<SeriesRecord>('series'),
        syncMode: 'on-demand',
        options: { filter: subscriptionFilter(userId) },
      }),
    ),
  );
}

const accounts = new Map<string, SeriesCollection>();

export function subscribedSeriesCollection(userId: string): SeriesCollection {
  let collection = accounts.get(userId);
  if (!collection) {
    collection = createSeriesCollection(userId);
    accounts.set(userId, collection);
  }
  return collection;
}

export async function refetchSubscribedSeries(): Promise<void> {
  await Promise.all([...accounts.values()].map((collection) => collection.utils.refetch().catch(() => {})));
}
