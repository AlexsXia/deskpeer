# DeskPeer Server Docker Deployment (Signal + STUN/TURN)

**English** | [简体中文](README.zh-CN.md)

This directory provides a ready-to-run Docker Compose stack for `deskpeer-server` and `coturn`. Official multi-arch images (`linux/amd64`, `linux/arm64`) are published to GHCR on every release:

```text
ghcr.io/syngnat/deskpeer-server:latest
ghcr.io/syngnat/deskpeer-server:v0.0.55
```

## Quick Start

```bash
cd deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 640 server.env turnserver.conf
```

1. Generate a 32-byte shared secret and set it in both `server.env` (`DESKPEER_TURN_SECRET`) and `turnserver.conf` (`static-auth-secret`):
   ```bash
   openssl rand -hex 32
   ```
2. Update your public IP, private IP, optional domain, and bandwidth caps in `server.env` (`DESKPEER_TURN_MAX_KBPS` in **kbps**) and `turnserver.conf` (`max-bps` in **bytes/sec**).
3. Start both containers:
   ```bash
   docker compose up -d
   docker compose ps
   curl -fsS http://127.0.0.1:8080/healthz
   ```
4. Terminate HTTPS + WebSockets in front of `127.0.0.1:8080` with Nginx or Caddy (works with either a domain or a Let's Encrypt IP certificate; see [Self-Hosting Guide](../../docs/self-hosting.en.md)), or expose `8443:8443` directly with mounted TLS certificates.

## Operations

```bash
# Follow logs
docker compose logs -f deskpeer-server coturn

# Pre-create a user (when DESKPEER_REGISTRATION_OPEN=0)
docker compose exec deskpeer-server deskpeer-server admin create-user --email admin@example.com

# Upgrade to the latest release
docker compose pull && docker compose up -d
```

> **Note**: `coturn` uses `network_mode: host` so the `49000-49500/udp` relay range avoids Docker userland-proxy overhead and double NAT. Open `3478/udp,tcp`, `49000-49500/udp`, and optional `3479/udp` in your host firewall / cloud security group.
