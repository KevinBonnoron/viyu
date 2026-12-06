import { createFileRoute, Outlet, redirect } from '@tanstack/react-router';
import { AppLayout } from '@/components/layout/app-layout';
import { ProfileAccent } from '@/components/profile-accent';
import { pb } from '@/lib/pocketbase';
import { CollectionsProvider } from '@/providers/collections-provider';
import { FilingProvider } from '@/providers/filing-provider';
import { PlaybackPrivacyProvider } from '@/providers/playback-privacy-provider';
import { ProfilesProvider } from '@/providers/profiles-provider';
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
    <ProfilesProvider>
      <ProfileAccent />
      <SourcesProvider>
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
    </ProfilesProvider>
  ),
});
