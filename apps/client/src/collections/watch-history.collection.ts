import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { TRANSLATION_LANGUAGE } from '@/features/video/utils/titles';
import { pb } from '@/lib/pocketbase';
import { retainSubsets, shareSubsets } from '@/lib/shared-subsets';
import type { WatchHistoryRecord } from '@/types';

// A history row carries its video and the video's channel, which is what the history page renders from.
function historyOptions(filter?: string) {
  return pocketbaseCollectionOptions({
    recordService: pb.collection<WatchHistoryRecord>('watch_history'),
    syncMode: 'on-demand',
    options: { expand: 'video,video.channel', ...(filter ? { filter } : {}) },
  });
}

function createHistoryCollection(filter?: string) {
  return createCollection(retainSubsets(historyOptions(filter)));
}

export const watchHistoryCollection = createHistoryCollection();

export type WatchHistoryCollection = typeof watchHistoryCollection;

export type WatchHistoryScope = { kind: 'channels'; ids: readonly string[] } | { kind: 'collection'; id: string } | { kind: 'subscribed' };

const scopes = new Map<string, WatchHistoryCollection>();
const byMembership = new Set<WatchHistoryCollection>();

/** PocketBase rejects a filter over 3500 bytes, and each channel of a `channels` scope adds about 37 to it. */
export const MAX_SCOPED_CHANNELS = 50;

function scopeFilter(userId: string, scope: WatchHistoryScope): string {
  switch (scope.kind) {
    case 'channels':
      return `(${scope.ids.map((id) => pb.filter('video.channel = {:channel}', { channel: id })).join(' || ')})`;
    case 'collection':
      return pb.filter('video.channel.subscriptions_via_channel.collections ?~ {:collection}', { collection: scope.id });
    case 'subscribed':
      return pb.filter('video.channel.subscriptions_via_channel.user ?= {:user}', { user: userId });
  }
}

export function watchHistoryScopeKey(userId: string, scope: WatchHistoryScope): string {
  return `${userId}|${scope.kind}|${scope.kind === 'channels' ? scope.ids.join(',') : scope.kind === 'collection' ? scope.id : ''}`;
}

/**
 * The history of `userId` restricted to the videos of `scope`, filtered by PocketBase (so a page of the list holds only rows
 * of the scope, and the filter also reaches the realtime subscription). One collection per user and scope, created once.
 * `channels` needs at least one id and at most `MAX_SCOPED_CHANNELS`.
 */
export function scopedWatchHistoryCollection(userId: string, scope: WatchHistoryScope): WatchHistoryCollection {
  const key = watchHistoryScopeKey(userId, scope);
  let collection = scopes.get(key);
  if (!collection) {
    collection = createHistoryCollection(scopeFilter(userId, scope));
    scopes.set(key, collection);
    if (scope.kind !== 'channels') {
      byMembership.add(collection);
    }
  }
  return collection;
}

/**
 * The history of `userId` (within `scope` when given) whose video title or channel name contains `term`, as PocketBase
 * matches it (case folded for ASCII only). Not kept like the scoped histories: one per search, released by TanStack DB once
 * no query reads it.
 */
export function searchedWatchHistoryCollection(userId: string, scope: WatchHistoryScope | undefined, term: string): WatchHistoryCollection {
  const search = pb.filter(`(video.titles.original ~ {:term} || video.titles.${TRANSLATION_LANGUAGE} ~ {:term} || video.channel.name ~ {:term})`, { term });
  return createCollection(shareSubsets(historyOptions(scope ? `${scopeFilter(userId, scope)} && ${search}` : search)));
}

/** Reads again the histories scoped by the account's subscriptions or collections, after their membership changed. */
export async function refetchMembershipWatchHistory(): Promise<void> {
  await Promise.all([...byMembership].map((collection) => collection.utils.refetch().catch(() => {})));
}
