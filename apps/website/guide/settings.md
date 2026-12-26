# Settings and accounts

Open **Settings** from the account menu at the bottom left of the sidebar. On small screens the sidebar becomes a bottom bar
(Feed, Search, Subscriptions, History, then your account); the account tab opens a sheet with your other accounts,
notifications, likes, sources, settings, server selection and logout. The search field in Settings looks through all tabs, ignoring accents.

## Account

Everything you do in Viyu belongs to your account: subscriptions, collections, creator groups, history, resume positions,
likes, notifications, feed, statistics and settings, including the accent colour. Family members each get their own
account, which an administrator creates in **Settings → Administration**.

- Your display name and avatar (JPEG, PNG, WebP or GIF, up to 5 MiB) appear in the sidebar. The email address is read-only.
- Changing the password asks for the current one.
- **Your data** exports your collections, subscriptions, settings, reactions and watch history as one JSON file (format
  version 4), and imports such a file into another Viyu server. Importing merges: collections match by name, subscriptions
  by channel, reactions and history by video; nothing is deleted. Files exported by older versions still import: those of
  versions 1 to 3 held profiles, which are all merged into your account, each profile name becoming a collection when the
  file has several. The file contains your viewing data, so import only into a server you trust.
  An imported entry is marked watched when its saved position or accumulated watch time reaches 90 % of a known duration,
  even if the file says otherwise. Explicit watched marks are kept, and an unknown duration does not imply completion.

## Accounts on this device

The login form has **Remember this account on this device**, checked by default; registering always remembers the new
account. A device can remember several accounts, for example yours and those of the people who share it. The device keeps
each account's session token, never its password.

The account menu (the account popover in the desktop sidebar, the account sheet on mobile) lists the accounts remembered
on this device, never the users of the server. Choosing one switches to it without a password and reloads the app. **Add
an account** opens the login form, and **forget** next to an account removes it from the device. When a remembered session
has expired or was revoked, choosing it opens the login form with the email address already filled in. **Logout** forgets
the current account and offers the remaining remembered ones.

## Upgrading from profiles

Servers updated from a version where accounts had several profiles move that data to the account: every profile becomes a
collection of the account holding the same channels, duplicate history, likes and subscriptions are merged, and the first
profile's colour becomes the account's accent colour.

## Appearance and language

**Appearance** offers light, dark or system theme. The theme is a per-device preference; the accent colour (ten palettes,
teal by default) belongs to your account and is chosen in **Settings → Appearance**. **Theme** in the desktop sidebar or in
the account sheet on mobile toggles between light and dark. **Language** switches the interface between English and French.

## Playback preferences

Settings → Playback has two groups:

- **Player behaviour**: default quality, autoplay, automatic SponsorBlock skipping.
- **Content and display**: hide Shorts, hide watched videos, hide subscriber-only videos (Twitch) and original titles.

Hiding watched videos applies to feeds, subscriptions and end-of-video suggestions, never to search, channel pages, history or
likes, so a video you look for stays findable, nor to a stream still live. It is based on your account's Viyu history, not
your full YouTube history.
Hiding subscriber-only videos also keeps them out of
**Continue watching** and new-video notifications.

## Native apps

The desktop (Linux) and Android apps ask for your server's address (`http://` or `https://`) on first launch and then use the
normal login. Choose **Change server** in the account menu to switch; each server keeps its own sign-in.

On Android 17 and later, the Android app asks for the **Nearby devices** permission when it connects: Android needs it to
reach a server on your local network. A server reached over the internet works without it. If you refused it, allow it in
**Settings → Apps → Viyu → Permissions**.

## Administration

Users with the `admin` role see an **Administration** section with two pages:

- **Settings**: switches for public registration (on by default; turning it off rejects new sign-ups without affecting
  existing or administrator-created accounts) and for thumbnail OCR, when the server includes it.
- **Users**: list, create, edit and delete accounts and roles; this is where the accounts of family members are created.
  Public sign-up and self-service cannot change roles, you cannot delete or demote yourself, and the last administrator is
  protected.

The first administrator is made from the command line (the PocketBase dashboard at `/_/` is a separate superuser account):
see [Running a server](/guide/self-hosting#first-administrator).

## Licenses

**Licenses and credits** in the page footer shows Viyu's MIT license and the attribution for services such as SponsorBlock and
Return YouTube Dislike.
