#!/usr/bin/env bash
set -euo pipefail

DOMAIN="${1:-signal.syngnat.top}"
LINEAGE="${RENEWED_LINEAGE:-/etc/letsencrypt/live/${DOMAIN}}"

install -d -m 0750 -o root -g deskpeer /etc/deskpeer/tls
install -m 0640 -o root -g deskpeer "${LINEAGE}/fullchain.pem" /etc/deskpeer/tls/fullchain.pem
install -m 0640 -o root -g deskpeer "${LINEAGE}/privkey.pem" /etc/deskpeer/tls/privkey.pem

install -d -m 0750 -o root -g turnserver /etc/coturn /etc/coturn/certs
install -m 0640 -o root -g turnserver "${LINEAGE}/fullchain.pem" /etc/coturn/certs/fullchain.pem
install -m 0640 -o root -g turnserver "${LINEAGE}/privkey.pem" /etc/coturn/certs/privkey.pem

systemctl try-restart deskpeer-server coturn