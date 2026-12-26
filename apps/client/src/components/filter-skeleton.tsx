import { Skeleton } from '@/components/ui/skeleton';
import { platformName } from '@/lib/platforms';
import { useI18n } from '@/providers/i18n-provider';

export function FilterSkeleton({ platforms }: { platforms: ReadonlySet<string> }) {
  const { t } = useI18n();
  if (platforms.size < 2) {
    return null;
  }
  return (
    <div aria-hidden="true" className="flex items-center gap-2 text-xs font-medium text-transparent desktop:flex-wrap">
      <Skeleton className="mr-1 hidden h-3 desktop:block">{t('platform.filter')}</Skeleton>
      <Skeleton className="h-10 rounded-full border border-transparent px-3 desktop:h-8">{t('platform.all')}</Skeleton>
      {[...platforms].sort().map((platform) => (
        <Skeleton
          key={platform}
          className="size-10 shrink-0 rounded-full border border-transparent desktop:flex desktop:h-8 desktop:w-auto desktop:gap-1.5 desktop:px-3"
        >
          <span className="hidden size-5 desktop:block" />
          <span className="hidden desktop:inline">{platformName(platform)}</span>
        </Skeleton>
      ))}
    </div>
  );
}
