#!/bin/sh
set -eu

ACTION="${1:-}"
REINSTALL="${NPM_UPDATE_REINSTALL:-0}"
DISPLAY_ACTION="$ACTION"
[ "$REINSTALL" = "1" ] && DISPLAY_ACTION="reinstall"
TARGET_IMAGE="${2:-}"
MODE="${3:-sqlite}"
SOURCE_VERSION="${4:-unknown}"
TARGET_VERSION="${5:-unknown}"
INITIATED_BY="${NPM_UPDATE_INITIATED_BY:-}"

ROOT="${NPM_UPDATE_PROJECT_DIR:-$(pwd)}"
STATUS_FILE="${NPM_UPDATE_STATUS_FILE:-$ROOT/data/update-status.json}"
ENV_FILE="$ROOT/.env"
PREVIOUS_ENV="$ROOT/.env.npm-update-previous"
ROLLBACK_SOURCE_ENV="$ROOT/.env.npm-update-rollback-source"
FIREWALL_OVERLAY="$(dirname "$0")/compose.firewall.yaml"
FIREWALL_IMAGE_PREFIX="ghcr.io/gigabytegrove/npm-improved-firewall:"
DISPATCH="$(dirname "$0")/host-update-dispatch.py"
TRANSITION=0
OLD_FIREWALL=""
OLD_FW_RUNNING=0
OLD_HOST=0
DB_CHANGED=0

is_integrated_release() {
  python3 - "$1" <<'PY'
import re, sys
match = re.fullmatch(r"v?(\d+)\.(\d+)\.(\d+)(?:-(?:alpha|beta|rc)\.\d+)?", sys.argv[1])
sys.exit(0 if match and tuple(map(int, match.groups())) >= (1, 8, 2) else 1)
PY
}

is_host_compose() {
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" config --format json 2>/dev/null | python3 -c 'import json,sys; sys.exit(0 if json.load(sys.stdin)["services"]["app"].get("network_mode") == "host" else 1)' 2>/dev/null
}

read_transition() {
  old_ifs="$IFS"; IFS="|"
  read -r OLD_FIREWALL OLD_FW_RUNNING OLD_HOST DB_CHANGED <<EOF
$1
EOF
  IFS="$old_ifs"
}

verify_integrated_image() {
  kind="$(docker image inspect --format '{{index .Config.Labels "io.gigabytegrove.npmi.deployment"}}' "$1")" || return 1
  case "$kind" in single-container-host|self-contained-host) ;; *) return 1;; esac
  layers="$(docker image inspect --format '{{len .RootFS.Layers}}' "$1")" || return 1
  [ "$layers" -gt 0 ] && [ "$layers" -le 100 ]
}

is_prerelease() {
  printf '%s\n' "$1" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+-(alpha|beta|rc)\.[0-9]+$'
}

is_official_image() {
  printf '%s\n' "$1" | grep -Eq '^ghcr\.io/gigabytegrove/npm-improved:v[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)\.[0-9]+)?$'
}

has_firewall_service() {
  compose config --services 2>/dev/null | grep -Fxq firewall
}

case "$MODE" in
	sqlite) COMPOSE_FILE="$ROOT/compose.yaml" ;;
	mysql) COMPOSE_FILE="$ROOT/compose.mysql.yaml" ;;
	postgres) COMPOSE_FILE="$ROOT/compose.postgres.yaml" ;;
	*)
		echo "Unsupported deployment mode: $MODE" >&2
		exit 2
		;;
esac

STATUS_OWNER="$(stat -c '%u:%g' "$STATUS_FILE" 2>/dev/null || true)"

json_escape() {
	printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g; :a; N; $!ba; s/\n/\\n/g'
}

