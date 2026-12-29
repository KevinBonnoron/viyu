import { Link } from '@tanstack/react-router';
import { ListVideo } from 'lucide-react';
import { useMemo } from 'react';
import { SeriesEpisodeList, SeriesSyncStatus } from '@/components/series';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import type { SidePanelSection } from '@/features/video/components/side-panel';
import { usePlaylistPlayback } from '@/hooks/usePlaylistPlayback';
import { useSeriesDetails } from '@/hooks/useSeriesRecords';
import { ChannelLink } from '@/lib/links';
import { useI18n } from '@/providers/i18n-provider';
import type { VideoResult } from '@/types';

export function useEpisodePanel(videoId: string, series?: string, playlist?: string, source?: string, video?: VideoResult) {
  const { t } = useI18n();
  const details = useSeriesDetails(series);
  const playback = usePlaylistPlayback(series ? undefined : playlist);
  const list = series ? details.series : playback.list;
  const { error, retry } = series ? details : playback;
  const listContext = useMemo(() => (series ? { series } : playlist ? { playlist } : null), [series, playlist]);
  const index = list ? list.items.findIndex((item) => item.video.id === videoId) : -1;
  const contextError = error ?? (list && index < 0 ? 'series.invalidContext' : null);
  const nextEpisode = !contextError && index >= 0 ? list?.items[index + 1] : undefined;
  const section: SidePanelSection | null = listContext && {
    id: 'series',
    label: list?.title ?? t(series ? 'nav.series' : 'playlists.title'),
    icon: <ListVideo aria-hidden="true" className="size-5" />,
    shortcut: 's',
    badge: list && index >= 0 && (
      <span className="rounded-full bg-muted px-3 py-1 text-xs font-medium text-muted-foreground">
        {t('series.position', { position: index + 1, count: list.items.length })}
      </span>
    ),
    scroll: false,
    children: () => {
      if (list && (index >= 0 || !video)) {
        return <SeriesEpisodeList list={list} context={listContext} index={index} source={source} />;
      }
      if (error) {
        return <SeriesSyncStatus sync={null} error={error} onRetry={retry} />;
      }
      return (
        <div className="space-y-3 p-4 text-sm" aria-live="polite">
          {contextError ? (
            <>
              <p role="alert" className="text-destructive">
                {t(contextError)}
              </p>
              <div className="flex flex-wrap gap-3">
                <Button variant="outline" onClick={retry}>
                  {t('common.retry')}
                </Button>
                {series ? (
                  <Button asChild variant="outline">
                    <Link to="/series/$seriesId" params={{ seriesId: series }}>
                      {t('series.open')}
                    </Link>
                  </Button>
                ) : (
                  video && (
                    <Button asChild variant="outline">
                      <ChannelLink channel={{ id: video.channelId, platform: video.platform }} tab="playlists">
                        {t('playlists.open')}
                      </ChannelLink>
                    </Button>
                  )
                )}
              </div>
            </>
          ) : (
            <div className="space-y-3" aria-hidden="true">
              <Skeleton className="h-5 w-44" />
              <Skeleton className="h-4 w-2/3" />
            </div>
          )}
        </div>
      );
    },
  };
  return { section, listContext, list, nextEpisode };
}
