# DeskPeer Docker Deployment

**English** | [简体中文](README.zh-CN.md)

This directory includes three Docker Compose templates:

| Option | Compose File | Best For |
|---|---|---|
| **Option A: TURN-only relay** (simplest) | [`docker-compose.turn-only.yml`](docker-compose.turn-only.yml) | Keep the official signaling server and run only your own high-bandwidth `coturn` relay (no domain or TLS certificate needed) |
| **Option A-TCP: Single-Port Zero-UDP Virtual TURN-TCP/TLS Relay** (locked firewall fallback) | [`docker-compose.tcp-relay.yml`](docker-compose.tcp-relay.yml) | Locked security group / UDP blocked — needs **only 1 TCP port** (0 UDP, no `coturn`, no private IP) |
| **Option B: Full self-hosted Signal + STUN/TURN** | [`docker-compose.yml`](docker-compose.yml) | Run your own control plane (`ghcr.io/syngnat/deskpeer-server:latest`, `linux/amd64` + `linux/arm64`) alongside `coturn` (or single-port `443/tcp` mux via `DESKPEER_TCP_RELAY_MUX=1`) |

> **Firewall reminder**: Open the required ports on **BOTH** your cloud provider security group **AND** your OS firewall (`ufw` / `firewalld`). **Can't edit the cloud security group?** Try starting `coturn` and clicking **Save & Probe** first (many VPSes allow all ports by default); `3478` and `49000-49500` are not hardcoded — change `listening-port` + `min-port`/`max-port` in `turnserver.conf` to reuse any already-open range (personal use only needs 10–20 UDP ports); **if inbound UDP is completely blocked (only 1 TCP port like `443`/`8443`/`3478` open)**, jump to [**Option A-TCP: Single-Port Zero-UDP Fallback**](#option-a-tcp-single-port-zero-udp-fallback-locked-security-group--1-tcp-port-only) below (0 UDP ports, no `coturn`)!

---

## Option A: TURN-only with Official Signaling (3 Minutes)

### Method 1: One-Command Setup Script `init-turn.sh` (Recommended)

Auto-detects 1:1 NAT cloud VMs (`external-ip=<PUBLIC_IP>/<PRIVATE_IP>`) vs direct public NIC VPSes (`external-ip=<PUBLIC_IP>`), generates a random secret and container-readable `turnserver.conf`, auto-handles Docker 29+, starts and verifies `coturn`, and prints the exact copy-paste client config and next steps:

```bash
cd deploy/docker
bash init-turn.sh                 # Default 3478 + 49000-49500/udp
# Optional flags: bash init-turn.sh --bandwidth 200
#                 bash init-turn.sh --port 10000 --min-port 10001 --max-port 10020
```

> **Permissions note**: `coturn/coturn:4.6-alpine` runs as non-root `nobody` (UID `65534`). Do **not** leave `chmod 640 turnserver.conf` owned by `root:root` or the container will fail with `Permission denied`. On hardened multi-user hosts, run `sudo chown 65534:65534 turnserver.conf && sudo chmod 640 turnserver.conf`.

### Method 2: Manual Editing & Bandwidth Cap

If editing `turnserver.conf` manually:
- **Case A (Cloud VM behind 1:1 NAT: Aliyun / Tencent / AWS / GCP / Oracle)**: set `relay-ip=<YOUR_PRIVATE_IP>` and `external-ip=<YOUR_PUBLIC_IP>/<YOUR_PRIVATE_IP>`.
- **Case B (Direct public NIC VPS / bare metal: Vultr / Hetzner / Bandwagon / RackNerd)**: set `relay-ip=<YOUR_PUBLIC_IP>` and `external-ip=<YOUR_PUBLIC_IP>` (never leave an unused `10.x` private IP in `relay-ip`).
- Tune `max-bps` (**bytes/sec**, not bits/sec or kbps): `3M -> 330000`, `4M -> 400000`, `10M -> 1000000`, `20M -> 2000000`, `100M -> 10000000`, `200M -> 20000000`, `1G -> 100000000`.

### Start and Configure in Client

1. Open `3478/udp`, `3478/tcp`, and `49000-49500/udp` in both your cloud security group and OS firewall, then start `coturn`:
   ```bash
   docker compose -f docker-compose.turn-only.yml up -d
   docker compose -f docker-compose.turn-only.yml logs --tail=30
   ```
   **How to verify it's running:**
   ```bash
   docker compose -f docker-compose.turn-only.yml ps   # Status is Up (healthy)
   ss -tulnp | grep 3478                               # Shows 3478 listening on both UDP & TCP
   ```
   - The bottom of `logs` prints a clear `✅ DeskPeer coturn 中继启动成功！(READY on TCP+UDP :3478)` + **Next Steps** banner (earlier `Wait for relay ports initialization...` / `STUN CHANGE_REQUEST not supported` lines are normal and harmless).
   - **What to do next**: Server setup is done — proceed directly to Step 2 below, enter `<YOUR_PUBLIC_IP>:3478` + your shared secret in the DeskPeer client, and click **Save & Probe**.
2. Open any signed-in DeskPeer client (**Desktop**: **Settings → Network & Window → Custom STUN / TURN Relay**; **Mobile**: **Settings → Custom STUN / TURN Relay**), choose **Custom only** or **Merge with server**, fill in the **2 required fields** (`TURN Server Address (Required)` = `<YOUR_PUBLIC_IP>:3478` and `Shared Secret (Required)`) plus optional Node Name / Bandwidth Cap Mbps, and click **Save & Probe**. It automatically syncs to all your controllers and target hosts.

---

## Option A-TCP: Single-Port Zero-UDP Fallback (Locked Security Group / 1 TCP Port Only)

