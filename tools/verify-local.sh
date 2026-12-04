#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

MODE_ALL=0
MODE_STAGED=0
BASE_REF=""
EXPLICIT_SCOPES=()

usage() {
  cat <<'EOF'
Usage: bash tools/verify-local.sh [--all | --staged | --base <ref>] [repoguard|go|linux-docker|android|ios ...]
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --all)
      MODE_ALL=1
      shift
      ;;
    --staged)
      MODE_STAGED=1
      shift
      ;;
    --base)
      if [[ $# -lt 2 ]]; then
        echo "missing argument for --base" >&2
        exit 2
      fi
      BASE_REF="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    repoguard|go|linux-docker|android|ios)
      EXPLICIT_SCOPES+=("$1")
      shift
      ;;
    *)
      echo "unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

RUN_REPOGUARD=1
RUN_GO=0
RUN_LINUX_DOCKER=0
RUN_ANDROID=0
RUN_IOS=0

if [[ $MODE_ALL -eq 1 ]]; then
  RUN_GO=1
  RUN_ANDROID=1
  RUN_IOS=1
elif [[ ${#EXPLICIT_SCOPES[@]} -gt 0 ]]; then
  for scope in "${EXPLICIT_SCOPES[@]}"; do
    case "$scope" in
      repoguard) RUN_REPOGUARD=1 ;;
      go) RUN_GO=1 ;;
      linux-docker) RUN_LINUX_DOCKER=1 ;;
      android) RUN_ANDROID=1 ;;
      ios) RUN_IOS=1 ;;
    esac
  done
