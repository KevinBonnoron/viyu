import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { PlaylistRecord } from '@/types';

// On-demand, like the series: a channel page loads only its own playlists.
export const playlistCollection = createCollection(
  shareSubsets(
    pocketbaseCollectionOptions({
      recordService: pb.collection<PlaylistRecord>('playlists'),
      syncMode: 'on-demand',
    }),
  ),
);
