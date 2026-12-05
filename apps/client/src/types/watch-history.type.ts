import type { PocketBaseRecord } from './base.type';
import type { VideoRecord } from './video.type';

/** An account's history of one video: one row per `(user, video)`, its platform and channel are those of the linked video. */
export interface WatchHistoryRecord extends PocketBaseRecord {
  user: string;
  video: string;
  series?: string;
  watched_at: string;
  duration_watched: number;
  position: number;
  /** The single source of the watched status: raised by a playback checkpoint past 90 % or by marking watched, removed with the row. */
  watched: boolean;
  expand?: {
    video?: VideoRecord;
  };
}

/** The part of a history row the statuses of a list read (its collection selects no more). */
export type WatchStatusRecord = Pick<WatchHistoryRecord, 'id' | 'user' | 'video' | 'watched' | 'position'>;
