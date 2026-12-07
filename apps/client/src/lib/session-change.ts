/**
 * Whether a page signed in as `pageUser` must reload because the session it shares with the other tabs now belongs to
 * `current` (another account, or nobody). Everything the page holds (notifications, statistics, the history row being
 * played) was read for `pageUser`; a page nobody was signed in on has nothing to drop.
 */
export function reloadsForSessionChange(pageUser: string | undefined, current: string | undefined): boolean {
  return pageUser !== undefined && pageUser !== current;
}
