import { Skeleton } from '@/components/ui/skeleton';
import { platformName } from '@/lib/platforms';
import { useI18n } from '@/providers/i18n-provider';

export function FilterSkeleton({ platforms }: { platforms: ReadonlySet<string> }) {
  const { t } = useI18n();
  if (platforms.size < 2) {
    return null;
  }
  return (
    <div aria-hidden="true" className="flex flex-wrap items-center gap-2 text-xs font-medium text-transparent">
      <Skeleton className="mr-1 h-3">{t('platform.filter')}</Skeleton>
      <Skeleton className="h-8 rounded-full border border-transparent px-3">{t('platform.all')}</Skeleton>
      {[...platforms].sort().map((platform) => (
        <Skeleton key={platform} className="flex h-8 gap-1.5 rounded-full border border-transparent px-3">
          <span className="size-5" />
          {platformName(platform)}
        </Skeleton>
      ))}
    </div>
  );
}
