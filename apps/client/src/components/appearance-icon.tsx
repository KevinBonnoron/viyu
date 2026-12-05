import { iconFor } from '@/lib/appearance';
import { cn } from '@/lib/utils';

/** An icon in a round badge. */
export function AppearanceIcon({ icon, className }: { icon?: string; className?: string }) {
  const Icon = iconFor(icon);
  return (
    <span aria-hidden="true" className={cn('flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/15 text-primary', className)}>
      <Icon className="size-1/2" />
    </span>
  );
}
