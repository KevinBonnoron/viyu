import { createFileRoute, Link, redirect } from '@tanstack/react-router';
import { FolderInput, Users } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { subscribedVideoCollection } from '@/collections/subscribed-video.collection';
import { ChannelFilters } from '@/components/channel-filters';
import { ChannelGroupBar } from '@/components/channel-group-bar';
import { type ChronologicalOrder, ChronologicalOrderSelect } from '@/components/chronological-order-select';
import { CollectionFilters } from '@/components/collection-filters';
import { ContinueWatching } from '@/components/continue-watching';
import { EmptyState } from '@/components/empty-state';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { useNotifications } from '@/components/notifications';
import { PageTitle } from '@/components/page-title';
import { PlatformBadge } from '@/components/platform-badge';
import { PlatformFilters } from '@/components/platform-filters';
import { SeriesPage } from '@/components/series-page';
import { SubscriptionVideoPages } from '@/components/subscription-timeline';
import { TriageDialog } from '@/components/triage-dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useContinueWatching } from '@/hooks/useContinueWatching';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { useGroupSubscriptions } from '@/hooks/useSubscriptions';
import { useSubscriptionsLive } from '@/hooks/useSubscriptionsLive';
import { useHideSubscriberOnly, useUserSettings } from '@/hooks/useUserSettings';
import { api } from '@/lib/api';
import { buildChannelFilters, filterChannels, filterIdentity, isChannelGroup, matchesChannels, ungroupedDuplicates } from '@/lib/channel-groups';
import { buildRows, unclassifiedRows } from '@/lib/collection-rows';
import {
  ALL_SCOPE,
  type CollectionScope,
  effectiveScope,
  hasUnclassified,
  newVideoCounts,
  scopeSubscriptions,
  UNCLASSIFIED_SCOPE,
} from '@/lib/collection-scope';
import { platformName } from '@/lib/platforms';
import { SEARCH_DEBOUNCE_MS } from '@/lib/search-query';
import { foldSearch } from '@/lib/text';
import { useAuth } from '@/providers/auth-provider';
import { useCollections } from '@/providers/collections-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import type { ChannelRecord, ChannelResult, SubscriptionLive, VideoResult } from '@/types';

export const Route = createFileRoute('/_app/subscriptions')({
  validateSearch: (search: Record<string, unknown>): { tab?: 'videos' | 'series'; collection?: string } => ({
    tab: search.tab === 'series' || search.tab === 'videos' ? search.tab : undefined,
    collection: typeof search.collection === 'string' && search.collection !== '' ? search.collection : undefined,
  }),
  beforeLoad: ({ location, search }) => {
    const params = new URLSearchParams(location.searchStr);
    if (params.has('source')) {
      throw redirect({ to: '/subscriptions', search: { tab: search.tab }, state: { viyuSource: params.get('source') || undefined }, replace: true });
    }
  },
  component: SubscriptionsPage,
});

