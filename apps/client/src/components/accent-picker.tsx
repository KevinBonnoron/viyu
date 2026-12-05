import { Check } from 'lucide-react';
import { useState } from 'react';
import { useUserSettings } from '@/hooks/useUserSettings';
import { accentFor } from '@/lib/appearance';
import { saveSetting } from '@/lib/settings-writes';
import { cn } from '@/lib/utils';
import { useAuth } from '@/providers/auth-provider';
import { useI18n } from '@/providers/i18n-provider';
import { ACCENTS, type Accent, DEFAULT_ACCENT } from '@/providers/theme-provider';

/** The account's accent colour: saved in its settings, so every device the account signs in on shows it. */
export function AccentPicker() {
  const { t } = useI18n();
  const { user } = useAuth();
  const { settings, isReady } = useUserSettings();
  const [failed, setFailed] = useState(false);
  const selected = accentFor(settings?.accent) ?? DEFAULT_ACCENT;

  const choose = async (value: Accent) => {
    if (!user || !isReady || value === selected) {
      return;
    }
    setFailed(false);
    try {
      await saveSetting(user.id, settings, 'accent', value);
    } catch {
      setFailed(true);
    }
  };

  return (
    <fieldset id="settings-accent" className="space-y-3">
      <legend className="mb-3 font-medium">{t('settings.appearance.accent')}</legend>
      <p className="text-sm text-muted-foreground">{t('settings.appearance.accentDescription')}</p>
      <div className="flex flex-wrap items-center gap-3">
        {ACCENTS.map((value) => (
          <button
            key={value}
            type="button"
            data-accent={value}
            aria-label={t(`settings.appearance.accents.${value}`)}
            title={t(`settings.appearance.accents.${value}`)}
            aria-pressed={selected === value}
            disabled={!isReady}
            onClick={() => void choose(value)}
            className={cn(
              'grid size-9 place-items-center rounded-full bg-primary text-primary-foreground transition-transform hover:scale-105 disabled:opacity-50',
              selected === value && 'ring-2 ring-foreground ring-offset-2 ring-offset-card',
            )}
          >
            {selected === value && <Check aria-hidden="true" className="size-4" />}
          </button>
        ))}
      </div>
      {failed && (
        <p role="alert" className="text-sm text-destructive">
          {t('settings.appearance.accentError')}
        </p>
      )}
    </fieldset>
  );
}
