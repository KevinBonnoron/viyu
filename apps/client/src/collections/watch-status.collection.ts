import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { retainSubsets } from '@/lib/shared-subsets';
import type { WatchStatusRecord } from '@/types';

export const watchStatusCollection = createCollection(
  retainSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<WatchStatusRecord>('watch_history'),
      syncMode: 'on-demand',
      options: { fields: 'id,user,video,watched,position' },
    }),
  ),
);
