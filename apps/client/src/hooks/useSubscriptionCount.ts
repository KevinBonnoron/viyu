import { useState } from 'react';
import { TRANSLATION_LANGUAGE } from '@/features/video/utils/titles';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { pb } from '@/lib/pocketbase';
import { subscriptionFilter } from '@/lib/subscription-filter';

export function subscriptionCountFilter(userId: string, scope: string, channels?: readonly string[], platforms?: readonly string[]): string {
  if (channels) {
    return `(${channels.map((channel) => pb.filter('channel = {:channel}', { channel })).join(' || ')})`;
  }
  const base = subscriptionFilter(userId, scope);
  return platforms ? `${base} && (${platforms.map((platform) => pb.filter('channel.platform = {:platform}', { platform })).join(' || ')})` : base;
}

export function videoCountFilter(scope: string, hideSubscriberOnly: boolean, term: string): string {
  let filter = `${scope} && delisted_at = ''`;
  if (hideSubscriberOnly) {
    filter += ' && subscriber_only = false';
  }
  if (term) {
    const pattern = `%${term.replace(/[\\%_]/g, '\\$&')}%`;
    filter += pb.filter(` && (titles.original ~ {:pattern} || titles.${TRANSLATION_LANGUAGE} ~ {:pattern})`, { pattern });
  }
  return filter;
}

// The paginated adapter skips totals. Never fetch the rest of a catalog for a tab badge.
export function useSubscriptionCount(collection: 'videos' | 'series', filter: string | undefined, revision: string): number | null {
  const [result, setResult] = useState<{ filter: string; count: number }>();
  useAbortableEffect(
    async (signal) => {
      if (!filter) {
        return;
      }
      try {
        const page = await pb.collection(collection).getList(1, 1, { filter, fields: 'id', requestKey: null, signal });
        if (!signal.aborted) {
          setResult({ filter, count: page.totalItems });
        }
      } catch {
        // A missing badge must not replace the list with an error.
      }
    },
    [collection, filter, revision],
  );
  return result && result.filter === filter ? result.count : null;
}
