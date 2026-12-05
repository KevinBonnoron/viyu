import { createFileRoute, Link } from '@tanstack/react-router';
import { FolderPlus, Pencil, Plus, Trash2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import { AppearanceIcon } from '@/components/appearance-icon';
import { CollectionDialog } from '@/components/collection-dialog';
import { CollectionNotify } from '@/components/collection-notify';
import { EmptyState } from '@/components/empty-state';
import { ErrorSnackbar } from '@/components/error-snackbar';
import { PageTitle } from '@/components/page-title';
import { ProfilesError } from '@/components/profiles-error';
import { SortableList, SortableRow } from '@/components/sortable-row';
import { Button } from '@/components/ui/button';
import { collectionCounts } from '@/lib/collection-rows';
import { useCollections } from '@/providers/collections-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useProfiles } from '@/providers/profiles-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import type { CollectionRecord } from '@/types';

export const Route = createFileRoute('/_app/collections')({ component: CollectionsPage });

function CollectionsPage() {
  const { activeProfile, isError, retry } = useProfiles();
  if (isError) {
    return <ProfilesError onRetry={retry} />;
  }
  // The list belongs to one profile: switching profile starts it afresh.
  return <CollectionList key={activeProfile?.id ?? ''} />;
}

/** The active profile's collections: create, edit, reorder by dragging, delete. A row opens the subscriptions of that collection. */
function CollectionList() {
  const { t } = useI18n();
  const { collections, isReady, isError, reorderCollections, deleteCollection } = useCollections();
  const { data: subscriptions } = useSubscriptions();
  // A collection means editing it; an empty object means creating one.
  const [dialog, setDialog] = useState<{ collection?: CollectionRecord }>();
  const [deletingId, setDeletingId] = useState<string>();
  const [pending, setPending] = useState(false);
  const [deleteFailed, setDeleteFailed] = useState(false);
  const [reorderFailed, setReorderFailed] = useState(false);
  const counts = useMemo(() => collectionCounts(subscriptions), [subscriptions]);
  const ids = collections.map((collection) => collection.id);
  const nameOf = (id: string) => collections.find((collection) => collection.id === id)?.name ?? '';

  const reorder = (next: string[]) => {
    setReorderFailed(false);
    reorderCollections(next).catch(() => setReorderFailed(true));
  };
  const remove = async (id: string) => {
    if (pending) {
      return;
    }
    setPending(true);
    setDeleteFailed(false);
    try {
      await deleteCollection(id);
      setDeletingId(undefined);
    } catch {
      setDeleteFailed(true);
    } finally {
      setPending(false);
    }
  };

  return (
    <div className="space-y-6">
      <PageTitle
        description={t('collections.description')}
        actions={
          <Button type="button" onClick={() => setDialog({})}>
            <Plus aria-hidden="true" className="size-4" />
            {t('collections.newTitle')}
          </Button>
        }
      >
        {t('collections.title')}
      </PageTitle>
      {isError && (
        <p role="alert" className="text-sm text-destructive">
          {t('collections.loadError')}
        </p>
      )}
      {!isReady && !isError && <p className="text-sm text-muted-foreground">{t('common.loading')}</p>}
      {isReady && collections.length === 0 && (
        <EmptyState icon={FolderPlus} title={t('collections.invite.title')} description={t('collections.invite.description')}>
          <Button type="button" onClick={() => setDialog({})}>
            <Plus aria-hidden="true" className="size-4" />
            {t('collections.invite.action')}
          </Button>
        </EmptyState>
      )}
      {collections.length > 0 && (
        <div className="w-full overflow-hidden rounded-2xl border bg-card">
          <section aria-label={t('collections.title')}>
            <SortableList ids={ids} scope="collections" nameOf={nameOf} onReorder={reorder}>
              {collections.map((collection) => {
                if (deletingId === collection.id) {
                  return (
                    <SortableRow key={collection.id} id={collection.id} handle={false} className="space-y-3 bg-muted/30 p-4">
                      <p className="text-sm">{t('collections.deleteConfirm', { name: collection.name })}</p>
                      <div className="flex gap-2">
                        <Button type="button" size="sm" variant="destructive" disabled={pending} onClick={() => void remove(collection.id)}>
                          {t('common.delete')}
                        </Button>
                        <Button type="button" size="sm" variant="ghost" disabled={pending} onClick={() => setDeletingId(undefined)}>
                          {t('common.cancel')}
                        </Button>
                      </div>
                    </SortableRow>
                  );
                }
                const count = counts.get(collection.id) ?? 0;
                return (
                  <SortableRow
                    key={collection.id}
                    id={collection.id}
                    handle={collections.length > 1 && !pending}
                    handleLabel={t('collections.reorder.handle', { name: collection.name })}
                    className="flex items-center gap-2 p-2 pl-1"
                  >
                    <Link
                      to="/subscriptions"
                      search={{ collection: collection.id }}
                      title={t('collections.open', { name: collection.name })}
                      className="flex min-w-0 flex-1 items-center gap-3 rounded-lg py-2 pl-2 pr-4 text-left outline-none transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <AppearanceIcon icon={collection.icon} />
                      <span className="min-w-0 flex-1 truncate text-sm font-medium">{collection.name}</span>
                      <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                        {t(count === 1 ? 'collections.channelOne' : 'collections.channelMany', { count })}
                      </span>
                    </Link>
                    <CollectionNotify collection={collection} className="h-8 min-w-0 max-w-32 text-xs sm:min-w-40 sm:max-w-none" />
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={pending}
                      aria-label={t('collections.edit', { name: collection.name })}
                      title={t('collections.edit', { name: collection.name })}
                      onClick={() => setDialog({ collection })}
                    >
                      <Pencil aria-hidden="true" className="size-4" />
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={pending}
                      aria-label={t('collections.delete', { name: collection.name })}
                      title={t('collections.delete', { name: collection.name })}
                      onClick={() => {
                        setDeletingId(collection.id);
                        setDeleteFailed(false);
                      }}
                      className="hover:text-destructive"
                    >
                      <Trash2 aria-hidden="true" className="size-4" />
                    </Button>
                  </SortableRow>
                );
              })}
            </SortableList>
          </section>
        </div>
      )}
      {reorderFailed && <ErrorSnackbar message={t('collections.reorder.error')} action={t('common.dismiss')} onAction={() => setReorderFailed(false)} />}
      {deleteFailed && <ErrorSnackbar message={t('collections.deleteError')} action={t('common.dismiss')} onAction={() => setDeleteFailed(false)} />}
      {dialog && <CollectionDialog key={dialog.collection?.id ?? 'new'} collection={dialog.collection} onClose={() => setDialog(undefined)} />}
    </div>
  );
}
