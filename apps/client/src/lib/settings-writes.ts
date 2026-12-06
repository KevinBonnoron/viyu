import { settingCollection } from '@/collections/setting.collection';
import { SYSTEM_FIELDS } from '@/lib/collection-writes';
import type { SettingsRecord } from '@/types';

const DEFAULT_SETTINGS = {
  hide_shorts: false,
  hide_watched: false,
  hide_subscriber_only: false,
  use_original_titles: true,
  playback_quality: 'auto',
  auto_skip_sponsors: false,
  autoplay: true,
} as const satisfies Partial<SettingsRecord>;

/**
 * Saves one setting of the signed-in user; the first write creates the row with the defaults. The collection is loaded whole, so
 * a missing row really is missing and no duplicate can be created.
 */
export async function saveSetting<Field extends keyof SettingsRecord>(
  userId: string,
  saved: SettingsRecord | undefined,
  field: Field,
  value: SettingsRecord[Field],
): Promise<void> {
  if (saved) {
    await settingCollection.update(saved.id, (draft) => {
      Object.assign(draft, { [field]: value });
    }).isPersisted.promise;
    return;
  }
  const created: SettingsRecord = { id: settingCollection.utils.newId(), ...SYSTEM_FIELDS, user: userId, ...DEFAULT_SETTINGS };
  Object.assign(created, { [field]: value });
  await settingCollection.insert(created).isPersisted.promise;
}
