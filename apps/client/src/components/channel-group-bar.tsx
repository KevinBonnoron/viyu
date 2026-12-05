import { useId, useState } from 'react';
import { GroupWithDialog } from '@/components/group-with-dialog';
import { PlatformBadge } from '@/components/platform-badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import type { GroupSubscriptions } from '@/hooks/useSubscriptions';
import { isChannelGroup } from '@/lib/channel-groups';
import { platformName } from '@/lib/platforms';
import { useI18n } from '@/providers/i18n-provider';
import type { SubscriptionItem } from '@/providers/subscriptions-provider';
import type { ChannelFilterItem } from '@/types';

const BAR = 'flex flex-wrap items-center gap-3 rounded-lg border bg-card px-3 py-2 text-sm';

/**
 * The bar under the channel bubbles while one is selected: a creator group can be renamed or separated, a lone channel grouped
 * with a channel of another platform.
 */
export function ChannelGroupBar({
  selected,
  subscription,
  subscriptions,
  grouping,
  onGrouped,
}: {
  selected: ChannelFilterItem;
  subscription?: SubscriptionItem;
  subscriptions: SubscriptionItem[];
  grouping: GroupSubscriptions;
  /** The selected bubble no longer stands for what it did. */
  onGrouped: () => void;
}) {
  const { t } = useI18n();
  const inputId = useId();
  const [renaming, setRenaming] = useState(false);
  const [name, setName] = useState('');
  const [pairing, setPairing] = useState(false);
  const busy = !!grouping.pendingKey;

  if (isChannelGroup(selected)) {
    const platforms = selected.channels.map((channel) => platformName(channel.platform)).join(' / ');
    const trimmed = name.trim();
    return (
      <div className={BAR}>
        <span className="flex shrink-0 -space-x-1">
          {selected.channels.map((channel) => (
            <PlatformBadge key={channel.platform} platform={channel.platform} className="size-6 rounded-full" />
          ))}
        </span>
        {renaming ? (
          <form
            className="flex min-w-0 flex-1 flex-wrap items-center gap-2"
            onSubmit={(event) => {
              event.preventDefault();
              if (trimmed && trimmed !== selected.name) {
                void grouping.rename(selected.id, trimmed).then((renamed) => renamed && setRenaming(false));
              }
            }}
          >
            <label htmlFor={inputId} className="sr-only">
              {t('subscriptions.group.name')}
            </label>
            <Input
              id={inputId}
              value={name}
              maxLength={200}
              required
              autoFocus
              disabled={busy}
              onChange={(event) => setName(event.target.value)}
              className="h-8 min-w-0 flex-1 sm:max-w-xs"
            />
            <Button type="submit" size="sm" disabled={busy || !trimmed || trimmed === selected.name}>
              {t('common.save')}
            </Button>
            <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={() => setRenaming(false)}>
              {t('common.cancel')}
            </Button>
          </form>
        ) : (
          <>
            <span className="min-w-0 flex-1 text-muted-foreground">{t('subscriptions.group.joined', { name: selected.name, platforms })}</span>
            <Button
              type="button"
              variant="outline"
              size="sm"
              aria-label={t('subscriptions.group.renameLabel', { name: selected.name })}
              disabled={busy}
              onClick={() => {
                setName(selected.name);
                setRenaming(true);
              }}
            >
              {t('subscriptions.group.rename')}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              aria-label={t('subscriptions.group.separateLabel', { name: selected.name, platforms })}
              disabled={busy}
              onClick={() => void grouping.ungroup(selected.id).then((separated) => separated && onGrouped())}
            >
              {t('subscriptions.group.separate')}
            </Button>
          </>
        )}
      </div>
    );
  }

  if (!subscription) {
    return null;
  }
  return (
    <>
      <div className={BAR}>
        <PlatformBadge platform={selected.platform} className="size-6 rounded-full" />
        <span className="min-w-0 flex-1 text-muted-foreground">
          {t('subscriptions.groupWith.hint', { name: selected.name, platform: platformName(selected.platform) })}
        </span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-haspopup="dialog"
          aria-label={t('subscriptions.groupWith.actionLabel', { name: selected.name })}
          disabled={busy}
          onClick={() => setPairing(true)}
        >
          {t('subscriptions.groupWith.action')}
        </Button>
      </div>
      {pairing && (
        <GroupWithDialog
          subscriptions={subscriptions}
          channel={selected}
          onClose={() => setPairing(false)}
          onChoose={(target) => {
            setPairing(false);
            void grouping.group(`with:${subscription.id}`, [subscription.id, target.id]).then((grouped) => grouped && onGrouped());
          }}
        />
      )}
    </>
  );
}
