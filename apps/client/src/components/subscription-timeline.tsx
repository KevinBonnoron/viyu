import { eq, gt, ilike, inArray, like, or, useLiveInfiniteQuery } from '@tanstack/react-db';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { VideoCollection } from '@/collections/video.collection';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { VideoGrid } from '@/features/video/components/video-grid';
import { TRANSLATION_LANGUAGE } from '@/features/video/utils/titles';
import { videoRecordToResult } from '@/features/video/utils/video-utils';
import { useSubscriptionCount, videoCountFilter } from '@/hooks/useSubscriptionCount';
import type { HiddenVideos } from '@/hooks/useVisibleVideos';
import type { SubscriptionOrder } from '@/lib/subscription-filter';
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

/** The pages of the videos matching the search (all of them without one), dated or undated. It renders nothing: it reports its state to the timeline. */
function ChannelFeed({
  collection,
  channelIds,
  platforms,
  term,
  hideSubscriberOnly,
  order,
  unknown,
  report,
}: {
  collection: VideoCollection;
  channelIds: readonly string[] | undefined;
  platforms?: readonly string[];
  term: string;
  hideSubscriberOnly: boolean;
  order: SubscriptionOrder;
  unknown: boolean;
  report: (state: FeedState) => void;
}) {
  // PocketBase folds case for ASCII only: a term with other characters is matched case-sensitively there and here.
  const ascii = /^[\p{ASCII}]*$/u.test(term);
  const pattern = `%${term.replace(/[%_]/g, '_')}%`;
  const feed = useLiveInfiniteQuery(
    (q) => {
      const listed = q.from({ videos: collection }).where(({ videos }) => eq(videos.delisted_at, ''));
      const narrowed = channelIds
        ? listed.where(({ videos }) => inArray(videos.channel, [...channelIds]))
        : platforms
          ? listed.where(({ videos }) => inArray(videos.platform, [...platforms]))
          : listed;
      const searched = term
        ? narrowed.where(({ videos }) =>
            ascii
              ? or(ilike(videos.titles?.original, pattern), ilike(videos.titles?.[TRANSLATION_LANGUAGE], pattern))
              : or(like(videos.titles?.original, pattern), like(videos.titles?.[TRANSLATION_LANGUAGE], pattern)),
          )
        : narrowed;
      const visible = hideSubscriberOnly ? searched.where(({ videos }) => eq(videos.subscriber_only, false)) : searched;
      if (order === 'popular') {
        return visible.orderBy(({ videos }) => videos.view_count, 'desc').orderBy(({ videos }) => videos.id);
      }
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
  useEffect(() => report(state), [report, state]);
  return null;
}

// A video whose publication date arrives moves from the undated query to the dated one, and the two report separately.
function distinct(rows: readonly VideoRecord[]): VideoRecord[] {
  const seen = new Set<string>();
  return rows.filter((row) => !seen.has(row.id) && seen.add(row.id));
}

/**
 * Timeline of a `videos` collection, read page by page (`SubscriptionVideoPages` is the subscriptions' own timeline over the
 * collection of the subscribed channels, or of one account collection: PocketBase scopes it, so a page is one request whatever
 * the number of subscriptions; a channel page is the same timeline over the whole collection narrowed to one channel). `channelIds`
 * narrows the collection further; a search matches titles only. The next pages load when the end of the grid scrolls into view.
 * Streams in progress (`liveVideos`) come first.
 */
export function SubscriptionVideoPages({
  collection,
  channelIds,
  platforms,
  channels,
  query,
  hideSubscriberOnly,
  order,
  liveVideos,
  excludedIds,
  visible,
  syncing = false,
  heading,
  countScope,
  onCountChange,
  emptyMessage,
  decorate,
  excludedPlatformId,
  hidden,
}: {
  collection: VideoCollection;
  /** Narrows the collection to these `channels` record ids; absent, the whole collection is shown. */
  channelIds?: readonly string[];
  platforms?: readonly string[];
  heading?: string;
  countScope?: string;
  /** The channel records by id, for the cards' channel names. */
  channels: ReadonlyMap<string, ChannelRecord>;
  query: string;
  hideSubscriberOnly: boolean;
  order: SubscriptionOrder;
  liveVideos: VideoResult[];
  /** `videos` record ids shown elsewhere on the page (the continue-watching row): left out of the timeline. */
  excludedIds: ReadonlySet<string>;
  visible: boolean;
  syncing?: boolean;
  onCountChange?: (count: number | null) => void;
  emptyMessage?: string;
  decorate?: (video: VideoResult) => VideoResult;
  excludedPlatformId?: string;
  hidden?: HiddenVideos;
}) {
  const { t } = useI18n();
  const [narrowing] = useState(channelIds);
  const [dated, setDated] = useState<FeedState>();
  const [unknown, setUnknown] = useState<FeedState>();
  const [retry, setRetry] = useState(0);
  const datedComplete = order !== 'popular' && !!dated?.ready && !dated.hasNextPage;
  const undated = datedComplete ? unknown : undefined;

  const videos = useMemo(
    () =>
      distinct([...(dated?.ready ? dated.rows : []), ...(undated?.ready ? undated.rows : [])])
        .filter((row) => {
          if (row.platform_id === excludedPlatformId) {
            return false;
          }
          if (!query || !/[%_]/.test(query)) {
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
    [dated, undated, channels, decorate, query, excludedPlatformId],
  );
  const active = datedComplete ? undated : dated;
  const frontier = active?.ready && active.hasNextPage ? active : undefined;
  const complete = !!active?.ready && !active.hasNextPage;
  const ready = !!dated?.ready && (!datedComplete || !!undated?.ready);
  const failed = !!dated?.error || !!undated?.error;
  const fetching = !!dated?.fetching || !!undated?.fetching;
  const countFilter = countScope && frontier ? videoCountFilter(countScope, hideSubscriberOnly, query) : undefined;
  const previous = useRef<VideoResult[] | undefined>(undefined);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const before = previous.current;
    previous.current = countFilter ? videos : undefined;
    // Loading another page only appends rows; a change within the loaded prefix can affect the total.
    if (countFilter && before?.some((video, index) => video.id !== videos[index]?.id)) {
      setRevision((value) => value + 1);
    }
  }, [countFilter, videos]);
  const total = useSubscriptionCount('videos', countFilter, String(revision));
  const count = narrowing?.length === 0 ? 0 : failed ? null : complete ? videos.length : total;

  useEffect(() => onCountChange?.(count), [count, onCountChange]);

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
      <ChannelFeed
        key={`dated:${retry}`}
        collection={collection}
        channelIds={narrowing}
        platforms={platforms}
        term={query}
        hideSubscriberOnly={hideSubscriberOnly}
        order={order}
        unknown={false}
        report={setDated}
      />
      {datedComplete && (
        <ChannelFeed
          key={`unknown:${retry}`}
          collection={collection}
          channelIds={narrowing}
          platforms={platforms}
          term={query}
          hideSubscriberOnly={hideSubscriberOnly}
          order={order}
          unknown
          report={setUnknown}
        />
      )}
      {heading && (shown.length > 0 || loading) && <h2 className="truncate text-base font-semibold tracking-tight desktop:text-lg">{heading}</h2>}
      {shown.length > 0 && (
        <VideoGrid
          videos={shown}
          sortByPublication={false}
          historyActions
          hidden={hidden}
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
            setDated(undefined);
            setUnknown(undefined);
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
