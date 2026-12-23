import { Link } from '@tanstack/react-router';
import { CircleAlert, FileText, ListVideo, MessageSquare, RotateCcw, SkipForward, Sparkles } from 'lucide-react';
import { type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { PageTitle, PageTitleSkeleton } from '@/components/page-title';
import { SeriesEpisodeList, SeriesSyncStatus } from '@/components/series';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { SidePanel, type SidePanelSection } from '@/features/video/components/side-panel';
import { SponsorSkipNotice } from '@/features/video/components/sponsor-skip-notice';
import { VideoChat } from '@/features/video/components/video-chat';
import { VideoComments } from '@/features/video/components/video-comments';
import { VideoControls } from '@/features/video/components/video-controls';
import { VideoDescription } from '@/features/video/components/video-description';
import { NEXT_EPISODE_COUNTDOWN, NextEpisodeCard, SuggestionsCard } from '@/features/video/components/video-end-screen';
import { VideoInformation } from '@/features/video/components/video-information';
import { VideoRecommendations } from '@/features/video/components/video-recommendations';
import { ShareDialog } from '@/features/video/components/video-share-dialog';
import { useAutoplay } from '@/features/video/hooks/use-autoplay';
import { useHlsPlayback } from '@/features/video/hooks/use-hls-playback';
import { useKeepAwake } from '@/features/video/hooks/use-keep-awake';
import { usePlaybackCheckpoint } from '@/features/video/hooks/use-playback-checkpoint';
import { usePlayerFullscreen } from '@/features/video/hooks/use-player-fullscreen';
import { usePlayerLayout, useSidePanelPlacement } from '@/features/video/hooks/use-player-layout';
import { useRecommendations } from '@/features/video/hooks/use-recommendations';
import { useResumePosition } from '@/features/video/hooks/use-resume-position';
import { useSponsorSkip } from '@/features/video/hooks/use-skip-notice';
import { useSourceWatch } from '@/features/video/hooks/use-source-watch';
import { useSponsorSegments } from '@/features/video/hooks/use-sponsor-segments';
import { streamRestartPosition } from '@/features/video/utils/hls-recovery';
import { audioPreservingRef } from '@/features/video/utils/video-audio';
import { videoRecordToResult } from '@/features/video/utils/video-utils';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useChannelLive } from '@/hooks/useChannelLive';
import { useChannelProfile } from '@/hooks/useChannelProfile';
import { usePlaylistPlayback } from '@/hooks/usePlaylistPlayback';
import { useSeriesDetails } from '@/hooks/useSeriesRecords';
import { useStoredVideo } from '@/hooks/useStoredVideo';
import { useChannelSubscription } from '@/hooks/useSubscriptions';
import { useHideSubscriberOnly, useHideWatched, useUserSettings } from '@/hooks/useUserSettings';
import { useVideoReaction, useVideoStatuses } from '@/hooks/useVideoStatuses';
import { api } from '@/lib/api';
import { type ApiError, requestError } from '@/lib/api-error';
import { ChannelLink, useOpenVideo } from '@/lib/links';
import { setReaction } from '@/lib/reactions';
import { endScreenKind, endScreenSuggestions, videoKey } from '@/lib/recommendations';
import { seededVideoMeta, type VideoRef } from '@/lib/records';
import { COMMENTS_SECTION, commentsMode, isLiveChat } from '@/lib/side-panel';
import { cn } from '@/lib/utils';
import { useAuth } from '@/providers/auth-provider';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';
import { usePlaybackPrivacy } from '@/providers/playback-privacy-provider';
import { useSources } from '@/providers/sources-provider';
import type { SponsorSegment, VideoResult } from '@/types';

// Without a poster, Android WebView paints its own grey play icon over the frame until the first frame is decoded. Once it is,
// the poster goes: a paused video (autoplay off or blocked) would otherwise keep showing it instead of that frame.
const TRANSPARENT_POSTER = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7';

