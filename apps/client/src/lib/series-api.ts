import type { SeriesDetailResponse, SeriesResponse } from '@/types/series.type';
import { request } from './api';
import { path } from './api-request';

interface Options {
  signal?: AbortSignal;
}

export const seriesApi = {
  list: ({ signal }: Options = {}) => request<SeriesResponse>('/series', { signal, cache: 'no-store' }),
  detail: (seriesId: string, { signal }: Options = {}) => request<SeriesDetailResponse>(path`/series/${seriesId}`, { signal, cache: 'no-store' }),
};
