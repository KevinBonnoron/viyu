import { useEffect, useId, useState } from 'react';
import { Button } from '@/components/ui/button';
import type { Resumable } from '@/hooks/useContinueWatching';
import { useGridColumns } from '@/hooks/useGridColumns';
import { hintVideo } from '@/lib/prepare-video';
import { useI18n } from '@/providers/i18n-provider';
import { CompactCards, CompactHeading, CompactSkeleton } from './continue-watching-cards';

const PREPARED = 4;

export function ContinueWatchingSkeleton() {
  const { ref, columns = 1 } = useGridColumns();
  return <CompactSkeleton ref={ref} columns={columns} />;
}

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
  const [folded, setFolded] = useState(false);
  const headingId = useId();
  const listId = useId();
  const [expanded, setExpanded] = useState(false);
  const { ref, columns = items.length } = useGridColumns();
  useEffect(() => {
    for (let i = 0; i < PREPARED && i < items.length; i++) {
      hintVideo(items[i].video.id);
    }
  }, [items]);
  if (items.length === 0 && !isError) {
    return isPending ? <ContinueWatchingSkeleton /> : null;
  }
  return (
    <section ref={ref} aria-labelledby={headingId} className="resume-grid">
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
      {isError && (
        <div role="alert" className="col-span-full flex flex-wrap items-center gap-3">
          <p className="text-sm text-destructive">{t('continue.loadError')}</p>
          <Button variant="outline" size="sm" onClick={onRetry}>
            {t('common.retry')}
          </Button>
        </div>
      )}
      <CompactCards id={listId} items={items} columns={columns} expanded={expanded} folded={folded} />
    </section>
  );
}
