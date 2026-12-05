import type { PocketBaseRecord } from './base.type';
import type { ChannelRecord } from './channel.type';

/** The link between one creator's subscribed channels on several platforms; the server writes it, and deletes it once fewer than two channels share it. */
export interface CreatorRecord extends PocketBaseRecord {
  profile: string;
  name?: string;
}

/** Which of a channel's new releases notify: all of them, only streams going live, or none. */
export type SubscriptionNotify = 'all' | 'live' | 'none';

export interface SubscriptionRecord extends PocketBaseRecord {
  profile: string;
  channel: string;
  /** The creator the channel is linked to, when it is grouped with another platform's channel. */
  creator?: string;
  /** Set once the user separated the channel from its creator: the server then never groups it again by itself. */
  ungrouped?: boolean;
  /** The profile has seen this channel's releases up to this date: later ones are new. */
  seen_at: string;
  notify: SubscriptionNotify;
  /** The collections of the profile the subscription belongs to; none means it is unclassified. */
  collections?: string[];
  expand?: {
    channel?: ChannelRecord;
    creator?: CreatorRecord;
  };
}
