import { eq, useLiveQuery } from '@tanstack/react-db';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { seriesCollection } from '@/collections/series.collection';
import { subscribedSeriesCollection } from '@/collections/subscribed-series.collection';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useChannelProfile } from '@/hooks/useChannelProfile';
import { ApiError, requestError } from '@/lib/api-error';
import { seriesApi } from '@/lib/series-api';
import { seriesChangeKey } from '@/lib/series-key';
import { useAuth } from '@/providers/auth-provider';
import type { TranslationKey } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import type { ChannelRecord } from '@/types';
import type { SeriesDetailResponse, SeriesRecord, SeriesSummary } from '@/types/series.type';

const NO_RECORDS: readonly SeriesRecord[] = [];

function summarize(record: SeriesRecord, channel: ChannelRecord): SeriesSummary {
  return {
    id: record.id,
    title: record.name,
    channelId: channel.platform_id,
    channelRecordId: record.channel,
    channelName: channel.name,
    platform: channel.platform,
    thumbnail: record.thumbnail,
    videoCount: record.videos.length,
    // PocketBase writes dates as "2026-11-09 07:02:19.123Z"; the pages parse and print them as ISO instants.
    latestPublishedAt: record.latest_published.replace(' ', 'T'),
    order: record.order,
  };
}

/** The live `series` record with this id, reduced to its change key (empty when it does not exist). */
function useSeriesRecord(seriesId: string | undefined): { changeKey: string; isReady: boolean; isError: boolean } {
  const query = useLiveQuery({
    query: (q) => (seriesId ? q.from({ series: seriesCollection }).where(({ series }) => eq(series.id, seriesId)) : undefined),
  });
  const changeKey = useMemo(() => seriesChangeKey(query.data ?? []), [query.data]);
  return { changeKey, isReady: query.isReady, isError: query.isError };
}

interface RequestState<T> {
  scope: string;
  value: T | null;
  error: TranslationKey | null;
}

function idle(signal: AbortSignal, wake: { current: (() => void) | null }): Promise<void> {
  return new Promise((resolve) => {
    function done() {
      signal.removeEventListener('abort', done);
      wake.current = null;
      resolve();
    }
    wake.current = done;
    signal.addEventListener('abort', done, { once: true });
  });
}

/**
 * One server-computed series answer (ordered episodes, sync state), kept current without subscribing to
 * anything by hand: it is read when `enabled` first holds and again whenever `refreshKey` (derived from the live records
 * it depends on) changes. Reads never overlap, so a burst of record changes costs one more read, never a cancelled one;
 */
function useSeriesRequest<T>({
  scope,
  refreshKey,
  enabled,
  load,
}: {
  scope: string;
  refreshKey: string;
  enabled: boolean;
  load: (signal: AbortSignal) => Promise<T>;
}) {
  const [state, setState] = useState<RequestState<T> | null>(null);
  const [revision, setRevision] = useState(0);
  const requestedRevision = useRef(0);
  const wake = useRef<(() => void) | null>(null);
  const latest = useRef({ refreshKey, load });
  latest.current = { refreshKey, load };
  useEffect(() => {
    wake.current?.();
  }, [refreshKey]);
  useAbortableEffect(
    async (signal) => {
      if (!enabled) {
        return;
      }
      // A retry after a failed request clears the error while the page is read again.
      if (requestedRevision.current !== revision) {
        requestedRevision.current = revision;
        setState((previous) => (previous?.scope === scope ? { ...previous, error: null } : previous));
      }
      while (!signal.aborted) {
        const handled = latest.current.refreshKey;
        try {
          const value = await latest.current.load(signal);
          if (signal.aborted) {
            return;
          }
          setState({ scope, value, error: null });
        } catch (failure) {
          if (signal.aborted) {
            return;
          }
          const error = failure instanceof ApiError && failure.status === 404 ? 'series.notFound' : requestError(failure);
          setState((previous) => ({ scope, value: previous?.scope === scope ? previous.value : null, error }));
        }
        // Nothing to do until the records change, unless they already changed while reading.
        if (latest.current.refreshKey === handled) {
          await idle(signal, wake);
        }
      }
    },
    [scope, enabled, revision],
  );
  const current = state?.scope === scope ? state : null;
  return {
    value: current?.value ?? null,
    error: current?.error ?? null,
    /** No answer for this scope yet. */
    loading: !current,
    retry: () => setRevision((value) => value + 1),
  };
}

