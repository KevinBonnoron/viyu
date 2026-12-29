# Library

Everything here belongs to **your account**: your subscriptions, history, likes, feed and statistics follow you across
devices and are never mixed with another account's.

## Feed

The home feed combines Viyu's own recommendations (built from your subscriptions and likes) with, once a source is
connected, that source's home feed. Source tabs select one connected feed; _All_ merges them and removes
duplicates. Use **Filters** to narrow the results by platform. Pages load automatically as you scroll, with skeletons while waiting
and a retry on failure. Videos you marked **Not interested** are hidden from the feed and from recommendations next to the
player, but not from search, channel pages or history.

Unfinished videos show your saved playback progress on their thumbnail in **Feed** and **Subscriptions**, as
in **History**. Live streams do not show a resume bar.

**Continue watching** lists the videos you started and did not finish, the last one played first, up to twelve.
The filter narrows the shelf and the list together. The row fits up to six compact thumbnails, with the title and
channel underneath. Select the heading to collapse or reopen the row.
**Show all** reveals the rest; on a touchscreen, you can also swipe sideways.
A video leaves the row when a saved checkpoint reaches 90 % of its duration (including after seeking there), when its
accumulated watch time reaches 90 %, or when it is marked **Watched** or **Not interested**.
The shelf is hidden when there is nothing to resume. A video shown there is not repeated in the list below it.
History loads in batches until twelve eligible videos are found or it is exhausted. Disabled platforms, videos marked
**Not interested**, and subscriber-only videos when **Hide subscriber-only videos** is enabled do not occupy those twelve
slots. The row also works for an account with only watch history, without likes, subscriptions or connected sources.
The row waits for display settings before showing cards; if settings cannot be loaded, it uses the normal defaults
instead of staying in a loading state. If loading fails, **Retry** retries the failed reaction queries or history
page without discarding unrelated loaded data. Existing cards keep their current progress and order while reactions load,
and a known **Not interested** reaction removes a card immediately.
Only the local **All** feed skips pages whose remaining cards are hidden; connected-source feeds keep their scroll-based
pagination.

## Mobile navigation

Touchscreens keep the bottom navigation in portrait and landscape; rotating the device does not switch to the desktop sidebar.
Page titles and actions share a compact header. On narrow screens the tabs move below the title and scroll sideways.
Use the magnifying glass in History, Subscriptions, Settings or a channel to open a search field. Close it to clear the search.
**Commands**, **Notifications** and the light/dark **Theme** switch sit at the bottom of the desktop sidebar; on mobile, **Commands** and the theme switch are in the account sheet and **Notifications** is a page of its own.
Landscape touchscreen grids use three columns between 640 and 1699 CSS pixels wide, keeping thumbnails and their titles above the bottom navigation on a phone.

The account sheet scrolls its own content while the page behind it stays still. Swiping its backdrop does not dismiss it; tap outside the panel.

The Android app uses immersive mode: swipe from the top or bottom edge to reveal the system bars temporarily.
Outside fullscreen, Android's **Back** button closes an open modal before navigating to the previous page.
On the home feed, the first press displays a prompt; press Back again within two seconds to exit.
Rotation follows the device setting.

## Search

Search starts after a 400 ms typing pause; `Enter` starts immediately. The search dialog (quick search) shows what Viyu
already knows first, under **Your library**: your subscribed and cached channels and the videos in your history and likes,
instantly and without a request. Results from the server follow. Cards show whether a video is watched, liked or can be
resumed. A platform filter narrows mixed results. Channel results have their own **Subscribe** button.
The whole channel card opens the channel, while **Subscribe** stays an independent action.
The quick-search window keeps its size as results arrive, with scrolling inside the results list. Items in **Your library**
stay in place while online results load, so a result cannot move underneath your pointer.
On desktop, hovering a truncated title shows the full text in a tooltip that wraps long titles and unbroken words within the viewport. Tooltips are disabled on mobile and touch interfaces.

Pasting a video link (YouTube, a Twitch VOD, a PeerTube video of a listed instance) in the search field opens it after you
confirm. Disabled sources are never searched.

## Command palette

Press `Ctrl+Alt+P` (`⌘+Option+P` on Mac), or use **Commands** in the sidebar on desktop or in the account sheet on mobile.
`Ctrl+K` / `⌘+K` opens video and channel search directly. The same dialog has two modes: **Commands** and **Search**.
The input receives focus when the palette opens and when you switch modes, so you can type immediately.
Either shortcut switches to its mode; pressing the shortcut for the current mode again closes the palette.

`Ctrl+Shift+P` is not bound by Viyu: Zen and Firefox reserve it for private browsing.
The command shortcut uses Alt (Option on Mac) instead, without changing the quick-search shortcut.

Commands open the feed, subscriptions, series, history, likes, statistics, sources and settings sections.
They also set the light/dark/system theme or interface language, toggle private playback, collapse
or expand the sidebar, and log out. Administration entries appear only for administrators.
Typing filters translated action names and their categories, ignoring case and accents; it never starts a content
search or runs an action on its own. Use `↑` / `↓` to select, `Enter` to run, and `Esc` or the backdrop to close.
The palette does not open over another modal form or confirmation.

## Subscriptions

**Subscriptions** opens on the newest videos of the channels you follow. **Videos** and **Series** show the totals for
your selection. The sidebar counts subscriptions, and the numbers on collections count new videos.

Choose a collection, then open **Channels** to search within it. The selected channel replaces the **Channels** button.
Use **×** to return to the whole collection. Changing collections clears the channel selection.
Use the magnifying glass to search titles, or **Filters** to pick a platform or change the order, then **Apply**.
Videos can also be sorted by view count. Remove an active filter with its **×**.

