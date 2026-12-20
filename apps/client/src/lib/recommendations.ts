import type { VideoStatus } from '@/lib/video-status';
import type { VideoResult } from '@/types';

/** How many recommended videos the end screen offers. */
export const END_SCREEN_SUGGESTIONS = 4;

/** What a playback end shows: the next episode of the series, or a replay with recommendations; nothing for a stream. */
export type EndScreenKind = 'next' | 'suggestions';

export function endScreenKind({ live, hasNextEpisode }: { live: boolean; hasNextEpisode: boolean }): EndScreenKind | null {
  if (live) {
    return null;
  }
  return hasNextEpisode ? 'next' : 'suggestions';
}

/** The key a video is excluded by: `platform:id`. */
export function videoKey(video: Pick<VideoResult, 'platform' | 'id'>): string {
  return `${video.platform}:${video.id}`;
}

/** The recommendations the viewer still wants: not one of `exclude` (the series' episodes), not marked "not interested". */
export function visibleRecommendations(
  videos: readonly VideoResult[],
  statuses: ReadonlyMap<string, Pick<VideoStatus, 'reaction'>>,
  exclude?: ReadonlySet<string>,
): VideoResult[] {
  return videos.filter((video) => !exclude?.has(videoKey(video)) && statuses.get(video.id)?.reaction !== 'not_interested');
}

/**
 * The videos offered when playback ends: the first visible recommendations, never the video that just played, nor what the
 * settings hide from discovery lists (`hideWatched`, `hideSubscriberOnly`).
 */
export function endScreenSuggestions(
  videos: readonly VideoResult[],
  statuses: ReadonlyMap<string, Partial<Pick<VideoStatus, 'reaction' | 'watched'>>>,
  {
    exclude,
    currentId,
    hideWatched = false,
    hideSubscriberOnly = false,
  }: { exclude?: ReadonlySet<string>; currentId?: string; hideWatched?: boolean; hideSubscriberOnly?: boolean } = {},
): VideoResult[] {
  return visibleRecommendations(videos, statuses, exclude)
    .filter(
      (video) => video.id !== currentId && !(hideWatched && !video.live && statuses.get(video.id)?.watched) && !(hideSubscriberOnly && video.subscriberOnly),
    )
    .slice(0, END_SCREEN_SUGGESTIONS);
}
