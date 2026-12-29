import { createFileRoute, redirect, useLocation } from '@tanstack/react-router';
import { Search } from 'lucide-react';
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { EmptyState } from '@/components/empty-state';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { FilterChip, MediaFilters } from '@/components/media-filters';
import { PageTitle } from '@/components/page-title';
import { SearchGrid } from '@/components/search-grid';
import { SourceModes } from '@/components/source-feed';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useLocalSearch } from '@/hooks/useLocalSearch';
import { useSearch, useTypedSearchSettle } from '@/hooks/useSearch';
import { LOOKUP_HIDDEN, useVisibleVideos } from '@/hooks/useVisibleVideos';
import { requestError } from '@/lib/api-error';
import { useOpenLink } from '@/lib/links';
import { localVideoResult } from '@/lib/local-search';
import { pastedLink } from '@/lib/pasted-link';
import { platformName } from '@/lib/platforms';
import { searchPlatformOrAll } from '@/lib/source-activation';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';
import { useActiveSource, useSources } from '@/providers/sources-provider';
import { isChannelResult, type SearchResult } from '@/types';

export const Route = createFileRoute('/_app/search')({
  validateSearch: (search: Record<string, unknown>): { q?: string } => ({
    q: typeof search.q === 'string' ? search.q : undefined,
  }),
  beforeLoad: ({ location, search }) => {
    const params = new URLSearchParams(location.searchStr);
    if (params.has('source')) {
      throw redirect({ to: '/search', search: { q: search.q }, state: { viyuSource: params.get('source') || undefined }, replace: true });
    }
  },
  component: SearchPage,
});

