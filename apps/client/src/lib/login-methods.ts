import type { AuthProviderInfo } from 'pocketbase';

type Provider = Pick<AuthProviderInfo, 'name' | 'displayName'>;

export const oidcSlots = ['oidc', 'oidc2', 'oidc3'];

export interface LoginMethods {
  password: boolean;
  providers: Provider[];
}

export function loginMethods({ password, oauth2 }: { password: { enabled: boolean }; oauth2: { enabled: boolean; providers: Provider[] } }): LoginMethods {
  const providers: Provider[] = [];
  if (oauth2.enabled) {
    for (const { name, displayName } of oauth2.providers) {
      if (oidcSlots.includes(name)) {
        providers.push({ name, displayName: displayName.trim() || name.toUpperCase() });
      }
    }
  }
  return { password: password.enabled, providers };
}
