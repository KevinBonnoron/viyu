import { Share2, ThumbsDown, ThumbsUp, UserCheck, UserPlus } from 'lucide-react';
import { type ReactNode, useEffect, useMemo, useState } from 'react';
import { ChannelAvatar } from '@/components/channel-avatar';
import { Button } from '@/components/ui/button';
import { useCommunityDislikes } from '@/features/video/hooks/use-community-dislikes';
import { hasPublicationTime, publicationInstant } from '@/features/video/utils/publication';
import { api } from '@/lib/api';
import { ChannelLink } from '@/lib/links';
import { foldSearch } from '@/lib/text';
import { cn, formatCompactNumber, formatRelativePublication } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';
import { type ChannelResult, isChannelResult, type VideoReactionRecord, type VideoResult } from '@/types';

const creatorChannelCache = new Map<string, Promise<ChannelResult | null>>();

export function VideoInformation({
  video,
  channelAvatar,
  subscriberCount,
  subscribed,
  subscriptionDisabled,
  reaction,
  pending,
  onSubscribe,
  onReact,
  onShare,
  panelTabs,
  viewers,
  nativeId,
}: {
  video: VideoResult;
  channelAvatar: string;
  subscriberCount: number | null;
  subscribed: boolean;
  subscriptionDisabled: boolean;
  reaction?: VideoReactionRecord['reaction'];
  pending: boolean;
  onSubscribe: () => void;
  onReact: (reaction: Exclude<VideoReactionRecord['reaction'], 'not_interested'>) => void;
  onShare: () => void;
  panelTabs: ReactNode;
  /** The audience of a stream in progress, when a lookup fresher than the video's own count exists. */
  viewers?: number;
  /** The platform's own id of the video: Return YouTube Dislike is asked about YouTube videos by it. */
  nativeId?: string;
}) {
  const { t, language } = useI18n();
  const communityDislikes = useCommunityDislikes(video.platform === 'youtube' && video.dislikeCount == null ? nativeId : undefined);
  const published = publicationInstant(video.published);
  const hasTime = !!published && hasPublicationTime(video.published);
  const date = published ? published.toLocaleDateString(language, { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' }) : null;
  const credits = useMemo(() => (video.credits ?? []).map((credit) => credit.trim()).filter(Boolean), [video.credits]);
  const showCredits = credits.length > 1 || (credits.length === 1 && credits[0] !== video.channelName);
  const [creatorChannels, setCreatorChannels] = useState<Record<string, ChannelResult | null>>({});
  useEffect(() => {
    if (!showCredits) {
      return;
    }
    let cancelled = false;
    const lookups = credits
      .filter((credit) => credit !== video.channelName)
      .map(async (credit) => {
        let lookup = creatorChannelCache.get(credit);
        if (!lookup) {
          lookup = api
            .search(credit)
            .then(
              (page) =>
                page.results.find((result): result is ChannelResult => isChannelResult(result) && foldSearch(result.name) === foldSearch(credit)) ?? null,
            )
            .catch(() => null);
          creatorChannelCache.set(credit, lookup);
        }
        return [credit, await lookup] as const;
      });
    void Promise.all(lookups).then((channels) => {
      if (!cancelled) {
        setCreatorChannels(Object.fromEntries(channels));
      }
    });
    return () => {
      cancelled = true;
    };
  }, [showCredits, credits, video.channelName]);
  const owner = (
    <>
      <ChannelAvatar src={channelAvatar} className="size-9 shrink-0 @3xl/information:size-11" />
      <span className="min-w-0">
        <span className="block truncate text-sm font-semibold">{video.channelName || t('player.unknownChannel')}</span>
        {subscriberCount != null && (
          <span className="mt-0.5 block text-xs text-muted-foreground" title={t('channel.subscribers', { count: subscriberCount.toLocaleString(language) })}>
            {t('channel.subscribers', { count: formatCompactNumber(subscriberCount, language) })}
          </span>
        )}
      </span>
    </>
  );
  // A stream in progress counts the people watching it now; any other video counts its views.
  const audience = video.live ? (viewers ?? video.viewCount) : video.viewCount;
  const audienceKey = video.live ? 'video.watching' : 'video.views';
  return (
    <header className="@container/information space-y-2">
      {showCredits && (
        <div className="player-credits flex items-center gap-2 overflow-x-auto [&>*]:shrink-0">
          {credits.map((credit) => {
            const channel =
              credit === video.channelName
                ? { id: video.channelId, name: credit, thumbnail: video.channelThumbnail || channelAvatar, platform: video.platform }
                : creatorChannels[credit];
            return channel?.id ? (
              <ChannelLink
                key={credit}
                channel={{ id: channel.id, platform: channel.platform, source: video.source }}
                className="flex items-center gap-1.5 rounded-full border bg-muted/40 py-1 pl-1 pr-3 text-sm font-medium hover:bg-muted"
              >
                <ChannelAvatar src={channel.thumbnail} className="size-6" />
                <span className="max-w-44 truncate">{credit}</span>
              </ChannelLink>
            ) : (
              <span key={credit} className="flex items-center gap-1.5 rounded-full border bg-muted/40 px-3 py-1 text-sm text-muted-foreground">
                <span aria-hidden="true" className="flex size-6 items-center justify-center rounded-full bg-muted text-xs font-semibold uppercase">
                  {credit.slice(0, 1)}
                </span>
                <span className="max-w-44 truncate">{credit}</span>
              </span>
            );
          })}
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <div className="flex w-full min-w-0 flex-wrap items-center gap-x-3 gap-y-1 @3xl/information:w-auto @3xl/information:flex-1">
          {video.channelId ? (
            <ChannelLink
              channel={{ id: video.channelId, platform: video.platform, source: video.source }}
              className="flex min-w-0 flex-1 items-center gap-3 rounded-full hover:text-primary @3xl/information:max-w-56 @3xl/information:flex-initial"
            >
              {owner}
            </ChannelLink>
          ) : (
            <div className="flex min-w-0 flex-1 items-center gap-3 @3xl/information:max-w-56 @3xl/information:flex-initial">{owner}</div>
          )}
          {video.channelId && (
            <Button
              variant={subscribed ? 'secondary' : 'default'}
              size="sm"
              className="ml-auto shrink-0 rounded-full @3xl/information:ml-0"
              disabled={subscriptionDisabled}
              aria-pressed={subscribed}
              onClick={onSubscribe}
            >
              {subscribed ? <UserCheck aria-hidden="true" className="size-4" /> : <UserPlus aria-hidden="true" className="size-4" />}
              {t(subscribed ? 'player.subscribed' : 'player.subscribe')}
            </Button>
          )}
          <div className="player-statistics flex w-full min-w-0 items-center gap-x-2 whitespace-nowrap text-xs text-muted-foreground @5xl/information:w-auto">
            {audience > 0 && (
              <span title={t(audienceKey, { count: audience.toLocaleString(language) })}>
                {t(audienceKey, { count: formatCompactNumber(audience, language) })}
              </span>
            )}
            {audience > 0 && date && <span aria-hidden="true">·</span>}
            {date && published && (
              <time dateTime={video.published} title={date}>
                {formatRelativePublication(published, language, undefined, hasTime)}
              </time>
            )}
            {video.category && <span className="truncate rounded-full bg-muted px-2.5 py-0.5 text-xs font-medium text-foreground">{video.category}</span>}
          </div>
        </div>
        <div className="flex w-full items-center justify-between gap-2 @3xl/information:w-auto @3xl/information:gap-3">
          <fieldset className="player-action-group" aria-label={t('player.reactions.label')}>
            <Button variant="ghost" size="icon" onClick={onShare} aria-label={t('player.share')} title={t('player.share')}>
              <Share2 aria-hidden="true" className="size-[18px]" />
            </Button>
            {(['like', 'dislike'] as const).map((kind) => {
              const count = kind === 'like' ? video.likeCount : (video.dislikeCount ?? communityDislikes);
              const communityEstimate = kind === 'dislike' && video.dislikeCount == null && communityDislikes != null;
              const Icon = kind === 'like' ? ThumbsUp : ThumbsDown;
              const label = t(kind === 'like' ? 'player.like' : 'player.dislike');
              return (
                <Button
                  key={kind}
                  type="button"
                  variant="ghost"
                  size="sm"
                  aria-label={label}
                  aria-pressed={reaction === kind}
                  disabled={pending}
                  title={[
                    count == null ? label : `${label} · ${count.toLocaleString(language)}`,
                    communityEstimate ? t('player.reactions.communityDislikes') : '',
                  ]
                    .filter(Boolean)
                    .join('\n')}
                  aria-description={communityEstimate ? t('player.reactions.communityDislikes') : undefined}
                  onClick={() => onReact(kind)}
                  className="tabular-nums disabled:cursor-wait"
                >
                  <Icon aria-hidden="true" className={cn('size-[18px]', reaction === kind && 'fill-current')} />
                  {count != null && (
                    <span className="@max-[23rem]/information:hidden @max-[26rem]/information:in-[div:has(>[data-player-tabs]>button:nth-child(4))]:hidden">{`${communityEstimate ? '≈ ' : ''}${formatCompactNumber(count, language)}`}</span>
                  )}
                </Button>
              );
            })}
          </fieldset>
          {panelTabs}
        </div>
      </div>
    </header>
  );
}
