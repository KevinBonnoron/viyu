import { useEffect } from 'react';
import { accentFor } from '@/lib/appearance';
import { useProfiles } from '@/providers/profiles-provider';
import { DEFAULT_ACCENT, useTheme } from '@/providers/theme-provider';

/** Applies the active profile's accent to the whole application. */
export function ProfileAccent() {
  const { activeProfile, isReady } = useProfiles();
  const { setAccent } = useTheme();
  const accent = accentFor(activeProfile?.theme);
  useEffect(() => {
    // Until the profiles are loaded the remembered accent stays, so a reload does not flash the default.
    if (isReady) {
      setAccent(accent ?? DEFAULT_ACCENT);
    }
  }, [isReady, accent, setAccent]);
  return null;
}
