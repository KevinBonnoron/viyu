import { Link, useRouterState } from '@tanstack/react-router';
import { BarChart3, Bell, Command, Heart, LogOut, Server, Settings, Settings2 } from 'lucide-react';
import { type ReactNode, useState } from 'react';
import { AccountAvatar, accountDisplayName } from '@/components/account-avatar';
import { AccountSwitcher } from '@/components/account-switcher';
import { useNotifications } from '@/components/notifications';
import { useThemeToggle } from '@/components/theme-toggle';
import { Dialog } from '@/components/ui/dialog';
import { changeServer, isStandaloneClient } from '@/lib/server';
import { cn } from '@/lib/utils';
import { useAuth } from '@/providers/auth-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import { navigation } from './sidebar';

const primaryItems = [navigation[0].items[0], navigation[0].items[1], navigation[1].items[0], navigation[1].items[1]];

/** The pages the account tab stands for: everything the sheet links to. */
const accountPaths = ['/likes', '/stats', '/sources', '/settings', '/admin', '/notifications'];

const tabClass =
  'relative flex min-h-16 min-w-0 flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-medium max-[389px]:text-[10px] max-[389px]:tracking-tight max-[339px]:tracking-tighter';
const tabLabelClass = 'block w-full truncate text-center';
const rowClass = 'flex min-h-10 w-full items-center gap-3 rounded-lg px-2 text-left text-sm transition-colors hover:bg-muted';
const rowIconClass = 'size-4 shrink-0 text-muted-foreground';

function SheetDivider() {
  return <hr className="my-1.5" />;
}

