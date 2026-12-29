import { CheckCheck } from 'lucide-react';
import { createContext, type ReactNode, useCallback, useContext, useMemo, useRef, useState } from 'react';
import { ChannelAvatar } from '@/components/channel-avatar';
import { PlatformBadge } from '@/components/platform-badge';
import { Button } from '@/components/ui/button';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { api } from '@/lib/api';
import { ChannelLink } from '@/lib/links';
import { filterEnabledPlatforms } from '@/lib/source-activation';
import { cn } from '@/lib/utils';
import { useAuth } from '@/providers/auth-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useSources } from '@/providers/sources-provider';
import type { NewVideos, NewVideosResponse } from '@/types';

type NotificationsState = {
  /** The listed creators of enabled platforms; empty until the first answer. */
  items: NewVideos[];
  /** New videos across the listed creators: what the unread dot stands for. */
  total: number;
  loaded: boolean;
  failed: boolean;
  marking: boolean;
  markFailed: boolean;
  /** Asks the server again, as when the list is opened. */
  refresh: () => void;
  markSeen: () => Promise<void>;
  markCreatorSeen: (item: NewVideos) => void;
};

type CheckState = { news: NewVideosResponse | null; failed: boolean; marking: boolean; markFailed: boolean };

const emptyState: CheckState = { news: null, failed: false, marking: false, markFailed: false };

const NotificationsContext = createContext<NotificationsState | null>(null);

/** The account's new releases, checked once for the whole shell so the sidebar on desktop and the notifications page on mobile read the same answer. */
export function NotificationsProvider({ children }: { children: ReactNode }) {
  const userId = useAuth().user?.id;
  const { isEnabled } = useSources();
  const [state, setState] = useState<CheckState>(emptyState);
  const [revision, setRevision] = useState(0);
  const latest = useRef(state.news);
  latest.current = state.news;

  const update = useCallback((patch: Partial<CheckState>) => {
    setState((previous) => ({ ...previous, ...patch }));
  }, []);

  const refresh = useCallback(() => setRevision((value) => value + 1), []);

  // Read when the shell mounts and whenever the list is opened (`refresh`); the server stores new videos on its own.
  useAbortableEffect(
    (signal) => {
      if (!userId) {
        return;
      }
      void api.notifications
        .list({ signal })
        .then((news) => {
          if (!signal.aborted) {
            update({ news, failed: false });
          }
        })
        .catch(() => {
          if (!signal.aborted) {
            update({ failed: true });
          }
        });
    },
    [userId, revision, update],
  );

  // Marks what the panel lists as seen, up to the moment it was listed: a video released meanwhile stays new.
  const markSeen = useCallback(async () => {
    const shown = latest.current;
    if (!userId || !shown || shown.items.length === 0) {
      return;
    }
    update({ marking: true, markFailed: false });
    try {
      await api.notifications.markSeen(shown.asOf);
      setState((previous) => (previous.news?.asOf === shown.asOf ? { ...previous, news: { ...previous.news, items: [] } } : previous));
    } catch {
      update({ markFailed: true });
    } finally {
      update({ marking: false });
    }
  }, [userId, update]);

  // Opening one creator marks only that creator (its group, actually) as seen.
  const markCreatorSeen = useCallback(
    (item: NewVideos) => {
      const shown = latest.current;
      if (!userId || !shown) {
        return;
      }
      void api.notifications
        .markSeen(shown.asOf, { channel: item.channelRecordId })
        .then(() => {
          setState((previous) =>
            previous.news?.asOf === shown.asOf
              ? { ...previous, news: { ...previous.news, items: previous.news.items.filter((entry) => entry.channelRecordId !== item.channelRecordId) } }
              : previous,
          );
        })
        .catch(() => {
          // The entry stays listed; the next look retries it.
        });
    },
    [userId],
  );

  const items = useMemo(() => filterEnabledPlatforms(state.news?.items ?? [], (item) => item.platform, isEnabled), [state.news, isEnabled]);
  const total = items.reduce((sum, item) => sum + item.count, 0);
  const value = useMemo<NotificationsState>(
    () => ({
      items,
      total,
      loaded: state.news !== null,
      failed: state.failed,
      marking: state.marking,
      markFailed: state.markFailed,
      refresh,
      markSeen,
      markCreatorSeen,
    }),
    [items, total, state.news, state.failed, state.marking, state.markFailed, refresh, markSeen, markCreatorSeen],
  );
  return <NotificationsContext.Provider value={value}>{children}</NotificationsContext.Provider>;
}

export function useNotifications() {
  const context = useContext(NotificationsContext);
  if (!context) {
    throw new Error('useNotifications must be used within NotificationsProvider');
  }
  return context;
}

/** "Mark all as seen", with what went wrong last time it was pressed. */
export function MarkAllSeen() {
  const { t } = useI18n();
  const { total, marking, markFailed, markSeen } = useNotifications();
  return (
    <>
      <span aria-live="polite" className="min-w-0 text-xs text-destructive empty:hidden">
        {markFailed && t('notifications.markSeenFailed')}
      </span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        aria-label={t('notifications.markSeen')}
        title={t('notifications.markSeen')}
        className="shrink-0 rounded-full"
        disabled={total === 0 || marking}
        onClick={() => void markSeen()}
      >
        <CheckCheck aria-hidden="true" className="size-4" />
        <span className="@max-lg:hidden">{t('notifications.markSeen')}</span>
      </Button>
    </>
  );
}

/** The creators with new releases and, unless the page shows it elsewhere, "Mark all as seen". Nothing is marked by looking: entries stay until marked as seen. */
export function NotificationsList({ onNavigate, listClassName, footer = true }: { onNavigate?: () => void; listClassName?: string; footer?: boolean }) {
  const { t } = useI18n();
  const { items, loaded, failed, markCreatorSeen } = useNotifications();
  return (
    <>
      {/* biome-ignore lint/a11y/noNoninteractiveTabindex: Keyboard users need to scroll a long list. */}
      <div className={cn('max-h-[min(50vh,24rem)] overflow-y-auto p-2 text-sm', listClassName)} tabIndex={0}>
        {!loaded && !failed && <p className="px-2 py-3 text-muted-foreground">{t('common.loading')}</p>}
        {!loaded && failed && <p className="px-2 py-3 text-muted-foreground">{t('notifications.loadFailed')}</p>}
        {loaded && items.length === 0 && <p className="px-2 py-3 text-muted-foreground">{t('notifications.empty')}</p>}
        {items.length > 0 && (
          <ul>
            {items.map((item) => (
              <li key={`${item.platform}:${item.channelId}`}>
                <ChannelLink
                  channel={{ id: item.channelRecordId, platform: item.platform }}
                  onClick={() => {
                    markCreatorSeen(item);
                    onNavigate?.();
                  }}
                  className="flex items-center gap-3 rounded-md px-2 py-2 hover:bg-muted"
                >
                  <ChannelAvatar src={item.thumbnail} className="size-9 shrink-0" />
                  <span className="min-w-0 flex-1">
                    <span className="font-medium">{item.name}</span>{' '}
                    {t(item.count === 1 ? 'notifications.newVideo' : 'notifications.newVideos', { count: item.count })}
                  </span>
                  <PlatformBadge platform={item.platform} />
                </ChannelLink>
              </li>
            ))}
          </ul>
        )}
      </div>
      {footer && (
        <div className="flex items-center justify-between gap-3 border-t px-4 py-3">
          <MarkAllSeen />
        </div>
      )}
    </>
  );
}
