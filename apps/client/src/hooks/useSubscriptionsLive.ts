import { createLiveQueryCollection, inArray } from '@tanstack/react-db';
import { useMemo } from 'react';
import { channelCollection } from '@/features/video/collections/channel.collection';
import { asRowSource, useChunkedRows } from '@/hooks/useChunkedRows';
import type { ChannelRecord, SubscriptionLive } from '@/types';

/** The channels among `channelIds` that are live now, most watched first: the server watches them and says so on their records. */
export function useSubscriptionsLive(channelIds: readonly string[]): SubscriptionLive[] {
  const { rows } = useChunkedRows<ChannelRecord>(channelIds, '', (chunk) =>
    asRowSource(
      createLiveQueryCollection({
        query: (q) => q.from({ channels: channelCollection }).where(({ channels }) => inArray(channels.id, chunk)),
        startSync: true,
      }),
    ),
  );
  return useMemo(
    () =>
      rows
        .flatMap((channel): SubscriptionLive[] => (channel.live ? [{ ...channel.live, platform: channel.platform, channelRecordId: channel.id }] : []))
        .sort((a, b) => b.viewers - a.viewers || a.channelRecordId.localeCompare(b.channelRecordId)),
    [rows],
  );
}
