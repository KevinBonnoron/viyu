import { Link } from '@tanstack/react-router';
import { UserCheck, UserPlus } from 'lucide-react';
import { useMemo, useState } from 'react';
import { videoCollection } from '@/collections/video.collection';
import { ChannelAvatar } from '@/components/channel-avatar';
import { ChannelCollectionsButton } from '@/components/channel-collections-button';
import { ChannelNotify } from '@/components/channel-notify';
import { type ChronologicalOrder, ChronologicalOrderSelect } from '@/components/chronological-order-select';
import { CoverImage } from '@/components/cover-image';
import { PageTitle } from '@/components/page-title';
import { SubscriptionVideoPages } from '@/components/subscription-timeline';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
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
import { useChannelSubscription } from '@/hooks/useSubscriptions';
import { LOOKUP_HIDDEN } from '@/hooks/useVisibleVideos';
import { api } from '@/lib/api';
import { requestError } from '@/lib/api-error';
import { ChannelLink, VideoLink } from '@/lib/links';
import { isSourceActive } from '@/lib/source-activation';
import { foldSearch } from '@/lib/text';
import { cn, formatCompactNumber } from '@/lib/utils';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';
import { useSources } from '@/providers/sources-provider';
import type { PlaylistRecord, VideoResult } from '@/types';
import type { SeriesSummary } from '@/types/series.type';

export type ChannelTab = 'videos' | 'series' | 'playlists';

