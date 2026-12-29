import { Link } from '@tanstack/react-router';
import { Info, UserCheck, UserPlus } from 'lucide-react';
import { useMemo, useState } from 'react';
import { videoCollection } from '@/collections/video.collection';
import { ChannelAvatar } from '@/components/channel-avatar';
import { ChannelCollectionsButton } from '@/components/channel-collections-button';
import { ChannelNotify } from '@/components/channel-notify';
import { COVER_GRID, CoverGridSkeleton, CoverImage } from '@/components/cover-image';
import { type ChronologicalOrder, FilterChip, MediaFilters, orderLabel } from '@/components/media-filters';
import { PageTitle, pageCount, pageTab, pageTabs } from '@/components/page-title';
import { SubscriptionVideoPages } from '@/components/subscription-timeline';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Snackbar } from '@/components/ui/snackbar';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { VirtualGrid } from '@/components/virtual-grid';
import { thumbnailCandidates } from '@/features/video/utils/video-presentation';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useChannelLive } from '@/hooks/useChannelLive';
import { useChannelPlaylists } from '@/hooks/useChannelPlaylists';
import { useChannelProfile } from '@/hooks/useChannelProfile';
import { useChannelVideoCount } from '@/hooks/useChannelVideoCount';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { seriesSettled, useChannelSeries } from '@/hooks/useSeriesRecords';
import { useSubscriptionCount } from '@/hooks/useSubscriptionCount';
import { useChannelSubscription } from '@/hooks/useSubscriptions';
import { LOOKUP_HIDDEN } from '@/hooks/useVisibleVideos';
import { api } from '@/lib/api';
import { requestError } from '@/lib/api-error';
import { ChannelLink, VideoLink } from '@/lib/links';
import { pb } from '@/lib/pocketbase';
import { isSourceActive } from '@/lib/source-activation';
import { foldSearch } from '@/lib/text';
import { formatCompactNumber } from '@/lib/utils';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';
import { useSources } from '@/providers/sources-provider';
import type { PlaylistRecord, VideoResult } from '@/types';
import type { SeriesSummary } from '@/types/series.type';

export type ChannelTab = 'videos' | 'series' | 'playlists';

const EMPTY_SEARCHES: Record<ChannelTab, string> = { videos: '', series: '', playlists: '' };

/** A channel page for the channel of a `channels` record. `nativeId` is the platform's own id of the channel, only used to tell whether the channel has been resolved yet. */
export function ChannelScreen({
  channelId,
  platform,
  nativeId,
  source,
  tab,
}: {
  channelId: string;
  platform: string;
  nativeId: string;
  source?: string;
  tab: ChannelTab;
}) {
  return (
    <Channel key={`${platform}:${source ?? 'public'}:${channelId}`} channelId={channelId} source={source} platform={platform} nativeId={nativeId} tab={tab} />
  );
}

