import { useSyncExternalStore } from 'react';
import { rememberedAccounts, subscribeAccounts } from '@/lib/accounts';
import type { RememberedAccount } from '@/lib/remembered-accounts';

/** The accounts this device remembers, updated when they change (also from another tab). */
export function useRememberedAccounts(): RememberedAccount[] {
  return useSyncExternalStore(subscribeAccounts, rememberedAccounts);
}
