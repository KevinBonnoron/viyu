import { useCallback, useEffect, useRef, useState } from 'react';
import { resumeStart } from '@/features/video/utils/playback-checkpoint';
import { playbackPositionKey } from '@/features/video/utils/playback-position';
import { useVideoHistory } from '@/hooks/useVideoStatuses';
import { useAuth } from '@/providers/auth-provider';
import type { VideoResult, WatchHistoryRecord } from '@/types';

/**
 * Where playback of a video starts, decided once its duration and the account's history row are known: a start time shared
 * in the link wins, then the position this device remembered if it is newer than the history row, then the row's own
 * position. A stream has nothing to resume: it always starts at its live edge.
 */
export function useResumePosition({ videoId, startAt, video }: { videoId: string; startAt?: number; video: Pick<VideoResult, 'duration' | 'live'> | null }) {
  const { user } = useAuth();
  const { row, isReady, isError } = useVideoHistory(videoId);
  /** The position to seek to when the media is ready; 0 once applied. */
  const resumeAt = useRef(0);
  /** The history row as it was when the position was decided: the baseline the playback checkpoints add their watch time to. */
  const initialRow = useRef<WatchHistoryRecord | undefined>(undefined);
  const initialized = useRef(false);
  /** The position was decided for a stream: the record may still be about to say that it ended. */
  const decidedLive = useRef(false);
  const opened = useRef(false);
  const [resumePosition, setResumePosition] = useState(0);
  const [ready, setReady] = useState(false);
  const live = !!video?.live;

  useEffect(() => {
    if (!user || !video || (!isReady && !isError)) {
      return;
    }
    if (initialized.current && (!decidedLive.current || video.live || opened.current)) {
      return;
    }
    initialRow.current = row;
    let position = Math.max(0, row?.position || 0);
    try {
      const saved = JSON.parse(localStorage.getItem(playbackPositionKey(user.id, videoId)) ?? 'null');
      if (
        saved &&
        Number.isFinite(saved.position) &&
        saved.position >= 0 &&
        Number.isFinite(saved.savedAt) &&
        saved.savedAt > (Date.parse(row?.watched_at ?? '') || 0)
      ) {
        position = saved.position;
      }
    } catch {
      // Server history remains available if local storage is unavailable or invalid.
    }
    position = resumeStart(position, video.duration || row?.expand?.video?.duration || 0);
    if (startAt != null) {
      position = startAt;
    }
    if (video.live) {
      position = 0;
    }
    resumeAt.current = position;
    setResumePosition(position);
    initialized.current = true;
    decidedLive.current = !!video.live;
    setReady(true);
  }, [user, videoId, video, row, isReady, isError, startAt]);

  /** Asks for playback to continue from `seconds` (a retried stream, a seek before the media is ready). */
  const moveTo = useCallback((seconds: number) => {
    decidedLive.current = false;
    resumeAt.current = seconds;
    setResumePosition(seconds);
  }, []);

  // The position may have been decided from the stored record, before the details said that the video is a stream.
  useEffect(() => {
    if (live && initialized.current) {
      moveTo(0);
      decidedLive.current = true;
    }
  }, [live, moveTo]);

  /** Seeks a media whose metadata just loaded to the pending position, once. */
  const applyTo = useCallback((media: HTMLVideoElement) => {
    opened.current = true;
    if (resumeAt.current > 0 && Number.isFinite(media.duration)) {
      media.currentTime = Math.min(resumeAt.current, Math.max(0, media.duration - 0.1));
      resumeAt.current = 0;
    }
  }, []);

  return { resumeAt, resumePosition, ready, initialRow, moveTo, applyTo };
}
