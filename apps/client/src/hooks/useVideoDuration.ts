import { eq, useLiveQuery } from '@tanstack/react-db';
import { videoCollection } from '@/collections/video.collection';

/** The stored duration of a video in seconds (0 when unknown): what the player shows while the details and the stream are still loading. */
export function useVideoDuration(videoId: string): number {
  const { data } = useLiveQuery({
    query: (q) => q.from({ videos: videoCollection }).where(({ videos }) => eq(videos.id, videoId)),
  });
  return data?.[0]?.duration ?? 0;
}
