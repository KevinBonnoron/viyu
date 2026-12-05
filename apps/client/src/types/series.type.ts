import type { PocketBaseRecord } from './base.type';
import type { VideoResult } from './platform.type';

/** A `series` record: the stored analysis of one channel's recurring playlist. */
export interface SeriesRecord extends PocketBaseRecord {
  name: string;
  /** The `channels` record the series belongs to. */
  channel: string;
  /** Ordered member `videos` record ids. */
  videos: string[];
  /** The first video's thumbnail, empty when there is none. */
  thumbnail: string;
  /** The newest publication date among the videos (a PocketBase date), empty when none is dated. */
  latest_published: string;
  order: 'episode' | 'publication';
}

export interface SeriesSummary {
  id: string;
  title: string;
  channelId: string;
  channelRecordId: string;
  channelName: string;
  platform: string;
  thumbnail: string;
  videoCount: number;
  latestPublishedAt: string;
  order: 'episode' | 'publication';
}

export interface SeriesItem {
  video: VideoResult;
  episode: number | null;
  season: number | null;
}

/** What a player needs of the list a video is played in (a series, or a playlist of the channel): a title and the videos in playing order. */
export interface PlaybackList {
  id: string;
  title: string;
  items: SeriesItem[];
}

export type Series = SeriesSummary & PlaybackList;

export interface SeriesSync {
  status: 'pending' | 'running' | 'complete';
  loaded: number;
}

export interface SeriesDetailResponse {
  series: Series;
  sync: SeriesSync;
  /** Whether episodes may still be added to the series, and whether missing publication dates are still being looked up. */
  episodes: SeriesSync['status'];
  dates: SeriesSync['status'];
}
