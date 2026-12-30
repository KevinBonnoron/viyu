#!/usr/bin/env bash
set -euo pipefail
source scripts/release.sh

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
(
  cd "$dir"
  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY
  git init -q
  base=$(git write-tree)
  blob=$(git hash-object -w --stdin <<< 'update')
  for path in README.md apps/client/README.md apps/website/bun.lock .github/workflows/ci.yml VERSION CHANGELOG.md .release-please-manifest.json; do
    git update-index --add --cacheinfo "100644,$blob,$path"
  done
  metadata=$(git write-tree)
  skipped=$(release_changes "$base" "$metadata")
  [[ -z $skipped ]]

  for path in apps/client/bun.lock apps/client/package.json apps/server/go.mod apps/desktop/go.sum apps/android/app/build.gradle \
    docker/Dockerfile .dockerignore go.work go.work.sum flake.lock flake.nix tsconfig.json .github/workflows/release.yml scripts/release.sh \
    apps/client/src/player.ts apps/server/main.go; do
    git read-tree "$metadata"
    git update-index --add --cacheinfo "100644,$blob,$path"
    changed=$(git write-tree)
    [[ $(release_changes "$base" "$changed") == "$path" ]]
    [[ $(release_changes "$changed" "$metadata") == "$path" ]]
  done

  export GIT_AUTHOR_NAME=CI GIT_AUTHOR_EMAIL=ci@example.org
  export GIT_COMMITTER_NAME=$GIT_AUTHOR_NAME GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL
  export GITHUB_REPOSITORY=example/project
  revision() {
    local object
    object=$(git hash-object -w --stdin <<< "$2")
    git update-index --add --cacheinfo "100644,$object,$1"
    git commit-tree "$(git write-tree)" -m "$1" "${@:3}"
  }

  git read-tree "$base"
  initial=$(revision VERSION 0.7.0)
  deps=$(revision apps/client/bun.lock updated -p "$initial")
  pr=88
  pending='head'
  proposed=0.8.0
  release_merge=''
  conclusion=success
  public=true
  gh() {
    case "$*" in
      "api repos/example/project/commits/$deps/pulls "*) echo "$pr" ;;
      "pr list --base main --head release-please--branches--main "*) echo "$pending" ;;
      "api -H Accept: application/vnd.github.raw+json repos/example/project/contents/VERSION?ref=head") echo "$proposed" ;;
      "pr list --base main --state merged "*) echo "$release_merge" ;;
      "api repos/example/project/actions/workflows/release.yml/runs?branch=v0.8.0-rc.1&head_sha=$deps&per_page=1 "*) echo "$conclusion" ;;
      "release view v0.8.0-rc.1 "*) echo "$public" ;;
      *) return 1 ;;
    esac
  }

  [[ $(candidate_for_push "$initial" "$deps") == v0.8.0-rc.1 ]]
  skipped=$(pr='' candidate_for_push "$initial" "$deps")
  [[ -z $skipped ]]
  skipped=$(pending='' candidate_for_push "$initial" "$deps")
  [[ -z $skipped ]]
  skipped=$(proposed=0.7.0 candidate_for_push "$initial" "$deps")
  [[ -z $skipped ]]
  if pending=unavailable candidate_for_push "$initial" "$deps"; then exit 1; fi
  git tag v0.8.0-rc.1 "$deps"
  [[ $(pending=unavailable candidate_for_push "$initial" "$deps") == v0.8.0-rc.1 ]]

  version_commit=$(revision VERSION 0.8.0 -p "$deps")
  release=$(revision .release-please-manifest.json '{".":"0.8.0"}' -p "$version_commit")
  docs=$(revision README.md help -p "$release")
  skipped=$(candidate_for_push "$deps" "$release")
  [[ -z $skipped ]]
  skipped=$(validated_release "$docs")
  [[ -z $skipped ]]
  release_merge=$release
  for push in "$release" "$docs"; do
    if conclusion=null validated_release "$push" 2>/dev/null; then exit 1; fi
    if conclusion=failure validated_release "$push" 2>/dev/null; then exit 1; fi
    if public=false validated_release "$push" 2>/dev/null; then exit 1; fi
    [[ $(validated_release "$push") == "$release" ]]
  done
  changed=$(revision apps/client/bun.lock different -p "$docs")
  [[ $(validated_release "$changed") == "$release" ]]
  if release_merge=$changed validated_release "$changed" 2>/dev/null; then exit 1; fi
  if release_merge="$release"$'\n'"$changed" validated_release "$changed" 2>/dev/null; then exit 1; fi
  if validated_release "$deps" 2>/dev/null; then exit 1; fi
  git read-tree "$release"
  wrong=$(revision VERSION 0.9.0 -p "$release")
  if validate_candidate "$wrong" 2>/dev/null; then exit 1; fi
  missing=$(revision .release-please-manifest.json '{".":"0.9.0"}' -p "$wrong")
  if validate_candidate "$missing" 2>/dev/null; then exit 1; fi
  git read-tree "$release"
  unrelated=$(revision VERSION 0.8.0 -p "$initial")
  if validate_candidate "$unrelated" 2>/dev/null; then exit 1; fi
  git tag v0.8.0-rc.2 "$deps"
  if validated_release "$release" 2>/dev/null; then exit 1; fi
  if validated_release "$docs" 2>/dev/null; then exit 1; fi
)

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
