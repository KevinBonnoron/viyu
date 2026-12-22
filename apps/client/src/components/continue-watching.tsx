import { useId } from 'react';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoCardSkeleton } from '@/components/video-grid-skeleton';
import { VideoCard } from '@/features/video/components/video-card';
import { VideoCardMenu } from '@/features/video/components/video-card-menu';
import type { Resumable } from '@/hooks/useContinueWatching';
import { playbackProgress } from '@/lib/video-status';
import { useI18n } from '@/providers/i18n-provider';

const SHELF = '-mx-1 flex snap-x scroll-px-1 gap-5 overflow-x-auto px-1 pb-2';
const SHELF_ITEM = 'w-64 shrink-0 snap-start sm:w-72';

export function ContinueWatchingSkeleton() {
  return (
    <div aria-hidden="true" inert className="space-y-3">
      <Skeleton className="h-6 w-44" />
      <div className={SHELF}>
        {['first', 'second', 'third', 'fourth', 'fifth', 'sixth', 'seventh', 'eighth'].map((position) => (
          <div key={position} className={SHELF_ITEM}>
            <VideoCardSkeleton />
          </div>
        ))}
      </div>
    </div>
  );
}

/** The unfinished videos and their independent page-load retry, shared by Feed and Subscriptions. */
export function ContinueWatching({
  items,
  isPending,
  isError,
  onRetry,
}: {
  items: readonly Resumable[];
  isPending: boolean;
  isError: boolean;
  onRetry: () => void;
}) {
  const { t } = useI18n();
  const headingId = useId();
  if (items.length === 0 && !isError) {
    return isPending ? <ContinueWatchingSkeleton /> : null;
  }
  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h2 id={headingId} className="text-base font-semibold">
        {t('continue.title')}
      </h2>
      {isError && (
        <div role="alert" className="flex flex-wrap items-center gap-3">
          <p className="text-sm text-destructive">{t('continue.loadError')}</p>
          <Button variant="outline" size="sm" onClick={onRetry}>
            {t('common.retry')}
          </Button>
        </div>
      )}
      <ul className={SHELF}>
        {items.map(({ row, video }) => (
          <li key={row.id} className={SHELF_ITEM}>
            <VideoCard
              video={video}
              watched={false}
              enrichMetadata={false}
              progress={playbackProgress(row.position, video.duration)}
              actions={<VideoCardMenu video={{ video: video.id, title: video.title }} canMarkWatched canDismiss />}
            />
          </li>
        ))}
      </ul>
    </section>
  );
}
