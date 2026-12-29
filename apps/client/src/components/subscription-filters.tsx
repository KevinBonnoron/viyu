import { SlidersHorizontal, X } from 'lucide-react';
import { useId, useState } from 'react';
import { PlatformFilters } from '@/components/platform-filters';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import type { SubscriptionOrder } from '@/lib/subscription-filter';
import { useI18n } from '@/providers/i18n-provider';

export const subscriptionOrderLabel = { desc: 'common.newestFirst', asc: 'common.oldestFirst', popular: 'subscriptions.popular' } as const;

interface FilterProps {
  platforms: string[];
  platform?: string;
  order: SubscriptionOrder;
  series: boolean;
  onChange: (platform: string | undefined, order: SubscriptionOrder) => void;
}

export function SubscriptionFilters(props: FilterProps) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        type="button"
        variant="outline"
        aria-haspopup="dialog"
        aria-label={t('subscriptions.filters')}
        data-active={!!props.platform || props.order !== 'desc'}
        className="size-10 border-transparent bg-transparent p-0 shadow-none data-[active=true]:border-primary/40 data-[active=true]:bg-accent @3xl:h-9 @3xl:w-auto @3xl:border-border @3xl:bg-card @3xl:px-3 @3xl:text-[13px]"
        onClick={() => setOpen(true)}
      >
        <SlidersHorizontal aria-hidden="true" /> <span className="hidden @3xl:inline">{t('subscriptions.filters')}</span>
      </Button>
      {open && <FilterDialog {...props} onClose={() => setOpen(false)} />}
    </>
  );
}

function FilterDialog({ platforms, platform, order, series, onChange, onClose }: FilterProps & { onClose: () => void }) {
  const { t } = useI18n();
  const titleId = useId();
  const sortId = useId();
  const [draftPlatform, setPlatform] = useState(platform);
  const [draftOrder, setOrder] = useState(order);
  return (
    <Dialog aria-labelledby={titleId} onClose={onClose} closeOnBackdrop className="space-y-5">
      <div className="flex items-center justify-between">
        <h2 id={titleId} className="text-lg font-semibold">
          {t('subscriptions.filters')}
        </h2>
        <Button type="button" variant="ghost" size="icon" aria-label={t('common.close')} onClick={onClose}>
          <X aria-hidden="true" />
        </Button>
      </div>
      <PlatformFilters platforms={platforms} selected={draftPlatform} onChange={setPlatform} expanded />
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
            {!series && <SelectItem value="popular">{t('subscriptions.popular')}</SelectItem>}
            <SelectItem value="asc">{t('common.oldestFirst')}</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          type="button"
          variant="ghost"
          onClick={() => {
            setPlatform(undefined);
            setOrder('desc');
          }}
        >
          {t('subscriptions.reset')}
        </Button>
        <Button
          type="button"
          onClick={() => {
            onChange(draftPlatform, draftOrder);
            onClose();
          }}
        >
          {t('subscriptions.apply')}
        </Button>
      </div>
    </Dialog>
  );
}
