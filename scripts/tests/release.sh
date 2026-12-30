#!/usr/bin/env bash
set -euo pipefail
source scripts/release.sh

for subject in 'fix(series): group games' 'feat: add OIDC' 'perf(api): cache' 'refactor!: remove profiles'; do
  releasable "$subject" || exit 1
done
for subject in 'chore(main): release 0.8.0' 'docs: explain feat: login' 'ci: build' 'build(deps): update' 'test: cover login'; do
  if releasable "$subject"; then exit 1; fi
done
releasable $'fix: login\ntest: cover login'

existing=$'v0.7.0\nv0.7.1-rc.1\nv0.8.0-rc.10\nv0.8.0-rc.2'
[[ $(next_candidate 0.7.1 '') == v0.7.1-rc.1 ]]
[[ $(next_candidate 0.7.1 "$existing") == v0.7.1-rc.2 ]]
[[ $(next_candidate 0.8.0 "$existing") == v0.8.0-rc.11 ]]
[[ $(next_candidate 0.8.1 "$existing") == v0.8.1-rc.1 ]]
[[ $(next_candidate 0.8.0 'v0.7.1-rc.1') == v0.8.0-rc.1 ]]
[[ $(latest_candidate "$existing") == v0.8.0-rc.10 ]]

[[ $(release_channel v0.7.0 0.7.0) == stable ]]
[[ $(release_channel v0.8.0-rc.1 0.7.0) == rc ]]
for tag in v0.8.0 v0.7.0-rc.1 v0.6.1-rc.2 v0.8.0-rc.0 v0.8.0-rc.01 v0.8.0-rc.1000 v0.8.0-beta.2; do
  if release_channel "$tag" 0.7.0; then exit 1; fi
done

[[ $(image_tags 0.8.0-rc.2 true) == '0.8.0-rc.2 rc' ]]
[[ $(image_tags 0.8.0-rc.1 false) == '0.8.0-rc.1' ]]
[[ $(image_tags 0.8.0 true) == '0.8.0 0.8 latest' ]]
[[ $(image_tags 1.2.3 false) == '1.2.3 1.2 1' ]]
[[ $(image_tags 1.2.3 true) == '1.2.3 1.2 1 latest' ]]
