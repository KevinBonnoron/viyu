import { createFileRoute } from '@tanstack/react-router';
import { useEffect } from 'react';
import { MarkAllSeen, NotificationsList, useNotifications } from '@/components/notifications';
import { PageTitle } from '@/components/page-title';
import { useI18n } from '@/providers/i18n-provider';

export const Route = createFileRoute('/_app/notifications')({
  validateSearch: (): Record<string, never> => ({}),
  component: NotificationsPage,
});

function NotificationsPage() {
  const { t } = useI18n();
  const { refresh } = useNotifications();
  // The shell checks on its own schedule: opening the page asks again so it never lists a stale answer.
  useEffect(refresh, [refresh]);
  return (
    <div className="space-y-6">
      <PageTitle actions={<MarkAllSeen />}>{t('notifications.title')}</PageTitle>
      <section aria-label={t('notifications.title')} className="mx-auto max-w-2xl overflow-hidden rounded-xl border bg-card text-card-foreground">
        <NotificationsList listClassName="max-h-none overflow-visible" footer={false} />
      </section>
    </div>
  );
}
