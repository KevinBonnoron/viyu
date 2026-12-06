import type { VideoReaction, VideoReactionRecord, WatchHistoryRecord } from '@/types';

/** What the active profile's history and reactions say about one video. */
export interface VideoStatus {
  watched: boolean;
  /** The fraction of an unfinished playback, when it can be resumed. */
  progress?: number;
  reaction?: VideoReaction;
}

export function playbackProgress(position = 0, videoDuration = 0, historyDuration = 0): number | undefined {
  const duration = videoDuration > 0 ? videoDuration : historyDuration;
  return duration > 0 && Number.isFinite(position) && position > 0 ? Math.min(1, position / duration) : undefined;
}

/** The statuses of the videos the given history rows and reactions mention, keyed by `videos` record id. */
export function buildVideoStatuses(
  histories: readonly Pick<WatchHistoryRecord, 'video' | 'video_duration' | 'watched' | 'position'>[],
  reactions: readonly Pick<VideoReactionRecord, 'video' | 'reaction'>[],
): Map<string, VideoStatus> {
  const statuses = new Map<string, VideoStatus>();
  for (const entry of histories) {
    const watched = entry.watched;
    const progress = watched ? undefined : playbackProgress(entry.position, entry.video_duration);
    statuses.set(entry.video, { watched, progress });
  }
  for (const entry of reactions) {
    statuses.set(entry.video, { ...(statuses.get(entry.video) ?? { watched: false }), reaction: entry.reaction });
  }
  return statuses;
}
