import type { LoadSubsetOptions } from '@tanstack/react-db';
import { shareSubsets } from '../src/lib/shared-subsets';
import { afterEach, beforeEach, expect, test, vi } from 'bun:test';

function adapter(releaseDelay = 0, revalidate?: () => Promise<unknown>) {
  const counts = { loads: 0, unloads: 0, cleanups: 0 };
  const config = shareSubsets(
    {
      sync: {
        sync: (_params: unknown) => ({
          loadSubset: (_options: LoadSubsetOptions) => {
            counts.loads++;
            return true as const;
          },
          unloadSubset: (_options: LoadSubsetOptions) => {
            counts.unloads++;
          },
          cleanup: () => {
            counts.cleanups++;
          },
        }),
      },
    },
    releaseDelay,
    revalidate,
  );
  const started = config.sync.sync({} as never);
  if (typeof started !== 'object' || !started.loadSubset || !started.unloadSubset) {
    throw new Error('the wrapped sync lost its subset loader');
  }
  return { counts, load: started.loadSubset, unload: started.unloadSubset, cleanup: started.cleanup };
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

test('identical demands share one load, whichever query asks', () => {
  const { counts, load } = adapter();
  load({ limit: 36 });
  load({ limit: 36, signal: new AbortController().signal });
  load({ limit: 36 });
  expect(counts.loads).toBe(1);
});

test('demands that differ in window are loaded separately', () => {
  const { counts, load } = adapter();
  load({ limit: 36 });
  load({ limit: 37 });
  load({ limit: 36, offset: 36 });
  expect(counts.loads).toBe(3);
});

test('a forced reload goes to the adapter', () => {
  const { counts, load } = adapter();
  load({ limit: 36 });
  load({ limit: 36, refetch: true });
  expect(counts.loads).toBe(2);
});

test('the adapter subset is released after its last holder, and is then loaded again', () => {
  const { counts, load, unload } = adapter();
  const first: LoadSubsetOptions = { limit: 1 };
  const second: LoadSubsetOptions = { limit: 1 };
  load(first);
  load(second);
  unload(first);
  vi.runAllTimers();
  expect(counts.unloads).toBe(0);
  unload(second);
  vi.runAllTimers();
  expect(counts.unloads).toBe(1);
  load({ limit: 1 });
  expect(counts.loads).toBe(2);
});

test('a demand that comes back before the release reuses the loaded subset', () => {
  const { counts, load, unload } = adapter();
  const first: LoadSubsetOptions = { limit: 1 };
  load(first);
  unload(first);
  load({ limit: 1 });
  vi.runAllTimers();
  expect(counts.loads).toBe(1);
  expect(counts.unloads).toBe(0);
});

test('coming back to retained subsets reloads the collection once, behind the rows it gives back', async () => {
  let reloads = 0;
  const { counts, load, unload } = adapter(60_000, async () => {
    reloads++;
  });
  const first: LoadSubsetOptions = { limit: 1 };
  const second: LoadSubsetOptions = { limit: 2 };
  load(first);
  load(second);
  load({ limit: 1 });
  vi.advanceTimersByTime(1000);
  expect(reloads).toBe(0);
  const other: LoadSubsetOptions = { limit: 3 };
  load(other);
  unload(second);
  unload(other);
  load({ limit: 2 });
  load({ limit: 3 });
  vi.advanceTimersByTime(1000);
  expect(reloads).toBe(1);
  expect(counts).toMatchObject({ loads: 3, unloads: 0 });
});

test('a reload that fails is tried again while a subset is held, and no longer', async () => {
  let reloads = 0;
  let failing = true;
  const { load, unload, cleanup } = adapter(60_000, async () => {
    reloads++;
    if (failing) {
      throw new Error('offline');
    }
  });
  const settle = async () => {
    for (let turn = 0; turn < 5; turn++) {
      await Promise.resolve();
    }
  };
  const comeBack = async (previous: LoadSubsetOptions) => {
    unload(previous);
    const back: LoadSubsetOptions = { limit: 1 };
    load(back);
    vi.advanceTimersByTime(0);
    await settle();
    return back;
  };
  const first: LoadSubsetOptions = { limit: 1 };
  load(first);
  let held = await comeBack(first);
  expect(reloads).toBe(1);
  failing = false;
  vi.advanceTimersByTime(15_000);
  await settle();
  expect(reloads).toBe(2);
  vi.advanceTimersByTime(15_000);
  expect(reloads).toBe(2);

  failing = true;
  held = await comeBack(held);
  expect(reloads).toBe(3);
  unload(held);
  vi.advanceTimersByTime(15_000);
  await settle();
  expect(reloads).toBe(4);
  vi.advanceTimersByTime(30_000);
  await settle();
  expect(reloads).toBe(4);

  held = await comeBack(held);
  expect(reloads).toBe(5);
  cleanup?.();
  vi.advanceTimersByTime(30_000);
  await settle();
  expect(reloads).toBe(5);
});

test('cleanup forgets the loaded subsets and reaches the adapter', () => {
  const { counts, load, cleanup } = adapter();
  load({ limit: 1 });
  cleanup?.();
  load({ limit: 1 });
  expect(counts.loads).toBe(2);
  expect(counts.cleanups).toBe(1);
});
