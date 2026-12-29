import { createFileRoute, Link, redirect, useLocation } from '@tanstack/react-router';
import { Play, Search } from 'lucide-react';
import { type ReactNode, useCallback, useState } from 'react';
import { ContinueWatching } from '@/components/continue-watching';
import { EmptyState } from '@/components/empty-state';
import { FilterChip, MediaFilters } from '@/components/media-filters';
import { PageTitle } from '@/components/page-title';
import { SourceFeedView, SourceModes } from '@/components/source-feed';
import { Button } from '@/components/ui/button';
import { VideoGridSkeleton } from '@/components/video-grid-skeleton';
import { VideoGrid } from '@/features/video';
import { useContinueWatching } from '@/hooks/useContinueWatching';
import { useHomeFeeds } from '@/hooks/useHomeFeeds';
import { useLatestLike } from '@/hooks/useVideoStatuses';
import { mergeFeedVideos } from '@/lib/feed-results';
import { platformName } from '@/lib/platforms';
import { isSourceActive } from '@/lib/source-activation';
import { useI18n } from '@/providers/i18n-provider';
import { useActiveSource, useSources } from '@/providers/sources-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import type { Source } from '@/types';

export const Route = createFileRoute('/_app/')({
  validateSearch: (): Record<string, never> => ({}),
  beforeLoad: ({ location }) => {
    const params = new URLSearchParams(location.searchStr);
    if (params.has('source')) {
      throw redirect({ to: '/', state: { viyuSource: params.get('source') || undefined }, replace: true });
    }
  },
  component: FeedPage,
});

function FeedPage() {
  const { t } = useI18n();
  const source = useActiveSource(useLocation({ select: (location) => location.state.viyuSource }));
  const navigate = Route.useNavigate();
  const { sources, revision } = useSources();
  const modes = (
    <SourceModes source={source} capability="home" localLabel={t('feed.all')} onChange={(selected) => void navigate({ state: { viyuSource: selected } })} />
  );
  if (source) {
    return (
      <div className="space-y-4">
        <PageTitle tabs={modes} description={t('ui.library.feedDescription')}>
          {t('nav.feed')}
        </PageTitle>
        <SourceFeedView platform={source} kind="home" />
      </div>
    );
  }
  const homeSources = sources.filter((item) => isSourceActive(item) && item.capabilities.includes('home'));
  return <LocalFeed key={revision} sources={homeSources} modes={modes} />;
}

function LocalFeed({ sources, modes }: { sources: Source[]; modes: ReactNode }) {
  const { t } = useI18n();
  const { latest: latestLike, isReady: likesReady, isError: likesError } = useLatestLike();
  const { data: subscriptions, isReady: subscriptionsReady, isError: subscriptionsError } = useSubscriptions();
  const [selectedPlatform, setSelectedPlatform] = useState<string>();
  const [connectedPlatforms] = useState(() => sources.map((source) => source.platform));
  const { own, connected, loadMore: loadMoreOf } = useHomeFeeds(connectedPlatforms);
  // What keeps every feed from being made is told once.
  const failures = [own, ...connected].filter((feed) => feed.error && (feed === own || feed.error !== own.error || feed.videos.length > 0));
  const hasActivity = latestLike !== '' || subscriptions.length > 0;

  const resume = useContinueWatching();
  const combined = mergeFeedVideos(own.videos, connected);
  const rest = combined.filter((video) => !resume.ids.has(video.id));
  const platforms = [...new Set([...rest, ...resume.items.map((item) => item.video)].map((video) => video.platform))].sort();
  const platform = selectedPlatform && platforms.includes(selectedPlatform) ? selectedPlatform : undefined;
  if (selectedPlatform !== platform) {
    setSelectedPlatform(platform);
  }
  const shownVideos = platform ? rest.filter((video) => video.platform === platform) : rest;
  const shownResume = platform ? resume.items.filter((item) => item.video.platform === platform) : resume.items;
  const feedPending = own.loading || connected.some((feed) => feed.loading);
  const activityPending = combined.length === 0 && ((!likesReady && !likesError) || (!subscriptionsReady && !subscriptionsError));
  const pending = feedPending || activityPending || (combined.length === 0 && !resume.isReady && !resume.isError);
  const hasErrors = failures.length > 0 || resume.isError || likesError || subscriptionsError;
  const hasMore = connected.some((feed) => feed.hasMore && !feed.error && (!platform || feed.platform === platform));
  const loadMore = useCallback(() => {
    for (const feed of connected) {
      if (feed.hasMore && !feed.error && (!platform || feed.platform === platform)) {
        loadMoreOf(feed.platform);
      }
    }
  }, [connected, loadMoreOf, platform]);

  const welcome = !pending && !hasErrors && !hasActivity && combined.length === 0 && connected.length === 0 && resume.items.length === 0;
  return (
    <div className="space-y-4">
      <PageTitle
        description={t('ui.library.feedDescription')}
        tabs={modes}
        actions={
          <>
            {platform && <FilterChip label={platformName(platform)} onClear={() => setSelectedPlatform(undefined)} />}
            <MediaFilters platforms={platforms} platform={platform} onChange={setSelectedPlatform} />
          </>
        }
      >
        {t('nav.feed')}
      </PageTitle>
      {welcome && (
        <EmptyState icon={Play} title={t('feed.welcomeTitle')} description={t('feed.welcomeDescription')} className="min-h-[360px]">
          <Button asChild variant="outline">
            <Link to="/search">
              <Search aria-hidden="true" />
              {t('search.videos')}
            </Link>
          </Button>
        </EmptyState>
      )}
      <ContinueWatching items={shownResume} isPending={!resume.isReady && resume.items.length === 0} isError={resume.isError} onRetry={resume.retry} />
      {(likesError || subscriptionsError) && (
        <p role="alert" className="text-destructive">
          {t('ui.library.loadError')}
        </p>
      )}
      {failures.map((feed) => (
        <div key={feed.platform} role="alert">
          <p>{[sources.find((source) => source.platform === feed.platform)?.name, feed.error && t(feed.error)].filter(Boolean).join(' · ')}</p>
          <Button variant="outline" onClick={feed.retry}>
            {t('common.retry')}
          </Button>
        </div>
      ))}
      {shownVideos.length > 0 && shownResume.length > 0 && (
        <h2 className="text-base font-semibold tracking-tight desktop:text-lg">{t('feed.recommendations')}</h2>
      )}
      {(shownVideos.length > 0 || hasMore) && (
        <VideoGrid
          videos={shownVideos}
          sortByPublication={false}
          historyActions
          filterPlatforms={false}
          loadWhenEmpty
          onEndReached={hasMore && !feedPending ? loadMore : undefined}
        />
      )}
      {pending && (
        <div aria-live="polite" aria-busy="true" className="space-y-4">
          <span className="sr-only">{t('feed.loading')}</span>
          <VideoGridSkeleton fillViewport={combined.length === 0} />
        </div>
      )}
      {!welcome && !pending && !hasErrors && combined.length === 0 && resume.items.length === 0 && (
        <p className="text-muted-foreground">{connected.length ? t('feed.allEmpty') : t('feed.empty')}</p>
      )}
    </div>
  );
}
