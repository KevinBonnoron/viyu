import { getLoadSubsetDemandKey, type LoadSubsetOptions, type SyncConfig } from '@tanstack/react-db';

/** How long a subset nobody asks for any more stays loaded: a live query that is rebuilt (a re-render, a remount) asks for it again at once. */
const RELEASE_DELAY_MS = 2000;

interface Shared {
  /** What the adapter loaded: the first demand, without the cancellation of its own query. */
  options: LoadSubsetOptions;
  result: true | Promise<void>;
  holders: number;
  release: ReturnType<typeof setTimeout> | undefined;
}

/** The identity of a demand; none when TanStack DB cannot hash it (it is then loaded on its own). */
function demandKey(options: LoadSubsetOptions): string | undefined {
  try {
    return getLoadSubsetDemandKey(options);
  } catch {
    return undefined;
  }
}

/**
 * One load per distinct subset of an on-demand collection. TanStack DB asks the sync adapter to load a subset for every live
 * query that needs it, and `pocketbase-db-collection` sends a request each time: the same account's reactions asked for by four
 * lists, or the same query rebuilt by a re-render, would be four requests. Identical demands (same where, order, window and
 * cursor) share the one load that is in flight or done; the adapter's subset is released when the last of them is, after `releaseDelay`.
 * A demand without a key, and a forced reload (`refetch`), go to the adapter untouched.
 */
// biome-ignore lint/suspicious/noExplicitAny: any collection's sync config (its row and key types) is accepted and returned as it came.
export function shareSubsets<C extends { sync: SyncConfig<any, any> }>(config: C, releaseDelay = RELEASE_DELAY_MS): C {
  const adapterSync = config.sync.sync;
  return {
    ...config,
    sync: {
      ...config.sync,
      sync: (params: Parameters<typeof adapterSync>[0]) => {
        const adapter = adapterSync(params);
        if (typeof adapter !== 'object' || !adapter.loadSubset) {
          return adapter;
        }
        const { loadSubset, unloadSubset } = adapter;
        const byKey = new Map<string, Shared>();
        /** The subset each demand received (by the options object core holds for it), for its release. */
        const heldBy = new Map<LoadSubsetOptions, { key: string; shared: Shared }>();
        const drop = (key: string, shared: Shared) => {
          if (byKey.get(key) === shared) {
            byKey.delete(key);
          }
          unloadSubset?.(shared.options);
        };
        return {
          ...adapter,
          loadSubset: (options: LoadSubsetOptions) => {
            const key = options.refetch ? undefined : demandKey(options);
            if (key === undefined) {
              return loadSubset(options);
            }
            let shared = byKey.get(key);
            if (shared) {
              clearTimeout(shared.release);
              shared.release = undefined;
              shared.holders++;
            } else {
              const loaded: Shared = { options: { ...options, signal: undefined }, result: true, holders: 1, release: undefined };
              loaded.result = loadSubset(loaded.options);
              if (loaded.result !== true) {
                // A failed load is not kept: the next demand asks again.
                loaded.result.catch(() => {
                  if (byKey.get(key) === loaded) {
                    byKey.delete(key);
                  }
                });
              }
              byKey.set(key, loaded);
              shared = loaded;
            }
            heldBy.set(options, { key, shared });
            return shared.result;
          },
          unloadSubset: (options: LoadSubsetOptions) => {
            const held = heldBy.get(options);
            if (!held) {
              unloadSubset?.(options);
              return;
            }
            heldBy.delete(options);
            const { key, shared } = held;
            if (--shared.holders > 0) {
              return;
            }
            shared.release = setTimeout(() => drop(key, shared), releaseDelay);
          },
          cleanup: () => {
            for (const shared of byKey.values()) {
              clearTimeout(shared.release);
            }
            byKey.clear();
            heldBy.clear();
            return adapter.cleanup?.();
          },
        };
      },
    },
  };
}
