import { useEffect, useRef, useState } from 'react';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { SEARCH_DEBOUNCE_MS } from '@/lib/search-query';

/**
 * The text of a search field kept in a URL search param: `write` receives the trimmed text once typing pauses (`undefined`
 * when empty), and a param changed from outside the field (a link, the browser history) replaces what was typed.
 * `write` must be stable.
 */
export function useSearchParamText(param: string | undefined, write: (next: string | undefined) => void): [string, (text: string) => void] {
  const [text, setText] = useState(param ?? '');
  const [seenParam, setSeenParam] = useState(param);
  if (param !== seenParam) {
    setSeenParam(param);
    if (param !== (text.trim() || undefined)) {
      setText(param ?? '');
    }
  }
  const typed = useDebouncedValue(text.trim(), SEARCH_DEBOUNCE_MS);
  const currentParam = useRef(param);
  useEffect(() => {
    currentParam.current = param;
  });
  // `param` is read through a ref, not a dependency, and a debounced value the field no longer holds is skipped: either way a param
  // just replaced from outside would be written back over.
  useEffect(() => {
    const next = typed || undefined;
    if (typed === text.trim() && next !== currentParam.current) {
      write(next);
    }
  }, [typed, text, write]);
  return [text, setText];
}