function SearchPage() {
  const { t } = useI18n();
  const { q } = Route.useSearch();
  const source = useActiveSource(useLocation({ select: (location) => location.state.viyuSource }));
  const { isEnabled } = useSources();
  // A platform chosen earlier that has been disabled since is not searched: the search goes back to every enabled platform.
  const platform = searchPlatformOrAll(useLocation({ select: (location) => location.state.viyuSearchPlatform }) ?? source ?? 'all', isEnabled);
  // A pasted video or channel link is opened directly only while its platform is enabled; otherwise it is an ordinary query.
  const directLink = (value: string | undefined) => {
    const link = value ? pastedLink(value) : null;
    return link && isEnabled(link.platform) ? link : null;
  };
  const navigate = Route.useNavigate();
  const openLink = useOpenLink();
  const [linkError, setLinkError] = useState<TranslationKey | null>(null);
  const qLink = directLink(q);
  const qLinkPlatform = qLink?.platform;
  const linkAttempt = useRef<AbortController | null>(null);
  // Cancellation and automatic opening share a lifetime; filter-only history state changes do not end it.
  useLayoutEffect(
    () => () => {
      linkAttempt.current?.abort();
      linkAttempt.current = null;
    },
    [q, qLinkPlatform, source, openLink],
  );
  const searchInput = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState(q ?? '');
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    searchInput.current?.focus({ preventScroll: true });
  }, []);
  // The URL query follows the input, except when it is the echo of a search this page launched:
  // overwriting the input then would discard characters typed while that search was starting.
  const own = useRef<string>(undefined);
  useEffect(() => {
    if (q === own.current) {
      return;
    }
    own.current = undefined;
    setQuery(q ?? '');
  }, [q]);
  useAbortableEffect(() => {
    if (!q || !qLinkPlatform || (linkAttempt.current && !linkAttempt.current.signal.aborted)) {
      return;
    }
    const controller = new AbortController();
    linkAttempt.current = controller;
    setLinkError(null);
    // The address opens the link by itself: going back must skip it.
    void openLink(q, { source: source === qLinkPlatform ? source : undefined, signal: controller.signal, replace: true }).catch((failure: unknown) => {
      if (!controller.signal.aborted) {
        setLinkError(requestError(failure));
      }
    });
    return () => controller.abort();
  }, [q, qLinkPlatform, source, openLink]);
  // Typing alone searches after a pause. It replaces the history entry so keystrokes do not stack up
  // (only Enter pushes one) and never opens a pasted video link; that needs explicit validation.
  useTypedSearchSettle(query, (value) => {
    if (value !== q) {
      own.current = value;
      void navigate({ search: { q: value }, state: { viyuSource: source, viyuSearchPlatform: platform }, replace: true });
    }
  });
  return (
    <div className="space-y-4">
      <PageTitle
        description={t('ui.library.searchDescription')}
        tabs={
          <SourceModes
            source={source}
            capability="search"
            localLabel={t('search.allTab')}
            // An address holding a pasted link opens it by itself: it is replaced, never stacked, so going back skips it.
            onChange={(selected, selectedPlatform) =>
              void navigate({ search: { q }, state: { viyuSource: selected, viyuSearchPlatform: selectedPlatform }, replace: !!qLink })
            }
          />
        }
        actions={
          <form
            onSubmit={(event) => {
              event.preventDefault();
              const value = query.trim();
              if (!value) {
                return;
              }
              linkAttempt.current?.abort();
              linkAttempt.current = null;
              const link = directLink(value);
              if (link) {
                const controller = new AbortController();
                linkAttempt.current = controller;
                setLinkError(null);
                // Any address that opens a link by itself must be replaced, even when submitting a different link.
                void openLink(value, { source: source === link.platform ? source : undefined, signal: controller.signal, replace: !!qLink }).catch(
                  (failure: unknown) => {
                    if (!controller.signal.aborted) {
                      setLinkError(requestError(failure));
                    }
                  },
                );
              } else if (value === q) {
                setRetry((previous) => previous + 1);
              } else {
                own.current = value;
                void navigate({ search: { q: value }, state: { viyuSource: source, viyuSearchPlatform: platform } });
              }
            }}
            className="flex w-full min-w-0 items-center gap-2 pb-2 @3xl:w-[min(50%,34rem)] @3xl:pb-0"
          >
            <div className="relative min-w-0 flex-1">
              <Search aria-hidden="true" className="absolute left-3 top-1/2 -translate-y-1/2 size-4 text-muted-foreground" />
              <Input
                ref={searchInput}
                aria-label={t('search.videos')}
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder={t('search.placeholder')}
                className="pl-10"
              />
            </div>
            <Button type="submit" aria-label={t('nav.search')}>
              <Search className="@3xl:hidden" aria-hidden="true" />
              <span className="@max-3xl:hidden">{t('nav.search')}</span>
            </Button>
          </form>
        }
      >
        {t('nav.search')}
      </PageTitle>
      {q?.trim() && !qLink ? (
        <SearchResults key={`${platform}:${source ?? 'public'}:${q}:${retry}`} query={q} source={source} searchPlatform={platform} reuse={retry === 0} />
      ) : (
        !q && <EmptyState icon={Search} title={t('ui.library.searchEmptyTitle')} description={t('ui.library.searchEmptyDescription')} />
      )}
      {linkError && <ErrorSnackbar message={t(linkError)} action={t('common.dismiss')} onAction={() => setLinkError(null)} />}
    </div>
  );
}

const videoOf = (result: SearchResult) => (isChannelResult(result) ? undefined : result);

