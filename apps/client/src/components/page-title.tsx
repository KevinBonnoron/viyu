import { Search, X } from 'lucide-react';
import { type ReactNode, useId, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';

export const pageTabs =
  'order-last flex h-10 w-full min-w-0 gap-4 overflow-x-auto overscroll-x-contain [scrollbar-width:none] @3xl:order-none @3xl:ml-5 @3xl:h-[60px] @3xl:w-auto @3xl:gap-5';
export const pageTab =
  'inline-flex shrink-0 items-center gap-1.5 border-b-2 border-transparent text-sm font-semibold text-muted-foreground hover:text-foreground focus-visible:ring-inset focus-visible:ring-offset-0 aria-[current=page]:border-primary aria-[current=page]:text-primary aria-selected:border-primary aria-selected:text-primary aria-pressed:border-primary aria-pressed:text-primary';
export const pageCount = 'text-[11px] font-normal tabular-nums text-muted-foreground sm:text-xs';

interface PageTitleProps {
  children: ReactNode;
  description?: ReactNode;
  tabs?: ReactNode;
  actions?: ReactNode;
  search?: { label: string; value: string; onChange: (value: string) => void };
  embedded?: boolean;
}

export function PageTitle({ children, description, tabs, actions, search, embedded }: PageTitleProps) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const shown = !!search && (open || !!search.value);
  const rowId = useId();
  const input = useRef<HTMLInputElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const openSearch = () => {
    // Phones only show the keyboard for a focus made within the tap itself.
    flushSync(() => setOpen(true));
    input.current?.focus();
  };
  const closeSearch = () => {
    search?.onChange('');
    setOpen(false);
    toggle.current?.focus();
  };
  return (
    <header data-page-title="" className={cn('@container', !embedded && '-mt-3 desktop:-mt-6')}>
      <div className={cn('flex flex-wrap items-center gap-x-1 @3xl:gap-x-2', !embedded && 'min-h-12 border-b @3xl:min-h-[60px] @3xl:flex-nowrap')}>
        <h1
          data-overflow-title={typeof children === 'string' ? '' : undefined}
          className="min-w-0 text-lg font-bold leading-tight tracking-tight [overflow-wrap:anywhere] @3xl:text-2xl"
        >
          {children}
        </h1>
        {description && <div className="sr-only">{description}</div>}
        {tabs}
        <span aria-hidden="true" className={cn('ml-auto', !embedded && 'min-h-11')} />
        {search && (
          <Button
            ref={toggle}
            type="button"
            variant="ghost"
            size="icon"
            aria-label={search.label}
            aria-expanded={shown}
            aria-controls={rowId}
            onClick={shown ? closeSearch : openSearch}
            className="aria-expanded:bg-accent aria-expanded:text-primary"
          >
            <Search aria-hidden="true" className="size-[18px]" />
          </Button>
        )}
        {actions}
      </div>
      {search && (
        <div id={rowId} hidden={!shown} className="mt-2 flex items-center gap-1">
          <Input
            ref={input}
            type="search"
            aria-label={search.label}
            placeholder={search.label}
            value={search.value}
            onChange={(event) => search.onChange(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Escape' && !event.nativeEvent.isComposing) {
                event.preventDefault();
                closeSearch();
              }
            }}
            className="min-w-0 flex-1"
          />
          <Button type="button" variant="ghost" size="icon" aria-label={t('search.quick.close')} onClick={closeSearch}>
            <X aria-hidden="true" />
          </Button>
        </div>
      )}
    </header>
  );
}

export function PageTitleSkeleton({ embedded }: { embedded?: boolean }) {
  return (
    <div aria-hidden="true">
      <PageTitle embedded={embedded}>
        <span className="block h-lh w-72 max-w-full animate-pulse rounded-lg bg-muted" />
      </PageTitle>
    </div>
  );
}
