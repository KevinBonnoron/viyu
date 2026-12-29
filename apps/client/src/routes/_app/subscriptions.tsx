import { createFileRoute, Link, redirect } from '@tanstack/react-router';
import { FolderInput, Search, Users, X } from 'lucide-react';
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { subscribedVideoCollection } from '@/collections/subscribed-video.collection';
import type { WatchHistoryScope } from '@/collections/watch-history.collection';
import { ChannelGroupBar } from '@/components/channel-group-bar';
import { CollectionFilters } from '@/components/collection-filters';
import { ContinueWatching, ContinueWatchingSkeleton } from '@/components/continue-watching';
import { EmptyState } from '@/components/empty-state';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { useNotifications } from '@/components/notifications';
import { PlatformBadge } from '@/components/platform-badge';
import { SeriesPage } from '@/components/series-page';
import { SubscriptionChannels } from '@/components/subscription-channels';
import { SubscriptionFilters, subscriptionOrderLabel } from '@/components/subscription-filters';
import { SubscriptionVideoPages } from '@/components/subscription-timeline';
import { TriageDialog } from '@/components/triage-dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { useContinueWatching } from '@/hooks/useContinueWatching';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { useSearchParamText } from '@/hooks/useSearchParamText';
import { subscriptionCountFilter, useSubscriptionCount } from '@/hooks/useSubscriptionCount';
import { useGroupSubscriptions } from '@/hooks/useSubscriptions';
import { useSubscriptionsLive } from '@/hooks/useSubscriptionsLive';
import { useUserSettings } from '@/hooks/useUserSettings';
import { buildChannelFilters, filterChannels, filterIdentity, isChannelGroup, matchesChannels, ungroupedDuplicates } from '@/lib/channel-groups';
import { buildRows, rowSubscriptions, unclassifiedRows } from '@/lib/collection-rows';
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
import { parseSubscriptionsSearch, type SubscriptionsSearch } from '@/lib/route-search';
import { SEARCH_DEBOUNCE_MS } from '@/lib/search-query';
import type { SubscriptionOrder } from '@/lib/subscription-filter';
import { foldSearch } from '@/lib/text';
import { cn } from '@/lib/utils';
import { useAuth } from '@/providers/auth-provider';
import { useCollections } from '@/providers/collections-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import type { ChannelRecord, ChannelResult, SubscriptionLive, VideoResult } from '@/types';

export const Route = createFileRoute('/_app/subscriptions')({
  validateSearch: parseSubscriptionsSearch,
  beforeLoad: ({ location, search }) => {
    const params = new URLSearchParams(location.searchStr);
    if (params.has('source')) {
      throw redirect({ to: '/subscriptions', search, state: { viyuSource: params.get('source') || undefined }, replace: true });
    }
  },
  component: SubscriptionsPage,
});

