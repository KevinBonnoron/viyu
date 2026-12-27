import type {
  ChannelInfo,
  ChannelLive,
  ChannelResult,
  ChatReplayPage,
  CreatorRecord,
  NewVideosResponse,
  SearchPage,
  Source,
  SourceFeed,
  SourceFeedKind,
  Stats,
  StatsPeriod,
  SubscriptionLive,
  SubscriptionRecord,
  VideoResult,
} from '@/types';
import { type ApiError, apiErrorFrom } from './api-error';
import { path, queryString, type RequestOptions, readResponse, requestInit } from './api-request';
import { apiUrl, pb } from './pocketbase';
import { handleUnauthorized } from './session';

// --- Response types ---------------------------------------------------------------------------------------------

/** What a pasted link names (`POST /api/resolve`): exactly one of a video (a bare record when the server has no details yet) and a channel. */
export interface ResolvedLink {
  video?: VideoResult;
  channel?: ChannelResult;
}

/** What a channel page is told: its identity. Asking also makes the server fetch whatever is due (the channel's details, its listing, the connected session's listing); the videos themselves are read from the `videos` collection. */
export interface ChannelAnswer {
  channel: ChannelInfo;
}

export interface VideoUrl {
  url: string;
}

export interface SeenResult {
  ok: boolean;
}

export interface WatchMarked {
  status: 'marked';
}

/** What an account import restored, by kind. */
export interface ImportSummary {
  subscriptions: number;
  reactions: number;
  history: number;
}

// --- Transport --------------------------------------------------------------------------------------------------

/** The error of a failed response; a 401 also ends the session. */
export async function responseError(response: Response): Promise<ApiError> {
  if (response.status === 401) {
    handleUnauthorized();
  }
  return apiErrorFrom(response.status, await response.json().catch(() => null), 'REQUEST_FAILED', response.headers.get('Retry-After'));
}

/** The one way to call the server's API: `route` is relative to `/api`. */
export function request(route: string, options: RequestOptions & { responseType: 'blob' }): Promise<Blob>;
export function request<T>(route: string, options?: RequestOptions): Promise<T>;
export async function request(route: string, options: RequestOptions = {}): Promise<unknown> {
  const response = await fetch(apiUrl(`/api${route}${queryString(options.query)}`), requestInit(options, pb.authStore.token));
  if (!response.ok) {
    throw await responseError(response);
  }
  return readResponse(response, options.responseType);
}

// --- URLs that are not requests ---------------------------------------------------------------------------------

/** The URL of a video's stream, played by the player rather than fetched. */
function streamUrl(videoId: string, { source }: { source?: string } = {}): string {
  return apiUrl(`/api${path`/stream/${videoId}`}${queryString({ source })}`);
}

/** The URL of a channel's live chat, an event stream opened with `fetch` so that it can carry the session. */
function chatLiveUrl(login: string): string {
  return apiUrl(`/api${path`/chat/live/${login}`}`);
}

// --- Calls ------------------------------------------------------------------------------------------------------

interface Aborts {
  signal?: AbortSignal;
}