function SearchResults({ query, source, searchPlatform, reuse }: { query: string; source?: string; searchPlatform: string; reuse: boolean }) {
  const { t } = useI18n();
  const {
    results,
    hasMore,
    loading,
    requestError: error,
    platformFailures,
    loadMore,
    retry,
  } = useSearch({ query, platform: searchPlatform, source, reuseHandoff: reuse });
  // Local matches come first, instantly from records Viyu already holds; the server answers are
  // de-duplicated against them and appended as they arrive. They respect the search's platform
  // intent, not the platform list derived from whatever has loaded.
  const local = useLocalSearch(query, searchPlatform === 'all' ? undefined : searchPlatform);
  const localResults = useMemo<SearchResult[]>(
    () => [
      ...local.channels.map((channel) => ({ id: channel.id, platform: channel.platform, name: channel.name, thumbnail: channel.thumbnail }) as SearchResult),
      ...local.videos.map((match) => localVideoResult(match) as SearchResult),
    ],
    [local],
  );
  const localIds = useMemo(() => new Set(localResults.map((result) => `${result.platform}:${result.id}`)), [localResults]);
  const combinedResults = useMemo(
    () => [...localResults, ...results.filter((result) => !localIds.has(`${result.platform}:${result.id}`))],
    [localResults, results, localIds],
  );
  const platforms = useMemo(() => [...new Set(combinedResults.map((result) => result.platform))].sort(), [combinedResults]);
  const [selectedPlatform, setSelectedPlatform] = useState<string>();
  const platform = selectedPlatform && platforms.includes(selectedPlatform) ? selectedPlatform : undefined;
  const filteredResults = useMemo(
    () => (platform ? combinedResults.filter((result) => result.platform === platform) : combinedResults),
    [combinedResults, platform],
  );
  // The library (followed channels and their videos) and the search results are two sections, never one mixed grid.
  const libraryResults = useMemo(() => filteredResults.filter((result) => localIds.has(`${result.platform}:${result.id}`)), [filteredResults, localIds]);
  const searchResults = useMemo(() => filteredResults.filter((result) => !localIds.has(`${result.platform}:${result.id}`)), [filteredResults, localIds]);
  const { visible } = useVisibleVideos(filteredResults, videoOf, LOOKUP_HIDDEN);

  return (
    <div className="space-y-4">
      {combinedResults.length > 0 && (
        <div className="@container">
          <div className="flex items-center gap-2">
            <p className="mr-auto text-xs text-muted-foreground">{t('ui.library.resultCount', { count: visible.length })}</p>
            {platform && <FilterChip label={platformName(platform)} onClear={() => setSelectedPlatform(undefined)} />}
            <MediaFilters platforms={platforms} platform={platform} onChange={setSelectedPlatform} />
          </div>
        </div>
      )}
      {platformFailures.length > 0 && (
        <ul role="status" className="space-y-1 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm">
          {platformFailures.map((failure) => (
            <li key={failure.platform}>
              <span className="font-medium">{t('search.platformFailed', { platform: platformName(failure.platform) })}</span>{' '}
              <span className="text-muted-foreground">{t(failure.error)}</span>
            </li>
          ))}
        </ul>
      )}
      {loading && combinedResults.length === 0 && <Skeleton aria-hidden="true" className="h-4 w-24" />}
      {libraryResults.length > 0 && (
        <section aria-label={t('search.localSection')} className="space-y-3">
          <h2 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{t('search.localSection')}</h2>
          <SearchGrid results={libraryResults} />
        </section>
      )}
      {searchResults.length > 0 && (
        <section aria-label={t('search.resultsSection')} className="space-y-3">
          {libraryResults.length > 0 && <h2 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{t('search.resultsSection')}</h2>}
          <SearchGrid results={searchResults} onEndReached={hasMore && !loading && !error ? loadMore : undefined} />
        </section>
      )}
      {loading && (
        <div aria-live="polite" aria-busy="true">
          <span className="sr-only">{t(results.length === 0 ? 'search.loading' : 'search.moreLoading')}</span>
          <VideoGridSkeleton fillViewport={combinedResults.length === 0} />
        </div>
      )}
      {error && <ErrorSnackbar message={t(error)} action={t('search.retry')} onAction={retry} />}
      {!loading && !error && combinedResults.length === 0 && (
        <EmptyState icon={Search} title={t('search.empty')} description={t('ui.library.searchNoResultsDescription')} />
      )}
    </div>
  );
}
