import { expiredResource, HlsRecovery, type StreamFailure, streamRestartPosition } from '../src/features/video/utils/hls-recovery';
import { expect, test } from 'bun:test';

const expired: StreamFailure = { kind: 'network', fatal: false, expired: true };
const expiredFatal: StreamFailure = { ...expired, fatal: true };
const network: StreamFailure = { kind: 'network', fatal: true, expired: false };
const media: StreamFailure = { kind: 'media', fatal: true, expired: false };

const steps = (recovery: HlsRecovery, failure: StreamFailure, position: number, count: number) =>
  Array.from({ length: count }, () => recovery.next(failure, position).step);

test('a resource address of the stream that is gone is recognised from what hls.js exposes', () => {
  const resource = 'https://viyu.test/api/stream/abc/resource/s.token?platform=twitch';
  expect(expiredResource({ status: 404, url: resource })).toBe(true);
  expect(expiredResource({ status: 410, url: '/api/stream/abc/resource/0f3a' })).toBe(true);
  expect(expiredResource({ status: 500, url: resource, code: 'STREAM_RESOURCE_EXPIRED' })).toBe(true);
  expect(expiredResource({ code: 'STREAM_RESOURCE_EXPIRED' })).toBe(true);
});

test('what is not a resource of the stream is not an expired resource', () => {
  expect(expiredResource({ status: 404, url: 'https://viyu.test/api/stream/abc' })).toBe(false);
  expect(expiredResource({ status: 404, url: 'https://cdn.test/seg.ts' })).toBe(false);
  expect(expiredResource({ status: 502, url: 'https://viyu.test/api/stream/abc/resource/s.t' })).toBe(false);
  expect(expiredResource({ status: 0, url: 'https://viyu.test/api/stream/abc/resource/s.t' })).toBe(false);
  expect(expiredResource({ status: 404 })).toBe(false);
});

test('an expired resource reloads the stream at once, before hls.js gives up on its own', () => {
  expect(new HlsRecovery().next(expired, 120)).toEqual({ step: 'reload', delay: 0 });
});

test('requests of one engine that failed together do not each reload', () => {
  // The player ignores an engine once it asked for a reload; a new engine that fails again is another reload, further away.
  const recovery = new HlsRecovery();
  expect(recovery.next(expired, 120)).toEqual({ step: 'reload', delay: 0 });
  expect(recovery.next(expiredFatal, 120)).toEqual({ step: 'reload', delay: 1000 });
});

test('addresses that keep expiring are asked again with a growing wait, then the stream fails', () => {
  const recovery = new HlsRecovery();
  const waits: number[] = [];
  let last = '';
  for (let i = 0; i < 9; i++) {
    const action = recovery.next(expiredFatal, 120);
    last = action.step;
    if (action.step === 'reload') {
      waits.push(action.delay);
    }
    recovery.progress(120.5); // not enough playback to count
  }
  expect(waits).toEqual([0, 1000, 2000, 4000, 8000, 15_000, 30_000, 30_000]);
  expect(last).toBe('fail');
});

test('a manifest that cannot be fetched while the server restarts is retried in place with a growing wait', () => {
  const recovery = new HlsRecovery();
  expect(recovery.next(expired, 120)).toEqual({ step: 'reload', delay: 0 });
  expect(recovery.next(network, 120)).toEqual({ step: 'resume', delay: 0 });
  expect(recovery.next(network, 120)).toEqual({ step: 'resume', delay: 1000 });
  expect(recovery.next(network, 120)).toEqual({ step: 'resume', delay: 2000 });
});

test('every pause of a long session is recovered once playback moved on', () => {
  const recovery = new HlsRecovery();
  let position = 0;
  for (let pause = 0; pause < 20; pause++) {
    position += 300;
    expect(recovery.next(expired, position)).toEqual({ step: 'reload', delay: 0 });
    recovery.progress(position + 0.4);
    recovery.progress(position + 1);
  }
});

test('a failure after the recovery played is a new episode', () => {
  const recovery = new HlsRecovery();
  expect(recovery.next(network, 10).step).toBe('resume');
  recovery.progress(11.2);
  expect(recovery.next(network, 11.2).step).toBe('resume');
});

test('a server out of reach is waited for without ever failing', () => {
  const recovery = new HlsRecovery();
  const resumes = Array.from({ length: 5 }, () => recovery.next(network, 10));
  expect(resumes.map(({ step, delay }) => `${step}:${delay}`)).toEqual(['resume:0', 'resume:1000', 'resume:2000', 'resume:4000', 'resume:8000']);
  expect(new Set(steps(recovery, network, 10, 100))).toEqual(new Set(['reload']));
  expect(recovery.next(network, 10).delay).toBe(30_000);
});

