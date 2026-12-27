import type { PocketBaseRecord } from './base.type';
import type { ChannelRecord } from './channel.type';
import type { Platform, VideoChapter } from './platform.type';

/** What the server keeps about a video besides its columns; absent keys read as zero values or null. */
export interface VideoMetadata {
  original_language?: string;
  original_title_verified?: boolean;
  chapters_loaded?: boolean;
  /** PocketBase stored time; empty or absent means expired. */
  metadata_expires_at?: string;
  like_count?: number | null;
  dislike_count?: number | null;
  /** The video was a stream in progress when it was last fetched. */
  live?: boolean;
}

export interface VideoRecord extends PocketBaseRecord {
  platform_id: string;
  platform: Platform;
  /** `original` is the original title, possibly unproven; other keys are translations by language. A translation equal to the original, or empty, is absent. */
  titles: { original?: string; [language: string]: string | undefined } | null;
  /** A Twitch VOD only subscribers of the channel can watch. */
  subscriber_only?: boolean;
  channel: ChannelRecord['id'];
  thumbnails?: string[];
  credits?: string[];
  duration: number;
  description: string;
  view_count: number;
  tags: string[];
  /** What the video is about as its platform puts it: a Twitch game, a YouTube or PeerTube category. */
  category?: string;
  /** PocketBase date; a time of exactly 00:00:00.000Z means only the day is known, empty means unknown. */
  published: string;
  /** PocketBase date of the last full fetch; empty means only a listing entry is known. */
  fetched_at: string;
  delisted_at: string;
  metadata?: VideoMetadata | null;
  chapters?: VideoChapter[] | null;
  expand?: {
    channel?: ChannelRecord;
  };
}
