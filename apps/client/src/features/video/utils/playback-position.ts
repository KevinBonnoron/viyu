import { local } from '@/lib/storage';

/** Prefix of every locally remembered resume position; the whole family is dropped when the server changes. */
export const PLAYBACK_POSITION_PREFIX = 'viyu.playback:';

export function playbackPositionKey(userId: string, videoId: string): string {
  return `${PLAYBACK_POSITION_PREFIX}${userId}:${videoId}`;
}

/** Forgets every resume position kept on this device (server change). */
export function clearPlaybackPositions(): void {
  local.removeByPrefix(PLAYBACK_POSITION_PREFIX);
}

/** Forgets the resume positions of one account (logout, expired session, history cleared). */
export function clearUserPlaybackPositions(userId: string): void {
  local.removeByPrefix(`${PLAYBACK_POSITION_PREFIX}${userId}:`);
}
