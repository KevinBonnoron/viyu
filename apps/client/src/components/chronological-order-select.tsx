import { ArrowDownWideNarrow, ArrowUpNarrowWide } from 'lucide-react';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useI18n } from '@/providers/i18n-provider';

export type ChronologicalOrder = 'desc' | 'asc';

export function ChronologicalOrderSelect({ value, onChange }: { value: ChronologicalOrder; onChange: (order: ChronologicalOrder) => void }) {
  const { t } = useI18n();
  const OrderIcon = value === 'asc' ? ArrowUpNarrowWide : ArrowDownWideNarrow;
  return (
    <Select
      value={value}
      onValueChange={(next) => {
        if (next === 'desc' || next === 'asc') {
          onChange(next);
        }
      }}
    >
      <SelectTrigger
        aria-label={t('common.sortOrder')}
        className="size-10 shrink-0 justify-center px-0 desktop:w-40 desktop:justify-between desktop:px-3 [&>span]:sr-only desktop:[&>span]:not-sr-only [&>svg:last-child]:hidden desktop:[&>svg:last-child]:block"
      >
        <OrderIcon aria-hidden="true" className="size-4 desktop:hidden" />
        <SelectValue />
      </SelectTrigger>
      <SelectContent align="end" className="w-44 desktop:w-(--radix-select-trigger-width)">
        <SelectItem value="desc">{t('common.newestFirst')}</SelectItem>
        <SelectItem value="asc">{t('common.oldestFirst')}</SelectItem>
      </SelectContent>
    </Select>
  );
}
