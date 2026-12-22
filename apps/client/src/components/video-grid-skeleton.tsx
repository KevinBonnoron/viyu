import { useLayoutEffect, useRef, useState } from 'react';
import { Skeleton } from '@/components/ui/skeleton';

export function VideoCardSkeleton({ saved = false }: { saved?: boolean }) {
  return (
    <div aria-hidden="true" className="min-w-0">
      <Skeleton className="aspect-video w-full rounded-xl" />
      <Skeleton className="mt-3 h-5 w-5/6" />
      <div className="relative mt-1.5 grid gap-1 pr-9">
        <Skeleton className="h-4 w-1/2" />
        <Skeleton className="h-4 w-2/3" />
        <Skeleton className="absolute bottom-0 right-0.5 size-7 rounded-md" />
      </div>
      {saved && <Skeleton className="mt-2 h-4 w-3/5" />}
    </div>
  );
}

export function VideoGridSkeleton({ fillViewport = true, saved = false }: { fillViewport?: boolean; saved?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const [count, setCount] = useState(1);
  useLayoutEffect(() => {
    const element = root.current;
    if (!element) {
      return;
    }
    const update = () => {
      const style = getComputedStyle(element);
      const columns = Math.max(1, style.gridTemplateColumns.split(' ').filter(Boolean).length);
      if (!fillViewport) {
        setCount(columns);
        return;
      }
      const height = element.firstElementChild?.getBoundingClientRect().height ?? 0;
      const gap = Number.parseFloat(style.rowGap) || 0;
      if (height <= 0) {
        return;
      }
      const available = window.innerHeight - Math.max(0, element.getBoundingClientRect().top);
      setCount(columns * Math.max(1, Math.ceil((available + gap) / (height + gap))));
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(element);
    window.addEventListener('resize', update);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', update);
    };
  }, [fillViewport]);
  return (
    <div ref={root} className={fillViewport ? 'media-grid' : 'media-grid mt-8'} aria-hidden="true">
      {Array.from({ length: count }, (_, position) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: Fixed placeholder slots have no item identity or state.
        <VideoCardSkeleton key={position} saved={saved} />
      ))}
    </div>
  );
}
