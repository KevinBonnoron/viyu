import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';

/** The part of a live query collection the hook below reads. */
export interface RowSource<T> {
  readonly toArray: readonly T[];
  readonly status: string;
  subscribeChanges: (callback: () => void) => { unsubscribe: () => void };
  on: (event: 'status:change', callback: () => void) => () => void;
  cleanup: () => unknown;
}

/** Types a live query collection as the rows source of `useChunkedRows`. */
export function asRowSource<T>(collection: unknown): RowSource<T> {
  return collection as RowSource<T>;
}

/** Stays under PocketBase's filter limits (3500 bytes, 200 comparisons) with room for the clauses a query adds around the ids. */
const CHUNK_SIZE = 80;
const EMPTY: readonly never[] = [];
const NO_IDS: ReadonlySet<string> = new Set();

interface ChunkState<T> {
  scope: string;
  sources: readonly RowSource<T>[];
  /** The ids some chunk loads. */
  covered: ReadonlySet<string>;
  version: number;
}

interface Chunk<T> {
  ids: readonly string[];
  source: RowSource<T>;
  dispose: () => void;
}

interface Session {
  sync: (wanted: readonly string[]) => void;
  retry: () => void;
}

/**
 * Live rows for a list of ids of any length, loaded through on-demand collections without ever building a filter over
 * more than `CHUNK_SIZE` ids: `build` makes one live query per chunk, and the rows of all the chunks are returned together.
 * Chunks are append-only: a chunk is never refilled, so a list that grows loads only its new ids (as new chunks) and the rows
 * already loaded stay. A chunk is dropped once none of its ids is in the list any more. `scope` names whatever else the
 * queries depend on (the account), so a change of it starts over.
 */
export function useChunkedRows<T>(
  ids: readonly string[],
  scope: string,
  build: (chunk: string[]) => RowSource<T>,
): { rows: readonly T[]; isReady: boolean; isError: boolean; retry: () => void } {
  const unique = useMemo(() => [...new Set(ids)], [ids]);
  const wantedKey = unique.join(',');
  const latest = useRef({ unique, build });
  useLayoutEffect(() => {
    latest.current = { unique, build };
  });
  const session = useRef<Session | null>(null);
  const [state, setState] = useState<ChunkState<T>>({ scope: '', sources: EMPTY, covered: NO_IDS, version: 0 });
  useEffect(() => {
    let active = true;
    let chunks: Chunk<T>[] = [];
    const publish = (rebuilt: boolean) => {
      if (!active) {
        return;
      }
      setState((previous) =>
        rebuilt
          ? {
              scope,
              sources: chunks.map((chunk) => chunk.source),
              covered: new Set(chunks.flatMap((chunk) => chunk.ids)),
              version: previous.scope === scope ? previous.version + 1 : 0,
            }
          : previous.scope === scope
            ? { ...previous, version: previous.version + 1 }
            : previous,
      );
    };
    const attach = (chunk: readonly string[]): Chunk<T> => {
      const source = latest.current.build([...chunk]);
      const stop = source.on('status:change', () => publish(false));
      const subscription = source.subscribeChanges(() => publish(false));
      return {
        ids: chunk,
        source,
        dispose: () => {
          stop();
          subscription.unsubscribe();
          void source.cleanup();
        },
      };
    };
    const controller: Session = {
      sync: (wanted) => {
        const needed = new Set(wanted);
        const kept = chunks.filter((chunk) => chunk.ids.some((id) => needed.has(id)));
        const covered = new Set(kept.flatMap((chunk) => chunk.ids));
        const missing = wanted.filter((id) => !covered.has(id));
        if (kept.length === chunks.length && missing.length === 0) {
          return;
        }
        for (const chunk of chunks) {
          if (!kept.includes(chunk)) {
            chunk.dispose();
          }
        }
        for (let offset = 0; offset < missing.length; offset += CHUNK_SIZE) {
          kept.push(attach(missing.slice(offset, offset + CHUNK_SIZE)));
        }
        chunks = kept;
        publish(true);
      },
      retry: () => {
        let changed = false;
        chunks = chunks.map((chunk) => {
          if (chunk.source.status !== 'error') {
            return chunk;
          }
          chunk.dispose();
          changed = true;
          return attach(chunk.ids);
        });
        if (changed) {
          publish(true);
        }
      },
    };
    session.current = controller;
    // Chunks for the ids of the list as it is now; later changes of the list reach `sync` from the effect below.
    controller.sync(latest.current.unique);
    publish(true);
    return () => {
      active = false;
      if (session.current === controller) {
        session.current = null;
      }
      for (const chunk of chunks) {
        chunk.dispose();
      }
    };
  }, [scope]);
  useEffect(() => {
    session.current?.sync(latest.current.unique);
  }, [scope, wantedKey]);
  const retry = useCallback(() => session.current?.retry(), []);
  const current = state.scope === scope ? state : null;
  // biome-ignore lint/correctness/useExhaustiveDependencies: `version` marks changes inside the sources, which the memo must follow.
  const rows = useMemo(() => (current ? current.sources.flatMap((source) => source.toArray) : (EMPTY as readonly T[])), [current?.sources, current?.version]);
  const isError = !!current?.sources.some((source) => source.status === 'error');
  const isReady =
    unique.length === 0 || (!!current && unique.every((id) => current.covered.has(id)) && current.sources.every((source) => source.status === 'ready'));
  return { rows, isReady, isError, retry };
}
