import { ListVideo } from 'lucide-react';
import { useThumbnail } from '@/features/video/hooks/use-thumbnail';

/** The cover of a series or a playlist: the first of its `candidates` that loads, else an icon. */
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
