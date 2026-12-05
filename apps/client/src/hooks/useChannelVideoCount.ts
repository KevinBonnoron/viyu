import { eq, useLiveQuery } from '@tanstack/react-db';
import { useState } from 'react';
import { videoCollection } from '@/collections/video.collection';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useChannelProfile } from '@/hooks/useChannelProfile';
import { pb } from '@/lib/pocketbase';
import type { VideoRecord } from '@/types';

/** What the stored catalog of a channel looks like from its newest video: it changes when a video is listed or fully fetched. */
function useCatalogKey(channelId: string): string {
  const { data } = useLiveQuery({
    query: (q) =>
      q
        .from({ videos: videoCollection })
        .where(({ videos }) => eq(videos.channel, channelId))
        .orderBy(({ videos }) => videos.created, 'desc')
        .limit(1),
  });
  const newest = data?.[0];
  return newest ? `${newest.id}:${newest.fetched_at}` : '';
}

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
