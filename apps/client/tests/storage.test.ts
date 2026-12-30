import { isStoredObject, local, session } from '../src/lib/storage';
import { afterEach, beforeEach, describe, expect, test } from 'bun:test';

// Like Web Storage, only stored keys are enumerable, not the methods.
class MemoryStorage {
  [key: string]: unknown;

  public getItem(key: string) {
    return this[key] ?? null;
  }

  public setItem(key: string, value: string) {
    this[key] = String(value);
  }

  public removeItem(key: string) {
    Reflect.deleteProperty(this, key);
  }
}

describe('browser storage', () => {
  const areas = ['localStorage', 'sessionStorage'] as const;
  const previous = new Map<string, PropertyDescriptor>();

  beforeEach(() => {
    for (const area of areas) {
      const descriptor = Object.getOwnPropertyDescriptor(globalThis, area);
      if (descriptor) {
        previous.set(area, descriptor);
      }
      Object.defineProperty(globalThis, area, { configurable: true, value: new MemoryStorage() });
    }
  });

  afterEach(() => {
    for (const area of areas) {
      const descriptor = previous.get(area);
      if (descriptor) {
        Object.defineProperty(globalThis, area, descriptor);
      } else {
        Reflect.deleteProperty(globalThis, area);
      }
    }
    previous.clear();
  });

  test('a closed panel is distinct from an unset preference and does not leak into session storage', () => {
    local.writeString('panel', '');
    expect(local.readString('panel')).toBe('');
    expect(session.readString('panel')).toBeNull();
    session.writeString('panel', 'comments');
    expect(local.remove('panel')).toBe(true);
    expect(local.readString('panel')).toBeNull();
    expect(session.readString('panel')).toBe('comments');
  });

  test('only true and false override the caller’s boolean default', () => {
    for (const fallback of [true, false]) {
      local.remove('card');
      expect(local.readBoolean('card', fallback)).toBe(fallback);
      for (const raw of ['1', '0', '', 'yes']) {
        localStorage.setItem('card', raw);
        expect(local.readBoolean('card', fallback)).toBe(fallback);
      }
      local.writeBoolean('card', !fallback);
      expect(localStorage.getItem('card')).toBe(String(!fallback));
      expect(local.readBoolean('card', fallback)).toBe(!fallback);
    }
  });

  test('blank and invalid numbers are not zero and non-finite writes preserve the last valid measurement', () => {
    expect(local.readNumber('rate')).toBeNull();
    for (const raw of ['', '  ', 'NaN', 'Infinity', '12px']) {
      localStorage.setItem('rate', raw);
      expect(local.readNumber('rate')).toBeNull();
    }
    local.writeNumber('rate', 0);
    expect(local.readNumber('rate')).toBe(0);
    local.writeNumber('rate', 1.25);
    local.writeNumber('rate', Number.POSITIVE_INFINITY);
    expect(local.readNumber('rate')).toBe(1.25);
  });

  test('a corrupt playback handoff is discarded and a failed serialization preserves the previous one', () => {
    sessionStorage.setItem('playback', '{broken');
    expect(session.readJSON('playback')).toBeNull();
    const intent = { video: 'v', paused: false };
    session.writeJSON('playback', intent);
    session.writeJSON('playback', { video: 1n });
    expect(session.readJSON('playback')).toEqual(intent);
    expect(isStoredObject(session.readJSON('playback'))).toBe(true);
    session.writeJSON('playback', [intent]);
    expect(isStoredObject(session.readJSON('playback'))).toBe(false);
    expect(isStoredObject(null)).toBe(false);
  });

  test('clearing one account’s positions leaves other accounts and session storage intact', () => {
    local.writeString('pos:a:1', 'first');
    local.writeString('pos:a:2', 'second');
    local.writeString('pos:ab:1', 'other');
    session.writeString('pos:a:1', 'session');
    local.removeByPrefix('pos:a:');
    expect(local.readString('pos:a:1')).toBeNull();
    expect(local.readString('pos:a:2')).toBeNull();
    expect(local.readString('pos:ab:1')).toBe('other');
    expect(session.readString('pos:a:1')).toBe('session');
  });

  test('a full store still serves the last saved preference', () => {
    session.writeBoolean('private', true);
    Object.defineProperty(sessionStorage, 'setItem', {
      value() {
        throw new DOMException('Full', 'QuotaExceededError');
      },
    });
    session.writeBoolean('private', false);
    expect(session.readBoolean('private')).toBe(true);
  });

  test('denied access to the storage property falls back without blocking cleanup', () => {
    for (const area of areas) {
      Object.defineProperty(globalThis, area, {
        configurable: true,
        get() {
          throw new DOMException('Blocked', 'SecurityError');
        },
      });
    }
    for (const store of [local, session]) {
      store.writeString('section', 'comments');
      store.writeBoolean('card', false);
      store.writeNumber('rate', 1);
      store.writeJSON('playback', { paused: true });
      store.removeByPrefix('pos:');
      expect(store.readString('section')).toBeNull();
      expect(store.readBoolean('card', true)).toBe(true);
      expect(store.readNumber('rate')).toBeNull();
      expect(store.readJSON('playback')).toBeNull();
      expect(store.remove('playback')).toBe(false);
    }
  });
});
