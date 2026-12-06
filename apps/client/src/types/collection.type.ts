import type { PocketBaseRecord } from './base.type';

/** A folder of the account's subscriptions (like an RSS folder); a subscription belongs to any number of them, or none. */
export interface CollectionRecord extends PocketBaseRecord {
  user: string;
  name: string;
  /** Key of one of the appearance icons; empty means the default icon. */
  icon?: string;
  /** Place in the account's collection list, chosen by the viewer; ties (never reordered) keep their creation order. */
  position?: number;
}