function Channel({ channelId, source, platform, nativeId, tab }: { channelId: string; source?: string; platform: string; nativeId: string; tab: ChannelTab }) {
  const { t, language } = useI18n();
  const { sources, isEnabled } = useSources();
  const enabled = isEnabled(platform);
  const channel = useChannelProfile(channelId);
  const [ensure, setEnsure] = useState<{ status: 'loading' | 'done' } | { status: 'error'; message: TranslationKey }>({ status: 'loading' });
  const [retry, setRetry] = useState(0);
  const [searches, setSearches] = useState(EMPTY_SEARCHES);
  const [details, setDetails] = useState(false);
  const [order, setOrder] = useState<ChronologicalOrder | 'popular'>('desc');
  const youtube = platform === 'youtube';
  const videosQuery = useDebouncedValue(searches.videos.trim(), 300);
  // The series records are read once the Series tab has been opened, never before.
  const [seriesOpened, setSeriesOpened] = useState(tab === 'series');
  if (tab === 'series' && !seriesOpened) {
    setSeriesOpened(true);
  }
  const channelSeries = useChannelSeries(channelId, youtube && seriesOpened);
  const totalSeries = useSubscriptionCount(
    'series',
    youtube && !seriesOpened ? pb.filter('channel = {:channel}', { channel: channelId }) : undefined,
    channel?.synced?.series_at ?? '',
  );
  const seriesCount = channelSeries.series?.length ?? totalSeries;
  const playlists = useChannelPlaylists(channelId);
  const storedVideos = useChannelVideoCount(channelId);
  const subscription = useChannelSubscription(channel ? { id: channelId, platform: channel.platform, name: channel.name, thumbnail: channel.thumbnail } : null);
  const live = useChannelLive(channelId);
  const target = { id: channelId, platform, source };
  const channelIds = useMemo(() => [channelId], [channelId]);
  const channels = useMemo(() => new Map(channel ? [[channelId, channel]] : []), [channelId, channel]);

  useAbortableEffect(
    async (signal) => {
      if (!enabled) {
        setEnsure({ status: 'error', message: 'errors.sourceDisabled' });
        return;
      }
      setEnsure({ status: 'loading' });
      try {
        await api.channels.get(channelId, { source, retry: retry > 0, signal });
        if (!signal.aborted) {
          setEnsure({ status: 'done' });
        }
      } catch (failure) {
        if (!signal.aborted) {
          setEnsure({ status: 'error', message: requestError(failure) });
        }
      }
    },
    [channelId, source, retry, enabled],
  );

  const viaSession = useMemo(
    () => (video: VideoResult) =>
      sources.some((item) => isSourceActive(item) && item.platform === video.platform && item.capabilities.includes('stream'))
        ? { ...video, source: video.platform }
        : video,
    [sources],
  );
  const failed = ensure.status === 'error';
  // The listing is complete once the server stored it for the first time; until then videos keep arriving.
  const syncing = !!channel && !channel.synced?.listing_at && !failed;
  // An unresolved YouTube channel is named after its own ID. A Twitch channel's name is routinely its login, so equality says nothing there.
  const named = !!channel?.name && !(channel.platform === 'youtube' && channel.name === nativeId);
  const waitingForChannel = !failed && ensure.status === 'loading' && !named && !channel?.synced?.metadata_at;
  const createdAt = channel?.platform_created_at ? new Date(channel.platform_created_at) : null;
  const createdDate =
    createdAt && !Number.isNaN(createdAt.getTime())
      ? createdAt.toLocaleDateString(language, { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })
      : null;
  const subscribers = channel?.totals?.subscribers ?? 0;
  const videoCount = channel?.totals?.videos;
  const viewCount = channel?.totals?.views;
  const disabled = !enabled || (ensure.status === 'error' && ensure.message === 'errors.sourceDisabled');
  const showPlaylists = youtube || playlists.playlists.length > 0 || (tab === 'playlists' && (!playlists.isReady || playlists.isError));
  const activeTab: ChannelTab = (tab === 'series' && !youtube) || (tab === 'playlists' && !showPlaylists) ? 'videos' : tab;
  const seriesOrder = order === 'popular' ? 'desc' : order;
  const sort = activeTab === 'series' ? seriesOrder : order;
  const hasDetails = !!(channel?.description || createdDate || channel?.country || videoCount != null || viewCount != null);
  const subscriptionLabel = t(subscription.subscribed ? 'player.subscribed' : 'player.subscribe');

  if (disabled) {
    return <p className="rounded-2xl border bg-card p-4 text-sm text-muted-foreground">{t('errors.sourceDisabled')}</p>;
  }

  if (!channel) {
    return (
      <section aria-live="polite" aria-busy="true" aria-label={t('channel.loading')} className="space-y-4">
        <ChannelSkeleton />
      </section>
    );
  }
  return (
    <div className="space-y-4">
      <PageTitle
        tabs={
          <div className="order-last flex w-full min-w-0 items-center gap-2 @3xl:order-none @3xl:w-auto @3xl:gap-0">
            <Button
              variant={subscription.subscribed ? 'secondary' : 'default'}
              size="sm"
              className="order-last rounded-full @3xl:order-none @3xl:ml-2"
              aria-label={subscriptionLabel}
              title={subscriptionLabel}
              disabled={subscription.disabled}
              aria-pressed={subscription.subscribed}
              onClick={() => void subscription.toggle()}
            >
              {subscription.subscribed ? <UserCheck aria-hidden="true" className="size-4" /> : <UserPlus aria-hidden="true" className="size-4" />}
              <span className={youtube && showPlaylists ? '@max-[23rem]:hidden' : undefined}>{subscriptionLabel}</span>
            </Button>
            <nav aria-label={t('channel.tabs')} className={`${pageTabs} @max-3xl:order-none @max-sm:gap-2.5`}>
              <ChannelLink channel={target} resetScroll={false} tab="videos" aria-current={activeTab === 'videos' ? 'page' : undefined} className={pageTab}>
                {t('channel.videos')}
                {storedVideos !== null && <span className={pageCount}>{storedVideos.toLocaleString(language)}</span>}
              </ChannelLink>
              {youtube && (
                <ChannelLink channel={target} resetScroll={false} tab="series" aria-current={activeTab === 'series' ? 'page' : undefined} className={pageTab}>
                  {t('nav.series')}
                  {seriesCount !== null && <span className={pageCount}>{seriesCount.toLocaleString(language)}</span>}
                </ChannelLink>
              )}
              {showPlaylists && (
                <ChannelLink
                  channel={target}
                  resetScroll={false}
                  tab="playlists"
                  aria-current={activeTab === 'playlists' ? 'page' : undefined}
                  className={pageTab}
                >
                  {t('playlists.title')}
                  {playlists.isReady && <span className={pageCount}>{playlists.playlists.length.toLocaleString(language)}</span>}
                </ChannelLink>
              )}
            </nav>
          </div>
        }
        search={{ label: t('channel.search'), value: searches[activeTab], onChange: (value) => setSearches((current) => ({ ...current, [activeTab]: value })) }}
        actions={
          <>
            {activeTab !== 'playlists' && <MediaFilters order={sort} popular={activeTab === 'videos'} onChange={(_, next) => setOrder(next)} />}
            {hasDetails && (
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('channel.about')}
                title={t('channel.about')}
                aria-expanded={details}
                onClick={() => setDetails(!details)}
                className="aria-expanded:bg-accent"
              >
                <Info aria-hidden="true" />
              </Button>
            )}
          </>
        }
      >
        {waitingForChannel ? (
          <Skeleton aria-label={t('channel.loading')} className="h-6 w-32" />
        ) : (
          <span className="flex min-w-0 max-w-[calc(100cqw-9rem)] items-center gap-2 @3xl:max-w-[34cqw]">
            <ChannelAvatar src={channel.thumbnail} className="size-9 shrink-0" />
            <span className="min-w-0">
              <span className="block truncate" title={channel.name}>
                {named ? channel.name : t('player.unknownChannel')}
              </span>
              {subscribers > 0 && (
                <span
                  className="block truncate text-xs font-normal tracking-normal text-muted-foreground"
                  title={t('channel.subscribers', { count: subscribers.toLocaleString(language) })}
                >
                  {t('channel.subscribers', { count: formatCompactNumber(subscribers, language) })}
                </span>
              )}
            </span>
          </span>
        )}
      </PageTitle>
      <div className="flex flex-wrap items-center gap-2 empty:hidden">
        {live && !live.recordId && <span className="rounded-md bg-red-600 px-2 py-1 text-xs font-bold uppercase text-white">{t('channel.live')}</span>}
        {live?.recordId && (
          <Button asChild className="grow rounded-full bg-red-600 text-white hover:bg-red-600/90 lg:grow-0">
            <VideoLink video={{ id: live.recordId, channelId, live: true, source }} title={live.title}>
              <span aria-hidden="true" className="size-2 animate-pulse rounded-full bg-white" />
              {t('channel.watchLive')}
            </VideoLink>
          </Button>
        )}
        <ChannelCollectionsButton channelId={channelId} className="h-9 max-w-full rounded-full max-sm:[&>span]:hidden" />
        <ChannelNotify channelId={channelId} name={channel.name} className="h-9 rounded-full" />
        {activeTab !== 'playlists' && sort !== 'desc' && <FilterChip label={t(orderLabel[sort])} onClear={() => setOrder('desc')} />}
      </div>
      {hasDetails && details && (
        <section aria-label={t('channel.about')} className="space-y-3 rounded-xl border bg-card p-4">
          {channel.description && <p className="whitespace-pre-line text-sm text-muted-foreground [overflow-wrap:anywhere]">{channel.description}</p>}
          <dl className="grid grid-cols-2 gap-x-4 gap-y-3 text-sm sm:flex sm:flex-wrap sm:gap-x-8">
            {createdDate && (
              <div className="min-w-0">
                <dt className="text-xs text-muted-foreground">{t('channel.createdAt')}</dt>
                <dd className="mt-1 font-medium">
                  <time dateTime={channel.platform_created_at}>{createdDate}</time>
                </dd>
              </div>
            )}
            {channel.country && (
              <div className="min-w-0">
                <dt className="text-xs text-muted-foreground">{t('channel.country')}</dt>
                <dd className="mt-1 break-words font-medium">{channel.country}</dd>
              </div>
            )}
            {videoCount != null && (
              <div className="min-w-0">
                <dt className="text-xs text-muted-foreground">{t('channel.videoCount')}</dt>
                <dd className="mt-1 break-words font-medium tabular-nums">{videoCount.toLocaleString(language)}</dd>
              </div>
            )}
            {viewCount != null && (
              <div className="min-w-0">
                <dt className="text-xs text-muted-foreground">{t('channel.viewCount')}</dt>
                <dd className="mt-1 break-words font-medium tabular-nums">{viewCount.toLocaleString(language)}</dd>
              </div>
            )}
          </dl>
        </section>
      )}
      <div className="space-y-4">
        {syncing && (
          <p role="status" className="text-sm text-muted-foreground">
            {t('channel.syncing')}
          </p>
        )}
        <SubscriptionVideoPages
          key={`${videosQuery}:${order}`}
          collection={videoCollection}
          channelIds={channelIds}
          channels={channels}
          query={videosQuery}
          hideSubscriberOnly={false}
          order={order}
          liveVideos={[]}
          excludedIds={NO_VIDEOS}
          visible={activeTab === 'videos'}
          syncing={syncing}
          emptyMessage={t('channel.empty')}
          excludedPlatformId={platform === 'twitch' ? nativeId.toLowerCase() : undefined}
          decorate={viaSession}
          hidden={LOOKUP_HIDDEN}
        />
        {youtube && (
          <div hidden={activeTab !== 'series'}>
            <ChannelSeries
              series={channelSeries.series}
              failed={channelSeries.failed}
              retry={channelSeries.retry}
              pending={!!channel && !failed && !seriesSettled(channel)}
              query={searches.series}
              order={seriesOrder}
            />
          </div>
        )}
        {showPlaylists && (
          <div hidden={activeTab !== 'playlists'}>
            <ChannelPlaylists
              channelId={channelId}
              playlists={playlists.playlists}
              covers={playlists.covers}
              isReady={playlists.isReady}
              failed={playlists.isError}
              syncing={syncing}
              retry={playlists.retry}
              query={searches.playlists}
            />
          </div>
        )}
      </div>
      {(failed || subscription.error) && (
        <div className="fixed bottom-4 right-4 z-50 flex w-[min(24rem,calc(100vw-2rem))] flex-col gap-2">
          {ensure.status === 'error' && <Snackbar message={t(ensure.message)} action={t('channel.retry')} onAction={() => setRetry((value) => value + 1)} />}
          {subscription.error && (
            <Snackbar
              message={t('channel.subscription.failed')}
              action={t('common.retry')}
              disabled={subscription.disabled}
              onAction={() => void subscription.toggle()}
            />
          )}
        </div>
      )}
    </div>
  );
}

