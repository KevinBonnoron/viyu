import { eq, useLiveInfiniteQuery } from '@tanstack/react-db';
import { createFileRoute, Link, redirect, useLocation } from '@tanstack/react-router';
import { Clock, Trash2 } from 'lucide-react';
import { type ReactNode, useCallback, useMemo, useState } from 'react';
import {
  scopedWatchHistoryCollection,
  searchedWatchHistoryCollection,
  type WatchHistoryScope,
  watchHistoryCollection,
  watchHistoryScopeKey,
} from '@/collections/watch-history.collection';
import { CollectionFilters } from '@/components/collection-filters';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { EmptyState } from '@/components/empty-state';
import { PageTitle } from '@/components/page-title';
import { type SavedVideoEntry, SavedVideoGrid } from '@/components/saved-video-grid';
import { SourceFeedView, SourceModes } from '@/components/source-feed';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { clearUserPlaybackPositions } from '@/features/video/utils/playback-position';
import { useSearchParamText } from '@/hooks/useSearchParamText';
import { api } from '@/lib/api';
import { ALL_SCOPE } from '@/lib/collection-scope';
import { parseHistorySearch } from '@/lib/route-search';
import { removeVideoHistory } from '@/lib/watch-history';
import { useAuth } from '@/providers/auth-provider';
import { useCollections } from '@/providers/collections-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useActiveSource, useSources } from '@/providers/sources-provider';
import { useUndo } from '@/providers/undo-provider';

export const Route = createFileRoute('/_app/history')({
  validateSearch: parseHistorySearch,
  beforeLoad: ({ location, search }) => {
    const params = new URLSearchParams(location.searchStr);
    if (params.has('source')) {
      throw redirect({ to: '/history', search, state: { viyuSource: params.get('source') || undefined }, replace: true });
    }
  },
  component: HistoryPage,
});

const HISTORY_PAGE_SIZE = 36;

function HistoryPage() {
  const { t } = useI18n();
  const source = useActiveSource(useLocation({ select: (location) => location.state.viyuSource }));
  const navigate = Route.useNavigate();
  return (
    <div className="space-y-6">
      <PageTitle description={t('ui.library.historyDescription')}>{t('nav.history')}</PageTitle>
      <SourceModes
        source={source}
        capability="history"
        localLabel={t('history.localTab')}
        onChange={(selected) => void navigate({ state: { viyuSource: selected } })}
      />
      {source ? <SourceFeedView platform={source} kind="history" /> : <LocalHistory />}
    </div>
  );
}

