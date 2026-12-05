import { createLiveQueryCollection, eq, inArray, useLiveQuery } from '@tanstack/react-db';
import { useMemo } from 'react';
import { playlistCollection } from '@/collections/playlist.collection';
import { videoCollection } from '@/collections/video.collection';
import { videoRecordToResult } from '@/features/video/utils/video-utils';
import { useChannelProfile } from '@/hooks/useChannelProfile';
import { asRowSource, useChunkedRows } from '@/hooks/useChunkedRows';
import type { TranslationKey } from '@/providers/i18n-provider';
import type { VideoRecord } from '@/types';
import type { PlaybackList } from '@/types/series.type';

const NO_VIDEOS: readonly string[] = [];

/** The playlist a video is played in: its videos in the playlist's own order, read live from the `playlists` and `videos` collections. */
export function usePlaylistPlayback(playlistId: string | undefined): { list: PlaybackList | null; error: TranslationKey | null; retry: () => void } {
  const query = useLiveQuery({
    query: (q) => (playlistId ? q.from({ playlists: playlistCollection }).where(({ playlists }) => eq(playlists.id, playlistId)) : undefined),
  });
  const playlist = query.data?.[0];
  const channel = useChannelProfile(playlist?.channel ?? null);
  const videos = useChunkedRows<VideoRecord>(playlist?.videos ?? NO_VIDEOS, '', (chunk) =>
    asRowSource(
      createLiveQueryCollection({
        query: (q) => q.from({ videos: videoCollection }).where(({ videos }) => inArray(videos.id, chunk)),
        startSync: true,
      }),
    ),
  );
  const list = useMemo<PlaybackList | null>(() => {
    if (!playlist || !videos.isReady) {
      return null;
    }
    const records = new Map(videos.rows.map((row) => [row.id, row]));
    return {
      id: playlist.id,
      title: playlist.name,
      items: playlist.videos.flatMap((id) => {
        const record = records.get(id);
        return record ? [{ video: videoRecordToResult({ ...record, expand: { channel } }), episode: null, season: null }] : [];
      }),
    };
  }, [playlist, videos.isReady, videos.rows, channel]);
  const error = !playlistId ? null : query.isError || videos.isError ? 'errors.requestFailed' : query.isReady && !playlist ? 'playlists.notFound' : null;
  return { list, error, retry: videos.retry };
}
