import { ChevronDown, FolderOpen } from 'lucide-react';
import { CollectionPicker } from '@/components/collection-picker';
import { Popover, usePopover } from '@/components/popover';
import { Button } from '@/components/ui/button';
import { useChannelFiling } from '@/hooks/useFiling';
import { useI18n } from '@/providers/i18n-provider';

/** Shows where a subscribed channel is filed and opens the picker; renders nothing while not subscribed. */
export function ChannelCollectionsButton({ channelId, className }: { channelId: string; className?: string }) {
  const { t } = useI18n();
  const filing = useChannelFiling(channelId);
  const popover = usePopover();
  if (!filing.row) {
    return null;
  }
  const names = filing.filedIn.flatMap((id) => filing.collections.find((collection) => collection.id === id)?.name ?? []);
  const where = names.length > 0 ? names.join(', ') : t('collections.unclassified');
  return (
    <>
      <Button
        ref={popover.trigger}
        type="button"
        variant="outline"
        aria-haspopup="dialog"
        aria-label={t('collections.buttonLabel', { where })}
        title={t('collections.buttonLabel', { where })}
        onClick={popover.open}
        className={className}
      >
        <FolderOpen aria-hidden="true" className="size-4 shrink-0" />
        <span className="shrink-0">{t('collections.button')}</span>
        <span className="min-w-0 max-w-40 truncate text-muted-foreground">{where}</span>
        <ChevronDown aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      </Button>
      <Popover state={popover} label={t('collections.pickerLabel', { name: filing.row.name })} className="space-y-3">
        <p className="text-sm font-medium">{t('collections.fileTitle', { name: filing.row.name })}</p>
        <CollectionPicker filing={filing} name={filing.row.name} />
      </Popover>
    </>
  );
}
