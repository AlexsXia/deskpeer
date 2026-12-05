# DeskPeer Self-Hosting Guide (Signal / STUN / TURN)

**English** | [简体中文](self-hosting.md)

This guide explains how to deploy your own DeskPeer control plane (`deskpeer-server`) and STUN/TURN relay (`coturn`) across three common setups: **with a domain (domestic cloud DNS or Cloudflare)**, **public IP only (no domain)**, and **multi-node heterogeneous TURN pools**.

> **Current architecture note (`v0.0.55`)**: Clients only configure one **Signal server URL** (for example `https://signal.example.com` or `https://203.0.113.10`). After sign-in or session start, `deskpeer-server` automatically delivers STUN/TURN URLs, display labels, 12-hour ephemeral credentials, and per-node bandwidth caps via `/api/v1/ice` — no separate STUN/TURN entry is needed on clients.  
> Mixing a third-party/official Signal server with a separate user-owned TURN server is not yet implemented; to use your own TURN servers today, deploy the lightweight `deskpeer-server` (~20 MB RAM single binary) alongside `coturn`.

---

## 1. Components and Required Firewall Ports

| Component | Role | Required Inbound Ports (Firewall / Security Group) |
|---|---|---|
| **Signal (`deskpeer-server`)** | Accounts, device presence, WebSocket signaling, ephemeral TURN credentials | `443/tcp` (behind Nginx/Caddy reverse proxy, recommended) or `8443/tcp` (direct TLS); open `80/tcp` for Let's Encrypt HTTP-01 if using an IP certificate |
| **Alternate STUN (optional)** | Built-in stateless STUN responder for dual-port symmetric NAT & stride detection | `3479/udp` (matching `DESKPEER_STUN_ALT_LISTEN`) |
| **STUN / TURN (`coturn`)** | Public address discovery (STUN) and fallback media relay (TURN) | `3478/udp`, `3478/tcp`; `5349/tcp` if enabling `turns:`; **`49000-49500/udp`** matching `min-port`/`max-port` (**omitting this range causes TURN timeouts**) |

---

## 2. DNS Setup (General Rule + Provider Examples)

### General rule (works for every DNS provider)

- **`stun` and `turn` records must resolve directly to the server's public IP** via standard `A`/`AAAA` records — **never put STUN/TURN behind an HTTP CDN, WAF, or L7 proxy**.
- **`signal` (HTTPS + WebSocket)** can either point directly to the server IP (`A`/`AAAA`) or sit behind a reverse proxy / CDN that supports **HTTPS + long-lived WebSockets** and forwards real client IPs (so rate limiting does not lump all users onto one proxy IP).

### Example A: Standard Direct DNS (Alibaba Cloud DNS / Tencent Cloud DNSPod / Route 53)

Providers like Alibaba Cloud DNS and Tencent Cloud DNSPod resolve directly by default (no proxy toggle to disable). Add standard `A` records:

| Host | Type | Value | Notes |
|---|---|---|---|
| `signal` | `A` | `203.0.113.10` | Control plane (`https://signal.example.com`) |
| `stun` | `A` | `203.0.113.10` | Direct STUN (no CDN) |
| `turn` (or `turn1`) | `A` | `203.0.113.10` | TURN node 1 (direct, no CDN) |
| `turn2` (optional) | `A` | `203.0.113.20` | Additional TURN node (direct) |

> If you place `signal.example.com` behind a cloud load balancer or CDN, enable WebSocket upgrade forwarding and configure `DESKPEER_TRUSTED_PROXIES` in `server.env`.

### Example B: Cloudflare DNS

| Name | Type | Target | Proxy status | Notes |
|---|---|---|---|---|
| `stun` | `A` | `203.0.113.10` | **DNS only (grey cloud)** | Never proxy STUN |
| `turn` | `A` | `203.0.113.10` | **DNS only (grey cloud)** | Never proxy TURN |
| `signal` | `A` | `203.0.113.10` | **DNS only (grey cloud)** or **Proxied (orange cloud)** | Grey cloud is simplest; see below if using orange cloud |

If proxying `signal` through Cloudflare (orange cloud or Cloudflare for SaaS):
1. Set `DESKPEER_TRUST_CF_PROXY=1` in `/etc/deskpeer/server.env` and restart `deskpeer-server` (trusts `CF-Connecting-IP` strictly from Cloudflare edge ranges);
2. In Cloudflare Dashboard, set **SSL/TLS → Full (strict)** and enable **Network → WebSockets**;
3. Cloudflare HTTPS proxy supports `:443` and `:8443`.

---

## 3. Scenario 1: Self-Hosting with a Domain (Recommended)

> **Prefer Docker Compose?** Use [deploy/docker/docker-compose.yml](../deploy/docker/docker-compose.yml) with the official multi-arch image `ghcr.io/syngnat/deskpeer-server:latest` (`linux/amd64` & `linux/arm64`) + `coturn` — see [Docker Deployment Guide](../deploy/docker/README.md). Below are native `systemd` installation steps.

