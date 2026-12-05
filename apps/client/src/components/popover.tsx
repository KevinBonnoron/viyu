import { type ReactNode, type RefObject, useId, useRef, useState } from 'react';
import { cn } from '@/lib/utils';

export interface PopoverState {
  trigger: RefObject<HTMLButtonElement | null>;
  panel: RefObject<HTMLDivElement | null>;
  position: { top: number; left: number; maxHeight: number };
  /** Opens the panel under its trigger, kept inside the viewport. */
  open: () => void;
}

/** The anchor of a popover: attach `trigger` to its button and call `open` when it is pressed. */
export function usePopover(): PopoverState {
  const trigger = useRef<HTMLButtonElement | null>(null);
  const panel = useRef<HTMLDivElement>(null);
  const [position, setPosition] = useState({ top: 0, left: 0, maxHeight: 320 });
  const open = () => {
    const bounds = trigger.current?.getBoundingClientRect();
    if (bounds) {
      const top = Math.min(bounds.bottom + 6, window.innerHeight - 200);
      const width = Math.min(352, window.innerWidth - 16);
      setPosition({
        top,
        left: Math.min(Math.max(8, bounds.right - width), window.innerWidth - width - 8),
        maxHeight: window.innerHeight - top - 8,
      });
    }
    panel.current?.showPopover();
  };
  return { trigger, panel, position, open };
}

/**
 * A native popover panel that stays open while its content is used (the viewer toggles several items in a row) and closes on
 * Escape or a click outside. Focus moves into it when it opens and returns to the trigger when it closes.
 */
export function Popover({ state, label, className, children }: { state: PopoverState; label: string; className?: string; children: ReactNode }) {
  const id = useId();
  return (
    <div
      ref={state.panel}
      id={id}
      popover="auto"
      role="dialog"
      aria-label={label}
      style={{ top: state.position.top, left: state.position.left, maxHeight: state.position.maxHeight }}
      className={cn(
        'fixed m-0 w-[min(22rem,calc(100vw-1rem))] overflow-y-auto rounded-xl border bg-popover p-3 text-sm text-popover-foreground shadow-xl',
        className,
      )}
      onToggle={(event) => {
        if (event.newState === 'open') {
          event.currentTarget.querySelector<HTMLElement>('button:not(:disabled)')?.focus();
        } else if (event.currentTarget.contains(document.activeElement) || document.activeElement === document.body) {
          state.trigger.current?.focus();
        }
      }}
    >
      {children}
    </div>
  );
}
