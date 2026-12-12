import { type LevelShape, LockedLevelFailures, playbackLevel } from '../src/features/video/utils/hls-levels';
import { expect, test } from 'bun:test';

const level = (height: number, bitrate = height * 1000, frameRate = 30): LevelShape => ({ width: Math.round((height * 16) / 9), height, frameRate, bitrate });

const ladder = [level(360), level(480), level(720), level(1080)];

test('a fixed quality picks the best level up to its limit', () => {
  expect(playbackLevel(ladder, '720')).toBe(2);
  expect(playbackLevel(ladder, '100')).toBe(0);
  expect(playbackLevel(ladder, 'auto')).toBe(3);
});

test('a locked level counts as failing on its second error without a fragment loading in between', () => {
  const failures = new LockedLevelFailures();
  expect(failures.failed(2)).toBe(false);
  expect(failures.failed(2)).toBe(true);
  expect(failures.failed(2)).toBe(false);
});

test('a fragment that loads clears the failures of the locked level', () => {
  const failures = new LockedLevelFailures();
  expect(failures.failed(2)).toBe(false);
  failures.loaded();
  expect(failures.failed(2)).toBe(false);
  expect(failures.failed(2)).toBe(true);
});

test('failures are counted per level', () => {
  const failures = new LockedLevelFailures();
  expect(failures.failed(2)).toBe(false);
  expect(failures.failed(1)).toBe(false);
  expect(failures.failed(1)).toBe(true);
});
