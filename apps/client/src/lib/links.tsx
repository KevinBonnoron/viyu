import { Link, useNavigate } from '@tanstack/react-router';
import type { ComponentPropsWithoutRef } from 'react';
import { useCallback, useEffect, useRef } from 'react';
import { api } from './api';
import { type ChannelTargetInput, channelTarget, type VideoTargetInput, videoTarget } from './link-targets';
import { hintVideo } from './prepare-video';

/** How long a mouse rests on a video before it is taken for the next one opened. */
const HINT_DELAY_MS = 250;

type AnchorProps = Omit<ComponentPropsWithoutRef<'a'>, 'href'>;

/** A link to a video: its live page while it is a stream in progress, its record page otherwise (see `link-targets.ts`). */
export function VideoLink({
  video,
  series,
  playlist,
  source,
  ...anchor
}: AnchorProps & { video: VideoTargetInput; series?: string; playlist?: string; source?: string }) {
  const target = videoTarget(video, { series, playlist, source });
  const hint = useRef<number>(undefined);
  useEffect(() => () => window.clearTimeout(hint.current), []);
  if (target.kind === 'live') {
    return <Link to="/live/$channelId" params={{ channelId: target.channelId }} {...anchor} />;
  }
  return (
    <Link
      to="/player/$videoId"
      params={{ videoId: target.videoId }}
      search={{ series: target.series, playlist: target.playlist }}
      state={{ viyuSource: target.source }}
      onPointerEnter={(event) => {
        if (event.pointerType === 'mouse') {
          hint.current = window.setTimeout(() => hintVideo(target.videoId, target.source), HINT_DELAY_MS);
        }
      }}
      onPointerLeave={() => window.clearTimeout(hint.current)}
      {...anchor}
    />
  );
}

export function ChannelLink({
  channel,
  tab,
  resetScroll,
  ...anchor
}: AnchorProps & { channel: ChannelTargetInput; tab?: 'videos' | 'series' | 'playlists'; resetScroll?: boolean }) {
  const target = channelTarget(channel, tab);
  return (
    <Link
      to="/channel/$channelId"
      params={{ channelId: target.channelId }}
      search={{ tab: target.tab }}
      state={{ viyuSource: target.source }}
      resetScroll={resetScroll}
      {...anchor}
    />
  );
}

/** Imperative counterpart of `VideoLink`. */
export function useOpenVideo() {
  const navigate = useNavigate();
  return useCallback(
    (video: VideoTargetInput, options: { series?: string; playlist?: string; source?: string; t?: number; replace?: boolean } = {}) => {
      const target = videoTarget(video, options);
      if (target.kind === 'live') {
        return navigate({ to: '/live/$channelId', params: { channelId: target.channelId }, replace: options.replace });
      }
      return navigate({
        to: '/player/$videoId',
        params: { videoId: target.videoId },
        search: { series: target.series, playlist: target.playlist, t: options.t },
        state: { viyuSource: target.source },
        replace: options.replace,
      });
    },
    [navigate],
  );
}

/**
 * Opens a pasted external link: a video on its player, a channel on its page, once the server stored what it is about.
 * `replace` takes the place of the current history entry: an address that opens a link by itself must not be returned
 * to, or going back would open the link again.
 */
export function useOpenLink() {
  const openVideo = useOpenVideo();
  const openChannel = useOpenChannel();
  return useCallback(
    async (url: string, options: { source?: string; signal?: AbortSignal; replace?: boolean } = {}) => {
      const { video, channel } = await api.resolveLink(url, { signal: options.signal });
      if (options.signal?.aborted) {
        return;
      }
      if (channel) {
        await openChannel({ ...channel, source: options.source }, { replace: options.replace });
        return;
      }
      if (video) {
        await openVideo(video, { source: options.source, replace: options.replace });
      }
    },
    [openVideo, openChannel],
  );
}

/** Imperative counterpart of `ChannelLink`. */
export function useOpenChannel() {
  const navigate = useNavigate();
  return useCallback(
    (channel: ChannelTargetInput, options: { tab?: 'videos' | 'series'; replace?: boolean } = {}) => {
      const target = channelTarget(channel, options.tab);
      return navigate({
        to: '/channel/$channelId',
        params: { channelId: target.channelId },
        search: { tab: target.tab },
        state: { viyuSource: target.source },
        replace: options.replace,
      });
    },
    [navigate],
  );
}
