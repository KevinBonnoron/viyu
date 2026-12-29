import { UNCLASSIFIED_SCOPE } from '@/lib/collection-scope';
import { pb } from '@/lib/pocketbase';
import type { SubscriptionsSearch } from '@/lib/route-search';

export type SubscriptionOrder = 'desc' | NonNullable<SubscriptionsSearch['order']>;

export function subscriptionFilter(userId: string, collectionId?: string): string {
  const subscribed = pb.filter('channel.subscriptions_via_channel.user ?= {:user}', { user: userId });
  if (collectionId === UNCLASSIFIED_SCOPE) {
    return `${subscribed} && channel.subscriptions_via_channel.collections:length ?= 0`;
  }
  return collectionId
    ? `${subscribed} && ${pb.filter('channel.subscriptions_via_channel.collections ?~ {:collection}', { collection: collectionId })}`
    : subscribed;
}
