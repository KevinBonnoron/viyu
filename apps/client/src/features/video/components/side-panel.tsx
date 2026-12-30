import { Pin, X } from 'lucide-react';
import { type ReactNode, useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { OPEN_OVERLAY } from '@/features/video/utils/player-keys';
import { useShortcuts } from '@/hooks/useShortcuts';
import { selectSection, sidePanelStorageKey } from '@/lib/side-panel';
import { local } from '@/lib/storage';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';

export interface SidePanelSection {
  id: string;
  label: string;
  icon: ReactNode;
  /** Shown in the panel's header next to the close button. */
  badge?: ReactNode;
  /** Single-letter keyboard shortcut that toggles this section; shown as a colored hint in the tab's tooltip. */
  shortcut?: string;
  /** Whether the panel scrolls this section's content. Content that holds its own scroller sets it to false. */
  scroll?: boolean;
  /**
   * `open` is false while another section is shown: the content stays mounted once it has been opened, so it keeps its
   * state, but should stop doing anything costly. `report` sets the count shown on the section's tab while it is not open
   * (new chat messages, say); report 0 to clear it.
   */
  children: (open: boolean, report: (count: number) => void) => ReactNode;
}

/** Counts above this are shown as "99+", and not tracked any further, so a busy chat does not re-render the panel for every message. */
const INDICATOR_LIMIT = 99;

function usePanelPreference(key: string) {
  const [choice, setChoice] = useState<{ key: string; value: string } | null>(null);
  const stored = useMemo(() => local.readString(key), [key]);
  const save = useCallback(
    (value: string) => {
      setChoice({ key, value });
      local.writeString(key, value);
    },
    [key],
  );
  return [choice?.key === key ? choice.value : stored, save] as const;
}

export function useSidePanel(sections: SidePanelSection[], context: string, preferred: string | undefined, fullscreen: boolean) {
  const { t } = useI18n();
  const panelId = useId();
  const panelRef = useRef<HTMLElement>(null);
  const key = sidePanelStorageKey(context);
  const [stored, saveSection] = usePanelPreference(key);
  const [placement, savePlacement] = usePanelPreference(`${key}:placement`);
  const pinned = placement === 'pinned';
  const pinLabel = t(pinned ? 'player.panel.unpin' : 'player.panel.pin');
  const [mounted, setMounted] = useState<ReadonlySet<string>>(new Set());
  const [indicators, setIndicators] = useState<Record<string, number>>({});
  const reporters = useRef(new Map<string, (count: number) => void>());
  const [overlay, setOverlay] = useState('');
  const selected = fullscreen
    ? overlay
    : selectSection(
        stored,
        sections.map((section) => section.id),
        preferred,
      );
  useEffect(() => {
    if (!fullscreen) {
      setOverlay('');
    }
  }, [fullscreen]);
  const current = sections.find((section) => section.id === selected);

  // One stable reporter per section, so the content's effects do not restart each time the panel renders.
  const reporterFor = useCallback((id: string) => {
    let report = reporters.current.get(id);
    if (!report) {
      report = (count: number) => {
        const value = Math.min(Math.max(0, count), INDICATOR_LIMIT + 1);
        setIndicators((previous) => (previous[id] === value ? previous : { ...previous, [id]: value }));
      };
      reporters.current.set(id, report);
    }
    return report;
  }, []);

  useEffect(() => {
    if (selected) {
      setMounted((previous) => (previous.has(selected) ? previous : new Set(previous).add(selected)));
    }
  }, [selected]);

  const choose = fullscreen ? setOverlay : saveSection;
  const open = !!current;
  useEffect(() => {
    const panel = panelRef.current;
    if (!open || fullscreen || pinned || !panel) {
      return;
    }
    const dismiss = (event: MouseEvent | KeyboardEvent) => {
      if (event instanceof KeyboardEvent && (event.key !== 'Escape' || event.defaultPrevented || document.querySelector(OPEN_OVERLAY))) {
        return;
      }
      if (getComputedStyle(panel).position !== 'absolute') {
        return;
      }
      if (event instanceof KeyboardEvent) {
        event.preventDefault();
        panel.parentElement?.querySelector<HTMLButtonElement>('[data-player-tabs] [aria-pressed="true"]')?.focus({ preventScroll: true });
      } else {
        const target = event.target;
        if (!(target instanceof Element) || panel.contains(target) || target.closest('[data-player-tabs], dialog')) {
          return;
        }
        if (target.closest('[data-player-controls]') && !target.closest('[aria-expanded]')) {
          return;
        }
        // The frame handles playback in capture phase. A dismissal must not also pause the video.
        if (target.matches('.player-frame, .player-frame > video')) {
          event.stopPropagation();
        }
      }
      saveSection('');
    };
    document.addEventListener('click', dismiss, true);
    document.addEventListener('keydown', dismiss);
    return () => {
      document.removeEventListener('click', dismiss, true);
      document.removeEventListener('keydown', dismiss);
    };
  }, [open, fullscreen, pinned, saveSection]);

  // A section's letter toggles it, exactly like its tab does; the hint shows in the tab's tooltip.
  useShortcuts(
    Object.fromEntries(
      sections
        .map((section) => [section.shortcut, section] as const)
        .filter((entry): entry is readonly [string, (typeof sections)[number]] => entry[0] !== undefined)
        .map(([shortcut, section]) => [shortcut.toLowerCase(), () => choose(selected === section.id ? '' : section.id)]),
    ),
    sections.length > 0,
  );

  const tabs = sections.length > 0 && (
    <nav data-player-tabs="" aria-label={t('player.details')} className={cn('player-action-group', fullscreen && !current && 'player-action-overlay')}>
      {sections.map((section) => {
        const count = selected === section.id ? 0 : (indicators[section.id] ?? 0);
        const label =
          count > 0 ? t('player.panel.indicator', { label: section.label, count: count > INDICATOR_LIMIT ? `${INDICATOR_LIMIT}+` : count }) : section.label;
        return (
          <Button
            key={section.id}
            type="button"
            variant="ghost"
            size="icon"
            aria-label={label}
            aria-pressed={selected === section.id}
            aria-controls={panelId}
            title={label}
            data-shortcut={section.shortcut}
            onClick={() => choose(selected === section.id ? '' : section.id)}
          >
            {section.icon}
            {count > 0 && (
              <span
                aria-hidden="true"
                className="absolute -right-1.5 -top-1 min-w-4 rounded-full bg-primary px-1 text-center text-[10px] font-semibold leading-4 text-primary-foreground tabular-nums ring-2 ring-background"
              >
                {count > INDICATOR_LIMIT ? `${INDICATOR_LIMIT}+` : count}
              </span>
            )}
          </Button>
        );
      })}
    </nav>
  );
  const panel = (current || mounted.size > 0) && (
    <section
      id={panelId}
      ref={panelRef}
      data-pinned={pinned}
      aria-label={current?.label}
      hidden={!current}
      className={cn('player-panel min-h-0 min-w-0 flex-col overflow-hidden rounded-2xl border bg-card', current ? 'flex' : 'hidden')}
    >
      <header className="flex shrink-0 items-center justify-between gap-2 border-b py-1.5 pl-4 pr-2">
        {fullscreen && current && tabs}
        <h2 className="min-w-0 truncate text-base font-medium">{current?.label}</h2>
        <span className="flex shrink-0 items-center gap-2">
          {current?.badge}
          {!fullscreen && (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="player-panel-pin size-9 rounded-full aria-pressed:bg-primary/15 aria-pressed:text-primary"
              aria-label={pinLabel}
              title={pinLabel}
              aria-pressed={pinned}
              onClick={() => savePlacement(pinned ? 'floating' : 'pinned')}
            >
              <Pin aria-hidden="true" className={cn('size-4', !pinned && 'rotate-45')} />
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="size-11 rounded-full desktop:size-9"
            aria-label={t('player.panel.close')}
            title={t('player.panel.close')}
            onClick={() => choose('')}
          >
            <X aria-hidden="true" className="size-4" />
          </Button>
        </span>
      </header>
      {sections.map((section) =>
        mounted.has(section.id) || section.id === selected ? (
          <div
            key={section.id}
            hidden={section.id !== selected}
            className={cn(
              'min-h-0 flex-1',
              section.scroll === false ? 'flex flex-col overflow-hidden' : 'overflow-y-auto overscroll-contain [scrollbar-gutter:stable]',
              section.id !== selected && 'hidden',
            )}
          >
            {section.children(section.id === selected, reporterFor(section.id))}
          </div>
        ) : null,
      )}
    </section>
  );
  return { tabs: fullscreen && current ? null : tabs, panel };
}
