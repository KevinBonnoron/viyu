export interface StreamFailure {
  kind: 'media' | 'network' | 'other';
  fatal: boolean;
  /** The server no longer serves a resource of the stream: the playlists in hand name addresses it forgot. */
  expired: boolean;
}

/**
 * - `ignore`: hls.js is still handling it.
 * - `resume`: load again where it stopped, with the playlists in hand.
 * - `reload`: ask the server for the stream again (new playlists) and carry on from the current position.
 */
export type RecoveryStep = 'ignore' | 'media' | 'resume' | 'reload' | 'fail';

export interface RecoveryAction {
  step: RecoveryStep;
  delay: number;
}

/** Playback has to move this far past a recovery before the next failure is given a new chance (seconds). */
const PROGRESS = 1;

/** The first wait is none (the server is up and only forgot the addresses); the next ones give a restarting server time to come back. */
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

export function streamRestartPosition(live: boolean, pending: number, current: number): number {
  return live ? 0 : pending || current;
}

/**
 * Every step is used a bounded number of times per failure episode, and an episode ends only when playback has moved
 * on after a recovery: a viewer who pauses and comes back any number of times is recovered each time, while a stream
 * that cannot play at all runs out of steps and fails instead of looping.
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

  public seek(position: number) {
    if (this.at >= 0) {
      this.at = position;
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