else
  CHANGED_FILES=""
  if [[ $MODE_STAGED -eq 1 ]]; then
    CHANGED_FILES="$(git diff --cached --name-only)"
  else
    if [[ -n "$BASE_REF" ]]; then
      if git rev-parse --verify "$BASE_REF" >/dev/null 2>&1; then
        CHANGED_FILES="$(git diff --name-only "${BASE_REF}...HEAD" || true)"
      fi
    elif git rev-parse --verify origin/main >/dev/null 2>&1; then
      BASE_SHA="$(git merge-base origin/main HEAD 2>/dev/null || true)"
      HEAD_SHA="$(git rev-parse HEAD)"
      if [[ -n "$BASE_SHA" && "$BASE_SHA" != "$HEAD_SHA" ]]; then
        CHANGED_FILES="$(git diff --name-only "${BASE_SHA}..HEAD" || true)"
      fi
    elif git rev-parse --verify HEAD~1 >/dev/null 2>&1; then
      CHANGED_FILES="$(git diff --name-only HEAD~1..HEAD || true)"
    fi
    DIRTY_FILES="$(git status --porcelain | awk '{print $NF}')"
    CHANGED_FILES="$(printf '%s\n%s\n' "$CHANGED_FILES" "$DIRTY_FILES" | sed '/^$/d' | sort -u)"
  fi

  if [[ -z "$CHANGED_FILES" ]]; then
    echo "[verify-local] no changed files detected; running repoguard only."
  else
    echo "[verify-local] changed files detected:"
    printf '%s\n' "$CHANGED_FILES" | sed 's/^/  - /'
    while IFS= read -r file; do
      case "$file" in
        *.go|go.mod|go.sum)
          RUN_GO=1
          ;;
        android/*)
          RUN_ANDROID=1
          ;;
        ios/*)
          RUN_IOS=1
          ;;
      esac
    done <<< "$CHANGED_FILES"
  fi
fi

resolve_android_home() {
  if [[ -n "${ANDROID_HOME:-}" && -d "${ANDROID_HOME}" ]]; then
    printf '%s' "$ANDROID_HOME"
    return 0
  fi
  if [[ -n "${ANDROID_SDK_ROOT:-}" && -d "${ANDROID_SDK_ROOT}" ]]; then
    printf '%s' "$ANDROID_SDK_ROOT"
    return 0
  fi
  for candidate in \
    "/opt/homebrew/share/android-commandlinetools" \
    "$HOME/Library/Android/sdk" \
    "$HOME/Android/Sdk"; do
    if [[ -d "$candidate" ]]; then
      printf '%s' "$candidate"
      return 0
    fi
  done
  if [[ -f "$REPO_ROOT/android/local.properties" ]]; then
    local sdk_prop
    sdk_prop="$(sed -n 's/^sdk\.dir=//p' "$REPO_ROOT/android/local.properties" | head -n 1 | tr -d '\r')"
    if [[ -n "$sdk_prop" && -d "$sdk_prop" ]]; then
      printf '%s' "$sdk_prop"
      return 0
    fi
  fi
  return 1
}

run_repoguard() {
  echo "==> [repoguard] go test -count=1 ./internal/repoguard"
  go test -count=1 ./internal/repoguard
}

run_go() {
  echo "==> [go] host tests & vet"
  go test -count=1 ./...
  go vet ./...

  local pkgs
  pkgs="$(go list ./internal/... ./cmd/deskpeer-server ./cmd/deskpeer-agent ./cmd/deskpeer-service)"

  for target_os in linux windows; do
    echo "==> [go] GOOS=${target_os} vet"
    CGO_ENABLED=0 GOOS="$target_os" GOARCH=amd64 go vet ./internal/... ./cmd/deskpeer-server ./cmd/deskpeer-agent ./cmd/deskpeer-service
    echo "==> [go] GOOS=${target_os} cross-compile test packages"
    while IFS= read -r pkg; do
      [[ -z "$pkg" ]] && continue
      CGO_ENABLED=0 GOOS="$target_os" GOARCH=amd64 go test -c -o /dev/null "$pkg"
    done <<< "$pkgs"
  done

  if [[ "${VERIFY_DOCKER:-0}" == "1" ]] && command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    echo "==> [go] VERIFY_DOCKER=1 running local Linux container tests"
    docker run --rm -v "$REPO_ROOT:/src" -w /src "${VERIFY_LINUX_DOCKER_IMAGE:-golang:1.27.3}" go test -count=1 ./internal/... ./cmd/deskpeer-server ./cmd/deskpeer-agent ./cmd/deskpeer-service
  fi

  run_remote_linux_docker 0
}

run_remote_linux_docker() {
  local require_host="${1:-0}"
  if [[ "${VERIFY_REMOTE_LINUX:-auto}" == "0" ]]; then
    echo "[verify-local] VERIFY_REMOTE_LINUX=0 set; skipping remote Linux Docker tests."
    return 0
  fi

  local remote_host="${VERIFY_LINUX_SSH_HOST:-}"
  if [[ -z "$remote_host" ]]; then
    remote_host="$(git config --get deskpeer.linuxDockerHost 2>/dev/null || true)"
  fi
  if [[ -z "$remote_host" ]]; then
    if [[ "$require_host" == "1" ]]; then
      echo "[ERROR] No remote Linux Docker host configured. Set VERIFY_LINUX_SSH_HOST or git config deskpeer.linuxDockerHost." >&2
      return 1
    fi
    return 0
  fi

  local docker_image="${VERIFY_LINUX_DOCKER_IMAGE:-golang:1.27.3}"
  if ! ssh -o BatchMode=yes -o ConnectTimeout=5 "$remote_host" "docker info >/dev/null 2>&1"; then
    if [[ "$require_host" == "1" || "${VERIFY_REMOTE_LINUX:-auto}" == "1" ]]; then
      echo "[ERROR] Remote Linux Docker host '${remote_host}' is unreachable or Docker is unavailable." >&2
      return 1
    fi
    echo "[WARN] Remote Linux Docker host '${remote_host}' unreachable; skipping real Linux runtime tests." >&2
    return 0
  fi

  echo "==> [linux-docker] syncing Go workspace to configured remote Linux Docker host"
  ssh -o BatchMode=yes "$remote_host" "mkdir -p /var/tmp/deskpeer-ci"
  rsync -az --delete \
    --exclude '.git' \
    --exclude 'android/.gradle/' \
    --exclude 'android/build/' \
    --exclude 'android/app/build/' \
    --exclude 'android/local.properties' \
    --exclude 'ios/.build/' \
    --exclude 'ios/DeskPeerCore/.build/' \
    --exclude 'ios/build/' \
    --exclude 'ios/DerivedData/' \
    --exclude 'bin/' \
    --exclude 'dist/' \
    --exclude 'build/' \
    --exclude 'resources/darwin-*/' \
    --exclude 'resources/windows-*/' \
    --exclude 'resources/linux-*/' \
    --exclude 'work/' \
    "$REPO_ROOT/" "${remote_host}:/var/tmp/deskpeer-ci/"

  echo "==> [linux-docker] running real Linux Go tests inside isolated ${docker_image} container"
  ssh -o BatchMode=yes "$remote_host" "docker run --rm -v /var/tmp/deskpeer-ci:/src -v deskpeer-gomod:/go/pkg/mod -v deskpeer-gobuild:/root/.cache/go-build -w /src ${docker_image} go test -count=1 ./internal/... ./cmd/deskpeer-server ./cmd/deskpeer-agent ./cmd/deskpeer-service"
}

