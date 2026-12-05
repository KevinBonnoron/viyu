import { useId } from 'react';
import { ChannelAvatar } from '@/components/channel-avatar';
import { CollectionPicker } from '@/components/collection-picker';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { useChannelFiling } from '@/hooks/useFiling';
import { useI18n } from '@/providers/i18n-provider';

export function ChannelFilingDialog({ channelId, onClose }: { channelId: string; onClose: () => void }) {
  const { t } = useI18n();
  const titleId = useId();
  const filing = useChannelFiling(channelId, { undo: false });
  const row = filing.row;
  return (
    <Dialog aria-labelledby={titleId} closeOnBackdrop onClose={onClose} className="space-y-5">
      <div className="flex items-center gap-4">
        <ChannelAvatar src={row?.thumbnail} className="size-14 shrink-0" />
        <div className="min-w-0 space-y-1">
          <h2 id={titleId} className="truncate text-lg font-semibold">
            {t('collections.fileTitle', { name: row?.name ?? '' })}
          </h2>
          <p className="text-sm text-muted-foreground">{t('collections.fileDescription')}</p>
        </div>
      </div>
      <CollectionPicker filing={filing} name={row?.name ?? ''} />
      <div className="flex justify-end">
        <Button type="button" onClick={onClose}>
          {t('collections.done')}
        </Button>
      </div>
    </Dialog>
  );
}
