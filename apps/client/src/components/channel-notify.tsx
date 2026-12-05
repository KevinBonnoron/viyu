import { useMemo } from 'react';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { NotifySelect } from '@/components/notify-select';
import { useNotify } from '@/hooks/useNotify';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';

/** Which new releases of a subscribed channel notify the active profile; renders nothing while not subscribed. */
export function ChannelNotify({ channelId, name, className }: { channelId: string; name: string; className?: string }) {
  const { t } = useI18n();
  const { byChannel } = useSubscriptions();
  const subscription = byChannel.get(channelId);
  const subscriptions = useMemo(() => (subscription ? [subscription] : []), [subscription]);
  const notify = useNotify(subscriptions, name);
  if (!subscription) {
    return null;
  }
  return (
    <>
      <NotifySelect state={notify.state} label={t('notify.channelLabel', { name })} onChange={(mode) => void notify.change(mode)} className={className} />
      {notify.failed && <ErrorSnackbar message={t('notify.failed')} action={t('common.dismiss')} onAction={notify.dismissError} />}
    </>
  );
}
