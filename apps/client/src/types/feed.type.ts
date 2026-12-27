import type { PocketBaseRecord } from './base.type';
import type { VideoRecord } from './video.type';

/** A home feed the server keeps ready for an account. */
export interface FeedRecord extends PocketBaseRecord {
  user: string;
  /** The connected platform whose own home feed it is; empty for the mix Viyu makes. */
  platform: string;
  videos: string[];
  has_more: boolean;
  /** The code of the last failure, once the server gave up. */
  error: string;
  /** PocketBase date; empty until the feed was made. */
  fetched_at: string;
  expand?: { videos?: VideoRecord[] };
}
