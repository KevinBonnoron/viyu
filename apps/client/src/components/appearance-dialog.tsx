import { Check } from 'lucide-react';
import { type FormEvent, useId, useState } from 'react';
import { AppearanceIcon } from '@/components/appearance-icon';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { accentFor, ICON_KEYS, ICONS, isIcon } from '@/lib/appearance';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';
import { ACCENTS, DEFAULT_ACCENT } from '@/providers/theme-provider';

export interface Appearance {
  name: string;
  /** Key of an appearance icon; empty for the default. */
  icon: string;
  /** Accent palette; empty to follow the application's. */
  theme: string;
}

/**
 * The form that names a profile or a collection and gives it an icon, and a colour when `colour` is set. The dialog closes once
 * `onSave` resolves and shows `errorMessage` (chosen from the failure when a function) when it rejects.
 */
export function AppearanceDialog({
  title,
  nameLabel,
  initial,
  colour,
  submitLabel,
  errorMessage,
  onSave,
  onClose,
}: {
  title: string;
  nameLabel: string;
  initial?: Partial<Appearance>;
  colour: boolean;
  submitLabel: string;
  errorMessage: string | ((cause: unknown) => string);
  onSave: (appearance: Appearance) => Promise<unknown>;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const id = useId();
  const [name, setName] = useState(initial?.name ?? '');
  const [icon, setIcon] = useState(isIcon(initial?.icon) ? initial.icon : '');
  const [theme, setTheme] = useState(accentFor(initial?.theme) ?? '');
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string>();

  const close = () => {
    if (!pending) {
      onClose();
    }
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim() || pending) {
      return;
    }
    setPending(true);
    setError(undefined);
    try {
      await onSave({ name, icon, theme });
      onClose();
    } catch (cause) {
      setError(typeof errorMessage === 'function' ? errorMessage(cause) : errorMessage);
      setPending(false);
    }
  };

  return (
    <Dialog aria-labelledby={`${id}-title`} busy={pending} closeOnBackdrop onClose={close} className="max-w-lg p-0 text-card-foreground sm:p-0">
      {/* The chosen palette scopes the form, so the preview, selection marks and Save button show it. */}
      <form onSubmit={(event) => void submit(event)} data-accent={colour ? theme || DEFAULT_ACCENT : undefined} className="space-y-6 p-6">
        <div className="flex items-center gap-4">
          <AppearanceIcon icon={icon} className="size-14" />
          <h2 id={`${id}-title`} className="text-lg font-semibold tracking-tight">
            {title}
          </h2>
        </div>
        <div className="space-y-2">
          <label htmlFor={`${id}-name`} className="text-sm font-medium">
            {nameLabel}
          </label>
          <Input id={`${id}-name`} value={name} onChange={(event) => setName(event.target.value)} maxLength={40} required autoFocus disabled={pending} />
        </div>
        <fieldset className="space-y-2">
          <legend className="mb-2 text-sm font-medium">{t('appearance.icon')}</legend>
          <div className="grid grid-cols-5 gap-2 sm:grid-cols-10">
            {ICON_KEYS.map((key) => {
              const Icon = ICONS[key];
              const selected = icon === key;
              return (
                <button
                  key={key}
                  type="button"
                  aria-pressed={selected}
                  aria-label={t(`appearance.icons.${key}`)}
                  title={t(`appearance.icons.${key}`)}
                  disabled={pending}
                  onClick={() => setIcon(selected ? '' : key)}
                  className={cn(
                    'grid size-10 place-items-center rounded-xl border text-muted-foreground transition-colors hover:bg-muted',
                    selected && 'border-primary bg-primary/15 text-primary',
                  )}
                >
                  <Icon aria-hidden="true" className="size-5" />
                </button>
              );
            })}
          </div>
        </fieldset>
        {colour && (
          <fieldset className="space-y-2">
            <legend className="mb-2 text-sm font-medium">{t('appearance.colour')}</legend>
            <div className="flex flex-wrap items-center gap-3">
              <Button
                type="button"
                variant="outline"
                size="sm"
                aria-pressed={theme === ''}
                disabled={pending}
                onClick={() => setTheme('')}
                className="rounded-full aria-pressed:border-primary aria-pressed:bg-primary/15"
              >
                {t('appearance.colourDefault')}
              </Button>
              {ACCENTS.map((value) => (
                <button
                  key={value}
                  type="button"
                  data-accent={value}
                  aria-label={t(`settings.appearance.accents.${value}`)}
                  title={t(`settings.appearance.accents.${value}`)}
                  aria-pressed={theme === value}
                  disabled={pending}
                  onClick={() => setTheme(value)}
                  className={cn(
                    'grid size-9 place-items-center rounded-full bg-primary text-primary-foreground transition-transform hover:scale-105',
                    theme === value && 'ring-2 ring-foreground ring-offset-2 ring-offset-card',
                  )}
                >
                  {theme === value && <Check aria-hidden="true" className="size-4" />}
                </button>
              ))}
            </div>
          </fieldset>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" disabled={pending} onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" disabled={pending || !name.trim()}>
            {pending ? t('common.saving') : submitLabel}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
