import { useMemo } from 'react';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { NotifySelect } from '@/components/notify-select';
import { useNotify } from '@/hooks/useNotify';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import type { CollectionRecord } from '@/types';

export function CollectionNotify({ collection, className }: { collection: Pick<CollectionRecord, 'id' | 'name'>; className?: string }) {
  const { t } = useI18n();
  const { data } = useSubscriptions();
  const members = useMemo(() => data.filter((subscription) => subscription.collections?.includes(collection.id)), [data, collection.id]);
  const notify = useNotify(members, collection.name);
  return (
    <>
      <NotifySelect
        state={notify.state}
        label={t('notify.collectionLabel', { name: collection.name })}
        disabled={notify.pending}
        onChange={(mode) => void notify.change(mode)}
        className={className}
      />
      {notify.failed && <ErrorSnackbar message={t('notify.failed')} action={t('common.dismiss')} onAction={notify.dismissError} />}
    </>
  );
}
