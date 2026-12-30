export function parseStoredJSON(raw: string | null): unknown {
  if (raw === null) {
    return null;
  }
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export function isStoredObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

// Accessing the storage property itself can throw, so resolve it inside each operation.
function createStorage(area: 'localStorage' | 'sessionStorage') {
  function read(key: string): string | null {
    try {
      return globalThis[area].getItem(key);
    } catch {
      return null;
    }
  }

  function write(key: string, value: unknown, serialize: (value: unknown) => string | undefined = String): void {
    try {
      const encoded = serialize(value);
      if (encoded !== undefined) {
        globalThis[area].setItem(key, encoded);
      }
    } catch {}
  }

  return {
    readString(key: string): string | null {
      return read(key);
    },
    readBoolean(key: string, fallback = false): boolean {
      const value = read(key);
      if (value === 'true') {
        return true;
      }
      if (value === 'false') {
        return false;
      }
      return fallback;
    },
    readNumber(key: string): number | null {
      const raw = read(key);
      if (!raw?.trim()) {
        return null;
      }
      const value = Number(raw);
      return Number.isFinite(value) ? value : null;
    },
    readJSON(key: string): unknown {
      return parseStoredJSON(read(key));
    },
    writeString(key: string, value: string): void {
      write(key, value);
    },
    writeBoolean(key: string, value: boolean): void {
      write(key, value);
    },
    writeNumber(key: string, value: number): void {
      if (Number.isFinite(value)) {
        write(key, value);
      }
    },
    writeJSON(key: string, value: unknown): void {
      write(key, value, JSON.stringify);
    },
    remove(key: string): boolean {
      try {
        globalThis[area].removeItem(key);
        return true;
      } catch {
        return false;
      }
    },
    removeByPrefix(prefix: string): void {
      try {
        const storage = globalThis[area];
        for (const key of Object.keys(storage)) {
          if (key.startsWith(prefix)) {
            storage.removeItem(key);
          }
        }
      } catch {}
    },
  };
}

export const local = createStorage('localStorage');
export const session = createStorage('sessionStorage');
