import { eq, gt, ilike, inArray, like, or, useLiveInfiniteQuery } from '@tanstack/react-db';
import { useCallback, useEffect, useMemo, useState } from 'react';
import type { VideoCollection } from '@/collections/video.collection';
import type { ChronologicalOrder } from '@/components/chronological-order-select';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { VideoGrid } from '@/features/video/components/video-grid';
import { TRANSLATION_LANGUAGE } from '@/features/video/utils/titles';
import { videoRecordToResult } from '@/features/video/utils/video-utils';
import { foldSearch } from '@/lib/text';
import { mergeTimeline } from '@/lib/timeline-merge';
import { useI18n } from '@/providers/i18n-provider';
import type { ChannelRecord, VideoRecord, VideoResult } from '@/types';

const TIMELINE_PAGE_SIZE = 36;

interface FeedState {
  rows: VideoRecord[];
  ready: boolean;
  error: boolean;
  hasNextPage: boolean;
  fetching: boolean;
  fetchNextPage: () => Promise<void>;
}

/**
 * The pages of one part of the timeline: the videos matching the search (all of them without one) or, beside it, the videos of
 * the channels whose name matches. It renders nothing: it reports its state to the timeline, which merges the parts.
 */
function ChannelFeed({
  index,
  collection,
  channelIds,
  term,
  matchingChannelIds,
  hideSubscriberOnly,
  order,
  unknown,
  report,
}: {
  index: number;
  collection: VideoCollection;
  channelIds: readonly string[] | undefined;
  term: string;
  matchingChannelIds: readonly string[] | undefined;
  hideSubscriberOnly: boolean;
  order: ChronologicalOrder;
  unknown: boolean;
  report: (index: number, state: FeedState) => void;
}) {
  // PocketBase folds case for ASCII only: a term with other characters is matched case-sensitively there and here.
  const ascii = /^[\p{ASCII}]*$/u.test(term);
  const pattern = `%${term.replace(/[%_]/g, '_')}%`;
  const feed = useLiveInfiniteQuery(
    (q) => {
      const listed = q.from({ videos: collection }).where(({ videos }) => eq(videos.delisted_at, ''));
      const narrowed = channelIds ? listed.where(({ videos }) => inArray(videos.channel, [...channelIds])) : listed;
      const searched = matchingChannelIds
        ? narrowed.where(({ videos }) => inArray(videos.channel, [...matchingChannelIds]))
        : term
          ? narrowed.where(({ videos }) =>
              ascii
                ? or(ilike(videos.titles?.original, pattern), ilike(videos.titles?.[TRANSLATION_LANGUAGE], pattern))
                : or(like(videos.titles?.original, pattern), like(videos.titles?.[TRANSLATION_LANGUAGE], pattern)),
            )
          : narrowed;
      const visible = hideSubscriberOnly ? searched.where(({ videos }) => eq(videos.subscriber_only, false)) : searched;
      return unknown
        ? visible.where(({ videos }) => eq(videos.published, '')).orderBy(({ videos }) => videos.id)
        : visible
            .where(({ videos }) => gt(videos.published, ''))
            .orderBy(({ videos }) => videos.published, order)
            .orderBy(({ videos }) => videos.id);
    },
    { pageSize: TIMELINE_PAGE_SIZE },
  );
  const { data, isReady, isError, hasNextPage, isFetchingNextPage, fetchNextPage } = feed;
  const state = useMemo<FeedState>(
    () => ({ rows: data, ready: isReady, error: isError, hasNextPage, fetching: isFetchingNextPage, fetchNextPage }),
    [data, isReady, isError, hasNextPage, isFetchingNextPage, fetchNextPage],
  );
  useEffect(() => report(index, state), [report, index, state]);
  return null;
}

function distinct(rows: readonly VideoRecord[]): VideoRecord[] {
  const seen = new Set<string>();
  return rows.filter((row) => !seen.has(row.id) && seen.add(row.id));
}