function SubscriptionsPage() {
  const { tab, collection, channel: selected, platform: requestedPlatform, q, order = 'desc' } = Route.useSearch();
  const navigate = Route.useNavigate();
  // The state is kept: it carries the source the search dialog opens on.
  const updateSearch = (update: (current: SubscriptionsSearch) => SubscriptionsSearch) =>
    void navigate({ search: update, state: (current) => current, replace: true });
  const series = tab === 'series';
  const { t, language } = useI18n();
  const { data: subscriptions, byChannel, isReady, hasHidden } = useSubscriptions();
  const userId = useAuth().user?.id ?? '';
  const { collections } = useCollections();
  const { items: newVideos } = useNotifications();
  const writeQuery = useCallback(
    (next: string | undefined) => void navigate({ search: (current) => ({ ...current, q: next }), state: (current) => current, replace: true }),
    [navigate],
  );
  const [search, setSearch] = useSearchParamText(q, writeQuery);
  const searched = useDebouncedValue(search.trim(), SEARCH_DEBOUNCE_MS);
  const [searchOpen, setSearchOpen] = useState(search !== '');
  if (search && !searchOpen) {
    setSearchOpen(true);
  }
  const searchRowId = useId();
  const searchInput = useRef<HTMLInputElement>(null);
  const searchToggle = useRef<HTMLButtonElement>(null);
  const openSearch = () => {
    // Phones only show the keyboard for a focus made within the tap itself.
    flushSync(() => setSearchOpen(true));
    searchInput.current?.focus();
  };
  const closeSearch = () => {
    setSearch('');
    setSearchOpen(false);
    searchToggle.current?.focus();
  };
  const [videoCount, setVideoCount] = useState<number | null>(null);
  const [seriesCount, setSeriesCount] = useState<number | null>(null);
  const [seriesOpened, setSeriesOpened] = useState(series);
  if ((series || searched) && !seriesOpened) {
    setSeriesOpened(true);
  }
  const known = useMemo(() => new Set(collections.map((collection) => collection.id)), [collections]);
  const anyUnclassified = useMemo(() => hasUnclassified(subscriptions, known), [subscriptions, known]);
  const scope = effectiveScope(collection ?? ALL_SCOPE, known, anyUnclassified);
  const scopeCounts = useMemo(() => newVideoCounts(newVideos, byChannel, known), [newVideos, byChannel, known]);
  const scoped = useMemo(() => scopeSubscriptions(subscriptions, scope, known), [subscriptions, scope, known]);
  const filters = useMemo(
    () =>
      buildChannelFilters(scoped).sort(
        (a, b) => a.name.localeCompare(b.name, language, { sensitivity: 'base', numeric: true }) || filterIdentity(a).localeCompare(filterIdentity(b)),
      ),
    [scoped, language],
  );
  const selectedFilter = selected ? filters.find((filter) => filterIdentity(filter) === selected) : undefined;
  const available = useMemo(() => (selectedFilter ? filterChannels(selectedFilter) : filters.flatMap(filterChannels)), [selectedFilter, filters]);
  const platforms = useMemo(() => [...new Set(available.map((channel) => channel.platform))].sort(), [available]);
  const platform = requestedPlatform && platforms.includes(requestedPlatform) ? requestedPlatform : undefined;
  const selectedChannels = useMemo(
    () => (platform ? available.filter((channel) => channel.platform === platform) : selectedFilter || scope !== ALL_SCOPE ? available : undefined),
    [available, platform, scope, selectedFilter],
  );
  const channelIds = useMemo(() => (selectedFilter ? selectedChannels?.map((channel) => channel.id).sort() : undefined), [selectedFilter, selectedChannels]);
  const allowedPlatforms = useMemo(
    () => (channelIds ? undefined : platform ? [platform] : hasHidden ? platforms : undefined),
    [channelIds, platform, platforms, hasHidden],
  );
  const selectChannel = (key?: string) => {
    const next = key && platform ? filters.find((filter) => filterIdentity(filter) === key) : undefined;
    const compatible = !next || filterChannels(next).some((channel) => channel.platform === platform);
    updateSearch((current) => ({ ...current, channel: key, platform: compatible ? platform : undefined }));
  };
  const emptyScope = isReady && scope !== ALL_SCOPE && scoped.length === 0;
  const scopeName = scope === UNCLASSIFIED_SCOPE ? t('collections.unclassified') : collections.find((item) => item.id === scope)?.name;
  const countScope = isReady && scoped.length ? subscriptionCountFilter(userId, scope, channelIds, allowedPlatforms) : undefined;
  const totalSeries = useSubscriptionCount('series', !seriesOpened ? countScope : undefined, String(scoped.length));
  const counts = { videos: videoCount, series: seriesOpened ? seriesCount : totalSeries };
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
  const unclassifiedChannels = unclassified.reduce(
    (total, row) => total + rowSubscriptions(row).filter((subscription) => !(subscription.collections ?? []).some((id) => known.has(id))).length,
    0,
  );
  const singleSubscription = selectedFilter && !isChannelGroup(selectedFilter) ? byChannel.get(selectedFilter.id) : undefined;
  const duplicates = useMemo(
    () => ungroupedDuplicates(subscriptions).sort((a, b) => a.name.localeCompare(b.name, language, { sensitivity: 'base', numeric: true })),
    [subscriptions, language],
  );
  const grouping = useGroupSubscriptions();
  const live = useSubscriptionsLive(useMemo(() => subscriptions.map((subscription) => subscription.channel).sort(), [subscriptions]));
  // A bubble is live when any channel it stands for is.
  const liveFilters = useMemo(() => {
    const channels = new Set(live.map((item) => `${item.platform}:${item.channelRecordId}`));
    return new Set(filters.filter((filter) => filterChannels(filter).some((channel) => channels.has(`${channel.platform}:${channel.id}`))).map(filterIdentity));
  }, [live, filters]);
  return (
    <div className="subscriptions-page @container -mt-3 space-y-4 desktop:-mt-6">
      <div className="space-y-2">
        <header data-page-title="" className="flex flex-wrap items-center gap-x-1 border-b pt-1 @3xl:h-[60px] @3xl:flex-nowrap @3xl:gap-x-2 @3xl:pt-0">
          <h1 className="mr-auto truncate text-lg font-bold tracking-tight @3xl:mr-5 @3xl:text-2xl">{t('nav.subscriptions')}</h1>
          <nav
            aria-label={t('nav.subscriptions')}
            className={cn(
              'order-last flex h-10 gap-5 @3xl:order-none @3xl:mr-auto @3xl:h-full',
              selectedFilter ? '@max-3xl:order-1 @max-3xl:mr-auto @max-3xl:gap-3' : 'w-full @3xl:w-auto',
            )}
          >
            {(['videos', 'series'] as const).map((next) => {
              const current = next === (series ? 'series' : 'videos');
              const count = isReady && scoped.length === 0 ? 0 : counts[next];
              return (
                <Link
                  key={next}
                  from="/subscriptions"
                  to="/subscriptions"
                  search={(current) => ({ ...current, tab: next, order: next === 'series' && current.order === 'popular' ? undefined : current.order })}
                  aria-current={current ? 'page' : undefined}
                  className={cn(
                    'inline-flex items-center gap-1.5 border-b-2 text-sm font-semibold',
                    current ? 'border-primary text-primary' : 'border-transparent text-muted-foreground hover:text-foreground',
                  )}
                >
                  {t(next === 'videos' ? 'subscriptions.videos' : 'nav.series')}
                  {count !== null && (
                    <span className="text-[11px] font-normal tabular-nums text-muted-foreground sm:text-xs">{count.toLocaleString(language)}</span>
                  )}
                </Link>
              );
            })}
          </nav>
          <Button
            ref={searchToggle}
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('subscriptions.search')}
            aria-expanded={searchOpen}
            aria-controls={searchRowId}
            onClick={searchOpen ? closeSearch : openSearch}
            className="aria-expanded:bg-accent aria-expanded:text-primary"
          >
            <Search aria-hidden="true" className="size-[18px]" />
          </Button>
          <SubscriptionFilters
            platforms={platforms}
            platform={platform}
            order={order}
            series={series}
            onChange={(next, sort) => updateSearch((current) => ({ ...current, platform: next, order: sort === 'desc' ? undefined : sort }))}
          />
          {selectedFilter && <div aria-hidden="true" className="w-full @3xl:hidden" />}
          <div className={cn('min-w-0', selectedFilter && '@max-3xl:order-2 @max-3xl:max-w-[38%]')}>
            <SubscriptionChannels channels={filters} selected={selectedFilter} scopeName={scopeName} live={liveFilters} onSelect={selectChannel}>
              {isReady && (selectedFilter || duplicates.length > 0 || unclassified.length > 0) && (
                <details className="space-y-2">
                  <summary className="cursor-pointer rounded-lg py-2 text-sm font-medium text-muted-foreground hover:text-foreground">
                    {t('collections.organize')}
                  </summary>
                  {duplicates.length > 0 && (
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
                            <span className="min-w-0 flex-1 text-muted-foreground">
                              {t('subscriptions.group.duplicate', { name: duplicate.name, platforms })}
                            </span>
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
                  {unclassified.length > 0 && (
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
                  {selectedFilter && (
                    <ChannelGroupBar
                      key={filterIdentity(selectedFilter)}
                      selected={selectedFilter}
                      subscription={singleSubscription}
                      subscriptions={subscriptions}
                      grouping={grouping}
                      onGrouped={() => {
                        const grouped = filterIdentity(selectedFilter);
                        updateSearch((current) => (current.channel === grouped ? { ...current, channel: undefined } : current));
                      }}
                    />
                  )}
                </details>
              )}
              {grouping.error && <ErrorSnackbar message={t('subscriptions.group.failed')} action={t('common.dismiss')} onAction={grouping.dismissError} />}
            </SubscriptionChannels>
          </div>
        </header>
        <div id={searchRowId} className={cn('items-center gap-1', searchOpen ? 'flex' : 'hidden')}>
          <Input
            ref={searchInput}
            type="search"
            aria-label={t('subscriptions.search')}
            placeholder={t('subscriptions.search')}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Escape' && !event.nativeEvent.isComposing) {
                event.preventDefault();
                closeSearch();
              }
            }}
            className="min-w-0 flex-1"
          />
          <Button type="button" variant="ghost" size="icon" aria-label={t('search.quick.close')} onClick={closeSearch}>
            <X aria-hidden="true" />
          </Button>
        </div>
        {isReady ? (
          <CollectionFilters
            collections={collections}
            selected={scope}
            unclassified={anyUnclassified}
            counts={scopeCounts}
            manage
            onSelect={(next) => updateSearch((current) => ({ ...current, collection: next === ALL_SCOPE ? undefined : next, channel: undefined }))}
          >
            {platform && (
              <Button
                variant="outline"
                className="order-first h-8 rounded-full border-primary/40 text-xs text-primary @5xl:order-none"
                aria-label={t('subscriptions.removeFilter', { name: platformName(platform) })}
                onClick={() => updateSearch((current) => ({ ...current, platform: undefined }))}
              >
                {platformName(platform)}
                <X aria-hidden="true" className="size-3" />
              </Button>
            )}
            {order !== 'desc' && (
              <Button
                variant="outline"
                className="order-first h-8 rounded-full border-primary/40 text-xs text-primary @5xl:order-none"
                aria-label={t('subscriptions.removeFilter', { name: t(subscriptionOrderLabel[order]) })}
                onClick={() => updateSearch((current) => ({ ...current, order: undefined }))}
              >
                {t(subscriptionOrderLabel[order])}
                <X aria-hidden="true" className="size-3" />
              </Button>
            )}
          </CollectionFilters>
        ) : (
          <div aria-hidden="true" className="py-1">
            <Skeleton className="h-8 w-40 rounded-full" />
          </div>
        )}
      </div>
      {emptyScope ? (
        <p role="status" className="py-10 text-center text-sm text-muted-foreground">
          {t('collections.empty')}
        </p>
      ) : (
        <>
          <div hidden={series} className="space-y-5">
            <LocalSubscriptions
              scope={scope}
              channelName={selectedFilter?.name}
              countScope={countScope}
              channelIds={channelIds}
              allowedPlatforms={allowedPlatforms}
              selectedChannels={selectedChannels}
              live={live}
              onCountChange={setVideoCount}
              active={!series}
              searched={searched}
              order={order}
              activePlatform={platform}
            />
          </div>
          {seriesOpened && (
            <div hidden={!series}>
              <SeriesPage
                active={series}
                selectedChannels={selectedChannels}
                onCountChange={setSeriesCount}
                query={foldSearch(searched)}
                order={order === 'asc' ? 'asc' : 'desc'}
              />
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
  channelName,
  countScope,
  channelIds,
  allowedPlatforms,
  selectedChannels,
  live,
  onCountChange,
  active,
  searched,
  order,
  activePlatform,
}: {
  scope: CollectionScope;
  channelName?: string;
  countScope?: string;
  channelIds?: string[];
  allowedPlatforms?: string[];
  selectedChannels?: ChannelResult[];
  live: SubscriptionLive[];
  onCountChange: (count: number | null) => void;
  active: boolean;
  searched: string;
  order: SubscriptionOrder;
  activePlatform?: string;
}) {
  const { t } = useI18n();
  const { data: subscriptions = [], isReady } = useSubscriptions();
  const userId = useAuth().user?.id ?? '';
  const { isReady: settingsReady, isError: settingsError, settings } = useUserSettings();
  const hideSubscriberOnly = settings?.hide_subscriber_only === true;
  const channels = useMemo(
    () =>
      new Map(
        subscriptions.flatMap((subscription): [string, ChannelRecord][] =>
          subscription.channelInfo ? [[subscription.channel, subscription.channelInfo]] : [],
        ),
      ),
    [subscriptions],
  );
  const resumeScope = useMemo<WatchHistoryScope>(() => {
    if (activePlatform || scope === UNCLASSIFIED_SCOPE) {
      return { kind: 'channels', ids: selectedChannels?.map((channel) => channel.id).sort() ?? [] };
    }
    return scope ? { kind: 'collection', id: scope } : { kind: 'subscribed' };
  }, [scope, activePlatform, selectedChannels]);
  const resume = useContinueWatching(resumeScope, !searched && !channelIds);
  const waitingForResume = !resume.isFirstPageReady && !resume.isError;
  // A narrowed scope often has nothing to resume: its placeholder would only flash.
  const shelfPending = waitingForResume && resumeScope.kind === 'subscribed';
  const empty = isReady && subscriptions.length === 0;
  // Streams in progress come first, whatever the page of videos loaded below: they honour the selected channels, the platform and the search.
  const liveVideos = useMemo<VideoResult[]>(() => {
    const needle = foldSearch(searched);
    return live.flatMap((item) => {
      const channel = channels.get(item.channelRecordId);
      if (
        !channel ||
        (activePlatform && item.platform !== activePlatform) ||
        !matchesChannels(selectedChannels, { platform: item.platform, channelId: item.channelRecordId })
      ) {
        return [];
      }
      const title = item.title || channel.name;
      if (needle && !foldSearch(title).includes(needle)) {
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
          viewCount: item.viewers,
          likeCount: null,
          dislikeCount: null,
          live: true,
          category: item.category,
        },
      ];
    });
  }, [live, channels, selectedChannels, activePlatform, searched]);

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
      <div aria-live="polite" aria-busy="true" className="space-y-6">
        <span className="sr-only">{t('subscriptions.loading')}</span>
        {shelfPending && <ContinueWatchingSkeleton compact />}
        <VideoGridSkeleton />
      </div>
    );
  }
  return (
    <>
      <ContinueWatching compact items={resume.items} isPending={shelfPending} isError={resume.isError} onRetry={resume.retry} />
      {waitingForResume && (
        <div aria-live="polite" aria-busy="true">
          <span className="sr-only">{t('subscriptions.loading')}</span>
          <VideoGridSkeleton />
        </div>
      )}
      <SubscriptionVideoPages
        key={`${scope}|${channelIds?.join(',')}|${allowedPlatforms?.join(',')}|${searched}|${hideSubscriberOnly}|${order}`}
        heading={searched ? t('subscriptions.results') : (channelName ?? t(order === 'desc' ? 'subscriptions.latest' : subscriptionOrderLabel[order]))}
        order={order}
        hideSubscriberOnly={hideSubscriberOnly}
        collection={subscribedVideoCollection(userId, scope)}
        countScope={countScope}
        channelIds={channelIds}
        platforms={allowedPlatforms}
        channels={channels}
        query={searched}
        liveVideos={liveVideos}
        visible={active && !waitingForResume}
        excludedIds={resume.ids}
        onCountChange={onCountChange}
      />
    </>
  );
}