export function MobileNavigation({ onOpenCommands }: { onOpenCommands: () => void }) {
  const { t } = useI18n();
  const currentPath = useRouterState({ select: (state) => state.location.pathname });
  const { user, logout, isAdmin } = useAuth();
  const { data: subscriptions = [], isReady: subscriptionsReady } = useSubscriptions();
  const [open, setOpen] = useState(false);
  const [serverError, setServerError] = useState(false);
  const notifications = useNotifications();
  const theme = useThemeToggle();
  const accountActive = accountPaths.some((path) => currentPath.startsWith(path));

  const close = () => setOpen(false);
  const sheetLink = (to: '/likes' | '/stats' | '/sources' | '/settings', icon: ReactNode, label: string) => (
    <Link to={to} onClick={close} className={rowClass}>
      {icon}
      {label}
    </Link>
  );
  return (
    <>
      <nav
        aria-label={t('ui.shell.navigation')}
        className="fixed inset-x-0 bottom-0 z-40 border-t border-sidebar-border bg-sidebar pb-[env(safe-area-inset-bottom)] desktop:hidden"
      >
        <div className="mx-auto grid max-w-lg grid-cols-5">
          {primaryItems.map(({ label, icon: Icon, to }) => {
            const active = to === '/' ? currentPath === '/' : currentPath.startsWith(to) || (to === '/subscriptions' && currentPath.startsWith('/series'));
            return (
              <Link
                key={to}
                to={to}
                title={t(label)}
                aria-label={t(label)}
                aria-current={active ? 'page' : undefined}
                className={cn(tabClass, active ? 'text-primary' : 'text-muted-foreground')}
              >
                <Icon aria-hidden="true" className="size-5" strokeWidth={active ? 2.2 : 1.8} />
                <span className={tabLabelClass}>{t(label)}</span>
                {to === '/subscriptions' && subscriptionsReady && subscriptions.length > 0 && (
                  <span className="absolute left-[calc(50%+0.375rem)] top-1 rounded-full bg-primary px-1 text-[9px] leading-4 text-primary-foreground">
                    {subscriptions.length}
                  </span>
                )}
              </Link>
            );
          })}
          {user && (
            <button
              type="button"
              aria-label={
                notifications.total > 0
                  ? `${accountDisplayName(user)} · ${t('notifications.unread', { count: notifications.total })}`
                  : accountDisplayName(user)
              }
              aria-expanded={open}
              aria-controls="mobile-account-dialog"
              onClick={() => {
                notifications.refresh();
                setOpen(true);
              }}
              className={cn(tabClass, accountActive ? 'text-primary' : 'text-muted-foreground')}
            >
              <span className="relative">
                <AccountAvatar user={user} className={cn('size-5 text-[10px]', accountActive && 'ring-2 ring-primary')} />
                {notifications.total > 0 && (
                  <span aria-hidden="true" className="absolute -right-1 -top-1 size-2.5 rounded-full bg-primary ring-2 ring-sidebar" />
                )}
              </span>
              <span className={tabLabelClass}>{accountDisplayName(user)}</span>
            </button>
          )}
        </div>
      </nav>
      {user && (
        <Dialog
          open={open}
          id="mobile-account-dialog"
          aria-label={t('ui.shell.account')}
          onClose={close}
          closeOnBackdrop
          className="m-0 mt-auto max-h-[90dvh] w-full max-w-none overflow-y-auto rounded-b-none rounded-t-2xl border-x-0 border-b-0 bg-popover p-0 text-popover-foreground shadow-2xl backdrop:backdrop-blur-none sm:p-0"
        >
          <div className="mx-auto max-w-lg px-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] pt-3">
            <div aria-current="true" className="flex items-center gap-3 px-2 py-1">
              <AccountAvatar user={user} className="size-10 text-base" />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium">{accountDisplayName(user)}</span>
                {String(user.name ?? '').trim() && <span className="block truncate text-xs text-muted-foreground">{String(user.email ?? '')}</span>}
              </span>
            </div>
            <AccountSwitcher current={user} onClose={close} compact />
            <SheetDivider />
            <Link to="/notifications" onClick={close} className={rowClass}>
              <Bell aria-hidden="true" className={rowIconClass} />
              <span className="min-w-0 flex-1 truncate">{t('notifications.title')}</span>
              {notifications.total > 0 && (
                <span
                  role="img"
                  aria-label={t('notifications.unread', { count: notifications.total })}
                  className="rounded-full bg-primary px-1.5 text-[11px] font-medium leading-5 text-primary-foreground"
                >
                  {notifications.total > 99 ? '99+' : notifications.total}
                </span>
              )}
            </Link>
            {sheetLink('/likes', <Heart aria-hidden="true" className={rowIconClass} />, t('nav.likes'))}
            {sheetLink('/stats', <BarChart3 aria-hidden="true" className={rowIconClass} />, t('nav.stats'))}
            {sheetLink('/sources', <Settings aria-hidden="true" className={rowIconClass} />, t('nav.sources'))}
            {sheetLink('/settings', <Settings2 aria-hidden="true" className={rowIconClass} />, t('nav.settings'))}
            {isAdmin && (
              <Link to="/admin" search={{ tab: 'settings' }} onClick={close} className={rowClass}>
                <Settings2 aria-hidden="true" className={rowIconClass} />
                {t('admin.settings')}
              </Link>
            )}
            <SheetDivider />
            <button
              type="button"
              onClick={() => {
                close();
                onOpenCommands();
              }}
              className={rowClass}
            >
              <Command aria-hidden="true" className={rowIconClass} />
              {t('commands.title')}
            </button>
            <button type="button" aria-pressed={theme.dark} onClick={theme.toggle} className={rowClass}>
              <theme.Icon aria-hidden="true" className={rowIconClass} />
              <span className="min-w-0 truncate">{theme.label}</span>
            </button>
            {isStandaloneClient && (
              <button
                type="button"
                onClick={() => {
                  setServerError(false);
                  void changeServer().catch(() => setServerError(true));
                }}
                className={rowClass}
              >
                <Server aria-hidden="true" className={rowIconClass} />
                {t('server.change')}
              </button>
            )}
            {serverError && (
              <p role="alert" className="px-2 py-1 text-xs text-destructive">
                {t('server.errors.storage')}
              </p>
            )}
            <SheetDivider />
            <button
              type="button"
              onClick={() => {
                close();
                logout();
              }}
              className={cn(rowClass, 'text-destructive')}
            >
              <LogOut aria-hidden="true" className="size-4 shrink-0" />
              {t('nav.logout')}
            </button>
          </div>
        </Dialog>
      )}
    </>
  );
}
