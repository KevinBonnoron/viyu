<h1 align="center">
  <img src="apps/client/public/favicon.svg" width="36" alt="" align="middle">
  Viyu
</h1>

<p align="center">
  A self-hosted video library and player for <strong>YouTube, Twitch and PeerTube</strong>.<br>
  Follow channels in one timeline and pick up where you left off on the web, desktop or Android.
</p>

<p align="center">
  <a href="#quick-start"><strong>Quick start</strong></a> ·
  <a href="https://kevinbonnoron.github.io/viyu/">User guide</a> ·
  <a href="https://github.com/kevinbonnoron/viyu/releases/latest">Downloads</a> ·
  <a href="#security-and-privacy">Privacy</a>
</p>

![Viyu subscriptions in dark mode, with collection filters, a Continue watching row and the latest YouTube and Twitch videos](docs/screenshots/subscriptions.webp)

> **Pre-alpha.** Viyu updates the database schema on startup. [Back up your data and encryption key](#data-and-backups)
> before upgrading.

## Features

- **Follow creators across platforms.** Group their channels, organise subscriptions into collections and choose which
  uploads or live streams trigger notifications.
- **Choose what to watch.** Browse subscriptions in chronological order or discover videos based on your likes.
  You don't need a YouTube or Twitch account for public videos.
- **Watch at your pace.** Resume on another device, jump between chapters, change speed or audio language, and skip
  sponsor segments with SponsorBlock. Follow Twitch chat live or in replay.
- **Share a server, not a history.** Each person has their own subscriptions, recommendations, watch progress and
  statistics. Switch between remembered accounts on a shared device.

<p align="center">
  <img src="docs/screenshots/sources.webp" width="32%" alt="Mobile source settings with YouTube and Twitch enabled and PeerTube turned off">
  <img src="docs/screenshots/history.webp" width="32%" alt="Mobile watch history with progress bars and collection filters">
  <img src="docs/screenshots/stats.webp" width="32%" alt="Mobile viewing statistics showing watch time by month and favourite topics">
</p>

<p align="center"><sub>Mobile web in light mode · Demo library with photos from <a href="https://unsplash.com/">Unsplash</a></sub></p>

<details>
<summary>Full feature list and playback details</summary>

- Subscribe to YouTube, Twitch and PeerTube channels; one feed, one subscriptions timeline, history, likes and "not interested". Channel and subscription pages share newest/oldest sorting across their video and series tabs, with undated entries last. Initial loading fills the available viewport; pagination adds one placeholder row matching the grid's columns.
- One account per person (yourself, a family member, a guest): subscriptions, collections, creator groups, history, resume positions, reactions, home feed, notifications, statistics and accent colour all belong to the account, and an administrator creates the accounts of family members. Several accounts can be remembered on a device and switched between without retyping the password. Collections sort channels by theme (a channel can be in several, or unclassified): channels are filed from their channel page, right after subscribing, or one at a time in a sorting dialog, and collection chips filter the subscriptions timeline and the home feed. Notifications are set per channel or per collection (all new videos, live streams only, none). Cross-platform channels can be grouped under a chosen name; groups can be renamed or separated.
- The Viyu home feed discovers videos outside your subscriptions without connecting a platform account. Up to three searches per enabled platform use liked topics corroborated by the videos' titles, or complete liked titles when no tag is supported; subscriptions provide title-supported topics, provider categories and titles as a fallback. Repeated descriptive tags alone do not establish an interest: a language tag on gaming videos must not turn into a language-learning search. Tags are matched as whole words/phrases, case-insensitively, with one vote per video. Search terms are sent to the platforms without account cookies. Successful public search pages are shared in a bounded, thirty-minute memory cache; concurrent requests share one lookup. The feed selects up to fifty videos by relevance and interleaves channels, applying "not interested" and watched/subscriber-only display preferences before selection. Subscriptions remain a separate chronological timeline; an account without usable signals is invited to search and like videos rather than shown invented recommendations.
  Discovery keeps its original unfiltered seed window, but subscription candidates apply dismissal, watched and subscriber-only preferences before the bounded query limit; live streams bypass watched/dismissed history, not subscriber restrictions. If public search fails, eligible cached subscriptions still feed the page. Cancellation remains an error, as does an outage with no eligible cache. When connected-source pages overlap the ranked API results, API positions win while the cards retain the connected session; remote-only entries follow in source/page order.
- Own HLS player: quality, audio language, speed, chapters, resume, SponsorBlock skipping with an in-player confirmation during loading, private playback and uniformly sized compact action buttons; fullscreen shows the video title alongside the controls. Channel, metadata and actions use separate rows when the player is narrow. Details stay beside the player on desktop only when the available area is at least 960px wide and wide enough for its height; touch, narrow and tall layouts stack them below to enlarge the video.
- Automatic playback quality adapts to bandwidth and shows the resolution actually playing (for example, `Auto · 720p`), including during quality changes; a fixed resolution keeps its selected limit separate from the current rendition.
- The HLS proxy renews expired or refused signed playback URLs on the server, including refused intermediate playlists, and retries the same resource without restarting the player. Recovery preserves rendition, parent playlist, segment and byte-range identity; encoded path separators remain distinct from real separators, and ambiguous replacements fail safely instead of serving different media.
- Long videos retain quality/audio playlists and initialization routes independently of segment churn. Ordinary encrypted segment URLs survive eviction of their routing entries; URLs exceeding the token limit use short routes in the bounded cache. VOD recovery indexes are bounded and scoped to the signed-manifest generation; live playlists are never indexed.
- Player gestures: click to play/pause immediately; rapid native mouse double-clicks (within 250 ms) or touch double taps on the left/right side seek five seconds backward/forward. Mouse seeking restores the initial playback state without flashing the play/pause icon: only that icon waits for the 250 ms window, not playback. Spaced clicks remain separate playback toggles. Hold the video for half a second with a mouse or finger for temporary 2× playback; releasing or cancelling restores the selected speed.
- Live streams: LIVE badges, jump-to-live, read-only Twitch chat (live and VOD replay).
- Channel profiles show provider-reported creation dates and public video totals; YouTube also supplies country and total views when available. Unknown metadata stays hidden, and existing profiles are enriched in the background. A channel page reads its videos, series and playlists straight from the database with realtime updates: the catalog fills in while the server lists the channel, without polling, and title searches cover every stored video of the channel.
- Video comments with expandable reply threads; long comments and replies show four lines by default, with controls to read the full message or collapse it again.
- Series inferred from YouTube and Twitch channel catalogs, with seasons and next-episode playback; playlists published by a channel (Twitch collections) are listed and played in their own order. Recommendations prioritize the next eligible episode of a known series even outside series mode, without enabling autoplay, then favor videos from the watched video's publication period rather than today's newest uploads.
- Recommendations beside a video exclude the current video, videos already watched by the account, and hidden subscriber-only videos before applying candidate limits, so excluded entries cannot crowd out eligible suggestions. They remain cache-only and do not change the subscriptions timeline.
- Search across the sources you enabled; paste a video or channel link to open it.
- Global command palette (`Ctrl+Alt+P`, or `⌘+Option+P` on Mac): navigation, theme, language and private playback; `Ctrl+K` / `⌘+K` opens content search directly.
- New-video notifications, watch statistics, account export/import as JSON.
- Optional connected sources (cookie import) for personalised YouTube/Twitch feeds and watch marking.
- Per-account source switches; PeerTube is off until you turn it on.
- Administration: public registration switch, user and role management, thumbnail OCR switch.
- English and French interface; light, dark or system theme.

</details>

## Quick start

One Go process serves the React web app, the video API and [PocketBase](https://pocketbase.io) for accounts, storage and
realtime updates. It uses yt-dlp to extract videos. The [desktop and Android apps](#native-clients) connect to the same
server.

### Docker

Save this as `compose.yaml` and replace the example dashboard credentials before starting the server.

```yaml
# compose.yaml
services:
  viyu:
    image: ghcr.io/kevinbonnoron/viyu:latest
    ports:
      - "8090:8090"
    environment:
      PB_SUPERUSER_EMAIL: admin@example.com
      PB_SUPERUSER_PASSWORD: change-me-please
    volumes:
      - viyu-data:/app/pb_data
    restart: unless-stopped

volumes:
  viyu-data:
```

```sh
docker compose up -d
```

Open <http://localhost:8090>, register an account, and give it the application `admin` role (the PocketBase dashboard at
`/_/` is a separate superuser account):

```sh
docker compose stop viyu
docker compose run --rm viyu admin promote you@example.com --dir=/app/pb_data
docker compose start viyu
```

The image runs one non-root process (UID/GID `1000:1000`) with yt-dlp, FFmpeg and Deno, exposes port 8090, stores data in
`/app/pb_data` and has a `HEALTHCHECK` (`viyu healthcheck`). A bind mount instead of a named volume must be writable by
`1000:1000`. Put the server behind HTTPS before using it from the desktop or Android app.

`PB_SUPERUSER_*` only create the first dashboard superuser when none exists and may be removed afterwards. Passwords
change later in the dashboard or with `viyu superuser upsert EMAIL PASSWORD`.

### Release candidates

To test upcoming changes, replace `:latest` with `:rc` in Compose, then run `docker compose pull viyu` and
`docker compose up -d`. Pin a specific build with a tag such as `ghcr.io/kevinbonnoron/viyu:0.8.0-rc.2`.
Matching server, desktop and Android downloads are marked **Pre-release** on [GitHub](https://github.com/KevinBonnoron/viyu/releases).

Use a separate data volume or [back up the data](#data-and-backups) first. A candidate may migrate the database;
switching back to `:latest` can require restoring the pre-upgrade backup.

### OpenID Connect (OIDC)

In **Administration → Settings → OpenID Connect**, register the redirect URL with your identity provider, then
choose **Add provider**. [Load the provider's configuration](apps/website/guide/self-hosting.md#openid-connect)
or enter the URLs manually. Test sign-in in a private window before signing out of your administrator account.

### Development (Nix devshell)

Every command runs inside the devshell, which provides Go, Bun, Task, yt-dlp, FFmpeg, Deno, the GTK/WebKit libraries for the
desktop app and the Tesseract/Leptonica libraries for OCR.

```sh
nix develop
task install
task dev            # Go + PocketBase on 127.0.0.1:8090, Vite on http://localhost:5173
```

Vite waits for `/api/health` (up to two minutes), then proxies `/api` and `/_` to the Go server. Run `task` to list all tasks.

Server tests run packages serially (`-p 1`) while retaining parallel tests and the race detector within each package, so SQLite fixtures do not multiply the CPU budget across packages. Fixtures copy a closed, migrated schema into independent database files; migration-specific tests still apply the migrations themselves.

## Configuration

Environment variables read by the code. The standalone `viyu` executable only reads the process environment; Docker
Compose also reads a `.env` file next to `compose.yaml` for substitution.

| Variable                                      | Used by            | Default                                                                    | Purpose                                                                              |
| --------------------------------------------- | ------------------ | -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| `VIYU_DATA_DIR`                               | server             | `db/pb_data`                                                               | Default data directory. The `--dir` flag takes precedence.                           |
| `VIYU_UI_DIR`                                 | server             | embedded UI                                                                | Serve the web UI from this directory instead of the embedded build.                  |
| `PB_SUPERUSER_EMAIL`, `PB_SUPERUSER_PASSWORD` | server             | unset                                                                      | Create the first dashboard superuser when both are set and none exists.              |
| `VIYU_SOURCE_KEY_FILE`                        | server             | `<data dir>/source_connections.key`                                        | Absolute path of the key that encrypts connected-source cookies.                     |
| `VIYU_OIDC_PRIVATE_HOSTS`                     | server             | unset                                                                      | Comma-separated `host:port` pairs allowed to reach private OIDC servers.             |
| `VIYU_YTDLP_CONCURRENCY`                      | server             | `6`                                                                        | Maximum yt-dlp processes running at once, for requests and background jobs together. |
| `VIYU_BACKGROUND_CONCURRENCY`                 | server             | `3`                                                                        | Maximum background jobs (listings, refreshes, dates, profiles, OCR) running at once. |
| `VIYU_PPROF_ADDR`                             | server             | unset (off)                                                                | Private address serving the Go profiles at `/debug/pprof/`, such as `127.0.0.1:6060` |
| `GOMAXPROCS`, `GOMEMLIMIT`                    | Go runtime         | CPU quota of the container, no limit                                       | CPU threads and soft heap limit of the server; logged at startup.                    |
| `VIYU_PEERTUBE_INSTANCES`                     | server             | `framatube.org, video.blender.org, tilvids.com, diode.zone, makertube.net` | Comma-separated PeerTube hosts the server may contact, read once at startup.         |
| `VIYU_HEALTHCHECK_URL`                        | `viyu healthcheck` | `http://127.0.0.1:8090/api/health`                                         | Probe address when the server listens elsewhere than the image default.              |
| `VIYU_SERVER_URL`                             | Vite dev server    | `http://127.0.0.1:8090`                                                    | Backend the dev server proxies to.                                                   |
| `VITE_CLIENT_TARGET`                          | client build       | unset                                                                      | `desktop` builds the shell UI with the server-setup screen (`task desktop:build`).   |

`TESSDATA_PREFIX` is read by Tesseract itself (the image and devshell set it). Docker builds accept the `YT_DLP_VERSION`
build argument; every Monday `release.yml` rebuilds the image of the latest release with the latest yt-dlp and republishes
it under the same tags, so extractor fixes arrive without a release.

Server flags are PocketBase's: `viyu serve --http=127.0.0.1:8090 --dir=db/pb_data`.

### Resources on a shared host

Background work (catalog listings, channel refreshes, publication dates, channel profiles, thumbnail OCR) runs at most
`VIYU_BACKGROUND_CONCURRENCY` jobs at once. The watch for streams (at most 3) and the feeds of the accounts (at most 2) come on top. Requests and background jobs share the `VIYU_YTDLP_CONCURRENCY` yt-dlp
slots: keep that number above `VIYU_BACKGROUND_CONCURRENCY`, as the defaults do, or background jobs can hold every slot
and a page or a search then waits for one of them to finish. From 3 slots up, one is always kept for opening a video.
The server also keeps up to 64 MB of recently played media in memory, so that reloading a page resumes at once.
A library of a few thousand channels and about 100,000 videos uses a few percent of a CPU and 200 to 350 MB of memory for
the server process; each yt-dlp process (Python) adds up to about 100 MB while it runs, in the same container.

On a host shared with other services, cap the container, which also bounds the yt-dlp processes:

```yaml
services:
  viyu:
    cpus: "2" # GOMAXPROCS follows the quota
    mem_limit: 1g # the server, SQLite's page cache, OCR and the yt-dlp processes together
    environment:
      GOMEMLIMIT: 400MiB # soft limit of the Go heap only: keep it well below mem_limit
      VIYU_YTDLP_CONCURRENCY: "4"
      VIYU_BACKGROUND_CONCURRENCY: "2"
```

`GOMEMLIMIT` makes the Go garbage collector work harder near the limit; it does not cover SQLite's page cache, the
Tesseract engine or the yt-dlp processes, which `mem_limit` does. The startup log prints the limits in effect.

To profile a running server, set `VIYU_PPROF_ADDR=127.0.0.1:6060` (inside the container, use `0.0.0.0:6060` and publish
the port on loopback only, `127.0.0.1:6060:6060`), then for example
`go tool pprof -top 'http://127.0.0.1:6060/debug/pprof/profile?seconds=60'`. The profiles are served without
authentication: never expose that port. With `0.0.0.0:6060`, the containers on the same Docker network reach it whatever
is published, and before Docker 28.0.0 so can the machines of the host's local network: unset the variable once done.

## Security and privacy

- **An account is required for everything that reaches the network.** Search, link resolution, video and channel data,
  live status, chat and media streams need a signed-in user. Only `/api/health`, `/api/registration` and PocketBase's auth
  endpoints are anonymous. Sessions travel as `Authorization: Bearer` headers (no cookie), including HLS and live-chat requests.
- **Public registration** is on by default; administrators can switch it off. Roles cannot be changed through self-service;
  the last administrator cannot be removed or demoted.
- **Rate limits** are on (PocketBase's limiter): 10 auth requests, 60 creations, 600 API calls and 1500 stream requests per 10 s.
- **SSRF hardening.** The server's own HTTP fetches (PeerTube, Twitch, publication dates, thumbnail OCR) go through a client
  that refuses private, loopback and link-local addresses, and PeerTube is limited to the instances you list.
- **Connected sources store session cookies on the server.** They are encrypted with AES-256-GCM, bound to the user and
  platform, and kept in a field no API client can read. The key lives in `source_connections.key` (mode 0600) in the data
  directory, or at `VIYU_SOURCE_KEY_FILE`. yt-dlp receives a decrypted temporary file in a private directory, removed after
  use. The server operator can read your session by design: connect only to a server you trust.
- **Terms-of-service risk.** Using a logged-in YouTube or Twitch session through automated tooling may violate their terms
  and can get the account restricted or banned. Viyu cannot prevent that; prefer a secondary account.
- **Shared cache.** Videos and channels fetched through a connected source are stored like any other and visible to every
  account on the server; the session itself (cookies) stays private to its owner.
- **Third parties contacted by the browser** (allowed by the Content-Security-Policy, nothing else is):
  [SponsorBlock](https://sponsor.ajay.app) receives the YouTube video id for skip segments;
  [Return YouTube Dislike](https://returnyoutubedislike.com) receives the id when YouTube hides the dislike count;
  artwork and emotes load from `i.ytimg.com`, `static-cdn.jtvnw.net` and the PeerTube instance hosts. Cookies and account
  tokens are never sent to them.
- The Android app disables backups (`allowBackup="false"`).

## Native clients

Both clients embed only the UI and ask for your server's address (`http://` or `https://`) on first launch.
They do not run PocketBase, yt-dlp or OCR. Authentication is stored per server; **Change server** is in the account menu.

Each GitHub release attaches:

| File                               | Platform                             | Notes                                                                                                                                                                      |
| ---------------------------------- | ------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `viyu-server-<os>-<arch>[.exe]`    | Linux, macOS, Windows × amd64, arm64 | The server, static (pure Go). Without thumbnail OCR, which needs Tesseract: use the Docker image for it. yt-dlp and ffmpeg must be on the `PATH`.                          |
| `viyu-desktop-linux-<arch>.tar.gz` | Linux amd64, arm64                   | Executable, `.desktop` launcher and icons. Needs GTK4 and WebKitGTK 6.0 on the host (Ubuntu 24.04, Debian 13, Fedora 39 and later).                                        |
| `viyu-desktop-windows-<arch>.exe`  | Windows 10/11 amd64, arm64           | Requires the WebView2 Runtime (see below). Unsigned: SmartScreen warns on first launch.                                                                                    |
| `viyu-desktop-macos-universal.zip` | macOS 13+, Apple silicon and Intel   | `Viyu.app`. Unsigned: open it once, then allow it in **System Settings → Privacy & Security → Open Anyway** (on macOS 14 and earlier, right-click it and choose **Open**). |
| `viyu-<version>-android-debug.apk` | Android 8+ (SDK 26)                  | Debug-signed; there is no release signing.                                                                                                                                 |

- **Windows prerequisite.** If it is missing, install the [Evergreen WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/consumer/)
  before launching Viyu. It is usually present on Windows 11 and many Windows 10 devices, but is not guaranteed to be
  installed. The released executable does not bundle the runtime.
- **Desktop.** Locally, Linux only: `task desktop:run` or `task desktop:package` (a `bin/viyu-desktop-linux-<arch>.tar.gz`).
  Binaries built in the Nix shell keep Nix runtime references; the released archives are built against the system
  libraries. Not an AppImage. The Windows and macOS builds come from CI only.
- **Android.** Locally: `bun run --cwd apps/client build:android`, then `./gradlew assembleDebug` in `apps/android`.

## Data and backups

The schema is a single snapshot (`apps/server/internal/migrations/schema.json`). A new data directory is created from it;
an existing one is synced to it once per snapshot version at startup: collections, fields, indexes and rules are brought to
match, records are kept, a field whose type changed keeps its values, and only the values of a field the snapshot no longer
defines are dropped. Back up before upgrading. Never run two processes against the same directory. Data a snapshot change
needs more than that for is handled by Go steps of that sync, guarded so each runs once: the paired devices of the
abandoned YouTube companion are deleted this way (`migrations/companion.go`), the subscriptions it created staying as
ordinary ones, and data written when accounts had several profiles is moved to the account
(`migrations/profiles_to_accounts.go`): each profile becomes a collection of its account, duplicates are merged and the
first profile's colour becomes the account's accent.

Back up the whole data directory (`pb_data`: `data.db`, `auxiliary.db`, `storage/`) **and** the encryption key. Without
the key, saved sources must be reconnected. If you set `VIYU_SOURCE_KEY_FILE`, back that file up separately; keeping it off the
backup medium means a stolen data copy does not hold both ciphertext and key. Never publish cookie exports, the key or backups.

## Logs

Warnings and errors (a platform that failed a search, a rate limit, a background job that failed) are printed to standard
error, so `docker compose logs` shows them, and are also kept in the PocketBase dashboard (`/_/`, **Logs**) with the
informational entries.

Video-card metadata enrichment keeps its date skeleton during temporary network, timeout, HTTP 429 and server failures,
then retries after 30 seconds with an increasing delay capped at five minutes (or longer if `Retry-After` asks for it).
A rate limit pauses the card queue as a whole; leaving the cards cancels their pending work. Non-retryable failures offer
an inline retry, while a successful response without a date is shown as unknown. yt-dlp cooldown responses expose
`Retry-After`, including to native clients, so cards do not keep asking during the server's shared cooldown.

## Development tasks

Run inside `nix develop`.

Tasks are named `<target>:<action>` (`server`, `client`, `desktop`, `docs`, `docker`); `task` lists them all.

| Task                                                                 | What it does                                                                                     |
| -------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `task install`                                                       | Install each JavaScript app's dependencies and the Go modules.                                   |
| `task dev`                                                           | Run `server:dev` (watchexec + Go) and `client:dev` (Vite). `docs:dev` serves this documentation. |
| `task client:build`                                                  | Build the web UI into the server embed directory.                                                |
| `task server:build`                                                  | Build `bin/viyu` with the embedded UI.                                                           |
| `task desktop:build`, `desktop:run`, `desktop:package`               | Build (UI included), launch or package the Linux desktop app.                                    |
| `task docs:build`, `task docker:build`                               | Build the user guide, a local Docker image.                                                      |
| `task test`                                                          | Server tests with `-race`, desktop tests, client tests.                                          |
| `task lint`                                                          | Biome, version check, `gofmt`, `go vet`.                                                         |
| `task type-check`, `task format`, `task audit`, `task version:check` | Client types, formatting, vulnerability scan, version format.                                    |

There is no root `package.json`: `apps/client` and `apps/website` each have their own `package.json` and `bun.lock`, and
Biome comes from the devshell at the version `biome.json` is written for.

Releases are automated with [release-please](https://github.com/googleapis/release-please) from Conventional Commits
(`fix:` bumps the patch, `feat:` the minor version, `feat!:` the minor version too while the version is below 1.0).

- **Pull request** → `.github/workflows/ci.yml`: lint, tests and the builds that could break, only for the changed paths.
  It publishes nothing.
- **Push to `main`** → `.github/workflows/release-please.yml` only: it keeps a release pull request up to date with the
  next version in `VERSION` and the `CHANGELOG.md` entry. While that PR is open, each merge changing application
  code, dependencies or release build inputs gets a [release candidate](#release-candidates) for the proposed version,
  regardless of commit type. This includes Dependabot updates to the apps, Docker and release workflow. Changes only
  to documentation, the website, test workflows or release metadata do not qualify. Numbering starts at `rc.1` for each target.
  The release PR and its merged commit must match the latest candidate for that version: same build inputs,
  a successful Release workflow and a published GitHub pre-release. If publication is still in progress, rerun
  the failed check once it finishes. The stable tag (`v<version>`) and GitHub release are created only after
  validation of the merged commit, even if a later push triggers the check.
- **Candidate tag** (`vX.Y.Z-rc.N`) → `release.yml` publishes a GitHub pre-release with the same binaries as stable
  and Docker images for amd64 and arm64 tagged `X.Y.Z-rc.N`. Only the newest candidate moves `rc`.
- **Stable tag** → `.github/workflows/release.yml`: builds and publishes without testing again (the pull requests did): the
  Docker image for amd64 and arm64 on native runners (`X.Y.Z`, `X.Y`, `X` from 1.0, and `latest` for the latest
  release), the server and desktop binaries and the APK attached to the GitHub release (see
  [Native clients](#native-clients)), and the user guide on GitHub Pages. A tag pushed by hand starts it too and gets a
  GitHub release with generated notes.
- **Every Monday** → `release.yml` again: the latest release's image rebuilt from scratch with the latest yt-dlp, an audit
  of its dependencies, and the caches pull requests read saved on `main`.

Never edit `VERSION` by hand: release-please owns it.

`task version:check` verifies that `VERSION` is `MAJOR.MINOR.PATCH`. Stable tags must match it exactly.
Candidates target a newer version without changing the file. The APK and Docker image label use the tag version.

A lefthook pre-commit hook (Biome, gofmt) is installed by the devshell; skip it once with `LEFTHOOK=0`.
Dependabot opens one pull request a week that updates Go, Bun (each app), Docker, GitHub Actions and Gradle together
(a multi-ecosystem group, `build(deps): …`). These commits do not start a new release cycle on their own.

OCR for series numbering needs Tesseract and Leptonica and is compiled in with the `ocr` build tag (`go build -tags ocr`).
The Docker image builds with it and the devshell provides the libraries. Without the tag the server builds without CGO and
reports OCR as unavailable.

Stack: Go 1.27, PocketBase 0.43, Wails 3 (`v3.1.0`, GTK4 build), React 19 with TanStack Router/DB, Vite, Bun, VitePress.

## Layout

- `apps/server`: Go + PocketBase server (`main.go`: `serve`, `superuser`, `admin promote`, `healthcheck`).
  - `internal/app`: composition only (options, wiring, PocketBase hooks, start/shutdown).
  - `internal/httpapi`: thin route handlers, auth middleware, one `{code, message}` error envelope (`internal/apierr`).
  - `internal/platform`: platform interface and injected registry; `youtube/`, `twitch/`, `peertube/` hold every
    platform-specific rule, and `all/` is the one list of them (the schema's `platform` selects are tested against it).
  - `internal/ytdlp`: the single yt-dlp runner (global concurrency budget, process-group kill, typed errors).
  - `internal/safehttp`: outbound HTTP client that refuses private/reserved addresses, redirects included.
  - `internal/cache`: generic TTL cache with single-flight.
  - `internal/catalog`: video/channel records (upsert, freshness, presentation, history identity).
  - `internal/media`: HLS proxy (manifest cache, playlist rewrite, resource type whitelist).
  - `internal/sources`: connected sessions (encrypted cookies) and per-account source activation.
  - `internal/accounts`, `subscriptions`, `feed`, `search`, `stats`, `comments`, `live`, `chat`: features.
  - `internal/jobs`: background queues and workers (catalog sync, metadata and channel profile backfills).
  - `internal/series`: series inference and storage; `series/ocr` is compiled only with `-tags ocr`.
  - `internal/migrations`: the single schema snapshot (`schema.json`); `internal/ui`: embedded UI and its headers.
- `apps/client`: React UI shared by web, desktop and Android ([notes](apps/client/README.md)).
- `apps/desktop`: Wails 3 shell and Linux packaging.
- `apps/android`: Capacitor Android project.
- `apps/website`: VitePress user guide, published to GitHub Pages.
- `docs/adr`: architecture decision records.
- `docker/Dockerfile`, `flake.nix`, `Taskfile.yml`, `.github/workflows/`: build, toolchain, CI and releases.

CI runs only the jobs the changed paths need (the table is at the top of `ci.yml`): a client change builds and tests the UI,
a Dockerfile change builds the image for amd64 without pushing, and so on. Dependency audits (`scripts/audit.sh`:
`bun audit`, `govulncheck`) run when dependencies change and weekly, so a newly published advisory does not fail an
unrelated pull request.

## License

MIT. See [LICENSE](LICENSE).
