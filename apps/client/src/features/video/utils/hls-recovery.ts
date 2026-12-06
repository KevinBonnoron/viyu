/** What the player knows of a failure of the stream: its kind, whether hls.js gave up on it, and whether the server said the address is no longer known. */
export interface StreamFailure {
  kind: 'media' | 'network' | 'other';
  fatal: boolean;
  /** A resource of the stream is gone for good on the server (see `expiredResource`): the playlists in hand name addresses it no longer serves. */
  expired: boolean;
}

/**
 * - `ignore`: hls.js is still handling it.
 * - `media`: reattach the media element.
 * - `resume`: load again where it stopped, with the playlists in hand.
 * - `reload`: ask the server for the stream again (new playlists) after `delay` ms and carry on from the current position.
 * - `fail`: nothing more to try.
 */
export type RecoveryStep = 'ignore' | 'media' | 'resume' | 'reload' | 'fail';

export interface RecoveryAction {
  step: RecoveryStep;
  delay: number;
}

/** Playback has to move this far past a recovery before the next failure is given a new chance (seconds). */
const PROGRESS = 1;

/**
 * The wait before each successive resume or reload of one episode: the first is immediate (the server is up and only forgot
 * the addresses), the next ones give a server that is restarting time to come back.
 */
const BACKOFF = [0, 1000, 2000, 4000, 8000];

const RESOURCE_ROUTE = /\/api\/stream\/[^/?#]+\/resource\//;

/**
 * Whether a failed request says the server no longer serves the resource: the code of its answer, or, since hls.js does not
 * always hand over the body of a failed request, a 404/410 on a resource address of the stream (the manifest itself is
 * never one: refusing it means the video cannot be played).
 */
export function expiredResource({ status, url, code }: { status?: number; url?: string; code?: string }): boolean {
  return code === 'STREAM_RESOURCE_EXPIRED' || ((status === 404 || status === 410) && !!url && RESOURCE_ROUTE.test(url));
}

/**
 * Decides how a stream recovers. Every step is used a bounded number of times per failure episode, and an episode ends only
 * when playback has moved on after a recovery: a viewer who pauses and comes back any number of times in one session is
 * recovered each time, while a stream that cannot play at all runs out of steps and fails instead of looping.
 */
export class HlsRecovery {
  private media = false;
  private resumes = 0;
  private reloads = 0;
  /** Where playback was when the last step was taken; -1 when no episode is open. */
  private at = -1;

  public next(failure: StreamFailure, position: number): RecoveryAction {
    const action = this.decide(failure);
    if (action.step !== 'ignore' && action.step !== 'fail') {
      this.at = position;
    }
    return action;
  }

  /** Playback is at `position`: closes the episode once it has moved on from where the recovery started. */
  public progress(position: number) {
    if (this.at < 0) {
      return;
    }
    if (position < this.at) {
      this.at = position;
    } else if (position - this.at >= PROGRESS) {
      this.reset();
    }
  }

  public reset() {
    this.media = false;
    this.resumes = 0;
    this.reloads = 0;
    this.at = -1;
  }

  private resume(): RecoveryAction | undefined {
    return this.resumes < BACKOFF.length ? { step: 'resume', delay: BACKOFF[this.resumes++] } : undefined;
  }

  private reload(): RecoveryAction | undefined {
    return this.reloads < BACKOFF.length ? { step: 'reload', delay: BACKOFF[this.reloads++] } : undefined;
  }

  private decide({ kind, fatal, expired }: StreamFailure): RecoveryAction {
    if (kind === 'network' && expired) {
      // Resuming with the same playlists would ask for the same addresses again: only new playlists help, and the
      // server says so before hls.js has exhausted its retries.
      return this.reload() ?? { step: fatal ? 'fail' : 'ignore', delay: 0 };
    }
    if (!fatal) {
      return { step: 'ignore', delay: 0 };
    }
    if (kind === 'media' && !this.media) {
      this.media = true;
      return { step: 'media', delay: 0 };
    }
    if (kind === 'network') {
      // In place first, which keeps what is buffered playing; a new stream only once that keeps failing.
      return this.resume() ?? this.reload() ?? { step: 'fail', delay: 0 };
    }
    return { step: 'fail', delay: 0 };
  }
}
