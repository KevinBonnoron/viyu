import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { ChannelRecord } from '@/types';

// On-demand, like the videos: only the channels a query asks for are loaded.
export const channelCollection = createCollection(
  shareSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<ChannelRecord>('channels'),
      syncMode: 'on-demand',
    }),
  ),
);
