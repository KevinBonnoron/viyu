import { eq, useLiveQuery } from '@tanstack/react-db';
import { createContext, type ReactNode, useCallback, useContext, useMemo } from 'react';
import { collectionCollection } from '@/collections/collection.collection';
import { subscriptionCollection } from '@/collections/subscription.collection';
import { SYSTEM_FIELDS } from '@/lib/collection-writes';
import { profileOrderChanges } from '@/lib/profile-order';
import type { CollectionRecord } from '@/types';
import { useProfiles } from './profiles-provider';

interface CollectionInput {
  name: string;
  icon?: string;
}

const collectionFields = (input: CollectionInput) => ({ name: input.name.trim(), icon: input.icon ?? '' });

interface CollectionsContextValue {
  collections: CollectionRecord[];
  isReady: boolean;
  isError: boolean;
  createCollection: (input: CollectionInput) => Promise<CollectionRecord>;
  updateCollection: (id: string, input: CollectionInput) => Promise<void>;
  /** Deleting a collection never unsubscribes: the server only drops it from its channels. */
  deleteCollection: (id: string) => Promise<void>;
  /** Saves the profile's collections in this order (every collection id, first to last). */
  reorderCollections: (orderedIds: string[]) => Promise<void>;
}

const CollectionsContext = createContext<CollectionsContextValue | null>(null);

/** The active profile's collections: one live query for the whole app, rebuilt when the active profile changes. */
export function CollectionsProvider({ children }: { children: ReactNode }) {
  const { activeProfile, isReady: profileReady, isError: profileError } = useProfiles();
  const profileId = activeProfile?.id;
  const query = useLiveQuery({
    query: (q) =>
      profileId
        ? q
            .from({ collections: collectionCollection })
            .where(({ collections }) => eq(collections.profile, profileId))
            .orderBy(({ collections }) => collections.position)
            .orderBy(({ collections }) => collections.created)
        : undefined,
  });
  const collections = useMemo<CollectionRecord[]>(() => (profileId ? (query.data ?? []) : []), [profileId, query.data]);

  const createCollection = useCallback(
    async (input: CollectionInput) => {
      if (!profileId || !input.name.trim()) {
        throw new Error('Invalid collection');
      }
      const position = collections.reduce((last, collection) => Math.max(last, (collection.position ?? 0) + 1), 0);
      const collection: CollectionRecord = {
        id: collectionCollection.utils.newId(),
        ...SYSTEM_FIELDS,
        profile: profileId,
        ...collectionFields(input),
        position,
      };
      await collectionCollection.insert(collection).isPersisted.promise;
      return collection;
    },
    [profileId, collections],
  );
  const updateCollection = useCallback(
    async (id: string, input: CollectionInput) => {
      if (!input.name.trim() || !collections.some((collection) => collection.id === id)) {
        throw new Error('Invalid collection');
      }
      const fields = collectionFields(input);
      await collectionCollection.update(id, (draft) => {
        Object.assign(draft, fields);
      }).isPersisted.promise;
    },
    [collections],
  );
  const deleteCollection = useCallback(
    async (id: string) => {
      if (!collections.some((collection) => collection.id === id)) {
        throw new Error('Unknown collection');
      }
      await collectionCollection.delete(id).isPersisted.promise;
      try {
        // The server removes the collection from its subscriptions: the rows are read again to drop it from the matrix and the filters.
        await subscriptionCollection.utils.refetch();
      } catch {
        // Realtime continues to update the collection when no query has started.
      }
    },
    [collections],
  );
  const reorderCollections = useCallback(
    async (orderedIds: string[]) => {
      const known = new Set(collections.map((collection) => collection.id));
      if (orderedIds.length !== known.size || orderedIds.some((id) => !known.delete(id))) {
        throw new Error('Invalid collection order');
      }
      const changed = profileOrderChanges(collections, orderedIds);
      if (changed.length === 0) {
        return;
      }
      await collectionCollection.update(
        changed.map((change) => change.id),
        (drafts) => {
          drafts.forEach((draft, index) => {
            draft.position = changed[index].position;
          });
        },
      ).isPersisted.promise;
    },
    [collections],
  );
  const value = useMemo<CollectionsContextValue>(
    () => ({
      collections,
      isReady: profileReady && !!profileId && query.isReady,
      isError: profileError || query.isError,
      createCollection,
      updateCollection,
      deleteCollection,
      reorderCollections,
    }),
    [
      collections,
      profileReady,
      profileId,
      query.isReady,
      profileError,
      query.isError,
      createCollection,
      updateCollection,
      deleteCollection,
      reorderCollections,
    ],
  );
  return <CollectionsContext.Provider value={value}>{children}</CollectionsContext.Provider>;
}

export function useCollections(): CollectionsContextValue {
  const context = useContext(CollectionsContext);
  if (!context) {
    throw new Error('useCollections must be used within CollectionsProvider');
  }
  return context;
}
