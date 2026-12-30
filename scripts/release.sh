#!/usr/bin/env bash

releasable() {
  grep -Eq '^((feat|fix|perf|revert)(\([^)]+\))?|[a-z]+(\([^)]+\))?!): ' <<< "$1"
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
