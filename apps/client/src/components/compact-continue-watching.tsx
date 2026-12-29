import { ChevronDown, ChevronRight, ChevronUp } from 'lucide-react';
import type { Ref } from 'react';
import { CoverImage } from '@/components/cover-image';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { VideoCardMenu } from '@/features/video/components/video-card-menu';
import { displayTitle, thumbnailCandidates } from '@/features/video/utils/video-presentation';
import type { Resumable } from '@/hooks/useContinueWatching';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useUserSettings } from '@/hooks/useUserSettings';
import { ChannelLink, VideoLink } from '@/lib/links';
import { cn } from '@/lib/utils';
import { playbackProgress } from '@/lib/video-status';
import { useI18n } from '@/providers/i18n-provider';

const ROWS = 'col-span-full grid grid-cols-subgrid gap-y-3';
const SWIPE =
  'col-span-full -m-1 flex snap-x snap-mandatory gap-4 overflow-x-auto overscroll-x-contain scroll-px-1 p-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden';
const CARD = 'relative grid min-w-0 grid-cols-[37%_minmax(0,1fr)] items-center gap-2.5 sm:grid-cols-[40%_minmax(0,1fr)] sm:gap-3';
const SLIDE = 'max-w-80 basis-[85%] shrink-0 snap-start';

export function CompactSkeleton({ ref, columns }: { ref: Ref<HTMLDivElement>; columns: number }) {
  return (
    <div ref={ref} aria-hidden="true" inert className="media-grid gap-y-3!">
      <Skeleton className="col-span-full h-7 w-48" />
      <div className={columns === 1 ? SWIPE : ROWS}>
        {Array.from({ length: Math.max(2, columns) }, (_, index) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: Fixed placeholder slots have no item identity or state.
          <div className={cn(CARD, columns === 1 && SLIDE)} key={index}>
            <Skeleton className="aspect-video w-full" />
            <div className="space-y-2">
              <Skeleton className="h-3 w-full" />
              <Skeleton className="h-3 w-4/5" />
              <Skeleton className="h-3 w-1/2" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export function CompactHeading({
  headingId,
  listId,
  folded,
  onFold,
  expanded,
  onExpand,
  count,
  columns,
}: {
  headingId: string;
  listId: string;
  folded: boolean;
  onFold: () => void;
  expanded: boolean;
  onExpand: () => void;
  count: number;
  columns: number;
}) {
  const { t } = useI18n();
  const FoldIcon = folded ? ChevronRight : ChevronDown;
  const ExpandIcon = expanded ? ChevronUp : ChevronRight;
  return (
    <div className="col-span-full flex items-center justify-between gap-2">
      <h2 id={headingId} className="text-base font-semibold tracking-tight max-[360px]:text-sm desktop:text-lg">
        <button
          type="button"
          className="flex items-center gap-1.5 rounded-lg text-left hover:text-primary"
          aria-expanded={!folded}
          aria-controls={listId}
          onClick={onFold}
        >
          {t('continue.title')}
          <FoldIcon aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        </button>
      </h2>
      {!folded && count > columns && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="-my-1 gap-0.5 text-primary has-[>svg]:px-0 sm:gap-1.5 sm:text-[13px]"
          aria-expanded={expanded}
          aria-controls={listId}
          onClick={onExpand}
        >
          {expanded ? t('continue.showLess') : t('continue.showAll', { count })}
          <ExpandIcon aria-hidden="true" className="max-[360px]:hidden" />
        </Button>
      )}
    </div>
  );
}

export function CompactCards({
  id,
  items,
  columns,
  expanded,
  folded,
}: {
  id: string;
  items: readonly Resumable[];
  columns: number;
  expanded: boolean;
  folded: boolean;
}) {
  const { t } = useI18n();
  const { settings } = useUserSettings();
  const touch = useMediaQuery('(pointer: coarse)');
  const overflow = !expanded && items.length > columns;
  const swipe = overflow && (touch || columns === 1);
  const visible = overflow && !swipe ? items.slice(0, columns) : items;
  const cardClass = cn(CARD, swipe && SLIDE);
  return (
    <ul id={id} hidden={folded} className={swipe ? SWIPE : ROWS}>
      {visible.map(({ row, video }) => {
        const title = displayTitle(video, settings?.use_original_titles ?? true);
        const progress = playbackProgress(row.position, video.duration);
        return (
          <li key={row.id} className={cardClass}>
            <div className="relative overflow-hidden rounded-lg">
              <CoverImage candidates={thumbnailCandidates(video)} />
              {progress !== undefined && (
                <div
                  role="progressbar"
                  aria-label={t('history.progress')}
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-valuenow={Math.round(progress * 100)}
                  className="absolute inset-x-0 bottom-0 h-[3px] bg-black/50"
                >
                  <div className="h-full bg-primary" style={{ width: `${progress * 100}%` }} />
                </div>
              )}
            </div>
            <div className="min-w-0">
              <h3 className="text-sm font-semibold leading-snug tracking-tight">
                <VideoLink video={video} title={title} className="block rounded-sm after:absolute after:inset-0 after:rounded-lg hover:text-primary">
                  <span className="line-clamp-2 break-words">{title}</span>
                </VideoLink>
              </h3>
              <div className="mt-1.5 flex h-4 items-center gap-1 text-xs text-muted-foreground sm:text-[13px]">
                {video.channelId && video.channelName ? (
                  <ChannelLink
                    channel={{ id: video.channelId, platform: video.platform, source: video.source }}
                    className="relative truncate rounded-sm hover:text-foreground"
                  >
                    {video.channelName}
                  </ChannelLink>
                ) : (
                  <span className="truncate">{video.channelName}</span>
                )}
                <div className="relative ml-auto shrink-0">
                  <VideoCardMenu video={{ video: video.id, title }} canMarkWatched canDismiss />
                </div>
              </div>
            </div>
          </li>
        );
      })}
    </ul>
  );
}
