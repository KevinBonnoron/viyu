import { type RefObject, type SyntheticEvent, useCallback, useEffect, useRef, useState } from 'react';
import { isStoredObject, session } from '@/lib/storage';

const HMR_KEY = 'viyu.hmr.playback';

/** The paused intent a video starts with: what a Vite full reload handed over (development only), else none. */
function initialPausedIntent(videoId: string, source: string | undefined): boolean | null {
  if (!import.meta.hot) {
    return null;
  }
  const saved = session.readJSON(HMR_KEY);
  if (!session.remove(HMR_KEY) || !isStoredObject(saved) || saved.video !== videoId || saved.source !== (source ?? '')) {
    return null;
  }
  return typeof saved.expiresAt === 'number' && saved.expiresAt > Date.now() && typeof saved.paused === 'boolean' ? saved.paused : null;
}

/**
 * Whether the video starts by itself, and how. The viewer's intent (`pausedIntent`: null until they play or pause) wins over
 * the `autoplay` setting. The `autoplay` attribute alone is not
 * reliable: hls.js attaches the media after the element exists, and a browser may refuse sound without a user gesture. So
 * playback is asked for once the first data is ready; if the browser refuses, it stays paused until the viewer presses
 * play. Autoplay never changes the viewer's sound settings.
 */
export function useAutoplay({
  videoRef,
  videoId,
  source,
  defaultAutoplay,
  streamVersion,
}: {
  videoRef: RefObject<HTMLVideoElement | null>;
  videoId: string;
  source?: string;
  defaultAutoplay: boolean;
  streamVersion: number;
}) {
  const [pausedIntent, updatePausedIntent] = useState<boolean | null>(() => initialPausedIntent(videoId, source));
  const pausedIntentRef = useRef(pausedIntent);
  const autoplayVersion = useRef(-1);

  const setPlaybackPaused = useCallback((paused: boolean) => {
    pausedIntentRef.current = paused;
    updatePausedIntent(paused);
  }, []);

  useEffect(() => {
    const hot = import.meta.hot;
    if (!hot) {
      return;
    }
    const remember = () => {
      const video = videoRef.current;
      const paused = video && video.readyState > 0 ? video.paused : (pausedIntentRef.current ?? !defaultAutoplay);
      session.writeJSON(HMR_KEY, { video: videoId, source: source ?? '', paused, expiresAt: Date.now() + 60_000 });
    };
    hot.on('vite:beforeFullReload', remember);
    return () => hot.off('vite:beforeFullReload', remember);
  }, [videoRef, videoId, source, defaultAutoplay]);

  const handleCanPlay = (event: SyntheticEvent<HTMLVideoElement>) => {
    const video = event.currentTarget;
    if (autoplayVersion.current === streamVersion) {
      return;
    }
    autoplayVersion.current = streamVersion;
    const wanted = pausedIntentRef.current === null ? defaultAutoplay : !pausedIntentRef.current;
    if (!wanted || !video.paused || video.ended) {
      return;
    }
    void video.play().catch(() => undefined);
  };

  return {
    /** The value of the video's `autoplay` attribute. */
    autoPlay: pausedIntent === null ? defaultAutoplay : !pausedIntent,
    /** Records that the viewer wants the video playing or paused. */
    setPlaybackPaused,
    handleCanPlay,
  };
}
