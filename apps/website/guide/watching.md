# Watching

## The player

Viyu plays videos in its own player, streamed through your Viyu server.

- **Controls**: play/pause, a seekable timeline that shows what is buffered, volume and fullscreen. With a mouse, controls hide
  shortly after the pointer stops moving or leaves the player. They remain available while paused, seeking or using the settings.
- **Touch controls**: as on YouTube's mobile player, play/pause (and **Next** in a series) sit in the middle of the video,
  the private playback and settings buttons at its top, the time, chapters and fullscreen above the timeline along its
  bottom edge. One tap on the video shows the controls without pausing playback; another tap on the video hides them.
  Controls hide after three seconds of inactivity during playback, including after a tap or scrub ends while the timeline
  still has focus. Keyboard-focused controls remain visible until focus leaves. Hidden buttons cannot take taps. Use your
  device's hardware volume buttons.
- **Seeking**: dragging the timeline previews the target time without moving the video. Releasing commits one seek; cancelling
  the gesture leaves playback where it was. Keyboard seeking still takes effect immediately. On touch, sliding a finger
  horizontally across the video does the same: right seeks forward, left backward, two minutes per player width.
- **Double speed**: holding a press on the video plays at 2× until it is released, even if the finger moves.
- **Shortcuts**: `Space` or `K` play/pause, `←`/`→` seek five seconds, `M` mute, `F` fullscreen, unless a field or another overlay owns the keys.
- **Settings menu**: separate **Quality**, **Audio language** and **Playback speed** (0.25× to 2×) sub-menus. Picking an option
  applies it and closes the menu. Changing quality or audio keeps your position and paused state.
- **Quality**: _Auto_ adapts the resolution to playback conditions and shows the one playing (for example `Auto · 720p`). A fixed
  resolution picks the best available quality up to that limit and stays on it. Set your default in Settings → Playback.
- **Audio** starts with the video's original language.
- **Autoplay** is on by default and can be switched off. If the browser blocks sound, Viyu plays muted and shows **Unmute**.
- **Chapters**: when a YouTube video has chapters, their boundaries show on the timeline and the current chapter opens a list
  for direct seeking.
- **Preview**: on a desktop with a hover-capable pointer, hovering the timeline shows a small preview frame when the platform
  provides one. Mobile and touch interfaces do not show hover previews or tooltips.
- **Resume**: Viyu saves your position in your account and resumes from it, also after a reload. Videos you watched at least 90 %
  of show a **Watched** badge; a video left past that point starts over from the beginning.
- **Fullscreen**: the player fills the screen without rounded corners or page margins, and the video's proportions are
  preserved. On a phone, the fullscreen button turns the screen to landscape (a vertical video stays upright) and leaving
  fullscreen frees the rotation again. Turning a phone sideways shows the video alone; turning it upright returns to the
  page, with the video above its description, comments and recommendations. After you leave the sideways view with its
  button or Back, the page stays until the phone has been turned upright once. On the web, the first tap in the sideways
  view also hides the browser's address bar. The Android app keeps immersive system bars hidden after fullscreen too; an
  edge swipe reveals them temporarily. Android's Back button exits fullscreen without leaving the video.

On a video page, the player comes first; the title, which can wrap to two lines on mobile, and the video details follow below it.
Android fullscreen support is part of the native app: installing a newly built APK is required to get native-shell changes;
updating only the Viyu server does not update an already installed APK.

### Private playback

The eye button in the player controls turns on **private playback** for the current browser tab; the command palette offers the same switch.
While it is on, new videos leave no history, resume positions or YouTube watch marks. The button stays highlighted and a short message
confirms each change. It hides with the other controls, including in fullscreen, so nothing stays over the picture.
Earlier activity is not erased. The mode survives reloads and ends when you close the tab.

### SponsorBlock

For YouTube videos Viyu asks [SponsorBlock](https://sponsor.ajay.app) for community-reported sponsor segments. A **Skip
sponsor** button appears inside a segment; **Automatically skip sponsored segments** (Settings → Playback, off by default)
skips it for you. The data is licensed [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/). If SponsorBlock
has nothing or is unreachable, playback is unaffected.

## Side panel

The first group of buttons lets you share and react. The second opens the **series** or **playlist**, **description**
(timestamps seek), **comments** or **chat**, and **recommendations**. Hover over a button for its name and available shortcut.
Select the highlighted button again or use the close button to collapse the panel.
On desktop, the panel floats over the right side of the video without resizing it. Click outside the panel or press `Escape`
to dismiss it. **Pin beside the video** puts the panel in a separate column; select the pin again to float it. Viyu remembers
this choice separately for streams, series and playlists, and standalone videos. Phones and narrow windows keep the panel
below the video. Only the panel content scrolls. Switch sections without losing your place in each one.

Live chat and the episode list open by default. Viyu remembers your choice separately for streams, series episodes and
plain videos. Full screen starts with the panel closed: reveal the playback controls and use the buttons at the top
to open an overlay. Leaving full screen restores the previous panel.

## Comments and chat

- **YouTube** and **PeerTube** show top-level comments. The server fetches them the first time somebody opens the section
  and keeps them, so they show at once afterwards. If the platform does not answer, it tries again for a while and they
  appear by themselves; the section shows an error once it gives up, and opening it again starts over.
- **Twitch** shows the chat. For a live stream it is live; for a VOD it replays in sync with the playhead. The chat is
  read-only, and shows emotes, colours, replies and a badge counting messages received while the panel is closed. If Twitch
  cannot be reached, the section says the chat is unavailable.
- Web addresses (`http://` and `https://`) in comments, chat and descriptions are links that open in a new tab.

## Live streams

A channel that is broadcasting shows a red **LIVE** badge and a **Watch live** button. On **Subscriptions**, live channels get
a red ring on their avatar and their streams come first in the video list.

A live stream starts at its live edge and never resumes a saved position. The time display becomes a **LIVE** indicator and a
**Back to live** button appears when you are more than 25 seconds behind. Twitch keeps only about 40 seconds of rewind; YouTube
keeps an hour. Streams leave no history entry. A stream that ended no longer shows as live, and opening its page says the
channel is not live right now.

## Series playback

When you watch an episode, the controls gain a **Next episode** button, and playback advances only after the media ends. Opening
an episode from History brings back its series.

When no next episode follows, the end screen offers **Replay** and recommended videos, without those your settings hide (watched
or subscriber-only videos). Cards use a wider layout with larger
titles on large players. The column count follows the player's width rather than the browser window; short players scroll
instead of shrinking the recommendations.

## Video cards

Cards show the title and channel, a compact view count (exact on hover), a relative publication date (full date on hover) and
the platform logo. Titles are the original ones by default; Settings → Playback has the **Original titles** switch. The card
menu offers **Mark as watched/unwatched** (Viyu account only, YouTube history is untouched), **Not interested**, **Copy
original link** and **Remove from history** where relevant.
