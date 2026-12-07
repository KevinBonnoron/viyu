import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { SubscriptionRecord } from '@/types';

// A subscription carries its channel and creator (`expand.channel`, `expand.creator`), so listing subscriptions never loads the channels or creators collections.
export const subscriptionCollection = createCollection(
  shareSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<SubscriptionRecord>('subscriptions'),
      syncMode: 'on-demand',
      options: { expand: 'channel,creator' },
    }),
  ),
);
