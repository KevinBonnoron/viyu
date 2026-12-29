import { useLocation, useNavigate, useSearch as useRouteSearch } from '@tanstack/react-router';
import { ArrowUpRight, Check, Heart, LoaderCircle, Search, UserCheck, UserPlus, Video, X } from 'lucide-react';
import { Fragment, type ReactNode, type RefObject, useEffect, useId, useMemo, useRef, useState } from 'react';
import { ChannelAvatar } from '@/components/channel-avatar';
import { CommandMenu } from '@/components/command-menu';
import { PlatformBadge } from '@/components/platform-badge';
import { PlatformFilters } from '@/components/platform-filters';
import { SourceModes } from '@/components/source-feed';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { useThumbnail } from '@/features/video/hooks/use-thumbnail';
import { useVideoMetadata } from '@/features/video/hooks/use-video-metadata';
import { hasPublicationTime, mergePublication, publicationInstant } from '@/features/video/utils/publication';
import { displayTitle, needsEnrichment, thumbnailCandidates } from '@/features/video/utils/video-presentation';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { useLocalSearch } from '@/hooks/useLocalSearch';
import { useSearch } from '@/hooks/useSearch';
import { useChannelSubscription } from '@/hooks/useSubscriptions';
import { useHideSubscriberOnly, useUserSettings } from '@/hooks/useUserSettings';
import { useVideoStatuses } from '@/hooks/useVideoStatuses';
import { api } from '@/lib/api';
import { requestError } from '@/lib/api-error';
import { useOpenChannel, useOpenLink, useOpenVideo } from '@/lib/links';
import { localVideoResult } from '@/lib/local-search';
import { pastedLink } from '@/lib/pasted-link';
import { shortcutModifierLabel } from '@/lib/platform-shortcut';
import { searchPlatformOrAll } from '@/lib/source-activation';
import { cn, formatDuration, formatRelativePublication } from '@/lib/utils';
import { resumeProgress } from '@/lib/video-status';
import { useAuth } from '@/providers/auth-provider';
import { type TranslationKey, useI18n } from '@/providers/i18n-provider';
import { useActiveSource, useSources } from '@/providers/sources-provider';
import { type ChannelResult, isChannelResult, type VideoResult } from '@/types';

type Choice = { id: string; kind: 'video' | 'channel' | 'link'; platform: string; title: string; subtitle: string; thumbnail: string; video?: VideoResult };

