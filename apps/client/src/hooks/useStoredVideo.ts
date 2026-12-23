import { eq, useLiveQuery } from '@tanstack/react-db';
import { videoCollection } from '@/collections/video.collection';
import type { VideoRecord } from '@/types';

export function useStoredVideo(videoId: string): VideoRecord | undefined {
  const { data } = useLiveQuery({
    query: (q) => q.from({ videos: videoCollection }).where(({ videos }) => eq(videos.id, videoId)),
  });
  return data?.[0];
}
