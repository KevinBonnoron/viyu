import { createContext, type ReactNode, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { ChannelFilingDialog } from '@/components/channel-filing-dialog';
import { useProfiles } from '@/providers/profiles-provider';

type OpenFiling = (channelId: string, profileId: string) => void;

const FilingContext = createContext<OpenFiling | null>(null);

/** Hosts the dialog that files a channel into collections, so the "File" action of a snackbar can open it from anywhere. */
export function FilingProvider({ children }: { children: ReactNode }) {
  const { activeProfile } = useProfiles();
  const activeProfileId = useRef(activeProfile?.id);
  activeProfileId.current = activeProfile?.id;
  const [target, setTarget] = useState<{ channelId: string; profileId: string }>();
  const openFiling = useCallback<OpenFiling>((channelId, profileId) => {
    if (activeProfileId.current === profileId) {
      setTarget({ channelId, profileId });
    }
  }, []);
  useEffect(() => setTarget(undefined), [activeProfile?.id]);
  return (
    <FilingContext.Provider value={openFiling}>
      {children}
      {target && target.profileId === activeProfile?.id && (
        <ChannelFilingDialog key={`${target.profileId}:${target.channelId}`} channelId={target.channelId} onClose={() => setTarget(undefined)} />
      )}
    </FilingContext.Provider>
  );
}

export function useOpenFiling(): OpenFiling {
  const context = useContext(FilingContext);
  if (!context) {
    throw new Error('useOpenFiling must be used within FilingProvider');
  }
  return context;
}
