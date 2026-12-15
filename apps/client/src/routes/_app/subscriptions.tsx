import { createFileRoute, Link, redirect } from '@tanstack/react-router';
import { FolderInput, Users } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { subscribedVideoCollection } from '@/collections/subscribed-video.collection';
import type { WatchHistoryScope } from '@/collections/watch-history.collection';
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
import { useContinueWatching } from '@/hooks/useContinueWatching';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { useGroupSubscriptions } from '@/hooks/useSubscriptions';
import { useSubscriptionsLive } from '@/hooks/useSubscriptionsLive';
import { useHideSubscriberOnly, useUserSettings } from '@/hooks/useUserSettings';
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
import { SEARCH_DEBOUNCE_MS } from '@/lib/search-query';
import { parseSubscriptionsSearch, type SubscriptionsSearch } from '@/lib/route-search';
import { foldSearch } from '@/lib/text';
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
  const { tab, collection, channel: selected, platform, q, order = 'desc' } = Route.useSearch();
  const navigate = Route.useNavigate();
  // The state is kept: it carries the source the search dialog opens on.
  const updateSearch = (update: (current: SubscriptionsSearch) => SubscriptionsSearch) =>
    void navigate({ search: update, state: (current) => current, replace: true });
  const series = tab === 'series';
  const { t, language } = useI18n();
  const { data: subscriptions, byChannel, isReady } = useSubscriptions();
  const { collections } = useCollections();
  const { items: newVideos } = useNotifications();
  const [search, setSearch] = useState(q ?? '');
  const [seenQuery, setSeenQuery] = useState(q);
  // A query changed from outside the field (the sidebar link, the browser history) replaces what was typed.
  if (q !== seenQuery) {
    setSeenQuery(q);
    if (q !== (search.trim() || undefined)) {
      setSearch(q ?? '');
    }
  }
  const typed = useDebouncedValue(search.trim(), SEARCH_DEBOUNCE_MS);
  const currentQuery = useRef(q);
  useEffect(() => {
    currentQuery.current = q;
  });
  // Only a change of the typed text writes the URL: with `q` as a dependency, a query just replaced from outside would be written back over.
  useEffect(() => {
    const next = typed || undefined;
    if (next !== currentQuery.current) {
      void navigate({ search: (current) => ({ ...current, q: next }), state: (current) => current, replace: true });
    }
  }, [typed, navigate]);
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
          <CollectionFilters
            collections={collections}
            selected={scope}
            unclassified={anyUnclassified}
            counts={scopeCounts}
            manage
            onSelect={(next) => updateSearch((current) => ({ ...current, collection: next === ALL_SCOPE ? undefined : next, channel: undefined }))}
          />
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
              onSelect={(next) => updateSearch((current) => ({ ...current, channel: next }))}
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
            onGrouped={() => {
              const grouped = filterIdentity(selectedFilter);
              updateSearch((current) => (current.channel === grouped ? { ...current, channel: undefined } : current));
            }}
          />
        )}
        {grouping.error && <ErrorSnackbar message={t('subscriptions.group.failed')} action={t('common.dismiss')} onAction={grouping.dismissError} />}
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b">
          <nav aria-label={t('nav.subscriptions')} className="flex gap-2">
            <Link
              from="/subscriptions"
              to="/subscriptions"
              search={(current) => ({ ...current, tab: 'videos' })}
              aria-current={!series ? 'page' : undefined}
              className={`border-b-2 px-3 py-2 text-sm font-medium ${!series ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
            >
              {t('subscriptions.videos')}
              {videoCount !== null && (
                <span className="ml-2 rounded-full bg-muted px-2 py-0.5 text-xs text-muted-foreground">{videoCount.toLocaleString(language)}</span>
              )}
            </Link>
            <Link
              from="/subscriptions"
              to="/subscriptions"
              search={(current) => ({ ...current, tab: 'series' })}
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
            <ChronologicalOrderSelect
              value={order}
              onChange={(next) => updateSearch((current) => ({ ...current, order: next === 'asc' ? 'asc' : undefined }))}
            />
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
              platform={platform}
              onPlatformChange={(next) => updateSearch((current) => ({ ...current, platform: next }))}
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
  platform,
  onPlatformChange,
}: {
  scope: CollectionScope;
  channelSelected: boolean;
  selectedChannels?: ChannelResult[];
  live: SubscriptionLive[];
  onCountChange: (count: number | null) => void;
  active: boolean;
  query: string;
  order: ChronologicalOrder;
  platform?: string;
  onPlatformChange: (platform?: string) => void;
}) {
  const { t } = useI18n();
  const { data: subscriptions = [], isReady, hasHidden } = useSubscriptions();
  const userId = useAuth().user?.id ?? '';
  const hideSubscriberOnly = useHideSubscriberOnly();
  const { isReady: settingsReady, isError: settingsError } = useUserSettings();
  const searched = useDebouncedValue(query, SEARCH_DEBOUNCE_MS);
  const channels = useMemo(
    () =>
      new Map(
        subscriptions.flatMap((subscription): [string, ChannelRecord][] =>
          subscription.channelInfo ? [[subscription.channel, subscription.channelInfo]] : [],
        ),
      ),
    [subscriptions],
  );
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
  // PocketBase filters its history by the same scope as the timeline (unless it names too many channels), so the first page already holds what it can show.
  const resumeScope = useMemo<WatchHistoryScope>(
    () => (narrowed ? { kind: 'channels', ids: channelIds } : timelineCollectionId ? { kind: 'collection', id: timelineCollectionId } : { kind: 'subscribed' }),
    [narrowed, channelIds, timelineCollectionId],
  );
  const resume = useContinueWatching(resumeScope, !searched);
  const waitingForResume = !resume.isFirstPageReady && !resume.isError;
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
          viewCount: item.viewers ?? 0,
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
      <div aria-live="polite" aria-busy="true">
        <span className="sr-only">{t('subscriptions.loading')}</span>
        <VideoGridSkeleton />
      </div>
    );
  }
  return (
    <>
      <PlatformFilters platforms={platforms} selected={activePlatform} onChange={onPlatformChange} />
      <ContinueWatching items={resume.items} isError={resume.isError} onRetry={resume.retry} />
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
        onCountChange={onCountChange}
      />
    </>
  );
}