> **Trade-off**: UDP `coturn` above remains preferred for lowest latency and jitter resistance when UDP is available; this built-in virtual TURN-TCP/TLS relay is the zero-UDP fallback (TCP head-of-line blocking under packet loss can add jitter vs UDP), keeping full WebRTC E2E DTLS-SRTP encryption, zero SSRF, and full compatibility across Windows/macOS/Linux/Android/iOS (including existing `v0.0.60+` clients).

- **Mode 1 (Standalone single-port relay — ANY 1 TCP port, no `coturn`, no UDP, no TLS cert, no private IP)**:
  ```bash
  # Method 1 (Recommended): 1-command setup script (replace 443 with any open TCP port)
  cd deploy/docker
  bash init-turn.sh --tcp-only --port 443

  # Method 2 (Zero-clone): 1-command docker run (set PORT to any open host TCP port; container stays on unprivileged 3478)
  SECRET="$(openssl rand -hex 32)"
  PORT=3478
  docker run -d --name deskpeer-tcp-relay --restart unless-stopped \
    -p "${PORT}:3478/tcp" \
    -e "DESKPEER_TURN_SECRET=${SECRET}" \
    ghcr.io/syngnat/deskpeer-server:latest relay
  docker logs --tail=20 deskpeer-tcp-relay   # Look for ✅ READY / udp_ports_required=0
  ```
  In DeskPeer (**Custom STUN / TURN Relay**), enter **`turn:<YOUR_PUBLIC_IP>:<OPEN_TCP_PORT>?transport=tcp`** (or **`turns:<YOUR_DOMAIN>:443?transport=tcp`** if TLS certs are mounted) + the shared secret and click **Save & Probe**.
- **Mode 2 (Option B all-in-one single-port `443/tcp` mux)**: enable direct TLS in `server.env` (non-root container listens on `DESKPEER_LISTEN=0.0.0.0:8443`, `DESKPEER_PUBLIC_URL=https://signal.example.com` + `DESKPEER_TLS_CERT`/`KEY`) plus `DESKPEER_TCP_RELAY_MUX=1` (comment out `DESKPEER_TURN_URLS` to auto-derive `turns://<domain>:443?transport=tcp`), uncomment `"443:8443"` and `./tls` in `docker-compose.yml`, and run `docker compose up -d deskpeer-server` only — **ONE `443/tcp` port** serves HTTPS REST + WebSocket `/ws` + `turns://` media relay with zero UDP and no `coturn` (full details in [Self-Hosting Guide](../../docs/self-hosting.en.md#single-port-zero-udp-fallback-locked-security-group--1-tcp-port-only)).

---

## Option B: Full Self-Hosted Signal + STUN/TURN

```bash
cd deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 600 server.env
chmod 644 turnserver.conf
openssl rand -hex 32
```

1. **Keep both files aligned**:
   - `DESKPEER_TURN_SECRET` in `server.env` **must match** `static-auth-secret` in `turnserver.conf`;
   - The host key before `=` in `DESKPEER_TURN_LABELS` and `DESKPEER_TURN_MAX_KBPS` **must match** the host in `DESKPEER_TURN_URLS`;
   - Inside Docker, keep `DESKPEER_LISTEN=0.0.0.0:8080` (`docker-compose.yml` already restricts host publishing to `127.0.0.1:8080:8080`) and `DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128,172.16.0.0/12`.
2. Match `DESKPEER_TURN_MAX_KBPS` (**kbps**, ~80% of VPS bandwidth) in `server.env` and `max-bps` (**bytes/sec**) in `turnserver.conf` using the [Bandwidth Unit Lookup Table](../../docs/self-hosting.en.md#bandwidth-unit-lookup-table).
3. Launch and verify:
   ```bash
   docker compose up -d
   docker compose ps
   curl -fsS http://127.0.0.1:8080/healthz
   ```
4. Add HTTPS + WebSocket termination in front of `127.0.0.1:8080` (works with a domain via Caddy/Nginx or with a raw public IP via Let's Encrypt IP certificates — see [Self-Hosting Guide](../../docs/self-hosting.en.md#4-https-front-end-for-self-hosted-signal-choose-4a-or-4b)).

---

## Operations

```bash
# Follow logs
docker compose logs -f deskpeer-server coturn

# Create a user manually when DESKPEER_REGISTRATION_OPEN=0
docker compose exec deskpeer-server deskpeer-server admin create-user --email admin@example.com

# Upgrade to the latest release
docker compose pull && docker compose up -d
```

> **Why `network_mode: host` for `coturn`?**  
> Mapping 500+ UDP ports (`49000-49500/udp`) through Docker's userland proxy consumes excessive memory and adds double NAT. Host networking avoids both.

---

## Troubleshooting

- **`Error response from daemon: client version 1.43 is too old. Minimum supported API version is 1.44, please upgrade your client to a newer version`**: Docker Engine 29+ raised its minimum API version to `1.44`, while an older `docker-compose-plugin` / `docker-ce-cli` still sends `1.43`.
  - **Fastest 1-line fix**: `DOCKER_API_VERSION=1.44 docker compose -f docker-compose.turn-only.yml up -d`
  - **Permanent fix**: run `sudo apt-get update && sudo apt-get install -y docker-ce-cli docker-compose-plugin` (Ubuntu/Debian) or `sudo yum update -y docker-ce-cli docker-compose-plugin` (Alibaba Cloud Linux/CentOS/Rocky).
  - **Optional zero-compose `docker run` equivalent for standalone `coturn`** (from `deploy/docker`):
    ```bash
    docker run -d --name deskpeer-coturn --restart unless-stopped --network host \
      -v "$(pwd)/turnserver.conf:/etc/coturn/turnserver.conf:ro" \
      coturn/coturn:4.6-alpine -c /etc/coturn/turnserver.conf
    ```
