import { api } from './api';

const HINT_LIFETIME_MS = 5 * 60_000;
const hinted = new Map<string, number>();

/** Tells the server that a video is likely to be opened next, so what it plays from is found by then. */
export function hintVideo(videoId: string, source?: string): void {
  const key = `${source ?? ''}:${videoId}`;
  const now = Date.now();
  if (now - (hinted.get(key) ?? Number.NEGATIVE_INFINITY) < HINT_LIFETIME_MS) {
    return;
  }
  hinted.set(key, now);
  void api.videos.prepare(videoId, { source, hint: true }).catch(() => hinted.delete(key));
}
