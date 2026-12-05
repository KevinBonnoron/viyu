import { Bell } from 'lucide-react';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { NOTIFY_MODES, type NotifyState } from '@/lib/notify';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';
import type { SubscriptionNotify } from '@/types';

/** Which of the new releases of some subscriptions notify; subscriptions that disagree show as mixed until one mode is chosen for all of them. */
export function NotifySelect({
  state,
  label,
  disabled,
  onChange,
  className,
}: {
  state: NotifyState;
  label: string;
  disabled?: boolean;
  onChange: (notify: SubscriptionNotify) => void;
  className?: string;
}) {
  const { t } = useI18n();
  return (
    <Select
      value={state === undefined || state === 'mixed' ? '' : state}
      disabled={disabled || state === undefined}
      onValueChange={(next) => {
        const mode = NOTIFY_MODES.find((value) => value === next);
        if (mode) {
          onChange(mode);
        }
      }}
    >
      <SelectTrigger aria-label={label} title={label} className={cn('w-auto min-w-40 shrink-0', className)}>
        <Bell aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        <SelectValue placeholder={t('notify.mixed')} />
      </SelectTrigger>
      <SelectContent className="min-w-48">
        {NOTIFY_MODES.map((mode) => (
          <SelectItem key={mode} value={mode}>
            {t(`notify.${mode}`)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
