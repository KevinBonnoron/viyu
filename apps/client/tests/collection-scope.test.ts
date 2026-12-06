import { ALL_SCOPE, effectiveScope, hasUnclassified, newVideoCounts, scopeSubscriptions, UNCLASSIFIED_SCOPE } from '../src/lib/collection-scope';
import { expect, test } from 'bun:test';

const known = new Set(['gaming', 'kids']);
const subscriptions = [
  { id: 'a', channel: 'ca', collections: ['gaming'] },
  { id: 'b', channel: 'cb', collections: ['gaming', 'kids'] },
  { id: 'c', channel: 'cc', collections: [] },
  { id: 'd', channel: 'cd' },
  // Its only collection no longer exists: it counts as unclassified.
  { id: 'e', channel: 'ce', collections: ['deleted'] },
];

test('a scope keeps the subscriptions of a collection, the unclassified ones, or everything', () => {
  expect(scopeSubscriptions(subscriptions, ALL_SCOPE, known).map((item) => item.id)).toEqual(['a', 'b', 'c', 'd', 'e']);
  expect(scopeSubscriptions(subscriptions, 'gaming', known).map((item) => item.id)).toEqual(['a', 'b']);
  expect(scopeSubscriptions(subscriptions, 'kids', known).map((item) => item.id)).toEqual(['b']);
  expect(scopeSubscriptions(subscriptions, UNCLASSIFIED_SCOPE, known).map((item) => item.id)).toEqual(['c', 'd', 'e']);
});

test('unclassified channels are noticed, and a scope that no longer exists falls back to all', () => {
  expect(hasUnclassified(subscriptions, known)).toBe(true);
  expect(hasUnclassified(subscriptions.slice(0, 2), known)).toBe(false);
  expect(effectiveScope('gaming', known, true)).toBe('gaming');
  expect(effectiveScope('deleted', known, true)).toBe(ALL_SCOPE);
  expect(effectiveScope(UNCLASSIFIED_SCOPE, known, true)).toBe(UNCLASSIFIED_SCOPE);
  expect(effectiveScope(UNCLASSIFIED_SCOPE, known, false)).toBe(ALL_SCOPE);
  expect(effectiveScope(ALL_SCOPE, known, false)).toBe(ALL_SCOPE);
});

test('new videos are counted for every collection their channel is in, and for unclassified ones', () => {
  const byChannel = new Map(subscriptions.map((subscription) => [subscription.channel, subscription]));
  const counts = newVideoCounts(
    [
      { channelRecordId: 'ca', count: 2 },
      { channelRecordId: 'cb', count: 3 },
      { channelRecordId: 'cc', count: 1 },
      { channelRecordId: 'ce', count: 4 },
      { channelRecordId: 'unsubscribed', count: 5 },
    ],
    byChannel,
    known,
  );
  expect(counts.all).toBe(15);
  expect(counts.unclassified).toBe(5);
  expect([...counts.byCollection].sort()).toEqual([
    ['gaming', 5],
    ['kids', 3],
  ]);
});

test('a creator grouped into one notification is attributed to its own channels', () => {
  const byChannel = new Map(subscriptions.map((subscription) => [subscription.channel, subscription]));
  const counts = newVideoCounts([{ channelRecordId: 'ca', count: 6, channelCounts: { ca: 4, cb: 2 } }], byChannel, known);
  expect(counts.all).toBe(6);
  expect(counts.byCollection.get('gaming')).toBe(6);
  expect(counts.byCollection.get('kids')).toBe(2);
});