export const api = {
  search: (q: string, { source, platform, page = 1, signal }: Aborts & { source?: string; platform?: string; page?: number } = {}) =>
    request<SearchPage>('/search', { query: { q, page, source, platform }, signal }),
  feed: ({ signal }: Aborts = {}) => request<VideoResult[]>('/feed', { signal }),
  recommendations: (video: string, { signal }: Aborts = {}) => request<VideoResult[]>('/recommendations', { query: { video }, signal }),
  stats: (period: StatsPeriod, { signal }: Aborts = {}) => request<Stats>('/stats', { query: { period }, signal, cache: 'no-store' }),
  resolveLink: (url: string, { signal }: Aborts = {}) => request<ResolvedLink>('/resolve', { method: 'POST', body: { url }, signal }),

  videos: {
    get: (videoId: string, { source, chapters, signal }: Aborts & { source?: string; chapters?: boolean } = {}) =>
      request<VideoResult>(path`/video/${videoId}`, { query: { source, chapters }, signal }),
    /** Makes the server ready to play the video; what it learns arrives in the `videos` record. */
    prepare: (videoId: string, { source, hint, signal }: Aborts & { source?: string; hint?: boolean } = {}) =>
      request<void>(path`/video/${videoId}/prepare`, { method: 'POST', query: { source, hint }, signal }),
    /** Has the server fetch the comments; they arrive in `video_comments`. */
    requestComments: (videoId: string, { source, signal }: Aborts & { source?: string } = {}) =>
      request<void>(path`/video/${videoId}/comments`, { method: 'POST', query: { source }, signal }),
    url: (videoId: string, { signal }: Aborts = {}) => request<VideoUrl>(path`/video/${videoId}/url`, { signal }),
    stream: streamUrl,
  },

  channels: {
    get: (channelId: string, { source, retry, signal }: Aborts & { source?: string; retry?: boolean } = {}) =>
      request<ChannelAnswer>(path`/channel/${channelId}`, { query: { source, retry }, signal, cache: 'no-store' }),
    live: (channelId: string, { signal }: Aborts = {}) => request<ChannelLive>(path`/channel/${channelId}/live`, { signal }),
  },

  subscriptions: {
    create: (channelId: string, { creator }: { creator?: string } = {}) =>
      request<SubscriptionRecord>('/subscriptions', { method: 'POST', body: { channelId, creator: creator || undefined } }),
    group: (subscriptionIds: string[], { name }: { name?: string } = {}) =>
      request<SubscriptionRecord[]>('/subscriptions/group', { method: 'POST', body: { subscriptionIds, name } }),
    ungroup: (creator: string) => request<SubscriptionRecord[]>('/subscriptions/ungroup', { method: 'POST', body: { creator } }),
    renameGroup: (creator: string, name: string) => request<CreatorRecord>('/subscriptions/rename-group', { method: 'POST', body: { creator, name } }),
    detach: (subscription: string) => request<SubscriptionRecord[]>('/subscriptions/detach', { method: 'POST', body: { subscription } }),
    live: ({ signal }: Aborts = {}) => request<SubscriptionLive[]>('/subscriptions/live', { signal }),
  },

  notifications: {
    list: ({ signal }: Aborts = {}) => request<NewVideosResponse>('/notifications', { signal, cache: 'no-store' }),
    markSeen: (asOf: string, { channel }: { channel?: string } = {}) =>
      request<SeenResult>('/notifications/seen', { method: 'POST', body: { asOf, channel: channel || undefined } }),
  },

  history: {
    clear: () => request<void>('/history', { method: 'DELETE' }),
  },

  chat: {
    live: chatLiveUrl,
    replay: (videoId: string, from: { offset: number } | { cursor: string }, { signal }: Aborts = {}) =>
      request<ChatReplayPage>(path`/chat/vod/${videoId}`, { query: from, signal, cache: 'no-store' }),
  },

  sources: {
    list: ({ signal }: Aborts = {}) => request<Source[]>('/sources', { signal }),
    connect: (platform: string, cookies: string) => request<Source>(path`/sources/${platform}/connect`, { method: 'POST', body: { cookies } }),
    check: (platform: string) => request<Source>(path`/sources/${platform}/check`, { method: 'POST' }),
    disconnect: (platform: string) => request<void>(path`/sources/${platform}`, { method: 'DELETE' }),
    setEnabled: (platform: string, enabled: boolean) => request<Source>(path`/sources/${platform}/activation`, { method: 'PUT', body: { enabled } }),
    feed: (platform: string, kind: SourceFeedKind, page: number, { signal }: Aborts = {}) =>
      request<SourceFeed>(path`/sources/${platform}/feed`, { query: { kind, page, limit: 30 }, signal }),
    markWatched: (platform: string, videoId: string, playedSeconds: number, durationSeconds: number) =>
      request<WatchMarked>(path`/sources/${platform}/watch`, { method: 'POST', body: { videoId, playedSeconds, durationSeconds } }),
  },

  account: {
    export: () => request('/account/export', { responseType: 'blob' }),
    /** `payload` is the exported file's text, sent as it is. */
    import: (payload: string) => request<ImportSummary>('/account/import', { method: 'POST', body: payload }),
  },
};
