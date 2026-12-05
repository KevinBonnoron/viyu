import { and, createLiveQueryCollection, eq, inArray, useLiveQuery } from '@tanstack/react-db';
import { useCallback, useMemo, useState } from 'react';
import { reactionStatusCollection } from '@/collections/reaction-status.collection';
import { videoReactionCollection } from '@/collections/video-reaction.collection';
import { watchHistoryCollection } from '@/collections/watch-history.collection';
import { watchStatusCollection } from '@/collections/watch-status.collection';
import { asRowSource, useChunkedRows } from '@/hooks/useChunkedRows';
import { buildVideoStatuses, type VideoStatus } from '@/lib/video-status';
import { useAuth } from '@/providers/auth-provider';
import type { ReactionStatusRecord, VideoReaction, WatchHistoryRecord, WatchStatusRecord } from '@/types';

const NO_IDS: readonly string[] = [];
const NO_REACTIONS: readonly ReactionStatusRecord[] = [];

/**
 * What the account's history and reactions say about the videos of a list, keyed by `videos` record id. The history
 * rows of these videos are loaded in chunks that only ever grow with the list (never one query over the whole history),
 * the reactions are all of the account's, loaded once; the answer is live: a video watched or liked while the list is
 * open changes at once. A video the account never met has no entry.
 */
export function useVideoStatuses(videoIds: readonly string[]): {
  statuses: ReadonlyMap<string, VideoStatus>;
  isReady: boolean;
  isError: boolean;
  retry: () => void;
} {
  const userId = useAuth().user?.id ?? '';
  const histories = useChunkedRows<WatchStatusRecord>(userId ? videoIds : NO_IDS, userId, (chunk) =>
    asRowSource(
      createLiveQueryCollection({
        query: (q) => q.from({ history: watchStatusCollection }).where(({ history }) => and(eq(history.user, userId), inArray(history.video, chunk))),
        startSync: true,
      }),
    ),
  );
  const reactions = useReactions();
  const statuses = useMemo(() => buildVideoStatuses(histories.rows, reactions.rows), [histories.rows, reactions.rows]);
  const retry = useCallback(() => {
    histories.retry();
    reactions.retry();
  }, [histories.retry, reactions.retry]);
  return {
    statuses,
    isReady: !!userId && histories.isReady && reactions.isReady,
    isError: histories.isError || reactions.isError,
    retry,
  };
}

/** All of the account's reactions, read locally from the one collection that loaded them (see `reactionStatusCollection`); nothing is read while `enabled` is false. */
export function useReactions(enabled = true): {
  rows: readonly ReactionStatusRecord[];
  isReady: boolean;
  isError: boolean;
  retry: () => void;
} {
  const userId = useAuth().user?.id ?? '';
  const [attempt, setAttempt] = useState(0);
  const query = useLiveQuery({
    query: (q) => (userId && enabled ? q.from({ reactions: reactionStatusCollection(userId) }) : undefined),
    queryKey: ['reactions', userId, enabled, attempt],
  });
  const retry = useCallback(() => {
    // A collection whose load failed starts over (the live queries below are rebuilt) the next time it is read.
    if (userId) {
      void reactionStatusCollection(userId).cleanup();
    }
    setAttempt((value) => value + 1);
  }, [userId]);
  return { rows: query.data ?? NO_REACTIONS, isReady: !!userId && enabled && query.isReady, isError: query.isError, retry };
}

/** The reaction of the account to one video, live. */
export function useVideoReaction(videoId: string): { reaction: VideoReaction | undefined; isReady: boolean; isError: boolean } {
  const userId = useAuth().user?.id;
  const query = useLiveQuery({
    query: (q) =>
      userId
        ? q.from({ reactions: videoReactionCollection }).where(({ reactions }) => and(eq(reactions.user, userId), eq(reactions.video, videoId)))
        : undefined,
  });
  return { reaction: query.data?.[0]?.reaction, isReady: !!userId && query.isReady, isError: query.isError };
}

/** The history row of the account for one video, live. */
export function useVideoHistory(videoId: string): { row: WatchHistoryRecord | undefined; isReady: boolean; isError: boolean } {
  const userId = useAuth().user?.id;
  const query = useLiveQuery({
    query: (q) =>
      userId ? q.from({ history: watchHistoryCollection }).where(({ history }) => and(eq(history.user, userId), eq(history.video, videoId))) : undefined,
  });
  return { row: query.data?.[0], isReady: !!userId && query.isReady, isError: query.isError };
}

/** The account's most recent like, live: its id changes whenever a like is added or the latest one is taken back, which is all a "did the likes change" check needs. */
export function useLatestLike(): { latest: string; isReady: boolean; isError: boolean } {
  const userId = useAuth().user?.id;
  const query = useLiveQuery({
    query: (q) =>
      userId
        ? q
            .from({ reactions: reactionStatusCollection(userId) })
            .where(({ reactions }) => eq(reactions.reaction, 'like'))
            .orderBy(({ reactions }) => reactions.created, 'desc')
            .limit(1)
        : undefined,
    queryKey: ['latest-like', userId],
  });
  return { latest: query.data?.[0]?.id ?? '', isReady: !!userId && query.isReady, isError: query.isError };
}
