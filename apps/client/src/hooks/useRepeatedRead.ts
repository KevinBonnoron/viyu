import { useEffect } from 'react';

const RELOAD_MS = 3000;

/** Calls `again` every few seconds while a PocketBase read is failing. */
export function useRepeatedRead(failing: boolean, again: () => void): void {
  useEffect(() => {
    if (!failing) {
      return;
    }
    const timer = window.setTimeout(again, RELOAD_MS);
    return () => window.clearTimeout(timer);
  }, [failing, again]);
}
