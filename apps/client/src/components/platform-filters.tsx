import { PlatformBadge } from '@/components/platform-badge';
import { Button } from '@/components/ui/button';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { platformName } from '@/lib/platforms';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';

const chipClass =
  'rounded-full text-xs aria-pressed:border-primary aria-pressed:bg-primary/15 desktop:h-8 desktop:px-3 desktop:aria-pressed:border-primary/40 desktop:aria-pressed:bg-accent';

export function PlatformFilters({
  platforms,
  selected,
  onChange,
  expanded,
}: {
  platforms: string[];
  selected?: string;
  onChange: (platform?: string) => void;
  expanded?: boolean;
}) {
  const { t } = useI18n();
  const desktop = useMediaQuery('(min-width: 768px) and (hover: hover) and (pointer: fine)');
  if (platforms.length < 2) {
    return null;
  }
  return (
    <section aria-label={t('platform.filter')} className={cn('flex items-center gap-2 desktop:flex-wrap', expanded && 'flex-wrap')}>
      <span className={expanded ? 'w-full text-sm font-medium' : 'mr-1 hidden text-xs font-medium text-muted-foreground desktop:inline'}>
        {t('platform.filter')}
      </span>
      <Button variant="outline" aria-pressed={!selected} onClick={() => onChange()} className={cn(chipClass, 'px-3')}>
        {t('platform.all')}
      </Button>
      {platforms.map((platform) => (
        <Button
          key={platform}
          variant="outline"
          aria-label={platformName(platform)}
          title={desktop ? undefined : platformName(platform)}
          aria-pressed={selected === platform}
          onClick={() => onChange(platform)}
          className={cn(chipClass, expanded ? 'gap-1.5 px-3' : 'size-10 px-0 desktop:w-auto desktop:gap-1.5')}
        >
          <PlatformBadge
            platform={platform}
            decorative
            className="size-6 border-0 bg-transparent shadow-none desktop:size-5 [&_svg]:size-5 desktop:[&_svg]:size-4"
          />
          <span className={expanded ? undefined : 'hidden desktop:inline'}>{platformName(platform)}</span>
        </Button>
      ))}
    </section>
  );
}