write_status() {
	state="$1"
	message="$2"
	error_text="${3:-}"
	previous_image="${4:-${PREVIOUS_IMAGE:-}}"
	previous_version="${5:-${PREVIOUS_VERSION:-$SOURCE_VERSION}}"
	target_image="${6:-$TARGET_IMAGE}"
	target_version="${7:-$TARGET_VERSION}"
	target_digest="${8:-${TARGET_DIGEST:-}}"
	completed="${9:-}"

	mkdir -p "$(dirname "$STATUS_FILE")"
	tmp="$STATUS_FILE.tmp"
	cat >"$tmp" <<EOF
{
  "state": "$(json_escape "$state")",
  "action": "$(json_escape "$DISPLAY_ACTION")",
  "message": "$(json_escape "$message")",
  "started_at": "$(json_escape "${STARTED_AT:-$(date -u '+%Y-%m-%dT%H:%M:%SZ')}")",
  "completed_at": "$(json_escape "$completed")",
  "source_version": "$(json_escape "$SOURCE_VERSION")",
  "target_version": "$(json_escape "$target_version")",
  "previous_version": "$(json_escape "$previous_version")",
  "previous_image": "$(json_escape "$previous_image")",
  "target_image": "$(json_escape "$target_image")",
  "target_digest": "$(json_escape "$target_digest")",
  "error": "$(json_escape "$error_text")",
  "initiated_by": "$(json_escape "$INITIATED_BY")"
}
EOF
	chmod 600 "$tmp" 2>/dev/null || true
	mv "$tmp" "$STATUS_FILE"
	if [ -n "$STATUS_OWNER" ]; then
		chown "$STATUS_OWNER" "$STATUS_FILE" 2>/dev/null || true
	fi
}

get_env() {
	key="$1"
	awk -F= -v k="$key" '
		$1 == k {
			sub(/^[^=]*=/, "")
			gsub(/^["'"'"']|["'"'"']$/, "")
			print
			found=1
		}
		END { if (!found) exit 0 }
	' "$ENV_FILE" 2>/dev/null | tail -n 1
}

set_env() {
	key="$1"
	value="$2"
	file="${3:-$ENV_FILE}"
	if grep -q "^$key=" "$file"; then
		sed -i "s|^$key=.*|$key=$value|" "$file"
	else
		printf '%s=%s\n' "$key" "$value" >>"$file"
	fi
}

compose() {
  if is_host_compose; then
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@"
  elif grep -Eq '^  firewall:' "$COMPOSE_FILE"; then
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@"
  elif [ -r "$FIREWALL_OVERLAY" ]; then
    docker compose -f "$COMPOSE_FILE" -f "$FIREWALL_OVERLAY" --env-file "$ENV_FILE" "$@"
  else
    docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@"
  fi
}

# An image change must never silently attach an empty or different data volume.
# A switched Compose project path can otherwise reset NPMX to a new Primary.
PERSISTENCE_ERROR=""
assert_preserved_mounts() {
  app_cid="$1"
  [ -n "$app_cid" ] || { PERSISTENCE_ERROR="Existing NPMi application container was not found."; return 1; }
  mounted_data="$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}}{{end}}{{end}}' "$app_cid" 2>/dev/null || true)"
  mounted_certs="$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/etc/letsencrypt"}}{{.Source}}{{end}}{{end}}' "$app_cid" 2>/dev/null || true)"
  expected_data="$(readlink -f "$ROOT/data" 2>/dev/null || true)"
  expected_certs="$(readlink -f "$ROOT/letsencrypt" 2>/dev/null || true)"
  if [ -z "$mounted_data" ] || [ -z "$expected_data" ] || [ "$mounted_data" != "$expected_data" ]; then
    PERSISTENCE_ERROR="Refusing update: current /data mount differs from the deployment data directory. Existing: ${mounted_data:-missing}; proposed: ${expected_data:-missing}. Preserve the original Compose project and volume before updating."
    return 1
  fi
  if [ -z "$mounted_certs" ] || [ -z "$expected_certs" ] || [ "$mounted_certs" != "$expected_certs" ]; then
    PERSISTENCE_ERROR="Refusing update: current /etc/letsencrypt mount differs from the deployment certificate directory. Existing: ${mounted_certs:-missing}; proposed: ${expected_certs:-missing}."
    return 1
  fi
  return 0
}

detect_release_arch() {
	case "$(uname -m 2>/dev/null || true)" in
		x86_64|amd64) printf '%s' "amd64" ;;
		aarch64|arm64) printf '%s' "arm64" ;;
		*) return 1 ;;
	esac
}

