#!/usr/bin/env bash

release_changes() {
  git diff --name-only --no-renames "$1" "$2" -- apps/{server,client,desktop,android} docker .dockerignore \
    go.work go.work.sum tsconfig.json flake.nix flake.lock .github/workflows/release.yml scripts/release.sh ':!*.md'
}

latest_candidate() {
  sed -nE '/^v[0-9]+\.[0-9]+\.[0-9]+-rc\.[1-9][0-9]{0,2}$/p' <<< "$1" | sort -V | tail -1
}

next_candidate() {
  local prefix="v$1-rc." previous
  [[ $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 1
  previous=$(latest_candidate "$(awk -v prefix="$prefix" 'index($0, prefix) == 1' <<< "$2")")
  local number=${previous##*.}
  echo "$prefix$((${number:-0} + 1))"
}

release_channel() {
  if [[ $1 == "v$2" && $2 =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo stable
  elif [[ $1 =~ ^v([0-9]+\.[0-9]+\.[0-9]+)-rc\.[1-9][0-9]{0,2}$ ]]; then
    local target=${BASH_REMATCH[1]}
    [[ $target != "$2" && $(printf '%s\n' "$target" "$2" | sort -V | head -1) == "$2" ]] || return 1
    echo rc
  else
    return 1
  fi
}

candidate_for_push() {
  local before=$1 sha=$2 changes merged tags tag base head version
  changes=$(release_changes "$before" "$sha") || return 1
  [[ -n $changes ]] || return 0
  merged=$(gh api "repos/$GITHUB_REPOSITORY/commits/$sha/pulls" --jq '.[] | select(.base.ref == "main" and .merged_at) | .number') || return 1
  [[ -n $merged ]] || return 0

  base=$(git show "$sha:VERSION") || return 1
  tags=$(git tag --points-at "$sha") || return 1
  tag=$(latest_candidate "$tags") || return 1
  if [[ -z $tag ]]; then
    head=$(gh pr list --base main --head release-please--branches--main --label 'autorelease: pending' \
      --json headRefOid,isCrossRepository --jq '.[] | select(.isCrossRepository == false) | .headRefOid') || return 1
    [[ -n $head ]] || return 0
    version=$(gh api -H 'Accept: application/vnd.github.raw+json' "repos/$GITHUB_REPOSITORY/contents/VERSION?ref=$head") || return 1
    [[ $version != "$base" ]] || return 0
    tags=$(git tag -l 'v*-rc.*') || return 1
    tag=$(next_candidate "$version" "$tags") || return 1
  fi
  release_channel "$tag" "$base" >/dev/null || return 1
  echo "$tag"
}

validate_candidate() {
  local sha=$1 version manifest tags tag candidate changes run published
  version=$(git show "$sha:VERSION") || return 1
  manifest=$(git show "$sha:.release-please-manifest.json" | jq -er '."."') || return 1
  if [[ $version != "$manifest" || ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "Invalid VERSION ($version) or release manifest ($manifest)." >&2
    return 1
  fi
  tags=$(git tag -l "v$version-rc.*") || return 1
  tag=$(latest_candidate "$tags") || return 1
  if [[ -z $tag ]]; then
    echo "No release candidate for $version." >&2
    return 1
  fi
  candidate=$(git rev-parse "refs/tags/$tag^{commit}") || return 1
  changes=$(release_changes "$candidate" "$sha") || return 1
  if [[ -n $changes ]] || ! git merge-base --is-ancestor "$candidate" "$sha"; then
    echo "$tag does not match the release commit $sha." >&2
    return 1
  fi
  run=$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/release.yml/runs?branch=$tag&head_sha=$candidate&per_page=1" \
    --jq '.workflow_runs[0].conclusion') || return 1
  if [[ $run != success ]]; then
    echo "The Release workflow for $tag has not succeeded. Retry after publication." >&2
    return 1
  fi
  published=$(gh release view "$tag" --json isDraft,isPrerelease --jq '.isPrerelease and (.isDraft | not)') || return 1
  [[ $published == true ]] || { echo "$tag is not a published pre-release." >&2; return 1; }
}

validated_release() {
  local merged
  merged=$(gh pr list --base main --state merged --label 'autorelease: pending' --limit 2 \
    --json mergeCommit --jq '.[].mergeCommit.oid') || return 1
  [[ -n $merged ]] || return 0
  if [[ $merged == *$'\n'* ]] || ! git merge-base --is-ancestor "$merged" "$1"; then
    echo "Expected a single pending release merged into $1." >&2
    return 1
  fi
  validate_candidate "$merged" || return 1
  echo "$merged"
}

image_tags() {
  local tags=$1
  if [[ $1 == *-rc.* ]]; then
    if [[ $2 == true ]]; then tags+=" rc"; fi
  else
    tags+=" ${1%.*}"
    if [[ ${1%%.*} != 0 ]]; then tags+=" ${1%%.*}"; fi
    if [[ $2 == true ]]; then tags+=" latest"; fi
  fi
  echo "$tags"
}
