import { parseHistorySearch, parseSubscriptionsSearch } from '../src/lib/route-search';
import { expect, test } from 'bun:test';

test('the subscriptions filters are read back from the URL, defaults left out', () => {
  expect(parseSubscriptionsSearch({})).toEqual({});
  expect(parseSubscriptionsSearch({ tab: 'series', collection: 'gaming', channel: 'group:abc', platform: 'twitch', q: ' news ', order: 'asc' })).toEqual({
    tab: 'series',
    collection: 'gaming',
    channel: 'group:abc',
    platform: 'twitch',
    q: 'news',
    order: 'asc',
  });
});

test('popularity orders videos by views, not series without a view count', () => {
  expect(parseSubscriptionsSearch({ order: 'popular' })).toEqual({ order: 'popular' });
  expect(parseSubscriptionsSearch({ tab: 'series', order: 'popular' })).toEqual({ tab: 'series' });
});

test('unknown or empty values fall back to the defaults', () => {
  expect(parseSubscriptionsSearch({ tab: 'other', collection: '', q: '   ', order: 'desc', platform: {} })).toEqual({});
});

test('values the router parsed as JSON are taken back as text', () => {
  expect(parseSubscriptionsSearch({ q: 2024, collection: 123 })).toEqual({ q: '2024', collection: '123' });
  expect(parseHistorySearch({ collection: 'kids', q: 2024 })).toEqual({ collection: 'kids', q: '2024' });
  expect(parseHistorySearch({ q: '  ' })).toEqual({});
});
