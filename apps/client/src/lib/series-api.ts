import type { SeriesDetailResponse } from '@/types/series.type';
import { request } from './api';
import { path } from './api-request';

interface Options {
  signal?: AbortSignal;
}

export const seriesApi = {
  detail: (seriesId: string, { signal }: Options = {}) => request<SeriesDetailResponse>(path`/series/${seriesId}`, { signal, cache: 'no-store' }),
};
