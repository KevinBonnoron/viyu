import { ApiError, Patience } from './api-error';

const MAX_PAUSE_MS = 30_000;

function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const abort = () => {
      clearTimeout(timer);
      reject(signal.reason);
    };
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', abort);
      resolve();
    }, ms);
    signal.addEventListener('abort', abort, { once: true });
  });
}

/**
 * Hands the server a piece of work whose result arrives through PocketBase. The server retries the work itself: only a
 * request that did not get through is sent again. Rejects when the server refuses the work or keeps failing at it, or when
 * `signal` aborts.
 */
export async function deliver(send: () => Promise<unknown>, signal: AbortSignal, firstPause = 1000): Promise<void> {
  const patience = new Patience();
  for (let next = firstPause; ; next = Math.min(next * 2, MAX_PAUSE_MS)) {
    try {
      await send();
      return;
    } catch (failure) {
      signal.throwIfAborted();
      if (!patience.allows(failure)) {
        throw failure;
      }
      await pause(Math.max(next, failure instanceof ApiError ? failure.retryAfterMs : 0), signal);
    }
  }
}
