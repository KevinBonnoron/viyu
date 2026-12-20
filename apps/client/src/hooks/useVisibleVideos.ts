import { useMemo } from 'react';
import { useHideSubscriberOnly, useHideWatched } from '@/hooks/useUserSettings';
import { useVideoStatuses } from '@/hooks/useVideoStatuses';
import type { VideoStatus } from '@/lib/video-status';
import type { VideoResult } from '@/types';

/**
 * Which videos a list leaves out: `watched` and `subscriberOnly` apply the account's settings of the same name, `dismissed`
 * drops the videos marked "not interested" whatever the settings.
 */
export interface HiddenVideos {
  watched: boolean;
  subscriberOnly: boolean;
  dismissed: boolean;
}

/** Lists browsed to discover something to watch: everything the account chose not to see is left out. */
export const DISCOVERY_HIDDEN: HiddenVideos = { watched: true, subscriberOnly: true, dismissed: true };
/** Lists of what the account looked for (a search, a channel): what it already watched stays findable. */
export const LOOKUP_HIDDEN: HiddenVideos = { watched: false, subscriberOnly: true, dismissed: false };
/** Personal lists (history): what was opened stays visible. */
export const NOTHING_HIDDEN: HiddenVideos = { watched: false, subscriberOnly: false, dismissed: false };

/**
 * Which items of a list the account gets to see, and what its history says about the videos among them.
 * `videoOf` maps an item to its video (a list may mix in other things, like channels, which are always shown).
 * A stream in progress is never "watched" or dismissed: it is on air now.
 * Known statuses apply immediately, including while another chunk is loading; consumers wait for `isReady` before publishing new cards.
 */
export function useVisibleVideos<T>(
  items: readonly T[],
  videoOf: (item: T) => VideoResult | undefined,
  hidden: HiddenVideos,
): { visible: T[]; statuses: ReadonlyMap<string, VideoStatus>; isReady: boolean; isError: boolean; retry: () => void } {
  const ids = useMemo(() => items.flatMap((item) => videoOf(item)?.id ?? []), [items, videoOf]);
  const { statuses, isReady, isError, retry } = useVideoStatuses(ids);
  const hideSubscriberOnly = useHideSubscriberOnly() && hidden.subscriberOnly;
  const hideWatched = useHideWatched() && hidden.watched;
  const hideDismissed = hidden.dismissed;
  const visible = useMemo(
    () =>
      items.filter((item) => {
        const video = videoOf(item);
        if (!video) {
          return true;
        }
        const status = statuses.get(video.id);
        return (
          !(hideSubscriberOnly && video.subscriberOnly) &&
          !(hideWatched && !video.live && status?.watched) &&
          !(hideDismissed && !video.live && status?.reaction === 'not_interested')
        );
      }),
    [items, videoOf, statuses, hideSubscriberOnly, hideWatched, hideDismissed],
  );
  return { visible, statuses, isReady, isError, retry };
}
