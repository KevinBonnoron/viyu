import { createFileRoute, Outlet, redirect } from '@tanstack/react-router';
import { AccountAccent } from '@/components/account-accent';
import { AppLayout } from '@/components/layout/app-layout';
import { pb } from '@/lib/pocketbase';
import { CollectionsProvider } from '@/providers/collections-provider';
import { FilingProvider } from '@/providers/filing-provider';
import { PlaybackPrivacyProvider } from '@/providers/playback-privacy-provider';
import { SourcesProvider } from '@/providers/sources-provider';
import { SubscriptionsProvider } from '@/providers/subscriptions-provider';
import { UndoProvider } from '@/providers/undo-provider';

export const Route = createFileRoute('/_app')({
  beforeLoad: () => {
    if (!pb.authStore.isValid) {
      throw redirect({ to: '/login' });
    }
  },
  component: () => (
    <SourcesProvider>
      <AccountAccent />
      <SubscriptionsProvider>
        <CollectionsProvider>
          <PlaybackPrivacyProvider>
            <UndoProvider>
              <FilingProvider>
                <AppLayout>
                  <Outlet />
                </AppLayout>
              </FilingProvider>
            </UndoProvider>
          </PlaybackPrivacyProvider>
        </CollectionsProvider>
      </SubscriptionsProvider>
    </SourcesProvider>
  ),
});
