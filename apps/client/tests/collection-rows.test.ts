import { buildRows, collectionCounts, membershipChange, membershipState, rowCollections, rowForChannel, unclassifiedRows } from '../src/lib/collection-rows';
import { expect, test } from 'bun:test';

function subscription(
  id: string,
  channel: string,
  options: { platform?: string; creator?: string; creatorName?: string; created?: string; collections?: string[] } = {},
) {
  return {
    id,
    channel,
    created: options.created ?? id,
    creator: options.creator,
    collections: options.collections,
    expand: options.creatorName ? { creator: { name: options.creatorName } } : undefined,
    channelInfo: { id: channel, platform: options.platform ?? 'youtube', name: channel, thumbnail: `${channel}.png` },
  };
}

// ZeratoR (YouTube + Twitch) is in Gaming; Bluey is in Gaming and Kids; the squirrel is unclassified.
const subscriptions = [
  subscription('s1', 'zerator-yt', { creator: 'cz', creatorName: 'ZeratoR', collections: ['gaming'] }),
  subscription('s2', 'zerator-tw', { platform: 'twitch', creator: 'cz', collections: ['gaming'] }),
  subscription('s3', 'Bluey', { collections: ['gaming', 'kids'] }),
  subscription('s4', 'Écureuil'),
  { ...subscription('s5', 'not-loaded'), channelInfo: undefined },
];
const collections = ['gaming', 'kids', 'empty'];

// A creator group whose members are not filed alike.
const split = () =>
  buildRows([subscription('a', 'yt', { creator: 'c', collections: ['gaming'] }), subscription('b', 'tw', { platform: 'twitch', creator: 'c' })])[0];

test('the channels a creator links are one row named after the creator; the others have a row each, sorted by name', () => {
  const rows = buildRows(subscriptions);
  expect(rows.map((row) => row.name)).toEqual(['Bluey', 'Écureuil', 'ZeratoR']);
  const zerator = rows[2];
  expect(zerator.key).toBe('zerator-yt');
  expect(zerator.creator).toBe('cz');
  expect(zerator.channels.map((channel) => channel.id)).toEqual(['zerator-yt', 'zerator-tw']);
  expect(rows[0].creator).toBeUndefined();
});

test('a creator with one loaded subscription is a plain row, and a group without a name takes its first channel name', () => {
  const rows = buildRows([
    subscription('a', 'solo', { creator: 'c1' }),
    subscription('b', 'pair-yt', { creator: 'c2', created: '1' }),
    subscription('c', 'pair-tw', { platform: 'twitch', creator: 'c2', created: '2' }),
  ]);
  expect(rows.map((row) => [row.name, row.creator, row.channels.length])).toEqual([
    ['pair-yt', 'c2', 2],
    ['solo', undefined, 1],
  ]);
});

test('a channel is filed with its whole creator group, or alone, and nothing when it is not subscribed', () => {
  expect(rowForChannel(subscriptions, 'zerator-tw')?.channels.map((channel) => channel.id)).toEqual(['zerator-yt', 'zerator-tw']);
  expect(rowForChannel(subscriptions, 'zerator-tw')?.name).toBe('ZeratoR');
  expect(rowForChannel(subscriptions, 'Bluey')?.channels).toHaveLength(1);
  expect(rowForChannel(subscriptions, 'unknown')).toBeUndefined();
  expect(rowForChannel(subscriptions, 'not-loaded')).toBeUndefined();
});

test('a group whose members differ is mixed in a collection; the others are full or empty', () => {
  const [bluey, , zerator] = buildRows(subscriptions);
  expect(membershipState(zerator, 'gaming')).toBe('all');
  expect(membershipState(zerator, 'kids')).toBe('none');
  expect(membershipState(bluey, 'kids')).toBe('all');
  expect(membershipState(split(), 'gaming')).toBe('some');
  expect(membershipState(split(), 'kids')).toBe('none');
});

test('ticking completes a mixed group, files into a collection, or empties a full one; undoing is the same call reversed', () => {
  const [bluey, squirrel, zerator] = buildRows(subscriptions);
  expect(membershipChange(split(), 'gaming')).toEqual({ collection: 'gaming', member: true, subscriptionIds: ['b'] });
  expect(membershipChange(split(), 'kids')).toEqual({ collection: 'kids', member: true, subscriptionIds: ['a', 'b'] });
  expect(membershipChange(zerator, 'gaming')).toEqual({ collection: 'gaming', member: false, subscriptionIds: ['s1', 's2'] });
  expect(membershipChange(squirrel, 'kids')).toEqual({ collection: 'kids', member: true, subscriptionIds: ['s4'] });
  expect(membershipChange(bluey, 'kids')).toEqual({ collection: 'kids', member: false, subscriptionIds: ['s3'] });
});

test('the collections of a row come in the profile order, and one that no longer exists is ignored', () => {
  const [bluey] = buildRows(subscriptions);
  expect(rowCollections(bluey, ['kids', 'gaming'])).toEqual(['kids', 'gaming']);
  expect(rowCollections(bluey, ['kids'])).toEqual(['kids']);
  const orphan = buildRows([subscription('a', 'orphan', { collections: ['deleted'] })])[0];
  expect(rowCollections(orphan, collections)).toEqual([]);
});

test('the triage queue is the rows in no collection, a group counting once', () => {
  const rows = buildRows([...subscriptions, subscription('s6', 'orphan', { collections: ['deleted'] })]);
  expect(unclassifiedRows(rows, collections).map((row) => row.name)).toEqual(['Écureuil', 'orphan']);
  expect(unclassifiedRows(buildRows(subscriptions.slice(0, 3)), collections)).toEqual([]);
});

test('collections count the subscribed channels they hold', () => {
  expect([...collectionCounts(subscriptions)].sort()).toEqual([
    ['gaming', 3],
    ['kids', 1],
  ]);
});
