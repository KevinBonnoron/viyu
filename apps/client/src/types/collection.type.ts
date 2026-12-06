import type { PocketBaseRecord } from './base.type';

/** A folder of one profile's subscriptions (like an RSS folder); a subscription belongs to any number of them, or none. */
export interface CollectionRecord extends PocketBaseRecord {
  profile: string;
  name: string;
  /** Key of one of the appearance icons; empty means the default icon. */
  icon?: string;
  /** Place in the profile's collection list, chosen by the viewer; ties (never reordered) keep their creation order. */
  position?: number;
}
