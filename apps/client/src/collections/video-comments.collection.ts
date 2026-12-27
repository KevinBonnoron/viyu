import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { VideoCommentsRecord } from '@/types';

export const videoCommentsCollection = createCollection(
  shareSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<VideoCommentsRecord>('video_comments'),
      syncMode: 'on-demand',
      // A list is heavy, and the ones other viewers ask for are of no use here.
      realtimeScope: 'loaded',
    }),
  ),
);
