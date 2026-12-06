import { AppearanceIcon } from '@/components/appearance-icon';
import type { ProfileRecord } from '@/types';

export function ProfileAvatar({ profile, className }: { profile: Pick<ProfileRecord, 'icon' | 'theme'> | null | undefined; className?: string }) {
  return <AppearanceIcon icon={profile?.icon} theme={profile?.theme} className={className} />;
}