load_release_bundle() {
	version="$1"
	image="$2"
	arch="$(detect_release_arch || true)"
	if [ -z "$arch" ]; then
		RELEASE_BUNDLE_ERROR="Unsupported host architecture: $(uname -m 2>/dev/null || printf unknown)"
		return 1
	fi

	asset="npm-improved-${version}-linux-${arch}.tar.gz"
	sums="npm-improved-${version}-SHA256SUMS.txt"
	base_url="https://github.com/gigabytegrove/npm-improved/releases/download/${version}"
	stage_dir="$ROOT/data/update-stage"
	bundle="$stage_dir/$asset"
	sum_file="$stage_dir/$sums"
	download_log="$stage_dir/download.log"

	# The staging directory is on an application-writable volume; never
	# follow a pre-existing symlink or reuse untrusted staged contents.
	if [ -L "$stage_dir" ]; then
		RELEASE_BUNDLE_ERROR="Release staging path is a symbolic link."
		return 1
	fi
	if [ -e "$stage_dir" ] && [ ! -d "$stage_dir" ]; then
		RELEASE_BUNDLE_ERROR="Release staging path is not a directory."
		return 1
	fi
	rm -rf "$stage_dir"
	mkdir -m 700 -p "$stage_dir"

	if ! command -v wget >/dev/null 2>&1; then
		RELEASE_BUNDLE_ERROR="The temporary updater does not include wget, so the GitHub Release fallback cannot be used."
		return 1
	fi

	if ! wget -q -O "$sum_file" "$base_url/$sums" 2>"$download_log"; then
		RELEASE_BUNDLE_ERROR="Could not download the release checksum file from GitHub. $(tail -n 5 "$download_log" 2>/dev/null || true)"
		return 1
	fi

	if ! wget -q -O "$bundle" "$base_url/$asset" 2>"$download_log"; then
		RELEASE_BUNDLE_ERROR="Could not download the ${arch} release image bundle from GitHub. $(tail -n 5 "$download_log" 2>/dev/null || true)"
		return 1
	fi

	expected_line="$(grep "  $asset\$" "$sum_file" 2>/dev/null || true)"
	if [ -z "$expected_line" ]; then
		RELEASE_BUNDLE_ERROR="The GitHub Release checksum file does not contain $asset."
		return 1
	fi

	if ! (cd "$stage_dir" && printf '%s\n' "$expected_line" | sha256sum -c - >/dev/null 2>&1); then
		RELEASE_BUNDLE_ERROR="The downloaded GitHub Release image bundle failed SHA-256 verification."
		return 1
	fi

	if ! gzip -t "$bundle" 2>"$download_log"; then
		RELEASE_BUNDLE_ERROR="Downloaded image archive has an invalid gzip stream."
		return 1
	fi

	if ! gzip -dc "$bundle" | docker load >/dev/null 2>"$download_log"; then
		RELEASE_BUNDLE_ERROR="Docker could not load the verified GitHub Release image bundle. $(tail -n 10 "$download_log" 2>/dev/null || true)"
		return 1
	fi

	rm -rf "$stage_dir"

	if ! docker image inspect "$image" >/dev/null 2>&1; then
		RELEASE_BUNDLE_ERROR="The GitHub Release bundle loaded successfully but did not provide the expected image tag $image."
		return 1
	fi

  if is_prerelease "$version" && ! is_integrated_release "$version" && ! docker image inspect "${FIREWALL_IMAGE_PREFIX}${version}" >/dev/null 2>&1; then
    RELEASE_BUNDLE_ERROR="The prerelease archive does not contain its matching firewall image."
    return 1
  fi

	return 0
}

wait_healthy() {
	attempt=0
	while [ "$attempt" -lt 75 ]; do
		CID="$(compose ps -q app 2>/dev/null || true)"
		if [ -n "$CID" ]; then
			STATE="$(docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' "$CID" 2>/dev/null || true)"
			case "$STATE" in
				*" healthy")
					printf '%s' "$CID"
					return 0
					;;
				exited*|dead*)
					return 1
					;;
			esac
		fi
		attempt=$((attempt + 1))
		sleep 2
	done
	return 1
}

restore_previous() {
    failed_cid="$(compose ps -aq app 2>/dev/null || true)"
    if [ -n "$failed_cid" ]; then
      evidence="$(dirname "$DISPATCH")/last-failed-target.log"
      (umask 077; docker inspect --format '{{json .State}}' "$failed_cid"; docker logs --timestamps --tail 300 "$failed_cid") > "$evidence" 2>&1 || true
    fi
	if [ ! -f "$PREVIOUS_ENV" ]; then
		return 1
	fi

	cp "$PREVIOUS_ENV" "$ENV_FILE"
  if [ "$TRANSITION" -eq 1 ]; then
    restored="$(python3 "$DISPATCH" --restore-host-compose "$COMPOSE_FILE" "$PREVIOUS_IMAGE")" || return 1
    read_transition "$restored"
    if [ "$DB_CHANGED" -eq 1 ]; then
      compose up -d --no-deps --no-build --pull never --wait --wait-timeout 120 db || return 1
    fi
  fi
	write_status "rolling_back" "The new container did not pass verification. Restoring the previous image." "$1"
	if ! compose config --quiet; then
		return 1
	fi
	if ! compose up -d --no-deps --no-build --pull never --force-recreate app; then
		return 1
	fi
  PREVIOUS_TARGET="$(get_env NPM_IMAGE)"
  if [ "$TRANSITION" -eq 1 ] && [ "$OLD_FW_RUNNING" -eq 1 ] && [ "$OLD_HOST" -eq 0 ]; then
    compose up -d --no-deps --no-build --force-recreate firewall || return 1
  elif [ "$TRANSITION" -eq 0 ] && is_prerelease "${PREVIOUS_TARGET##*:}" && ! is_integrated_release "${PREVIOUS_TARGET##*:}" && has_firewall_service; then
    compose up -d --no-deps --no-build --force-recreate firewall || return 1
  fi
	ROLLBACK_CID="$(wait_healthy || true)"
	[ -n "$ROLLBACK_CID" ]
}