### Step 1: Install `deskpeer-server`

Download `deskpeer-server-<ver>-linux-<arch>.zip` from [GitHub Releases](https://github.com/Syngnat/deskpeer/releases/latest) (or build with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o deskpeer-server ./cmd/deskpeer-server`):

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin deskpeer || true
sudo install -m 0755 deskpeer-server /usr/local/bin/deskpeer-server
sudo mkdir -p /etc/deskpeer /var/lib/deskpeer
sudo chown deskpeer:deskpeer /var/lib/deskpeer
```

### Step 2: Generate a shared TURN secret and write `/etc/deskpeer/server.env`

Generate a random 32-byte secret (keep out of Git):

```bash
openssl rand -hex 32
```

Write `/etc/deskpeer/server.env` (mode `0640`, group `deskpeer`):

```bash
# === Signaling control plane ===
# Option A: Behind Nginx / Caddy reverse proxy (recommended)
DESKPEER_LISTEN=127.0.0.1:8080
DESKPEER_PUBLIC_URL=https://signal.example.com
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
# Uncomment only if fronted by Cloudflare orange-cloud proxy:
# DESKPEER_TRUST_CF_PROXY=1

# Option B: Direct TLS on deskpeer-server (no reverse proxy)
# DESKPEER_LISTEN=:8443
# DESKPEER_PUBLIC_URL=https://signal.example.com:8443
# DESKPEER_TLS_CERT=/etc/deskpeer/tls/fullchain.pem
# DESKPEER_TLS_KEY=/etc/deskpeer/tls/privkey.pem

DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1      # Set to 0 after creating your own accounts

# === STUN (P2P NAT discovery) ===
DESKPEER_STUN_URLS=stun:stun.example.com:3478
# Optional: built-in stateless STUN on 3479/udp for symmetric NAT stride detection
DESKPEER_STUN_ALT_LISTEN=:3479

# === TURN (relay pool & dynamic bandwidth caps) ===
DESKPEER_TURN_SECRET=REPLACE_WITH_RANDOM_SECRET
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp,turns:turn.example.com:5349?transport=tcp

# Optional: human-readable labels and per-node usable video cap (kbps, 1000..1000000)
# Recommended ~80% of host bandwidth: 4M->3200, 20M->16000, 200M->160000, 1G->800000
DESKPEER_TURN_LABELS=turn.example.com=Primary (20M)
DESKPEER_TURN_MAX_KBPS=turn.example.com=16000
```

See [deploy/onie/deskpeer-server.service](../deploy/onie/deskpeer-server.service) for a hardened `systemd` unit.

### Step 3: Configure `coturn`

Install `coturn` and configure `/etc/turnserver.conf` (Debian/Ubuntu) or `/etc/coturn/turnserver.conf` (RHEL/OpenCloudOS), based on [deploy/onie/turnserver.conf.example](../deploy/onie/turnserver.conf.example):

```ini
listening-port=3478
# Optional turns:// on 5349 (requires cert readable by coturn):
# tls-listening-port=5349
# cert=/etc/coturn/certs/fullchain.pem
# pkey=/etc/coturn/certs/privkey.pem

# Cloud VMs behind 1:1 NAT must use "public-ip/private-ip"
listening-ip=10.0.0.10
relay-ip=10.0.0.10
external-ip=203.0.113.10/10.0.0.10

# Relay UDP port range (must be allowed in firewall/security group!)
min-port=49000
max-port=49500

realm=example.com
use-auth-secret
static-auth-secret=SAME_SECRET_AS_DESKPEER_TURN_SECRET

# Per-session cap in BYTES/sec (NOT bits/sec!):
# 3M->330000, 4M->400000, 20M->2000000, 200M->20000000 (or omit on 1 Gbps hosts)
max-bps=2000000
user-quota=4
total-quota=40

fingerprint
stale-nonce
no-cli
no-multicast-peers
no-loopback-peers
no-tlsv1
no-tlsv1_1

# Block private/loopback peer ranges to prevent SSRF
denied-peer-ip=0.0.0.0-0.255.255.255
denied-peer-ip=10.0.0.0-10.255.255.255
denied-peer-ip=100.64.0.0-100.127.255.255
denied-peer-ip=127.0.0.0-127.255.255.255
denied-peer-ip=169.254.0.0-169.254.255.255
denied-peer-ip=172.16.0.0-172.31.255.255
denied-peer-ip=192.168.0.0-192.168.255.255
denied-peer-ip=::1
denied-peer-ip=fc00::-fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff
denied-peer-ip=fe80::-febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff
```

---

## 4. Scenario 2: Public IP Only — No Domain Required

**Yes, IP-only self-hosting works across Windows, macOS, Linux, Android, and iOS.**

Production DeskPeer clients enforce **HTTPS with a publicly trusted TLS certificate** (cleartext public `http://` and untrusted self-signed certs are rejected). Without a domain, you can issue a free, publicly trusted **Let's Encrypt IP certificate** (`shortlived` profile, ~6-day validity with automatic renewal).

Example using public IP `203.0.113.10` and private IP `10.0.0.10`:

### Step 1: Issue a Let's Encrypt IP certificate via HTTP-01

Ensure `80/tcp` and `443/tcp` are open and install `nginx` + `certbot >= 5.x`:

```bash
sudo mkdir -p /var/www/acme

sudo certbot certonly \
  --webroot -w /var/www/acme \
  --preferred-profile shortlived \
  --ip-address 203.0.113.10 \
  --cert-name 203.0.113.10 \
  --agree-tos --register-unsafely-without-email \
  --deploy-hook "systemctl reload nginx"
```

Keep `certbot-renew.timer` enabled so the 6-day certificate renews automatically and reloads Nginx.

### Step 2: Nginx reverse proxy (`/etc/nginx/conf.d/deskpeer-signal.conf`)

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    listen 80 default_server;
    listen [::]:80 default_server;
    server_name _;

    location ^~ /.well-known/acme-challenge/ {
        root /var/www/acme;
        default_type text/plain;
        try_files $uri =404;
    }

    location / {
        return 308 https://203.0.113.10$request_uri;
    }
}