const NO_VIDEOS: ReadonlySet<string> = new Set();

export function ChannelSkeleton() {
  return (
    <>
      <PageTitle
        tabs={
          <div className={pageTabs}>
            <Skeleton className="my-auto h-5 w-44" />
          </div>
        }
      >
        <Skeleton className="h-7 w-32" />
      </PageTitle>
      <VideoGridSkeleton />
    </>
  );
}
export function ChannelLoading() {
  const { t } = useI18n();
  return (
    <section aria-live="polite" aria-busy="true" aria-label={t('channel.loading')} className="space-y-4">
      <ChannelSkeleton />
    </section>
  );
}

function ChannelSeries({
  series: channelSeries,
  failed,
  retry,
  pending,
  query,
  order,
}: {
  series: SeriesSummary[] | null;
  failed: boolean;
  retry: () => void;
  pending: boolean;
  query: string;
  order: ChronologicalOrder;
}) {
  const { t, language } = useI18n();
  if (failed) {
    return (
      <Button variant="outline" onClick={retry}>
        {t('errors.requestFailed')} {t('common.retry')}
      </Button>
    );
  }
  if (!channelSeries) {
    return <CoverGridSkeleton kind="channelSeries" />;
  }
  const needle = foldSearch(query.trim());
  const visibleSeries = (needle ? channelSeries.filter((series) => foldSearch(series.title).includes(needle)) : [...channelSeries]).sort((a, b) => {
    if (!a.latestPublishedAt || !b.latestPublishedAt) {
      if (a.latestPublishedAt) {
        return -1;
      }
      if (b.latestPublishedAt) {
        return 1;
      }
    } else {
      const dates = a.latestPublishedAt.localeCompare(b.latestPublishedAt);
      if (dates) {
        return order === 'asc' ? dates : -dates;
      }
    }
    return a.title.localeCompare(b.title) || a.id.localeCompare(b.id);
  });
  return (
    <div className="space-y-4">
      {pending && <p className="text-sm text-muted-foreground">{t('series.channelPending')}</p>}
      {visibleSeries.length > 0 ? (
        <VirtualGrid
          items={visibleSeries}
          getKey={(series) => series.id}
          className={COVER_GRID}
          renderItem={(series) => {
            const published = series.latestPublishedAt ? Date.parse(series.latestPublishedAt) : Number.NaN;
            const publicationDate = Number.isFinite(published)
              ? new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' }).format(published)
              : null;
            return (
              <article className="overflow-hidden rounded-2xl border bg-card">
                <Link to="/series/$seriesId" params={{ seriesId: series.id }} className="group block focus-visible:outline-2 focus-visible:outline-ring">
                  <CoverImage candidates={thumbnailCandidates(series)} />
                  <h2 className="px-4 pt-4 font-semibold group-hover:underline">{series.title}</h2>
                </Link>
                <div className="space-y-2 p-4 pt-2 text-sm text-muted-foreground">
                  <p>{t('series.videoCount', { count: series.videoCount })}</p>
                  <p>
                    {publicationDate ? (
                      <time dateTime={series.latestPublishedAt}>{t('series.latestPublication', { date: publicationDate })}</time>
                    ) : (
                      t('series.unknownDate')
                    )}
                  </p>
                </div>
              </article>
            );
          }}
        />
      ) : channelSeries.length > 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">{t('series.noSearchResults')}</p>
      ) : !pending ? (
        <p className="text-muted-foreground">{t('series.noChannelSeries')}</p>
      ) : null}
    </div>
  );
}

