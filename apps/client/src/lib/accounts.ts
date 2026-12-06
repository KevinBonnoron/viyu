import type { RecordModel } from 'pocketbase';
import { requestInit } from './api-request';
import { apiUrl, pb, serverBase } from './pocketbase';
import { accountFrom, parseAccounts, type RememberedAccount, withAccount, withoutAccount } from './remembered-accounts';

// The list is kept per server: a native client can be pointed at another one, whose accounts are other people.
const storageKey = () => `viyu-accounts:${serverBase()}`;
const listeners = new Set<() => void>();
let snapshot: { raw: string | null; accounts: RememberedAccount[] } = { raw: null, accounts: [] };

function readRaw(): string | null {
  try {
    return localStorage.getItem(storageKey());
  } catch {
    return null;
  }
}

/** The accounts this device remembers. The same array is returned until the stored list changes. */
export function rememberedAccounts(): RememberedAccount[] {
  const raw = readRaw();
  if (raw !== snapshot.raw) {
    snapshot = { raw, accounts: parseAccounts(raw) };
  }
  return snapshot.accounts;
}

export function subscribeAccounts(listener: () => void): () => void {
  listeners.add(listener);
  const onStorage = (event: StorageEvent) => {
    if (event.key === storageKey()) {
      listener();
    }
  };
  window.addEventListener('storage', onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', onStorage);
  };
}

function store(accounts: RememberedAccount[]): void {
  try {
    if (accounts.length === 0) {
      localStorage.removeItem(storageKey());
    } else {
      localStorage.setItem(storageKey(), JSON.stringify(accounts));
    }
  } catch {
    // The session still works for this page when browser storage is unavailable; the account is just not remembered.
  }
  for (const listener of listeners) {
    listener();
  }
}

/** Adds the signed-in account to the list, or updates it. Only its token is kept, never a password. */
export function rememberAccount(token: string, record: RecordModel): void {
  store(withAccount(rememberedAccounts(), accountFrom(token, record)));
}

/** Keeps the details and the token of an account that is already remembered current (a renewed token, a new name); other accounts are left out. */
export function refreshRememberedAccount(token: string, record: RecordModel): void {
  if (rememberedAccounts().some((account) => account.id === record.id)) {
    rememberAccount(token, record);
  }
}

export function forgetAccount(id: string): void {
  if (rememberedAccounts().some((account) => account.id === id)) {
    store(withoutAccount(rememberedAccounts(), id));
  }
}

/** The record an account is shown from (avatar included). */
export function accountRecord(account: RememberedAccount): RecordModel {
  return { id: account.id, collectionId: '_pb_users_auth_', collectionName: 'users', email: account.email, name: account.name, avatar: account.avatar };
}

export function loginUrl({ email, add }: { email?: string; add?: boolean } = {}): string {
  const params = new URLSearchParams();
  if (email) {
    params.set('email', email);
  }
  if (add) {
    params.set('add', '1');
  }
  const query = params.toString();
  return query ? `/login?${query}` : '/login';
}

/** Leaves the current session (its account stays remembered when it is) and opens the login form, for another account. */
export function openLogin(options?: { email?: string; add?: boolean }): void {
  pb.authStore.clear();
  window.location.assign(loginUrl(options));
}

export type SwitchResult = 'switched' | 'expired' | 'unreachable';

/**
 * Signs in as a remembered account with its token. The token is renewed first: the server's answer carries the account's record
 * and a fresh token, and a refusal (expired or revoked) forgets the account. The app then reloads, which drops every per-account cache.
 */
export async function switchToAccount(account: RememberedAccount): Promise<SwitchResult> {
  let response: Response;
  try {
    response = await fetch(apiUrl('/api/collections/users/auth-refresh'), requestInit({ method: 'POST' }, account.token));
  } catch {
    return 'unreachable';
  }
  if (response.status === 401 || response.status === 403) {
    forgetAccount(account.id);
    return 'expired';
  }
  if (!response.ok) {
    return 'unreachable';
  }
  const renewed: { token?: string; record?: RecordModel } | null = await response.json().catch(() => null);
  if (!renewed?.token || !renewed.record) {
    return 'unreachable';
  }
  pb.authStore.save(renewed.token, renewed.record);
  refreshRememberedAccount(renewed.token, renewed.record);
  window.location.assign('/');
  return 'switched';
}
