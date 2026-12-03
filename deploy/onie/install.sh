#!/usr/bin/env bash
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "run as root" >&2
  exit 1
fi

DOMAIN="${DESKPEER_DOMAIN:-signal.syngnat.top}"
TURN_HOST="${DESKPEER_TURN_HOST:-turn.syngnat.top}"
STUN_HOST="${DESKPEER_STUN_HOST:-stun.syngnat.top}"
PUBLIC_IP="${DESKPEER_PUBLIC_IP:-23.132.252.108}"
PRIVATE_IP="${DESKPEER_PRIVATE_IP:-10.1.1.122}"
BINARY="${DESKPEER_BINARY:-/tmp/deskpeer-server}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TOKEN="${DESKPEER_CLOUDFLARE_API_TOKEN:-}"
TOKEN_FILE="${DESKPEER_CLOUDFLARE_API_TOKEN_FILE:-}"
SELFSIGNED="${DESKPEER_SELFSIGNED:-0}"
TRUST_CF_PROXY="${DESKPEER_TRUST_CF_PROXY:-0}"

if [[ -z "${TOKEN}" && -n "${TOKEN_FILE}" && -r "${TOKEN_FILE}" ]]; then
  TOKEN="$(tr -d '\r\n' < "${TOKEN_FILE}")"
fi

if [[ ! -x "${BINARY}" ]]; then
  echo "server binary not found or not executable: ${BINARY}" >&2
  exit 1
fi

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y coturn certbot python3-certbot-dns-cloudflare openssl ufw

if ! id deskpeer >/dev/null 2>&1; then
  useradd --system --home /var/lib/deskpeer --shell /usr/sbin/nologin deskpeer
fi

install -d -m 0750 -o deskpeer -g deskpeer /var/lib/deskpeer
install -d -m 0750 -o root -g deskpeer /etc/deskpeer /etc/deskpeer/tls
install -m 0755 "${BINARY}" /usr/local/bin/deskpeer-server
install -m 0644 "${SCRIPT_DIR}/deskpeer-server.service" /etc/systemd/system/deskpeer-server.service
install -m 0755 "${SCRIPT_DIR}/deskpeer-cert-deploy.sh" /usr/local/bin/deskpeer-cert-deploy.sh
install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
ln -sf /usr/local/bin/deskpeer-cert-deploy.sh /etc/letsencrypt/renewal-hooks/deploy/deskpeer-cert-deploy.sh

if [[ ! -s /etc/deskpeer/turn.secret ]]; then
  umask 077
  openssl rand -base64 48 > /etc/deskpeer/turn.secret
fi
chown root:deskpeer /etc/deskpeer/turn.secret
chmod 0640 /etc/deskpeer/turn.secret
TURN_SECRET="$(cat /etc/deskpeer/turn.secret)"

umask 027
cat > /etc/deskpeer/server.env <<EOF
DESKPEER_DEV=0
DESKPEER_LISTEN=0.0.0.0:8443
DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_PUBLIC_URL=https://${DOMAIN}:8443
DESKPEER_TLS_CERT=/etc/deskpeer/tls/fullchain.pem
DESKPEER_TLS_KEY=/etc/deskpeer/tls/privkey.pem
DESKPEER_TURN_URLS=turn:${TURN_HOST}:3478?transport=udp,turn:${TURN_HOST}:3478?transport=tcp,turns:${TURN_HOST}:5349?transport=tcp
DESKPEER_TURN_SECRET=${TURN_SECRET}
DESKPEER_STUN_ALT_LISTEN=0.0.0.0:3479
DESKPEER_ACCESS_TTL=15m
DESKPEER_REFRESH_TTL=720h
DESKPEER_ENROLLMENT_TTL=10m
DESKPEER_TURN_TTL=12h
DESKPEER_REGISTRATION_OPEN=1
DESKPEER_TRUST_CF_PROXY=${TRUST_CF_PROXY}
EOF
chown root:deskpeer /etc/deskpeer/server.env
chmod 0640 /etc/deskpeer/server.env

cat > /etc/turnserver.conf <<EOF
listening-port=3478
tls-listening-port=5349
listening-ip=${PRIVATE_IP}
relay-ip=${PRIVATE_IP}
external-ip=${PUBLIC_IP}/${PRIVATE_IP}
min-port=50000
max-port=60000
realm=syngnat.top
server-name=${TURN_HOST}
use-auth-secret
static-auth-secret=${TURN_SECRET}
cert=/etc/coturn/certs/fullchain.pem
pkey=/etc/coturn/certs/privkey.pem
fingerprint
stale-nonce
no-cli
no-multicast-peers
no-loopback-peers
denied-peer-ip=0.0.0.0-0.255.255.255
denied-peer-ip=10.0.0.0-10.255.255.255
denied-peer-ip=100.64.0.0-100.127.255.255
denied-peer-ip=127.0.0.0-127.255.255.255
denied-peer-ip=169.254.0.0-169.254.255.255
denied-peer-ip=172.16.0.0-172.31.255.255
denied-peer-ip=192.0.0.0-192.0.0.255
denied-peer-ip=192.0.2.0-192.0.2.255
denied-peer-ip=192.88.99.0-192.88.99.255
denied-peer-ip=192.168.0.0-192.168.255.255
denied-peer-ip=198.18.0.0-198.19.255.255
denied-peer-ip=198.51.100.0-198.51.100.255
denied-peer-ip=203.0.113.0-203.0.113.255
denied-peer-ip=240.0.0.0-255.255.255.255
denied-peer-ip=::1
denied-peer-ip=fc00::-fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff
denied-peer-ip=fe80::-febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff
no-tlsv1
no-tlsv1_1
user-quota=4
total-quota=40
simple-log
EOF
chown root:turnserver /etc/turnserver.conf
chmod 0640 /etc/turnserver.conf
if [[ -f /etc/default/coturn ]]; then
  sed -i 's/^#\?TURNSERVER_ENABLED=.*/TURNSERVER_ENABLED=1/' /etc/default/coturn
