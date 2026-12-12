export interface LevelShape {
  width: number;
  height: number;
  frameRate: number;
  bitrate: number;
}

/** Level-switching errors (retries exhausted) a locked level may cause before it counts as a failure. */
const LOCKED_LEVEL_FAILURES = 2;

export function resolution(level: LevelShape): number {
  return level.width > 0 ? Math.min(level.width, level.height) : level.height;
}

export function playbackLevel(levels: readonly LevelShape[], quality: string): number {
  const limit = quality === 'auto' ? Number.POSITIVE_INFINITY : Number(quality);
  const available = levels.map((level, index) => ({ level, index, height: resolution(level) })).filter(({ height }) => height > 0);
  const belowLimit = available.filter(({ height }) => height <= limit);
  const candidates = belowLimit.length ? belowLimit : available.filter(({ height }) => height === Math.min(...available.map((item) => item.height)));
  candidates.sort((a, b) => b.height - a.height || b.level.frameRate - a.level.frameRate || b.level.bitrate - a.level.bitrate);
  return candidates[0]?.index ?? -1;
}

/**
 * hls.js keeps a locked level after a failed fragment and tries it again, forever, as non-fatal errors. This counts those
 * errors per level so the player can report them as a failure.
 */
export class LockedLevelFailures {
  private level = -1;
  private count = 0;

  /** Whether the locked level has failed often enough, without a fragment loading in between, to count as a failure. */
  public failed(level: number): boolean {
    if (level !== this.level) {
      this.level = level;
      this.count = 0;
    }
    this.count += 1;
    if (this.count < LOCKED_LEVEL_FAILURES) {
      return false;
    }
    this.count = 0;
    return true;
  }

  /** Only a video fragment of the level that failed shows it loads again: audio and other levels buffer regardless. */
  public loaded(fragment: { type: string; level: number }) {
    if (fragment.type === 'main' && fragment.level === this.level) {
      this.count = 0;
    }
  }
}
