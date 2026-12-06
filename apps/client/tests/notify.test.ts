import { notifyChange, notifyState } from '../src/lib/notify';
import { expect, test } from 'bun:test';

const subscription = (id: string, notify: 'all' | 'live' | 'none') => ({ id, notify });

test('subscriptions that agree show their mode, those that differ show mixed, none show nothing', () => {
  expect(notifyState([subscription('a', 'live'), subscription('b', 'live')])).toBe('live');
  expect(notifyState([subscription('a', 'all'), subscription('b', 'none')])).toBe('mixed');
  expect(notifyState([])).toBeUndefined();
});

test('a change only touches the subscriptions that differ and remembers what each had', () => {
  const change = notifyChange([subscription('a', 'all'), subscription('b', 'none'), subscription('c', 'live')], 'none');
  expect(change.ids).toEqual(['a', 'c']);
  expect([...change.previous]).toEqual([
    ['a', 'all'],
    ['c', 'live'],
  ]);
});

test('setting the mode everyone already has changes nothing', () => {
  expect(notifyChange([subscription('a', 'all')], 'all')).toEqual({ ids: [], previous: new Map() });
});
