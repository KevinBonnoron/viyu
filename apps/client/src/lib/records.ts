import { eq, queryOnce } from '@tanstack/react-db';
import { useCallback, useState } from 'react';
import { channelCollection } from '@/features/video/collections/channel.collection';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';

/** What a page needs to know about a `channels` record besides its id; `nativeId` is the platform's own id of the channel, only used to tell whether a YouTube channel has been resolved yet. */
export interface ChannelRef {
  id: string;
  platform: string;
  nativeId: string;
  name: string;
  thumbnail: string;
}

export type Lookup<T> = { status: 'loading' } | { status: 'ready'; value: T } | { status: 'missing' } | { status: 'error' };

// A record id never changes meaning, so what was resolved once is reused.
const channelRefs = new Map<string, ChannelRef>();

/** A lookup found no record: it does not exist, or the viewer may not see it. */
class MissingRecordError extends Error {}

/** Whether a failed lookup means the record does not exist (as opposed to the server being unreachable). */
export function isMissingRecord(failure: unknown): boolean {
  return failure instanceof MissingRecordError;
}

function useLookup<T>(key: string, cache: Map<string, T>, load: (signal: AbortSignal) => Promise<T>): { lookup: Lookup<T>; retry: () => void } {
  const [state, setState] = useState<{ key: string; attempt: number; lookup: Lookup<T> } | null>(null);
  const [attempt, setAttempt] = useState(0);
  const cached = cache.get(key);
  // `load` is deliberately not a dependency: it only closes over `key`.
  useAbortableEffect(
    async (signal) => {
      if (cache.has(key)) {
        return;
      }
      try {
        const value = await load(signal);
        cache.set(key, value);
        if (!signal.aborted) {
          setState({ key, attempt, lookup: { status: 'ready', value } });
        }
      } catch (failure) {
        if (!signal.aborted) {
          setState({ key, attempt, lookup: { status: isMissingRecord(failure) ? 'missing' : 'error' } });
        }
      }
    },
    [key, attempt, cache],
  );
  const retry = useCallback(() => setAttempt((value) => value + 1), []);
  if (cached) {
    return { lookup: { status: 'ready', value: cached }, retry };
  }
  return { lookup: state && state.key === key && state.attempt === attempt ? state.lookup : { status: 'loading' }, retry };
}

/** Resolves a `channels` record id to what a channel page needs besides it. */
export function useChannelRecord(recordId: string) {
  return useLookup(recordId, channelRefs, async () => {
    const [record] = await queryOnce((q) => q.from({ channels: channelCollection }).where(({ channels }) => eq(channels.id, recordId)));
    if (!record) {
      throw new MissingRecordError();
    }
    return { id: record.id, platform: record.platform, nativeId: record.platform_id, name: record.name, thumbnail: record.thumbnail };
  });
}
