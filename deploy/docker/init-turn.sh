#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

MODE="udp"
PORT="3478"
MIN_PORT="49000"
MAX_PORT="49500"
BANDWIDTH_MBPS=""
PUBLIC_IP=""
LOCAL_IP=""
SECRET=""

usage() {
  cat <<'EOF'
DeskPeer 1-Command Self-Hosted TURN Relay Setup (UDP coturn or Single-Port Zero-UDP TCP)

Usage:
  bash init-turn.sh [options]

Options:
  --tcp-only             Use single-port Zero-UDP virtual TURN-TCP relay (`deskpeer-server relay`)
                         instead of UDP coturn (needs ONLY 1 TCP port, 0 UDP ports)
  --port <1-65535>       External listening port (default: 3478; e.g. 443 / 8443 for --tcp-only)
  --min-port <1-65535>   UDP relay min port for coturn (default: 49000)
  --max-port <1-65535>   UDP relay max port for coturn (default: 49500)
  --bandwidth <Mbps>     Optional VPS bandwidth in Mbps (e.g. 4, 10, 20, 100, 200, 1000)
                         Auto-computes max-bps / DESKPEER_TCP_RELAY_MAX_KBPS / client cap
  --public-ip <IP>       Override auto-detected public IPv4 address
  --local-ip <IP>        Override auto-detected local NIC IPv4 address (UDP coturn mode)
  --secret <HEX>         Reuse an existing static-auth-secret instead of generating a new one
  -h, --help             Show this help message

Examples:
  bash init-turn.sh
  bash init-turn.sh --bandwidth 200
  bash init-turn.sh --port 10000 --min-port 10001 --max-port 10020
  bash init-turn.sh --tcp-only --port 443
EOF
}

is_uint() {
  case "$1" in
    ''|*[!0-9]*) return 1 ;;
    *) return 0 ;;
  esac
}

require_port() {
  local name="$1" val="$2"
  if ! is_uint "$val" || [ "$val" -lt 1 ] || [ "$val" -gt 65535 ]; then
    printf '❌ Invalid %s: %s (must be 1..65535)\n' "$name" "$val" >&2
    exit 1
  fi
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --tcp-only)
      MODE="tcp"
      shift
      ;;
    --port)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --port\n' >&2; exit 1; }
      PORT="$2"
      shift 2
      ;;
    --min-port)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --min-port\n' >&2; exit 1; }
      MIN_PORT="$2"
      shift 2
      ;;
    --max-port)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --max-port\n' >&2; exit 1; }
      MAX_PORT="$2"
      shift 2
      ;;
    --bandwidth)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --bandwidth\n' >&2; exit 1; }
      BANDWIDTH_MBPS="$2"
      shift 2
      ;;
    --public-ip)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --public-ip\n' >&2; exit 1; }
      PUBLIC_IP="$2"
      shift 2
      ;;
    --local-ip)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --local-ip\n' >&2; exit 1; }
      LOCAL_IP="$2"
      shift 2
      ;;
    --secret)
      [ "$#" -ge 2 ] || { printf '❌ Missing value for --secret\n' >&2; exit 1; }
      SECRET="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      printf '❌ Unknown option: %s\n\n' "$1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

require_port "--port" "$PORT"
require_port "--min-port" "$MIN_PORT"
require_port "--max-port" "$MAX_PORT"
if [ "$MODE" = "udp" ] && [ "$MIN_PORT" -ge "$MAX_PORT" ]; then
  printf '❌ --min-port (%s) must be less than --max-port (%s)\n' "$MIN_PORT" "$MAX_PORT" >&2
  exit 1
fi
if [ -n "$BANDWIDTH_MBPS" ]; then
  if ! is_uint "$BANDWIDTH_MBPS" || [ "$BANDWIDTH_MBPS" -lt 1 ]; then
    printf '❌ Invalid --bandwidth: %s (must be a positive integer in Mbps)\n' "$BANDWIDTH_MBPS" >&2
    exit 1
  fi
fi

# Detect Docker & Docker Compose
if ! command -v docker >/dev/null 2>&1; then
  printf '❌ docker command not found. Please install Docker Engine first.\n' >&2
  exit 1
fi

COMPOSE_CMD=()
if docker compose version >/dev/null 2>&1; then
  COMPOSE_CMD=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE_CMD=(docker-compose)
