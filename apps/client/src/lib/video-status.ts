import type { ReactionStatusRecord, VideoReaction, WatchStatusRecord } from '@/types';

/** What the account's history and reactions say about one video. */
export interface VideoStatus {
  watched: boolean;
  /** Seconds into an unfinished playback, when it can be resumed. */
  position?: number;
  reaction?: VideoReaction;
}

export function playbackProgress(position = 0, duration = 0): number | undefined {
  return duration > 0 && Number.isFinite(position) && position > 0 ? Math.min(1, position / duration) : undefined;
}

/** The statuses of the videos the given history rows and reactions mention, keyed by `videos` record id. */
export function buildVideoStatuses(
  histories: readonly Pick<WatchStatusRecord, 'video' | 'watched' | 'position'>[],
  reactions: readonly Pick<ReactionStatusRecord, 'video' | 'reaction'>[],
): Map<string, VideoStatus> {
  const statuses = new Map<string, VideoStatus>();
  for (const entry of histories) {
    const watched = entry.watched;
    statuses.set(entry.video, { watched, position: !watched && Number.isFinite(entry.position) && entry.position > 0 ? entry.position : undefined });
  }
  for (const entry of reactions) {
    statuses.set(entry.video, { ...(statuses.get(entry.video) ?? { watched: false }), reaction: entry.reaction });
  }
  return statuses;
}

/** The fraction of a video of `duration` seconds an unfinished playback reached; nothing when there is nothing to resume or the duration is unknown. */
export function resumeProgress(status: VideoStatus | undefined, duration: number): number | undefined {
  return playbackProgress(status?.position, duration);
}