STARTED_AT="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"

if [ ! -S /var/run/docker.sock ]; then
	write_status "failed" "Automatic update is unavailable." "Docker socket is not available." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
	exit 1
fi

if [ ! -d "$ROOT" ] || [ ! -f "$ENV_FILE" ] || [ ! -f "$COMPOSE_FILE" ]; then
	write_status "failed" "Automatic update is unavailable." "The host NPM Improved project directory is incomplete or not mounted into the update handoff." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
	exit 1
fi

if ! docker info >/dev/null 2>&1; then
	write_status "failed" "Automatic update is unavailable." "The Docker daemon is not reachable." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
	exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
	write_status "failed" "Automatic update is unavailable." "The temporary update handoff does not include Docker Compose." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
	exit 1
fi

# Give the initiating HTTP request time to return before a restart or replacement
# can take the backend offline.
sleep 2

case "$ACTION" in
	update)
    if ! is_official_image "$TARGET_IMAGE" || [ "$TARGET_IMAGE" != "ghcr.io/gigabytegrove/npm-improved:$TARGET_VERSION" ]; then
      write_status "failed" "Update rejected." "Target image is not an official NPMi release version." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      exit 1
    fi
    case "$TARGET_VERSION" in v1.8.1|v1.8.1-*)
      write_status "failed" "Update rejected." "NPMi v1.8.1 was withdrawn." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      exit 1;;
    esac
    INTEGRATED=0
    is_integrated_release "$TARGET_VERSION" && INTEGRATED=1
    PRERELEASE=0
    if is_prerelease "$TARGET_VERSION" && [ "$INTEGRATED" -eq 0 ]; then
      PRERELEASE=1
      if ! has_firewall_service; then
        write_status "failed" "Prerelease requirements unavailable." "The native host updater has no instance firewall companion." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        exit 1
      fi
    fi

		PREVIOUS_IMAGE="$(get_env NPM_IMAGE)"
		[ -n "$PREVIOUS_IMAGE" ] || PREVIOUS_IMAGE="npm-improved:local"
		PREVIOUS_VERSION="$SOURCE_VERSION"

		write_status "preflight" "Checking Docker, Compose, deployment state, and target release."
		if ! compose config --quiet; then
			write_status "failed" "Update preflight failed." "Current Docker Compose configuration is invalid." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		if [ ! -d "$ROOT/data" ] || [ ! -d "$ROOT/letsencrypt" ]; then
			write_status "failed" "Update preflight failed." "Persistent data or certificate directories are missing." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi
		if ! assert_preserved_mounts "$(compose ps -q app 2>/dev/null || true)"; then
			write_status "failed" "Update stopped to protect persistent NPMX identity." "$PERSISTENCE_ERROR" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		FREE_KB="$(df -Pk "$ROOT" | awk 'NR == 2 {print $4}')"
		if [ -z "$FREE_KB" ] || [ "$FREE_KB" -lt 524288 ]; then
			write_status "failed" "Update preflight failed." "At least 512 MiB of free disk space is required to stage an update." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		# A same-tag reinstall must retain the previous IMAGE ID, not a
		# mutable tag that the incoming docker pull/load will replace.
		if [ "$REINSTALL" = "1" ] && [ "${SOURCE_VERSION#v}" = "${TARGET_VERSION#v}" ]; then
			OLD_CID="$(compose ps -q app 2>/dev/null || true)"
			OLD_IMAGE_ID="$(docker inspect --format '{{.Image}}' "$OLD_CID" 2>/dev/null || true)"
			if [ -z "$OLD_IMAGE_ID" ] || ! docker image inspect "$OLD_IMAGE_ID" >/dev/null 2>&1; then
				write_status "failed" "Reinstall preflight failed." "Cannot identify the running container image for safe rollback." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
				exit 1
			fi
			if ! docker image tag "$OLD_IMAGE_ID" "npm-improved:local"; then
				write_status "failed" "Reinstall preflight failed." "Cannot snapshot the previous image under the supported local rollback tag." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
				exit 1
			fi
			PREVIOUS_IMAGE="npm-improved:local"
		fi

		write_status "pulling" "Downloading $TARGET_VERSION."
		PULL_LOG="$ROOT/data/update-pull.log"
		rm -f "$PULL_LOG"
		PULL_DETAIL=""
		if [ "$PRERELEASE" -eq 1 ]; then
      # The dockeradm prerelease contains both checksum-verified images.
      if load_release_bundle "$TARGET_VERSION" "$TARGET_IMAGE"; then
        UPDATE_SOURCE="verified GitHub prerelease bundle"
      else
        write_status "failed" "Prerelease image unavailable." "$RELEASE_BUNDLE_ERROR" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        exit 1
      fi
		elif [ "$REINSTALL" = "1" ]; then
			# Reinstall prioritizes the exact architecture bundle attached to
			# the current GitHub Release, verified against published SHA256SUMS.
			if load_release_bundle "$TARGET_VERSION" "$TARGET_IMAGE"; then
				UPDATE_SOURCE="verified GitHub Release bundle"
			elif docker pull "$TARGET_IMAGE" >"$PULL_LOG" 2>&1; then
				UPDATE_SOURCE="GitHub Container Registry (release bundle unavailable)"
			else
				write_status "failed" "Reinstall image unavailable." "Could not download the verified GitHub Release bundle or its official GHCR image: ${RELEASE_BUNDLE_ERROR:-unknown}" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
				exit 1
			fi
		elif docker pull "$TARGET_IMAGE" >"$PULL_LOG" 2>&1; then
			UPDATE_SOURCE="GitHub Container Registry"
		else
			PULL_DETAIL="$(tail -n 20 "$PULL_LOG" 2>/dev/null || true)"
			write_status "pulling" "Registry download was unavailable. Trying the verified GitHub Release bundle."
			RELEASE_BUNDLE_ERROR=""
			if load_release_bundle "$TARGET_VERSION" "$TARGET_IMAGE"; then
				UPDATE_SOURCE="GitHub Release bundle"
			else
				if grep -Eqi 'denied|unauthorized|authentication required|requested access to the resource is denied' "$PULL_LOG" 2>/dev/null; then
					PULL_ERROR="GitHub Container Registry denied the anonymous image pull. The updater also tried the public GitHub Release bundle, but that fallback failed: $RELEASE_BUNDLE_ERROR Registry response: $PULL_DETAIL"
				elif grep -Eqi 'manifest unknown|not found|no matching manifest' "$PULL_LOG" 2>/dev/null; then
					PULL_ERROR="The registry image was unavailable for this release or architecture. The updater also tried the public GitHub Release bundle, but that fallback failed: $RELEASE_BUNDLE_ERROR Registry response: $PULL_DETAIL"
				else
					PULL_ERROR="The registry download failed and the public GitHub Release fallback also failed: $RELEASE_BUNDLE_ERROR Registry response: $PULL_DETAIL"
				fi
				write_status "failed" "The update image could not be downloaded." "$PULL_ERROR" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
				exit 1
			fi
		fi
		rm -f "$PULL_LOG"

    if [ "$PRERELEASE" -eq 1 ] && [ "$INTEGRATED" -eq 0 ] && ! docker image inspect "${FIREWALL_IMAGE_PREFIX}${TARGET_VERSION}" >/dev/null 2>&1; then
      write_status "failed" "Prerelease image unavailable." "The matching firewall companion is missing." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      exit 1
    fi

    if [ "$INTEGRATED" -eq 1 ] && ! verify_integrated_image "$TARGET_IMAGE"; then
      write_status "failed" "Update image rejected." "The release is not a bounded, integrated NPMi image." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      exit 1
    fi

    # A true embedded-only image needs its own transactional transition,
    # not a legacy Compose recreation. Dual-mode images stay native here.
    if [ "$INTEGRATED" -eq 1 ] &&
       [ "$(docker image inspect --format '{{index .Config.Labels "io.gigabytegrove.npmi.deployment"}}' "$TARGET_IMAGE")" = self-contained-host ]; then
      write_status "staging" "Preparing the verified embedded updater transition."
      exec python3 "$DISPATCH" --transition-embedded "$ROOT" "$TARGET_IMAGE" "$TARGET_VERSION"
    fi

		TARGET_DIGEST="$(docker image inspect --format '{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}}{{end}}' "$TARGET_IMAGE" 2>/dev/null || true)"
		cp "$ENV_FILE" "$PREVIOUS_ENV"
		chmod 600 "$PREVIOUS_ENV" 2>/dev/null || true
		# Pin the pre-reinstall image in the rollback environment rather than
		# writing the newly fetched, identical semver tag there.
		if [ "$REINSTALL" = "1" ] && [ "$PREVIOUS_IMAGE" = "npm-improved:local" ]; then
			set_env NPM_IMAGE "$PREVIOUS_IMAGE" "$PREVIOUS_ENV"
		fi
    if [ "$INTEGRATED" -eq 1 ]; then
      OLD_CID="$(compose ps -q app)"
      OLD_INTEGRATED="$(docker inspect --format '{{index .Config.Labels "io.gigabytegrove.npmi.deployment"}}' "$OLD_CID" 2>/dev/null || true)"
      if [ "$OLD_INTEGRATED" != "single-container-host" ] || ! is_host_compose || has_firewall_service; then
        if ! transition="$(python3 "$DISPATCH" --prepare-host-compose "$ROOT" "$COMPOSE_FILE" "$OLD_CID" "$PREVIOUS_IMAGE" 2>"$ROOT/data/update-pull.log")"; then
          write_status "failed" "Host-network conversion preflight failed." "$(tail -n 3 "$ROOT/data/update-pull.log")" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
          exit 1
        fi
        read_transition "$transition"
        TRANSITION=1
      fi
    fi
		set_env NPM_IMAGE "$TARGET_IMAGE"
    if [ "$PRERELEASE" -eq 1 ]; then
      set_env NPM_FIREWALL_IMAGE "${FIREWALL_IMAGE_PREFIX}${TARGET_VERSION}"
    fi

		write_status "staging" "The update image is ready from ${UPDATE_SOURCE:-the official release channel}. Preparing the replacement container."
		if ! compose config --quiet; then
			cp "$PREVIOUS_ENV" "$ENV_FILE"
      if [ "$TRANSITION" -eq 1 ]; then
        python3 "$DISPATCH" --restore-host-compose "$COMPOSE_FILE" "$PREVIOUS_IMAGE" >/dev/null || true
      fi
			write_status "failed" "The target deployment configuration is invalid." "Docker Compose rejected the updated image configuration." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		write_status "restarting" "Replacing NPM Improved. The Control Center will reconnect automatically."
    if [ "$TRANSITION" -eq 1 ]; then
      if [ "$OLD_FW_RUNNING" -eq 1 ] && ! docker stop "$OLD_FIREWALL" >/dev/null; then
        cp "$PREVIOUS_ENV" "$ENV_FILE"
        python3 "$DISPATCH" --restore-host-compose "$COMPOSE_FILE" "$PREVIOUS_IMAGE" >/dev/null || true
        write_status "failed" "Legacy firewall could not be stopped." "Existing application image was not replaced." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        exit 1
      fi
      if [ "$DB_CHANGED" -eq 1 ] && ! compose up -d --no-deps --no-build --pull never --wait --wait-timeout 120 db; then
        if restore_previous "Existing database could not become healthy after local port mapping."; then STATE=rolled_back; else STATE=failed; fi
        write_status "$STATE" "Database networking verification failed." "The existing database volume was retained." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        exit 1
      fi
    elif has_firewall_service; then
      compose stop firewall >/dev/null 2>&1 || true
    fi
		if ! compose up -d --no-deps --no-build --pull never --force-recreate app; then
			if restore_previous "Docker Compose could not start the target image."; then
				write_status "rolled_back" "Update failed and the previous image was restored." "Docker Compose could not start the target image." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			else
				write_status "failed" "Update failed and automatic rollback also failed." "Docker Compose could not start the target image." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			fi
			exit 1
		fi

		if [ "$PRERELEASE" -eq 1 ]; then
      if ! compose up -d --no-deps --no-build --force-recreate firewall; then
        if restore_previous "Firewall companion failed to start."; then
          write_status "rolled_back" "Update failed and previous image restored." "Firewall companion startup failure." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        else
          write_status "failed" "Firewall startup and rollback failed." "Firewall companion startup failure." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        fi
        exit 1
      fi
      FW_CID="$(compose ps -q firewall)"
      if [ -z "$FW_CID" ] || [ "$(docker inspect --format '{{.State.Status}}' "$FW_CID" 2>/dev/null || true)" != "running" ]; then
        if restore_previous "Firewall companion exited after startup."; then
          write_status "rolled_back" "Update failed and previous image restored." "Firewall companion exited early." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        else
          write_status "failed" "Firewall exited and rollback failed." "Firewall companion exited early." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        fi
        exit 1
      fi
    fi

		write_status "verifying" "The new container is running. Verifying health and build identity."
		NEW_CID="$(wait_healthy || true)"
		if [ -z "$NEW_CID" ]; then
			if restore_previous "The target container did not become healthy in time."; then
				write_status "rolled_back" "The target did not become healthy; the previous image was restored." "Health verification timed out." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			else
				write_status "failed" "The target did not become healthy and rollback failed." "Health verification timed out." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			fi
			exit 1
		fi

		if ! assert_preserved_mounts "$NEW_CID"; then
      restore_previous "$PERSISTENCE_ERROR" || true
			write_status "failed" "Update failed persistent volume verification." "$PERSISTENCE_ERROR" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		if ! docker exec "$NEW_CID" sh -c 'curl --fail --silent --show-error "http://127.0.0.1:${NPM_ADMIN_PORT:-81}/__npm_improved/health" | jq -e ".status == \"ok\" or .status == \"degraded\"" >/dev/null'; then
			if restore_previous "The independent control-plane health endpoint did not respond correctly."; then
				write_status "rolled_back" "Control-plane verification failed; the previous image was restored." "The independent control-plane health endpoint failed." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			else
				write_status "failed" "Control-plane verification and automatic rollback failed." "The independent control-plane health endpoint failed." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			fi
			exit 1
		fi

		LIVE_VERSION="$(docker exec "$NEW_CID" sh -c 'printf "%s" "$NPM_BUILD_VERSION"' 2>/dev/null || true)"
		EXPECTED_VERSION="${TARGET_VERSION#v}"
		if [ "${LIVE_VERSION#v}" != "$EXPECTED_VERSION" ]; then
			if restore_previous "The live build identity did not match the requested release."; then
				write_status "rolled_back" "Build verification failed; the previous image was restored." "Expected $EXPECTED_VERSION but the new container reported ${LIVE_VERSION:-missing}." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			else
				write_status "failed" "Build verification and automatic rollback failed." "Expected $EXPECTED_VERSION but the new container reported ${LIVE_VERSION:-missing}." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			fi
			exit 1
		fi

    if [ "$INTEGRATED" -eq 1 ]; then
      if [ "$(docker inspect --format '{{.HostConfig.NetworkMode}}' "$NEW_CID")" != host ] || ! docker exec "$NEW_CID" /usr/bin/check-health >/dev/null; then
        if restore_previous "Integrated host firewall or networking verification failed."; then STATE=rolled_back; else STATE=failed; fi
        write_status "$STATE" "Integrated deployment verification failed." "Expected host networking and a healthy integrated firewall." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        exit 1
      fi
      if [ "$TRANSITION" -eq 1 ] && [ -n "$OLD_FIREWALL" ]; then
        if ! docker rm "$OLD_FIREWALL" >/dev/null; then
          write_status "failed" "Integrated application is healthy but legacy firewall cleanup failed." "The old firewall container is stopped; remove only that container." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
          exit 1
        fi
      fi
    fi
		if [ "$REINSTALL" = "1" ]; then
			SUCCESS_MESSAGE="Reinstalled $TARGET_VERSION successfully from the published release."
		else
			SUCCESS_MESSAGE="Updated successfully to $TARGET_VERSION."
		fi
		write_status "completed" "$SUCCESS_MESSAGE" "" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "$TARGET_DIGEST" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
		;;

	rollback)
		if [ "$TARGET_IMAGE" != "npm-improved:local" ] && ! is_official_image "$TARGET_IMAGE"; then
      write_status "failed" "Rollback rejected." "The stored rollback image is not an allowed NPM Improved image." "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      exit 1
    fi

		CURRENT_IMAGE="$(get_env NPM_IMAGE)"
		[ -n "$CURRENT_IMAGE" ] || CURRENT_IMAGE="npm-improved:local"
    if is_host_compose && ! is_integrated_release "$TARGET_VERSION"; then
      write_status "failed" "Cross-topology rollback requires the saved original Compose configuration." "A legacy image must not be started under the integrated host-network configuration. Automatic rollback during conversion remains supported." "$CURRENT_IMAGE" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      exit 1
    fi
		cp "$ENV_FILE" "$ROLLBACK_SOURCE_ENV"
		chmod 600 "$ROLLBACK_SOURCE_ENV" 2>/dev/null || true

		write_status "rolling_back" "Restoring $TARGET_VERSION." "" "$CURRENT_IMAGE" "$SOURCE_VERSION"
		if ! docker image inspect "$TARGET_IMAGE" >/dev/null 2>&1; then
			ROLLBACK_PULL_LOG="$ROOT/data/update-rollback-pull.log"
			rm -f "$ROLLBACK_PULL_LOG"
			if ! docker pull "$TARGET_IMAGE" >"$ROLLBACK_PULL_LOG" 2>&1; then
				ROLLBACK_PULL_DETAIL="$(tail -n 20 "$ROLLBACK_PULL_LOG" 2>/dev/null || true)"
				RELEASE_BUNDLE_ERROR=""
				if ! load_release_bundle "$TARGET_VERSION" "$TARGET_IMAGE"; then
					write_status "failed" "Rollback image is unavailable." "Docker could not make $TARGET_IMAGE available from either the registry or the GitHub Release fallback. Release fallback: $RELEASE_BUNDLE_ERROR Registry response: $ROLLBACK_PULL_DETAIL" "$CURRENT_IMAGE" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
					exit 1
				fi
			fi
			rm -f "$ROLLBACK_PULL_LOG"
		fi

		set_env NPM_IMAGE "$TARGET_IMAGE"
		if has_firewall_service; then
      compose stop firewall >/dev/null 2>&1 || true
    fi
		if ! compose config --quiet || ! compose up -d --no-deps --no-build --pull never --force-recreate app; then
			cp "$ROLLBACK_SOURCE_ENV" "$ENV_FILE"
			compose up -d --no-deps --no-build --pull never --force-recreate app >/dev/null 2>&1 || true
			write_status "failed" "Rollback failed; the previous deployment setting was restored." "Docker Compose could not start the rollback image." "$CURRENT_IMAGE" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		if is_prerelease "$TARGET_VERSION" && ! is_integrated_release "$TARGET_VERSION" && has_firewall_service; then
      if ! compose up -d --no-deps --no-build --force-recreate firewall; then
        cp "$ROLLBACK_SOURCE_ENV" "$ENV_FILE"
        compose up -d --no-deps --no-build --pull never --force-recreate app >/dev/null 2>&1 || true
        write_status "failed" "Rollback firewall failed to start." "Previous deployment settings restored." "$CURRENT_IMAGE" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
        exit 1
      fi
    fi
		ROLLBACK_CID="$(wait_healthy || true)"
		if [ -z "$ROLLBACK_CID" ]; then
			cp "$ROLLBACK_SOURCE_ENV" "$ENV_FILE"
			compose up -d --no-deps --no-build --pull never --force-recreate app >/dev/null 2>&1 || true
			write_status "failed" "Rollback image did not become healthy; the previous deployment setting was restored." "Rollback health verification timed out." "$CURRENT_IMAGE" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi

		cp "$ROLLBACK_SOURCE_ENV" "$PREVIOUS_ENV"
		write_status "rolled_back" "Rollback completed successfully." "" "$CURRENT_IMAGE" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
		;;

	restart)
		PREVIOUS_IMAGE="$(get_env NPM_IMAGE)"
		[ -n "$PREVIOUS_IMAGE" ] || PREVIOUS_IMAGE="npm-improved:local"
		PREVIOUS_VERSION="$SOURCE_VERSION"
		write_status "restarting" "Restarting NPM Improved. The Control Center will reconnect automatically." "" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$PREVIOUS_IMAGE" "$SOURCE_VERSION"
		if ! compose restart app; then
			write_status "failed" "Restart failed." "Docker Compose could not restart the application container." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$PREVIOUS_IMAGE" "$SOURCE_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi
		RESTART_CID="$(wait_healthy || true)"
		if [ -z "$RESTART_CID" ]; then
			write_status "failed" "NPM Improved restarted but did not become healthy." "Health verification timed out." "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$PREVIOUS_IMAGE" "$SOURCE_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
			exit 1
		fi
		write_status "completed" "NPM Improved restarted successfully." "" "$PREVIOUS_IMAGE" "$PREVIOUS_VERSION" "$PREVIOUS_IMAGE" "$SOURCE_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
		;;

	*)
		write_status "failed" "Unsupported update operation." "Unknown action: $ACTION" "" "$SOURCE_VERSION" "$TARGET_IMAGE" "$TARGET_VERSION" "" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
		exit 2
		;;
esac
