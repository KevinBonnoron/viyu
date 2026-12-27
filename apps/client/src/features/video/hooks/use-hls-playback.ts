import Hls, { type ErrorData } from 'hls.js';
import { type RefObject, useEffect, useRef, useState } from 'react';
import { type AudioOption, audioTrackIndex, audioTrackOptions, originalAudioTrackIndex } from '@/features/video/utils/audio-tracks';
import { LockedLevelFailures, playbackLevel, resolution } from '@/features/video/utils/hls-levels';
import { expiredResource, HlsRecovery, type StreamFailure } from '@/features/video/utils/hls-recovery';
import { type ApiError, apiErrorFrom, isTemporary } from '@/lib/api-error';
import { apiUrl, pb } from '@/lib/pocketbase';

// The body a failed request answered with. hls.js does not hand it over (a failed response carries only the status), so it
// is read from the request, whose body is text or, for media segments, an ArrayBuffer: reading `responseText` of the
// latter throws.
function responseText(details: unknown): string {
  if (!(details instanceof XMLHttpRequest)) {
    return '';
  }
  if (details.responseType === '' || details.responseType === 'text') {
    return details.responseText;
  }
  return details.response instanceof ArrayBuffer ? new TextDecoder().decode(details.response.slice(0, 4096)) : '';
}

function streamFailure(data: ErrorData): ApiError | undefined {
  const status = data.response?.code;
  if (!status || status < 400) {
    return undefined;
  }
  const text = responseText(data.networkDetails);
  let body: unknown = null;
  try {
    body = text ? JSON.parse(text) : null;
  } catch {
    body = null;
  }
  return apiErrorFrom(status, body);
}

/** The manifest is only answered once the server found it, and it makes several attempts. */
const MANIFEST_LOAD_POLICY = {
  default: { maxTimeToFirstByteMs: Number.POSITIVE_INFINITY, maxLoadTimeMs: 120_000, timeoutRetry: null, errorRetry: null },
};

function isStreamRequest(url: string): boolean {
  return url.startsWith(apiUrl('/api/stream/'));
}

const BANDWIDTH_KEY = 'viyu.bandwidth';
/** A stream never starts above what this carries, whatever was measured last: the network may be another one by now. */
const MAX_STARTING_BANDWIDTH = 6_000_000;

/** The bandwidth the last playback measured on this device, in bits per second. */
function measuredBandwidth(): number | undefined {
  try {
    const stored = Number(localStorage.getItem(BANDWIDTH_KEY));
    return stored > 0 ? Math.min(stored, MAX_STARTING_BANDWIDTH) : undefined;
  } catch {
    return undefined;
  }
}

function failureKind({ type, details }: ErrorData): StreamFailure['kind'] {
  // hls.js files a manifest it cannot read under network errors, but loading it again gives the same one.
  if (details === Hls.ErrorDetails.MANIFEST_PARSING_ERROR) {
    return 'other';
  }
  return type === Hls.ErrorTypes.MEDIA_ERROR ? 'media' : type === Hls.ErrorTypes.NETWORK_ERROR ? 'network' : 'other';
}

