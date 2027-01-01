# Changelog

## Unreleased

### Features

* Discover videos outside subscriptions through cached public searches based on each profile's likes and subscription videos, without platform cookies; retain relevance order, diversify channels and apply discovery visibility preferences before the feed limit.
* Follow subscribed channels from the server whether or not anybody has the application open: new videos are found within about 15 minutes instead of a day, and streams are known before the page is opened.
* Keep the feed of each account ready on the server, including the home feed of connected sources: it shows at once instead of searching the platforms on every visit.
* Prepare the videos likely to be opened next while the server is idle: the first ones of **Continue watching**, the one the mouse rests on and the next episode.
* Search the history by video title or channel name; the search is kept in the page address with the collection filter.
* Keep subscriptions compact: browse collections, search channels within a collection, and see video and series totals beside the tabs. **Filters** holds platform and sort options, including most popular videos. Collapse **Continue watching** to make more room for new videos.
* Share the compact header, tabs and on-demand controls across Viyu. Feed and Subscriptions share a collapsible **Continue watching** row with up to six compact thumbnails and titles underneath. Subscribe from the channel header. Video lists show single-line titles with tooltips only when truncated, and four columns on large desktops.

### Fixed

* Keep the dialog in place when switching between Commands and Search or filtering the command list.
* Start a video without waiting for its details again: what is already stored shows at once and is refreshed behind playback.
* Never open a video without its title: a video known only by its address is completed by the server first.
* Keep loading while failed playback, comments and Twitch chats are retried on their own, instead of showing an error with a retry button. An error only shows for what waiting cannot solve: a video that was removed, is private, restricted or not started says so at once.
* Keep comments on the server, so they show at once the next time they are opened.
* Open dubbed YouTube videos about three seconds sooner.
* Stop long lookups from being cancelled and started over after 20 seconds.
* Show the subscriptions page sooner: count new videos from an index, compress the web client and let browsers keep it.
* Keep the video and its actions on screen while reading comments, descriptions, recommendations or episodes. The panel scrolls independently on the right on desktop, below the video on mobile and over the video in full screen. The episode list stays accessible even if a video is unavailable.
* Keep **Continue watching** to one row with a **Show all** button instead of a scrollbar that covered the cards; touchscreens still swipe it, without a scrollbar.
* Load a page of the subscriptions timeline from an index instead of sorting every stored video.
* Look up subscribed channels that are not live every five minutes instead of every two, so an open subscriptions page no longer keeps the server busy.
* Keep a yt-dlp slot free for opening a video while live lookups, searches and background jobs run.
* Open YouTube videos a few seconds sooner by asking YouTube only for what playback needs.
* Stop reading a video opened through a connected source from YouTube again on every reload.
* Resume playback at once after a page reload: the server keeps recently played media in memory, and the stream address for as long as YouTube honours it.
* Start long videos sooner on slow connections: the playlists of a two-hour video shrink from about 3 MB to under 100 KB each.
* Keep the subscriptions, watch history and series loaded for an hour, so coming back from a video shows them at once.
* Show the title, channel, duration and resume position of a video as soon as its page opens, instead of `0:00` until YouTube answered.
* Start playback at the quality the connection carried last time instead of testing it first.
* Stop the labels of the mobile navigation bar from overlapping on narrow screens.
* Show a black player with the loading spinner while a video loads on Android instead of the WebView's default grey play icon.
* Keep the player settings menu above the seek bar and buttons in full screen on touch screens, such as a phone held sideways; longer lists scroll inside it.
* Show watched videos in search results and on channel pages, as quick search already did. **Hide watched videos** still applies to the feed and subscriptions, except for streams that are still live. Channel pages also show videos marked **Not interested**.
* Apply **Hide watched videos** and **Hide subscriber-only videos** to end-of-video suggestions. A stream that is still live is never hidden just because you watched it.
* Start a video over from the beginning when it was left past the watched threshold, instead of resuming on its last frames.
* Leave videos paused when the browser blocks autoplay with sound instead of automatically muting them, including when returning to a video.
* Keep ranked API positions for home-feed videos also returned by connected sources, retaining the connected session on each card and deduplicating paginated source results.
* Preserve eligible cached subscription videos during public-search outages, and filter hidden subscriptions before the bounded candidate limit while keeping unfiltered discovery seeds and live-history exceptions.
* Ground discovery topics in source video titles instead of raw tag repetition, so descriptive language tags on unrelated videos do not generate language-learning recommendations; preserve genuine language-learning interests.
* Keep video-grid skeletons until local watch history, reactions and display settings are ready; retain checked cards while subsequent pages load.
* Wait for the subscription resume shelf before displaying the timeline, so resumable videos do not briefly appear in both lists.
* Hide playback controls and their keyboard handlers while end-of-video suggestions or the next-episode screen are displayed; restore them on replay.
* Keep subscription video and series views mounted across tab switches, preserve hidden virtual-grid measurements, and retain explicit `tab=videos` / `tab=series` URLs.
* Show a retryable error when display preferences fail to load instead of leaving video grids on permanent skeletons.
* Continue empty-feed pagination after a status-query error only when known filters exclude every candidate; keep pending or unchecked videos withheld.
* Reset active seek gestures when the end screen appears so replay remains seekable even without pointer-capture cleanup.
* Fetch YouTube and PeerTube comment replies, retaining replies to the last included YouTube thread and bounding PeerTube reply requests.
* Enforce YouTube reply limits after extraction as well, so inline replies cannot exceed five per thread or fifty in total; orphan replies do not consume the budget.
* Collapse long comments and replies to four lines with show-more/show-less controls, while keeping short messages at their natural height.
* Refine comment metadata and reply threads with singular/plural labels, a stable text-and-chevron toggle, a subtly tinted reply group and no mobile indent.
* Keep the visible reply count as the toggle's accessible name in both states, so speech-input users can activate it by its label.
* Align quick-search tab labels and their keyboard shortcuts on the same text baseline.

