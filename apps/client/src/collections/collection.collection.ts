import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { CollectionRecord } from '@/types';

export const collectionCollection = createCollection(
  shareSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<CollectionRecord>('collections'),
      syncMode: 'on-demand',
    }),
  ),
);