fi

if ufw status | grep -qE '^80/tcp'; then
  ufw delete allow 80/tcp >/dev/null || true
fi
ufw allow 8443/tcp comment 'deskpeer signal'
ufw allow 3478/udp comment 'deskpeer stun turn udp'
ufw allow 3479/udp comment 'deskpeer stun alt udp'
ufw allow 3478/tcp comment 'deskpeer stun turn tcp'
ufw allow 5349/tcp comment 'deskpeer turn tls'
ufw allow 50000:60000/udp comment 'deskpeer turn relay'

if [[ -f /etc/portspoof/firewall.json ]]; then
  python3 - <<'PY'
import json
import pathlib

path = pathlib.Path("/etc/portspoof/firewall.json")
data = json.loads(path.read_text())
ports = set(data.get("preserve_ports", []))
ports.update({8443, 3478, 3479, 5349})
data["preserve_ports"] = sorted(ports)
path.write_text(json.dumps(data, indent=2) + "\n")
PY
  /usr/local/sbin/portspoof-firewall.py || true
fi

if [[ -f "/etc/letsencrypt/live/${DOMAIN}/fullchain.pem" ]]; then
  /usr/local/bin/deskpeer-cert-deploy.sh "${DOMAIN}"
elif [[ "${SELFSIGNED}" == "1" ]]; then
  echo "DESKPEER_SELFSIGNED=1: generating a temporary self-signed certificate" >&2
  openssl req -x509 -newkey rsa:3072 -sha256 -days 30 -nodes \
    -keyout /etc/deskpeer/tls/privkey.pem \
    -out /etc/deskpeer/tls/fullchain.pem \
    -subj "/CN=${DOMAIN}" \
    -addext "subjectAltName=DNS:${DOMAIN},DNS:${TURN_HOST},DNS:${STUN_HOST}"
  chown root:deskpeer /etc/deskpeer/tls/fullchain.pem /etc/deskpeer/tls/privkey.pem
  chmod 0640 /etc/deskpeer/tls/fullchain.pem /etc/deskpeer/tls/privkey.pem
  install -d -m 0750 -o root -g turnserver /etc/coturn /etc/coturn/certs
  install -m 0640 -o root -g turnserver /etc/deskpeer/tls/fullchain.pem /etc/coturn/certs/fullchain.pem
  install -m 0640 -o root -g turnserver /etc/deskpeer/tls/privkey.pem /etc/coturn/certs/privkey.pem
else
  if [[ -z "${TOKEN}" ]]; then
    echo "DESKPEER_CLOUDFLARE_API_TOKEN or DESKPEER_CLOUDFLARE_API_TOKEN_FILE is required for the first certificate" >&2
    exit 1
  fi
  install -d -m 0700 /etc/letsencrypt
  umask 077
  printf 'dns_cloudflare_api_token = %s\n' "${TOKEN}" > /etc/letsencrypt/cloudflare.ini
  chmod 0600 /etc/letsencrypt/cloudflare.ini

  EMAIL_ARGS=(--register-unsafely-without-email)
  if [[ -n "${DESKPEER_CERT_EMAIL:-}" ]]; then
    EMAIL_ARGS=(--email "${DESKPEER_CERT_EMAIL}")
  fi
  certbot certonly --dns-cloudflare --dns-cloudflare-credentials /etc/letsencrypt/cloudflare.ini \
    --dns-cloudflare-propagation-seconds 30 --non-interactive --agree-tos "${EMAIL_ARGS[@]}" \
    -d "${DOMAIN}" -d "${TURN_HOST}" -d "${STUN_HOST}"
  /usr/local/bin/deskpeer-cert-deploy.sh "${DOMAIN}"
fi

systemctl daemon-reload
systemctl enable coturn deskpeer-server
systemctl restart coturn
systemctl restart deskpeer-server

sleep 1
systemctl --no-pager --full status deskpeer-server coturn || true
if [[ "${SELFSIGNED}" == "1" ]]; then
  curl -kfsS "https://${DOMAIN}:8443/healthz" || true
else
  curl -fsS "https://${DOMAIN}:8443/healthz" || true
fi
echo
echo "DeskPeer control plane installed."
echo "Create the first account with:"
echo "  printf '%s\\n' '<password>' | deskpeer-server admin create-user --db /var/lib/deskpeer/deskpeer.db --email <email>"