import type { PocketBaseRecord } from './base.type';
import type { VideoRecord } from './video.type';

export type VideoReaction = 'like' | 'dislike' | 'not_interested';

export interface VideoReactionRecord extends PocketBaseRecord {
  user: string;
  video: string;
  reaction: VideoReaction;
  expand?: {
    video?: VideoRecord;
  };
}

/** The part of a reaction the statuses read (its collection selects no more). */
export type ReactionStatusRecord = Pick<VideoReactionRecord, 'id' | 'user' | 'video' | 'reaction' | 'created'>;
