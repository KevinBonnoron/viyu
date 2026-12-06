import { ArrowRight, CheckCircle2 } from 'lucide-react';
import { useId, useMemo, useRef, useState } from 'react';
import { ChannelAvatar } from '@/components/channel-avatar';
import { CollectionPicker } from '@/components/collection-picker';
import { PlatformBadge } from '@/components/platform-badge';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { useRowFiling } from '@/hooks/useFiling';
import { buildRows, triageIndex } from '@/lib/collection-rows';
import { platformName } from '@/lib/platforms';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';

/**
 * Sorts unclassified channels one at a time with the collection picker (keys 1 to 9 toggle collections). `queue` is the keys of
 * the rows to sort, taken when the dialog opens: filing a row neither removes it from the queue nor reshuffles it.
 */
export function TriageDialog({ queue, onClose }: { queue: readonly string[]; onClose: () => void }) {
  const { t, language } = useI18n();
  const titleId = useId();
  const { data } = useSubscriptions();
  const [index, setIndex] = useState(0);
  const rows = useMemo(() => buildRows(data, language), [data, language]);
  const byKey = useMemo(() => new Map(rows.map((row) => [row.key, row])), [rows]);
  const currentIndex = triageIndex(queue, index, byKey);
  const total = queue.length;
  const row = byKey.get(queue[currentIndex]);
  const filing = useRowFiling(row, { undo: false });
  // `autoFocus` cannot reach a button while the dialog is still closed: the dialog focuses Next itself once open.
  const nextButton = useRef<HTMLButtonElement>(null);
  const done = !row;
  const next = () => setIndex(currentIndex + 1);

  return (
    <Dialog aria-labelledby={titleId} busy={filing.pending} closeOnBackdrop initialFocus={nextButton} onClose={onClose} className="space-y-6 sm:max-w-lg">
      <div className="space-y-2">
        <div className="flex items-baseline justify-between gap-3">
          <h2 id={titleId} className="text-lg font-semibold">
            {t('collections.sortTitle')}
          </h2>
          {!done && (
            <span className="text-sm tabular-nums text-muted-foreground" aria-live="polite">
              {t('collections.sortProgress', { current: currentIndex + 1, total })}
            </span>
          )}
        </div>
        <div aria-hidden="true" className="h-1 overflow-hidden rounded-full bg-muted">
          <div
            className="h-full rounded-full bg-primary transition-[width] duration-200"
            style={{ width: `${total === 0 ? 100 : (currentIndex / total) * 100}%` }}
          />
        </div>
      </div>
      {done ? (
        <div className="flex flex-col items-center gap-3 py-6 text-center">
          <CheckCircle2 aria-hidden="true" className="size-12 text-primary" strokeWidth={1.5} />
          <p className="text-lg font-semibold">{t('collections.sortDone')}</p>
          <p className="max-w-xs text-sm text-muted-foreground">{t('collections.sortDoneDescription')}</p>
          <Button type="button" autoFocus disabled={filing.pending} onClick={onClose} className="mt-3">
            {t('collections.done')}
          </Button>
        </div>
      ) : (
        <>
          <div className="flex flex-col items-center gap-3 text-center">
            <ChannelAvatar src={row.thumbnail} className="size-24" />
            <div className="min-w-0 max-w-full space-y-1.5">
              <p className="truncate text-xl font-semibold">{row.name}</p>
              <p className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
                <span className="flex shrink-0 -space-x-1">
                  {[...new Set(row.channels.map((channel) => channel.platform))].map((platform) => (
                    <PlatformBadge key={platform} platform={platform} decorative className="size-5 rounded-full border-0 bg-card shadow-none" />
                  ))}
                </span>
                <span className="min-w-0 truncate">{[...new Set(row.channels.map((channel) => platformName(channel.platform)))].join(' · ')}</span>
              </p>
            </div>
          </div>
          <div className="flex justify-center">
            <CollectionPicker filing={filing} name={row.name} shortcuts centered />
          </div>
          <div className="flex items-center justify-between gap-3">
            <Button type="button" variant="ghost" disabled={filing.pending} onClick={next}>
              {t('collections.skip')}
            </Button>
            {/* Focused for every channel, so Enter moves on; the picker's buttons keep the focus off themselves when clicked. */}
            <Button ref={nextButton} key={row.key} type="button" autoFocus disabled={filing.pending} onClick={next}>
              {t('collections.next')}
              <ArrowRight aria-hidden="true" className="size-4" />
            </Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
