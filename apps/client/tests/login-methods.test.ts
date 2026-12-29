import { loginMethods } from '../src/lib/login-methods';
import { expect, test } from 'bun:test';

const providers = [
  { name: 'oidc', displayName: 'Team SSO', codeVerifier: 'not a label' },
  { name: 'google', displayName: 'Google' },
  { name: 'oidc2', displayName: 'Work' },
  { name: 'oidc3', displayName: '' },
  { name: 'oidc-test', displayName: 'Unrelated' },
];

test('only configured OpenID Connect slots are offered, with a label even when unnamed', () => {
  expect(loginMethods({ password: { enabled: false }, oauth2: { enabled: true, providers } })).toEqual({
    password: false,
    providers: [
      { name: 'oidc', displayName: 'Team SSO' },
      { name: 'oidc2', displayName: 'Work' },
      { name: 'oidc3', displayName: 'OIDC3' },
    ],
  });
});

test('disabling OAuth hides saved providers without disabling password login', () => {
  expect(loginMethods({ password: { enabled: true }, oauth2: { enabled: false, providers } })).toEqual({ password: true, providers: [] });
});
