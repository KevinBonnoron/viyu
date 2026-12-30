# Running a server

The commands, the compose file and the full table of environment variables live in the repository README so they exist in one
place:

- [Quick start with Docker](https://github.com/KevinBonnoron/viyu#docker)
- [Testing release candidates and reverting safely](https://github.com/KevinBonnoron/viyu#release-candidates)
- [Configuration](https://github.com/KevinBonnoron/viyu#configuration)
- [Data and backups](https://github.com/KevinBonnoron/viyu#data-and-backups)
- [Development setup](https://github.com/KevinBonnoron/viyu#development-nix-devshell)

This page covers what to know once it is running.

## What you need

One container (or one `viyu` process) with yt-dlp, FFmpeg and Deno available and a persistent data directory. Put HTTPS in
front of it when it is reachable beyond your network: the apps accept `http://` addresses too. The official image includes everything
and runs as a non-root user.

## First administrator

Register a normal account in the web UI, then promote it with the `viyu admin promote EMAIL` command, run against the data
directory while the server is stopped. The README shows the Docker form. As an alternative, a PocketBase superuser can change
the account's `role` from `user` to `admin` in the dashboard at `/_/`.

The dashboard superuser is separate from Viyu accounts. It is created from `PB_SUPERUSER_EMAIL` and `PB_SUPERUSER_PASSWORD`
on first start, or through the link printed in the startup log.

## Registration and users

Public registration is on by default. If the server is for a few people, turn it off in Administration → Settings and create
accounts from Administration → Users.

## OpenID Connect

1. In Viyu, open **Administration → Settings → OpenID Connect**. Copy the redirect URL, for example
   `https://viyu.example.org/api/oauth2-redirect`. Use the public HTTPS address, including any path prefix.
2. Register a confidential client with your identity provider. Add that exact redirect URI and enable the
   authorization code flow with PKCE and the `openid`, `email` and `profile` scopes. The user info endpoint must
   return a stable `sub`, `email` and `email_verified: true`. Only verify addresses after proving ownership.
3. In Viyu, choose **Add provider**. Enter the exact issuer URL or the URL of its `.well-known/openid-configuration`
   document and choose **Load configuration**. Review the authorization, token and user info URLs. If discovery is
   unavailable, choose **Enter URLs manually** and copy the three HTTPS URLs from your provider.
4. Choose the name to show on the sign-in page, enter the client ID and secret, then choose **Save and enable**.
   In a private browser window, open Viyu and select the provider.
   Allow pop-ups and make sure your reverse proxy streams `/api/realtime` without buffering. Desktop and Android use
   the system browser; return to the app after authorizing. Keep password sign-in enabled until you have tested access.

If the issuer, token or user info host resolves to a private LAN address, set `VIYU_OIDC_PRIVATE_HOSTS=id.example.org:443`
on the Viyu server and restart it. List the exact `host:port` pairs separated by commas. HTTPS and a trusted certificate
are still required. Loopback and link-local addresses are always blocked.

Only add providers you trust to verify addresses, including those of administrators. The first sign-in links an
existing account by verified email. If that account was unverified, PocketBase resets its
old password for security. With public registration off, create the account in **Administration → Users** first.
With registration on, a new account starts as an ordinary user. Signing out of Viyu does not sign you out of the provider.

## Sources and yt-dlp

All extraction goes through yt-dlp, and the server limits how many yt-dlp processes run at once (default 6,
`VIYU_YTDLP_CONCURRENCY`). Raise it on a strong host, lower it on a small one. Searches and page views queue instead of
overloading the machine. From 3 processes up, one is always kept for opening a video.

While at least two processes are free, the server also prepares videos that are likely to be opened next: the first four of
**Continue watching**, the one your mouse rests on, and the next episode.

YouTube changes often. If videos fail to play while their metadata still loads, update yt-dlp: the published image is
rebuilt every week with the latest release, so pulling the image is usually enough.

PeerTube only contacts the instances in `VIYU_PEERTUBE_INSTANCES`; add the ones your users follow.

## Background work

The server keeps subscribed channels up to date on its own, at most `VIYU_BACKGROUND_CONCURRENCY` jobs at once (default
3). Keep it below `VIYU_YTDLP_CONCURRENCY` (default 6), so that yt-dlp slots stay free for the work you wait for (a page,
a search, a video):

- The whole catalog of a subscribed channel is listed again 24 to 30 hours after its last complete listing, the oldest
  first; channels drift apart instead of all coming due together. Opening a channel lists it as before.
- New videos and streams of subscribed channels are looked for all the time, through the platforms' public feeds, which cost
  a small request each. yt-dlp only runs for a channel whose feed names something new, and once an hour per YouTube channel
  to find streams its feed left out. This watch is not counted in `VIYU_BACKGROUND_CONCURRENCY`: it runs at most 3 yt-dlp
  processes at once, mostly in the first minutes after a start.
- The feed of each account seen within a week is renewed every half hour with a few searches.
- After a start, catalog listings resume after a minute and channel refreshes after two, instead of all at once.
- A lookup that fails (a channel listing, a video page, a channel profile, a thumbnail) is retried later and later: from
  minutes or an hour, doubling each time. After several failures in a row it is parked: tried again after a week for a
  channel catalog, a month for the rest. A restart does not reset this.
- Series are inferred again when a channel's catalog changes, not on every start, and thumbnails are read once.

See [Resources on a shared host](https://github.com/KevinBonnoron/viyu#resources-on-a-shared-host) for container limits
and profiling.

## Connected-source key

Connected-source cookies are encrypted with `source_connections.key` in the data directory, or the file named by
`VIYU_SOURCE_KEY_FILE`. Back it up with the data; if it is lost, users must reconnect their sources.

## Backups and upgrades

Copy the whole data directory (and the key file if it is stored elsewhere) while the server is stopped, or use the
dashboard's backup feature. Upgrade by pulling the new image and restarting.

Viyu is pre-alpha: the database schema is a single snapshot, and a release that changes it requires an **empty data
directory**. Check the repository for schema changes before upgrading, and keep the old directory until the new instance works.

## Health

`/api/health` answers when the server is up. The Docker image uses `viyu healthcheck` (set `VIYU_HEALTHCHECK_URL` if you
change the listen address).
