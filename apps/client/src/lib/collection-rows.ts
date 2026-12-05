// Relative import: `bun test` does not resolve the `@/` alias.

/** A subscription of the active profile, as the filing screens read it. */
export interface RowSubscription {
  id: string;
  channel: string;
  created?: string;
  creator?: string;
  /** The collections the subscription belongs to; none means it is unclassified. */
  collections?: string[];
  expand?: { creator?: { name?: string } };
  channelInfo?: { id: string; platform: string; name: string; thumbnail: string };
}

export interface RowChannel {
  id: string;
  name: string;
  platform: string;
  thumbnail: string;
}

/** What gets filed: a channel, or the channels one creator links on several platforms (filed together). */
export interface CollectionRow<T extends RowSubscription = RowSubscription> {
  /** The id of the row's first channel. */
  key: string;
  name: string;
  thumbnail: string;
  /** Oldest subscribed first. */
  channels: RowChannel[];
  /** The subscription to each channel of the row, by channel id. */
  subscriptions: ReadonlyMap<string, T>;
  /** The creator that links the channels of a group row. */
  creator?: string;
}

/** How much of a row a collection holds: every subscription of the row, some of them, or none. */
export type MembershipState = 'all' | 'some' | 'none';

function byCreation(a: RowSubscription, b: RowSubscription): number {
  return (a.created ?? '').localeCompare(b.created ?? '') || a.id.localeCompare(b.id);
}

function toRow<T extends RowSubscription>(members: T[], creator?: string): CollectionRow<T> | undefined {
  const sorted = [...members].sort(byCreation).filter((member) => member.channelInfo);
  const channels = sorted.flatMap((member): RowChannel[] => (member.channelInfo ? [member.channelInfo] : []));
  if (channels.length === 0) {
    return undefined;
  }
  const creatorName = creator ? sorted.map((member) => member.expand?.creator?.name?.trim()).find(Boolean) : undefined;
  return {
    key: channels[0].id,
    name: creatorName || channels[0].name,
    thumbnail: channels[0].thumbnail,
    channels,
    subscriptions: new Map(sorted.map((member) => [member.channel, member])),
    creator,
  };
}

/**
 * The rows of a profile's subscriptions, sorted by name: the channels a creator links share one row, named after the creator when
 * it has a name; every other channel has its own. Subscriptions whose channel is not loaded are left out.
 */
export function buildRows<T extends RowSubscription>(subscriptions: readonly T[], language?: string): CollectionRow<T>[] {
  const listed = subscriptions.filter((subscription) => subscription.channelInfo);
  const creators = new Map<string, T[]>();
  for (const subscription of listed) {
    if (subscription.creator) {
      creators.set(subscription.creator, [...(creators.get(subscription.creator) ?? []), subscription]);
    }
  }
  const rows: CollectionRow<T>[] = [];
  const emitted = new Set<string>();
  for (const subscription of listed) {
    const { creator } = subscription;
    const members = creator ? creators.get(creator) : undefined;
    let row: CollectionRow<T> | undefined;
    if (creator && members && members.length > 1) {
      if (emitted.has(creator)) {
        continue;
      }
      emitted.add(creator);
      row = toRow(members, creator);
    } else {
      row = toRow([subscription]);
    }
    if (row) {
      rows.push(row);
    }
  }
  return rows.sort((a, b) => a.name.localeCompare(b.name, language, { sensitivity: 'base', numeric: true }) || a.key.localeCompare(b.key));
}

/** The row a channel is filed with: its whole creator group when it belongs to one, else the channel alone; undefined when not subscribed. */
export function rowForChannel<T extends RowSubscription>(subscriptions: readonly T[], channelId: string): CollectionRow<T> | undefined {
  const subscription = subscriptions.find((item) => item.channel === channelId && item.channelInfo);
  if (!subscription) {
    return undefined;
  }
  const members = subscription.creator ? subscriptions.filter((item) => item.creator === subscription.creator) : [];
  return members.length > 1 ? toRow(members, subscription.creator) : toRow([subscription]);
}

/** The row's subscriptions, oldest channel first. */
export function rowSubscriptions<T extends RowSubscription>(row: CollectionRow<T>): T[] {
  return row.channels.flatMap((channel) => row.subscriptions.get(channel.id) ?? []);
}

/** The collections of `collectionIds` that hold at least one subscription of the row, in that order. */
export function rowCollections(row: CollectionRow, collectionIds: readonly string[]): string[] {
  const held = new Set(rowSubscriptions(row).flatMap((subscription) => subscription.collections ?? []));
  return collectionIds.filter((collection) => held.has(collection));
}

/** Whether the collection holds all, some or none of the row's subscriptions (a group whose members differ is mixed). */
export function membershipState(row: CollectionRow, collection: string): MembershipState {
  const held = rowSubscriptions(row).filter((subscription) => subscription.collections?.includes(collection)).length;
  return held === 0 ? 'none' : held === row.subscriptions.size ? 'all' : 'some';
}

/** A change of one collection's membership: the subscriptions that join it (`member`), or leave it. */
export interface MembershipChange {
  collection: string;
  member: boolean;
  subscriptionIds: string[];
}

/**
 * What ticking a collection on a row does: unless the collection already holds all of the row it adds the subscriptions that are
 * missing (a mixed group is completed), otherwise it takes them all out. Undoing is the same call with `member` reversed.
 */
export function membershipChange(row: CollectionRow, collection: string): MembershipChange {
  const member = membershipState(row, collection) !== 'all';
  return {
    collection,
    member,
    subscriptionIds: rowSubscriptions(row)
      .filter((subscription) => (subscription.collections?.includes(collection) ?? false) !== member)
      .map((subscription) => subscription.id),
  };
}

/** The rows that belong to none of the collections, in row order: what the triage takes one at a time. */
export function unclassifiedRows<T extends RowSubscription>(rows: readonly CollectionRow<T>[], collectionIds: readonly string[]): CollectionRow<T>[] {
  return rows.filter((row) => rowCollections(row, collectionIds).length === 0);
}

/** The number of subscribed channels each collection holds. */
export function collectionCounts(subscriptions: readonly RowSubscription[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const subscription of subscriptions) {
    for (const collection of new Set(subscription.collections)) {
      counts.set(collection, (counts.get(collection) ?? 0) + 1);
    }
  }
  return counts;
}