export function SearchDialog({
  mode,
  onModeChange,
  onToggleSidebar,
  sidebarCollapsed,
}: {
  mode: 'search' | 'commands' | null;
  onModeChange: (mode: 'search' | 'commands' | null) => void;
  onToggleSidebar: () => void;
  sidebarCollapsed: boolean;
}) {
  const { t } = useI18n();
  const navigate = useNavigate();
  const openVideo = useOpenVideo();
  const openChannel = useOpenChannel();
  const openLink = useOpenLink();
  const currentSearch = useRouteSearch({ strict: false });
  const currentLocation = useLocation();
  const currentSource = useActiveSource(
    currentLocation.pathname === '/' ||
      currentLocation.pathname === '/history' ||
      currentLocation.pathname === '/search' ||
      currentLocation.pathname.startsWith('/player/')
      ? currentLocation.state.viyuSource
      : undefined,
  );
  const { isEnabled } = useSources();
  // A platform chosen earlier that has been disabled since is not searched: the search goes back to every enabled platform.
  const currentPlatform = searchPlatformOrAll(currentLocation.state.viyuSearchPlatform ?? currentSource ?? 'all', isEnabled);
  const open = mode !== null;
  const close = () => onModeChange(null);
  const [query, setQuery] = useState('');
  const [source, setSource] = useState<string>();
  const [platform, setPlatform] = useState('all');
  const [platformFilter, setPlatformFilter] = useState<string>();
  const [linkBusy, setLinkBusy] = useState(false);
  const [linkError, setLinkError] = useState<TranslationKey | null>(null);
  const [linkedChannel, setLinkedChannel] = useState<ChannelResult | null>(null);
  const [subscriptionError, setSubscriptionError] = useState(false);
  const [active, setActive] = useState(-1);
  const input = useRef<HTMLInputElement>(null);
  const [shortcut] = useState(shortcutModifierLabel);
  const { user } = useAuth();
  const { settings, isReady } = useUserSettings();
  const preferOriginal = settings?.use_original_titles ?? true;
  const hideSubscriberOnly = useHideSubscriberOnly();
  const id = useId();
  // A pasted video or channel link is opened directly only while its platform is enabled; otherwise it is an ordinary query.
  const link = pastedLink(query);
  const directLink = link && isEnabled(link.platform) ? link : null;
  const direct = directLink !== null;
  // A channel link shows the channel itself, as the one result: the server answers its profile.
  const channelLink = open && directLink?.kind === 'channel' ? query.trim() : '';
  useAbortableEffect(
    async (signal) => {
      setLinkedChannel(null);
      setLinkBusy(false);
      if (!channelLink) {
        return;
      }
      setLinkBusy(true);
      try {
        const { channel } = await api.resolveLink(channelLink, { signal });
        if (!signal.aborted) {
          setLinkedChannel(channel ?? null);
        }
      } catch (failure) {
        if (!signal.aborted) {
          setLinkError(requestError(failure));
        }
      } finally {
        if (!signal.aborted) {
          setLinkBusy(false);
        }
      }
    },
    [channelLink],
  );
  // Typing searches after a pause, never a pasted link: the quick answer is the one page the dialog shows.
  const { results, loading: searching, requestError: searchError, handOff } = useSearch({ query, platform, source, typing: true, enabled: mode === 'search' });
  const loading = searching || linkBusy;
  const error = linkError ?? searchError;
  // The server answers for every platform at once; narrowing to one is done here, on what was received.
  const platforms = [...new Set(results.map((result) => result.platform))].sort();
  const activePlatform = platformFilter && platforms.includes(platformFilter) ? platformFilter : undefined;
  const filteredResults = results.filter(
    (result) => (!activePlatform || result.platform === activePlatform) && (isChannelResult(result) || !(hideSubscriberOnly && result.subscriberOnly)),
  );
  // Local answers come from records Viyu already holds: instant, no debounce and no request, narrowed
  // by the platform filter the user picked (independent of what the server has returned so far).
  const local = useLocalSearch(query, platformFilter);
  const localChoices: Choice[] = direct
    ? []
    : [
        ...local.channels.map((channel) => ({
          id: channel.id,
          kind: 'channel' as const,
          platform: channel.platform,
          title: channel.name,
          subtitle: t('channel.type'),
          thumbnail: channel.thumbnail,
        })),
        ...local.videos.map((match) => {
          const video = localVideoResult(match);
          return {
            id: video.id,
            kind: 'video' as const,
            platform: video.platform,
            title: video.title,
            subtitle: video.channelName,
            thumbnail: video.thumbnail,
            video,
          };
        }),
      ];
  const localIds = new Set(localChoices.map((choice) => `${choice.platform}:${choice.id}`));
  const choices: Choice[] = directLink
    ? directLink.kind === 'video'
      ? [{ id: 'link', kind: 'link', platform: directLink.platform, title: t('search.quick.openVideo'), subtitle: query, thumbnail: '' }]
      : linkedChannel
        ? [
            {
              id: linkedChannel.id,
              kind: 'channel',
              platform: linkedChannel.platform,
              title: linkedChannel.name,
              subtitle: t('channel.type'),
              thumbnail: linkedChannel.thumbnail,
            },
          ]
        : []
    : [
        ...localChoices,
        ...filteredResults
          .filter((result) => !localIds.has(`${result.platform}:${result.id}`))
          .slice(0, 8)
          .map(
            (result): Choice =>
              isChannelResult(result)
                ? { id: result.id, kind: 'channel', platform: result.platform, title: result.name, subtitle: t('channel.type'), thumbnail: result.thumbnail }
                : {
                    id: result.id,
                    kind: 'video',
                    platform: result.platform,
                    title: result.title,
                    subtitle: result.channelName,
                    thumbnail: result.thumbnail,
                    video: { ...result, source },
                  },
          ),
      ];
  // What Viyu knows about the videos shown (watched, resumable, liked): only their rows are read.
  const shownKey = open ? choices.flatMap((choice) => choice.video?.id ?? []).join(',') : '';
  const shownVideoIds = useMemo(() => (shownKey ? shownKey.split(',') : []), [shownKey]);
  const { statuses } = useVideoStatuses(shownVideoIds);

  useEffect(() => {
    const keyboard = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.shiftKey || event.isComposing || !(event.ctrlKey || event.metaKey)) {
        return;
      }
      const key = event.key.toLowerCase();
      const next = event.altKey && (key === 'p' || event.code === 'KeyP') ? 'commands' : !event.altKey && key === 'k' ? 'search' : null;
      if (!next) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      if (event.repeat) {
        return;
      }
      // Do not stack a global palette over a form or confirmation dialog.
      if (mode === null && document.querySelector('dialog[open]')) {
        return;
      }
      onModeChange(mode === next ? null : next);
    };
    // Cancel browser defaults before page handlers, when the browser delivers the shortcut to content.
    window.addEventListener('keydown', keyboard, true);
    return () => window.removeEventListener('keydown', keyboard, true);
  }, [mode, onModeChange]);

  useEffect(() => {
    if (mode === 'search') {
      setQuery(typeof currentSearch.q === 'string' ? currentSearch.q : '');
      setSource(currentSource);
      setPlatform(currentPlatform);
      setActive(-1);
      input.current?.focus();
    }
  }, [mode, currentSearch.q, currentSource, currentPlatform]);

  // Whatever the previous query left behind (a failed link, a failed subscription, the highlighted row) does not carry over to the next.
  useEffect(() => {
    setLinkError(null);
    setSubscriptionError(false);
    setActive(-1);
  }, [open, query, platform, source, direct]);

  useEffect(() => {
    if (active >= 0) {
      document.getElementById(`${id}-option-${active}`)?.scrollIntoView({ block: 'nearest' });
    }
  }, [active, id]);

  const choose = (choice: Choice) => {
    if (choice.kind === 'link') {
      // The dialog stays open while the server stores the video, so a failure shows where it was asked.
      setLinkError(null);
      setLinkBusy(true);
      openLink(query.trim(), { source: source === choice.platform ? source : undefined })
        .then(close)
        .catch((failure: unknown) => setLinkError(requestError(failure)))
        .finally(() => setLinkBusy(false));
      return;
    }
    close();
    if (choice.kind === 'channel') {
      void openChannel({ id: choice.id, platform: choice.platform, source });
    } else {
      void openVideo({ ...(choice.video ?? { id: choice.id }), source: choice.platform === source ? source : undefined });
    }
  };
  const showAll = () => {
    if (!query.trim()) {
      return;
    }
    handOff();
    close();
    void navigate({ to: '/search', search: { q: query.trim() }, state: { viyuSource: source, viyuSearchPlatform: platform } });
  };

  return (
    <Dialog
      open={open}
      initialFocus={input}
      onClose={close}
      closeOnBackdrop
      aria-labelledby={`${id}-title`}
      className="h-[min(44rem,calc(100dvh-2rem))] max-h-[calc(100dvh-2rem)] max-w-2xl flex-col overflow-hidden bg-popover p-0 text-popover-foreground open:flex sm:p-0 [@media(max-height:32rem)]:overflow-y-auto [@media(max-height:32rem)]:[scrollbar-gutter:stable] [@media(max-height:32rem)]:open:block"
    >
      <h2 id={`${id}-title`} className="sr-only">
        {t(mode === 'commands' ? 'commands.title' : 'search.quick.title')}
      </h2>
      <fieldset className="grid min-w-0 shrink-0 grid-cols-2 gap-1 border-b p-2" aria-label={t('commands.mode')}>
        {(['commands', 'search'] as const).map((value) => (
          <button
            key={value}
            type="button"
            aria-pressed={mode === value}
            onClick={() => onModeChange(value)}
            className={cn(
              'flex flex-wrap items-baseline justify-center gap-x-2 rounded-lg px-2 py-2 text-sm font-medium',
              mode === value ? 'bg-accent text-accent-foreground' : 'text-muted-foreground hover:bg-muted',
            )}
          >
            {t(value === 'commands' ? 'commands.title' : 'nav.search')}
            <kbd className="text-[10px] font-normal text-muted-foreground">
              {shortcut} {value === 'commands' ? 'Alt P' : 'K'}
            </kbd>
          </button>
        ))}
      </fieldset>
      {mode === 'commands' ? (
        <CommandMenu inputRef={input} onClose={close} onToggleSidebar={onToggleSidebar} sidebarCollapsed={sidebarCollapsed} />
      ) : (
        <>
          <div className="flex shrink-0 items-center gap-3 border-b px-4 py-3">
            <Search aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
            <Input
              ref={input}
              role="combobox"
              aria-label={t('search.videos')}
              aria-controls={`${id}-results`}
              aria-expanded={open && choices.length > 0}
              aria-autocomplete="list"
              aria-activedescendant={active >= 0 ? `${id}-option-${active}` : undefined}
              placeholder={t('search.placeholder')}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => {
                if (event.nativeEvent.isComposing) {
                  return;
                }
                if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && choices.length) {
                  event.preventDefault();
                  setActive((previous) => (event.key === 'ArrowDown' ? (previous + 1) % choices.length : previous <= 0 ? choices.length - 1 : previous - 1));
                } else if (event.key === 'Enter') {
                  event.preventDefault();
                  if (active >= 0 && choices[active]) {
                    choose(choices[active]);
                  } else if (direct) {
                    choose(choices[0]);
                  } else {
                    showAll();
                  }
                }
              }}
              className="h-11 border-0 bg-transparent px-0 shadow-none focus-visible:ring-0"
            />
            <button
              type="button"
              aria-label={t('search.quick.close')}
              onClick={close}
              className="rounded-lg p-2 text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <X aria-hidden="true" className="size-4" />
            </button>
          </div>
          <SourceModes
            className="order-none h-12 shrink-0 border-b px-4 @3xl:ml-0 @3xl:h-12 @3xl:w-full"
            source={source}
            capability="search"
            localLabel={t('search.allTab')}
            onChange={(selected, selectedPlatform) => {
              setSource(selected);
              setPlatform(selectedPlatform ?? 'all');
            }}
          />
          {/* Reserve one non-wrapping filter row before remote platforms are known, so library rows never move. */}
          <div className="h-14 shrink-0 overflow-x-auto px-4 pt-3 [scrollbar-width:thin] [&>section]:w-max [&>section]:flex-nowrap">
            <PlatformFilters platforms={platforms} selected={activePlatform} onChange={setPlatformFilter} />
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto p-2 [scrollbar-gutter:stable] [@media(max-height:32rem)]:overflow-y-visible">
            <div id={`${id}-results`} role="listbox" aria-label={t('search.quick.results')}>
              {localChoices.length > 0 && (
                <div className="px-3 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{t('search.localSection')}</div>
              )}
              {choices.map((choice, index) => {
                const status = choice.video ? statuses.get(choice.video.id) : undefined;
                const firstResult = localChoices.length > 0 && index === localChoices.length;
                return (
                  <Fragment key={`${choice.kind}:${choice.id}`}>
                    {firstResult && (
                      <div className="px-3 pb-1 pt-3 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{t('search.resultsSection')}</div>
                    )}
                    <SearchChoiceItem
                      choice={choice}
                      optionId={`${id}-option-${index}`}
                      active={active === index}
                      onActivate={() => setActive(index)}
                      onChoose={() => choose(choice)}
                      onSubscriptionError={() => setSubscriptionError(true)}
                      preferOriginal={preferOriginal}
                      ready={isReady}
                      owner={user?.id ?? ''}
                      local={
                        choice.video
                          ? { watched: status?.watched ?? false, liked: status?.reaction === 'like', progress: resumeProgress(status, choice.video.duration) }
                          : undefined
                      }
                    />
                  </Fragment>
                );
              })}
            </div>
            {subscriptionError && (
              <p role="alert" className="px-3 pb-2 text-sm text-destructive">
                {t('channel.subscription.failed')}
              </p>
            )}
            {loading && (
              <output className="flex items-center justify-center gap-2 p-7 text-sm text-muted-foreground">
                <LoaderCircle aria-hidden="true" className="size-4 animate-spin" />
                {t(linkBusy ? 'search.openingLink' : 'search.loading')}
              </output>
            )}
            {error && (
              <p role="alert" className="p-5 text-sm text-destructive">
                {t(error)}
              </p>
            )}
            {!loading && !error && choices.length === 0 && (
              <p className="p-7 text-center text-sm text-muted-foreground">{t(query.trim().length < 2 ? 'search.quick.hint' : 'search.empty')}</p>
            )}
          </div>
          <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t px-4 py-3 text-xs text-muted-foreground">
            <span>{t('search.quick.keyboard', { shortcut })}</span>
            {!direct && query.trim() && (
              <button type="button" onClick={showAll} className="rounded-sm font-medium text-primary hover:underline">
                {t('search.quick.allResults')}
              </button>
            )}
          </div>
        </>
      )}
    </Dialog>
  );
}

