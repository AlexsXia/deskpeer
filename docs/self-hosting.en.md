# DeskPeer Self-Hosting & Custom Relay Guide

**English** | [简体中文](self-hosting.md)

> **Pick one route below and jump straight to its section — no need to read everything sequentially.**

| Route | Best For | Requirements | Setup Time | Jump To |
|---|---|---|---|---|
| **Route A: Official Signal + Self-Hosted STUN/TURN (Recommended)** | Use your own high-bandwidth VPS for relay without managing accounts, a domain, or TLS certs | 1 public VPS (no domain, no TLS cert) | **3 min** | [Section 2](#2-route-a-official-signal--your-own-stunturn-recommended) |
| **Fallback: Single-Port Zero-UDP Virtual TURN-TCP/TLS Relay** | Locked security group, UDP blocked, or only 1 TCP port open (e.g. `443`/`8443`/`3478`) | **1 TCP port only** (0 UDP, no `coturn`, no private IP) | **1 min** | [Zero-UDP Fallback](#single-port-zero-udp-fallback-locked-security-group--1-tcp-port-only) |
| **Route B: Full Self-Hosted Signal + STUN/TURN (Docker)** | Own accounts, device directory, and relays completely | 1 public VPS (domain or raw public IP) | **5–10 min** | [Section 3](#3-route-b-full-self-hosted-signal--stunturn-docker-compose) |
| **Route C: Native Binary + systemd (No Docker)** | Minimal servers or constrained environments | Linux release zip + `coturn` | **10 min** | [Section 6](#6-native-binary--systemd-deployment--faq) |

---

## 1. Firewall / Security Group Ports

> **Open ports in BOTH places**: Allow the required ports on your **cloud provider security group / panel firewall** AND your **OS firewall (`ufw` / `firewalld`)**. Blocking either side causes timeouts.

| Port | Protocol | Purpose | Needed By |
|---|---|---|---|
| `3478` | `UDP + TCP` | `coturn` STUN probing & TURN relay (configurable in `turnserver.conf`) | **Routes A / B / C (required)** |
| `49000-49500` | `UDP` | `coturn` media relay range (**missing this causes TURN timeouts**; personal use only needs 10–20 ports) | **Routes A / B / C (required)** |
| `443` (or `8443`) | `TCP` | Self-hosted `deskpeer-server` HTTPS + WebSocket | **Routes B / C only** |
| `80` | `TCP` | Let's Encrypt certificate issuance/renewal (including IP certs) | **Routes B / C (auto TLS)** |
| `3479` | `UDP` | `deskpeer-server` alternate STUN port (symmetric NAT stride probe) | Optional (Routes B / C) |
| `5349` | `TCP` | `turns://` TLS relay (strict corporate firewalls) | Optional |

> **Can't edit the cloud security group / firewall?**
> 1. **Check first — don't assume ports are blocked**: Many VPS providers (especially overseas or pre-configured hosts) allow all inbound ports by default. Start `coturn` and click **Save & Probe** in the client to verify first.
> 2. **`3478` and `49000-49500` are NOT hardcoded**: If the server already has any open port range (e.g. `10000-10100` or `20000-20020`), edit `listening-port` + `min-port`/`max-port` in `turnserver.conf` to reuse those ports (enter `<YOUR_PUBLIC_IP>:<PORT>` in the client). Personal use (1–5 concurrent sessions) only needs **10–20 UDP ports** (e.g. `min-port=10001`, `max-port=10020`), not 500!
> 3. **If inbound UDP is completely locked down (e.g. only `443/tcp` or a single TCP port is open)**: Use DeskPeer's built-in [**Single-Port Zero-UDP Virtual TURN-TCP/TLS Fallback**](#single-port-zero-udp-fallback-locked-security-group--1-tcp-port-only) (`deskpeer-server relay` or `DESKPEER_TCP_RELAY_MUX=1`) — needs only **1 TCP port**, **0 UDP ports**, and **no `coturn`** to relay full WebRTC video and data!

### Bandwidth Unit Lookup Table

The three settings use different units (**bytes/sec** vs **kbps** vs **Mbps**). Use this lookup table so you never mix up orders of magnitude:

| VPS Bandwidth | `turnserver.conf` `max-bps` (**bytes/sec**) | `server.env` `DESKPEER_TURN_MAX_KBPS` (**kbps**, ~80%) | Client UI **Bandwidth Cap · Mbps** (~80%) |
|---|---|---|---|
| `3 Mbps` | `330000` | `2400` | `2` |
| `4 Mbps` | `400000` | `3200` | `3` |
| `10 Mbps` | `1000000` | `8000` | `8` |
| `20 Mbps` | `2000000` | `16000` | `16` |
| `100 Mbps` | `10000000` | `80000` | `80` |
| `200 Mbps` | `20000000` | `160000` | `160` |
| `1 Gbps` | `100000000` | `800000` | `800` |

---

## 2. Route A: Official Signal + Your Own STUN/TURN (Recommended)

**How it works**: Accounts, online presence, and WebSocket signaling stay on the official server. You deploy only `coturn` on your VPS and save its address & secret once in any DeskPeer client. The signaling server stores your secret encrypted at rest (**AES-256-GCM** bound to your user ID) and automatically mints 12-hour ephemeral TURN credentials for all your controllers and targets (Windows, macOS, Linux, headless Linux servers, Android, iOS) — **zero config changes needed on target machines**.

### Step 1: Generate `turnserver.conf` and start `coturn` on your VPS

#### Option 1: One-Command Setup Script `init-turn.sh` (Recommended)

Run `deploy/docker/init-turn.sh` on your VPS. It auto-detects **1:1 NAT cloud VMs** vs **direct public NIC VPSes**, generates a 32-byte random secret and container-readable `turnserver.conf`, auto-handles Docker 29+ (`DOCKER_API_VERSION=1.44` if needed), starts and verifies `coturn`, and prints the exact address, secret, and next steps to paste into DeskPeer:

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker

# Default port 3478 + 49000-49500/udp (10 Mbps template):
bash init-turn.sh

# Common optional flags:
# bash init-turn.sh --bandwidth 200                              # Auto-scales max-bps & client cap for 200 Mbps
# bash init-turn.sh --port 10000 --min-port 10001 --max-port 10020  # Reuse any already-open port slice
```

> Once it prints `✅ DeskPeer coturn 中继启动成功！` with your copy-paste config, jump straight to **Step 2** below.

#### Option 2: Manual Editing (Match Your VPS Network Type)

If editing `turnserver.conf` manually (start with `cp turnserver.conf.example turnserver.conf && chmod 644 turnserver.conf`):

- **Case A — Cloud VM behind 1:1 NAT** (Aliyun / Tencent / AWS / GCP / Oracle, where the NIC has a private IP mapped to an elastic public IP):
  ```ini
  relay-ip=<YOUR_PRIVATE_IP>
  external-ip=<YOUR_PUBLIC_IP>/<YOUR_PRIVATE_IP>
  ```
- **Case B — Direct public NIC VPS / bare metal** (Vultr / Hetzner / Bandwagon / RackNerd, where the NIC holds the public IP directly):
  ```ini
  relay-ip=<YOUR_PUBLIC_IP>
  external-ip=<YOUR_PUBLIC_IP>
  ```
  > **Warning**: On a direct public NIC VPS, **never** leave an unused `10.x` private IP in `relay-ip` or `coturn` will fail to bind the relay interface!
- Set the remaining two values:
  ```ini
  static-auth-secret=<SECRET_FROM_OPENSSL_RAND_HEX_32>
  max-bps=20000000   # bytes/sec — see Bandwidth Unit Lookup Table above
  ```

> **Permissions note**: `coturn/coturn:4.6-alpine` runs as non-root `nobody` (UID `65534`). Use `chmod 644 turnserver.conf` by default; on hardened multi-user hosts, run `sudo chown 65534:65534 turnserver.conf && sudo chmod 640 turnserver.conf`. Do **not** leave `chmod 640` owned by `root:root`, or the container fails to start with `Permission denied`.

Verify `3478/udp,tcp` and `49000-49500/udp` are open in both your cloud security group and OS firewall, then start `coturn`:

```bash
docker compose -f docker-compose.turn-only.yml up -d
docker compose -f docker-compose.turn-only.yml logs --tail=30
```

#### How to verify it's running

```bash
# 1) Confirm container status is Up (healthy) (not Restarting or Exited)
docker compose -f docker-compose.turn-only.yml ps

# 2) Confirm port 3478 is listening on both UDP and TCP
ss -tulnp | grep 3478
```

- **Expected logs**: `docker compose -f docker-compose.turn-only.yml logs --tail=30` prints a clear readiness and next-steps banner at the bottom:
  ```text
  ✅ DeskPeer coturn 中继启动成功！(READY on TCP+UDP :3478)
  接下来做什么 / Next Steps:
    1. 确认云安全组 & 系统防火墙已放行: 3478/UDP+TCP 与 49000-49500/UDP
    2. Open DeskPeer client -> Custom STUN / TURN Relay
    3. Enter <YOUR_PUBLIC_IP>:3478 + static-auth-secret -> Save & Probe
  ```
- **Reading `coturn` logs**: Earlier lines such as `INFO: Wait for relay ports initialization...` / `Total General servers` and `STUN CHANGE_REQUEST not supported` on single-IP VMs are completely normal (**not hung or broken**).

> **What to do next**: The relay server is ready — nothing more to run on the VPS. Jump straight to **Step 2** below: open any signed-in DeskPeer client, enter `<YOUR_PUBLIC_IP>:3478` + your `static-auth-secret`, and click **Save & Probe**.

### Step 2: Configure in any DeskPeer client

Open any signed-in DeskPeer client:
- **Desktop**: **Settings → Network & Window → Custom STUN / TURN Relay**
- **Android / iOS**: **Settings → Custom STUN / TURN Relay**

1. **Choose mode**:
   - **Custom only**: Replaces official relays — only your custom TURN nodes below are used;
   - **Merge with server**: Combines your custom TURN nodes with official relays and auto-picks the lowest latency (or lets you switch manually).
2. **Fill in the 2 required fields (+ 3 optional fields)**:
   - **TURN Server Address (Required)**: Enter `<YOUR_PUBLIC_IP>:3478` (or `turn.example.com:3478` — auto-generates UDP + TCP `turn:` URLs; explicit `turn:`/`turns:` URLs also work);
   - **Shared Secret (Required)**: Keep **Shared Secret (coturn)** selected and paste your `static-auth-secret` from Step 1 (or switch to **Username / Password** for static TURN providers and enter `Username (Required)` + `Password (Required)`);
   - **Node Name (Optional)**: e.g. `HK 200M`;
   - **Bandwidth Cap · Mbps (Optional)**: Set ~80% of VPS bandwidth per the [Bandwidth Unit Lookup Table](#bandwidth-unit-lookup-table) (e.g. `160` for 200 Mbps, or leave blank / `0` for unlimited);
   - **Custom STUN Address (Optional)**: Leave blank to auto-derive STUN from your TURN server above.
3. Click **Save & Probe** — your `[Custom]` node appears in the **TURN relay node** list within seconds with live RTT, and immediately syncs to all your devices (up to 8 custom nodes supported; secrets stay masked and preserved when editing labels or caps).

> Done! You can also use this same per-account Custom STUN/TURN UI on top of a self-hosted signaling server (Route B).

### Single-Port Zero-UDP Fallback (Locked Security Group / 1 TCP Port Only)

> **Trade-off note**: **UDP `coturn` above remains the primary choice for lowest latency and jitter resistance** whenever UDP ports can be opened. This built-in Zero-UDP virtual TURN-TCP/TLS relay is the fallback for locked-down security groups, corporate firewalls blocking UDP, or single-TCP-port servers: under packet loss, TCP head-of-line blocking can add more jitter than UDP, while preserving **full WebRTC E2E DTLS-SRTP encryption** and strict in-memory bus isolation (**zero SSRF and zero open-relay abuse by construction**).

#### Mode 1: Route A Standalone Single-Port Relay (ANY 1 TCP Port — No `coturn`, No UDP, No TLS Cert, No Private IP)

**Option A: One-command setup `init-turn.sh --tcp-only` (Recommended — auto-detects public IP, generates secret, verifies readiness)**

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
bash init-turn.sh --tcp-only --port 443   # Replace 443 with ANY open TCP port (e.g. 3478 / 8443 / 8080 / 10000)
```

**Option B: Zero-clone 1-command `docker run` (1-minute setup)**

```bash
SECRET="$(openssl rand -hex 32)"
PORT=3478   # Change to ANY single open TCP port on your server, e.g. 443 / 8443 / 8080 / 10000
docker run -d --name deskpeer-tcp-relay --restart unless-stopped \
  -p "${PORT}:3478/tcp" \
  -e "DESKPEER_TURN_SECRET=${SECRET}" \
  ghcr.io/syngnat/deskpeer-server:latest relay

docker logs --tail=20 deskpeer-tcp-relay
printf "\n=== Paste into DeskPeer Client (Settings -> Network & Window -> Custom STUN / TURN Relay) ===\n"
printf "TURN Server Address (Required): turn:<YOUR_PUBLIC_IP>:%s?transport=tcp\n" "$PORT"
printf "Shared Secret (Required):       %s\n" "$SECRET"
```

> The non-root container (`UID 10001`) always listens on unprivileged `:3478` (safe on all Linux kernels, rootless Docker, and Podman); just change host `PORT` (e.g. `PORT=443`) to publish on your open TCP port.

**Option C: Manual Docker Compose (`deploy/docker/docker-compose.tcp-relay.yml`)**

```bash
cd deskpeer/deploy/docker
cp tcp-relay.env.example tcp-relay.env && chmod 600 tcp-relay.env
# Set DESKPEER_TURN_SECRET (`openssl rand -hex 32`) in tcp-relay.env;
# to expose another host TCP port (e.g. 443 or 8443), change ONLY DESKPEER_TCP_RELAY_PORT (container stays on :3478)
DESKPEER_TCP_RELAY_PORT=3478 docker compose -f docker-compose.tcp-relay.yml up -d
docker compose -f docker-compose.tcp-relay.yml logs --tail=20
```

- **Verify startup**: logs print `READY: standalone zero-udp tcp relay listening` (`udp_ports_required=0`) followed by a clear **`✅ DeskPeer 单端口零 UDP 中继启动成功！(READY)` + Next Steps** banner.
- **Configure in client** (**Desktop**: **Settings → Network & Window → Custom STUN / TURN Relay**; **Mobile**: **Settings → Custom STUN / TURN Relay**):
  - **TURN Server Address (Required)**: Enter the explicit TCP URL **`turn:<YOUR_PUBLIC_IP>:<OPEN_TCP_PORT>?transport=tcp`** (or **`turns:<YOUR_DOMAIN>:443?transport=tcp`** if you mounted a TLS certificate via `DESKPEER_TCP_RELAY_TLS_CERT`/`KEY`);
  - **Shared Secret (Required)**: Paste `DESKPEER_TURN_SECRET`;
  - Click **Save & Probe** — works on Windows, macOS, Linux, Android, and iOS (including existing `v0.0.60+` clients with zero protocol changes!).

#### Mode 2: Route B All-in-One Single-Port `443/tcp` Mux (HTTPS + WebSocket + `turns://` on ONE Port)

If you self-host `deskpeer-server` on a server that exposes **only `443/tcp` (or `8443/tcp`)**, let `deskpeer-server serve` terminate TLS directly with `DESKPEER_TCP_RELAY_MUX=1` (bypassing Nginx/Caddy, since L7 HTTP reverse proxies cannot forward raw STUN/TURN framing). One TCP port then serves HTTPS REST API, WebSocket `/ws`, and `turns://` media relay simultaneously — **zero UDP ports, no `coturn`**:

```bash
# server.env (direct TLS + single-port mux; non-root container listens on 8443, host maps 443:8443)
DESKPEER_LISTEN=0.0.0.0:8443
DESKPEER_PUBLIC_URL=https://signal.example.com
DESKPEER_TLS_CERT=/etc/deskpeer/tls/fullchain.pem
DESKPEER_TLS_KEY=/etc/deskpeer/tls/privkey.pem
DESKPEER_TCP_RELAY_MUX=1
DESKPEER_TURN_SECRET=<SECRET_FROM_OPENSSL_RAND_HEX_32>
# Omit or comment out DESKPEER_TURN_URLS to auto-derive turns:signal.example.com:443?transport=tcp
```

In `deploy/docker/docker-compose.yml`, enable `"443:8443"` and the `./tls:/etc/deskpeer/tls:ro` mount (comment out `3479/udp`), then start only `deskpeer-server`:

```bash
docker compose up -d deskpeer-server
docker compose logs --tail=20 deskpeer-server
# Expected: READY: control plane + zero-udp tcp relay mux listening ... udp_ports_required=0
```

---

## 3. Route B: Full Self-Hosted Signal + STUN/TURN (Docker Compose)

Uses official multi-arch images (`ghcr.io/syngnat/deskpeer-server:latest`, `linux/amd64` + `linux/arm64`) alongside `coturn`:

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 600 server.env          # Read on host by docker compose
chmod 644 turnserver.conf     # Read inside container by nobody (UID 65534); or chown 65534:65534 + chmod 640

# Generate shared secret (use the exact same value in both files)
openssl rand -hex 32
```

### Configure `server.env`

```bash
# === Signaling control plane (behind host Caddy/Nginx HTTPS reverse proxy) ===
# Inside Docker, DESKPEER_LISTEN MUST be 0.0.0.0:8080 (host exposure is already
# restricted to 127.0.0.1:8080:8080 by docker-compose.yml).
# Only Section 6 native non-Docker systemd uses 127.0.0.1:8080!
DESKPEER_LISTEN=0.0.0.0:8080
DESKPEER_PUBLIC_URL=https://signal.example.com          # For IP-only use https://<YOUR_PUBLIC_IP>
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128,172.16.0.0/12
# Uncomment ONLY if fronted by Cloudflare orange-cloud proxy:
# DESKPEER_TRUST_CF_PROXY=1

DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1                            # Set to 0 after creating your accounts

# === STUN / TURN ===
DESKPEER_STUN_URLS=stun:stun.example.com:3478           # For IP-only use stun:<YOUR_PUBLIC_IP>:3478
DESKPEER_STUN_ALT_LISTEN=:3479
DESKPEER_TURN_SECRET=<SECRET_FROM_OPENSSL_RAND_HEX_32>  # MUST match static-auth-secret in turnserver.conf!
# Optional dedicated key for encrypting per-user custom ICE records (defaults to DESKPEER_TURN_SECRET)
# DESKPEER_DATA_KEY=<ANOTHER_32_BYTE_HEX_KEY>
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp
DESKPEER_TURN_LABELS=turn.example.com=Primary (20M)     # Host before "=" MUST match DESKPEER_TURN_URLS
DESKPEER_TURN_MAX_KBPS=turn.example.com=16000           # kbps — see Bandwidth Unit Lookup Table
```

> **Cross-file consistency check**:
> 1. `DESKPEER_TURN_SECRET` in `server.env` **must exactly match** `static-auth-secret` in `turnserver.conf`.
> 2. The host key before `=` in `DESKPEER_TURN_LABELS` and `DESKPEER_TURN_MAX_KBPS` **must match** the host in `DESKPEER_TURN_URLS`, or labels/caps will not bind to that node.

Configure `turnserver.conf` with matching `static-auth-secret`, IPs (Case A NAT vs Case B direct public NIC), and `max-bps`, then start:

```bash
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz
# Expected: {"service":"deskpeer-server","status":"ok","version":"..."}
```

Continue to Section 4 to expose HTTPS.

---

## 4. HTTPS Front-End for Self-Hosted Signal (Choose 4A or 4B)

Production clients (including Android & iOS) require publicly trusted HTTPS for non-local control planes (plain `http://<YOUR_PUBLIC_IP>` and self-signed certs are rejected).

### 4A. With a Domain (Simplest)

#### 1) DNS Rules (Vendor-Neutral)

- **`stun` and `turn` must resolve directly to your server's public IP** (`A` / `AAAA`) — **never put STUN/TURN behind an HTTP CDN, WAF, or L7 proxy**.
- **`signal` (HTTPS + WebSocket)** can resolve directly or sit behind a WebSocket-capable proxy/CDN with client IP forwarding.

**Direct-by-default DNS (Alibaba Cloud DNS, Tencent Cloud DNSPod, Route 53, etc.)**:

| Host | Type | Value | Notes |
|---|---|---|---|
| `signal` | `A` | `<YOUR_PUBLIC_IP>` | Signaling (`https://signal.example.com`) |
| `stun` | `A` | `<YOUR_PUBLIC_IP>` | Direct IP, no CDN |
| `turn` | `A` | `<YOUR_PUBLIC_IP>` | Direct IP, no CDN |

**Cloudflare DNS**:

| Name | Type | Target | Proxy Status |
|---|---|---|---|
| `stun` / `turn` | `A` | `<YOUR_PUBLIC_IP>` | **DNS only (grey cloud) — required** |
| `signal` | `A` | `<YOUR_PUBLIC_IP>` | **DNS only (grey cloud)** recommended; orange cloud requires `DESKPEER_TRUST_CF_PROXY=1`, **SSL/TLS: Full (strict)**, and **WebSockets: On** |

#### 2) Reverse Proxy (Caddy 3-line auto HTTPS, or Nginx)

```caddyfile
signal.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

> For Nginx, reuse the HTTPS server block in Section 4B below with your domain name and certificate paths.

---

### 4B. Public IP Only (No Domain Required)

Issue a free **Let's Encrypt IP certificate** (`certbot >= 5.1`, `--preferred-profile shortlived`, 6-day auto-renewing cert) trusted by Windows, macOS, Linux, Android, and iOS.

#### 1) Update ALL 5 lines in `server.env` plus `realm` in `turnserver.conf`

Replace the domain with `<YOUR_PUBLIC_IP>` across all 5 `server.env` lines so labels and bandwidth caps stay matched to `DESKPEER_TURN_URLS`:

```bash
DESKPEER_PUBLIC_URL=https://<YOUR_PUBLIC_IP>
DESKPEER_STUN_URLS=stun:<YOUR_PUBLIC_IP>:3478
DESKPEER_TURN_URLS=turn:<YOUR_PUBLIC_IP>:3478?transport=udp,turn:<YOUR_PUBLIC_IP>:3478?transport=tcp
DESKPEER_TURN_LABELS=<YOUR_PUBLIC_IP>=Primary (20M)
DESKPEER_TURN_MAX_KBPS=<YOUR_PUBLIC_IP>=16000
```

Set `realm=<YOUR_PUBLIC_IP>` in `turnserver.conf` and restart (`docker compose up -d`). Plain UDP/TCP `3478` is sufficient because WebRTC media is already end-to-end encrypted with DTLS-SRTP.

#### 2) Install Certbot `>= 5.1`

> **Important**: Ubuntu/Debian `apt` ships old Certbot 1.x/2.x which does **not** support `--ip-address`. Install Certbot `>= 5.1` via `snap` and check the version:

```bash
sudo apt remove -y certbot || true
sudo snap install --classic certbot
sudo ln -sf /snap/bin/certbot /usr/bin/certbot
certbot --version   # must be >= 5.1.0
```

#### 3) Issue over HTTP port 80 first, then enable HTTPS port 443

> Follow Steps 2a → 2b → 2c in order so Nginx does not fail to load missing certificate files before Certbot issues them. Ensure both `80/tcp` and `443/tcp` are open in your cloud security group and OS firewall.

- **Step 2a — Write a temporary HTTP-only (port 80) Nginx config and reload**:
  ```bash
  sudo mkdir -p /var/www/acme
  sudo tee /etc/nginx/conf.d/deskpeer-signal.conf >/dev/null <<'EOF'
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
          return 404;
      }
  }
  EOF
  sudo nginx -t && sudo systemctl reload nginx
  ```

- **Step 2b — Issue the Let's Encrypt IP certificate** (replace `<YOUR_PUBLIC_IP>`):
  ```bash
  sudo certbot certonly \
    --webroot -w /var/www/acme \
    --preferred-profile shortlived \
    --ip-address <YOUR_PUBLIC_IP> \
    --cert-name <YOUR_PUBLIC_IP> \
    --agree-tos --register-unsafely-without-email \
    --deploy-hook "systemctl reload nginx"
  ```
  > Snap-installed Certbot automatically enables `snap.certbot.renew.timer` (verify with `systemctl list-timers '*certbot*'`).

- **Step 2c — Replace `/etc/nginx/conf.d/deskpeer-signal.conf` with the full HTTP-redirect + HTTPS `443` config and reload** (replace `<YOUR_PUBLIC_IP>`):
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
      location / { return 308 https://<YOUR_PUBLIC_IP>$request_uri; }
  }

  server {
      listen 443 ssl default_server;
      listen [::]:443 ssl default_server;
      http2 on;
      server_name _;

      ssl_certificate /etc/letsencrypt/live/<YOUR_PUBLIC_IP>/fullchain.pem;
      ssl_certificate_key /etc/letsencrypt/live/<YOUR_PUBLIC_IP>/privkey.pem;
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
  ```bash
  sudo nginx -t && sudo systemctl reload nginx
  ```

### Verify and connect from clients

```bash
curl -fsS https://<YOUR_PUBLIC_IP>/healthz   # or https://signal.example.com/healthz
```

Enter your signaling URL (`https://signal.example.com` or `https://<YOUR_PUBLIC_IP>`) in DeskPeer:
- **Desktop**: **Settings → Network & Window → Signaling Server URL**
- **Android / iOS**: **Settings → Signaling Server URL**

> **Isolated accounts note**: Switching to a self-hosted signaling server uses that server's own independent SQLite account database — register or sign in with your private account on that server (official server accounts are not shared).

---

## 5. Multi-Node Heterogeneous TURN Pools (3M / 4M / 200M / 1G)

- **Route A (per-account)**: Add multiple nodes right in **Settings → Network & Window → Custom STUN / TURN Relay** (mobile: **Settings → Custom STUN / TURN Relay**); each node can have its own secret or static credentials and bandwidth cap.
- **Route B (server-wide)**: Launch `docker-compose.turn-only.yml` on each additional VPS using the same `static-auth-secret` and append them in `server.env`:

```bash
DESKPEER_TURN_URLS=turn:<NODE1_PUBLIC_IP>:3478?transport=udp,turn:<NODE1_PUBLIC_IP>:3478?transport=tcp,turn:<NODE2_PUBLIC_IP>:3478?transport=udp,turn:<NODE3_PUBLIC_IP>:3478?transport=udp
DESKPEER_TURN_LABELS=<NODE1_PUBLIC_IP>=Node A (4M),<NODE2_PUBLIC_IP>=Node B (3M),<NODE3_PUBLIC_IP>=Node C (200M)
DESKPEER_TURN_MAX_KBPS=<NODE1_PUBLIC_IP>=3200,<NODE2_PUBLIC_IP>=2400,<NODE3_PUBLIC_IP>=160000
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
2. Place `server.env` in `/etc/deskpeer/server.env` (`sudo chown root:deskpeer /etc/deskpeer/server.env && sudo chmod 0640 /etc/deskpeer/server.env`). **For native non-Docker host deployments, set these two lines to loopback-only**:
   ```bash
   DESKPEER_LISTEN=127.0.0.1:8080
   DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
   ```
   Install `coturn` with `turnserver.conf`, create `/etc/systemd/system/deskpeer-server.service` (`ExecStart=/usr/local/bin/deskpeer-server serve`, `EnvironmentFile=/etc/deskpeer/server.env`), and run `sudo systemctl enable --now deskpeer-server coturn`.

### FAQ

- **`coturn` container crash-loops with `Permission denied` on `/etc/coturn/turnserver.conf`?**  
  `coturn/coturn:4.6-alpine` runs as non-root `nobody` (UID `65534`). If `turnserver.conf` is `chmod 640` and owned by `root:root`, `coturn` cannot read it. Run `chmod 644 turnserver.conf` (or `sudo chown 65534:65534 turnserver.conf && sudo chmod 640 turnserver.conf` on hardened multi-user hosts) and restart with `docker compose restart coturn`.
- **`docker compose` fails with `Error response from daemon: client version 1.43 is too old. Minimum supported API version is 1.44, please upgrade your client to a newer version`?**  
  **Why**: Docker Engine 29+ raised its minimum supported API version to `1.44`, while an older `docker-compose-plugin` / `docker-ce-cli` still sends `1.43` (common on hosts like Aliyun ECS after a daemon upgrade).
  - **Fastest 1-line fix**: prefix the command with `DOCKER_API_VERSION=1.44` (works for `logs`/`ps`/`down` and full `docker compose up -d` too):
    ```bash
    DOCKER_API_VERSION=1.44 docker compose -f docker-compose.turn-only.yml up -d
    ```
  - **Permanent fix** (upgrade the CLI and Compose plugin):
    ```bash
    # Ubuntu / Debian
    sudo apt-get update && sudo apt-get install -y docker-ce-cli docker-compose-plugin
    # Alibaba Cloud Linux / CentOS / Rocky
    sudo yum update -y docker-ce-cli docker-compose-plugin
    ```
  - **Optional zero-compose `docker run` equivalent** for standalone `coturn` (run inside `deploy/docker`):
    ```bash
    docker run -d --name deskpeer-coturn --restart unless-stopped --network host \
      -v "$(pwd)/turnserver.conf:/etc/coturn/turnserver.conf:ro" \
      coturn/coturn:4.6-alpine -c /etc/coturn/turnserver.conf
    ```
- **Is saving my `coturn` secret in Route A safe?**  
  Yes — the server encrypts your config at rest with AES-256-GCM (user-ID bound AAD), never returns secrets from `GET /api/v1/ice/custom` (`has_secret: true` only), and mints 12-hour ephemeral HMAC credentials on demand for your signed-in devices.
- **Port `3478` is open — why does TURN still time out?**  
  Check in order: (1) `49000-49500/udp` is blocked in either your cloud security group or OS firewall (`ufw`/`firewalld`); (2) `external-ip=<YOUR_PUBLIC_IP>/<YOUR_PRIVATE_IP>` is missing on a 1:1 NAT cloud VM; or (3) a nonexistent `10.x` IP was left in `relay-ip` on a direct public NIC VPS.
- **I can't edit the cloud security group / firewall (shared or provided server) — what can I do?**  
  First test as-is (many VPSes allow all ports by default — start `coturn` and click **Save & Probe**). Second, `3478` and `49000-49500` are not hardcoded: change `listening-port` and `min-port`/`max-port` in `turnserver.conf` to reuse any already-open port range (personal use only needs 10–20 UDP ports; enter `<YOUR_PUBLIC_IP>:<PORT>` in the client). **Third, if inbound UDP is completely blocked (only 1 TCP port such as `443`/`8443`/`3478` is open)**, switch to the built-in [**Single-Port Zero-UDP Virtual TURN-TCP/TLS Fallback**](#single-port-zero-udp-fallback-locked-security-group--1-tcp-port-only) (`deskpeer-server relay` or `DESKPEER_TCP_RELAY_MUX=1`) — zero UDP ports and no `coturn` needed!
- **Related docs**: [Docker Compose templates](../deploy/docker/README.md) · [Headless Linux Agent guide](agent.en.md) · [Architecture](architecture.md)