/** The account's history, newest first, one page at a time: each page is loaded from PocketBase when the end of the list scrolls into view. */
function LocalHistory() {
  const { t } = useI18n();
  const { user } = useAuth();
  const userId = user?.id ?? '';
  const { isEnabled } = useSources();
  const offerUndo = useUndo();
  const { collections } = useCollections();
  const { collection: chosenCollection = ALL_SCOPE, q } = Route.useSearch();
  const navigate = Route.useNavigate();
  const writeQuery = useCallback(
    (next: string | undefined) => void navigate({ search: (current) => ({ ...current, q: next }), state: (current) => current, replace: true }),
    [navigate],
  );
  const [search, setSearch] = useSearchParamText(q, writeQuery);
  // A collection deleted meanwhile no longer narrows the history.
  const collection = collections.some((item) => item.id === chosenCollection) ? chosenCollection : ALL_SCOPE;
  const [confirmClear, setConfirmClear] = useState(false);
  const source = useMemo(() => {
    const scope: WatchHistoryScope | undefined = collection ? { kind: 'collection', id: collection } : undefined;
    if (q) {
      return searchedWatchHistoryCollection(userId, scope, q);
    }
    return scope ? scopedWatchHistoryCollection(userId, scope) : watchHistoryCollection;
  }, [userId, collection, q]);
  const scopeKey = collection ? watchHistoryScopeKey(userId, { kind: 'collection', id: collection }) : userId;
  const sourceKey = q ? `${scopeKey}|search:${q}` : scopeKey;
  const { data, isReady, isError, hasNextPage, isFetchingNextPage, fetchNextPage } = useLiveInfiniteQuery(
    (q) =>
      q
        .from({ history: source })
        .where(({ history }) => eq(history.user, userId))
        .orderBy(({ history }) => history.watched_at, 'desc'),
    { pageSize: HISTORY_PAGE_SIZE, queryKey: ['history', sourceKey] },
  );
  const entries = useMemo<SavedVideoEntry[]>(
    () =>
      data
        // A video of a platform that was turned off stays stored but is not shown; a row whose video could not be expanded is kept.
        .filter((row) => !row.expand?.video || isEnabled(row.expand.video.platform))
        .map((row) => ({
          id: row.id,
          video: row.video,
          record: row.expand?.video,
          watched_at: row.watched_at,
          position: row.position,
          series: row.series || undefined,
        })),
    [data, isEnabled],
  );
  const removeHistory = async (entry: SavedVideoEntry) => {
    if (!user) {
      throw new Error('An active account is required');
    }
    const undo = await removeVideoHistory(user.id, entry.video);
    offerUndo(t('video.removedFromHistory'), undo);
  };
  const clearHistory = async () => {
    if (!user) {
      throw new Error('An active account is required');
    }
    await api.history.clear();
    // Server entries are gone; the per-video local resume positions of this account go with them.
    clearUserPlaybackPositions(user.id);
  };
  const filters = (
    <div className="space-y-3">
      <Input
        type="search"
        aria-label={t('history.search')}
        placeholder={t('history.search')}
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        className="sm:max-w-md"
      />
      {collections.length > 0 && (
        <CollectionFilters
          collections={collections}
          selected={collection}
          onSelect={(next) =>
            void navigate({
              search: (current) => ({ ...current, collection: next === ALL_SCOPE ? undefined : next }),
              state: (current) => current,
              replace: true,
            })
          }
        />
      )}
    </div>
  );
  let content: ReactNode;
  if (isError) {
    content = (
      <p role="alert" className="rounded-xl border border-destructive/25 bg-card p-5 text-destructive">
        {t('ui.library.loadError')}
      </p>
    );
  } else if (!isReady) {
    content = (
      <>
        {!q && (
          <div className="-mt-2 mb-4 flex justify-end" aria-hidden="true">
            <Skeleton className="h-8 w-40" />
          </div>
        )}
        <VideoGridSkeleton saved />
      </>
    );
  } else {
    content = (
      <>
        {data.length > 0 && !q && (
          <div className="-mt-2 mb-4 flex justify-end">
            <Button variant="outline" size="sm" onClick={() => setConfirmClear(true)}>
              <Trash2 aria-hidden="true" className="size-4" />
              {t('history.clearAll')}
            </Button>
          </div>
        )}
        {data.length === 0 && (q || collection) ? (
          <p className="mt-4 text-muted-foreground">{t(q ? 'history.noSearchResults' : 'history.collectionEmpty')}</p>
        ) : (
          data.length === 0 && (
            <EmptyState icon={Clock} title={t('history.emptyTitle')} description={t('history.emptyDescription')}>
              <Button asChild variant="outline">
                <Link to="/search">{t('search.videos')}</Link>
              </Button>
            </EmptyState>
          )
        )}
        <SavedVideoGrid
          entries={entries}
          onRemove={removeHistory}
          showProgress
          onEndReached={hasNextPage && !isFetchingNextPage ? () => void fetchNextPage() : undefined}
        />
        {isFetchingNextPage && <VideoGridSkeleton saved fillViewport={false} />}
        {confirmClear && (
          <ConfirmDialog
            title={t('history.clearAll')}
            description={t('history.clearAllConfirm')}
            confirmLabel={t('common.delete')}
            pendingLabel={t('history.removing')}
            cancelLabel={t('common.cancel')}
            errorMessage={t('history.clearAllError')}
            onConfirm={clearHistory}
            onClose={() => setConfirmClear(false)}
          />
        )}
      </>
    );
  }
  return (
    <>
      {filters}
      {content}
    </>
  );
}