else
  printf '❌ Neither `docker compose` nor `docker-compose` was found.\n' >&2
  exit 1
fi

detect_public_ip() {
  local ip=""
  for url in https://ifconfig.me https://api.ipify.org https://ipinfo.io/ip; do
    ip="$(curl -4 -fsS --max-time 5 "$url" 2>/dev/null | tr -d '[:space:]' || true)"
    if printf '%s' "$ip" | grep -Eq '^[0-9]{1,3}(\.[0-9]{1,3}){3}$'; then
      printf '%s' "$ip"
      return 0
    fi
  done
  return 1
}

detect_local_ip() {
  local ip=""
  if command -v ip >/dev/null 2>&1; then
    ip="$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src"){print $(i+1); exit}}' | tr -d '[:space:]' || true)"
  fi
  if [ -z "$ip" ] && command -v hostname >/dev/null 2>&1; then
    ip="$(hostname -I 2>/dev/null | awk '{print $1}' | tr -d '[:space:]' || true)"
  fi
  if printf '%s' "$ip" | grep -Eq '^[0-9]{1,3}(\.[0-9]{1,3}){3}$'; then
    printf '%s' "$ip"
    return 0
  fi
  return 1
}

generate_secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
  elif [ -r /dev/urandom ] && command -v od >/dev/null 2>&1; then
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
  else
    printf '❌ Neither openssl nor od is available to generate a random secret.\n' >&2
    exit 1
  fi
}

if [ -z "$PUBLIC_IP" ]; then
  if ! PUBLIC_IP="$(detect_public_ip)"; then
    printf '❌ Failed to auto-detect public IPv4. Re-run with: --public-ip <YOUR_PUBLIC_IP>\n' >&2
    exit 1
  fi
fi

if [ "$MODE" = "udp" ] && [ -z "$LOCAL_IP" ]; then
  if ! LOCAL_IP="$(detect_local_ip)"; then
    printf '❌ Failed to auto-detect local NIC IPv4. Re-run with: --local-ip <YOUR_LOCAL_IP>\n' >&2
    exit 1
  fi
fi

if [ -z "$SECRET" ]; then
  SECRET="$(generate_secret)"
fi

# Bandwidth unit conversions matching docs/self-hosting.md Bandwidth Unit Lookup Table
MAX_BPS="1000000"
TCP_MAX_KBPS="0"
CLIENT_CAP_MBPS=""
if [ -n "$BANDWIDTH_MBPS" ]; then
  if [ "$BANDWIDTH_MBPS" -eq 3 ]; then
    MAX_BPS="330000"
  else
    MAX_BPS="$((BANDWIDTH_MBPS * 100000))"
  fi
  TCP_MAX_KBPS="$((BANDWIDTH_MBPS * 800))"
  CLIENT_CAP_MBPS="$((BANDWIDTH_MBPS * 8 / 10))"
  [ "$CLIENT_CAP_MBPS" -ge 1 ] || CLIENT_CAP_MBPS="1"
fi

# Auto-detect Docker Engine 29+ minimum API version mismatch (e.g. client 1.43 < daemon 1.44)
ensure_docker_api_compat() {
  local compose_file="$1"
  local probe_out min_api
  probe_out="$("${COMPOSE_CMD[@]}" -f "$compose_file" ps 2>&1 || true)"
  if printf '%s' "$probe_out" | grep -qiE 'client version .* is too old|Minimum supported API version'; then
    min_api="$(printf '%s' "$probe_out" | sed -nE 's/.*Minimum supported API version is ([0-9]+\.[0-9]+).*/\1/p' | head -n1)"
    export DOCKER_API_VERSION="${min_api:-1.44}"
    printf '[init-turn] Detected Docker 29+ API requirement; auto-setting DOCKER_API_VERSION=%s\n' "$DOCKER_API_VERSION"
  fi
}

wait_for_container() {
  local container="$1"
  local compose_file="$2"
  local i=0 status health logs_out
  while [ "$i" -lt 30 ]; do
    status="$(docker inspect -f '{{.State.Status}}' "$container" 2>/dev/null || echo "missing")"
    health="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{end}}' "$container" 2>/dev/null || true)"
    case "$status" in
      exited|dead|missing)
        return 1
        ;;
      restarting)
        if [ "$i" -ge 6 ]; then
          return 1
        fi
        ;;
      running)
        if [ "$health" = "healthy" ]; then
          return 0
        fi
        logs_out="$("${COMPOSE_CMD[@]}" -f "$compose_file" logs --tail=30 2>&1 || true)"
        if printf '%s' "$logs_out" | grep -q 'READY'; then
          return 0
        fi
        ;;
    esac
    sleep 0.5 2>/dev/null || sleep 1
    i=$((i + 1))
  done
  # Final check: running without crashing is still considered up
  status="$(docker inspect -f '{{.State.Status}}' "$container" 2>/dev/null || echo "missing")"
  [ "$status" = "running" ]
}

