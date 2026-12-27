import type { PocketBaseRecord } from './base.type';
import type { ChannelResult, ChannelStream, Platform } from './platform.type';

export interface ChannelRecord extends PocketBaseRecord {
  platform_id: string;
  platform: Platform;
  name: string;
  thumbnail: string;
  description: string;
  country: string;
  /** The provider's channel creation date, never the record's own; empty when unknown. */
  platform_created_at: string;
  totals: { subscribers?: number; videos?: number; views?: number } | null;
  /**
   * What the server has fetched: no `metadata_at` means the channel was never fetched, no `listing_at` that its public listing never completed.
   * `series_at` is the `listing_at` the stored series were last inferred from.
   */
  synced: { metadata_at?: string; listing_at?: string; series_at?: string } | null;
  /** What the channel is broadcasting now; kept up to date for the channels somebody subscribes to. */
  live: ChannelStream | null;
}

/** Several subscribed channels of one creator on different platforms, shown as one filter entry. */
export interface ChannelGroupResult {
  id: string;
  name: string;
  thumbnail: string;
  channels: ChannelResult[];
}

export type ChannelFilterItem = ChannelResult | ChannelGroupResult;
