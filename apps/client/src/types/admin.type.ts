export type AdminRole = 'user' | 'admin';

export interface OIDCEndpoints {
  authURL: string;
  tokenURL: string;
  userInfoURL: string;
}

export interface OIDCProvider extends OIDCEndpoints {
  name: string;
  displayName: string;
  clientId: string;
  hasSecret: boolean;
}

export type OIDCInput = Omit<OIDCProvider, 'name' | 'hasSecret'> & { clientSecret?: string };

export interface OIDCSettings {
  enabled: boolean;
  passwordEnabled: boolean;
  providers: OIDCProvider[];
}

export interface AdminUser {
  id: string;
  name: string;
  email: string;
  role: AdminRole;
  verified: boolean;
  created: string;
}

export interface AdminUsersPage {
  items: AdminUser[];
  page: number;
  totalPages: number;
  totalItems: number;
}

export interface AdminUserInput {
  name: string;
  email: string;
  password: string;
  passwordConfirm: string;
  role: AdminRole;
}
