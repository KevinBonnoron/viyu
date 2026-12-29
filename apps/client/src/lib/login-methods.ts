import type { AuthProviderInfo } from 'pocketbase';

type Provider = Pick<AuthProviderInfo, 'name' | 'displayName'>;

export interface LoginMethods {
  password: boolean;
  providers: Provider[];
}

export function loginMethods({ password, oauth2 }: { password: { enabled: boolean }; oauth2: { enabled: boolean; providers: Provider[] } }): LoginMethods {
  const providers: Provider[] = [];
  if (oauth2.enabled) {
    for (const { name, displayName } of oauth2.providers) {
      if (name === 'oidc' || name === 'oidc2' || name === 'oidc3') {
        providers.push({ name, displayName: displayName.trim() || name.toUpperCase() });
      }
    }
  }
  return { password: password.enabled, providers };
}
