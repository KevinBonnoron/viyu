import { getLoadSubsetDemandKey, type LoadSubsetOptions, type SyncConfig } from '@tanstack/react-db';

const RELEASE_DELAY_MS = 2000;
/** Long enough to watch a video and come back to the page it was opened from. */
const RETENTION_MS = 60 * 60 * 1000;
const RETRY_DELAY_MS = 15_000;

interface Shared {
  options: LoadSubsetOptions;
  result: true | Promise<void>;
  holders: number;
  release: ReturnType<typeof setTimeout> | undefined;
}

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
 * A demand without a key, and a forced reload (`refetch`), go to the adapter untouched. A subset nobody held any more is given back
 * as it is, and `revalidate` reloads the collection behind it: events may have been missed (a suspended tab, a lost connection), and
 * only the adapter's own reload also removes the rows deleted meanwhile. One that fails is tried again while a subset is held.
 */
// biome-ignore lint/suspicious/noExplicitAny: any collection's sync config (its row and key types) is accepted and returned as it came.
export function shareSubsets<C extends { sync: SyncConfig<any, any> }>(config: C, releaseDelay = RELEASE_DELAY_MS, revalidate?: () => Promise<unknown>): C {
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
        const heldBy = new Map<LoadSubsetOptions, { key: string; shared: Shared }>();
        let reload: ReturnType<typeof setTimeout> | undefined;
        let reloading = false;
        const scheduleReload = (load: () => Promise<unknown>, delay: number) => {
          if (reloading) {
            return;
          }
          clearTimeout(reload);
          reload = setTimeout(() => {
            reloading = true;
            load().then(
              () => {
                reloading = false;
              },
              () => {
                reloading = false;
                if ([...byKey.values()].some((shared) => shared.holders > 0)) {
                  scheduleReload(load, RETRY_DELAY_MS);
                }
              },
            );
          }, delay);
        };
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
              if (revalidate && shared.release !== undefined) {
                scheduleReload(revalidate, 0);
              }
              clearTimeout(shared.release);
              shared.release = undefined;
              shared.holders++;
            } else {
              const loaded: Shared = { options: { ...options, signal: undefined }, result: true, holders: 1, release: undefined };
              loaded.result = loadSubset(loaded.options);
              if (loaded.result !== true) {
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
            clearTimeout(reload);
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

/** `shareSubsets` for what a page shows at once when it is opened again: the rows stay loaded for `RETENTION_MS` after it is left. */
// biome-ignore lint/suspicious/noExplicitAny: see `shareSubsets`.
export function retainSubsets<C extends { sync: SyncConfig<any, any>; utils?: { refetch: () => Promise<unknown> } }>(config: C): C & { gcTime: number } {
  return { ...shareSubsets(config, RETENTION_MS, config.utils?.refetch), gcTime: RETENTION_MS };
}
