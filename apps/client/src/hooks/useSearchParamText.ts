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
  // Only a change of the typed text writes the URL: with `param` as a dependency, a param just replaced from outside would be written back over.
  useEffect(() => {
    const next = typed || undefined;
    if (next !== currentParam.current) {
      write(next);
    }
  }, [typed, write]);
  return [text, setText];
}