if [ "$MODE" = "udp" ]; then
  COMPOSE_FILE="docker-compose.turn-only.yml"
  CONTAINER_NAME="deskpeer-coturn"
  if [ "$PUBLIC_IP" = "$LOCAL_IP" ]; then
    EXT_IP="$PUBLIC_IP"
    NET_TYPE="独立公网网卡 (Direct public NIC)"
  else
    EXT_IP="${PUBLIC_IP}/${LOCAL_IP}"
    NET_TYPE="1:1 NAT 云主机 (Cloud VM behind 1:1 NAT)"
  fi

  tmp_conf="$(mktemp "${SCRIPT_DIR}/.turnserver.conf.XXXXXX")"
  trap 'rm -f "$tmp_conf"' EXIT
  sed \
    -e "s|^listening-port=.*|listening-port=${PORT}|" \
    -e "s|^min-port=.*|min-port=${MIN_PORT}|" \
    -e "s|^max-port=.*|max-port=${MAX_PORT}|" \
    -e "s|^relay-ip=.*|relay-ip=${LOCAL_IP}|" \
    -e "s|^external-ip=.*|external-ip=${EXT_IP}|" \
    -e "s|^static-auth-secret=.*|static-auth-secret=${SECRET}|" \
    -e "s|^max-bps=.*|max-bps=${MAX_BPS}|" \
    "${SCRIPT_DIR}/turnserver.conf.example" > "$tmp_conf"
  mv "$tmp_conf" "${SCRIPT_DIR}/turnserver.conf"
  chmod 644 "${SCRIPT_DIR}/turnserver.conf"
  trap - EXIT

  ensure_docker_api_compat "$COMPOSE_FILE"
  printf '[init-turn] Starting coturn (%s)...\n' "$NET_TYPE"
  if ! "${COMPOSE_CMD[@]}" -f "$COMPOSE_FILE" up -d --force-recreate; then
    printf '\n❌ 启动失败 (Failed to start %s)\n' "$CONTAINER_NAME" >&2
    "${COMPOSE_CMD[@]}" -f "$COMPOSE_FILE" logs --tail=40 >&2 || true
    exit 1
  fi

  if ! wait_for_container "$CONTAINER_NAME" "$COMPOSE_FILE"; then
    printf '\n❌ 启动失败：%s 容器未正常运行，最近日志如下：\n' "$CONTAINER_NAME" >&2
    "${COMPOSE_CMD[@]}" -f "$COMPOSE_FILE" logs --tail=40 >&2 || true
    exit 1
  fi

  printf '\n====================================================================\n'
  printf '✅ DeskPeer coturn 中继启动成功！(READY on TCP+UDP :%s)\n' "$PORT"
  printf '   网络类型: %s\n' "$NET_TYPE"
  printf '   已写入:   relay-ip=%s | external-ip=%s | max-bps=%s\n' "$LOCAL_IP" "$EXT_IP" "$MAX_BPS"
  printf '%s\n' '--------------------------------------------------------------------'
  printf '请将以下配置粘贴到 DeskPeer 客户端:\n'
  printf '  TURN 服务器地址（必填）: %s:%s\n' "$PUBLIC_IP" "$PORT"
  printf '  共享密钥（必填）:        %s\n' "$SECRET"
  if [ -n "$CLIENT_CAP_MBPS" ]; then
    printf '  带宽上限 Mbps（可选）:   %s\n' "$CLIENT_CAP_MBPS"
  fi
  printf '%s\n' '--------------------------------------------------------------------'
  printf '接下来做什么 / Next Steps:\n'
  printf '  1. 确认云安全组 & 系统防火墙已放行: %s/UDP+TCP 与 %s-%s/UDP\n' "$PORT" "$MIN_PORT" "$MAX_PORT"
  printf '  2. 打开任意已登录客户端:\n'
  printf '     桌面端: 设置 -> 网络与窗口 -> 自定义 STUN / TURN 中继\n'
  printf '     移动端: 设置 -> 自定义 STUN / TURN 中继\n'
  printf '  3. 选择「合并自建与服务端」或「仅用自建」，粘贴上方地址与共享密钥\n'
  printf '  4. 点击「保存并测速」，看到绿色 ms 延迟即配置完成！\n'
  printf '====================================================================\n'
