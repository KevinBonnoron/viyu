import {
  Baby,
  BookOpen,
  Bot,
  Cat,
  Coffee,
  Crown,
  Dog,
  Film,
  Flame,
  Gamepad2,
  Ghost,
  GraduationCap,
  Heart,
  Leaf,
  type LucideIcon,
  Music,
  Rocket,
  Smile,
  Star,
  UserRound,
  Zap,
} from 'lucide-react';
// Relative import: `bun test` does not resolve the `@/` alias.
import { ACCENTS, type Accent } from '../providers/theme-provider';

/** Icons a profile or a collection can show. Keys are stored on the record. */
export const ICONS = {
  'user-round': UserRound,
  smile: Smile,
  ghost: Ghost,
  cat: Cat,
  dog: Dog,
  rocket: Rocket,
  'gamepad-2': Gamepad2,
  music: Music,
  film: Film,
  'book-open': BookOpen,
  'graduation-cap': GraduationCap,
  baby: Baby,
  heart: Heart,
  star: Star,
  flame: Flame,
  leaf: Leaf,
  zap: Zap,
  coffee: Coffee,
  crown: Crown,
  bot: Bot,
} as const satisfies Record<string, LucideIcon>;

type IconKey = keyof typeof ICONS;
export const ICON_KEYS = Object.keys(ICONS) as IconKey[];
export const DEFAULT_ICON: IconKey = 'user-round';

export function isIcon(value: unknown): value is IconKey {
  return typeof value === 'string' && Object.hasOwn(ICONS, value);
}

/** The icon component for a stored key; an unknown or empty key falls back to the default icon. */
export function iconFor(value?: string): LucideIcon {
  return isIcon(value) ? ICONS[value] : ICONS[DEFAULT_ICON];
}

/** The accent palette for a stored value, or undefined to keep the application's palette. */
export function accentFor(value?: string): Accent | undefined {
  return ACCENTS.find((accent) => accent === value);
}
