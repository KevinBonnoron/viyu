import { useState } from 'react';
import { subscriptionCollection } from '@/collections/subscription.collection';
import { api } from '@/lib/api';
import { useAuth } from '@/providers/auth-provider';
import { useOpenFiling } from '@/providers/filing-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useProfiles } from '@/providers/profiles-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import { useSnackbarAction } from '@/providers/undo-provider';
import type { CreatorRecord, SubscriptionRecord } from '@/types';

export function useChannelSubscription(channel: { id: string; platform: string; name: string; thumbnail?: string } | null) {
  const { t } = useI18n();
  const { user } = useAuth();
  const { activeProfile } = useProfiles();
  const { byChannel, isReady } = useSubscriptions();
  const offerAction = useSnackbarAction();
  const openFiling = useOpenFiling();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState(false);
  const existing = channel ? byChannel.get(channel.id) : undefined;
  const toggle = async () => {
    if (!user || !activeProfile || !channel?.id || !isReady || pending) {
      return;
    }
    const profileId = activeProfile.id;
    setPending(true);
    setError(false);
    try {
      if (existing) {
        await subscriptionCollection.delete(existing.id).isPersisted.promise;
      } else {
        // The server links the creator to a same-name channel on another platform on its own; the new row reaches the collection through realtime.
        await api.subscriptions.create(profileId, channel.id);
        offerAction(t('collections.subscribedTo', { name: channel.name }), t('collections.file'), () => openFiling(channel.id, profileId));
      }
    } catch {
      setError(true);
    } finally {
      setPending(false);
    }
  };
  return { subscribed: !!existing, pending, disabled: !user || !activeProfile || !channel?.id || !isReady || pending, error, toggle };
}

/** The group changes of the active profile; each resolves with the server's answer, or `undefined` when nothing ran or the request failed (`error` is then set). */
export interface GroupSubscriptions {
  /** Links subscriptions into one creator. `key` names the change while it runs (`pendingKey`). */
  group: (key: string, subscriptionIds: string[]) => Promise<SubscriptionRecord[] | undefined>;
  ungroup: (creator: string) => Promise<SubscriptionRecord[] | undefined>;
  rename: (creator: string, name: string) => Promise<CreatorRecord | undefined>;
  dismissError: () => void;
  pendingKey: string | undefined;
  error: boolean;
}

export function useGroupSubscriptions(): GroupSubscriptions {
  const { activeProfile } = useProfiles();
  const [pendingKey, setPendingKey] = useState<string>();
  const [error, setError] = useState(false);
  const run = async <T>(key: string, request: (profile: string) => Promise<T>): Promise<T | undefined> => {
    if (!activeProfile || pendingKey) {
      return undefined;
    }
    setPendingKey(key);
    setError(false);
    try {
      const result = await request(activeProfile.id);
      try {
        await subscriptionCollection.utils.refetch();
      } catch {
        // Realtime continues to update the collection when no query has started.
      }
      return result;
    } catch {
      setError(true);
      return undefined;
    } finally {
      setPendingKey(undefined);
    }
  };
  return {
    group: (key, subscriptionIds) => run(key, (profile) => api.subscriptions.group(profile, subscriptionIds)),
    ungroup: (creator) => run(creator, (profile) => api.subscriptions.ungroup(profile, creator)),
    rename: (creator, name) => run(creator, (profile) => api.subscriptions.renameGroup(profile, creator, name)),
    dismissError: () => setError(false),
    pendingKey,
    error,
  };
}