export function useHlsPlayback({
  videoRef,
  url,
  version,
  quality,
  audioLanguage,
  originalLanguage,
  resumeAt,
  onFatal,
  onReload,
}: {
  videoRef: RefObject<HTMLVideoElement | null>;
  url: string | undefined;
  version: number;
  quality: string;
  audioLanguage: string;
  originalLanguage: string;
  resumeAt: RefObject<number>;
  /** The video cannot be played, or not by this browser; what may still be recovered is only loading. */
  onFatal: (failure: ApiError | undefined) => void;
  onReload: () => void;
}) {
  const engine = useRef<Hls | null>(null);
  const selectedQuality = useRef(quality);
  const selectedAudio = useRef(audioLanguage);
  const original = useRef(originalLanguage);
  const fatal = useRef(onFatal);
  const reload = useRef(onReload);
  const recovery = useRef(new HlsRecovery());
  const reloadedStream = useRef(false);
  const [qualities, setQualities] = useState<number[]>([]);
  const [actualQuality, setActualQuality] = useState<number | null>(null);
  const [audioTracks, setAudioTracks] = useState<AudioOption[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    fatal.current = onFatal;
    reload.current = onReload;
  }, [onFatal, onReload]);
  useEffect(() => {
    selectedQuality.current = quality;
    const hls = engine.current;
    if (hls?.levels.length) {
      const level = quality === 'auto' ? -1 : playbackLevel(hls.levels, quality);
      if (quality === 'auto' || level >= 0) {
        hls.currentLevel = level;
      }
    }
  }, [quality]);
  useEffect(() => {
    selectedAudio.current = audioLanguage;
    original.current = originalLanguage;
    const hls = engine.current;
    if (hls) {
      const index = audioLanguage === 'original' ? originalAudioTrackIndex(hls.audioTracks, originalLanguage) : audioTrackIndex(hls.audioTracks, audioLanguage);
      if (index >= 0 && index !== hls.audioTrack) {
        hls.audioTrack = index;
      }
      setAudioTracks(audioTrackOptions(hls.audioTracks, originalLanguage, hls.audioTrack));
    }
  }, [audioLanguage, originalLanguage]);

  useEffect(() => {
    const video = videoRef.current;
    setActualQuality(null);
    setQualities([]);
    setAudioTracks([]);
    if (!url || !video) {
      return;
    }
    if (!reloadedStream.current) {
      recovery.current.reset();
    }
    reloadedStream.current = false;
    let active = true;
    setLoading(true);
    // hls.js (MSE) is the only path: a native HLS player (Safari) loads its manifest and segments without any way to set an
    // `Authorization` header, and the stream routes accept nothing else. A browser without MSE cannot play the stream.
    if (!Hls.isSupported()) {
      setLoading(false);
      fatal.current(undefined);
      return;
    }
    const authorize = (requestUrl: string, headers: Headers) => {
      if (isStreamRequest(requestUrl)) {
        headers.set('Authorization', `Bearer ${pb.authStore.token}`);
      }
      return headers;
    };
    const bandwidth = measuredBandwidth();
    const hls = new Hls({
      autoStartLoad: false,
      manifestLoadPolicy: MANIFEST_LOAD_POLICY,
      // Without a measure hls.js plays nothing before it loaded a test segment, then the playlists of a second level.
      ...(bandwidth ? { abrEwmaDefaultEstimate: bandwidth, testBandwidth: false } : {}),
      capLevelToPlayerSize: false,
      // Without it hls.js drops a forced level back to automatic switching on the first level-switching error.
      preserveManualLevelOnError: true,
      audioPreference: original.current ? { lang: original.current } : undefined,
      xhrSetup: (xhr, requestUrl) => {
        if (isStreamRequest(requestUrl)) {
          xhr.setRequestHeader('Authorization', `Bearer ${pb.authStore.token}`);
        }
      },
      fetchSetup: (context, init) => new Request(context.url, { ...init, headers: authorize(context.url, new Headers(init?.headers)) }),
    });
    engine.current = hls;
    const selectAudio = () => {
      if (!active) {
        return;
      }
      const index =
        selectedAudio.current === 'original'
          ? originalAudioTrackIndex(hls.audioTracks, original.current)
          : audioTrackIndex(hls.audioTracks, selectedAudio.current);
      if (index >= 0 && hls.audioTrack !== index) {
        hls.audioTrack = index;
      }
      setAudioTracks(audioTrackOptions(hls.audioTracks, original.current, hls.audioTrack));
    };
    hls.on(Hls.Events.AUDIO_TRACKS_UPDATED, selectAudio);
    hls.on(Hls.Events.AUDIO_TRACK_SWITCHED, () => {
      if (active) {
        setAudioTracks(audioTrackOptions(hls.audioTracks, original.current, hls.audioTrack));
      }
    });
    hls.on(Hls.Events.MANIFEST_PARSED, () => {
      if (!active) {
        return;
      }
      setQualities([...new Set(hls.levels.map(resolution).filter((height) => height > 0))].sort((a, b) => b - a));
      const level = playbackLevel(hls.levels, selectedQuality.current);
      if (level < 0) {
        setLoading(false);
        fatal.current(undefined);
        return;
      }
      hls.startLevel = selectedQuality.current === 'auto' ? -1 : level;
      hls.currentLevel = selectedQuality.current === 'auto' ? -1 : level;
      selectAudio();
      // With no position to resume, let hls.js choose: the start of a VOD, the live edge of a stream.
      hls.startLoad(resumeAt.current > 0 ? resumeAt.current : -1);
      setLoading(false);
    });
    hls.on(Hls.Events.FRAG_CHANGED, (_, data) => {
      if (active) {
        const level = hls.levels[data.frag.level];
        const height = level ? resolution(level) : 0;
        setActualQuality(height > 0 ? height : null);
      }
    });
    const lockedFailures = new LockedLevelFailures();
    hls.on(Hls.Events.FRAG_BUFFERED, (_, data) => {
      lockedFailures.loaded(data.frag);
      try {
        localStorage.setItem(BANDWIDTH_KEY, String(Math.round(hls.bandwidthEstimate)));
      } catch {
        // The next playback measures the bandwidth again.
      }
    });
    // Outlives the engine: a reload makes a new one for the same viewing, and an engine that failed again right after
    // would otherwise start over with every step available.
    const failures = recovery.current;
    const seeking = () => failures.seek(video.currentTime);
    const progress = () => {
      if (video.seeking || video.paused || video.ended) {
        seeking();
      } else {
        failures.progress(video.currentTime);
      }
    };
    video.addEventListener('seeking', seeking);
    video.addEventListener('timeupdate', progress);
    let reloading = false;
    let failed = false;
    let timer: number | undefined;
    const later = (delay: number, action: () => void) => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        if (active) {
          action();
        }
      }, delay);
    };
    const recover = (problem: StreamFailure, failure?: ApiError) => {
      const { step, delay } = failures.next(problem, video.currentTime);
      switch (step) {
        case 'ignore':
          return;
        case 'media':
          hls.recoverMediaError();
          return;
        case 'resume':
          later(delay, () => {
            if (hls.levels.length === 0) {
              hls.loadSource(url);
            } else {
              hls.startLoad();
            }
          });
          return;
        case 'reload':
          // What this engine still reports is of no use once a new stream is asked for.
          reloading = true;
          hls.stopLoad();
          later(delay, () => {
            reloadedStream.current = true;
            reload.current();
          });
          return;
        case 'fail':
          failed = true;
          window.clearTimeout(timer);
          hls.stopLoad();
          setLoading(false);
          video.pause();
          fatal.current(failure);
      }
    };
    // hls.js only logs an error of the element itself, which plays nothing more until the media is attached again.
    const elementFailed = () => {
      if (!reloading && !failed && video.getAttribute('src')) {
        recover({ kind: 'media', fatal: true, expired: false });
      }
    };
    video.addEventListener('error', elementFailed);
    hls.on(Hls.Events.ERROR, (_, data) => {
      if (!active || reloading || failed) {
        return;
      }
      const failure = streamFailure(data);
      const expired = expiredResource({
        status: data.response?.code,
        url: data.frag?.url ?? data.context?.url ?? data.url,
        code: failure?.code,
      });
      // hls.js keeps a locked level after its fragments ran out of retries and tries it again, reporting each round as non-fatal:
      // counted, those rounds become a failure for the bounded recovery steps. The locked level itself is never replaced.
      const lockedLevelFailing = !expired && !data.fatal && data.levelRetry === true && !hls.autoLevelEnabled && lockedFailures.failed(hls.manualLevel);
      const refused = data.details === Hls.ErrorDetails.MANIFEST_LOAD_ERROR && failure ? (isTemporary(failure) ? 'for-now' : 'for-good') : undefined;
      recover({ kind: failureKind(data), fatal: data.fatal || lockedLevelFailing, expired, answered: failure !== undefined, refused }, failure);
    });
    hls.attachMedia(video);
    hls.loadSource(url);
    return () => {
      active = false;
      window.clearTimeout(timer);
      video.removeEventListener('timeupdate', progress);
      video.removeEventListener('seeking', seeking);
      video.removeEventListener('error', elementFailed);
      if (engine.current === hls) {
        engine.current = null;
      }
      hls.destroy();
    };
  }, [url, version, videoRef, resumeAt]);

  return { qualities, actualQuality, audioTracks, loading };
}
