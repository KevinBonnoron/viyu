import { Plus } from 'lucide-react';
import { type FormEvent, useEffect, useState } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { adminApi } from '@/lib/admin-api';
import { ApiError } from '@/lib/api-error';
import { oidcSlots } from '@/lib/login-methods';
import { apiUrl } from '@/lib/pocketbase';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';
import type { OIDCEndpoints, OIDCInput, OIDCProvider, OIDCSettings } from '@/types';
import { adminErrorKey } from './admin-error';

export function AdminOIDC({ retryAdmin }: { retryAdmin: () => void }) {
  const { t } = useI18n();
  const [settings, setSettings] = useState<OIDCSettings>();
  const [revision, setRevision] = useState(0);
  const [editing, setEditing] = useState<string>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<TranslationKey>();
  const [notice, setNotice] = useState<TranslationKey>();

  useEffect(() => {
    const controller = new AbortController();
    void adminApi
      .getOIDC({ signal: controller.signal })
      .then(setSettings)
      .catch((cause) => {
        if (controller.signal.aborted) {
          return;
        }
        if (cause instanceof ApiError && cause.status === 403) {
          retryAdmin();
        }
        setError(adminErrorKey(cause));
      });
    return () => controller.abort();
  }, [retryAdmin, revision]);

  const edit = (name?: string) => {
    setError(undefined);
    setNotice(undefined);
    setEditing(name);
  };
  const update = async (input: OIDCInput | null) => {
    if (!editing || pending) {
      return;
    }
    setPending(true);
    setError(undefined);
    try {
      setSettings(await (input ? adminApi.saveOIDC(editing, input) : adminApi.removeOIDC(editing)));
      setEditing(undefined);
      setNotice(input ? 'admin.oidcSaved' : 'admin.oidcRemoved');
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 403) {
        retryAdmin();
      }
      setError(cause instanceof ApiError && cause.status === 400 ? 'admin.oidcInvalid' : adminErrorKey(cause));
    } finally {
      setPending(false);
    }
  };
  const freeSlot = settings && oidcSlots.find((slot) => !settings.providers.some((p) => p.name === slot));
  return (
    <div className="space-y-3 p-5 text-sm">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 max-w-2xl space-y-1">
          <h3 className="font-medium">OpenID Connect (OIDC)</h3>
          <p className="text-muted-foreground">{t('admin.oidcDescription')}</p>
          <p className="text-muted-foreground">
            {t('admin.oidcRedirect')} <code className="select-all break-all text-foreground">{apiUrl('/api/oauth2-redirect')}</code>
          </p>
        </div>
        {freeSlot && !editing && (
          <Button type="button" size="sm" variant="outline" onClick={() => edit(freeSlot)}>
            <Plus aria-hidden="true" />
            {t('admin.oidcAdd')}
          </Button>
        )}
      </div>
      {!settings &&
        (error ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => {
              setError(undefined);
              setRevision((n) => n + 1);
            }}
          >
            {t('admin.retry')}
          </Button>
        ) : (
          <output>{t('common.loading')}</output>
        ))}
      {settings &&
        (editing ? (
          <OIDCForm
            provider={settings.providers.find((p) => p.name === editing)}
            last={settings.enabled && !settings.passwordEnabled && settings.providers.length === 1}
            pending={pending}
            onUpdate={update}
            onCancel={() => edit()}
          />
        ) : (
          settings.providers.map((provider) => (
            <div key={provider.name} className="flex items-center justify-between gap-3 rounded-lg border px-3 py-2">
              <div className="min-w-0">
                <p className="break-words font-medium">{provider.displayName || provider.name.toUpperCase()}</p>
                <p className="truncate text-xs text-muted-foreground">
                  {settings.enabled ? t('admin.oidcEnabled') : t('admin.oidcDisabled')} · {provider.authURL}
                </p>
              </div>
              <Button type="button" size="sm" variant="outline" onClick={() => edit(provider.name)}>
                {t('admin.edit')}
              </Button>
            </div>
          ))
        ))}
      {error && (
        <p role="alert" className="text-destructive">
          {t(error)}
        </p>
      )}
      {notice && (
        <p role="status" className="text-muted-foreground">
          {t(notice)}
        </p>
      )}
    </div>
  );
}

