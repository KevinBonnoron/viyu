import { eq, useLiveQuery } from '@tanstack/react-db';
import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { refetchSubscribedSeries } from '@/collections/subscribed-series.collection';
import { refetchSubscribedVideos } from '@/collections/subscribed-video.collection';
import { subscriptionCollection } from '@/collections/subscription.collection';
import { refetchMembershipWatchHistory } from '@/collections/watch-history.collection';
import { membershipWritesPending, onMembershipWritten } from '@/lib/membership-writes';
import { filterEnabledPlatforms } from '@/lib/source-activation';
import type { ChannelRecord, SubscriptionRecord } from '@/types';
import { useAuth } from './auth-provider';
import { useSources } from './sources-provider';

/** A subscription with the channel record it carries (`expand.channel`). */
export type SubscriptionItem = SubscriptionRecord & { channelInfo?: ChannelRecord };

interface SubscriptionsContextValue {
  /** The account's subscriptions, those of a disabled platform left out. */
  data: SubscriptionItem[];
  /** The subscription to a channel record by the channel's id: one lookup for any number of cards. */
  byChannel: ReadonlyMap<string, SubscriptionItem>;
  /** Whether subscriptions of a disabled platform are left out of `data`: the timeline of the account's subscriptions then has to be narrowed to `data`'s channels. */
  hasHidden: boolean;
  isReady: boolean;
  isError: boolean;
  retry: () => void;
}

const SubscriptionsContext = createContext<SubscriptionsContextValue | null>(null);

/** The one subscriptions query of the app: every card, filter and page reads this instead of asking the collection again. */
export function SubscriptionsProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const { isEnabled } = useSources();
  const userId = user?.id;
  const [attempt, setAttempt] = useState(0);
  const query = useLiveQuery({
    query: (q) => (userId ? q.from({ subscriptions: subscriptionCollection }).where(({ subscriptions }) => eq(subscriptions.user, userId)) : undefined),
    queryKey: ['subscriptions', userId, attempt],
  });
  const retry = useCallback(() => setAttempt((value) => value + 1), []);
  const value = useMemo<SubscriptionsContextValue>(() => {
    // Subscriptions of a disabled platform stay stored but are not shown; a channel not loaded is kept (nothing is hidden on doubt).
    const stored = (query.data ?? []).map((subscription): SubscriptionItem => ({ ...subscription, channelInfo: subscription.expand?.channel }));
    const data = filterEnabledPlatforms(stored, (subscription) => subscription.channelInfo?.platform, isEnabled);
    return {
      data,
      byChannel: new Map(data.map((subscription) => [subscription.channel, subscription])),
      hasHidden: data.length < stored.length,
      isReady: !!userId && query.isReady,
      isError: query.isError,
      retry,
    };
  }, [query.data, query.isReady, query.isError, userId, isEnabled, retry]);
  // The subscriptions of the account (and the collections they are filed in) decide what the subscribed videos, series and history collections hold.
  const membership = useMemo(
    () =>
      (query.data ?? [])
        .map((subscription) => `${subscription.id}:${subscription.channel}:${[...(subscription.collections ?? [])].sort().join('+')}`)
        .sort()
        .join(','),
    [query.data],
  );
  const scheduleReload = useRef<() => void>(() => {});
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    // A burst of changes (filing many channels) is one reload. A change written here shows before the server has it:
    // the reload waits for it to persist (`onMembershipWritten` schedules it again then).
    const schedule = () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        if (!membershipWritesPending()) {
          void refetchSubscribedVideos();
          void refetchSubscribedSeries();
          void refetchMembershipWatchHistory();
        }
      }, 1000);
    };
    scheduleReload.current = schedule;
    const stop = onMembershipWritten(schedule);
    return () => {
      stop();
      clearTimeout(timer);
    };
  }, []);
  const knownMembership = useRef<string | null>(null);
  useEffect(() => {
    if (!value.isReady) {
      return;
    }
    if (knownMembership.current !== null && knownMembership.current !== membership) {
      scheduleReload.current();
    }
    knownMembership.current = membership;
  }, [value.isReady, membership]);
  return <SubscriptionsContext.Provider value={value}>{children}</SubscriptionsContext.Provider>;
}

export function useSubscriptions(): SubscriptionsContextValue {
  const context = useContext(SubscriptionsContext);
  if (!context) {
    throw new Error('useSubscriptions must be used within SubscriptionsProvider');
  }
  return context;
}
