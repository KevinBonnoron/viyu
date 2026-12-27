import { useState } from 'react';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { api } from '@/lib/api';
import { requestError } from '@/lib/api-error';
import { deliver } from '@/lib/deliver';
import type { TranslationKey } from '@/providers/i18n-provider';

/**
 * Has the server find what the opened video plays from and refresh its record. `settled` once it answered: at once for a
 * record that can be shown as it is, after the platform for one without a title or last seen as a stream.
 */
export function usePreparedVideo(videoId: string, source?: string): { settled: boolean; refusal: TranslationKey | undefined } {
  const [state, setState] = useState<{ settled: boolean; refusal?: TranslationKey }>({ settled: false });
  useAbortableEffect(
    (signal) =>
      deliver(() => api.videos.prepare(videoId, { source, signal }), signal).then(
        () => setState({ settled: true }),
        (failure: unknown) => {
          if (!signal.aborted) {
            setState({ settled: true, refusal: requestError(failure) });
          }
        },
      ),
    [videoId, source],
  );
  return { settled: state.settled, refusal: state.refusal };
}
