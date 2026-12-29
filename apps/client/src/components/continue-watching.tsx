import { useEffect, useId, useState } from 'react';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoCardSkeleton } from '@/components/video-grid-skeleton';
import { VideoCard } from '@/features/video/components/video-card';
import { VideoCardMenu } from '@/features/video/components/video-card-menu';
import type { Resumable } from '@/hooks/useContinueWatching';
import { useGridColumns } from '@/hooks/useGridColumns';
import { hintVideo } from '@/lib/prepare-video';
import { playbackProgress } from '@/lib/video-status';
import { useI18n } from '@/providers/i18n-provider';
import { CompactCards, CompactHeading, CompactSkeleton } from './compact-continue-watching';

/** A grid of which only the first row shows until it is expanded; a touchscreen swipes it sideways instead. */
const SHELF =
  'grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-x-5 gap-y-8 pointer-coarse:-mx-1 pointer-coarse:flex pointer-coarse:snap-x pointer-coarse:scroll-px-1 pointer-coarse:overflow-x-auto pointer-coarse:px-1 pointer-coarse:[scrollbar-width:none] pointer-coarse:[&::-webkit-scrollbar]:hidden';
const SHELF_ITEM = 'min-w-0 pointer-coarse:w-64 pointer-coarse:shrink-0 pointer-coarse:snap-start pointer-coarse:sm:w-72';
/** How many videos at the head of the shelf are prepared before one is opened: a phone has no pointer resting on them. */
const PREPARED = 4;

export function ContinueWatchingSkeleton({ compact = false }: { compact?: boolean }) {
  const { ref, columns = 8 } = useGridColumns();
  if (compact) {
    return <CompactSkeleton ref={ref} columns={columns} />;
  }
  return (
    <div aria-hidden="true" inert className="space-y-3 pb-4">
      <Skeleton className="h-6 w-44" />
      <div ref={ref} className={SHELF}>
        {Array.from({ length: columns }, (_, position) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: Fixed placeholder slots have no item identity or state.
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
  compact = false,
}: {
  items: readonly Resumable[];
  isPending: boolean;
  isError: boolean;
  onRetry: () => void;
  compact?: boolean;
}) {
  const { t } = useI18n();
  const [folded, setFolded] = useState(false);
  const headingId = useId();
  const listId = useId();
  const [expanded, setExpanded] = useState(false);
  const { ref, columns = items.length } = useGridColumns();
  useEffect(() => {
    for (const { video } of items.slice(0, PREPARED)) {
      hintVideo(video.id);
    }
  }, [items]);
  if (items.length === 0 && !isError) {
    return isPending ? <ContinueWatchingSkeleton compact={compact} /> : null;
  }
  return (
    <section ref={compact ? ref : undefined} aria-labelledby={headingId} className={compact ? 'media-grid gap-y-3!' : 'space-y-3 pb-4'}>
      {compact ? (
        <CompactHeading
          headingId={headingId}
          listId={listId}
          folded={folded}
          onFold={() => setFolded((value) => !value)}
          expanded={expanded}
          onExpand={() => setExpanded((value) => !value)}
          count={items.length}
          columns={columns}
        />
      ) : (
        <div className="flex items-center justify-between gap-3">
          <h2 id={headingId} className="text-base font-semibold">
            {t('continue.title')}
          </h2>
          {items.length > columns && (
            <Button
              variant="ghost"
              size="sm"
              aria-expanded={expanded}
              aria-controls={listId}
              onClick={() => setExpanded((value) => !value)}
              className="-my-1 text-muted-foreground"
            >
              {expanded ? t('continue.showLess') : t('continue.showAll', { count: items.length })}
            </Button>
          )}
        </div>
      )}
      {isError && (
        <div role="alert" className="col-span-full flex flex-wrap items-center gap-3">
          <p className="text-sm text-destructive">{t('continue.loadError')}</p>
          <Button variant="outline" size="sm" onClick={onRetry}>
            {t('common.retry')}
          </Button>
        </div>
      )}
      {compact ? (
        <CompactCards id={listId} items={items} columns={columns} expanded={expanded} folded={folded} />
      ) : (
        <ul ref={ref} id={listId} className={SHELF}>
          {(expanded || columns >= items.length ? items : items.slice(0, columns)).map(({ row, video }) => (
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
      )}
    </section>
  );
}
