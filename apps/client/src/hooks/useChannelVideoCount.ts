import { useState } from 'react';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useChannelProfile } from '@/hooks/useChannelProfile';
import { useCatalogKey } from '@/hooks/useSeriesRecords';
import { pb } from '@/lib/pocketbase';
import type { VideoRecord } from '@/types';

/**
 * How many videos of a channel are stored and not delisted (null until known): one count request, never the rows, asked again
 * when the channel's catalog changes (a new or fully fetched newest video, a completed listing) and never on a timer.
 */
export function useChannelVideoCount(channelId: string): number | null {
  const [count, setCount] = useState<number | null>(null);
  const catalog = useCatalogKey(channelId);
  const listingAt = useChannelProfile(channelId)?.synced?.listing_at ?? '';
  useAbortableEffect(
    async (signal) => {
      try {
        const page = await pb
          .collection<VideoRecord>('videos')
          .getList(1, 1, { filter: pb.filter("channel = {:channel} && delisted_at = ''", { channel: channelId }), fields: 'id', signal });
        if (!signal.aborted) {
          setCount(page.totalItems);
        }
      } catch {
        // The badge is a convenience: the last known count stays.
      }
    },
    [channelId, catalog, listingAt],
  );
  return count;
}
