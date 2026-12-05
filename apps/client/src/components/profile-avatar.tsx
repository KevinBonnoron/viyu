import { AppearanceIcon } from '@/components/appearance-icon';
import type { ProfileRecord } from '@/types';

/** A profile's icon, in the profile's palette when it has one. */
export function ProfileAvatar({ profile, className }: { profile: Pick<ProfileRecord, 'icon' | 'theme'> | null | undefined; className?: string }) {
  return <AppearanceIcon icon={profile?.icon} theme={profile?.theme} className={className} />;
}
