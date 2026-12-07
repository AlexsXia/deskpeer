#!/bin/sh
set -eu

# Locate the turnserver.conf path from args (default: /etc/coturn/turnserver.conf)
CONF="/etc/coturn/turnserver.conf"
prev=""
for arg in "$@"; do
  if [ "$prev" = "-c" ]; then
    CONF="$arg"
    prev=""
    continue
  fi
  case "$arg" in
    -c) prev="-c" ;;
    -c*) CONF="${arg#-c}" ;;
  esac
done

read_conf_val() {
  key="$1"
  default_val="$2"
  val=""
  if [ -r "$CONF" ]; then
    val="$(awk -F= -v k="$key" '
      /^[[:space:]]*#/ { next }
      {
        lhs = $1
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", lhs)
        if (lhs == k) {
          rhs = substr($0, index($0, "=") + 1)
          sub(/[[:space:]]*#.*/, "", rhs)
          gsub(/^[[:space:]]+|[[:space:]]+$/, "", rhs)
          print rhs
          exit
        }
      }
    ' "$CONF" 2>/dev/null || true)"
  fi
  if [ -n "$val" ]; then
    printf '%s' "$val"
  else
    printf '%s' "$default_val"
  fi
}

PORT="$(read_conf_val "listening-port" "3478" | tr -cd '0-9')"
[ -n "$PORT" ] || PORT="3478"
MIN_PORT="$(read_conf_val "min-port" "49000" | tr -cd '0-9')"
[ -n "$MIN_PORT" ] || MIN_PORT="49000"
MAX_PORT="$(read_conf_val "max-port" "49500" | tr -cd '0-9')"
[ -n "$MAX_PORT" ] || MAX_PORT="49500"

EXT_RAW="$(read_conf_val "external-ip" "")"
PUBLIC_IP="${EXT_RAW%%/*}"
case "$PUBLIC_IP" in
  ""|*"<"*|*">"*|*"YOUR_"*|*"REPLACE_"*)
    PUBLIC_IP="<YOUR_PUBLIC_IP>"
    ;;
esac

MAIN_PID="$$"

# Background readiness watcher: prints the startup success + next-steps banner
# ONLY once turnserver is alive and actually listening on :$PORT.
(
  i=0
  while [ "$i" -lt 30 ]; do
    kill -0 "$MAIN_PID" 2>/dev/null || exit 0
    if netstat -lnt 2>/dev/null | grep -Eq ":${PORT}[[:space:]]"; then
      # Brief pause so turnserver's own init lines flush before the banner.
      sleep 0.5 2>/dev/null || sleep 1
      kill -0 "$MAIN_PID" 2>/dev/null || exit 0
      printf '\n====================================================================\n'
      printf '✅ DeskPeer coturn 中继启动成功！(READY on TCP+UDP :%s)\n' "$PORT"
      printf '   Relay UDP range: %s-%s/udp | Config: %s\n' "$MIN_PORT" "$MAX_PORT" "$CONF"
      printf '%s\n' '--------------------------------------------------------------------'
      printf '接下来做什么 / Next Steps:\n'
      printf '  1. 确认云安全组 & 系统防火墙已放行: %s/UDP+TCP 与 %s-%s/UDP\n' "$PORT" "$MIN_PORT" "$MAX_PORT"
      printf '     (Ensure cloud security group & OS firewall allow these ports)\n'
      printf '  2. 打开任意已登录的 DeskPeer 客户端:\n'
      printf '     桌面端 / Desktop: 设置 -> 网络与窗口 -> 自定义 STUN / TURN 中继\n'
      printf '     移动端 / Mobile:  设置 -> 自定义 STUN / TURN 中继\n'
      printf '  3. 选择「合并自建与服务端」(Merge) 或「仅用自建」(Custom only)，填入:\n'
      printf '     - TURN 服务器地址（必填）: %s:%s\n' "$PUBLIC_IP" "$PORT"
      printf '     - 共享密钥（必填）:        turnserver.conf 中的 static-auth-secret\n'
      printf '  4. 点击「保存并测速」(Save & Probe)，看到绿色 ms 延迟即配置完成！\n'
      printf '====================================================================\n'
      exit 0
    fi
    sleep 0.5 2>/dev/null || sleep 1
    i=$((i + 1))
  done
) &

if [ "$#" -gt 0 ]; then
  exec turnserver "$@"
else
  exec turnserver -c "$CONF"
fi
