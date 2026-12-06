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

export function hasUnclassified(subscriptions: readonly Classified[], known: ReadonlySet<string>): boolean {
  return subscriptions.some((subscription) => !isClassified(subscription, known));
}

/** The scope to apply: the chosen one while it still exists (its collection is known, or unclassified channels remain), else all. */
export function effectiveScope(scope: CollectionScope, known: ReadonlySet<string>, anyUnclassified: boolean): CollectionScope {
  return scope === UNCLASSIFIED_SCOPE ? (anyUnclassified ? scope : ALL_SCOPE) : known.has(scope) ? scope : ALL_SCOPE;
}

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

export function newVideoCounts(
  items: readonly { channelRecordId: string; count: number; channelCounts?: Readonly<Record<string, number>> }[],
  subscriptions: ReadonlyMap<string, Classified>,
  known: ReadonlySet<string>,
): ScopeCounts {
  const counts: ScopeCounts = { all: 0, unclassified: 0, byCollection: new Map() };
  const addChannel = (channelRecordId: string, count: number) => {
    const subscription = subscriptions.get(channelRecordId);
    if (!subscription) {
      return;
    }
    if (!isClassified(subscription, known)) {
      counts.unclassified += count;
    }
    for (const collection of new Set(subscription.collections)) {
      if (known.has(collection)) {
        counts.byCollection.set(collection, (counts.byCollection.get(collection) ?? 0) + count);
      }
    }
  };
  for (const { channelRecordId, count, channelCounts } of items) {
    counts.all += count;
    if (channelCounts) {
      for (const [channel, count] of Object.entries(channelCounts)) {
        addChannel(channel, count);
      }
    } else {
      addChannel(channelRecordId, count);
    }
  }
  return counts;
}
