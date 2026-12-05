import { createContext, type ReactNode, useContext, useState } from 'react';
import { ChannelFilingDialog } from '@/components/channel-filing-dialog';

const FilingContext = createContext<((channelId: string) => void) | null>(null);

/** Hosts the dialog that files a channel into collections, so the "File" action of a snackbar can open it from anywhere. */
export function FilingProvider({ children }: { children: ReactNode }) {
  const [channelId, setChannelId] = useState<string>();
  return (
    <FilingContext.Provider value={setChannelId}>
      {children}
      {channelId && <ChannelFilingDialog key={channelId} channelId={channelId} onClose={() => setChannelId(undefined)} />}
    </FilingContext.Provider>
  );
}

/** Opens the filing dialog of a subscribed channel. */
export function useOpenFiling(): (channelId: string) => void {
  const context = useContext(FilingContext);
  if (!context) {
    throw new Error('useOpenFiling must be used within FilingProvider');
  }
  return context;
}