function PlayerLayout({ children, panel, loading }: { children: ReactNode; panel: ReactNode; loading?: boolean }) {
  const pageRef = useRef<HTMLDivElement>(null);
  const placement = useSidePanelPlacement(pageRef);
  return (
    <div ref={pageRef} data-player-layout={placement} className="w-full space-y-5" aria-busy={loading}>
      <div className={panel ? 'beside:flex beside:items-stretch beside:gap-4' : undefined}>
        <div className="min-w-0 space-y-5 beside:flex-1">{children}</div>
        {panel && <div className="stacked:mt-5 beside:flex beside:shrink-0">{panel}</div>}
      </div>
    </div>
  );
}

function InformationSkeleton() {
  return (
    <div aria-hidden="true" className="@container/information">
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
        <div className="flex w-full min-w-0 flex-wrap items-center gap-x-4 gap-y-3 @3xl/information:w-auto @3xl/information:flex-1">
          <div className="flex min-w-0 flex-1 items-center gap-3 @3xl/information:flex-none">
            <Skeleton className="size-12 shrink-0 rounded-full" />
            <div className="min-w-0 space-y-0.5">
              <Skeleton className="h-5 w-28 max-w-full" />
              <Skeleton className="h-4 w-20 max-w-full" />
            </div>
          </div>
          <Skeleton className="h-8 w-24 rounded-full" />
          <div className="w-full @3xl/information:w-auto">
            <Skeleton className="h-5 w-36" />
          </div>
        </div>
        <div className="flex w-full justify-between gap-2 @3xl/information:w-auto">
          <Skeleton className="h-8 w-24 rounded-full" />
          <Skeleton className="h-8 w-32 rounded-full" />
        </div>
      </div>
    </div>
  );
}

export function PlayerSkeleton() {
  const { t } = useI18n();
  const frameRef = useRef<HTMLDivElement>(null);
  const informationRef = useRef<HTMLDivElement>(null);
  const maxHeight = usePlayerLayout(frameRef, informationRef, false, []);
  return (
    <PlayerLayout loading panel={<SidePanel sections={[]} context="video" loading />}>
      <Skeleton ref={frameRef} role="status" aria-label={t('common.loading')} className="aspect-video w-full rounded-2xl" style={{ maxHeight }} />
      <PageTitleSkeleton description={false} />
      <div ref={informationRef}>
        <InformationSkeleton />
      </div>
    </PlayerLayout>
  );
}

/** Plays the video of a `videos` record; another video, series or playlist context remounts the player. */
export function PlayerScreen({
  video,
  source,
  series,
  playlist,
  startAt,
}: {
  video: VideoRef;
  source?: string;
  series?: string;
  playlist?: string;
  startAt?: number;
}) {
  return (
    <VideoPlayer
      key={`${source ?? 'public'}:${video.id}:${series ?? ''}:${playlist ?? ''}`}
      videoId={video.id}
      nativeId={video.nativeId}
      source={source}
      seriesId={series}
      playlistId={playlist}
      startAt={startAt}
    />
  );
}

