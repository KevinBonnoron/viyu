/** An account this device remembers: enough to list it and to sign in again without a password. */
export interface RememberedAccount {
  id: string;
  email: string;
  name: string;
  /** File name of the avatar in the account's record; empty when it has none. */
  avatar: string;
  token: string;
}

type AccountRecord = { id: string; email?: unknown; name?: unknown; avatar?: unknown; [field: string]: unknown };

/** The remembered account of an authenticated record. */
export function accountFrom(token: string, record: AccountRecord): RememberedAccount {
  return {
    id: record.id,
    email: String(record.email ?? ''),
    name: String(record.name ?? ''),
    avatar: String(record.avatar ?? ''),
    token,
  };
}

/** The stored list: anything that is not a well-formed entry is dropped, and so is a second entry of one account. */
export function parseAccounts(raw: string | null): RememberedAccount[] {
  if (!raw) {
    return [];
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(parsed)) {
    return [];
  }
  const seen = new Set<string>();
  const accounts: RememberedAccount[] = [];
  for (const entry of parsed) {
    if (!entry || typeof entry !== 'object') {
      continue;
    }
    const { id, email, name, avatar, token } = entry as Record<string, unknown>;
    if (typeof id !== 'string' || !id || typeof token !== 'string' || !token || seen.has(id)) {
      continue;
    }
    seen.add(id);
    accounts.push({
      id,
      email: typeof email === 'string' ? email : '',
      name: typeof name === 'string' ? name : '',
      avatar: typeof avatar === 'string' ? avatar : '',
      token,
    });
  }
  return accounts;
}

/** The list with `account` added at the end, or replacing its previous entry in place. */
export function withAccount(accounts: readonly RememberedAccount[], account: RememberedAccount): RememberedAccount[] {
  return accounts.some((known) => known.id === account.id) ? accounts.map((known) => (known.id === account.id ? account : known)) : [...accounts, account];
}

export function withoutAccount(accounts: readonly RememberedAccount[], id: string): RememberedAccount[] {
  return accounts.filter((known) => known.id !== id);
}
