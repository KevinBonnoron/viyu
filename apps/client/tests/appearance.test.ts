import { accentFor, DEFAULT_ICON, ICON_KEYS, ICONS, iconFor, isIcon } from '../src/lib/appearance';
import { expect, test } from 'bun:test';

test('a stored icon key resolves to its icon and anything else to the default', () => {
  expect(iconFor('rocket')).toBe(ICONS.rocket);
  expect(iconFor(undefined)).toBe(ICONS[DEFAULT_ICON]);
  expect(iconFor('')).toBe(ICONS[DEFAULT_ICON]);
  expect(iconFor('removed-icon')).toBe(ICONS[DEFAULT_ICON]);
  // Inherited object keys are not icons.
  expect(isIcon('constructor')).toBe(false);
  expect(isIcon('toString')).toBe(false);
});

test('icon keys match the server pattern so any of them can be saved', () => {
  for (const key of ICON_KEYS) {
    expect(key).toMatch(/^[a-z0-9-]{1,32}$/);
  }
});

test('only known palettes are accents; an empty or unknown value keeps the application palette', () => {
  expect(accentFor('rose')).toBe('rose');
  expect(accentFor('')).toBeUndefined();
  expect(accentFor(undefined)).toBeUndefined();
  expect(accentFor('neon')).toBeUndefined();
});
