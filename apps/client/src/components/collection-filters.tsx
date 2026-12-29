import { Link } from '@tanstack/react-router';
import { FolderCog, Plus } from 'lucide-react';
import type { ReactNode } from 'react';
import { AppearanceIcon } from '@/components/appearance-icon';
import { swipeRowClass, swipeRowContentClass } from '@/components/swipe-row';
import { Button } from '@/components/ui/button';
import { ALL_SCOPE, type CollectionScope, type ScopeCounts, UNCLASSIFIED_SCOPE } from '@/lib/collection-scope';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';
import type { CollectionRecord } from '@/types';

/**
 * Chips that narrow the account's channels to one of its collections. With `counts` they show new videos, with `unclassified` they
 * include the channels in none, with `manage` a last chip leads to the collections screen.
 */
export function CollectionFilters({
  collections,
  selected,
  unclassified = false,
  counts,
  manage = false,
  children,
  onSelect,
}: {
  collections: readonly CollectionRecord[];
  selected: CollectionScope;
  unclassified?: boolean;
  counts?: ScopeCounts;
  manage?: boolean;
  children?: ReactNode;
  onSelect: (scope: CollectionScope) => void;
}) {
  const { t } = useI18n();
  const chips: { scope: CollectionScope; label: string; collection?: CollectionRecord; count?: number }[] =
    collections.length === 0
      ? []
      : [
          { scope: ALL_SCOPE, label: t('collections.all') },
          ...collections.map((collection) => ({ scope: collection.id, label: collection.name, collection, count: counts?.byCollection.get(collection.id) })),
          ...(unclassified ? [{ scope: UNCLASSIFIED_SCOPE, label: t('collections.unclassified'), count: counts?.unclassified }] : []),
        ];
  return (
    <section aria-label={t('collections.filter')} className={cn('relative min-w-0 desktop:max-w-full', swipeRowClass)}>
      <div className={cn('flex gap-2 py-1 @max-5xl:[&>button:not([aria-pressed])]:order-first', swipeRowContentClass)}>
        {chips.map(({ scope, label, collection, count }) => (
          <Button
            key={scope}
            variant="outline"
            aria-pressed={selected === scope}
            onClick={() => onSelect(scope)}
            className="h-8 shrink-0 gap-1.5 rounded-full px-3 text-xs aria-pressed:border-primary/50 aria-pressed:bg-accent"
          >
            {collection && <AppearanceIcon icon={collection.icon} className="size-5" />}
            <span className="max-w-40 truncate">{label}</span>
            {count !== undefined && count > 0 && (
              <>
                <span aria-hidden="true" className="text-[11px] font-normal tabular-nums text-muted-foreground">
                  {count > 99 ? '99+' : count}
                </span>
                <span className="sr-only">{t('collections.newVideos', { count })}</span>
              </>
            )}
          </Button>
        ))}
        {children}
        {manage && (
          <Button
            asChild
            variant="ghost"
            className="h-8 shrink-0 gap-1.5 rounded-full border border-dashed border-border px-3 text-xs text-muted-foreground hover:text-foreground"
          >
            {collections.length === 0 ? (
              <Link to="/collections">
                <Plus aria-hidden="true" />
                {t('collections.createFirst')}
              </Link>
            ) : (
              <Link to="/collections" aria-label={t('collections.manage')} title={t('collections.manage')}>
                <FolderCog aria-hidden="true" />
              </Link>
            )}
          </Button>
        )}
      </div>
    </section>
  );
}