else
  COMPOSE_FILE="docker-compose.tcp-relay.yml"
  CONTAINER_NAME="deskpeer-tcp-relay"

  tmp_env="$(mktemp "${SCRIPT_DIR}/.tcp-relay.env.XXXXXX")"
  trap 'rm -f "$tmp_env"' EXIT
  sed \
    -e "s|^DESKPEER_TCP_RELAY_LISTEN=.*|DESKPEER_TCP_RELAY_LISTEN=:3478|" \
    -e "s|^DESKPEER_TURN_SECRET=.*|DESKPEER_TURN_SECRET=${SECRET}|" \
    -e "s|^DESKPEER_TCP_RELAY_MAX_KBPS=.*|DESKPEER_TCP_RELAY_MAX_KBPS=${TCP_MAX_KBPS}|" \
    "${SCRIPT_DIR}/tcp-relay.env.example" > "$tmp_env"
  mv "$tmp_env" "${SCRIPT_DIR}/tcp-relay.env"
  chmod 600 "${SCRIPT_DIR}/tcp-relay.env"
  trap - EXIT

  ensure_docker_api_compat "$COMPOSE_FILE"
  printf '[init-turn] Starting single-port Zero-UDP TCP relay on host TCP :%s (-> container :3478)...\n' "$PORT"
  if ! DESKPEER_TCP_RELAY_PORT="$PORT" "${COMPOSE_CMD[@]}" -f "$COMPOSE_FILE" up -d --force-recreate; then
    printf '\n❌ 启动失败 (Failed to start %s)\n' "$CONTAINER_NAME" >&2
    DESKPEER_TCP_RELAY_PORT="$PORT" "${COMPOSE_CMD[@]}" -f "$COMPOSE_FILE" logs --tail=40 >&2 || true
    exit 1
  fi

  if ! wait_for_container "$CONTAINER_NAME" "$COMPOSE_FILE"; then
    printf '\n❌ 启动失败：%s 容器未正常运行，最近日志如下：\n' "$CONTAINER_NAME" >&2
    DESKPEER_TCP_RELAY_PORT="$PORT" "${COMPOSE_CMD[@]}" -f "$COMPOSE_FILE" logs --tail=40 >&2 || true
    exit 1
  fi

  printf '\n====================================================================\n'
  printf '✅ DeskPeer 单端口零 UDP 中继启动成功！(READY on TCP :%s, 0 UDP ports)\n' "$PORT"
  printf '   模式: 单端口零 UDP 虚拟 TURN-TCP 兜底 | max_kbps=%s\n' "$TCP_MAX_KBPS"
  printf '%s\n' '--------------------------------------------------------------------'
  printf '请将以下配置粘贴到 DeskPeer 客户端:\n'
  printf '  TURN 服务器地址（必填）: turn:%s:%s?transport=tcp\n' "$PUBLIC_IP" "$PORT"
  printf '  共享密钥（必填）:        %s\n' "$SECRET"
  if [ -n "$CLIENT_CAP_MBPS" ]; then
    printf '  带宽上限 Mbps（可选）:   %s\n' "$CLIENT_CAP_MBPS"
  fi
  printf '%s\n' '--------------------------------------------------------------------'
  printf '接下来做什么 / Next Steps:\n'
  printf '  1. 确认防火墙仅放行这 1 个端口即可: %s/TCP（无需任何 UDP 端口）\n' "$PORT"
  printf '  2. 打开任意已登录客户端:\n'
  printf '     桌面端: 设置 -> 网络与窗口 -> 自定义 STUN / TURN 中继\n'
  printf '     移动端: 设置 -> 自定义 STUN / TURN 中继\n'
  printf '  3. 选择「合并自建与服务端」或「仅用自建」，粘贴上方完整 ?transport=tcp 地址与密钥\n'
  printf '  4. 点击「保存并测速」，看到绿色 ms 延迟即配置完成！\n'
  printf '====================================================================\n'
fi