/**
 * Timeline of a `videos` collection, read page by page (`SubscriptionVideoPages` is the subscriptions' own timeline over the
 * collection of the subscribed channels, or of one account collection: PocketBase scopes it, so a page is one request whatever
 * the number of subscriptions; a channel page is the same timeline over the whole collection narrowed to one channel). `channelIds`
 * narrows the collection further, and a search by channel name adds a second part (the videos of the channels whose name
 * matches) that the timeline merges with the first, showing only what no unloaded page of either could precede. The next pages
 * load when the end of the grid scrolls into view. Streams in progress (`liveVideos`) come first. A channel page has
 * `matchChannelNames` off (a search only matches titles there).
 */
export function SubscriptionVideoPages({
  collection,
  channelIds,
  channels,
  query,
  hideSubscriberOnly,
  order,
  liveVideos,
  excludedIds,
  visible,
  syncing = false,
  onCountChange,
  matchChannelNames = true,
  emptyMessage,
  decorate,
  excludedPlatformId,
}: {
  collection: VideoCollection;
  /** Narrows the collection to these `channels` record ids; absent, the whole collection is shown. */
  channelIds?: readonly string[];
  /** The channel records by id: the cards' channel names, and the channels a search by name selects. */
  channels: ReadonlyMap<string, ChannelRecord>;
  query: string;
  hideSubscriberOnly: boolean;
  order: ChronologicalOrder;
  liveVideos: VideoResult[];
  /** `videos` record ids shown elsewhere on the page (the continue-watching row): left out of the timeline. */
  excludedIds: ReadonlySet<string>;
  visible: boolean;
  syncing?: boolean;
  onCountChange?: (count: number | null) => void;
  matchChannelNames?: boolean;
  emptyMessage?: string;
  decorate?: (video: VideoResult) => VideoResult;
  excludedPlatformId?: string;
}) {
  const { t } = useI18n();
  const [narrowing] = useState(channelIds);
  const [feeds, setFeeds] = useState<Record<number, FeedState>>({});
  const [unknownFeeds, setUnknownFeeds] = useState<Record<number, FeedState>>({});
  const [retry, setRetry] = useState(0);
  const matching = useMemo(() => {
    const needle = foldSearch(query);
    if (!matchChannelNames || !needle) {
      return [];
    }
    return (narrowing ?? [...channels.keys()]).filter((id) => foldSearch(channels.get(id)?.name ?? '').includes(needle));
  }, [narrowing, channels, query, matchChannelNames]);
  const parts = useMemo(() => (matching.length > 0 ? [false, true] : [false]), [matching]);
  const report = useCallback(
    (index: number, state: FeedState) => setFeeds((previous) => (previous[index] === state ? previous : { ...previous, [index]: state })),
    [],
  );
  const reportUnknown = useCallback(
    (index: number, state: FeedState) => setUnknownFeeds((previous) => (previous[index] === state ? previous : { ...previous, [index]: state })),
    [],
  );

  const datedComplete = parts.every((_, index) => feeds[index]?.ready && !feeds[index]?.hasNextPage);

  const { videos, frontier, complete, ready, failed, fetching } = useMemo(() => {
    const states = parts.map((_, index) => feeds[index]);
    const dated = mergeTimeline(
      states.map((state) => state && { rows: state.rows, hasNextPage: state.hasNextPage }),
      order,
    );
    const unknownStates = datedComplete ? parts.map((_, index) => unknownFeeds[index]) : [];
    const unknown = mergeTimeline(
      unknownStates.map((state) => state && { rows: state.rows, hasNextPage: state.hasNextPage }),
      order,
    );
    const unknownReady = datedComplete && unknownStates.every((state) => state?.ready);
    const activeStates = datedComplete ? unknownStates : states;
    const active = datedComplete ? unknown : dated;
    return {
      videos: distinct([...dated.rows, ...unknown.rows])
        .filter((row) => {
          if (row.platform_id === excludedPlatformId) {
            return false;
          }
          if (!query || !/[%_]/.test(query) || matching.includes(row.channel)) {
            return true;
          }
          const matches = (title: string | undefined) => {
            if (!title) {
              return false;
            }
            return /^[\p{ASCII}]*$/u.test(query) ? title.toLowerCase().includes(query.toLowerCase()) : title.includes(query);
          };
          return matches(row.titles?.original) || matches(row.titles?.[TRANSLATION_LANGUAGE]);
        })
        .map((row) => {
          const video = videoRecordToResult({ ...row, expand: { channel: channels.get(row.channel) } });
          return decorate ? decorate(video) : video;
        }),
      frontier: activeStates[active.pending],
      complete: unknownReady && unknown.pending < 0,
      ready: states.every((state) => state?.ready) && (!datedComplete || unknownReady),
      failed: [...states, ...unknownStates].some((state) => state?.error),
      fetching: [...states, ...unknownStates].some((state) => state?.fetching),
    };
  }, [feeds, unknownFeeds, parts, channels, order, datedComplete, decorate, query, matching, excludedPlatformId]);
  const count = narrowing?.length === 0 ? 0 : failed ? null : ready && complete ? videos.length : null;

  useEffect(() => onCountChange?.(count), [count, onCountChange]);

  const feedsOfParts = parts.map((names, index) => (
    <ChannelFeed
      key={`${names}:${retry}`}
      index={index}
      collection={collection}
      channelIds={narrowing}
      term={query}
      matchingChannelIds={names ? matching : undefined}
      hideSubscriberOnly={hideSubscriberOnly}
      order={order}
      unknown={false}
      report={report}
    />
  ));
  const unknownFeedsOfParts = datedComplete
    ? parts.map((names, index) => (
        <ChannelFeed
          key={`unknown:${names}:${retry}`}
          index={index}
          collection={collection}
          channelIds={narrowing}
          term={query}
          matchingChannelIds={names ? matching : undefined}
          hideSubscriberOnly={hideSubscriberOnly}
          order={order}
          unknown
          report={reportUnknown}
        />
      ))
    : null;
  const loading = !ready || fetching;
  const settled = ready && !fetching && !syncing && !failed;
  // A stream already stored as a video is shown once, as its live card.
  const liveIds = new Set(liveVideos.map((video) => `${video.platform}:${video.id}`));
  const shown = [...liveVideos, ...videos.filter((video) => !liveIds.has(`${video.platform}:${video.id}`) && !excludedIds.has(video.id))];
  useEffect(() => {
    if (visible && shown.length === 0 && frontier && !fetching && !failed) {
      void frontier.fetchNextPage();
    }
  }, [visible, shown.length, frontier, fetching, failed]);
  return (
    <div hidden={!visible} className="space-y-4">
      {feedsOfParts}
      {unknownFeedsOfParts}
      {shown.length > 0 && (
        <VideoGrid
          videos={shown}
          sortByPublication={false}
          historyActions
          filterPlatforms={false}
          onEndReached={visible && frontier && !fetching && !failed ? () => void frontier.fetchNextPage() : undefined}
        />
      )}
      {(loading || (syncing && shown.length === 0)) && (
        <div aria-live="polite" aria-busy="true">
          <span className="sr-only">{t(shown.length === 0 ? 'subscriptions.loading' : 'search.moreLoading')}</span>
          <VideoGridSkeleton fillViewport={shown.length === 0} />
        </div>
      )}
      {failed && (
        <ErrorSnackbar
          message={t('errors.requestFailed')}
          action={t('common.retry')}
          onAction={() => {
            setFeeds({});
            setUnknownFeeds({});
            setRetry((value) => value + 1);
          }}
        />
      )}
      {settled && shown.length === 0 && excludedIds.size === 0 && complete && (
        <p className="py-8 text-center text-sm text-muted-foreground">
          {query ? t('subscriptions.noSearchResults') : (emptyMessage ?? t('subscriptions.filter.empty'))}
        </p>
      )}
    </div>
  );
}