- The server follows your channels whether or not anybody has Viyu open: it looks for new videos every 15 minutes and for
  streams every few minutes. YouTube's public feeds can themselves be 15 minutes late. What is stored shows immediately and
  new videos appear by themselves.
  When the queue is full, the next pass starts with the first channel that could not be queued, so repeated failures do not
  indefinitely postpone the other channels.
  Once a live check finds a stream has ended, listing requests already in flight cannot mark it live again.
  Later listings can still discover a new stream.
- Your **Feed** is kept ready too: it is renewed every half hour, and a few seconds after you like a video or follow a
  channel. An account that did not come for a week finds its last feed, renewed in the background.
- **Continue watching** also tops the **Videos** tab: the unfinished videos of the channels you follow, narrowed by the
  selected collection and platform. Select the heading to collapse or reopen it. The row is hidden during a search or
  when a single channel or creator is selected. Those videos then appear in the list.
- Exact publication dates come from the platform or, for YouTube, the channel's public RSS feed. Missing dates are never
  invented, and videos with unknown dates sort last.
- **Same creator on several platforms**: Viyu links matching channels automatically, and the filter shows one creator with
  platform badges. After selecting a creator, reopen the channel picker and expand **Organize** to rename it or **Separate**
  its channels. For a single channel, use **Group with…**. Suggested duplicate groups are also under **Organize**.
- **Collections** sort your channels by theme. A channel can be in several collections (a creator doing two
  different things), or in none: **Unclassified** collects channels you subscribed to but did not file yet.
  A creator group is always filed as a whole.
- **Filing a channel**: on a channel page, the **Collections** button below the header shows where the channel is
  filed and opens the collections to tick (or **New collection…**). Right after subscribing anywhere, the snackbar offers
  **File**. To reverse a change made in a filing or sorting dialog, toggle the collection again in the picker; those dialogs
  do not show an Undo snackbar.
- **Sorting unclassified channels**: if you have no collections yet, create one in **Organize collections** first.
  Then open **Channels → Organize → Sort**. One channel at a time,
  tick its collections (keys 1 to 9), then **Next** (Enter) or **Skip** to leave it unclassified.
- **Organize collections** (`/collections`) lists the collections: create, edit (name, icon), reorder by dragging, choose
  the notifications of all their channels, or delete them (their channels stay subscribed). Clicking a collection opens
  **Subscriptions** filtered on it.
- **Subscriptions → Series** lists the series of your subscribed channels.

## Series

Viyu infers series from the public catalogs of the YouTube and Twitch channels you follow. Explicit delimiters and episode
markers in titles are recognised (`Part 3`, `[09]`, `S05E01`). The series may also follow the episode's own title when it
carries the number (`Boss fight • Series (Partie 3)`, after a bullet, a spaced dash or a pipe). When such a series starts
at part 2, the one unnumbered video of the channel titled `First video • Series`, published no later than part 2, becomes
its part 1. If the numbered label is only a video format, Viyu uses the game name instead: `Outer Wilds - Let's Play FR #3`
is episode 3 of `Outer Wilds`. Two matching videos are required, and unrelated recurring words do not create a series.
A title ending in `(first look)`, `(preview)`, `(demo)` and similar qualifiers is treated as the pilot of the series.

A numbered series label in final parentheses or brackets keeps its complete name, including internal dashes; trailing
sentence punctuation is ignored. Shorter and longer names on the same channel may be joined when their numbering is
continuous and their publication order agrees. An explicitly numbered title is never treated as an unnumbered introduction.

Playlists that a channel published (Twitch collections) are shown in the channel's **Playlists** tab; opening one plays its
videos in the playlist's order. They do not create series. Twitch cannot list a collection of more than 100 videos. A video
that Twitch let expire leaves its playlists and series, and a series disappears once fewer than two videos remain.

When a numbering starts over (a demo, then the released game), Viyu may split the series into seasons; titles that name
seasons show one collapsible block per season with a **Play season** button, otherwise a single **Play series** button.

Episode numbers come from titles first. For videos without one, the server can read the number from thumbnails with OCR if
the administrator's server was built with it and the switch is on. Conflicting or failed results never invent a number.
Opening a channel starts a background job that fetches its whole catalog, not only the latest videos; the Videos, Series and
Playlists tabs of a channel page fill in as the listing and the analysis finish.

## History and likes

**History** lists what you watched, most recent first, with a progress bar from your resume position. The search field
finds a video by its title or its channel's name; with collections, chips limit the list to the videos of one collection's
channels. Both are kept in the page address. The card menu has
**Remove from history** and **Mark as watched/unwatched**, and **Clear all** empties your whole history (and its resume
positions) after confirmation, whichever chip is selected; it is not offered while searching. **Likes** lists the videos you liked. Likes, dislikes and **Not interested** stay in Viyu and
are not sent to the platforms; with a connected YouTube source, only the _watched_ mark is.

## Notifications

**Notifications** (in the desktop sidebar, or the account sheet's **Notifications** page on mobile) lists videos that subscribed creators released since you last looked, one line per creator (both platforms merged),
each opening the channel. A dot on **Notifications** or on your account tab marks new releases until you press **Mark all as seen**. Newly subscribed channels do not
flood you with their back catalog. Each channel page has a notifications menu next to **Collections**: **All new videos**
(the default, live streams included), **Live streams only** or **No notifications**; the collections list sets it for every
channel of a collection at once.

## Statistics

**Stats** shows what your account watched: total watch time and distinct videos, the most watched tags, categories and
channels, a month-by-month chart and the split between platforms, for all time, 30 days, 90 days or a year. Time is taken
from your Viyu history; platforms you turned off are left out.