run_android() {
  local sdk_dir=""
  if ! sdk_dir="$(resolve_android_home)"; then
    if [[ "${ALLOW_MISSING_ANDROID_SDK:-0}" == "1" ]]; then
      echo "[WARN] Android SDK not found; skipped because ALLOW_MISSING_ANDROID_SDK=1." >&2
      return 0
    fi
    echo "[ERROR] Android SDK not found. Set ANDROID_HOME or install via:" >&2
    echo "  brew install --cask android-commandlinetools" >&2
    echo "  sdkmanager \"platform-tools\" \"platforms;android-36\" \"build-tools;36.0.0\"" >&2
    return 1
  fi
  export ANDROID_HOME="$sdk_dir"
  export ANDROID_SDK_ROOT="$sdk_dir"
  echo "==> [android] ANDROID_HOME=${ANDROID_HOME}"
  (
    cd "$REPO_ROOT/android"
    bash ./gradlew testDebugUnitTest lintDebug assembleDebug assembleDebugAndroidTest --no-daemon
  )
}

run_ios() {
  echo "==> [ios] DeskPeerCoreVerify"
  (
    cd "$REPO_ROOT/ios/DeskPeerCore"
    swift run DeskPeerCoreVerify
  )
  echo "==> [ios] swiftc -parse DeskPeerApp"
  local swift_files=()
  while IFS= read -r f; do
    [[ -n "$f" ]] && swift_files+=("$f")
  done < <(find "$REPO_ROOT/ios/DeskPeerApp" -type f -name '*.swift' | LC_ALL=C sort)
  swiftc -parse "${swift_files[@]}"

  if command -v xcodebuild >/dev/null 2>&1 && xcodebuild -version >/dev/null 2>&1; then
    echo "==> [ios] full Xcode detected: running swift test"
    (
      cd "$REPO_ROOT/ios/DeskPeerCore"
      swift test
    )
  else
    echo "[WARN] Full Xcode is not installed locally (CommandLineTools only)." >&2
    echo "[WARN] XCTest (swift test) and DeskPeerApp Xcode compilation were NOT executed locally and MUST pass in PR CI before merging/releasing." >&2
  fi
}

if [[ $RUN_REPOGUARD -eq 1 ]]; then
  run_repoguard
fi
if [[ $RUN_GO -eq 1 ]]; then
  run_go
fi
if [[ $RUN_LINUX_DOCKER -eq 1 ]]; then
  run_remote_linux_docker 1
fi
if [[ $RUN_ANDROID -eq 1 ]]; then
  run_android
fi
if [[ $RUN_IOS -eq 1 ]]; then
  run_ios
fi

echo "[verify-local] all selected checks passed."