server {
    listen 443 ssl default_server;
    listen [::]:443 ssl default_server;
    http2 on;
    server_name _;

    ssl_certificate /etc/letsencrypt/live/203.0.113.10/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/203.0.113.10/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_session_cache shared:TLS:10m;
    ssl_session_timeout 10m;
    ssl_session_tickets off;

    client_max_body_size 1m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
    }
}
```

### Step 3: IP-only `/etc/deskpeer/server.env`

```bash
DESKPEER_LISTEN=127.0.0.1:8080
DESKPEER_PUBLIC_URL=https://203.0.113.10
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1

DESKPEER_STUN_URLS=stun:203.0.113.10:3478
DESKPEER_STUN_ALT_LISTEN=:3479
DESKPEER_TURN_SECRET=REPLACE_WITH_RANDOM_SECRET
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp
DESKPEER_TURN_LABELS=203.0.113.10=My Relay (4M)
DESKPEER_TURN_MAX_KBPS=203.0.113.10=3200
```

In `coturn`, set `realm=203.0.113.10` and `external-ip=203.0.113.10/10.0.0.10` (plain `turn:` on UDP/TCP `3478` is sufficient because WebRTC media is end-to-end encrypted via DTLS-SRTP).

### Step 4: Verify and point clients at your IP

```bash
curl -fsS https://203.0.113.10/healthz
# Expected: {"service":"deskpeer-server","status":"ok","version":"0.0.55"}
```

Enter `https://203.0.113.10` in Desktop / Android / iOS **Settings → Server URL**.

---

## 5. Multi-TURN Pools & Heterogeneous Bandwidth (3M / 4M / 200M / 1G)

One `deskpeer-server` can coordinate multiple `coturn` relay servers across regions and bandwidth tiers:

1. Configure every `coturn` host with the **same `static-auth-secret`**, appropriate `max-bps` (bytes/sec), and open `3478/udp,tcp` + `49000-49500/udp`.
2. List all nodes in `/etc/deskpeer/server.env` and restart `deskpeer-server` (no client rebuild required):

```bash
DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp,turn:203.0.113.20:3478?transport=udp,turn:203.0.113.30:3478?transport=udp
DESKPEER_TURN_LABELS=203.0.113.10=Node 1 (4M),203.0.113.20=Node 2 (3M),203.0.113.30=Node 3 (200M)
DESKPEER_TURN_MAX_KBPS=203.0.113.10=3200,203.0.113.20=2400,203.0.113.30=160000
```

Clients probe all nodes concurrently (UDP STUN with TCP fallback), auto-select the lowest-latency reachable relay (or pin a specific node manually), and dynamically scale Agent bitrate/FPS/Sharp Text 4:4:4/pacing and UI bitrate sliders (`1..2M`, `1..3M`, `4..16M`, or full `4..100M` on 200M/1G relays) without clobbering saved P2P preferences on low-bandwidth (`<= 4 Mbps`) relays.

---

## 6. Related Guides

- Docker Compose stack (`deskpeer-server` + `coturn`): [deploy/docker/README.md](../deploy/docker/README.md)
- ONIE automated installer reference: [deploy/onie/README.md](../deploy/onie/README.md)
- Standalone / headless Agent & Windows Service guide: [docs/agent.en.md](agent.en.md)
- System architecture & protocol spec: [docs/architecture.md](architecture.md)
