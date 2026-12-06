import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import type { CollectionRecord } from '@/types';

export const collectionCollection = createCollection(
  pocketbaseCollectionOptions({
    recordService: pb.collection<CollectionRecord>('collections'),
    syncMode: 'on-demand',
  }),
);
