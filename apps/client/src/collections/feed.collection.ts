import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { retainSubsets } from '@/lib/shared-subsets';
import type { FeedRecord } from '@/types';

export const feedCollection = createCollection(
  retainSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<FeedRecord>('feeds'),
      syncMode: 'on-demand',
      options: { expand: 'videos.channel' },
    }),
  ),
);
