import { Check, FolderPlus, Minus } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { AppearanceIcon } from '@/components/appearance-icon';
import { CollectionDialog } from '@/components/collection-dialog';
import { Button } from '@/components/ui/button';
import type { RowFiling } from '@/hooks/useFiling';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';

function typing(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));
}

/**
 * The profile's collections as toggle buttons for one channel or creator group, plus a button that creates a collection and files
 * the channel into it. A group filed unevenly shows the mixed state; toggling applies to all its channels. With `shortcuts`, the
 * keys 1 to 9 toggle the first nine collections.
 */
export function CollectionPicker({
  filing,
  name,
  shortcuts = false,
  centered = false,
}: {
  filing: RowFiling;
  name: string;
  shortcuts?: boolean;
  centered?: boolean;
}) {
  const { t } = useI18n();
  const [creating, setCreating] = useState(false);
  const latest = useRef(filing);
  useEffect(() => {
    latest.current = filing;
  });
  useEffect(() => {
    if (!shortcuts) {
      return;
    }
    const onKeyDown = (event: KeyboardEvent) => {
      const index = Number(event.key) - 1;
      const collection = latest.current.collections[index];
      if (creating || latest.current.pending || !collection || event.ctrlKey || event.metaKey || event.altKey || typing(event.target)) {
        return;
      }
      event.preventDefault();
      void latest.current.toggle(collection);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [shortcuts, creating]);

  return (
    <div className="space-y-2">
      <fieldset aria-busy={filing.pending || undefined} className={cn('m-0 flex min-w-0 flex-wrap gap-2 border-0 p-0', centered && 'justify-center')}>
        <legend className="sr-only">{t('collections.pickerLabel', { name })}</legend>
        {filing.collections.map((collection, index) => {
          const state = filing.state(collection.id);
          return (
            <Button
              key={collection.id}
              type="button"
              variant="outline"
              aria-pressed={state === 'all' ? true : state === 'some' ? 'mixed' : false}
              aria-keyshortcuts={shortcuts && index < 9 ? String(index + 1) : undefined}
              disabled={!filing.row || filing.pending}
              // A click keeps the focus where it was, so the key that moves on (Enter) still reaches the dialog's own button.
              onMouseDown={shortcuts ? (event) => event.preventDefault() : undefined}
              onClick={() => void filing.toggle(collection)}
              className="h-10 max-w-full gap-2 rounded-full px-3.5 text-sm aria-pressed:border-primary/60 aria-pressed:bg-accent aria-[pressed=mixed]:border-dashed aria-[pressed=mixed]:border-primary/60 aria-[pressed=mixed]:bg-accent/50"
            >
              <AppearanceIcon icon={collection.icon} className="size-6" />
              <span className="min-w-0 truncate">{collection.name}</span>
              {state === 'all' && <Check aria-hidden="true" className="size-4 shrink-0 text-primary" strokeWidth={3} />}
              {state === 'some' && <Minus aria-hidden="true" className="size-4 shrink-0 text-primary" strokeWidth={3} />}
              {shortcuts && index < 9 && (
                <span aria-hidden="true" className="hidden rounded border px-1 text-[0.625rem] font-normal text-muted-foreground sm:inline">
                  {index + 1}
                </span>
              )}
            </Button>
          );
        })}
        <Button
          type="button"
          variant="ghost"
          disabled={!filing.row || filing.pending}
          onMouseDown={shortcuts ? (event) => event.preventDefault() : undefined}
          onClick={() => setCreating(true)}
          className="h-10 gap-2 rounded-full border border-dashed border-border px-3.5 text-sm text-muted-foreground hover:text-foreground"
        >
          <FolderPlus aria-hidden="true" className="size-4" />
          {t('collections.new')}
        </Button>
      </fieldset>
      {filing.failed && (
        <p role="alert" className="text-sm text-destructive">
          {t('collections.fileError')}
        </p>
      )}
      {creating && <CollectionDialog onCreated={(created) => void filing.toggle(created)} onClose={() => setCreating(false)} />}
    </div>
  );
}