test('a long outage leaves the attempts of a server that answers again', () => {
  const recovery = new HlsRecovery();
  steps(recovery, network, 10, 50);
  expect(recovery.next({ ...network, answered: true }, 10).step).toBe('reload');
});

test('a server that keeps answering that it could not makes the stream fail', () => {
  const recovery = new HlsRecovery();
  expect(steps(recovery, { ...network, answered: true }, 10, 14)).toEqual([...Array(5).fill('resume'), ...Array(8).fill('reload'), 'fail']);
});

test('an outage during which playback goes on never exhausts the steps', () => {
  const recovery = new HlsRecovery();
  let position = 50;
  for (let second = 0; second < 60; second++) {
    expect(recovery.next(network, position).step).toBe('resume');
    position += 1;
    recovery.progress(position);
  }
});

test('non-fatal errors that are not an expired resource are left to hls.js', () => {
  const recovery = new HlsRecovery();
  expect(recovery.next({ kind: 'network', fatal: false, expired: false }, 5).step).toBe('ignore');
  expect(recovery.next({ kind: 'media', fatal: false, expired: false }, 5).step).toBe('ignore');
});

test('what this browser cannot play is given a few new streams, then fails', () => {
  expect(steps(new HlsRecovery(), media, 5, 5)).toEqual(['media', 'reload', 'reload', 'reload', 'fail']);
  expect(steps(new HlsRecovery(), { kind: 'other', fatal: true, expired: false }, 5, 4)).toEqual(['reload', 'reload', 'reload', 'fail']);
});

test('a stream that does not exist fails at once', () => {
  expect(new HlsRecovery().next({ ...network, refused: 'for-good' }, 0)).toEqual({ step: 'fail', delay: 0 });
});

test('a stream the server could not find is asked for again after a pause, a bounded number of times', () => {
  const recovery = new HlsRecovery();
  const refused: StreamFailure = { ...network, answered: true, refused: 'for-now' };
  expect(recovery.next(refused, 0)).toEqual({ step: 'reload', delay: 5000 });
  expect(steps(recovery, refused, 0, 8)).toEqual([...Array(7).fill('reload'), 'fail']);
});

test('seeking back moves the point playback has to pass', () => {
  const recovery = new HlsRecovery();
  expect(recovery.next(media, 600).step).toBe('media');
  recovery.progress(30); // the viewer went back
  recovery.progress(31.5);
  expect(recovery.next(media, 31.5).step).toBe('media');
});

test('a new video starts with every step available', () => {
  const recovery = new HlsRecovery();
  steps(recovery, expiredFatal, 10, 5);
  recovery.reset();
  expect(recovery.next(expired, 0)).toEqual({ step: 'reload', delay: 0 });
});

test('consecutive VOD reloads keep the position until it has been restored', () => {
  let pending = streamRestartPosition(false, 0, 120);
  for (let reload = 0; reload < 5; reload++) {
    pending = streamRestartPosition(false, pending, 0);
    expect(pending).toBe(120);
  }
});

test('a VOD reload after restoration uses the current playback position', () => {
  expect(streamRestartPosition(false, 0, 180)).toBe(180);
});

test('live reloads discard both pending and current playback positions', () => {
  expect(streamRestartPosition(true, 120, 180)).toBe(0);
});

test('restoring a saved position does not renew the recovery budget', () => {
  const recovery = new HlsRecovery();
  expect(recovery.next(network, 0)).toEqual({ step: 'resume', delay: 0 });
  recovery.seek(120);
  recovery.progress(120);
  expect(recovery.next(network, 120)).toEqual({ step: 'resume', delay: 1000 });
});

test('recovery requires playback beyond the restored position before granting new retries', () => {
  const recovery = new HlsRecovery();
  recovery.next(network, 0);
  recovery.seek(120);
  recovery.progress(120.5);
  expect(recovery.next(network, 120.5)).toEqual({ step: 'resume', delay: 1000 });
  recovery.progress(121.5);
  expect(recovery.next(network, 121.5)).toEqual({ step: 'resume', delay: 0 });
});

test('seeking forwards cannot revive an exhausted recovery budget', () => {
  const recovery = new HlsRecovery();
  const answered = { ...network, answered: true };
  steps(recovery, answered, 0, 13);
  recovery.seek(120);
  recovery.progress(120);
  expect(recovery.next(answered, 120)).toEqual({ step: 'fail', delay: 0 });
});
