import type { PocketBaseRecord } from './base.type';

export interface PlaylistRecord extends PocketBaseRecord {
  channel: string;
  platform_id: string;
  name: string;
  thumbnail: string;
  videos: string[];
  position: number;
}
