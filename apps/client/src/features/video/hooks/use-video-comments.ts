import { and, eq, useLiveQuery } from '@tanstack/react-db';
import { useState } from 'react';
import { videoCommentsCollection } from '@/collections/video-comments.collection';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { api } from '@/lib/api';
import { ApiError, requestError } from '@/lib/api-error';
import { deliver } from '@/lib/deliver';
import { useAuth } from '@/providers/auth-provider';
import type { TranslationKey } from '@/providers/i18n-provider';
import type { VideoComment } from '@/types';

/**
 * The stored comments of a video, live: asking for them makes the server fetch what is missing or old, and keep trying.
 * `error` is set only once nobody is trying any more.
 */
export function useVideoComments(videoId: string, source?: string): { comments: VideoComment[] | undefined; error: TranslationKey | undefined } {
  const userId = useAuth().user?.id ?? '';
  const viewer = source ? userId : '';
  const [request, setRequest] = useState<{ sent: boolean; refusal?: TranslationKey }>({ sent: false });
  const { data } = useLiveQuery({
    query: (q) => q.from({ lists: videoCommentsCollection }).where(({ lists }) => and(eq(lists.video, videoId), eq(lists.user, viewer))),
    queryKey: ['video-comments', videoId, viewer],
  });
  useAbortableEffect(
    (signal) => {
      setRequest({ sent: false });
      return deliver(() => api.videos.requestComments(videoId, { source, signal }), signal).then(
        () => setRequest({ sent: true }),
        (failure: unknown) => {
          if (!signal.aborted) {
            setRequest({ sent: false, refusal: requestError(failure) });
          }
        },
      );
    },
    [videoId, source],
  );
  const stored = data?.[0];
  if (stored?.fetched_at) {
    return { comments: stored.comments ?? [], error: undefined };
  }
  // Until the request got through, the stored error is the one of an earlier visit.
  return { comments: undefined, error: request.refusal ?? (request.sent && stored?.error ? requestError(new ApiError(stored.error, 0)) : undefined) };
}