## [0.8.0](https://github.com/KevinBonnoron/viyu/compare/v0.7.0...v0.8.0) (2027-01-01)


### Features

* **admin:** configure OpenID Connect providers in Viyu ([e8f851c](https://github.com/KevinBonnoron/viyu/commit/e8f851cca400d2bedaa086b927db7376e0c43501))
* **auth:** sign in with OpenID Connect ([7f992ee](https://github.com/KevinBonnoron/viyu/commit/7f992ee32f8594e0cb6c8211a2c628bb69d9a24f))
* **client:** float the desktop side panel over the video ([51b08f6](https://github.com/KevinBonnoron/viyu/commit/51b08f6c75d36939752bfd6edf5d6826fb8dde93))


### Bug Fixes

* **client:** expand subscriptions search inside wide headers ([f37716e](https://github.com/KevinBonnoron/viyu/commit/f37716e4c26c4cf8206a59b7c71051f90d7dfd17))
* **series:** group numbered gameplay formats by game title ([7157976](https://github.com/KevinBonnoron/viyu/commit/71579764d3423104edcf43976ac4410c8d46b930))
* **server:** align thumbnail OCR in development and Docker ([31a4641](https://github.com/KevinBonnoron/viyu/commit/31a4641d1359ff121233d6670b8293e5ebeda0d9)), refs [#101](https://github.com/KevinBonnoron/viyu/issues/101)
* **server:** isolate thumbnail OCR crashes from playback ([37f9fad](https://github.com/KevinBonnoron/viyu/commit/37f9fada8b4e231a836245e1a6f361e52e21350a)), refs [#101](https://github.com/KevinBonnoron/viyu/issues/101)

## [0.7.0](https://github.com/KevinBonnoron/viyu/compare/v0.6.0...v0.7.0) (2026-12-29)


### Features

* **client:** add a compact, collapsible continue watching row ([73a1fae](https://github.com/KevinBonnoron/viyu/commit/73a1fae65e3b59473ca8593c4e427584194483c1))
* **client:** give phones their own filter controls ([9b86838](https://github.com/KevinBonnoron/viyu/commit/9b86838ff7f0925a4ff2c19aea25292deaa29563))
* **client:** share the compact subscriptions layout across pages ([d0d7124](https://github.com/KevinBonnoron/viyu/commit/d0d7124c0a5ace78c99ee589b1c7044f52c3d978))
* **client:** streamline subscription filters and show scoped tab totals ([c970eca](https://github.com/KevinBonnoron/viyu/commit/c970ecaf152ec435078a3e1bade84c0017e509a5))
* **comments:** keep comments on the server ([c63e252](https://github.com/KevinBonnoron/viyu/commit/c63e2522154c95bec5072b2bacab690ad37611c0))
* **feed:** keep the feed of each account ready ([eebafd5](https://github.com/KevinBonnoron/viyu/commit/eebafd5eedf2fccba33060ae3718346682e72e4c))
* **player:** group video actions and scroll panels independently of playback ([1267505](https://github.com/KevinBonnoron/viyu/commit/126750507fe66d2441ac42c0ec3dccb16d651593))
* **player:** open videos from what is stored and retry on the server ([a7f2d63](https://github.com/KevinBonnoron/viyu/commit/a7f2d637ccaa508e96c1fdd18832d16e31b17646))
* **subscriptions:** follow the channels whether or not anybody is there ([81b2e9d](https://github.com/KevinBonnoron/viyu/commit/81b2e9ded7954d3ada82a76e3ce7097151420bfb))


### Bug Fixes

* **chat:** keep loading while a Twitch chat is out of reach ([372ba4e](https://github.com/KevinBonnoron/viyu/commit/372ba4ea35a4a3aa94bffa1a4f4c4a4f15c5a8b3))
* **client:** keep Commands and Search at the same size ([8c7cc72](https://github.com/KevinBonnoron/viyu/commit/8c7cc7242120b5e89b956e61f98c638fb093a6fb))
* **client:** keep Continue watching to one row ([db56ce5](https://github.com/KevinBonnoron/viyu/commit/db56ce5341649bf3d1cb8da8fe648f2d9e5deabd))
* **client:** refresh the video count when loaded rows change ([1cf4133](https://github.com/KevinBonnoron/viyu/commit/1cf41333ca66458d71e99e5db6be8b7fa71116ff))


### Performance Improvements

* **player:** open videos sooner and show where they resume ([d6aac60](https://github.com/KevinBonnoron/viyu/commit/d6aac609f6eb4a77fc8cde6cd921828df566a9b8))
* **player:** resume at once after a page reload ([397574f](https://github.com/KevinBonnoron/viyu/commit/397574f0e8b13dd947b7511dd3b9dac7f200a528))
* **subscriptions:** show the page sooner ([61b0c00](https://github.com/KevinBonnoron/viyu/commit/61b0c00b3e206b5c6a193293f257dcac0e6da2bd))
* **subscriptions:** show the subscriptions at once, and again when coming back from a video ([2574114](https://github.com/KevinBonnoron/viyu/commit/2574114167ac60d2e40c9bd5b7818ec795746058))
* **youtube:** open dubbed videos sooner ([f9b633a](https://github.com/KevinBonnoron/viyu/commit/f9b633a1878607f779548dd1ba2a4d97dc253115))

## [0.6.0](https://github.com/KevinBonnoron/viyu/compare/v0.5.0...v0.6.0) (2026-12-23)


### Features

* **server:** opt-in pprof endpoint and runtime limits at start ([fb06083](https://github.com/KevinBonnoron/viyu/commit/fb06083ac6e0ed3f6c9934e6b3b3aa0c66f9a5e6))


### Bug Fixes

* **client:** align loading skeletons with the loaded layout ([6ad42c8](https://github.com/KevinBonnoron/viyu/commit/6ad42c81d83b4b3f42fb9c14a0614d311d69eb2d))
* **client:** align the Continue watching shelf with the page ([75662b6](https://github.com/KevinBonnoron/viyu/commit/75662b6f54e958ce8d64d44553decd24f8cd0e01))
* **deps:** update Go, x/net and plist for known vulnerabilities ([a8084a8](https://github.com/KevinBonnoron/viyu/commit/a8084a815d79f8cb66105a7f7931cf37f66f2c5b))


### Performance Improvements

* **jobs:** bound, back off and spread the background jobs ([0832898](https://github.com/KevinBonnoron/viyu/commit/08328984197e372182aac6c5b6c6701403e94692))
* **ocr:** reuse the initialised Tesseract clients ([6b647e4](https://github.com/KevinBonnoron/viyu/commit/6b647e4f49e444d3816a40ab57f265dd682de51e))

## [0.5.0](https://github.com/KevinBonnoron/viyu/compare/v0.4.0...v0.5.0) (2026-12-20)


### ⚠ BREAKING CHANGES

* **feed:** drop the collection filter from Feed

### Features

* **client:** filter history by collection ([eda8770](https://github.com/KevinBonnoron/viyu/commit/eda87700c12575fd49b757bdd4e8fc2f35194754)), closes [#64](https://github.com/KevinBonnoron/viyu/issues/64)
* **client:** keep the subscriptions filters in the URL ([#79](https://github.com/KevinBonnoron/viyu/issues/79)) ([df08187](https://github.com/KevinBonnoron/viyu/commit/df08187620ce4e11dd087cd935dc94f3572e832e))
* **feed:** drop the collection filter from Feed ([7347817](https://github.com/KevinBonnoron/viyu/commit/7347817b55c41ad550a3912c4532ddf093a5719d)), closes [#65](https://github.com/KevinBonnoron/viyu/issues/65)
* **player:** seek by sliding horizontally on the video ([77d210c](https://github.com/KevinBonnoron/viyu/commit/77d210cb6267c8ccd8f454d495b6cffcd8bfb043)), closes [#59](https://github.com/KevinBonnoron/viyu/issues/59)


### Bug Fixes

* **client:** search subscriptions by title only ([d04ea93](https://github.com/KevinBonnoron/viyu/commit/d04ea939ea954c9f78d05c5fea81cfcb65d0db5c))
* **client:** show buffering spinner on play button while resuming ([425d6fe](https://github.com/KevinBonnoron/viyu/commit/425d6fe7fd6e8f57ba69f523767deede0b4fadb0)), closes [#67](https://github.com/KevinBonnoron/viyu/issues/67)
* **client:** show the platform filter above Continue watching ([6f60627](https://github.com/KevinBonnoron/viyu/commit/6f606276d5f77bafabd505f2c3229bdf43f13b5d)), closes [#63](https://github.com/KevinBonnoron/viyu/issues/63)
* keep watched videos findable, search the history, restart finished videos ([#81](https://github.com/KevinBonnoron/viyu/issues/81)) ([0b9aad3](https://github.com/KevinBonnoron/viyu/commit/0b9aad3829717fb33892d526ffde4e7133fce7dd))
* **player:** black loading frame and fitting settings menu on phones ([#80](https://github.com/KevinBonnoron/viyu/issues/80)) ([59fdf84](https://github.com/KevinBonnoron/viyu/commit/59fdf84c78012ec2cd4714a05c75f59cf303d3a7))
* **player:** close the settings menu after choosing an option ([40ba020](https://github.com/KevinBonnoron/viyu/commit/40ba0208327141105c205c7c60d2e520af9df2c6)), closes [#77](https://github.com/KevinBonnoron/viyu/issues/77)
* **player:** hide touch controls after an interrupted timeline touch ([7ec67c4](https://github.com/KevinBonnoron/viyu/commit/7ec67c44ff6a0f6a46ce3de9bfe801d43330725b)), closes [#75](https://github.com/KevinBonnoron/viyu/issues/75)
* **player:** ignore the click of a tap that revealed the touch controls ([3d9115e](https://github.com/KevinBonnoron/viyu/commit/3d9115eca3e3a17465bf9d72da125f609663f89a)), closes [#73](https://github.com/KevinBonnoron/viyu/issues/73)
* **player:** keep a forced quality locked after stream errors ([68f5479](https://github.com/KevinBonnoron/viyu/commit/68f5479a7ac894ccada07592987b9f3e6cd4e97f)), closes [#68](https://github.com/KevinBonnoron/viyu/issues/68)
* **player:** keep double speed while the held finger moves ([1bd7f48](https://github.com/KevinBonnoron/viyu/commit/1bd7f48073bd5373b8e90524854e3b20d618b404)), closes [#58](https://github.com/KevinBonnoron/viyu/issues/58)

## [0.4.0](https://github.com/KevinBonnoron/viyu/compare/v0.3.0...v0.4.0) (2026-12-11)


### ⚠ BREAKING CHANGES

* **server:** series are read from the collection, timeline index, hourly analysis
* **server:** durations live on videos, not on the watch history
* **server:** replace profiles with accounts
* **server:** profiles as modes with collections
* shared channel catalogs and channel pages on live queries
* **server:** the companion extension can no longer pair or sync.

### Features

* **client:** account tab on mobile and a notifications page ([b200f77](https://github.com/KevinBonnoron/viyu/commit/b200f77647e55c231a1f9fbdcb141e4f8826f46d))
* **client:** accounts remembered on the device ([9749319](https://github.com/KevinBonnoron/viyu/commit/974931964ca3f9b7f4773cea7968a30bf21744f3))
* **client:** accounts replace profiles ([ac1e65c](https://github.com/KevinBonnoron/viyu/commit/ac1e65c7366f2bfb1e7022725ecf4d3b4798fe61))
* **client:** collections, filing and notification settings ([df7d66f](https://github.com/KevinBonnoron/viyu/commit/df7d66f679e9bc96a8ea3b4c944a11366af60ec0))
* **client:** fewer requests for the timeline, series, statuses and continue watching ([e911bc1](https://github.com/KevinBonnoron/viyu/commit/e911bc11e1a445ce58be1acc6405c6a363681954))
* **client:** preserve relevance order in the discovery feed ([e3814f9](https://github.com/KevinBonnoron/viyu/commit/e3814f93bdac938b38ede9e3d004a3361037dc8a))
* **feed:** discover public videos from grounded profile interests ([258199a](https://github.com/KevinBonnoron/viyu/commit/258199a2cd92c126db765cab32394bb29e7d6236))
* series without playlists, stored summaries, ordered playlist playback ([7fedf2a](https://github.com/KevinBonnoron/viyu/commit/7fedf2a159623b83181232c1c434092d6b4e6e1e))
* **series:** join names that differ by added words when the numbering continues ([733039f](https://github.com/KevinBonnoron/viyu/commit/733039f22c5b9e6d68120d2cdf411e17d015da0a))
* **server:** background subscription upkeep, cleaned video thumbnails ([ec40c7d](https://github.com/KevinBonnoron/viyu/commit/ec40c7df8635d2d9e3ea3cb8cdde342daf2db62b))
* **server:** durations live on videos, not on the watch history ([68fbc08](https://github.com/KevinBonnoron/viyu/commit/68fbc08d6b89d1eca32d9e8bd416a7369469983d))
* **server:** profiles as modes with collections ([f4659d5](https://github.com/KevinBonnoron/viyu/commit/f4659d527697c9d480de19028172083a4d838dc0))
* **server:** remove the YouTube companion ([6c8dd61](https://github.com/KevinBonnoron/viyu/commit/6c8dd6183ad76e67ec449e135e91283d57b65783))
* **server:** replace profiles with accounts ([3766a73](https://github.com/KevinBonnoron/viyu/commit/3766a7363b4bced891e9a16e47972a3c4a6fd344))
* **server:** series are read from the collection, timeline index, hourly analysis ([26817ed](https://github.com/KevinBonnoron/viyu/commit/26817edbb7ca4684b653311a767a9a5eec50d152))
* shared channel catalogs and channel pages on live queries ([dcb4d29](https://github.com/KevinBonnoron/viyu/commit/dcb4d2958e6d440211c4ed9b4b12d3a4b852e1df))


### Bug Fixes

* **catalog:** keep stale listings from reviving ended streams ([1267833](https://github.com/KevinBonnoron/viyu/commit/1267833957fe2954afde58930fd9937909e0b744))
* **catalog:** wake analysis after connected listings ([c114017](https://github.com/KevinBonnoron/viyu/commit/c114017d8e0a5894a6896fbd17d729cf518df783))
* **channel:** preserve searches and recover playlist queries ([fcad909](https://github.com/KevinBonnoron/viyu/commit/fcad9097bc64d9d326990b25d4dac573a0a64ce4))
* **client:** keep short-viewport search readable and repair audit failures ([2fa4219](https://github.com/KevinBonnoron/viyu/commit/2fa42199b2e18e9718ce016b7f557ab44f3abab7))
* **client:** read resume progress against the video's duration ([08fa673](https://github.com/KevinBonnoron/viyu/commit/08fa673efdc01dd076bfeb2f3a5a0646fb5f6f14))
* **client:** read resume progress against the video's duration ([216eb3d](https://github.com/KevinBonnoron/viyu/commit/216eb3d4697d46c915dacf38b07733b36ba4d761))
* **client:** reload the page when another tab changes the signed-in account ([7fc0c37](https://github.com/KevinBonnoron/viyu/commit/7fc0c37ebaafdb7b0fc2ca343990388639ad7752))
* **feed:** preserve API ranking for connected-source duplicates ([0dfb663](https://github.com/KevinBonnoron/viyu/commit/0dfb663ee76d6d8a7a18a68af430dae8b65af6ba))
* **feed:** select eligible cached candidates before discovery ([c1b8b79](https://github.com/KevinBonnoron/viyu/commit/c1b8b7917742805ab4efd49d1862e065cc03fcaa))
* **jobs:** prioritize channels refused by the previous upkeep pass ([cdfbaf4](https://github.com/KevinBonnoron/viyu/commit/cdfbaf4183c1de1e91ba9b1a86e867d90a5a2153))
* **media:** keep cached playlist ambiguity distinct from absence ([e18c068](https://github.com/KevinBonnoron/viyu/commit/e18c068ff184d13847f593bc353e7c51735b6a51))
* **media:** recover current tokens and expire missing live segments ([b4b8635](https://github.com/KevinBonnoron/viyu/commit/b4b86359366d817bedbe871136fb3c05181e899e))
* **playback:** keep seeks from renewing recovery retries ([cb94d04](https://github.com/KevinBonnoron/viyu/commit/cb94d04c788c44c57eca089fb48f86437edc31f1))
* **playback:** preserve mute and volume when replacing media ([f9b2ca8](https://github.com/KevinBonnoron/viyu/commit/f9b2ca8e54b8efdef3e750befb99c2341cac5e5a))
* **playback:** preserve pending VOD position across reloads ([67b36c3](https://github.com/KevinBonnoron/viyu/commit/67b36c32ea3ec817efdaf318432bdc1bbd08aec4))
* **playback:** recover streams after long pauses and server restarts ([05e1e67](https://github.com/KevinBonnoron/viyu/commit/05e1e67c2475d6397bec87c151a738f59e6f6537))
* **player:** preserve sound when autoplay is blocked ([65b0f90](https://github.com/KevinBonnoron/viyu/commit/65b0f9076f8421d2f48347757527c27370efe795))
* **search:** keep the quick search layout stable ([515cb87](https://github.com/KevinBonnoron/viyu/commit/515cb870989a2a42bb1841917715a15bdc15ffa6))
* **series:** address review of group labels and name joins ([16f365d](https://github.com/KevinBonnoron/viyu/commit/16f365d9d2dc26baa98fdfbaa49c8a3f7c886fdb))
* **series:** do not rediscover completed join OCR readings ([e4e147d](https://github.com/KevinBonnoron/viyu/commit/e4e147dc8bebb866e2ee92111306f0959c52ae12))
* **series:** feed cached OCR into production joining ([be42d12](https://github.com/KevinBonnoron/viyu/commit/be42d12389a866e26973dfa2b8240257504d3e1f))
* **series:** keep the whole parenthesised group as the series name ([01c5ff7](https://github.com/KevinBonnoron/viyu/commit/01c5ff7da7be762ed73e3f3bab15a5d0d4c1e368))
* **series:** preserve joined openers through OCR and storage ([75853bb](https://github.com/KevinBonnoron/viyu/commit/75853bb13d56b2814ad46a9b8e2427a87a043777))
* **server:** account migration and import edge cases ([5c03c33](https://github.com/KevinBonnoron/viyu/commit/5c03c33e984a8728bea182213b14d7c0b2a0a5c7))

## [0.3.0](https://github.com/KevinBonnoron/viyu/compare/v0.2.0...v0.3.0) (2026-11-24)


### Features

* **catalog:** share chronological sorting across videos and series ([ea0c589](https://github.com/KevinBonnoron/viyu/commit/ea0c589f7d9a88c85d47bda7cdc9d2c7087494f5))
* **channel:** extract and display provider metadata ([483bd5d](https://github.com/KevinBonnoron/viyu/commit/483bd5d2bbf52f98d0d7e059cc34f215ad9846cf))
* **channel:** paginate catalogs and preserve tab content ([e0970f8](https://github.com/KevinBonnoron/viyu/commit/e0970f8fb2e793926680880f51012ad33bf07805))
* **player:** confirm sponsor skips during loading ([b5c0871](https://github.com/KevinBonnoron/viyu/commit/b5c0871bd8544780eda732daf8cd565c16cead83))
* **player:** play at double speed while holding ([d3f7471](https://github.com/KevinBonnoron/viyu/commit/d3f7471ab13144f741397c5ba75a87105ffe4aaf))
* **player:** show video title with fullscreen controls ([3ffae27](https://github.com/KevinBonnoron/viyu/commit/3ffae274bcd0ff1262b98ff41975eed9719da65d))
* **recommendations:** prioritize series continuation and publication context ([4a4e445](https://github.com/KevinBonnoron/viyu/commit/4a4e4458ce1e6a43190eb3fb0ddb64ca5c08b2e1))


### Bug Fixes

* **brand:** center and refine the play mark ([d0d78e4](https://github.com/KevinBonnoron/viyu/commit/d0d78e4df885b49a38ce5d7ca2f6bffd52d44cd8))
* **catalog:** reconcile pagination as indexed metadata changes ([b3b6053](https://github.com/KevinBonnoron/viyu/commit/b3b6053192380a01e35cfae66cd778a940853976))
* **channel:** keep mobile headers readable ([2301638](https://github.com/KevinBonnoron/viyu/commit/2301638fa810f10e83462edb6e76f29bfd76d03b))
* **channel:** match loading skeletons to the channel profile ([8de5e41](https://github.com/KevinBonnoron/viyu/commit/8de5e418dee2156580eb75b47355d2fc748dc52d))
* **channel:** retain loading state and filtered-page pagination ([7a4dd80](https://github.com/KevinBonnoron/viyu/commit/7a4dd807c0143549d541e17330c62d8769b37425))
* **media:** preserve resource identity across HLS recovery ([aaccd41](https://github.com/KevinBonnoron/viyu/commit/aaccd419cb83774c22f5a592a3e4786578a6b6fc))
* **media:** recover signed streams and retain long-playback resources ([833db39](https://github.com/KevinBonnoron/viyu/commit/833db39479cf5d8dddb11fd249e27fdc5123e0e2))
* **media:** renew refused intermediate playlists safely ([85867f8](https://github.com/KevinBonnoron/viyu/commit/85867f86634a47ff8cec821d3a5ec67949c470a6))
* **player:** adapt side panels to touch screens and available height ([6f5fb0a](https://github.com/KevinBonnoron/viyu/commit/6f5fb0a137bf790f400d590fd5f356bbff21c037))
* **player:** align channel metadata and actions in narrow layouts ([48c32c0](https://github.com/KevinBonnoron/viyu/commit/48c32c03435068b146f869e8692798cd009ac565))
* **player:** apply quality selections and display the active rendition ([438efc1](https://github.com/KevinBonnoron/viyu/commit/438efc1a05d220b1e86aeeafadbf5d8df67e97a6))
* **player:** keep panel placement stable while scrolling ([4ab78a8](https://github.com/KevinBonnoron/viyu/commit/4ab78a81def4638359fe59fad441248ead95054a))
* **player:** lower the side-panel width breakpoint ([fc41831](https://github.com/KevinBonnoron/viyu/commit/fc4183171ccab0528eed7941168dbf6a3405a11d))
* **player:** seek on double clicks and touch taps ([edc1e14](https://github.com/KevinBonnoron/viyu/commit/edc1e14f359c1463c9ae73ac480f3d524130a945))
* **player:** unify share and reaction button sizes ([81871af](https://github.com/KevinBonnoron/viyu/commit/81871af69e2bb7515c6ac82e038d7b04a09a3f1e))
* **recommendations:** exclude ineligible videos before candidate limits ([9d1a077](https://github.com/KevinBonnoron/viyu/commit/9d1a077ac111d684910456f081fd89aca7da355c))
* **search:** show publication dates in quick results ([9647b7d](https://github.com/KevinBonnoron/viyu/commit/9647b7d809793e38412199c149b2ea2fc8e17e51))
* **ui:** show one skeleton row while loading additional videos ([598dd29](https://github.com/KevinBonnoron/viyu/commit/598dd293b853d9aebe09afb7a34f8c23b34e12ac))

## [0.2.0](https://github.com/KevinBonnoron/viyu/compare/v0.1.0...v0.2.0) (2026-11-22)


### Features

* offer the unfinished videos first in the feed and subscriptions ([9ecad17](https://github.com/KevinBonnoron/viyu/commit/9ecad171fb99829e8aefefa84fcaf0c7c82ed089))
* release the server and desktop for Linux, macOS and Windows ([9c762d2](https://github.com/KevinBonnoron/viyu/commit/9c762d2b9b040ed2d9f64f1a2ae709cb6ed1fedc))


### Bug Fixes

* align the sidebar collapse toggle with the other footer buttons ([cb8daa2](https://github.com/KevinBonnoron/viyu/commit/cb8daa264144226d36b88e1266ea2e3b176ce6a4))
* **comments:** fetch YouTube and PeerTube replies ([4dcf480](https://github.com/KevinBonnoron/viyu/commit/4dcf48092e69c7266fdf9c9bffd974c1f25f71a0))
* **comments:** refine expandable messages and reply threads ([9a4caf1](https://github.com/KevinBonnoron/viyu/commit/9a4caf1f3850f415f6e212ca11aaf4f902317e87))
* handle video grid failures and reset ended seek gestures ([7c56569](https://github.com/KevinBonnoron/viyu/commit/7c565691c2949f7cfc527ce85fa56773caeaa120))
* keep playback awake and preserve pasted-link navigation ([cb984b3](https://github.com/KevinBonnoron/viyu/commit/cb984b334be5c903d06676c61d29ff81b616b2f9))
* prevent subscription flicker and tab reloads ([f802171](https://github.com/KevinBonnoron/viyu/commit/f8021712a6718ee06c5465d88108e9f23a7f9bc5))
* **search:** align tab labels and keyboard shortcuts ([1c539c3](https://github.com/KevinBonnoron/viyu/commit/1c539c39baf08fe6017cb2462eef065b05d2d1b6))

## [0.1.0](https://github.com/KevinBonnoron/viyu/compare/v0.0.1...v0.1.0) (2026-11-15)


### Features

* initial commit ([b01d591](https://github.com/KevinBonnoron/viyu/commit/b01d591de14a38c05d2455f0e132c3eb4baa94fd))