type RowProps = { choice: Choice; optionId: string; active: boolean; onActivate: () => void; onChoose: () => void; onSubscriptionError: () => void };
type EnrichmentProps = { preferOriginal: boolean; ready: boolean; owner: string };
/** What Viyu already knows about this row's video: shown as chips next to the channel name. */
type LocalRowStatus = { watched: boolean; liked: boolean; progress?: number };

function SearchChoiceItem({ preferOriginal, ready, owner, local, ...row }: RowProps & EnrichmentProps & { local?: LocalRowStatus }) {
  // Only videos are enriched; channels and the pasted-link shortcut have nothing to look up.
  if (row.choice.video) {
    return <SearchVideoChoice {...row} video={row.choice.video} preferOriginal={preferOriginal} ready={ready} owner={owner} local={local} />;
  }
  return <SearchChoiceRow {...row} local={local} title={row.choice.title} thumbnails={thumbnailCandidates(row.choice)} />;
}

function SearchVideoChoice({
  video,
  preferOriginal,
  ready,
  owner,
  local,
  ...row
}: RowProps & EnrichmentProps & { video: VideoResult; local?: LocalRowStatus }) {
  const { t, language } = useI18n();
  const needsDate = !video.live && !video.published;
  const metadata = useVideoMetadata<HTMLDivElement>(video, ready && (needsEnrichment(video, preferOriginal) || needsDate), owner);
  const unproven = preferOriginal && !video.originalTitleVerified;
  const published = mergePublication(video.published, metadata.published);
  const instant = publicationInstant(published);
  const publicationDate = instant ? instant.toLocaleDateString(language, { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }) : null;
  const waitingForDate = !video.live && !instant && !metadata.complete && !metadata.failed;
  const publication = instant ? (
    <time dateTime={published} title={publicationDate ?? undefined}>
      {formatRelativePublication(instant, language, undefined, hasPublicationTime(published))}
    </time>
  ) : waitingForDate ? (
    <span role="img" aria-label={t('video.publicationDateLoading')} className="block h-4 w-28 animate-pulse rounded bg-muted" />
  ) : !video.live ? (
    <span>{t('series.unknownDate')}</span>
  ) : null;
  return (
    <SearchChoiceRow
      {...row}
      local={local}
      rowRef={metadata.ref}
      title={displayTitle(video, preferOriginal, metadata.title)}
      thumbnails={thumbnailCandidates(video, metadata)}
      busy={(ready && unproven && !metadata.title && !metadata.failed) || waitingForDate}
      failed={unproven && metadata.failed}
      publication={publication}
    />
  );
}

