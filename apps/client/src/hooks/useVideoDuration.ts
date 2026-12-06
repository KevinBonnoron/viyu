import { eq, useLiveQuery } from '@tanstack/react-db';
import { videoCollection } from '@/collections/video.collection';

export function useVideoDuration(videoId: string): number {
  const { data } = useLiveQuery({
    query: (q) => q.from({ videos: videoCollection }).where(({ videos }) => eq(videos.id, videoId)),
  });
  return data?.[0]?.duration ?? 0;
}
