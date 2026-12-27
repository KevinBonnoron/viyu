import { ApiError, MAX_REFUSALS } from '../src/lib/api-error';
import { deliver } from '../src/lib/deliver';
import { expect, test } from 'bun:test';

const failing = (...failures: unknown[]) => {
  const attempts = { count: 0 };
  const send = async () => {
    const failure = failures[attempts.count++];
    if (failure) {
      throw failure;
    }
  };
  return { attempts, send };
};

test('a request that did not get through is sent again until it does', async () => {
  const { attempts, send } = failing(new TypeError('offline'), new ApiError('SHUTTING_DOWN', 503));
  await deliver(send, new AbortController().signal, 1);
  expect(attempts.count).toBe(3);
});

test('a refusal is reported at once', async () => {
  const refusal = new ApiError('SOURCE_VIDEO_UNAVAILABLE', 404);
  const { attempts, send } = failing(refusal, refusal);
  await expect(deliver(send, new AbortController().signal, 1)).rejects.toBe(refusal);
  expect(attempts.count).toBe(1);
});

test('a server out of reach is waited for, one that keeps failing is reported', async () => {
  const offline = failing(...Array(12).fill(new TypeError('offline')));
  await deliver(offline.send, new AbortController().signal, 0);
  expect(offline.attempts.count).toBe(13);

  const failure = new ApiError('SOURCE_REQUEST_FAILED', 502);
  const broken = failing(...Array(20).fill(failure));
  await expect(deliver(broken.send, new AbortController().signal, 0)).rejects.toBe(failure);
  expect(broken.attempts.count).toBe(MAX_REFUSALS + 1);
});

test('leaving the page stops the attempts', async () => {
  const controller = new AbortController();
  const { promise: failed, resolve } = Promise.withResolvers<void>();
  let attempts = 0;
  const delivery = deliver(
    async () => {
      attempts++;
      resolve();
      throw new TypeError('offline');
    },
    controller.signal,
    60_000,
  );
  await failed;
  controller.abort(new Error('left'));
  await expect(delivery).rejects.toThrow('left');
  expect(attempts).toBe(1);
});