function SearchChoiceRow({
  choice,
  optionId,
  active,
  onActivate,
  onChoose,
  onSubscriptionError,
  local,
  rowRef,
  title,
  thumbnails,
  publication,
  busy = false,
  failed = false,
}: RowProps & {
  local?: LocalRowStatus;
  rowRef?: RefObject<HTMLDivElement | null>;
  title: string;
  thumbnails: string[];
  publication?: ReactNode;
  busy?: boolean;
  failed?: boolean;
}) {
  const { t } = useI18n();
  const thumbnail = useThumbnail(thumbnails);
  return (
    <div ref={rowRef} role="presentation" onPointerMove={onActivate} className={cn('flex items-center rounded-xl', active ? 'bg-muted' : 'hover:bg-muted/60')}>
      <button
        id={optionId}
        type="button"
        role="option"
        tabIndex={-1}
        aria-selected={active}
        aria-busy={busy}
        onMouseDown={(event) => event.preventDefault()}
        onClick={onChoose}
        className="flex min-w-0 flex-1 items-center gap-3 rounded-xl p-3 text-left"
      >
        {choice.kind === 'channel' ? (
          <ChannelAvatar src={choice.thumbnail} className="size-12" />
        ) : thumbnail.src ? (
          <img src={thumbnail.src} alt="" className="h-12 w-20 shrink-0 rounded-lg bg-muted object-cover" onError={thumbnail.onError} />
        ) : (
          <span className="flex h-12 w-20 shrink-0 items-center justify-center rounded-lg bg-muted">
            {choice.video ? <Video aria-hidden="true" className="size-5 opacity-50" /> : <ArrowUpRight aria-hidden="true" className="size-5" />}
          </span>
        )}
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{title}</span>
          <span className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
            <PlatformBadge platform={choice.platform} className="size-5 shrink-0 shadow-none [&_svg]:size-3" />
            <span className="truncate">{choice.subtitle}</span>
            {failed && <span className="shrink-0">· {t('video.originalTitleFailed')}</span>}
            {local?.watched && (
              <span className="inline-flex shrink-0 items-center gap-0.5 rounded bg-primary/10 px-1 py-px text-[10px] font-semibold text-primary">
                <Check aria-hidden="true" className="size-3" />
                {t('video.watched')}
              </span>
            )}
            {local?.liked && (
              <span aria-hidden="true" className="shrink-0 text-red-500">
                <Heart className="size-3.5 fill-current" />
              </span>
            )}
            {local?.progress !== undefined && choice.video && (
              <span className="shrink-0 tabular-nums">
                {t('search.resumeAt', { time: formatDuration(Math.round(local.progress * choice.video.duration)) })}
              </span>
            )}
          </span>
          {publication && <span className="mt-1 block text-xs text-muted-foreground">{publication}</span>}
        </span>
      </button>
      {choice.kind === 'channel' && <SearchChannelSubscription choice={choice} onError={onSubscriptionError} />}
    </div>
  );
}

function SearchChannelSubscription({ choice, onError }: { choice: Choice; onError: () => void }) {
  const { t } = useI18n();
  const subscription = useChannelSubscription({ id: choice.id, platform: choice.platform, name: choice.title, thumbnail: choice.thumbnail });

  useEffect(() => {
    if (subscription.error) {
      onError();
    }
  }, [subscription.error, onError]);

  return (
    <Button
      type="button"
      variant={subscription.subscribed ? 'secondary' : 'outline'}
      size="sm"
      className="mr-3 rounded-full"
      disabled={subscription.disabled}
      aria-pressed={subscription.subscribed}
      aria-label={`${t(subscription.subscribed ? 'player.subscribed' : 'player.subscribe')} — ${choice.title}`}
      onMouseDown={(event) => event.preventDefault()}
      onClick={() => void subscription.toggle()}
    >
      {subscription.subscribed ? <UserCheck aria-hidden="true" className="size-4" /> : <UserPlus aria-hidden="true" className="size-4" />}
      {t(subscription.subscribed ? 'player.subscribed' : 'player.subscribe')}
    </Button>
  );
}
