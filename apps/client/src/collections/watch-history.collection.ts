import { createCollection } from '@tanstack/react-db';
import { pocketbaseCollectionOptions } from 'pocketbase-db-collection';
import { pb } from '@/lib/pocketbase';
import { shareSubsets } from '@/lib/shared-subsets';
import type { WatchHistoryRecord } from '@/types';

// A history row carries its video and the video's channel, which is what the history page renders from.
function createHistoryCollection(filter?: string) {
  return createCollection(
    shareSubsets(
      pocketbaseCollectionOptions({
        recordService: pb.collection<WatchHistoryRecord>('watch_history'),
        syncMode: 'on-demand',
        options: { expand: 'video,video.channel', ...(filter ? { filter } : {}) },
      }),
    ),
  );
}

/** Every history row of the account (its rule names the account), whatever the channel. */
export const watchHistoryCollection = createHistoryCollection();

export type WatchHistoryCollection = typeof watchHistoryCollection;

/** The channels a history query is restricted to, as PocketBase resolves them. */
export type WatchHistoryScope =
  /** Videos of these `channels` record ids. */
  | { kind: 'channels'; ids: readonly string[] }
  /** Videos of the channels filed in this collection of the account. */
  | { kind: 'collection'; id: string }
  /** Videos of every channel the account is subscribed to. */
  | { kind: 'subscribed' };

const scopes = new Map<string, WatchHistoryCollection>();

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

/** Identifies a user's scope: what `scopedWatchHistoryCollection` keeps its collections by, and what a query over one is keyed by. */
export function watchHistoryScopeKey(userId: string, scope: WatchHistoryScope): string {
  return `${userId}|${scope.kind}|${scope.kind === 'channels' ? scope.ids.join(',') : scope.kind === 'collection' ? scope.id : ''}`;
}

/**
 * The history of `userId` restricted to the videos of `scope`, filtered by PocketBase (so a page of the list holds only rows
 * of the scope, and the filter also reaches the realtime subscription). One collection per user and scope, created once.
 * `channels` needs at least one id.
 */
export function scopedWatchHistoryCollection(userId: string, scope: WatchHistoryScope): WatchHistoryCollection {
  const key = watchHistoryScopeKey(userId, scope);
  let collection = scopes.get(key);
  if (!collection) {
    collection = createHistoryCollection(scopeFilter(userId, scope));
    scopes.set(key, collection);
  }
  return collection;
}
