import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router';
import { KeyRound, Plus } from 'lucide-react';
import { ClientResponseError } from 'pocketbase';
import { useEffect, useRef, useState } from 'react';
import { AccountSwitcher } from '@/components/account-switcher';
import { AuthLayout } from '@/components/auth-layout';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { useLoginMethods } from '@/hooks/useLoginMethods';
import { useRememberedAccounts } from '@/hooks/useRememberedAccounts';
import { request } from '@/lib/api';
import { pb } from '@/lib/pocketbase';
import { cancelOIDC, useAuth } from '@/providers/auth-provider';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';

export const Route = createFileRoute('/login')({
  // `email` fills the form in (a session that ended); `add` goes straight to the form even when this device remembers accounts.
  validateSearch: (search: Record<string, unknown>): { email?: string; add?: boolean } => ({
    email: typeof search.email === 'string' && search.email ? search.email : undefined,
    add: search.add ? true : undefined,
  }),
  beforeLoad: () => {
    if (pb.authStore.isValid) {
      throw redirect({ to: '/' });
    }
  },
  component: LoginPage,
});

function LoginPage() {
  const { t } = useI18n();
  const { login } = useAuth();
  const navigate = useNavigate();
  const search = Route.useSearch();
  const accounts = useRememberedAccounts();
  const [chooser, setChooser] = useState(!search.add && !search.email);
  const [email, setEmail] = useState(search.email ?? '');
  const [password, setPassword] = useState('');
  const [remember, setRemember] = useState(true);
  const [error, setError] = useState<TranslationKey | undefined>(search.email ? 'auth.login.sessionExpired' : undefined);
  const [pending, setPending] = useState<'password' | 'oidc'>();
  const methods = useLoginMethods();
  const passwordEnabled = methods?.password !== false;
  const [enabled, setEnabled] = useState<boolean>();
  const passwordRef = useRef<HTMLInputElement>(null);
  const prefilled = useRef(!!search.email);
  const showChooser = chooser && accounts.length > 0;
  useEffect(() => {
    const controller = new AbortController();
    void request<{ enabled: boolean }>('/registration', { signal: controller.signal, cache: 'no-store' })
      .then((result) => setEnabled(result.enabled))
      .catch(() => setEnabled(undefined));
    return () => {
      controller.abort();
      cancelOIDC();
    };
  }, []);
  // The email is known when the form opens after a refused session: the password is what is missing.
  useEffect(() => {
    if (prefilled.current && !showChooser) {
      passwordRef.current?.focus();
    }
  }, [showChooser]);

  const signIn = async (provider?: string) => {
    if (pending || (!provider && !passwordEnabled)) {
      return;
    }
    setPending(provider ? 'oidc' : 'password');
    setError(undefined);
    try {
      await login(provider ? { provider } : { email, password }, remember);
      navigate({ to: '/' });
    } catch (reason) {
      if (!provider) {
        setError('auth.login.invalidCredentials');
      } else if (reason instanceof ClientResponseError && reason.status === 403) {
        setError('auth.login.oidcDenied');
      } else if (!(reason instanceof ClientResponseError && reason.isAbort)) {
        setError('auth.login.oidcFailed');
      }
    } finally {
      setPending(undefined);
    }
  };

  if (showChooser) {
    return (
      <AuthLayout title={t('accounts.choose.title')} description={t('accounts.choose.description')}>
        <div className="rounded-xl border bg-card p-1.5">
          <AccountSwitcher
            addAccount={false}
            onExpired={(account) => {
              prefilled.current = true;
              setEmail(account.email);
              setError('auth.login.sessionExpired');
              setChooser(false);
            }}
          />
        </div>
        <Button type="button" variant="outline" className="mt-4 w-full" onClick={() => setChooser(false)}>
          <Plus aria-hidden="true" />
          {t('accounts.add')}
        </Button>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout title={t('auth.login.title')} description={t('ui.auth.loginDescription')}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void signIn();
        }}
        className="space-y-4"
      >
        {error && (
          <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 p-3 text-sm text-destructive">
            {t(error)}
          </p>
        )}
        {passwordEnabled && (
          <fieldset disabled={!!pending} className="space-y-4">
            <div>
              <label htmlFor="email" className="block text-sm font-medium mb-1">
                {t('auth.email')}
              </label>
              <Input id="email" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} required />
            </div>
            <div>
              <label htmlFor="password" className="block text-sm font-medium mb-1">
                {t('auth.password')}
              </label>
              <Input
                id="password"
                ref={passwordRef}
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </div>
          </fieldset>
        )}
        <label htmlFor="remember" className="flex items-center gap-2 text-sm">
          <input
            id="remember"
            type="checkbox"
            checked={remember}
            disabled={!!pending}
            onChange={(e) => setRemember(e.target.checked)}
            className="size-4 accent-primary"
          />
          {t('auth.login.remember')}
        </label>
        {passwordEnabled && (
          <Button type="submit" disabled={!!pending} className="w-full">
            {pending === 'password' ? t('common.loading') : t('auth.login.submit')}
          </Button>
        )}
        {pending === 'oidc' ? (
          <div className="flex items-center justify-between gap-3">
            <output className="text-sm text-muted-foreground">{t('auth.login.oidcWaiting')}</output>
            <Button type="button" size="sm" variant="outline" onClick={cancelOIDC}>
              {t('common.cancel')}
            </Button>
          </div>
        ) : (
          methods?.providers.map(({ name, displayName }) => (
            <Button
              key={name}
              type="button"
              variant={passwordEnabled ? 'outline' : 'default'}
              className="w-full"
              disabled={!!pending}
              onClick={() => void signIn(name)}
            >
              <KeyRound aria-hidden="true" />
              <span className="truncate">{t('auth.login.provider', { provider: displayName })}</span>
            </Button>
          ))
        )}
        {((!passwordEnabled && !methods?.providers.length) || methods === null) && (
          <p role="alert" className="text-sm text-muted-foreground">
            {t('auth.login.methodsUnavailable')}
          </p>
        )}
        {accounts.length > 0 && (
          <Button type="button" variant="ghost" className="w-full" disabled={!!pending} onClick={() => setChooser(true)}>
            {t('accounts.choose.back')}
          </Button>
        )}
      </form>
      {passwordEnabled && enabled !== false && !pending && (
        <p className="mt-6 text-sm text-muted-foreground">
          {t('auth.login.noAccount')}{' '}
          <Link to="/register" className="text-primary hover:underline">
            {t('auth.register.submit')}
          </Link>
        </p>
      )}
    </AuthLayout>
  );
}
