export interface SubscriptionsSearch {
  tab?: 'videos' | 'series';
  collection?: string;
  channel?: string;
  platform?: string;
  q?: string;
  order?: 'asc' | 'popular';
}

// The router parses each value as JSON when it can: a hand-typed `?q=2024` arrives as a number.
function text(value: unknown): string | undefined {
  const raw = typeof value === 'string' ? value : typeof value === 'number' || typeof value === 'boolean' ? String(value) : '';
  return raw.trim() === '' ? undefined : raw.trim();
}

/** Defaults are left out, so the bare `/subscriptions` link always opens the page unfiltered. */
export function parseSubscriptionsSearch(search: Record<string, unknown>): SubscriptionsSearch {
  return {
    tab: search.tab === 'series' || search.tab === 'videos' ? search.tab : undefined,
    collection: text(search.collection),
    channel: text(search.channel),
    platform: text(search.platform),
    q: text(search.q),
    order: search.order === 'asc' || (search.order === 'popular' && search.tab !== 'series') ? search.order : undefined,
  };
}

export interface HistorySearch {
  collection?: string;
  q?: string;
}

export function parseHistorySearch(search: Record<string, unknown>): HistorySearch {
  return { collection: text(search.collection), q: text(search.q) };
}