function SubscriptionsPage() {
  const { tab, collection } = Route.useSearch();
  const series = tab === 'series';
  const { t, language } = useI18n();
  const { data: subscriptions, byChannel, isReady } = useSubscriptions();
  const { collections } = useCollections();
  const { items: newVideos } = useNotifications();
  const [selected, setSelected] = useState<string>();
  const [chosenScope, setChosenScope] = useState<CollectionScope>(collection ?? ALL_SCOPE);
  const [search, setSearch] = useState('');
  const [order, setOrder] = useState<ChronologicalOrder>('desc');
  const query = foldSearch(search.trim());
  const [videoCount, setVideoCount] = useState<number | null>(null);
  const [seriesCount, setSeriesCount] = useState<number | null>(null);
  // The series are read once their tab has been opened, never before.
  const [seriesOpened, setSeriesOpened] = useState(series);
  if (series && !seriesOpened) {
    setSeriesOpened(true);
  }
  const known = useMemo(() => new Set(collections.map((collection) => collection.id)), [collections]);
  const anyUnclassified = useMemo(() => hasUnclassified(subscriptions, known), [subscriptions, known]);
  const scope = effectiveScope(chosenScope, known, anyUnclassified);
  const scopeCounts = useMemo(() => newVideoCounts(newVideos, byChannel, known), [newVideos, byChannel, known]);
  // The collection chosen on the chip row narrows the bubbles, and through them the timeline and the series.
  const scoped = useMemo(() => scopeSubscriptions(subscriptions, scope, known), [subscriptions, scope, known]);
  const filters = useMemo(
    () =>
      buildChannelFilters(scoped).sort(
        (a, b) => a.name.localeCompare(b.name, language, { sensitivity: 'base', numeric: true }) || filterIdentity(a).localeCompare(filterIdentity(b)),
      ),
    [scoped, language],
  );
  const selectedFilter = filters.find((filter) => filterIdentity(filter) === selected);
  const selectedChannels = useMemo(
    () => (selectedFilter ? filterChannels(selectedFilter) : scope === ALL_SCOPE ? undefined : filters.flatMap(filterChannels)),
    [selectedFilter, scope, filters],
  );
  const emptyScope = isReady && scope !== ALL_SCOPE && scoped.length === 0;
  useEffect(() => {
    // Neither tab is shown for an empty collection; each reports its own count again once it is back.
    if (emptyScope) {
      setVideoCount(0);
      setSeriesCount(0);
    }
  }, [emptyScope]);
  // A collection named by the link (from the collections list) becomes the chip scope; the chips keep it from there.
  useEffect(() => {
    if (collection) {
      setChosenScope(collection);
    }
  }, [collection]);
  // The channels in no collection, sorted one at a time in the triage dialog (which takes the queue as it was when it opened).
  const [sorting, setSorting] = useState<string[]>();
  const unclassified = useMemo(
    () =>
      collections.length > 0
        ? unclassifiedRows(
            buildRows(subscriptions, language),
            collections.map((item) => item.id),
          )
        : [],
    [subscriptions, collections, language],
  );
  const unclassifiedChannels = unclassified.reduce((total, row) => total + row.channels.length, 0);
  const singleSubscription = selectedFilter && !isChannelGroup(selectedFilter) ? byChannel.get(selectedFilter.id) : undefined;
  const duplicates = useMemo(
    () => ungroupedDuplicates(subscriptions).sort((a, b) => a.name.localeCompare(b.name, language, { sensitivity: 'base', numeric: true })),
    [subscriptions, language],
  );
  const grouping = useGroupSubscriptions();
  const subscriptionKey = useMemo(
    () =>
      subscriptions
        .map((subscription) => subscription.id)
        .sort()
        .join(','),
    [subscriptions],
  );
  const live = useSubscriptionsLive(isReady && subscriptionKey !== '', subscriptionKey);
  // A bubble is live when any channel it stands for is.
  const liveFilters = useMemo(() => {
    const channels = new Set(live.map((item) => `${item.platform}:${item.channelRecordId}`));
    return new Set(filters.filter((filter) => filterChannels(filter).some((channel) => channels.has(`${channel.platform}:${channel.id}`))).map(filterIdentity));
  }, [live, filters]);
  return (
    <div className="space-y-6">
      <PageTitle description={t('ui.library.subscriptionsDescription')}>{t('nav.subscriptions')}</PageTitle>
      <div className="space-y-2">
        {isReady && (
          <CollectionFilters collections={collections} selected={scope} unclassified={anyUnclassified} counts={scopeCounts} manage onSelect={setChosenScope} />
        )}
        <div className="min-w-0">
          {!isReady ? (
            <div aria-hidden="true" className="flex max-w-full gap-2 overflow-hidden py-1">
              {['first', 'second', 'third', 'fourth', 'fifth', 'sixth', 'seventh', 'eighth'].map((position) => (
                <div key={position} className="flex w-16 shrink-0 flex-col items-center gap-1.5 py-1">
                  <Skeleton className="size-12 rounded-full" />
                  <Skeleton className="h-4 w-12" />
                </div>
              ))}
            </div>
          ) : filters.length > 0 ? (
            <ChannelFilters
              channels={filters}
              selected={selectedFilter ? filterIdentity(selectedFilter) : undefined}
              live={liveFilters}
              onSelect={setSelected}
            />
          ) : null}
        </div>
        {isReady && duplicates.length > 0 && (
          <ul className="space-y-2">
            {duplicates.map((duplicate) => {
              const platforms = duplicate.platforms.map(platformName).join(' / ');
              return (
                <li key={duplicate.key} className="flex flex-wrap items-center gap-3 rounded-lg border bg-card px-3 py-2 text-sm">
                  <span className="flex shrink-0 -space-x-1">
                    {duplicate.platforms.map((platform) => (
                      <PlatformBadge key={platform} platform={platform} className="size-6 rounded-full" />
                    ))}
                  </span>
                  <span className="min-w-0 flex-1 text-muted-foreground">{t('subscriptions.group.duplicate', { name: duplicate.name, platforms })}</span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    aria-label={t('subscriptions.group.label', { name: duplicate.name, platforms })}
                    disabled={!!grouping.pendingKey}
                    onClick={() =>
                      void grouping.group(
                        duplicate.key,
                        duplicate.subscriptions.map((subscription) => subscription.id),
                      )
                    }
                  >
                    {t('subscriptions.group.action')}
                  </Button>
                </li>
              );
            })}
          </ul>
        )}
        {isReady && unclassified.length > 0 && (
          <div className="flex flex-wrap items-center gap-3 rounded-lg border bg-card px-3 py-2 text-sm">
            <FolderInput aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 text-muted-foreground">
              {t(unclassifiedChannels === 1 ? 'collections.unclassifiedOne' : 'collections.unclassifiedMany', { count: unclassifiedChannels })}
            </span>
            <Button type="button" variant="outline" size="sm" aria-haspopup="dialog" onClick={() => setSorting(unclassified.map((row) => row.key))}>
              {t('collections.sort')}
            </Button>
          </div>
        )}
        {isReady && selectedFilter && (
          <ChannelGroupBar
            key={filterIdentity(selectedFilter)}
            selected={selectedFilter}
            subscription={singleSubscription}
            subscriptions={subscriptions}
            grouping={grouping}
            onGrouped={() => setSelected(undefined)}
          />
        )}
        {grouping.error && <ErrorSnackbar message={t('subscriptions.group.failed')} action={t('common.dismiss')} onAction={grouping.dismissError} />}
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b">
          <nav aria-label={t('nav.subscriptions')} className="flex gap-2">
            <Link
              to="/subscriptions"
              search={{ tab: 'videos' }}
              aria-current={!series ? 'page' : undefined}
              className={`border-b-2 px-3 py-2 text-sm font-medium ${!series ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
            >
              {t('subscriptions.videos')}
              {videoCount !== null && (
                <span className="ml-2 rounded-full bg-muted px-2 py-0.5 text-xs text-muted-foreground">{videoCount.toLocaleString(language)}</span>
              )}
            </Link>
            <Link
              to="/subscriptions"
              search={{ tab: 'series' }}
              aria-current={series ? 'page' : undefined}
              className={`border-b-2 px-3 py-2 text-sm font-medium ${series ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
            >
              {t('nav.series')}
              {seriesCount !== null && (
                <span className="ml-2 rounded-full bg-muted px-2 py-0.5 text-xs text-muted-foreground">{seriesCount.toLocaleString(language)}</span>
              )}
            </Link>
          </nav>
          <div className="mb-1 flex w-full min-w-0 items-center gap-2 sm:max-w-md">
            <Input
              type="search"
              aria-label={t('subscriptions.search')}
              placeholder={t('subscriptions.search')}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              className="min-w-0 flex-1"
            />
            <ChronologicalOrderSelect value={order} onChange={setOrder} />
          </div>
        </div>
      </div>
      {emptyScope ? (
        <p role="status" className="py-10 text-center text-sm text-muted-foreground">
          {t('collections.empty')}
        </p>
      ) : (
        <>
          <div hidden={series} className="space-y-6">
            <LocalSubscriptions
              scope={scope}
              channelSelected={!!selectedFilter}
              selectedChannels={selectedChannels}
              live={live}
              onCountChange={setVideoCount}
              active={!series}
              query={search.trim()}
              order={order}
            />
          </div>
          {seriesOpened && (
            <div hidden={!series}>
              <SeriesPage selectedChannels={selectedChannels} onCountChange={setSeriesCount} query={query} order={order} />
            </div>
          )}
        </>
      )}
      {sorting && <TriageDialog queue={sorting} onClose={() => setSorting(undefined)} />}
    </div>
  );
}
function LocalSubscriptions({
  scope,
  channelSelected,
  selectedChannels,
  live,
  onCountChange,
  active,
  query,
  order,
}: {
  /** The collection chip chosen: all, the unclassified channels, or an account collection's id. */
  scope: CollectionScope;
  /** A channel (or group) was picked from the bubbles. */
  channelSelected: boolean;
  selectedChannels?: ChannelResult[];
  live: SubscriptionLive[];
  onCountChange: (count: number | null) => void;
  active: boolean;
  query: string;
  order: ChronologicalOrder;
}) {
  const { t } = useI18n();
  const { data: subscriptions = [], isReady, hasHidden } = useSubscriptions();
  const userId = useAuth().user?.id ?? '';
  const hideSubscriberOnly = useHideSubscriberOnly();
  const { isReady: settingsReady, isError: settingsError } = useUserSettings();
  const searched = useDebouncedValue(query, SEARCH_DEBOUNCE_MS);
  const [attempt, setAttempt] = useState(0);
  // New videos a refresh stores reach the timeline through the collection's realtime updates: the timeline is not rebuilt.
  const [refresh, setRefresh] = useState({ pending: true, failed: false });
  const channels = useMemo(
    () =>
      new Map(
        subscriptions.flatMap((subscription): [string, ChannelRecord][] =>
          subscription.channelInfo ? [[subscription.channel, subscription.channelInfo]] : [],
        ),
      ),
    [subscriptions],
  );
  const membership = useMemo(
    () =>
      subscriptions
        .map((subscription) => subscription.id)
        .sort()
        .join(','),
    [subscriptions],
  );
  const [platform, setPlatform] = useState<string>();
  const scoped = useMemo(() => {
    const records = new Map(
      subscriptions.flatMap((subscription) =>
        subscription.channelInfo
          ? [
              [
                `${subscription.channelInfo.platform}:${subscription.channelInfo.id}`,
                { id: subscription.channel, platform: subscription.channelInfo.platform },
              ] as const,
            ]
          : [],
      ),
    );
    return selectedChannels ? selectedChannels.flatMap((channel) => records.get(`${channel.platform}:${channel.id}`) ?? []) : [...records.values()];
  }, [subscriptions, selectedChannels]);
  // Offered from the selected channels, not from loaded videos, so it is available before every page is loaded.
  const platforms = useMemo(() => [...new Set(scoped.map((item) => item.platform))].sort(), [scoped]);
  const activePlatform = platform && platforms.includes(platform) ? platform : undefined;
  const channelIds = useMemo(
    () => [...new Set(scoped.filter((item) => !activePlatform || item.platform === activePlatform).map((item) => item.id))].sort(),
    [scoped, activePlatform],
  );
  // The timeline is the collection of the chosen scope as PocketBase filters it; it is narrowed to channel ids only where that filter cannot say it:
  // a selected channel, a platform, the unclassified channels, or subscriptions of a disabled platform.
  const timelineCollectionId = scope === ALL_SCOPE || scope === UNCLASSIFIED_SCOPE ? undefined : scope;
  const narrowed = channelSelected || !!activePlatform || scope === UNCLASSIFIED_SCOPE || hasHidden;
  // The shelf is hidden while searching; the videos it shows are left out of the timeline below it, not shown twice.
  const resume = useContinueWatching(channelIds, !searched);
  const resumeReady = resume.isReady || resume.isError;
  const resumeScope = `${channelIds.join(',')}|${searched}`;
  const [readyResumeScope, setReadyResumeScope] = useState('');
  useEffect(() => {
    if (resumeReady) {
      setReadyResumeScope(resumeScope);
    }
  }, [resumeReady, resumeScope]);
  const waitingForResume = !resumeReady && readyResumeScope !== resumeScope;
  const empty = isReady && subscriptions.length === 0;
  // Streams in progress come first, whatever the page of videos loaded below: they honour the selected channels, the platform and the search.
  const liveVideos = useMemo<VideoResult[]>(() => {
    const needle = foldSearch(searched);
    return live.flatMap((item) => {
      const channel = channels.get(item.channelRecordId);
      if (
        !channel ||
        !item.recordId ||
        (activePlatform && item.platform !== activePlatform) ||
        !matchesChannels(selectedChannels, { platform: item.platform, channelId: item.channelRecordId })
      ) {
        return [];
      }
      const title = item.title || channel.name;
      if (needle && !foldSearch(`${title} ${channel.name}`).includes(needle)) {
        return [];
      }
      return [
        {
          id: item.recordId,
          platform: item.platform,
          title,
          originalTitle: title,
          originalTitleVerified: true,
          originalLanguage: '',
          channelId: channel.id,
          channelName: channel.name,
          channelThumbnail: channel.thumbnail,
          thumbnail: item.thumbnail,
          duration: 0,
          description: '',
          tags: [],
          published: '',
          viewCount: item.viewers ?? 0,
          likeCount: null,
          dislikeCount: null,
          live: true,
          category: item.category,
        },
      ];
    });
  }, [live, channels, selectedChannels, activePlatform, searched]);

  // Expired channel listings are refreshed once per subscription set, not per filter change.
  useAbortableEffect(
    (signal) => {
      if (!isReady || membership === '') {
        return;
      }
      setRefresh((current) => ({ ...current, pending: true, failed: false }));
      return api.subscriptions
        .refresh()
        .then((result) => {
          if (!signal.aborted) {
            setRefresh({ pending: false, failed: result.failed > 0 });
          }
        })
        .catch(() => {
          if (!signal.aborted) {
            setRefresh((current) => ({ ...current, pending: false, failed: true }));
          }
        });
    },
    [isReady, membership, attempt],
  );

  useEffect(() => {
    if (!isReady) {
      onCountChange(null);
    } else if (empty) {
      onCountChange(0);
    }
  }, [isReady, empty, onCountChange]);

  if (empty) {
    return (
      <EmptyState icon={Users} title={t('subscriptions.emptyTitle')} description={t('subscriptions.emptyDescription')}>
        <Button asChild variant="outline">
          <Link to="/search">{t('search.videos')}</Link>
        </Button>
      </EmptyState>
    );
  }
  if (settingsError) {
    return <ErrorSnackbar message={t('errors.requestFailed')} action={t('common.retry')} onAction={() => window.location.reload()} />;
  }
  if (!isReady || !settingsReady) {
    return (
      <div aria-live="polite" aria-busy="true">
        <span className="sr-only">{t('subscriptions.loading')}</span>
        <VideoGridSkeleton />
      </div>
    );
  }
  return (
    <>
      <ContinueWatching items={resume.items} isError={resume.isError} onRetry={resume.retry} />
      <PlatformFilters platforms={platforms} selected={activePlatform} onChange={setPlatform} />
      {waitingForResume && (
        <div aria-live="polite" aria-busy="true">
          <span className="sr-only">{t('subscriptions.loading')}</span>
          <VideoGridSkeleton />
        </div>
      )}
      <SubscriptionVideoPages
        key={`${timelineCollectionId}|${narrowed ? channelIds.join(',') : ''}|${searched}|${hideSubscriberOnly}|${order}`}
        order={order}
        hideSubscriberOnly={hideSubscriberOnly}
        collection={subscribedVideoCollection(userId, timelineCollectionId)}
        channelIds={narrowed ? channelIds : undefined}
        channels={channels}
        query={searched}
        liveVideos={liveVideos}
        visible={active && !waitingForResume}
        excludedIds={resume.ids}
        refreshing={refresh.pending}
        refreshFailed={refresh.failed}
        onRetryRefresh={() => setAttempt((value) => value + 1)}
        onCountChange={onCountChange}
      />
    </>
  );
}
