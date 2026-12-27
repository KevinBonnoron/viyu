import { eq, useLiveQuery } from '@tanstack/react-db';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { feedCollection } from '@/collections/feed.collection';
import { videoRecordToResult } from '@/features/video/utils/video-utils';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useRepeatedRead } from '@/hooks/useRepeatedRead';
import { api } from '@/lib/api';
import { ApiError, requestError } from '@/lib/api-error';
import { deliver } from '@/lib/deliver';
import { useAuth } from '@/providers/auth-provider';
import type { TranslationKey } from '@/providers/i18n-provider';
import { useSources } from '@/providers/sources-provider';
import type { FeedRecord, VideoResult } from '@/types';

/** `platform` is empty for the mix Viyu makes. `loading` lasts until the feed was made once, never while it is renewed. */
export interface HomeFeed {
  platform: string;
  videos: VideoResult[];
  hasMore: boolean;
  loading: boolean;
  error: TranslationKey | null;
  /** Asks again for what `error` is about: the feed, or its next page. */
  retry: () => void;
}

/** What was read past the page the server keeps, for one connected platform. */
interface FurtherPages {
  videos: VideoResult[];
  page: number;
  hasMore: boolean;
  loading: boolean;
  error: TranslationKey | null;
}

const FIRST_PAGES: FurtherPages = { videos: [], page: 1, hasMore: true, loading: false, error: null };

function storedVideos(row: FeedRecord | undefined, source?: string): VideoResult[] {
  const records = new Map((row?.expand?.videos ?? []).map((record) => [record.id, record]));
  return (row?.videos ?? []).flatMap((id) => {
    const record = records.get(id);
    return record ? [{ ...videoRecordToResult(record), live: record.metadata?.live ?? false, source }] : [];
  });
}

/**
 * The home feeds of the account, live from PocketBase: the mix Viyu makes, then the feed of each of `platforms`, which are
 * connected. The server keeps them ready by itself; asking only tells it that the account is there.
 */
export function useHomeFeeds(platforms: readonly string[]): {
  own: HomeFeed;
  connected: HomeFeed[];
  loadMore: (platform: string) => void;
} {
  const userId = useAuth().user?.id ?? '';
  const { revision } = useSources();
  const [attempt, setAttempt] = useState(0);
  const { data, isError } = useLiveQuery({
    query: (q) => q.from({ feeds: feedCollection }).where(({ feeds }) => eq(feeds.user, userId)),
    queryKey: ['home-feeds', userId, attempt],
  });
  useRepeatedRead(
    isError,
    useCallback(() => setAttempt((value) => value + 1), []),
  );

  const [asked, setAsked] = useState(0);
  const [refusal, setRefusal] = useState<TranslationKey | null>(null);
  useAbortableEffect(
    (signal) => {
      setRefusal(null);
      return deliver(() => api.requestFeed({ signal }), signal).catch((failure: unknown) => {
        if (!signal.aborted) {
          setRefusal(requestError(failure));
        }
      });
    },
    [userId, revision, asked],
  );

  const [further, setFurther] = useState<Record<string, FurtherPages>>({});
  const pages = useRef(further);
  pages.current = further;
  const requests = useRef<AbortController | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    requests.current = controller;
    return () => controller.abort();
  }, []);
  const loadMore = useCallback((platform: string) => {
    const signal = requests.current?.signal;
    const known = pages.current[platform] ?? FIRST_PAGES;
    if (!signal || known.loading || !known.hasMore) {
      return;
    }
    const put = (next: FurtherPages) => setFurther((current) => ({ ...current, [platform]: next }));
    put({ ...known, loading: true, error: null });
    api.sources.feed(platform, 'home', known.page + 1, { signal }).then(
      (answer) => {
        if (!signal.aborted) {
          const videos = answer.videos.map((video) => ({ ...video, source: platform }));
          put({ videos: [...known.videos, ...videos], page: known.page + 1, hasMore: answer.hasMore, loading: false, error: null });
        }
      },
      (failure: unknown) => {
        if (!signal.aborted) {
          put({ ...known, loading: false, error: requestError(failure) });
        }
      },
    );
  }, []);

  const ask = useCallback(() => setAsked((value) => value + 1), []);
  const rows = useMemo(() => new Map((data ?? []).map((row) => [row.platform, row])), [data]);
  const own = useMemo<HomeFeed>(() => {
    const row = rows.get('');
    const made = !!row?.fetched_at;
    const error = made ? null : row?.error ? requestError(new ApiError(row.error, 0)) : refusal;
    return { platform: '', videos: storedVideos(row), hasMore: false, loading: !made && !error, error, retry: ask };
  }, [rows, refusal, ask]);
  const connected = useMemo(
    () =>
      platforms.map((platform): HomeFeed => {
        const row = rows.get(platform);
        const more = further[platform] ?? FIRST_PAGES;
        const made = !!row?.fetched_at;
        // A session that stopped working is worth telling even next to what it last showed.
        const error = row?.error ? requestError(new ApiError(row.error, 0)) : made ? more.error : refusal;
        const stored = storedVideos(row, platform);
        // The first page is renewed while the next ones stay: a video may have moved from one to the other.
        const first = new Set(stored.map((video) => video.id));
        return {
          platform,
          videos: [...stored, ...more.videos.filter((video) => !first.has(video.id))],
          hasMore: made && row.has_more && more.hasMore,
          loading: more.loading || (!made && !error),
          error,
          retry: made && !row.error ? () => loadMore(platform) : ask,
        };
      }),
    [platforms, rows, further, refusal, ask, loadMore],
  );
  return { own, connected, loadMore };
}
