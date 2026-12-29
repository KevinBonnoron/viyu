import { Check, Users, X } from 'lucide-react';
import { type KeyboardEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react';
import { ChannelAvatar } from '@/components/channel-avatar';
import { PlatformBadge } from '@/components/platform-badge';
import { Button } from '@/components/ui/button';
import { Dialog } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { filterIdentity, isChannelGroup } from '@/lib/channel-groups';
import { foldSearch } from '@/lib/text';
import { cn } from '@/lib/utils';
import { useI18n } from '@/providers/i18n-provider';
import type { ChannelFilterItem } from '@/types';

interface SubscriptionChannelsProps {
  channels: ChannelFilterItem[];
  selected?: ChannelFilterItem;
  scopeName?: string;
  live?: ReadonlySet<string>;
  onSelect: (key?: string) => void;
  children?: ReactNode;
}

export function SubscriptionChannels(props: SubscriptionChannelsProps) {
  const { channels, selected, onSelect } = props;
  const { t } = useI18n();
  const trigger = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [pointer, setPointer] = useState(false);
  const label = selected ? t('subscriptions.channels.change', { name: selected.name }) : t('subscriptions.channels.title');
  const clearLabel = selected && t('subscriptions.channels.clear', { name: selected.name });

  useEffect(() => {
    if (open) {
      const button = trigger.current;
      return () => button?.focus({ preventScroll: true });
    }
  }, [open]);

  return (
    <div
      onPointerDownCapture={() => setPointer(true)}
      onKeyDownCapture={() => setPointer(false)}
      className={cn(
        'flex h-9 min-w-0 items-stretch rounded-lg border text-[0.8125rem] font-medium',
        selected ? 'max-w-[min(100%,38vw,10rem)] border-primary/40 bg-accent text-accent-foreground' : 'max-w-full bg-card',
        !pointer &&
          'has-[>button:first-child:focus-visible]:outline-2 has-[>button:first-child:focus-visible]:outline-offset-2 has-[>button:first-child:focus-visible]:outline-ring',
      )}
    >
      <button
        type="button"
        ref={trigger}
        title={label}
        aria-label={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(true)}
        onBlur={() => setPointer(false)}
        className={cn(
          'flex min-w-0 items-center justify-center gap-1.5 rounded-[inherit] transition-colors focus-visible:ring-0 focus-visible:ring-offset-0',
          selected ? 'rounded-r-none px-1.5 hover:bg-primary/10' : 'w-9 hover:bg-muted lg:w-auto lg:px-3',
        )}
      >
        {selected ? (
          <>
            <ChannelAvatar src={selected.thumbnail} className="size-6" />
            <span className="truncate">{selected.name}</span>
          </>
        ) : (
          <>
            <Users aria-hidden="true" className={cn('size-[1.125rem] shrink-0', channels.length > 0 && 'xl:hidden')} />
            {channels.length > 0 && (
              <span className="hidden -space-x-1.5 xl:flex">
                {channels.slice(0, 3).map((channel) => (
                  <ChannelAvatar key={filterIdentity(channel)} src={channel.thumbnail} className="size-6 border-2 border-card" />
                ))}
              </span>
            )}
            <span className="hidden truncate lg:block">{label}</span>
          </>
        )}
      </button>
      {selected && (
        <button
          type="button"
          aria-label={clearLabel}
          title={clearLabel}
          onClick={(event) => {
            setPointer(event.detail > 0);
            trigger.current?.focus({ preventScroll: true });
            onSelect();
          }}
          className="grid w-8 shrink-0 place-items-center rounded-lg hover:bg-primary/10 focus-visible:bg-primary/10 focus-visible:ring-inset focus-visible:ring-offset-0"
        >
          <X aria-hidden="true" className="size-4" />
        </button>
      )}
      {open && <ChannelDrawer {...props} onClose={() => setOpen(false)} />}
    </div>
  );
}

function ChannelDrawer({ channels, selected, scopeName, live, children, onSelect, onClose }: SubscriptionChannelsProps & { onClose: () => void }) {
  const { t } = useI18n();
  const titleId = useId();
  const search = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState('');
  const needle = foldSearch(query.trim());
  const matches = needle
    ? channels.filter(
        (channel) =>
          foldSearch(channel.name).includes(needle) || (isChannelGroup(channel) && channel.channels.some((member) => foldSearch(member.name).includes(needle))),
      )
    : channels;
  const selectedKey = selected && filterIdentity(selected);
  const choose = (key?: string) => {
    onSelect(key);
    onClose();
  };
  const navigate = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const button = event.currentTarget;
      const next = event.key === 'ArrowDown' ? button.nextElementSibling : (button.previousElementSibling ?? search.current);
      if (next instanceof HTMLElement) {
        next.focus();
      }
    }
  };
  const row = (channel?: ChannelFilterItem) => {
    const key = channel && filterIdentity(channel);
    const active = selectedKey === key;
    return (
      <button
        type="button"
        key={key ?? 'all'}
        aria-pressed={active}
        onClick={() => choose(key)}
        onKeyDown={navigate}
        className="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left text-sm font-medium hover:bg-muted aria-pressed:bg-accent aria-pressed:text-accent-foreground"
      >
        <ChannelAvatar src={channel?.thumbnail} className="size-9" />
        <span className="min-w-0 flex-1 truncate" title={channel?.name}>
          {channel?.name ?? t('subscriptions.channels.all')}
        </span>
        {key && live?.has(key) && <span className="rounded bg-red-600 px-1.5 py-0.5 text-[0.625rem] font-bold text-white">{t('channel.live')}</span>}
        {channel && (
          <span className="flex -space-x-1">
            {(isChannelGroup(channel) ? channel.channels : [channel]).map((member) => (
              <PlatformBadge key={member.id} platform={member.platform} className="size-5 rounded-full [&_svg]:size-3" />
            ))}
          </span>
        )}
        {active && <Check aria-hidden="true" className="size-4 shrink-0 text-primary" />}
      </button>
    );
  };

  return (
    <Dialog
      aria-labelledby={titleId}
      closeOnBackdrop
      initialFocus={search}
      onClose={onClose}
      className="m-0 ml-auto h-dvh max-h-dvh w-[min(95vw,26rem)] flex-col gap-3 rounded-r-none p-4 pt-[max(1rem,env(safe-area-inset-top))] pb-[max(1rem,env(safe-area-inset-bottom))] font-normal open:flex"
    >
      <div className="flex items-center justify-between gap-2">
        <h2 id={titleId} className="min-w-0 truncate text-lg font-semibold">
          {t('subscriptions.channels.title')}
          {scopeName && ` · ${scopeName}`}
        </h2>
        <Button type="button" variant="ghost" size="icon" aria-label={t('common.close')} onClick={onClose}>
          <X aria-hidden="true" className="size-5" />
        </Button>
      </div>
      {children && <div className="-mx-1 max-h-[40dvh] shrink-0 overflow-y-auto p-1 empty:hidden">{children}</div>}
      <Input
        ref={search}
        type="search"
        aria-label={t('subscriptions.channels.search')}
        placeholder={t('subscriptions.channels.search')}
        value={query}
        onChange={(event) => {
          setQuery(event.target.value);
          if (list.current) {
            list.current.scrollTop = 0;
          }
        }}
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing) {
            return;
          }
          if (event.key === 'ArrowDown') {
            event.preventDefault();
            list.current?.querySelector('button')?.focus();
          } else if (event.key === 'Enter' && needle && matches[0]) {
            event.preventDefault();
            choose(filterIdentity(matches[0]));
          }
        }}
        className="shrink-0 bg-background"
      />
      <div ref={list} className="-mx-1 min-h-16 flex-1 space-y-0.5 overflow-y-auto overscroll-contain p-1">
        {!needle && row()}
        {matches.map(row)}
        {!matches.length && (
          <p role="status" className="py-6 text-center text-sm text-muted-foreground">
            {t('subscriptions.channels.empty')}
          </p>
        )}
      </div>
    </Dialog>
  );
}
