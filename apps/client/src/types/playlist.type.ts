import type { PocketBaseRecord } from './base.type';

/** A playlist a channel published, as the platform lists it. */
export interface PlaylistRecord extends PocketBaseRecord {
  /** The `channels` record the playlist belongs to. */
  channel: string;
  platform_id: string;
  name: string;
  thumbnail: string;
  /** Member `videos` record ids, in the playlist's own order. */
  videos: string[];
  /** Place among the channel's playlists, as the platform lists them. */
  position: number;
}
