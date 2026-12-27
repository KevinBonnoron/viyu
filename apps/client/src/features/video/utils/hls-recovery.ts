import { MAX_REFUSALS } from '@/lib/api-error';

export interface StreamFailure {
  kind: 'media' | 'network' | 'other';
  fatal: boolean;
  /** The server no longer serves a resource of the stream: the playlists in hand name addresses it forgot. */
  expired: boolean;
  /** The server answered that it could not serve the request; without an answer, it is out of reach. */
  answered?: boolean;
  /** The server answered that there is no stream to play: `for-now` once its own attempts failed, `for-good` when none can succeed. */
  refused?: 'for-now' | 'for-good';
}

/**
 * - `ignore`: hls.js is still handling it.
 * - `resume`: load again where it stopped, with the playlists in hand.
 * - `reload`: ask the server for the stream again (new playlists) and carry on from the current position.
 * - `fail`: waiting does not solve it, the viewer is told.
 */
export type RecoveryStep = 'ignore' | 'media' | 'resume' | 'reload' | 'fail';

export interface RecoveryAction {
  step: RecoveryStep;
  delay: number;
}

/** Playback has to move this far past a recovery before the next failure is given a new chance (seconds). */
const PROGRESS = 1;

/** The first wait is none (the server is up and only forgot the addresses); the next ones give a restarting server time to come back, the last one repeating. */
const BACKOFF = [0, 1000, 2000, 4000, 8000, 15_000, 30_000];
const MAX_RESUMES = 5;
/** New streams asked for when this browser cannot play what it receives. */
const MAX_BROKEN = 3;
/** The least wait after a refusal: the server just spent its own attempts. */
const REFUSED_PAUSE = 5000;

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
 * A server out of reach is waited for as long as it takes. What the server or the browser keeps failing at is tried a bounded
 * number of times per failure episode, and an episode ends only when playback has moved on after a recovery: a viewer who
 * pauses and comes back any number of times is recovered each time, while a stream that cannot play at all fails.
 */
export class HlsRecovery {
  private media = false;
  private resumes = 0;
  private reloads = 0;
  private refusals = 0;
  private broken = 0;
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
    this.refusals = 0;
    this.broken = 0;
    this.at = -1;
  }

  private resume(): RecoveryAction | undefined {
    return this.resumes < MAX_RESUMES ? { step: 'resume', delay: BACKOFF[this.resumes++] } : undefined;
  }

  private reload(answered: boolean, least = 0): RecoveryAction | undefined {
    if (answered && ++this.refusals > MAX_REFUSALS) {
      return undefined;
    }
    return { step: 'reload', delay: Math.max(least, BACKOFF[Math.min(this.reloads++, BACKOFF.length - 1)]) };
  }

  private decide({ kind, fatal, expired, answered = false, refused }: StreamFailure): RecoveryAction {
    if (refused) {
      return (refused === 'for-now' && this.reload(true, REFUSED_PAUSE)) || { step: 'fail', delay: 0 };
    }
    if (kind === 'network' && expired) {
      // Resuming with the same playlists would ask for the same addresses again: only new playlists help, and the
      // server says so before hls.js has exhausted its retries.
      return this.reload(true) ?? { step: fatal ? 'fail' : 'ignore', delay: 0 };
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
      return this.resume() ?? this.reload(answered) ?? { step: 'fail', delay: 0 };
    }
    return this.broken < MAX_BROKEN ? { step: 'reload', delay: BACKOFF[this.broken++] } : { step: 'fail', delay: 0 };
  }
}
