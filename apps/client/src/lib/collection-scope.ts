/** A scope narrows the account's channels to one collection, to the unclassified ones, or to none of those (all). */
export type CollectionScope = string;

export const ALL_SCOPE: CollectionScope = '';
/** Collection ids are alphanumeric, so this can never be one. */
export const UNCLASSIFIED_SCOPE: CollectionScope = '!';

interface Classified {
  collections?: string[];
}

function isClassified(subscription: Classified, known: ReadonlySet<string>): boolean {
  return subscription.collections?.some((collection) => known.has(collection)) ?? false;
}

/** Whether the account has a subscription that belongs to none of its collections. */
export function hasUnclassified(subscriptions: readonly Classified[], known: ReadonlySet<string>): boolean {
  return subscriptions.some((subscription) => !isClassified(subscription, known));
}

/** The scope to apply: the chosen one while it still exists (its collection is known, or unclassified channels remain), else all. */
export function effectiveScope(scope: CollectionScope, known: ReadonlySet<string>, anyUnclassified: boolean): CollectionScope {
  return scope === UNCLASSIFIED_SCOPE ? (anyUnclassified ? scope : ALL_SCOPE) : known.has(scope) ? scope : ALL_SCOPE;
}

/** The subscriptions a scope keeps. */
export function scopeSubscriptions<T extends Classified>(subscriptions: readonly T[], scope: CollectionScope, known: ReadonlySet<string>): T[] {
  if (scope === ALL_SCOPE) {
    return [...subscriptions];
  }
  return subscriptions.filter((subscription) =>
    scope === UNCLASSIFIED_SCOPE ? !isClassified(subscription, known) : (subscription.collections?.includes(scope) ?? false),
  );
}

export interface ScopeCounts {
  all: number;
  unclassified: number;
  byCollection: Map<string, number>;
}

/**
 * The new videos of each scope: `items` are the creators with new videos (by channel record id), `subscriptions` tell which
 * collections a channel is in. A creator in several collections counts for each; one that is not subscribed counts for all only.
 */
export function newVideoCounts(
  items: readonly { channelRecordId: string; count: number }[],
  subscriptions: ReadonlyMap<string, Classified>,
  known: ReadonlySet<string>,
): ScopeCounts {
  const counts: ScopeCounts = { all: 0, unclassified: 0, byCollection: new Map() };
  for (const { channelRecordId, count } of items) {
    counts.all += count;
    const subscription = subscriptions.get(channelRecordId);
    if (!subscription) {
      continue;
    }
    if (!isClassified(subscription, known)) {
      counts.unclassified += count;
    }
    for (const collection of new Set(subscription.collections)) {
      if (known.has(collection)) {
        counts.byCollection.set(collection, (counts.byCollection.get(collection) ?? 0) + count);
      }
    }
  }
  return counts;
}
