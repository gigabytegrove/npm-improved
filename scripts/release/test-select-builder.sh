#!/usr/bin/env bash
set -Eeuo pipefail
source "$(dirname "$0")/select-builder.sh"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
export work
# Fake Buildx to exercise inspection and selection without any daemon.
docker() {
  [[ "$1" == buildx ]] || return 99
  case "$2" in
    inspect)
      local n=$3 d
      if [[ -f "$work/$n" ]]; then
        d=$(cat "$work/$n")
        printf 'Name: %s\nDriver:\t%s\n' "$n" "$d"
        if [[ "$d" == docker-container ]]; then for ((i=0;i<12000;i++)); do printf 'Additional metadata line %s\n' "$i"; done; fi
      else printf 'not found\n' >&2; return 1; fi ;;
    create)
      [[ "$3" == --name && "$5" == --driver && "$6" == docker-container ]] || return 99
      [[ ! -e "$work/$4" ]] || return 1
      if [[ -f "$work/fail-create" ]]; then return 1; fi
      printf 'docker-container\n' > "$work/$4"
      printf '%s\n' "$4" ;;
    *) return 99 ;;
  esac
}
reset(){ rm -f "$work/npm-improved-release" "$work/npm-improved-analytics-release" "$work/fail-create"; }
expect(){ local got; got=$(select_npmi_builder "$work"); [[ "$got" == "$1" ]]; printf 'PASS: %s\n' "$2"; }
printf 'docker-container\n' > "$work/npm-improved-release"; expect npm-improved-release 'reuse valid builder with large inspect output'
reset; expect npm-improved-release 'create missing builder'
reset; printf 'docker\n' > "$work/npm-improved-release"; expect npm-improved-analytics-release 'fallback without modifying existing builder'; [[ $(cat "$work/npm-improved-release") == docker ]]
reset; printf 'remote\n' > "$work/npm-improved-release"; printf 'docker-container\n' > "$work/npm-improved-analytics-release"; expect npm-improved-analytics-release 'reuse existing fallback'
reset; printf 'docker\n' > "$work/npm-improved-release"; printf 'remote\n' > "$work/npm-improved-analytics-release"; if select_npmi_builder "$work"; then exit 1; fi; echo 'PASS: incompatible builders rejected without modification'
reset; touch "$work/fail-create"; if select_npmi_builder "$work"; then exit 1; fi; echo 'PASS: failed creation reports error and stops'
