import type { PocketBaseRecord } from './base.type';

/** A comment of a video's conversation, with the bounded answers the platform fetched for it. */
export interface VideoComment {
  id: string;
  author: string;
  text: string;
  publishedAt: string;
  likeCount: number;
  /** Answer threads, flat and one level deep; absent when the platform offered none. */
  replies?: VideoComment[];
}

/** The comments of a video as the server last fetched them. */
export interface VideoCommentsRecord extends PocketBaseRecord {
  video: string;
  /** The account whose connected session they were read through; empty for the public ones. */
  user: string;
  comments: VideoComment[] | null;
  /** The code of the last failure while nothing could be fetched yet. */
  error: string;
  /** PocketBase date; empty until the platform answered. */
  fetched_at: string;
}
