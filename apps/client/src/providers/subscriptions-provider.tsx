import { eq, useLiveQuery } from '@tanstack/react-db';
import { createContext, type ReactNode, useContext, useEffect, useMemo, useRef } from 'react';
import { refetchSubscribedSeries } from '@/collections/subscribed-series.collection';
import { refetchSubscribedVideos } from '@/collections/subscribed-video.collection';
import { subscriptionCollection } from '@/collections/subscription.collection';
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
}

const SubscriptionsContext = createContext<SubscriptionsContextValue | null>(null);

/** The one subscriptions query of the app: every card, filter and page reads this instead of asking the collection again. */
export function SubscriptionsProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const { isEnabled } = useSources();
  const userId = user?.id;
  const query = useLiveQuery({
    query: (q) => (userId ? q.from({ subscriptions: subscriptionCollection }).where(({ subscriptions }) => eq(subscriptions.user, userId)) : undefined),
  });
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
    };
  }, [query.data, query.isReady, query.isError, userId, isEnabled]);
  // The subscriptions of the account (and the collections they are filed in) decide what the subscribed videos and series collections hold.
  const membership = useMemo(
    () =>
      (query.data ?? [])
        .map((subscription) => `${subscription.id}:${subscription.channel}:${[...(subscription.collections ?? [])].sort().join('+')}`)
        .sort()
        .join(','),
    [query.data],
  );
  const knownMembership = useRef<string | null>(null);
  useEffect(() => {
    if (!value.isReady) {
      return;
    }
    if (knownMembership.current === null || knownMembership.current === membership) {
      knownMembership.current = membership;
      return;
    }
    knownMembership.current = membership;
    // A change shows here optimistically before the server has it, and a burst of changes (filing many channels) is one reload.
    const timer = setTimeout(() => {
      void refetchSubscribedVideos();
      void refetchSubscribedSeries();
    }, 1000);
    return () => clearTimeout(timer);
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
