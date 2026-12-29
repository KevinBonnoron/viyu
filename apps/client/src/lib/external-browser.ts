import { Capacitor, registerPlugin } from '@capacitor/core';

const ExternalBrowser = registerPlugin<{ open(options: { url: string }): Promise<void> }>('ExternalBrowser');

async function loadBrowser(): Promise<(url: string) => Promise<void>> {
  if (Capacitor.getPlatform() === 'android') {
    return (url) => ExternalBrowser.open({ url });
  }
  if (import.meta.env.VITE_CLIENT_TARGET === 'desktop') {
    // Only the running Wails shell serves this module; Vite cannot resolve it at build time.
    const runtime = '/wails/runtime.js';
    const { Browser }: { Browser: { OpenURL(url: string): Promise<void> } } = await import(/* @vite-ignore */ runtime);
    return (url) => Browser.OpenURL(url);
  }
  throw new Error('External browser requires a native client');
}

export function createBrowserHandoff(load = loadBrowser) {
  let generation = 0;
  return {
    cancel() {
      generation++;
    },
    start() {
      const attempt = ++generation;
      return async (url: string) => {
        // PocketBase can deliver a URL after cancelling its realtime subscription.
        if (attempt !== generation) {
          return;
        }
        const target = new URL(url);
        if (target.username || target.password || (target.protocol !== 'https:' && target.protocol !== 'http:')) {
          throw new Error('Invalid browser URL');
        }
        const open = await load();
        if (attempt === generation) {
          return open(target.href);
        }
      };
    },
  };
}
