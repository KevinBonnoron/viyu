import { AppearanceDialog } from '@/components/appearance-dialog';
import { useI18n } from '@/providers/i18n-provider';
import { useProfiles } from '@/providers/profiles-provider';
import type { ProfileRecord } from '@/types';

/** Creates a profile, or edits one when given: name, icon and accent colour. A created profile becomes the active one. */
export function ProfileDialog({ profile, onClose }: { profile?: ProfileRecord; onClose: () => void }) {
  const { t } = useI18n();
  const { createProfile, updateProfile } = useProfiles();
  return (
    <AppearanceDialog
      title={t(profile ? 'profiles.editTitle' : 'profiles.newTitle')}
      nameLabel={t('profiles.name')}
      initial={profile}
      colour
      submitLabel={t(profile ? 'common.save' : 'profiles.create')}
      errorMessage={t(profile ? 'profiles.updateError' : 'profiles.createError')}
      onSave={({ name, icon, theme }) => (profile ? updateProfile(profile.id, { name, icon, theme }) : createProfile({ name, icon, theme }))}
      onClose={onClose}
    />
  );
}
