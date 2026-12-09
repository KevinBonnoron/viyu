import { audioPreservingRef } from '../src/features/video/utils/video-audio';
import { expect, test } from 'bun:test';

test('muted playback stays muted at its chosen volume across repeated stream replacements', () => {
  const reference: { current: { muted: boolean; volume: number } | null } = { current: null };
  const attach = audioPreservingRef(reference);
  attach({ muted: true, volume: 0.25 });
  for (let reload = 0; reload < 3; reload++) {
    attach(null);
    const replacement = { muted: false, volume: 1 };
    attach(replacement);
    expect(replacement.muted).toBe(true);
    expect(replacement.volume).toBe(0.25);
  }
});

test('the next reload preserves the latest sound choice, including an unmuted zero volume', () => {
  const reference: { current: { muted: boolean; volume: number } | null } = { current: null };
  const attach = audioPreservingRef(reference);
  const first = { muted: true, volume: 0.25 };
  attach(first);
  attach(null);
  const second = { muted: false, volume: 1 };
  attach(second);
  second.muted = false;
  second.volume = 0;
  attach(null);
  const third = { muted: true, volume: 1 };
  attach(third);
  expect(third.muted).toBe(false);
  expect(third.volume).toBe(0);
});
