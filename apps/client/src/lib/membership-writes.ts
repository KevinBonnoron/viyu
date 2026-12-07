let pending = 0;
const listeners = new Set<() => void>();

/**
 * Runs a write that changes which channels the account follows or files where. The change shows optimistically before
 * the server has it, so what the server filters by membership must be read again only once no such write is in flight.
 */
export async function writeMembership<T>(write: () => Promise<T>): Promise<T> {
  pending += 1;
  try {
    return await write();
  } finally {
    pending -= 1;
    for (const listener of listeners) {
      listener();
    }
  }
}

export function membershipWritesPending(): boolean {
  return pending > 0;
}

/** Called after each membership write settles, persisted or rolled back. */
export function onMembershipWritten(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
