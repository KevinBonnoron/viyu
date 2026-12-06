import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router';
import { Plus } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { AccountSwitcher } from '@/components/account-switcher';
import { AuthLayout } from '@/components/auth-layout';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { useRememberedAccounts } from '@/hooks/useRememberedAccounts';
import { request } from '@/lib/api';
import { pb } from '@/lib/pocketbase';
import { useAuth } from '@/providers/auth-provider';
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
  const [pending, setPending] = useState(false);
  const [enabled, setEnabled] = useState<boolean>();
  const passwordRef = useRef<HTMLInputElement>(null);
  const prefilled = useRef(!!search.email);
  const showChooser = chooser && accounts.length > 0;
  useEffect(() => {
    const controller = new AbortController();
    void request<{ enabled: boolean }>('/registration', { signal: controller.signal, cache: 'no-store' })
      .then((result) => setEnabled(result.enabled))
      .catch(() => setEnabled(undefined));
    return () => controller.abort();
  }, []);
  // The email is known when the form opens after a refused session: the password is what is missing.
  useEffect(() => {
    if (prefilled.current && !showChooser) {
      passwordRef.current?.focus();
    }
  }, [showChooser]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (pending) {
      return;
    }
    setPending(true);
    setError(undefined);
    try {
      await login(email, password, remember);
      navigate({ to: '/' });
    } catch {
      setError('auth.login.invalidCredentials');
    } finally {
      setPending(false);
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
      <form onSubmit={handleSubmit} className="space-y-4">
        {error && (
          <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 p-3 text-sm text-destructive">
            {t(error)}
          </p>
        )}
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
        <label htmlFor="remember" className="flex items-center gap-2 text-sm">
          <input id="remember" type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} className="size-4 accent-primary" />
          {t('auth.login.remember')}
        </label>
        <Button type="submit" disabled={pending} className="w-full">
          {pending ? t('common.loading') : t('auth.login.submit')}
        </Button>
        {accounts.length > 0 && (
          <Button type="button" variant="ghost" className="w-full" disabled={pending} onClick={() => setChooser(true)}>
            {t('accounts.choose.back')}
          </Button>
        )}
      </form>
      {enabled !== false && (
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
