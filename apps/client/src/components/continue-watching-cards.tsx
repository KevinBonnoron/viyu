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

const ROWS = 'col-span-full grid grid-cols-subgrid gap-y-4';
const SWIPE =
  'col-span-full -m-1 flex snap-x snap-mandatory gap-4 overflow-x-auto overscroll-x-contain scroll-px-1 p-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden';
const CARD = 'min-w-0';
const SLIDE = 'max-w-56 basis-[60%] shrink-0 snap-start';

export function CompactSkeleton({ ref, columns }: { ref: Ref<HTMLDivElement>; columns: number }) {
  const touch = useMediaQuery('(pointer: coarse)');
  return (
    <div ref={ref} aria-hidden="true" inert className="resume-grid">
      <Skeleton className="col-span-full h-7 w-48" />
      <div className={touch ? SWIPE : ROWS}>
        {Array.from({ length: Math.max(2, columns) }, (_, index) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: Fixed placeholder slots have no item identity or state.
          <div className={cn(CARD, touch && SLIDE)} key={index}>
            <Skeleton className="aspect-video w-full" />
            <Skeleton className="mt-2 h-5 w-11/12" />
            <Skeleton className="my-1 h-4 w-1/2" />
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
    <div className="col-span-full flex items-center justify-between gap-1 min-[384px]:gap-2">
      <h2 id={headingId} className="text-[13px] font-semibold tracking-tight min-[384px]:text-base desktop:text-lg">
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
          className="-my-1 gap-0.5 text-primary sm:gap-1.5 sm:text-[13px]"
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
  const swipe = overflow && touch;
  const visible = overflow && !swipe ? items.slice(0, columns) : items;
  const cardClass = cn(CARD, swipe && SLIDE);
  return (
    <ul id={id} hidden={folded} className={swipe ? SWIPE : ROWS}>
      {visible.map(({ row, video }) => {
        const title = displayTitle(video, settings?.use_original_titles ?? true);
        const progress = playbackProgress(row.position, video.duration);
        return (
          <li key={row.id} className={cardClass}>
            <VideoLink video={video} className="group block rounded-lg" aria-label={title}>
              <div className="relative overflow-hidden rounded-lg">
                <CoverImage candidates={thumbnailCandidates(video)} />
                {progress !== undefined && (
                  <div
                    role="progressbar"
                    aria-label={t('history.progress')}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round(progress * 100)}
                    className="absolute inset-x-0 bottom-0 h-1 bg-black/60"
                  >
                    <div className="h-full bg-primary" style={{ width: `${progress * 100}%` }} />
                  </div>
                )}
              </div>
              <h3 data-overflow-title="" className="mt-2 truncate text-[13px] font-semibold leading-5 group-hover:text-primary">
                {title}
              </h3>
            </VideoLink>
            <div className="flex h-6 items-center gap-1 text-xs text-muted-foreground">
              {video.channelId && video.channelName ? (
                <ChannelLink
                  channel={{ id: video.channelId, platform: video.platform, source: video.source }}
                  className="truncate rounded-sm hover:text-foreground"
                >
                  {video.channelName}
                </ChannelLink>
              ) : (
                <span className="truncate">{video.channelName}</span>
              )}
              <div className="-mr-1 ml-auto shrink-0">
                <VideoCardMenu video={{ video: video.id, title }} canMarkWatched canDismiss />
              </div>
            </div>
          </li>
        );
      })}
    </ul>
  );
}
