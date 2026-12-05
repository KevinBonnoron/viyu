import type { LoadSubsetOptions } from '@tanstack/react-db';
import { shareSubsets } from '../src/lib/shared-subsets';
import { afterEach, beforeEach, expect, test, vi } from 'bun:test';

/** A sync config that counts what the adapter is asked; `sync` is called the way TanStack DB calls it. */
function adapter() {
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
    0,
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

test('cleanup forgets the loaded subsets and reaches the adapter', () => {
  const { counts, load, cleanup } = adapter();
  load({ limit: 1 });
  cleanup?.();
  load({ limit: 1 });
  expect(counts.loads).toBe(2);
  expect(counts.cleanups).toBe(1);
});
