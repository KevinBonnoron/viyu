import { eq, useLiveQuery } from '@tanstack/react-db';
import { useCallback, useState } from 'react';
import { videoCollection } from '@/collections/video.collection';
import type { VideoRecord } from '@/types';
import { useRepeatedRead } from './useRepeatedRead';

/** A `videos` record, live. A read that fails is made again until PocketBase answers. */
export function useStoredVideo(videoId: string): { record: VideoRecord | undefined; isReady: boolean } {
  const [attempt, setAttempt] = useState(0);
  const { data, isReady, isError } = useLiveQuery({
    query: (q) => q.from({ videos: videoCollection }).where(({ videos }) => eq(videos.id, videoId)),
    queryKey: ['stored-video', videoId, attempt],
  });
  useRepeatedRead(
    isError,
    useCallback(() => setAttempt((value) => value + 1), []),
  );
  return { record: data?.[0], isReady: isReady && !isError };
}
