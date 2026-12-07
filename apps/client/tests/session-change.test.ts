import { reloadsForSessionChange } from '../src/lib/session-change';
import { expect, test } from 'bun:test';

test('a renewed token of the same account keeps the page', () => {
  expect(reloadsForSessionChange('a', 'a')).toBe(false);
});

test('another account or a logout in another tab reloads the page', () => {
  expect(reloadsForSessionChange('a', 'b')).toBe(true);
  expect(reloadsForSessionChange('a', undefined)).toBe(true);
});

test('a page nobody is signed in on is left alone', () => {
  expect(reloadsForSessionChange(undefined, undefined)).toBe(false);
  expect(reloadsForSessionChange(undefined, 'b')).toBe(false);
});
