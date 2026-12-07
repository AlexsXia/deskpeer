#!/usr/bin/env bash
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "run as root" >&2
  exit 1
fi

VERSION="${1:-}"
if ! printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
  echo "usage: $0 <X.Y.Z>" >&2
  exit 2
fi

REPO="${DESKPEER_REPO:-Syngnat/deskpeer}"
HEALTH_URL="${DESKPEER_HEALTH_URL:-https://43.139.148.5/healthz}"
BIN="${DESKPEER_BIN:-/usr/local/bin/deskpeer-server}"
DB="${DESKPEER_DB:-/var/lib/deskpeer/deskpeer.db}"
SERVICE="${DESKPEER_SERVICE:-deskpeer-server}"
LOCAL_BIN="${DESKPEER_LOCAL_BIN:-}"

case "$(uname -m)" in
  x86_64|amd64)
    ARCH="amd64"
    ;;
  aarch64|arm64)
    ARCH="arm64"
    ;;
  *)
    echo "unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

ARCHIVE="deskpeer-server-${VERSION}-linux-${ARCH}.zip"
INNER_BIN="deskpeer-server-linux-${ARCH}"
BASE_URL="https://github.com/${REPO}/releases/download/v${VERSION}"

STAGE="$(mktemp -d)"
cleanup() {
  rm -rf "$STAGE"
  if [[ -n "$LOCAL_BIN" && -e "$LOCAL_BIN" ]]; then
    rm -f "$LOCAL_BIN"
  fi
}
trap cleanup EXIT

if [[ -n "$LOCAL_BIN" ]]; then
  echo "Using pre-verified local binary ${LOCAL_BIN} for v${VERSION} (${ARCH})..."
  if [[ ! -f "$LOCAL_BIN" ]]; then
    echo "missing local binary: ${LOCAL_BIN}" >&2
    exit 1
  fi
  cp -f "$LOCAL_BIN" "${BIN}.new"
else
  echo "Downloading ${ARCHIVE} and SHA256SUMS for v${VERSION} (${ARCH})..."
  curl -fsSL --retry 3 --retry-delay 2 -o "${STAGE}/${ARCHIVE}" "${BASE_URL}/${ARCHIVE}"
  curl -fsSL --retry 3 --retry-delay 2 -o "${STAGE}/SHA256SUMS" "${BASE_URL}/SHA256SUMS"

  EXPECTED_SUM_LINE="$(grep -E "[[:space:]]${ARCHIVE}$" "${STAGE}/SHA256SUMS" | head -n1 || true)"
  if [[ -z "$EXPECTED_SUM_LINE" ]]; then
    echo "missing ${ARCHIVE} entry in SHA256SUMS" >&2
    exit 1
  fi

  (
    cd "$STAGE"
    printf '%s\n' "$EXPECTED_SUM_LINE" | sha256sum -c -
  )

  python3 - "$STAGE" "$ARCHIVE" "$INNER_BIN" "${BIN}.new" <<'PY'
import os
import shutil
import sys
import zipfile

stage, archive, inner_bin, out_path = sys.argv[1:]
zip_path = os.path.join(stage, archive)
with zipfile.ZipFile(zip_path) as zf:
    names = zf.namelist()
    target = inner_bin if inner_bin in names else None
    if target is None:
        matches = [n for n in names if os.path.basename(n) == inner_bin]
        target = matches[0] if matches else None
    if target is None:
        raise SystemExit(f"{inner_bin} not found in {archive}: {names}")
    tmp_out = out_path + ".tmp"
    with zf.open(target) as src, open(tmp_out, "wb") as dst:
        shutil.copyfileobj(src, dst)
    os.chmod(tmp_out, 0o755)
    os.replace(tmp_out, out_path)
PY
fi

chown root:root "${BIN}.new"
chmod 0755 "${BIN}.new"

PREV_HEALTH="$(curl -fsS --max-time 3 "$HEALTH_URL" 2>/dev/null || true)"
echo "Current health before upgrade: ${PREV_HEALTH:-unavailable}"

systemctl stop "$SERVICE"

if [[ -f "$DB" ]]; then
  BACKUP="${DB}.bak-pre-${VERSION}-$(date -u +%Y%m%d%H%M%S)"
  cp -p "$DB" "$BACKUP"
  chown deskpeer:deskpeer "$BACKUP" || true
  chmod 0600 "$BACKUP"
  echo "Backed up SQLite DB to ${BACKUP}"
  mapfile -t OLD_BACKUPS < <(ls -1t "${DB}.bak-pre-"* 2>/dev/null | tail -n +6 || true)
  if (( ${#OLD_BACKUPS[@]} > 0 )); then
    rm -f "${OLD_BACKUPS[@]}"
  fi
fi

HAS_PREV=0
if [[ -f "$BIN" ]]; then
  cp -p "$BIN" "${BIN}.prev"
  HAS_PREV=1
fi

mv -f "${BIN}.new" "$BIN"
chown root:root "$BIN"
chmod 0755 "$BIN"

rollback() {
  echo "Health check failed; rolling back ${SERVICE}..." >&2
  if [[ "$HAS_PREV" == "1" && -f "${BIN}.prev" ]]; then
    mv -f "${BIN}.prev" "$BIN"
    chown root:root "$BIN"
    chmod 0755 "$BIN"
  fi
  systemctl restart "$SERVICE" || true
  journalctl -u "$SERVICE" -n 30 --no-pager >&2 || true
}

systemctl start "$SERVICE"

HEALTH_RESP=""
for _ in $(seq 1 15); do
  if HEALTH_RESP="$(curl -fsS --max-time 3 "$HEALTH_URL" 2>/dev/null)"; then
    if printf '%s\n' "$HEALTH_RESP" | grep -Fq "\"version\":\"${VERSION}\""; then
      echo "Upgrade succeeded: ${HEALTH_RESP}"
      exit 0
    fi
  fi
  sleep 1
done

rollback
echo "Last health response: ${HEALTH_RESP:-<empty>}" >&2
exit 1
