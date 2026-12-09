import { buildVideoStatuses, resumeProgress } from '../src/lib/video-status';
import { expect, test } from 'bun:test';

const history = (video: string, fields: Partial<{ watched: boolean; position: number }> = {}) => ({
  video,
  watched: false,
  position: 0,
  ...fields,
});

test('a video the account never met has no status', () => {
  expect(buildVideoStatuses([], []).size).toBe(0);
});

test('a watched row is watched and has nothing to resume', () => {
  const status = buildVideoStatuses([history('v1', { watched: true, position: 580 })], []).get('v1');
  expect(status).toEqual({ watched: true, position: undefined });
});

test('an unfinished video reports where to resume from', () => {
  const status = buildVideoStatuses([history('v1', { position: 150 })], []).get('v1');
  expect(status?.watched).toBe(false);
  expect(status?.position).toBe(150);
});

test('no position means nothing to resume', () => {
  expect(buildVideoStatuses([history('v2', { position: 0 })], []).get('v2')?.position).toBeUndefined();
  expect(buildVideoStatuses([history('v3', { position: Number.NaN })], []).get('v3')?.position).toBeUndefined();
});

test('the progress is the position against the duration of the video shown', () => {
  const status = buildVideoStatuses([history('v1', { position: 150 })], []).get('v1');
  expect(resumeProgress(status, 600)).toBe(0.25);
  expect(resumeProgress(status, 100)).toBe(1);
  expect(resumeProgress(status, 0)).toBeUndefined();
  expect(resumeProgress(undefined, 600)).toBeUndefined();
});

test('a manual mark is watched without playback', () => {
  expect(buildVideoStatuses([history('v1', { watched: true })], []).get('v1')?.watched).toBe(true);
});

test('a reaction joins the history of the same video, or stands alone', () => {
  const statuses = buildVideoStatuses(
    [history('v1', { position: 150 })],
    [
      { video: 'v1', reaction: 'like' },
      { video: 'v2', reaction: 'not_interested' },
    ],
  );
  expect(statuses.get('v1')).toEqual({ watched: false, position: 150, reaction: 'like' });
  expect(statuses.get('v2')).toEqual({ watched: false, reaction: 'not_interested' });
});
