import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { Snackbar } from '@/components/ui/snackbar';
import { useI18n } from '@/providers/i18n-provider';

/** How long an action can be taken back, or a follow-up action taken. */
const UNDO_MS = 6000;

interface Offer {
  id: number;
  message: string;
  label: string;
  run: () => void | Promise<void>;
}

type OfferUndo = (message: string, undo: () => Promise<void>) => void;
type OfferAction = (message: string, label: string, run: () => void | Promise<void>) => void;

const SnackbarContext = createContext<{ offerUndo: OfferUndo; offerAction: OfferAction } | null>(null);

/**
 * One snackbar for the whole app: a message with one action ("Undo", or a follow-up such as "File" after subscribing). It lives
 * above the pages, so it stays when the card that triggered it disappears (a video marked watched while watched videos are hidden).
 */
export function UndoProvider({ children }: { children: ReactNode }) {
  const { t } = useI18n();
  const [offer, setOffer] = useState<Offer | null>(null);
  const [state, setState] = useState<'idle' | 'running' | 'failed'>('idle');
  const next = useRef(0);
  const offerAction = useCallback<OfferAction>((message, label, run) => {
    next.current += 1;
    setState('idle');
    setOffer({ id: next.current, message, label, run });
  }, []);
  const offerUndo = useCallback<OfferUndo>((message, undo) => offerAction(message, t('common.undo'), undo), [offerAction, t]);
  useEffect(() => {
    if (!offer || state === 'running') {
      return;
    }
    const timer = window.setTimeout(() => setOffer((current) => (current?.id === offer.id ? null : current)), UNDO_MS);
    return () => window.clearTimeout(timer);
  }, [offer, state]);
  const run = async () => {
    if (!offer || state === 'running') {
      return;
    }
    setState('running');
    try {
      await offer.run();
      setOffer((current) => (current?.id === offer.id ? null : current));
      setState('idle');
    } catch {
      setState('failed');
    }
  };
  const value = useMemo(() => ({ offerUndo, offerAction }), [offerUndo, offerAction]);
  return (
    <SnackbarContext.Provider value={value}>
      {children}
      {offer && (
        <div className="fixed bottom-20 right-4 z-50 flex w-[min(24rem,calc(100vw-2rem))] flex-col gap-2 md:bottom-4">
          <Snackbar
            tone="neutral"
            message={state === 'failed' ? t('video.historyActionError') : offer.message}
            action={offer.label}
            disabled={state === 'running'}
            onAction={() => void run()}
          />
        </div>
      )}
    </SnackbarContext.Provider>
  );
}

function useSnackbar() {
  const context = useContext(SnackbarContext);
  if (!context) {
    throw new Error('useUndo and useSnackbarAction must be used within UndoProvider');
  }
  return context;
}

/** Offers to take back an action that just succeeded. */
export function useUndo(): OfferUndo {
  return useSnackbar().offerUndo;
}

/** Offers a follow-up to an action that just succeeded: a message with a labelled action. */
export function useSnackbarAction(): OfferAction {
  return useSnackbar().offerAction;
}
