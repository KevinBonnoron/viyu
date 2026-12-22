import { ListVideo } from 'lucide-react';
import { Skeleton } from '@/components/ui/skeleton';
import { useThumbnail } from '@/features/video/hooks/use-thumbnail';
import { useI18n } from '@/providers/i18n-provider';

export const COVER_GRID = 'grid gap-5 sm:grid-cols-2 xl:grid-cols-3';

export function CoverGridSkeleton({ kind }: { kind: 'series' | 'channelSeries' | 'playlists' }) {
  const { t } = useI18n();
  return (
    <div aria-busy="true" className={COVER_GRID}>
      <span className="sr-only">{t('common.loading')}</span>
      {['first', 'second', 'third', 'fourth', 'fifth', 'sixth'].map((position) => (
        <div key={position} aria-hidden="true" className="overflow-hidden rounded-2xl border bg-card">
          <Skeleton className="aspect-video w-full rounded-none" />
          <div className="space-y-2 p-4">
            <Skeleton className="h-lh w-4/5" />
            {kind === 'series' && <Skeleton className="h-5 w-1/2" />}
            <Skeleton className="h-5 w-1/3" />
            {kind !== 'playlists' && <Skeleton className="h-5 w-2/3" />}
          </div>
        </div>
      ))}
    </div>
  );
}

export function CoverImage({ candidates }: { candidates: string[] }) {
  const cover = useThumbnail(candidates);
  return (
    <div className="flex aspect-video items-center justify-center bg-muted">
      {cover.src ? (
        <img src={cover.src} alt="" loading="lazy" className="size-full object-cover" onError={cover.onError} />
      ) : (
        <ListVideo aria-hidden="true" className="size-12 text-muted-foreground" />
      )}
    </div>
  );
}