const EMPTY_SEARCHES: Record<ChannelTab, string> = { videos: '', series: '', playlists: '' };
const TAB_CLASS = 'flex items-center gap-2 border-b-2 px-3 py-2 text-sm font-medium';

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
  const [order, setOrder] = useState<ChronologicalOrder>('desc');
  const youtube = platform === 'youtube';
  const videosQuery = useDebouncedValue(searches.videos.trim(), 300);
  // The series records are read once the Series tab has been opened, never before.
  const [seriesOpened, setSeriesOpened] = useState(tab === 'series');
  if (tab === 'series' && !seriesOpened) {
    setSeriesOpened(true);
  }
  const channelSeries = useChannelSeries(channelId, youtube && seriesOpened);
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
  const tabClass = (name: ChannelTab) =>
    cn(TAB_CLASS, activeTab === name ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground');

  if (disabled) {
    return <p className="rounded-2xl border bg-card p-4 text-sm text-muted-foreground">{t('errors.sourceDisabled')}</p>;
  }

  if (!channel) {
    return (
      <section aria-live="polite" aria-busy="true" aria-label={t('channel.loading')} className="space-y-6">
        <ChannelSkeleton />
      </section>
    );
  }
  return (
    <div className="space-y-6">
      {waitingForChannel ? (
        <section aria-live="polite" aria-busy="true" aria-label={t('channel.loading')}>
          <ChannelHeaderSkeleton />
        </section>
      ) : (
        <div className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-4 rounded-2xl border bg-card p-4 sm:gap-5 sm:p-6 lg:grid-cols-[auto_minmax(0,1fr)_auto]">
          <ChannelAvatar src={channel.thumbnail} className="size-16 sm:size-20" />
          <div className="min-w-0">
            <PageTitle>{named ? channel.name : t('player.unknownChannel')}</PageTitle>
            {live && (
              <p className="mt-1 inline-flex items-center gap-1.5 whitespace-nowrap rounded-md bg-red-600 px-2 py-0.5 text-[11px] font-bold uppercase tracking-wide text-white">
                <span aria-hidden="true" className="size-1.5 animate-pulse rounded-full bg-white" />
                {t('channel.live')}
              </p>
            )}
            {subscribers > 0 && (
              <p className="text-sm text-muted-foreground" title={t('channel.subscribers', { count: subscribers.toLocaleString(language) })}>
                {t('channel.subscribers', { count: formatCompactNumber(subscribers, language) })}
              </p>
            )}
            {channel.description && <p className="text-sm text-muted-foreground mt-1 line-clamp-2 [overflow-wrap:anywhere]">{channel.description}</p>}
          </div>
          <div className="col-span-2 flex flex-wrap items-center gap-2 lg:col-span-1 lg:justify-end">
            {live?.recordId && (
              <Button asChild className="grow rounded-full bg-red-600 text-white hover:bg-red-600/90 lg:grow-0">
                <VideoLink video={{ id: live.recordId, channelId, live: true, source }} title={live.title}>
                  <span aria-hidden="true" className="size-2 animate-pulse rounded-full bg-white" />
                  {t('channel.watchLive')}
                </VideoLink>
              </Button>
            )}
            <Button
              variant={subscription.subscribed ? 'secondary' : 'default'}
              className="grow rounded-full lg:grow-0"
              disabled={subscription.disabled}
              aria-pressed={subscription.subscribed}
              onClick={() => void subscription.toggle()}
            >
              {subscription.subscribed ? <UserCheck aria-hidden="true" className="size-4" /> : <UserPlus aria-hidden="true" className="size-4" />}
              {t(subscription.subscribed ? 'player.subscribed' : 'player.subscribe')}
            </Button>
            <ChannelCollectionsButton channelId={channelId} className="grow rounded-full lg:grow-0" />
            <ChannelNotify channelId={channelId} name={channel.name} className="grow rounded-full lg:grow-0" />
          </div>
          {(createdDate || channel.country || videoCount != null || viewCount != null) && (
            <dl className="col-span-full grid grid-cols-2 gap-x-4 gap-y-3 border-t pt-4 text-sm sm:flex sm:flex-wrap sm:gap-x-8">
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
          )}
        </div>
      )}
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b">
          <nav aria-label={t('channel.tabs')} className="flex gap-2">
            <ChannelLink
              channel={target}
              resetScroll={false}
              tab="videos"
              aria-current={activeTab === 'videos' ? 'page' : undefined}
              className={tabClass('videos')}
            >
              {t('channel.videos')}
              <CountBadge count={storedVideos ?? 0} label={t('series.videoCount', { count: (storedVideos ?? 0).toLocaleString(language) })} />
            </ChannelLink>
            {youtube && (
              <ChannelLink
                channel={target}
                resetScroll={false}
                tab="series"
                aria-current={activeTab === 'series' ? 'page' : undefined}
                className={tabClass('series')}
              >
                {t('nav.series')}
                <CountBadge
                  count={channelSeries.series?.length ?? 0}
                  label={t('series.count', { count: (channelSeries.series?.length ?? 0).toLocaleString(language) })}
                />
              </ChannelLink>
            )}
            {showPlaylists && (
              <ChannelLink
                channel={target}
                resetScroll={false}
                tab="playlists"
                aria-current={activeTab === 'playlists' ? 'page' : undefined}
                className={tabClass('playlists')}
              >
                {t('playlists.title')}
                <CountBadge count={playlists.playlists.length} label={t('playlists.count', { count: playlists.playlists.length.toLocaleString(language) })} />
              </ChannelLink>
            )}
          </nav>
          <div className="mb-1 flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <Input
              type="search"
              aria-label={t('channel.search')}
              placeholder={t('channel.search')}
              value={searches[activeTab]}
              onChange={(event) => setSearches((current) => ({ ...current, [activeTab]: event.target.value }))}
              className="min-w-0 flex-1 sm:w-72 sm:flex-none"
            />
            {activeTab !== 'playlists' && <ChronologicalOrderSelect value={order} onChange={setOrder} />}
          </div>
        </div>
        {syncing && (
          <p role="status" className="text-sm text-muted-foreground">
            {t('channel.syncing')}
          </p>
        )}
        <SubscriptionVideoPages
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
              order={order}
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

function ChannelHeaderSkeleton() {
  return (
    <div
      aria-hidden="true"
      className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-4 rounded-2xl border bg-card p-4 sm:gap-5 sm:p-6 lg:grid-cols-[auto_minmax(0,1fr)_auto]"
    >
      <Skeleton className="size-16 rounded-full sm:size-20" />
      <div className="min-w-0">
        <Skeleton className="h-6 w-48 max-w-full desktop:h-9 desktop:w-64 desktop:lg:h-10.5" />
        <Skeleton className="h-5 w-28 max-w-full" />
        <div className="mt-1 space-y-2">
          <Skeleton className="h-4 w-full max-w-md" />
          <Skeleton className="h-4 w-3/4 max-w-sm" />
        </div>
      </div>
      <div className="col-span-2 flex lg:col-span-1 lg:justify-end">
        <Skeleton className="h-10 grow rounded-full lg:w-32 lg:grow-0" />
      </div>
      <div className="col-span-full grid grid-cols-2 gap-x-4 gap-y-3 border-t pt-4 sm:flex sm:flex-wrap sm:gap-x-8">
        {[0, 1, 2, 3].map((item) => (
          <div key={item} className="space-y-1">
            <Skeleton className="h-4 w-16" />
            <Skeleton className="h-5 w-24" />
          </div>
        ))}
      </div>
    </div>
  );
}

export function ChannelSkeleton() {
  return (
    <>
      <ChannelHeaderSkeleton />
      <div aria-hidden="true" className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b">
          <div className="flex gap-2">
            <div className="flex items-center gap-2 border-b-2 border-transparent px-3 py-2">
              <Skeleton className="h-5 w-16" />
            </div>
            <div className="flex items-center gap-2 border-b-2 border-transparent px-3 py-2">
              <Skeleton className="h-5 w-14" />
              <Skeleton className="h-5 w-8 rounded-full" />
            </div>
          </div>
          <div className="mb-1 flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <Skeleton className="h-10 min-w-0 flex-1 rounded-lg sm:w-72 sm:flex-none" />
            <Skeleton className="h-10 w-40 rounded-lg" />
          </div>
        </div>
        <VideoGridSkeleton />
      </div>
    </>
  );
}

/** What the channel route shows while it resolves the record, identical to the page's own loading state. */
export function ChannelLoading() {
  const { t } = useI18n();
  return (
    <section aria-live="polite" aria-busy="true" aria-label={t('channel.loading')} className="space-y-6">
      <ChannelSkeleton />
    </section>
  );
}

function CountBadge({ count, label }: { count: number; label: string }) {
  const { language } = useI18n();
  if (count === 0) {
    return null;
  }
  return (
    <span title={label} className="rounded-full bg-muted px-2 py-0.5 text-xs font-medium tabular-nums text-muted-foreground">
      <span aria-hidden="true">{count.toLocaleString(language)}</span>
      <span className="sr-only">{label}</span>
    </span>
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
    return <VideoGridSkeleton fillViewport={false} />;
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
          className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3"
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
    return <VideoGridSkeleton fillViewport={false} />;
  }
  const needle = foldSearch(query.trim());
  const visiblePlaylists = needle ? playlists.filter((playlist) => foldSearch(playlist.name).includes(needle)) : playlists;
  return (
    <div className="space-y-4">
      {visiblePlaylists.length > 0 ? (
        <VirtualGrid
          items={visiblePlaylists}
          getKey={(playlist) => playlist.id}
          className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3"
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
