import { useEffect } from 'react';
import { useUserSettings } from '@/hooks/useUserSettings';
import { accentFor } from '@/lib/appearance';
import { DEFAULT_ACCENT, useTheme } from '@/providers/theme-provider';

/** Applies the account's accent to the whole application. */
export function AccountAccent() {
  const { settings, isReady } = useUserSettings();
  const { setAccent } = useTheme();
  const accent = accentFor(settings?.accent);
  useEffect(() => {
    // Until the settings are loaded the remembered accent stays, so a reload does not flash the default.
    if (isReady) {
      setAccent(accent ?? DEFAULT_ACCENT);
    }
  }, [isReady, accent, setAccent]);
  return null;
}
