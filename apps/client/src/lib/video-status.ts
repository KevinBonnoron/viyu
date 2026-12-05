import type { VideoReaction, VideoReactionRecord, VideoRecord, WatchHistoryRecord } from '@/types';

/** What the active profile's history and reactions say about one video. */
export interface VideoStatus {
  watched: boolean;
  /** The fraction of an unfinished playback, when it can be resumed. */
  progress?: number;
  reaction?: VideoReaction;
}

/** The statuses of the videos the given history rows and reactions mention, keyed by `videos` record id. A row's progress is read against the duration of its expanded video. */
export function buildVideoStatuses(
  histories: readonly (Pick<WatchHistoryRecord, 'video' | 'watched' | 'position'> & { expand?: { video?: Pick<VideoRecord, 'duration'> } })[],
  reactions: readonly Pick<VideoReactionRecord, 'video' | 'reaction'>[],
): Map<string, VideoStatus> {
  const statuses = new Map<string, VideoStatus>();
  for (const entry of histories) {
    const duration = entry.expand?.video?.duration ?? 0;
    const watched = entry.watched;
    const progress = !watched && duration > 0 && Number.isFinite(entry.position) && entry.position > 0 ? Math.min(1, entry.position / duration) : undefined;
    statuses.set(entry.video, { watched, progress });
  }
  for (const entry of reactions) {
    statuses.set(entry.video, { ...(statuses.get(entry.video) ?? { watched: false }), reaction: entry.reaction });
  }
  return statuses;
}
