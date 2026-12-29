import { Link } from '@tanstack/react-router';
import { ListVideo } from 'lucide-react';
import { useEffect, useMemo } from 'react';
import type { ChronologicalOrder } from '@/components/chronological-order-select';
import { COVER_GRID, CoverGridSkeleton, CoverImage } from '@/components/cover-image';
import { EmptyState } from '@/components/empty-state';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { Button } from '@/components/ui/button';
import { VirtualGrid } from '@/components/virtual-grid';
import { thumbnailCandidates } from '@/features/video/utils/video-presentation';
import { useSubscribedSeries } from '@/hooks/useSeriesRecords';
import { ChannelLink } from '@/lib/links';
import { foldSearch } from '@/lib/text';
import { useI18n } from '@/providers/i18n-provider';
import type { ChannelResult } from '@/types';

export function SeriesPage({
  active,
  selectedChannels,
  onCountChange,
  query,
  order,
}: {
  active: boolean;
  selectedChannels?: ChannelResult[];
  onCountChange: (count: number | null) => void;
  query: string;
  order: ChronologicalOrder;
}) {
  const { t, language } = useI18n();
  const { series: stored, synchronizing, failed, retry } = useSubscribedSeries(true);
  const visibleSeries = useMemo(() => {
    const ids = selectedChannels && new Set(selectedChannels.map((channel) => channel.id));
    const matches = stored?.filter((series) => (!ids || ids.has(series.channelRecordId)) && (!query || foldSearch(series.title).includes(query))) ?? [];
    if (!active) {
      return matches;
    }
    return matches.sort((a, b) => {
      const aDate = Date.parse(a.latestPublishedAt);
      const bDate = Date.parse(b.latestPublishedAt);
      const aValid = Number.isFinite(aDate);
      const bValid = Number.isFinite(bDate);
      if (aValid !== bValid) {
        return aValid ? -1 : 1;
      }
      if (aValid && bValid && aDate !== bDate) {
        return order === 'asc' ? aDate - bDate : bDate - aDate;
      }
      return a.title.localeCompare(b.title, language, { sensitivity: 'base', numeric: true }) || a.id.localeCompare(b.id);
    });
  }, [stored, selectedChannels, query, order, language, active]);
  useEffect(() => {
    onCountChange(stored && !failed ? visibleSeries.length : null);
  }, [stored, failed, visibleSeries.length, onCountChange]);
  if (!active) {
    return null;
  }
  return (
    <div className="space-y-6">
      {failed && <ErrorSnackbar message={t('errors.requestFailed')} action={t('common.retry')} onAction={retry} />}
      {!stored && !failed && <CoverGridSkeleton kind="series" />}
      {stored && synchronizing && !failed && <output className="block text-sm text-muted-foreground">{t('series.pending')}</output>}
      {visibleSeries.length > 0 && (
        <VirtualGrid
          items={visibleSeries}
          getKey={(series) => series.id}
          className={COVER_GRID}
          renderItem={(series) => {
            const published = Date.parse(series.latestPublishedAt);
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
                  <ChannelLink channel={{ id: series.channelRecordId, platform: series.platform }} className="block w-fit hover:underline">
                    {series.channelName}
                  </ChannelLink>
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
      )}
      {stored && visibleSeries.length === 0 && query && <output className="block text-sm text-muted-foreground">{t('series.noSearchResults')}</output>}
      {selectedChannels && stored && visibleSeries.length === 0 && !query && <p className="text-sm text-muted-foreground">{t('series.noChannelSeries')}</p>}
      {stored?.length === 0 && !query && !selectedChannels && !synchronizing && !failed && (
        <EmptyState icon={ListVideo} title={t('series.emptyTitle')} description={t('series.emptyDescription')}>
          <Button asChild variant="outline">
            <Link to="/subscriptions" search={{ tab: 'videos' }}>
              {t('nav.subscriptions')}
            </Link>
          </Button>
          <Button asChild variant="outline">
            <Link to="/search">{t('nav.search')}</Link>
          </Button>
        </EmptyState>
      )}
    </div>
  );
}