function VideoPlayer({
  videoId,
  nativeId,
  source,
  seriesId,
  playlistId,
  startAt,
}: {
  videoId: string;
  nativeId: string;
  source?: string;
  seriesId?: string;
  playlistId?: string;
  startAt?: number;
}) {
  const { t } = useI18n();
  const { user } = useAuth();
  const openVideo = useOpenVideo();
  const { privatePlayback } = usePlaybackPrivacy();
  const seriesDetails = useSeriesDetails(seriesId);
  const playlistPlayback = usePlaylistPlayback(seriesId ? undefined : playlistId);
  const list = seriesId ? seriesDetails.series : playlistPlayback.list;
  const listError = seriesId ? seriesDetails.error : playlistPlayback.error;
  const retryList = seriesId ? seriesDetails.retry : playlistPlayback.retry;
  const listContext = useMemo(() => (seriesId ? { series: seriesId } : playlistId ? { playlist: playlistId } : null), [seriesId, playlistId]);
  const { sources } = useSources();
  const sourceInfo = sources.find((item) => item.platform === source);
  const canMarkWatched = !!(source && sourceInfo?.enabled && sourceInfo.capabilities.includes('history-write'));
  const videoRef = useRef<HTMLVideoElement>(null);
  const attachVideo = useMemo(() => audioPreservingRef(videoRef), []);
  const frameRef = useRef<HTMLElement>(null);
  const informationRef = useRef<HTMLDivElement>(null);
  const mounted = useRef(true);
  const advancedOnEnd = useRef(false);
  const sponsorSkipPending = useRef(false);
  const [ended, setEnded] = useState(false);
  const [framedVersion, setFramedVersion] = useState<number>();
  const [activeSponsorSegment, setActiveSponsorSegment] = useState<SponsorSegment | null>(null);
  const { reaction, isReady: reactionReady } = useVideoReaction(videoId);
  const { settings, isReady: preferencesLoaded, isError: preferencesFailed } = useUserSettings();
  const [qualityOverride, setQualityOverride] = useState<string>();
  const [audioLanguage, setAudioLanguage] = useState('original');
  const quality = qualityOverride ?? (settings?.playback_quality || 'auto');
  const autoSkipSponsors = settings?.auto_skip_sponsors ?? false;
  const [videoMeta, setVideoMeta] = useState<VideoResult | null>(null);
  const [metaError, setMetaError] = useState<TranslationKey | null>(null);
  const [metaRetry, setMetaRetry] = useState(0);
  const [streamUrl, setStreamUrl] = useState<string>();
  const [streamVersion, setStreamVersion] = useState(0);
  const [streamError, setStreamError] = useState<TranslationKey | null>(null);

  // The details can take seconds to come from the platform; what is stored since the video was listed shows meanwhile.
  const stored = useStoredVideo(videoId);
  const known = videoMeta ?? (stored && stored.duration > 0 && !stored.metadata?.live ? stored : null);
  const resume = useResumePosition({ videoId, startAt, video: known });
  const { moveTo: moveResumeTo, applyTo: applyResume } = resume;
  const checkpoint = usePlaybackCheckpoint({
    videoRef,
    videoId,
    seriesId,
    live: videoMeta ? !!videoMeta.live : undefined,
    resumeAt: resume.resumeAt,
    resumeReady: resume.ready,
    initialRow: resume.initialRow,
  });
  const { persist, deactivate, resetSample } = checkpoint;
  const sourceWatch = useSourceWatch({ source, videoId, enabled: canMarkWatched, videoRef, progress: checkpoint.progress, persist });
  const autoplay = useAutoplay({ videoRef, videoId, source, defaultAutoplay: settings?.autoplay ?? true, streamVersion });
  const playerFullscreen = usePlayerFullscreen(frameRef, videoRef);
  const { fullscreen, immersive } = playerFullscreen;
  const playerMaxHeight = usePlayerLayout(frameRef, informationRef, fullscreen, [videoMeta, stored, source, canMarkWatched, privatePlayback]);
  useKeepAwake(videoRef, streamVersion);
  const { noticeVisible, skip: skipSponsor } = useSponsorSkip({
    videoRef,
    version: streamVersion,
    pending: sponsorSkipPending,
    clearActive: setActiveSponsorSegment,
  });

  const sponsorSegments = useSponsorSegments(videoMeta?.platform === 'youtube' ? nativeId : undefined);
  const channelProfile = useChannelProfile(videoMeta?.channelId || stored?.channel || null);
  const channelAvatar = channelProfile?.thumbnail ?? '';
  const channelSubscriberCount = channelProfile?.totals?.subscribers || null;
  const preview = useMemo(() => {
    const result = stored && channelProfile ? videoRecordToResult({ ...stored, expand: { channel: channelProfile } }) : null;
    return result?.title ? { ...result, source } : null;
  }, [stored, channelProfile, source]);
  const shown = videoMeta ?? preview;
  // The audience of a stream moves: it is asked again every minute (the server caches a channel's status that long).
  const liveNow = useChannelLive(videoMeta?.live ? videoMeta.channelId : '', 60_000);
  const [reactionPending, setReactionPending] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [reactionError, setReactionError] = useState(false);
  const subscription = useChannelSubscription(
    shown ? { id: shown.channelId, platform: shown.platform, name: shown.channelName, thumbnail: shown.channelThumbnail || channelAvatar } : null,
  );
  const listIndex = list && videoMeta ? list.items.findIndex((item) => item.video.id === videoId) : -1;
  const nextEpisode = listIndex >= 0 ? list?.items[listIndex + 1] : undefined;
  const contextError = listError ?? (list && videoMeta && listIndex < 0 ? 'series.invalidContext' : null);
  const listContinuation = useRef<{ video: VideoResult; context: NonNullable<typeof listContext> } | null>(null);

  useEffect(() => {
    listContinuation.current = listContext && nextEpisode && !contextError ? { video: nextEpisode.video, context: listContext } : null;
  }, [listContext, nextEpisode, contextError]);

  // What shows over the video once it ended: the next episode, or a replay with recommendations (never for a stream).
  const hasNext = !!(listContext && nextEpisode && !contextError);
  const endKind = endScreenKind({ live: !!videoMeta?.live, hasNextEpisode: hasNext });
  const autoplayOn = settings?.autoplay ?? true;
  const listKeys = list ? new Set(list.items.map((item) => videoKey(item.video))) : undefined;
  const recommendations = useRecommendations(videoId, !!videoMeta);
  const recommendationIds = useMemo(() => recommendations.videos.map((video) => video.id), [recommendations.videos]);
  const recommendationStatuses = useVideoStatuses(recommendationIds);
  const hideWatched = useHideWatched();
  const hideSubscriberOnly = useHideSubscriberOnly();
  const suggestionsShown = ended && endKind === 'suggestions';
  const { isError: suggestionStatusesFailed, retry: retrySuggestionStatuses } = recommendationStatuses;
  // Failed chunks stay failed until retried; reaching the end screen is when their statuses are needed. Once per end screen:
  // a retry that fails again would otherwise retry in a loop.
  const retriedSuggestionStatuses = useRef(false);
  useEffect(() => {
    if (!suggestionsShown) {
      retriedSuggestionStatuses.current = false;
    } else if (suggestionStatusesFailed && !retriedSuggestionStatuses.current) {
      retriedSuggestionStatuses.current = true;
      retrySuggestionStatuses();
    }
  }, [suggestionsShown, suggestionStatusesFailed, retrySuggestionStatuses]);
  // Unknown settings or statuses (still loading, or failed) cannot tell which videos to hide: the end screen offers Replay alone.
  const endSuggestions =
    suggestionsShown && preferencesLoaded && recommendationStatuses.isReady && !suggestionStatusesFailed
      ? endScreenSuggestions(recommendations.videos, recommendationStatuses.statuses, {
          exclude: listKeys,
          currentId: videoId,
          hideWatched,
          hideSubscriberOnly,
        })
      : [];

  // The player of another video starts from a clean end: no overlay, no pending advance.
  useEffect(() => {
    advancedOnEnd.current = false;
    setEnded(false);
  }, [videoId, streamVersion]);

  const advance = useCallback(() => {
    if (advancedOnEnd.current) {
      return;
    }
    advancedOnEnd.current = true;
    void checkpoint.whenSaved().then(() => {
      const continuation = listContinuation.current;
      if (mounted.current && continuation) {
        void openVideo(continuation.video, { ...continuation.context, source });
      } else {
        advancedOnEnd.current = false;
      }
    });
  }, [checkpoint, openVideo, source]);

  const replay = () => {
    const video = videoRef.current;
    if (!video) {
      return;
    }
    setEnded(false);
    autoplay.setPlaybackPaused(false);
    video.currentTime = 0;
    void video.play().catch(() => undefined);
  };

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  useAbortableEffect(
    async (signal) => {
      setMetaError(null);
      // A redirect that already fetched these details (a pasted link) hands them over instead of asking again.
      const seeded = source ? undefined : seededVideoMeta(videoId);
      if (seeded && metaRetry === 0) {
        setVideoMeta(seeded);
        return;
      }
      setVideoMeta(null);
      try {
        const data = await api.videos.get(videoId, { source, signal, chapters: true });
        if (!signal.aborted) {
          setVideoMeta(data);
        }
      } catch (failure) {
        if (!signal.aborted) {
          setMetaError(requestError(failure));
        }
      }
    },
    [videoId, source, metaRetry],
  );

  // A new stream: the element and the hls.js engine are made again for the new version.
  const startStream = useCallback(() => {
    setStreamError(null);
    deactivate();
    setStreamUrl(api.videos.stream(videoId, { source }));
    setStreamVersion((value) => value + 1);
  }, [videoId, source, deactivate]);

  // The stream starts once everything that decides how it starts is known: the video, the settings and the resume position.
  const streamReady = !!videoMeta && (preferencesLoaded || preferencesFailed) && resume.ready;
  useEffect(() => {
    if (streamReady) {
      startStream();
    }
  }, [streamReady, startStream]);

  const samplePlayback = (includePlaybackBoundary = false) => {
    checkpoint.sample(includePlaybackBoundary);
    void sourceWatch.submit();
  };

  const startPlayback = () => {
    const video = videoRef.current;
    if (!video || video.seeking) {
      return;
    }
    samplePlayback(true);
    checkpoint.activate();
  };

  const stopPlayback = () => {
    samplePlayback();
    deactivate();
  };

  // A live stream has no position to return to: it restarts at its live edge.
  const restartStream = () => {
    moveResumeTo(streamRestartPosition(!!videoMeta?.live, resume.resumeAt.current, videoRef.current?.currentTime ?? 0));
    startStream();
  };

  const mediaError = (failure?: ApiError) => {
    deactivate();
    // A refusal the server explains (rate limit, subscribers only, disabled source…) is shown as such.
    const explained = failure ? requestError(failure) : null;
    setStreamError(explained && explained !== 'errors.requestFailed' ? explained : 'player.streamFailed');
  };

  const {
    qualities,
    actualQuality,
    audioTracks,
    loading: manifestLoading,
  } = useHlsPlayback({
    videoRef,
    url: streamUrl,
    version: streamVersion,
    quality,
    audioLanguage,
    originalLanguage: videoMeta?.originalLanguage ?? '',
    resumeAt: resume.resumeAt,
    onFatal: mediaError,
    onReload: restartStream,
  });
  const displayedQuality =
    quality === 'auto' || qualities.length === 0 ? 'auto' : String(qualities.find((height) => height <= Number(quality)) ?? qualities.at(-1));

  const toggleReaction = async (kind: 'like' | 'dislike') => {
    if (!user || !shown || !reactionReady || reactionPending) {
      return;
    }
    setReactionPending(true);
    setReactionError(false);
    try {
      await setReaction(user.id, videoId, reaction === kind ? null : kind);
    } catch {
      setReactionError(true);
    } finally {
      setReactionPending(false);
    }
  };

  const seekTo = useCallback(
    (seconds: number) => {
      const video = videoRef.current;
      if (video && video.readyState > 0) {
        video.currentTime = seconds;
      } else {
        moveResumeTo(seconds);
      }
    },
    [moveResumeTo],
  );

  const updateSponsorSegment = useCallback(() => {
    const video = videoRef.current;
    if (!video || video.readyState === 0) {
      return;
    }
    const segment = sponsorSegments.find(({ start, end }) => video.currentTime >= start && video.currentTime < end) ?? null;
    setActiveSponsorSegment(segment);
    if (segment && autoSkipSponsors) {
      skipSponsor(segment);
    }
  }, [sponsorSegments, autoSkipSponsors, skipSponsor]);

  useEffect(() => {
    sponsorSkipPending.current = false;
    updateSponsorSegment();
  }, [updateSponsorSegment, streamVersion]);

  const playerError = streamError ?? metaError;
  const showEndScreen = ended && !playerError && (endKind === 'suggestions' || (endKind === 'next' && !!nextEpisode));
  const listPanel = listContext ? (
    <>
      {listError && !list && <SeriesSyncStatus sync={null} error={listError} onRetry={retryList} />}
      {list && listIndex >= 0 ? (
        <SeriesEpisodeList list={list} context={listContext} index={listIndex} source={source} />
      ) : (
        !listError && (
          <div className="space-y-3 p-4 text-sm" aria-live="polite">
            {contextError ? (
              <>
                <p role="alert" className="text-destructive">
                  {t(contextError)}
                </p>
                <div className="flex flex-wrap gap-3">
                  <Button variant="outline" onClick={retryList}>
                    {t('common.retry')}
                  </Button>
                  <Button asChild variant="outline">
                    {seriesId ? (
                      <Link to="/series/$seriesId" params={{ seriesId }}>
                        {t('series.open')}
                      </Link>
                    ) : (
                      videoMeta && (
                        <ChannelLink channel={{ id: videoMeta.channelId, platform: videoMeta.platform }} tab="playlists">
                          {t('playlists.open')}
                        </ChannelLink>
                      )
                    )}
                  </Button>
                </div>
              </>
            ) : (
              <div className="space-y-3" aria-hidden="true">
                <Skeleton className="h-5 w-44" />
                <Skeleton className="h-4 w-2/3" />
              </div>
            )}
          </div>
        )
      )}
    </>
  ) : null;
  // What the side panel offers for this video; the panel is closed unless the user chose a section or the video suggests one.
  const sections: SidePanelSection[] = [];
  if (listContext) {
    sections.push({
      id: 'series',
      label: list?.title ?? t(seriesId ? 'nav.series' : 'playlists.title'),
      icon: <ListVideo aria-hidden="true" className="size-5" />,
      shortcut: 's',
      badge:
        list && listIndex >= 0 ? (
          <span className="rounded-full bg-muted px-3 py-1 text-xs font-medium text-muted-foreground">
            {t('series.position', { position: listIndex + 1, count: list.items.length })}
          </span>
        ) : undefined,
      scroll: false,
      children: () => listPanel,
    });
  }
  if (videoMeta?.description) {
    const { description, duration } = videoMeta;
    sections.push({
      id: 'description',
      label: t('player.description.title'),
      icon: <FileText aria-hidden="true" className="size-5" />,
      shortcut: 'd',
      children: () => (
        <div className="p-4">
          <VideoDescription description={description} duration={duration} collapsed={false} onSeek={seekTo} />
        </div>
      ),
    });
  }
  // The conversation about the video is "Comments" on every platform; what it shows depends on what the video supports.
  const comments = commentsMode(videoMeta);
  if (comments === 'list') {
    sections.push({
      id: COMMENTS_SECTION,
      label: t('player.comments.title'),
      icon: <MessageSquare aria-hidden="true" className="size-5" />,
      shortcut: 'c',
      children: () => <VideoComments videoId={videoId} source={source} />,
    });
  } else if (comments === 'chat') {
    const live = !!videoMeta?.live;
    sections.push({
      id: COMMENTS_SECTION,
      label: t('player.comments.title'),
      icon: <MessageSquare aria-hidden="true" className="size-5" />,
      shortcut: 'c',
      scroll: false,
      children: (open, report) => (
        <VideoChat videoId={videoId} login={nativeId} live={live} videoRef={videoRef} version={streamVersion} open={open} onUnread={report} />
      ),
    });
  }
  if (videoMeta) {
    sections.push({
      id: 'recommendations',
      label: t('player.recommendations.title'),
      icon: <Sparkles aria-hidden="true" className="size-5" />,
      shortcut: 'r',
      children: () => (
        <VideoRecommendations
          videos={recommendations.videos}
          loading={recommendations.loading}
          error={recommendations.error}
          onRetry={recommendations.retry}
          statuses={recommendationStatuses.statuses}
          statusesReady={recommendationStatuses.isReady && !recommendationStatuses.isError}
          exclude={listKeys}
        />
      ),
    });
  }
  const liveChat = isLiveChat(videoMeta);
  const preferredSection = liveChat ? COMMENTS_SECTION : listContext ? 'series' : undefined;
  const panelContext = liveChat ? 'live' : listContext ? 'series' : 'video';
  const showSide = videoMeta ? sections.length > 0 : !metaError;
  return (
    <PlayerLayout panel={showSide && <SidePanel sections={sections} preferred={preferredSection} context={panelContext} loading={!videoMeta} />}>
      <section
        ref={frameRef}
        style={{ maxHeight: fullscreen ? undefined : playerMaxHeight }}
        aria-label={t('player.controls.player')}
        className={cn(
          'player-frame relative aspect-video touch-pan-y touch-pinch-zoom select-none overflow-hidden rounded-2xl bg-black shadow-sm [-webkit-touch-callout:none]',
          immersive && 'player-immersive',
        )}
      >
        {/* biome-ignore lint/a11y/useMediaCaption: HLS text tracks are provided dynamically by hls.js */}
        <video
          key={streamVersion}
          ref={attachVideo}
          tabIndex={playerError || showEndScreen ? -1 : 0}
          aria-label={t('player.controls.player')}
          playsInline
          poster={framedVersion === streamVersion ? undefined : TRANSPARENT_POSTER}
          autoPlay={autoplay.autoPlay}
          className="w-full h-full object-contain outline-none"
          onPlay={() => {
            setEnded(false);
            startPlayback();
          }}
          onCanPlay={autoplay.handleCanPlay}
          onPlaying={() => {
            if (!checkpoint.progress.current.active) {
              startPlayback();
            }
          }}
          onTimeUpdate={() => {
            samplePlayback();
            updateSponsorSegment();
            checkpoint.persistIfDue();
          }}
          onWaiting={stopPlayback}
          onSeeking={() => {
            setEnded(false);
            resetSample();
          }}
          onSeeked={() => {
            sponsorSkipPending.current = false;
            resetSample();
            persist();
            updateSponsorSegment();
            if (!videoRef.current?.paused) {
              startPlayback();
            }
          }}
          onRateChange={() => {
            stopPlayback();
            if (!videoRef.current?.paused) {
              startPlayback();
            }
          }}
          onPause={() => {
            stopPlayback();
            persist();
          }}
          onEnded={(event) => {
            if (!event.currentTarget.ended) {
              return;
            }
            autoplay.setPlaybackPaused(true);
            stopPlayback();
            persist({ ended: true });
            if (endKind) {
              setEnded(true);
            }
          }}
          onError={(event) => {
            if (event.currentTarget === videoRef.current && event.currentTarget.getAttribute('src')) {
              mediaError();
            }
          }}
          onEmptied={() => setFramedVersion(undefined)}
          onLoadedData={() => setFramedVersion(streamVersion)}
          onLoadedMetadata={() => {
            checkpoint.noteLoaded();
            if (videoRef.current) {
              applyResume(videoRef.current);
            }
            updateSponsorSegment();
          }}
        />
        {activeSponsorSegment && !playerError && (
          <Button type="button" size="sm" onClick={() => skipSponsor(activeSponsorSegment)} className="absolute right-3 top-3 z-10 shadow-lg">
            <SkipForward aria-hidden="true" className="size-4" />
            {t('player.sponsor.skip')}
          </Button>
        )}
        <SponsorSkipNotice visible={noticeVisible && !playerError && !showEndScreen} fullscreen={fullscreen} />
        {ended && !playerError && endKind === 'next' && nextEpisode && (
          <NextEpisodeCard
            key={videoId}
            title={nextEpisode.video.title}
            countdown={autoplayOn ? NEXT_EPISODE_COUNTDOWN : null}
            onPlay={advance}
            onReplay={replay}
          />
        )}
        {ended && !playerError && endKind === 'suggestions' && <SuggestionsCard videos={endSuggestions} onReplay={replay} />}
        {playerError ? (
          <div role="alert" className="absolute inset-0 z-20 flex items-center justify-center overflow-y-auto bg-black/90 p-3 text-white sm:p-6">
            <div className="max-w-md space-y-2 text-center sm:space-y-3">
              <CircleAlert aria-hidden="true" className="mx-auto hidden size-9 text-white/70 sm:block" />
              <h2 className="text-sm font-semibold sm:text-lg">{t('player.errorTitle')}</h2>
              <p className="text-xs leading-relaxed text-white/70 sm:text-sm">{t(playerError)}</p>
              <Button size="sm" onClick={streamError ? restartStream : () => setMetaRetry((value) => value + 1)}>
                <RotateCcw aria-hidden="true" className="size-4" />
                {t(streamError ? 'player.retry' : 'player.retryDetails')}
              </Button>
            </div>
          </div>
        ) : (
          <VideoControls
            videoRef={videoRef}
            frameRef={frameRef}
            endScreen={showEndScreen}
            fullscreen={fullscreen}
            title={shown?.title}
            touch={playerFullscreen.touch}
            onToggleFullscreen={playerFullscreen.toggle}
            version={streamVersion}
            quality={displayedQuality}
            actualQuality={actualQuality}
            qualities={qualities}
            onQualityChange={setQualityOverride}
            audioTracks={audioTracks}
            onAudioChange={setAudioLanguage}
            loading={!streamUrl || manifestLoading}
            chapters={videoMeta?.chapters}
            previewVideoId={videoMeta?.platform === 'youtube' ? nativeId : undefined}
            knownDuration={known?.duration ?? 0}
            resumePosition={resume.resumePosition}
            positionKnown={resume.ready}
            onSeek={seekTo}
            onPlaybackIntentChange={autoplay.setPlaybackPaused}
            onNext={listContext && nextEpisode && !contextError ? () => void openVideo(nextEpisode.video, { ...listContext, source }) : undefined}
            nextTitle={nextEpisode?.video.title}
            live={videoMeta?.live}
          />
        )}
      </section>
      {shown ? <PageTitle>{shown.title}</PageTitle> : <PageTitleSkeleton description={false} />}
      {source && (
        <p className="rounded-xl border bg-card px-4 py-3 text-xs leading-relaxed text-muted-foreground">
          {t('player.connectedSession', { name: sourceInfo?.name ?? source })}
        </p>
      )}
      {canMarkWatched && !privatePlayback && (
        <div className="space-y-2 rounded-xl border bg-card px-4 py-3 text-xs leading-relaxed text-muted-foreground" aria-live="polite">
          {sourceWatch.status === 'waiting' && <p>{t('player.history.waiting')}</p>}
          {sourceWatch.status === 'marking' && <p>{t('player.history.marking')}</p>}
          {sourceWatch.status === 'marked' && <p>{t('player.history.marked')}</p>}
          {sourceWatch.status === 'failed' && (
            <>
              <p role="alert" className="text-destructive">
                {t('player.history.failed')} {sourceWatch.error && t(sourceWatch.error)}
              </p>
              <Button variant="outline" onClick={() => void sourceWatch.submit(true)}>
                {t('player.history.retry')}
              </Button>
            </>
          )}
        </div>
      )}
      {!shown ? (
        <div ref={metaError ? undefined : informationRef} hidden={!!metaError}>
          <InformationSkeleton />
        </div>
      ) : (
        <div className="space-y-5">
          <div ref={informationRef}>
            <VideoInformation
              video={shown}
              channelAvatar={shown.channelThumbnail || channelAvatar}
              subscriberCount={channelSubscriberCount}
              viewers={liveNow?.viewers}
              nativeId={nativeId}
              subscribed={subscription.subscribed}
              subscriptionDisabled={subscription.disabled}
              reaction={reaction}
              pending={reactionPending || !reactionReady}
              onSubscribe={() => void subscription.toggle()}
              onReact={(kind) => void toggleReaction(kind)}
              onShare={() => setShareOpen(true)}
            />
          </div>
          {shareOpen && (
            <ShareDialog
              video={shown}
              series={seriesId}
              playlist={playlistId}
              getTime={() => videoRef.current?.currentTime ?? 0}
              onClose={() => setShareOpen(false)}
            />
          )}
          {subscription.error && (
            <p role="alert" className="text-sm text-destructive">
              {t('channel.subscription.failed')}
            </p>
          )}
          {reactionError && (
            <p role="alert" className="text-sm text-destructive">
              {t('player.reactions.failed')}
            </p>
          )}
        </div>
      )}
    </PlayerLayout>
  );
}
