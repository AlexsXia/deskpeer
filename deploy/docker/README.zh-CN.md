# DeskPeer Server Docker 部署（Signal + STUN/TURN）

[English](README.md) | **简体中文**

本目录提供一键部署 `deskpeer-server` 与 `coturn` 的 Docker Compose 模板，官方多架构镜像（`linux/amd64`、`linux/arm64`）随每次正式版本自动发布到 GHCR：

```text
ghcr.io/syngnat/deskpeer-server:latest
ghcr.io/syngnat/deskpeer-server:v0.0.55
```

## 快速启动

```bash
cd deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 640 server.env turnserver.conf
```

1. 生成共享密钥并同时填入 `server.env` 的 `DESKPEER_TURN_SECRET` 与 `turnserver.conf` 的 `static-auth-secret`：
   ```bash
   openssl rand -hex 32
   ```
2. 按实际公网 IP / 内网 IP / 域名修改 `server.env` 与 `turnserver.conf`（`max-bps` 单位为 **bytes/sec**，`DESKPEER_TURN_MAX_KBPS` 单位为 **kbps**）。
3. 启动服务：
   ```bash
   docker compose up -d
   docker compose ps
   curl -fsS http://127.0.0.1:8080/healthz
   ```
4. 在宿主机用 Nginx / Caddy 为 `127.0.0.1:8080` 提供 HTTPS + WebSocket 反代（有域名或无域名申请 Let's Encrypt IP 证书均可，详见 [通用自部署指南](../../docs/self-hosting.md)）；若不想用反代，也可以直接在 `docker-compose.yml` 中映射 `8443:8443` 并挂载证书到 `/etc/deskpeer/tls`。

## 常用运维命令

```bash
# 查看日志
docker compose logs -f deskpeer-server coturn

# 预建账号（当 DESKPEER_REGISTRATION_OPEN=0 时）
docker compose exec deskpeer-server deskpeer-server admin create-user --email admin@example.com

# 升级到最新版本
docker compose pull && docker compose up -d
```

> **提示**：`coturn` 默认采用 `network_mode: host`，避免 Docker 逐端口映射 `49000-49500/udp` 带来大量内存占用与 NAT 异常；请确保宿主机防火墙和云安全组放行 `3478/udp,tcp`、`49000-49500/udp` 及可选 `3479/udp`。
