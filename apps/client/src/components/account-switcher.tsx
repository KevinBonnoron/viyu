import { Check, Plus, X } from 'lucide-react';
import type { RecordModel } from 'pocketbase';
import { useState } from 'react';
import { AccountAvatar, accountDisplayName } from '@/components/account-avatar';
import { useRememberedAccounts } from '@/hooks/useRememberedAccounts';
import { accountRecord, forgetAccount, openLogin, switchToAccount } from '@/lib/accounts';
import type { RememberedAccount } from '@/lib/remembered-accounts';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';

/**
 * The accounts this device remembers, the signed-in one marked. Choosing another signs in with its remembered token and reloads
 * the app; a refused token is dropped and `onExpired` says what to do next. `onClose` runs when the menu around it should close
 * without leaving the page. `compact` is for a menu that already shows the signed-in account: it lists only the others, in shorter rows.
 */
export function AccountSwitcher({
  current,
  onClose,
  onExpired = (account) => openLogin({ email: account.email }),
  addAccount = true,
  compact = false,
  className,
}: {
  /** The signed-in account, if any: it is listed even when this device does not remember it. */
  current?: RecordModel | null;
  onClose?: () => void;
  onExpired?: (account: RememberedAccount) => void;
  addAccount?: boolean;
  compact?: boolean;
  className?: string;
}) {
  const { t } = useI18n();
  const remembered = useRememberedAccounts();
  const [pending, setPending] = useState<string>();
  const [unreachable, setUnreachable] = useState(false);
  const sessionOnly = !compact && current && !remembered.some((account) => account.id === current.id) ? current : undefined;
  const listed = compact ? remembered.filter((account) => account.id !== current?.id) : remembered;
  const rowHeight = compact ? 'min-h-10 py-1' : 'py-2';

  const choose = async (account: RememberedAccount) => {
    if (account.id === current?.id) {
      onClose?.();
      return;
    }
    if (pending) {
      return;
    }
    setPending(account.id);
    setUnreachable(false);
    const result = await switchToAccount(account);
    if (result === 'expired') {
      onExpired(account);
    } else if (result === 'unreachable') {
      setUnreachable(true);
    }
    setPending(undefined);
  };

  return (
    <section aria-label={t('accounts.label')} className={className}>
      <ul className="max-h-60 overflow-y-auto">
        {sessionOnly && (
          <li>
            <div aria-current="true" className="flex items-center gap-2.5 rounded-lg px-2 py-2 text-sm">
              <AccountAvatar user={sessionOnly} className="size-7 text-xs" />
              <span className="min-w-0 flex-1">
                <span className="block truncate">{accountDisplayName(sessionOnly)}</span>
                <span className="block truncate text-[11px] text-muted-foreground">{t('accounts.sessionOnly')}</span>
              </span>
              <Check aria-hidden="true" className="size-4 shrink-0 text-primary" />
            </div>
          </li>
        )}
        {listed.map((account) => {
          const record = accountRecord(account);
          const selected = account.id === current?.id;
          const name = accountDisplayName(record);
          return (
            <li key={account.id} className="flex items-center gap-0.5">
              <button
                type="button"
                aria-current={selected ? 'true' : undefined}
                disabled={pending !== undefined}
                onClick={() => void choose(account)}
                className={cn(
                  'flex min-w-0 flex-1 items-center gap-2.5 rounded-lg px-2 text-left text-sm transition-colors hover:bg-muted',
                  rowHeight,
                  pending === account.id && 'opacity-60',
                )}
              >
                <AccountAvatar user={record} className="size-7 text-xs" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate">{name}</span>
                  {account.name.trim() && <span className="block truncate text-[11px] text-muted-foreground">{account.email}</span>}
                </span>
                {selected && <Check aria-hidden="true" className="size-4 shrink-0 text-primary" />}
              </button>
              <button
                type="button"
                aria-label={t('accounts.forget', { name })}
                title={t('accounts.forget', { name })}
                onClick={() => forgetAccount(account.id)}
                className="flex size-8 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              >
                <X aria-hidden="true" className="size-4" />
              </button>
            </li>
          );
        })}
      </ul>
      {unreachable && (
        <p role="alert" className="px-2 py-2 text-xs text-destructive">
          {t('accounts.unreachable')}
        </p>
      )}
      {addAccount && (
        <button
          type="button"
          onClick={() => openLogin({ add: true })}
          className={cn('flex w-full items-center gap-2.5 rounded-lg px-2 text-sm transition-colors hover:bg-muted', compact ? 'min-h-10 py-1' : 'mt-1 py-2.5')}
        >
          <Plus aria-hidden="true" className="size-4 text-muted-foreground" />
          {t('accounts.add')}
        </button>
      )}
    </section>
  );
}
