import { useCallback, useMemo, useRef, useState } from 'react';
import { changeMembership } from '@/lib/collection-filing';
import { type CollectionRow, type MembershipState, membershipChange, membershipState, rowCollections, rowForChannel } from '@/lib/collection-rows';
import { useCollections } from '@/providers/collections-provider';
import { useI18n } from '@/providers/i18n-provider';
import { useSubscriptions } from '@/providers/subscriptions-provider';
import { useUndo } from '@/providers/undo-provider';
import type { CollectionRecord } from '@/types';

export interface RowFiling {
  row: CollectionRow | undefined;
  collections: CollectionRecord[];
  state: (collection: string) => MembershipState;
  /** The collections that hold the row, in the profile's order; none means it is unclassified. */
  filedIn: string[];
  /** Ticks or unticks a collection: a mixed group is completed, a full one emptied. Offers an Undo. */
  toggle: (collection: CollectionRecord) => Promise<void>;
  pending: boolean;
  failed: boolean;
}

/**
 * Files one row (a channel, or all the channels of its creator group) into the active profile's collections. `row` must be the
 * current one, read again after each change. Every change offers an Undo, unless `undo` is false: inside a modal dialog the
 * snackbar would sit under the backdrop, and the picker itself takes a change back.
 */
export function useRowFiling(row: CollectionRow | undefined, { undo: offerChange = true }: { undo?: boolean } = {}): RowFiling {
  const { t } = useI18n();
  const { collections } = useCollections();
  const offerUndo = useUndo();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const writing = useRef(false);
  const collectionIds = useMemo(() => collections.map((collection) => collection.id), [collections]);
  const state = useCallback((collection: string): MembershipState => (row ? membershipState(row, collection) : 'none'), [row]);
  const filedIn = useMemo(() => (row ? rowCollections(row, collectionIds) : []), [row, collectionIds]);

  const toggle = useCallback(
    (collection: CollectionRecord) => {
      if (!row || writing.current) {
        return Promise.resolve();
      }
      const change = membershipChange(row, collection.id);
      if (change.subscriptionIds.length === 0) {
        return Promise.resolve();
      }
      writing.current = true;
      setPending(true);
      setFailed(false);
      return (async () => {
        try {
          const undo = await changeMembership(change);
          if (offerChange) {
            offerUndo(t(change.member ? 'collections.added' : 'collections.removed', { name: row.name, collection: collection.name }), undo);
          }
        } catch {
          setFailed(true);
        } finally {
          writing.current = false;
          setPending(false);
        }
      })();
    },
    [row, offerUndo, offerChange, t],
  );
  return { row, collections, state, filedIn, toggle, pending, failed };
}

export function useChannelFiling(channelId: string | undefined, options?: { undo?: boolean }): RowFiling {
  const { data } = useSubscriptions();
  const row = useMemo(() => (channelId ? rowForChannel(data, channelId) : undefined), [data, channelId]);
  return useRowFiling(row, options);
}
