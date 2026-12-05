# DeskPeer Self-Hosting & Custom Relay Guide

**English** | [简体中文](self-hosting.md)

> **Pick one route below and jump straight to its section — no need to read everything sequentially.**

| Route | Best For | Requirements | Setup Time | Jump To |
|---|---|---|---|---|
| **Route A: Official Signal + Self-Hosted STUN/TURN (Recommended)** | Use your own high-bandwidth VPS for relay without managing accounts, a domain, or TLS certs | 1 public VPS (no domain, no TLS cert) | **3 min** | [Section 2](#2-route-a-official-signal--your-own-stunturn-recommended) |
| **Route B: Full Self-Hosted Signal + STUN/TURN (Docker)** | Own accounts, device directory, and relays completely | 1 public VPS (domain or raw public IP) | **5–10 min** | [Section 3](#3-route-b-full-self-hosted-signal--stunturn-docker-compose) |
| **Route C: Native Binary + systemd (No Docker)** | Minimal servers or constrained environments | Linux release zip + `coturn` | **10 min** | [Section 6](#6-native-binary--systemd-deployment--faq) |

---

## 1. Firewall / Security Group Ports

| Port | Protocol | Purpose | Needed By |
|---|---|---|---|
| `3478` | `UDP + TCP` | `coturn` STUN probing & TURN relay | **Routes A / B / C (required)** |
| `49000-49500` | `UDP` | `coturn` media relay range (**missing this causes TURN timeouts**) | **Routes A / B / C (required)** |
| `443` (or `8443`) | `TCP` | Self-hosted `deskpeer-server` HTTPS + WebSocket | **Routes B / C only** |
| `80` | `TCP` | Let's Encrypt certificate issuance/renewal (including IP certs) | **Routes B / C (auto TLS)** |
| `3479` | `UDP` | `deskpeer-server` alternate STUN port (symmetric NAT stride probe) | Optional (Routes B / C) |
| `5349` | `TCP` | `turns://` TLS relay (strict corporate firewalls) | Optional |

---

## 2. Route A: Official Signal + Your Own STUN/TURN (Recommended)

**How it works**: Accounts, online presence, and WebSocket signaling stay on the official server. You deploy only `coturn` on your VPS and save its address & secret once in any DeskPeer client. The signaling server stores your secret encrypted at rest (**AES-256-GCM** bound to your user ID) and automatically mints 12-hour ephemeral TURN credentials for all your controllers and targets (Windows, macOS, Linux, headless Linux servers, Android, iOS) — **zero config changes needed on target machines**.

### Step 1: Start `coturn` on your VPS

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
cp turnserver.conf.example turnserver.conf
chmod 640 turnserver.conf

# Generate a 32-byte shared secret (keep it for Step 2)
openssl rand -hex 32
```

Edit 3 values in `turnserver.conf`:

```ini
# 1. Cloud VMs behind 1:1 NAT must use "PUBLIC_IP/PRIVATE_IP"; bare metal can use PUBLIC_IP only
relay-ip=10.0.0.10
external-ip=203.0.113.10/10.0.0.10

# 2. Paste the secret generated above
static-auth-secret=YOUR_32_BYTE_HEX_SECRET

# 3. Per-session cap in BYTES/sec (NOT bits/sec!)
#    4M -> 400000 | 10M -> 1000000 | 20M -> 2000000 | 200M -> 20000000
max-bps=20000000
```

Open `3478/udp,tcp` and `49000-49500/udp`, then start `coturn`:

```bash
docker compose -f docker-compose.turn-only.yml up -d
docker compose -f docker-compose.turn-only.yml logs --tail=30
```

### Step 2: Configure in any DeskPeer client

Open **Desktop / Android / iOS** (signed in) → **Settings → Custom STUN / TURN Relay**:

1. **Choose mode**:
   - **Custom only**: Replace server STUN/TURN completely so relay traffic uses only your servers;
   - **Merge with server**: Combine your nodes with server nodes for lowest-RTT auto selection or manual switching.
2. **Fill in your node**:
   - **TURN host or URLs**: Enter `203.0.113.10:3478` (or `turn.example.com:3478` — auto-expands to UDP+TCP `turn:` URLs, or enter explicit `turn:`/`turns:` URLs);
   - **Label** (optional): e.g. `HK 200M`;
   - **Bandwidth Mbps** (optional): Set ~80% of VPS bandwidth (e.g. `160` for 200 Mbps, `3` for 4 Mbps) so bitrate sliders and Agent caps scale dynamically;
   - **Auth**: Default **Shared Secret (coturn)** (`static-auth-secret`), or switch to **Username / Password** for static TURN providers;
   - **Custom STUN** (optional): Leave blank to auto-derive `stun:203.0.113.10:3478`.
3. Click **Save & Probe** — your `[Custom]` node appears in the **TURN relay node** list within seconds with live RTT, and immediately syncs to all your devices (up to 8 custom nodes supported; secrets are masked and preserved when editing labels or caps).

> Done! You can also use this same per-account Custom STUN/TURN UI on top of a self-hosted signaling server (Route B).

---

## 3. Route B: Full Self-Hosted Signal + STUN/TURN (Docker Compose)

Uses official multi-arch images (`ghcr.io/syngnat/deskpeer-server:latest`, `linux/amd64` + `linux/arm64`) alongside `coturn`:

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 640 server.env turnserver.conf
openssl rand -hex 32
```

### Configure `server.env`

```bash
# === Signaling control plane (behind Caddy/Nginx HTTPS reverse proxy on host) ===
DESKPEER_LISTEN=127.0.0.1:8080
DESKPEER_PUBLIC_URL=https://signal.example.com     # For IP-only use https://203.0.113.10
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
# Uncomment if fronted by Cloudflare orange-cloud proxy:
# DESKPEER_TRUST_CF_PROXY=1

DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1                       # Set to 0 after creating your accounts

# === STUN / TURN ===
DESKPEER_STUN_URLS=stun:stun.example.com:3478      # For IP-only use stun:203.0.113.10:3478
DESKPEER_STUN_ALT_LISTEN=:3479
DESKPEER_TURN_SECRET=YOUR_32_BYTE_HEX_SECRET
# Optional dedicated key for encrypting per-user custom ICE records (defaults to DESKPEER_TURN_SECRET)
# DESKPEER_DATA_KEY=ANOTHER_32_BYTE_HEX_KEY
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp
DESKPEER_TURN_LABELS=turn.example.com=Primary (20M)
DESKPEER_TURN_MAX_KBPS=turn.example.com=16000      # kbps (1000..1000000 = 1 Mbps..1 Gbps)
```

Configure `turnserver.conf` with the matching `static-auth-secret`, IPs, and `max-bps`, then start:

```bash
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz
# Expected: {"service":"deskpeer-server","status":"ok","version":"..."}
```

Continue to Section 4 to expose HTTPS.

---

## 4. HTTPS Front-End for Self-Hosted Signal (Choose 4A or 4B)

Production clients (including Android & iOS) require publicly trusted HTTPS for non-local control planes (plain `http://<PUBLIC_IP>` and self-signed certs are rejected).

### 4A. With a Domain (Simplest)

#### 1) DNS Rules (Vendor-Neutral)

- **`stun` and `turn` must resolve directly to your server's public IP** (`A` / `AAAA`) — **never put STUN/TURN behind an HTTP CDN, WAF, or L7 proxy**.
- **`signal` (HTTPS + WebSocket)** can resolve directly or sit behind a WebSocket-capable proxy/CDN with client IP forwarding.

**Direct-by-default DNS (Alibaba Cloud DNS, Tencent Cloud DNSPod, Route 53, etc.)**:

| Host | Type | Value | Notes |
|---|---|---|---|
| `signal` | `A` | `203.0.113.10` | Signaling (`https://signal.example.com`) |
| `stun` | `A` | `203.0.113.10` | Direct IP, no CDN |
| `turn` | `A` | `203.0.113.10` | Direct IP, no CDN |

**Cloudflare DNS**:

| Name | Type | Target | Proxy Status |
|---|---|---|---|
| `stun` / `turn` | `A` | `203.0.113.10` | **DNS only (grey cloud) — required** |
| `signal` | `A` | `203.0.113.10` | **DNS only (grey cloud)** recommended; orange cloud requires `DESKPEER_TRUST_CF_PROXY=1`, **SSL/TLS: Full (strict)**, and **WebSockets: On** |

#### 2) Reverse Proxy (Caddy 3-line auto HTTPS, or Nginx)

```caddyfile
signal.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

### 4B. Public IP Only (No Domain Required)

Issue a free **Let's Encrypt IP certificate** (`certbot >= 5.x`, `--preferred-profile shortlived`, 6-day auto-renewing cert) trusted by Windows, macOS, Linux, Android, and iOS.

1. **Change only 3 lines in `server.env`** to use your public IP (`203.0.113.10`):
   ```bash
   DESKPEER_PUBLIC_URL=https://203.0.113.10
   DESKPEER_STUN_URLS=stun:203.0.113.10:3478
   DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp
   ```
   Set `realm=203.0.113.10` in `turnserver.conf` (plain UDP/TCP `3478` is sufficient since WebRTC media is already DTLS-SRTP encrypted).
2. **Issue the IP certificate** (ports `80/tcp` and `443/tcp` open):
   ```bash
   sudo mkdir -p /var/www/acme
   sudo certbot certonly \
     --webroot -w /var/www/acme \
     --preferred-profile shortlived \
     --ip-address 203.0.113.10 \
     --cert-name 203.0.113.10 \
     --agree-tos --register-unsafely-without-email \
     --deploy-hook "systemctl reload nginx"
   sudo systemctl enable --now certbot-renew.timer
   ```
3. **Configure Nginx** (`/etc/nginx/conf.d/deskpeer-signal.conf`):
   ```nginx
   map $http_upgrade $connection_upgrade {
       default upgrade;
       ''      close;
   }

   server {
       listen 80 default_server;
       listen [::]:80 default_server;
       server_name _;
       location ^~ /.well-known/acme-challenge/ { root /var/www/acme; default_type text/plain; try_files $uri =404; }
       location / { return 308 https://203.0.113.10$request_uri; }
   }

   server {
       listen 443 ssl default_server;
       listen [::]:443 ssl default_server;
       http2 on;
       server_name _;

       ssl_certificate /etc/letsencrypt/live/203.0.113.10/fullchain.pem;
       ssl_certificate_key /etc/letsencrypt/live/203.0.113.10/privkey.pem;
       ssl_protocols TLSv1.2 TLSv1.3;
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
4. **Verify & connect**: `curl -fsS https://203.0.113.10/healthz`, then enter `https://signal.example.com` or `https://203.0.113.10` in **Settings → Signaling Server** on Desktop, Android, and iOS.

---

## 5. Multi-Node Heterogeneous TURN Pools (3M / 4M / 200M / 1G)

- **Route A (per-account)**: Add multiple nodes right in **Settings → Custom STUN / TURN Relay** (each node can have its own secret or static credentials and bandwidth cap).
- **Route B (server-wide)**: Launch `docker-compose.turn-only.yml` on each additional VPS using the same `static-auth-secret` and append them in `server.env`:

```bash
DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp,turn:203.0.113.20:3478?transport=udp,turn:203.0.113.30:3478?transport=udp
DESKPEER_TURN_LABELS=203.0.113.10=Node A (4M),203.0.113.20=Node B (3M),203.0.113.30=Node C (200M)
DESKPEER_TURN_MAX_KBPS=203.0.113.10=3200,203.0.113.20=2400,203.0.113.30=160000
```

Clients probe every node concurrently, pick the lowest-RTT path (preferring single-leg relay), cap 3M/4M relays cleanly without overwriting P2P preferences, and unlock full 100 Mbps / 120 FPS / Sharp Text 4:4:4 on 200M/1G relays.

---

## 6. Native Binary + systemd Deployment & FAQ

1. Download `deskpeer-server-<ver>-linux-<arch>.zip` from [GitHub Releases](https://github.com/Syngnat/deskpeer/releases/latest):
   ```bash
   sudo useradd --system --no-create-home --shell /usr/sbin/nologin deskpeer || true
   sudo install -m 0755 deskpeer-server /usr/local/bin/deskpeer-server
   sudo mkdir -p /etc/deskpeer /var/lib/deskpeer
   sudo chown deskpeer:deskpeer /var/lib/deskpeer
   ```
2. Place `server.env` in `/etc/deskpeer/server.env` (`chmod 0640`), install `coturn` with `turnserver.conf`, create `/etc/systemd/system/deskpeer-server.service` (`ExecStart=/usr/local/bin/deskpeer-server serve`, `EnvironmentFile=/etc/deskpeer/server.env`), and run `sudo systemctl enable --now deskpeer-server coturn`.

### FAQ

- **Is saving my `coturn` secret in Route A safe?**  
  Yes — the server encrypts your config at rest with AES-256-GCM (user-ID bound AAD), never returns secrets from `GET /api/v1/ice/custom` (`has_secret: true` only), and mints 12-hour ephemeral HMAC credentials on demand for your signed-in devices.
- **Port `3478` is open, why does TURN still time out?**  
  Usually `49000-49500/udp` is blocked by the cloud security group, or `external-ip=PUBLIC_IP/PRIVATE_IP` is missing on a NAT cloud VM.
- **Related docs**: [Docker Compose templates](../deploy/docker/README.md) · [Headless Linux Agent guide](agent.en.md) · [Architecture](architecture.md)
