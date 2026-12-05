import { Link } from '@tanstack/react-router';
import { ListVideo } from 'lucide-react';
import { useEffect } from 'react';
import type { ChronologicalOrder } from '@/components/chronological-order-select';
import { EmptyState } from '@/components/empty-state';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { VirtualGrid } from '@/components/virtual-grid';
import { useSubscribedSeries } from '@/hooks/useSeriesRecords';
import { ChannelLink } from '@/lib/links';
import { foldSearch } from '@/lib/text';
import { useI18n } from '@/providers/i18n-provider';
import type { ChannelResult } from '@/types';

export function SeriesPage({
  selectedChannels,
  onCountChange,
  query,
  order,
}: {
  selectedChannels?: ChannelResult[];
  onCountChange: (count: number | null) => void;
  query: string;
  order: ChronologicalOrder;
}) {
  const { t, language } = useI18n();
  const { series: stored, synchronizing, failed, retry } = useSubscribedSeries(true);
  const visibleSeries =
    stored
      ?.filter(
        (series) =>
          (!selectedChannels || selectedChannels.some((channel) => series.platform === channel.platform && series.channelRecordId === channel.id)) &&
          (!query || foldSearch(series.title).includes(query) || foldSearch(series.channelName).includes(query)),
      )
      .sort((a, b) => {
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
      }) ?? [];
  useEffect(() => {
    onCountChange(stored && !failed ? visibleSeries.length : null);
  }, [stored, failed, visibleSeries.length, onCountChange]);
  return (
    <div className="space-y-6">
      {failed && <ErrorSnackbar message={t('errors.requestFailed')} action={t('common.retry')} onAction={retry} />}
      {!stored && !failed && <SeriesGridSkeleton />}
      {visibleSeries.length > 0 && (
        <VirtualGrid
          items={visibleSeries}
          getKey={(series) => series.id}
          className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3"
          renderItem={(series) => {
            const published = Date.parse(series.latestPublishedAt);
            const publicationDate = Number.isFinite(published)
              ? new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' }).format(published)
              : null;
            return (
              <article className="overflow-hidden rounded-2xl border bg-card">
                <Link to="/series/$seriesId" params={{ seriesId: series.id }} className="group block focus-visible:outline-2 focus-visible:outline-ring">
                  <div className="flex aspect-video items-center justify-center bg-muted">
                    {series.thumbnail ? (
                      <img src={series.thumbnail} alt="" loading="lazy" className="size-full object-cover" />
                    ) : (
                      <ListVideo aria-hidden="true" className="size-12 text-muted-foreground" />
                    )}
                  </div>
                  <h2 className="px-4 pt-4 font-semibold group-hover:underline">{series.title}</h2>
                </Link>
                <div className="space-y-2 p-4 pt-2 text-sm text-muted-foreground">
                  <ChannelLink channel={{ id: series.channelRecordId, platform: series.platform }} className="hover:underline">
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

function SeriesGridSkeleton() {
  const { t } = useI18n();
  return (
    <div aria-busy="true" className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
      <span className="sr-only">{t('common.loading')}</span>
      {['first', 'second', 'third', 'fourth', 'fifth', 'sixth'].map((position) => (
        <div key={position} aria-hidden="true" className="overflow-hidden rounded-2xl border bg-card">
          <Skeleton className="aspect-video w-full rounded-none" />
          <div className="space-y-2 p-4">
            <Skeleton className="h-6 w-4/5" />
            <Skeleton className="h-5 w-1/2" />
            <Skeleton className="h-5 w-1/3" />
            <Skeleton className="h-5 w-2/3" />
          </div>
        </div>
      ))}
    </div>
  );
}
