import { AppearanceDialog } from '@/components/appearance-dialog';
import { isValidationFailure } from '@/lib/collection-writes';
import { useCollections } from '@/providers/collections-provider';
import { useI18n } from '@/providers/i18n-provider';
import type { CollectionRecord } from '@/types';

export function CollectionDialog({
  collection,
  onCreated,
  onClose,
}: {
  collection?: CollectionRecord;
  onCreated?: (collection: CollectionRecord) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const { createCollection, updateCollection } = useCollections();
  return (
    <AppearanceDialog
      title={t(collection ? 'collections.editTitle' : 'collections.newTitle')}
      nameLabel={t('collections.name')}
      initial={collection}
      colour={false}
      submitLabel={t(collection ? 'common.save' : 'collections.create')}
      // The server refuses a second collection with the same name in a profile.
      errorMessage={(cause) =>
        t(isValidationFailure(cause) ? 'collections.duplicateError' : collection ? 'collections.updateError' : 'collections.createError')
      }
      onSave={async ({ name, icon }) => {
        if (collection) {
          await updateCollection(collection.id, { name, icon });
        } else {
          const created = await createCollection({ name, icon });
          onCreated?.(created);
        }
      }}
      onClose={onClose}
    />
  );
}
