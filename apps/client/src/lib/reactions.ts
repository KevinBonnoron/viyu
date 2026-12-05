import { and, eq, queryOnce } from '@tanstack/react-db';
import { videoReactionCollection } from '@/collections/video-reaction.collection';
import { isValidationFailure, SYSTEM_FIELDS } from '@/lib/collection-writes';
import type { VideoReaction, VideoReactionRecord } from '@/types';

/** The reaction of a user to a video, read from the server through the collection; there is at most one (`(user, video)` is unique). */
async function findReaction(userId: string, videoId: string): Promise<VideoReactionRecord | undefined> {
  const [row] = await queryOnce((q) =>
    q.from({ reactions: videoReactionCollection }).where(({ reactions }) => and(eq(reactions.user, userId), eq(reactions.video, videoId))),
  );
  return row;
}

async function replaceReaction(existing: VideoReactionRecord, reaction: VideoReaction | null): Promise<void> {
  if (reaction === null) {
    await videoReactionCollection.delete(existing.id).isPersisted.promise;
  } else {
    await videoReactionCollection.update(existing.id, (draft) => {
      draft.reaction = reaction;
    }).isPersisted.promise;
  }
}

/**
 * Sets the one reaction a user has to a video, replacing a previous one; `null` takes it back. Another device may have
 * reacted first (the `(user, video)` index then refuses the insert): its reaction is replaced instead.
 */
export async function setReaction(userId: string, videoId: string, reaction: VideoReaction | null): Promise<void> {
  const existing = await findReaction(userId, videoId);
  if (existing) {
    await replaceReaction(existing, reaction);
    return;
  }
  if (reaction === null) {
    return;
  }
  try {
    await videoReactionCollection.insert({ id: videoReactionCollection.utils.newId(), ...SYSTEM_FIELDS, user: userId, video: videoId, reaction }).isPersisted
      .promise;
  } catch (failure) {
    const raced = isValidationFailure(failure) ? await findReaction(userId, videoId) : undefined;
    if (!raced) {
      throw failure;
    }
    await replaceReaction(raced, reaction);
  }
}

/**
 * Tells a user's feeds that a video does not interest them: the user's one reaction to the video, replacing a like or a
 * dislike. It returns how to take it back (the previous reaction, or none).
 */
export async function markNotInterested(userId: string, videoId: string): Promise<() => Promise<void>> {
  const previous = (await findReaction(userId, videoId))?.reaction ?? null;
  await setReaction(userId, videoId, 'not_interested');
  return () => setReaction(userId, videoId, previous);
}
