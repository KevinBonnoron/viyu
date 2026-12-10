import { createLiveQueryCollection, eq, inArray, useLiveQuery } from '@tanstack/react-db';
import { useMemo, useState } from 'react';
import { playlistCollection } from '@/collections/playlist.collection';
import { videoCollection } from '@/collections/video.collection';
import { thumbnailCandidates } from '@/features/video/utils/video-presentation';
import { videoRecordToResult } from '@/features/video/utils/video-utils';
import { asRowSource, useChunkedRows } from '@/hooks/useChunkedRows';
import type { PlaylistRecord, VideoRecord } from '@/types';

const NONE: PlaylistRecord[] = [];

/**
 * cover candidates of each: its own thumbnail, then its first video's.
 */
export function useChannelPlaylists(channelId: string): {
  playlists: PlaylistRecord[];
  covers: ReadonlyMap<string, string[]>;
  isReady: boolean;
  isError: boolean;
  retry: () => void;
} {
  const [attempt, setAttempt] = useState(0);
  const { data, isReady, isError } = useLiveQuery({
    queryKey: ['channel-playlists', channelId, attempt],
    query: (q) =>
      q
        .from({ playlists: playlistCollection })
        .where(({ playlists }) => eq(playlists.channel, channelId))
        .orderBy(({ playlists }) => playlists.position),
  });
  const playlists = data ?? NONE;
  const firstVideos = useMemo(
    () => [...new Set(playlists.flatMap((playlist) => (playlist.thumbnail || !playlist.videos[0] ? [] : [playlist.videos[0]])))],
    [playlists],
  );
  const videos = useChunkedRows<VideoRecord>(firstVideos, channelId, (chunk) =>
    asRowSource(
      createLiveQueryCollection({
        query: (q) => q.from({ videos: videoCollection }).where(({ videos }) => inArray(videos.id, chunk)),
        startSync: true,
      }),
    ),
  );
  const covers = useMemo(() => {
    const thumbnails = new Map(videos.rows.map((record) => [record.id, videoRecordToResult(record).thumbnails ?? []]));
    return new Map(
      playlists.map((playlist) => [playlist.id, thumbnailCandidates({ thumbnail: playlist.thumbnail }, { thumbnails: thumbnails.get(playlist.videos[0]) })]),
    );
  }, [playlists, videos.rows]);
  const retry = () => {
    void (async () => {
      if (playlistCollection.status === 'error') {
        await playlistCollection.cleanup();
      }
      setAttempt((value) => value + 1);
    })();
  };
  return { playlists, covers, isReady, isError, retry };
}