function ChannelPlaylists({
  channelId,
  playlists,
  covers,
  isReady,
  failed,
  syncing,
  query,
  retry,
}: {
  channelId: string;
  playlists: PlaylistRecord[];
  covers: ReadonlyMap<string, string[]>;
  isReady: boolean;
  failed: boolean;
  syncing: boolean;
  query: string;
  retry: () => void;
}) {
  const { t } = useI18n();
  if (failed) {
    return (
      <div className="flex items-center gap-3 text-sm text-destructive">
        <span>{t('errors.requestFailed')}</span>
        <Button variant="outline" size="sm" onClick={retry}>
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  if (!isReady) {
    return <CoverGridSkeleton kind="playlists" />;
  }
  const needle = foldSearch(query.trim());
  const visiblePlaylists = needle ? playlists.filter((playlist) => foldSearch(playlist.name).includes(needle)) : playlists;
  return (
    <div className="space-y-4">
      {visiblePlaylists.length > 0 ? (
        <VirtualGrid
          items={visiblePlaylists}
          getKey={(playlist) => playlist.id}
          className={COVER_GRID}
          renderItem={(playlist) => {
            const first = playlist.videos[0];
            const cover = (
              <>
                <CoverImage candidates={covers.get(playlist.id) ?? []} />
                <h2 className="px-4 pt-4 font-semibold group-hover:underline">{playlist.name}</h2>
              </>
            );
            return (
              <article className="overflow-hidden rounded-2xl border bg-card">
                {first ? (
                  <VideoLink
                    video={{ id: first, channelId }}
                    playlist={playlist.id}
                    aria-label={t('playlists.play', { name: playlist.name })}
                    className="group block focus-visible:outline-2 focus-visible:outline-ring"
                  >
                    {cover}
                  </VideoLink>
                ) : (
                  <div className="group block">{cover}</div>
                )}
                <div className="space-y-2 p-4 pt-2 text-sm text-muted-foreground">
                  <p>{t(playlist.videos.length === 1 ? 'playlists.videoCount.one' : 'playlists.videoCount.other', { count: playlist.videos.length })}</p>
                </div>
              </article>
            );
          }}
        />
      ) : playlists.length > 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">{t('playlists.noSearchResults')}</p>
      ) : !syncing ? (
        <p className="text-muted-foreground">{t('playlists.empty')}</p>
      ) : null}
    </div>
  );
}