/** Whether the stored series of a channel come from its latest complete listing: until then more may appear. */
export function seriesSettled(channel: ChannelRecord): boolean {
  const listed = channel.synced?.listing_at;
  return !!listed && channel.synced?.series_at === listed;
}

/**
 * The series of the account's subscriptions, read as `series` records in one request (newest publication first) and
 * kept current by realtime. Nothing is read while `enabled` is false. `synchronizing` holds while a subscribed YouTube
 * channel's series are not settled (its listing never completed, or its series were not inferred from it yet).
 */
export function useSubscribedSeries(enabled: boolean): { series: SeriesSummary[] | null; synchronizing: boolean; failed: boolean; retry: () => void } {
  const { byChannel, isReady: subscriptionsReady, isError: subscriptionsFailed, retry: retrySubscriptions } = useSubscriptions();
  const userId = useAuth().user?.id ?? '';
  const [attempt, setAttempt] = useState(0);
  const query = useLiveQuery({
    query: (q) =>
      enabled && userId ? q.from({ series: subscribedSeriesCollection(userId) }).orderBy(({ series }) => series.latest_published, 'desc') : undefined,
    queryKey: ['subscribed-series', userId, enabled, attempt],
  });
  const series = useMemo(
    () =>
      enabled && userId && subscriptionsReady && query.isReady
        ? (query.data ?? NO_RECORDS).flatMap((record) => {
            const channel = byChannel.get(record.channel)?.channelInfo;
            return channel ? [summarize(record, channel)] : [];
          })
        : null,
    [enabled, userId, subscriptionsReady, query.isReady, query.data, byChannel],
  );
  const synchronizing = useMemo(
    () => [...byChannel.values()].some((subscription) => subscription.channelInfo?.platform === 'youtube' && !seriesSettled(subscription.channelInfo)),
    [byChannel],
  );
  const seriesFailed = query.isError;
  const retry = useCallback(() => {
    if (subscriptionsFailed) {
      retrySubscriptions();
    }
    if (seriesFailed) {
      setAttempt((value) => value + 1);
    }
  }, [subscriptionsFailed, retrySubscriptions, seriesFailed]);
  return { series, synchronizing, failed: enabled && (seriesFailed || subscriptionsFailed), retry };
}

export function useSeriesDetails(seriesId?: string) {
  const { byChannel, isReady, isError } = useSubscriptions();
  const channelKey = useMemo(() => [...byChannel.keys()].sort().join(','), [byChannel]);
  const record = useSeriesRecord(seriesId);
  const request = useSeriesRequest<SeriesDetailResponse>({
    scope: seriesId ?? '',
    refreshKey: `${channelKey}|${record.changeKey}`,
    // The subscriptions settling (or failing to load, which must not block the page forever) comes first: it decides the player's context.
    enabled: !!seriesId && (isReady || isError) && (record.isReady || record.isError),
    load: (signal) => seriesApi.detail(seriesId ?? '', { signal }),
  });
  return {
    series: request.value?.series ?? null,
    sync: request.value?.sync ?? null,
    episodes: request.value?.episodes ?? null,
    dates: request.value?.dates ?? null,
    error: request.error,
    loading: !!seriesId && request.loading,
    retry: request.retry,
  };
}

export function useChannelSeries(channelId: string, enabled: boolean): { series: SeriesSummary[] | null; failed: boolean; retry: () => void } {
  const channel = useChannelProfile(channelId);
  const [attempt, setAttempt] = useState(0);
  const query = useLiveQuery({
    query: (q) => (enabled ? q.from({ series: seriesCollection }).where(({ series }) => eq(series.channel, channelId)) : undefined),
    queryKey: ['channel-series', channelId, enabled, attempt],
  });
  const series = useMemo(
    () => (enabled && channel && query.isReady ? (query.data ?? NO_RECORDS).map((record) => summarize(record, channel)) : null),
    [enabled, channel, query.isReady, query.data],
  );
  const retry = useCallback(() => setAttempt((value) => value + 1), []);
  return { series, failed: enabled && query.isError, retry };
}
