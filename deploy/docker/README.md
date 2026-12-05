# DeskPeer Docker Deployment

**English** | [简体中文](README.zh-CN.md)

This directory includes two Docker Compose templates:

| Option | Compose File | Best For |
|---|---|---|
| **Option A: TURN-only relay** (simplest) | [`docker-compose.turn-only.yml`](docker-compose.turn-only.yml) | Keep the official signaling server and run only your own high-bandwidth `coturn` relay (no domain or TLS certificate needed) |
| **Option B: Full self-hosted Signal + STUN/TURN** | [`docker-compose.yml`](docker-compose.yml) | Run your own control plane (`ghcr.io/syngnat/deskpeer-server:latest`, `linux/amd64` + `linux/arm64`) alongside `coturn` |

---

## Option A: TURN-only with Official Signaling (3 Minutes)

```bash
cd deploy/docker
cp turnserver.conf.example turnserver.conf
chmod 640 turnserver.conf
openssl rand -hex 32
```

1. Edit `turnserver.conf`: set `external-ip=PUBLIC_IP/PRIVATE_IP` (or `PUBLIC_IP` on bare metal), paste the generated secret into `static-auth-secret`, and tune `max-bps` (**bytes/sec**, e.g. `4M -> 400000`, `20M -> 2000000`, `200M -> 20000000`).
2. Open `3478/udp`, `3478/tcp`, and `49000-49500/udp` in your firewall/security group and start `coturn`:
   ```bash
   docker compose -f docker-compose.turn-only.yml up -d
   docker compose -f docker-compose.turn-only.yml logs -f
   ```
3. In any signed-in DeskPeer client (Desktop, Android, or iOS), open **Settings → Custom STUN / TURN Relay**, choose **Custom only** or **Merge with server**, enter `<PUBLIC_IP>:3478`, your `static-auth-secret`, and bandwidth cap, then click **Save & Probe**. It automatically syncs to all your controllers and target hosts.

---

## Option B: Full Self-Hosted Signal + STUN/TURN

```bash
cd deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 640 server.env turnserver.conf
openssl rand -hex 32
```

1. Put the generated secret in both `server.env` (`DESKPEER_TURN_SECRET`) and `turnserver.conf` (`static-auth-secret`).
2. Fill in your domain or public IP, private IP, and bandwidth caps in `server.env` (`DESKPEER_TURN_MAX_KBPS` in **kbps**) and `turnserver.conf` (`max-bps` in **bytes/sec**).
3. Launch and verify:
   ```bash
   docker compose up -d
   docker compose ps
   curl -fsS http://127.0.0.1:8080/healthz
   ```
4. Add HTTPS + WebSocket termination in front of `127.0.0.1:8080` (works with a domain via Caddy/Nginx or with a raw public IP via Let's Encrypt IP certificates — see [Self-Hosting Guide](../../docs/self-hosting.en.md)).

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
