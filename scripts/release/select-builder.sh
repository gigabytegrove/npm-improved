#!/usr/bin/env bash
# Select only an isolated Buildx builder. Never remove or modify existing builders.
select_npmi_builder() {
  local work="$1" name info driver
  for name in npm-improved-release npm-improved-analytics-release; do
    if info=$(docker buildx inspect "$name" 2>&1); then
      driver=$(awk '$1 == "Driver:" {print $2}' <<< "$info")
      if [[ "$driver" == docker-container ]]; then
        printf 'Using existing isolated builder: %s\n' "$name" >&2
        printf '%s\n' "$name"
        return 0
      fi
      printf 'Skipping builder %s: driver=%s\n' "$name" "${driver:-unknown}" >&2
      continue
    fi
    printf 'Builder inspection for %s: %s\n' "$name" "$info" >&2
    printf '[worker.oci]\n  max-parallelism = 2\n' > "$work/buildkitd.toml" || return 1
    if ! docker buildx create --name "$name" --driver docker-container \
      --driver-opt memory=4g --driver-opt cpu-quota=200000 \
      --buildkitd-config "$work/buildkitd.toml" >&2; then
      printf 'Unable to create isolated builder %s; trying the next name.\n' "$name" >&2
      continue
    fi
    if ! info=$(docker buildx inspect "$name" 2>&1); then
      printf 'Cannot inspect newly created builder %s: %s\n' "$name" "$info" >&2
      return 1
    fi
    driver=$(awk '$1 == "Driver:" {print $2}' <<< "$info")
    if [[ "$driver" != docker-container ]]; then
      printf 'Unexpected driver for newly created builder %s: %s\n' "$name" "${driver:-unknown}" >&2
      return 1
    fi
    printf '%s\n' "$name"
    return 0
  done
  printf 'No compatible isolated NPMi builder available; existing builders untouched.\n' >&2
  return 1
}