function OIDCDiscovery({ onReady, onCancel }: { onReady: (urls: Partial<OIDCEndpoints>) => void; onCancel: () => void }) {
  const { t } = useI18n();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<TranslationKey>();
  const discover = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const issuer = String(new FormData(event.currentTarget).get('issuer')).trim();
    setPending(true);
    setError(undefined);
    try {
      onReady(await adminApi.discoverOIDC(issuer));
    } catch (cause) {
      setError(cause instanceof ApiError && cause.status === 400 ? 'admin.oidcDiscoveryError' : adminErrorKey(cause));
      setPending(false);
    }
  };

  return (
    <form className="space-y-4 rounded-lg border bg-muted/20 p-4" onSubmit={discover}>
      <label htmlFor="oidc-issuer" className="block space-y-1.5">
        <span>{t('admin.oidcIssuer')}</span>
        <Input id="oidc-issuer" name="issuer" type="url" placeholder="https://id.example.org" autoComplete="off" required disabled={pending} />
      </label>
      {error && (
        <p role="alert" className="text-destructive">
          {t(error)}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" className="mr-auto" variant="ghost" disabled={pending} onClick={() => onReady({})}>
          {t('admin.oidcManual')}
        </Button>
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('admin.cancel')}
        </Button>
        <Button type="submit" disabled={pending}>
          {t(pending ? 'common.loading' : 'admin.oidcDiscover')}
        </Button>
      </div>
    </form>
  );
}

interface FormProps {
  provider?: OIDCProvider;
  last: boolean;
  pending: boolean;
  onUpdate: (input: OIDCInput | null) => void;
  onCancel: () => void;
}

function OIDCForm({ provider, last, pending, onUpdate, onCancel }: FormProps) {
  const { t } = useI18n();
  const [endpoints, setEndpoints] = useState<Partial<OIDCEndpoints> | undefined>(provider);
  const [remove, setRemove] = useState(false);

  if (!endpoints) {
    return <OIDCDiscovery onReady={setEndpoints} onCancel={onCancel} />;
  }

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const field = (name: string) => String(data.get(name) ?? '').trim();
    onUpdate({
      authURL: field('authURL'),
      tokenURL: field('tokenURL'),
      userInfoURL: field('userInfoURL'),
      displayName: field('displayName'),
      clientId: field('clientId'),
      clientSecret: String(data.get('clientSecret') || '') || undefined,
    });
  };

  if (remove && provider) {
    return (
      <div className="space-y-3 rounded-lg border p-4">
        <p>{t('admin.oidcConfirm', { provider: provider.displayName || provider.name })}</p>
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="destructive" disabled={pending} onClick={() => onUpdate(null)}>
            {t('admin.oidcRemove')}
          </Button>
          <Button type="button" variant="outline" disabled={pending} onClick={onCancel}>
            {t('admin.cancel')}
          </Button>
        </div>
      </div>
    );
  }
  return (
    <form className="space-y-4 rounded-lg border bg-muted/20 p-4" onSubmit={submit}>
      <fieldset disabled={pending} className="grid min-w-0 gap-4 sm:grid-cols-2">
        <label htmlFor="oidc-name" className="space-y-1.5 sm:col-span-2">
          <span>{t('admin.oidcName')}</span>
          <Input id="oidc-name" name="displayName" autoComplete="off" defaultValue={provider?.displayName || provider?.name.toUpperCase()} required />
        </label>
        {(['authURL', 'tokenURL', 'userInfoURL'] as const).map((field) => (
          <label key={field} htmlFor={`oidc-${field}`} className="space-y-1.5 sm:col-span-2">
            <span>{t(`admin.oidc.${field}`)}</span>
            <Input id={`oidc-${field}`} type="url" name={field} defaultValue={endpoints[field]} placeholder="https://" autoComplete="off" required />
          </label>
        ))}
        <label htmlFor="oidc-client" className="space-y-1.5">
          <span>{t('admin.oidcClientId')}</span>
          <Input id="oidc-client" name="clientId" defaultValue={provider?.clientId} autoComplete="off" required />
        </label>
        <label htmlFor="oidc-secret" className="space-y-1.5">
          <span>{t('admin.oidcSecret')}</span>
          <Input id="oidc-secret" type="password" name="clientSecret" autoComplete="new-password" required={!provider?.hasSecret} />
          {provider?.hasSecret && <span className="block text-xs text-muted-foreground">{t('admin.oidcKeepSecret')}</span>}
        </label>
      </fieldset>
      <p className="text-muted-foreground">{t('admin.oidcTrust')}</p>
      {provider && last && <p className="text-muted-foreground">{t('admin.oidcLast')}</p>}
      <div className="flex flex-wrap justify-end gap-2">
        {provider && !last && (
          <Button type="button" variant="ghost" className="mr-auto text-destructive" disabled={pending} onClick={() => setRemove(true)}>
            {t('admin.oidcRemove')}
          </Button>
        )}
        <Button type="button" variant="outline" disabled={pending} onClick={onCancel}>
          {t('admin.cancel')}
        </Button>
        <Button type="submit" disabled={pending}>
          {t(pending ? 'admin.saving' : 'admin.oidcSave')}
        </Button>
      </div>
    </form>
  );
}
