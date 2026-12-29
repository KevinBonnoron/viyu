import { SlidersHorizontal, X } from 'lucide-react';
import { useId, useState } from 'react';
import { PlatformFilters } from '@/components/platform-filters';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import type { SubscriptionOrder } from '@/lib/subscription-filter';
import { useI18n } from '@/providers/i18n-provider';

export const orderLabel = { desc: 'common.newestFirst', asc: 'common.oldestFirst', popular: 'filters.popular' } as const;
export type ChronologicalOrder = 'asc' | 'desc';
export function FilterChip({ label, onClear }: { label: string; onClear: () => void }) {
  const { t } = useI18n();
  return (
    <Button
      type="button"
      variant="outline"
      className="h-8 rounded-full border-primary/40 text-xs text-primary"
      aria-label={t('filters.remove', { name: label })}
      onClick={onClear}
    >
      {label}
      <X aria-hidden="true" className="size-3" />
    </Button>
  );
}

interface FilterProps {
  platforms?: string[];
  platform?: string;
  order?: SubscriptionOrder;
  popular?: boolean;
  onChange: (platform: string | undefined, order: SubscriptionOrder) => void;
}

export function MediaFilters(props: FilterProps) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  if (!props.order && (props.platforms?.length ?? 0) < 2) {
    return null;
  }
  return (
    <>
      <Button
        type="button"
        variant="outline"
        aria-haspopup="dialog"
        aria-label={t('filters.title')}
        data-active={!!props.platform || (!!props.order && props.order !== 'desc')}
        className="size-10 border-transparent bg-transparent p-0 shadow-none data-[active=true]:border-primary/40 data-[active=true]:bg-accent @3xl:h-9 @3xl:w-auto @3xl:border-border @3xl:bg-card @3xl:px-3 @3xl:text-[13px]"
        onClick={() => setOpen(true)}
      >
        <SlidersHorizontal aria-hidden="true" /> <span className="hidden @3xl:inline">{t('filters.title')}</span>
      </Button>
      {open && <FilterDialog {...props} onClose={() => setOpen(false)} />}
    </>
  );
}

function FilterDialog({ platforms, platform, order, popular, onChange, onClose }: FilterProps & { onClose: () => void }) {
  const { t } = useI18n();
  const titleId = useId();
  const sortId = useId();
  const [draftPlatform, setPlatform] = useState(platform);
  const [draftOrder, setOrder] = useState(order ?? 'desc');
  return (
    <Dialog aria-labelledby={titleId} onClose={onClose} closeOnBackdrop className="space-y-5">
      <div className="flex items-center justify-between">
        <h2 id={titleId} className="text-lg font-semibold">
          {t('filters.title')}
        </h2>
        <Button type="button" variant="ghost" size="icon" aria-label={t('common.close')} onClick={onClose}>
          <X aria-hidden="true" />
        </Button>
      </div>
      {platforms && <PlatformFilters platforms={platforms} selected={draftPlatform} onChange={setPlatform} expanded />}
      {order && (
        <div className="space-y-2">
          <span id={sortId} className="text-sm font-medium">
            {t('common.sortOrder')}
          </span>
          <Select value={draftOrder} onValueChange={(value) => setOrder(value as SubscriptionOrder)}>
            <SelectTrigger aria-labelledby={sortId}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="desc">{t('common.newestFirst')}</SelectItem>
              {popular && <SelectItem value="popular">{t('filters.popular')}</SelectItem>}
              <SelectItem value="asc">{t('common.oldestFirst')}</SelectItem>
            </SelectContent>
          </Select>
        </div>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          type="button"
          variant="ghost"
          onClick={() => {
            setPlatform(undefined);
            setOrder('desc');
          }}
        >
          {t('filters.reset')}
        </Button>
        <Button
          type="button"
          onClick={() => {
            onChange(draftPlatform, draftOrder);
            onClose();
          }}
        >
          {t('filters.apply')}
        </Button>
      </div>
    </Dialog>
  );
}
