# DeskPeer Docker 部署说明

[English](README.md) | **简体中文**

本目录提供两种 Docker Compose 模板：

| 场景 | 使用文件 | 适用需求 |
|---|---|---|
| **方案 A：仅部署自建 STUN/TURN**（推荐，最省事） | [`docker-compose.turn-only.yml`](docker-compose.turn-only.yml) | 账号与信令继续用官方服，只部署自己的高带宽 `coturn` 中继（免域名、免 HTTPS 证书） |
| **方案 B：完整自建 Signal + STUN/TURN** | [`docker-compose.yml`](docker-compose.yml) | 完全独立自建控制面与中继服务，使用官方多架构镜像 `ghcr.io/syngnat/deskpeer-server:latest`（`linux/amd64`、`linux/arm64`） |

---

## 方案 A：仅部署 `coturn`（搭配官方信令，3 分钟完成）

```bash
cd deploy/docker
cp turnserver.conf.example turnserver.conf
chmod 640 turnserver.conf
openssl rand -hex 32
```

1. 编辑 `turnserver.conf`：
   - 填写服务器公网 IP / 内网 IP（云主机 NAT 填 `external-ip=公网IP/内网IP`）；
   - 将上面生成的随机密钥填入 `static-auth-secret`；
   - 按机器带宽调整 `max-bps`（单位是 **bytes/sec**，如 `4M -> 400000`、`20M -> 2000000`、`200M -> 20000000`）。
2. 在防火墙/云安全组放行 `3478/udp`、`3478/tcp` 与 `49000-49500/udp`，然后启动：
   ```bash
   docker compose -f docker-compose.turn-only.yml up -d
   docker compose -f docker-compose.turn-only.yml logs -f
   ```
3. 打开桌面端 / Android / iOS 客户端 → **设置 → 自定义 STUN / TURN 中继**，选择「仅用自建」或「合并自建与服务端」，填入 `公网IP:3478`、刚才的 `static-auth-secret` 与带宽上限，点击 **保存并测速** 即可自动同步到名下所有控制端与被控端。

---

## 方案 B：完整自建 Signal + STUN/TURN

```bash
cd deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 640 server.env turnserver.conf
openssl rand -hex 32
```

1. 将生成的随机密钥同时填入 `server.env` 的 `DESKPEER_TURN_SECRET` 与 `turnserver.conf` 的 `static-auth-secret`。
2. 按实际域名或公网 IP、内网 IP 与带宽上限修改 `server.env`（`DESKPEER_TURN_MAX_KBPS` 单位 **kbps**）和 `turnserver.conf`（`max-bps` 单位 **bytes/sec**）。
3. 启动并验证：
   ```bash
   docker compose up -d
   docker compose ps
   curl -fsS http://127.0.0.1:8080/healthz
   ```
4. 按 [完整自部署指南](../../docs/self-hosting.md#4-为自建-signal-配置-https-入口二选一) 为 `127.0.0.1:8080` 配置 HTTPS + WebSocket 入口（支持有域名 Caddy/Nginx，或纯公网 IP 的 Let's Encrypt IP 证书）。

---

## 常用运维命令

```bash
# 查看运行日志
docker compose logs -f deskpeer-server coturn

# 关闭公开注册（DESKPEER_REGISTRATION_OPEN=0）时手动创建账号
docker compose exec deskpeer-server deskpeer-server admin create-user --email admin@example.com

# 拉取最新镜像并无感升级
docker compose pull && docker compose up -d
```

> **为什么 `coturn` 使用 `network_mode: host`？**  
> 避免 Docker 对 `49000-49500/udp` 逐端口创建用户态代理进程（会消耗大量内存并引入二次 NAT）。
