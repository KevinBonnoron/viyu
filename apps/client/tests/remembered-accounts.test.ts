import { accountFrom, parseAccounts, withAccount, withoutAccount } from '../src/lib/remembered-accounts';
import { describe, expect, test } from 'bun:test';

const alice = { id: 'a', email: 'alice@example.com', name: 'Alice', avatar: '', token: 't-a' };
const bob = { id: 'b', email: 'bob@example.com', name: '', avatar: 'bob.png', token: 't-b' };

describe('remembered accounts', () => {
  test('a stored list survives a round trip, in order', () => {
    expect(parseAccounts(JSON.stringify([alice, bob]))).toEqual([alice, bob]);
  });

  test('anything unusable in the stored list is ignored', () => {
    expect(parseAccounts(null)).toEqual([]);
    expect(parseAccounts('not json')).toEqual([]);
    expect(parseAccounts('{"id":"a"}')).toEqual([]);
    expect(parseAccounts(JSON.stringify([alice, null, 3, { id: 'x' }, { token: 'x' }, { ...alice, token: 'other' }, { id: 'c', token: 't-c' }]))).toEqual([
      alice,
      { id: 'c', email: '', name: '', avatar: '', token: 't-c' },
    ]);
  });

  test('an account used again keeps its place and takes the fresh token', () => {
    expect(withAccount([alice, bob], { ...alice, token: 'fresh' })).toEqual([{ ...alice, token: 'fresh' }, bob]);
    expect(withAccount([alice], bob)).toEqual([alice, bob]);
  });

  test('forgetting removes only that account', () => {
    expect(withoutAccount([alice, bob], 'a')).toEqual([bob]);
    expect(withoutAccount([alice], 'zzz')).toEqual([alice]);
  });

  test('an authenticated record becomes a remembered account', () => {
    expect(accountFrom('tok', { id: 'a', email: 'alice@example.com', name: 'Alice', avatar: 'a.png', collectionId: 'users' })).toEqual({
      id: 'a',
      email: 'alice@example.com',
      name: 'Alice',
      avatar: 'a.png',
      token: 'tok',
    });
  });
});
