# DeskPeer Docker 部署说明

[English](README.md) | **简体中文**

本目录提供三种 Docker Compose 模板：

| 场景 | 使用文件 | 适用需求 |
|---|---|---|
| **方案 A：仅部署自建 STUN/TURN**（推荐，最省事） | [`docker-compose.turn-only.yml`](docker-compose.turn-only.yml) | 账号与信令继续用官方服，只部署自己的高带宽 `coturn` 中继（免域名、免 HTTPS 证书） |
| **方案 A-TCP：单端口零 UDP 虚拟 TURN-TCP/TLS 中继**（安全组受限兜底） | [`docker-compose.tcp-relay.yml`](docker-compose.tcp-relay.yml) | 安全组控不了或封禁 UDP，仅开放 **1 个 TCP 端口**（零 UDP、免 `coturn`、免填内网 IP） |
| **方案 B：完整自建 Signal + STUN/TURN** | [`docker-compose.yml`](docker-compose.yml) | 完全独立自建控制面与中继服务（也支持 `DESKPEER_TCP_RELAY_MUX=1` 单端口 `443/tcp` 复用），官方多架构镜像 `ghcr.io/syngnat/deskpeer-server:latest`（`linux/amd64`、`linux/arm64`） |

> **防火墙提醒**：以下所有端口均须在 **云厂商安全组** 与 **宿主机系统防火墙（`ufw` / `firewalld`）** 两处同时放行。若**无法修改云安全组**：可先直接启动 `coturn` 并在客户端点击 **保存并测速** 实测（许多 VPS 默认全放行）；`3478` 与 `49000-49500` 并非写死，可在 `turnserver.conf` 改 `listening-port` + `min-port`/`max-port` 复用任意已开放端口段（个人 1–5 会话只需 10–20 个 UDP 端口）；**若入站 UDP 完全被封（只剩 1 个 TCP 端口如 `443`/`8443`/`3478`）**，直接使用下方 [**方案 A-TCP：单端口零 UDP 兜底方案**](#方案-a-tcp单端口零-udp-兜底方案安全组控不了--仅开放-1-个-tcp-端口)（零 UDP、免 `coturn`）！

---

## 方案 A：仅部署 `coturn`（搭配官方信令，3 分钟完成）

### 方式 1：一键自动配置并启动 `init-turn.sh`（推荐）

自动识别云主机 1:1 NAT（`external-ip=<公网IP>/<内网IP>`）与独立公网网卡 VPS（`external-ip=<公网IP>`），生成随机密钥与权限正确的 `turnserver.conf`，自动兼容 Docker 29+，启动容器校验健康并打印完整可复制的客户端配置与下一步引导：

```bash
cd deploy/docker
bash init-turn.sh                 # 默认 3478 + 49000-49500/udp
# 可选参数：bash init-turn.sh --bandwidth 200
#           bash init-turn.sh --port 10000 --min-port 10001 --max-port 10020
```

> **权限说明**：`coturn/coturn:4.6-alpine` 容器以非 root 用户 `nobody`（UID `65534`）运行，切勿对 `root:root` 属主的 `turnserver.conf` 执行 `chmod 640`（会导致容器报 `Permission denied`）。多用户主机若需收紧权限，可执行 `sudo chown 65534:65534 turnserver.conf && sudo chmod 640 turnserver.conf`。

### 方式 2：手动编辑与带宽调整

如需手改 `turnserver.conf`：
- **情况 A（1:1 NAT 云主机：阿里云 / 腾讯云 / AWS / GCP / Oracle）**：`relay-ip=<你的内网IP>`、`external-ip=<你的公网IP>/<你的内网IP>`；
- **情况 B（独立公网网卡 VPS / 裸金属：Vultr / Hetzner / 搬瓦工 / RackNerd）**：`relay-ip=<你的公网IP>`、`external-ip=<你的公网IP>`（切勿在 `relay-ip` 中残留 `10.x` 私有 IP）；
- 按机器带宽调整 `max-bps`（单位为 **bytes/sec**，不是 bps/kbps）：`3M -> 330000`、`4M -> 400000`、`10M -> 1000000`、`20M -> 2000000`、`100M -> 10000000`、`200M -> 20000000`、`1G -> 100000000`。

### 启动并填入客户端

1. 在云安全组与系统防火墙同时放行 `3478/udp`、`3478/tcp` 与 `49000-49500/udp`，启动容器：
   ```bash
   docker compose -f docker-compose.turn-only.yml up -d
   docker compose -f docker-compose.turn-only.yml logs --tail=30
   ```
   **怎么确认启动成功？**
   ```bash
   docker compose -f docker-compose.turn-only.yml ps   # 状态显示 Up (healthy)
   ss -tulnp | grep 3478                               # 同时出现 udp 和 tcp 监听 3478
   ```
   - `logs` 底部会直接打印 `✅ DeskPeer coturn 中继启动成功！(READY on TCP+UDP :3478)` + **接下来做什么** 引导卡片（上方 `Wait for relay ports initialization...` / `STUN CHANGE_REQUEST not supported` 均正常无害）。
   - **下一步该做什么**：服务端已完成，直接执行下方第 2 步，在 DeskPeer 客户端填入 `<你的公网IP>:3478` 与共享密钥并点击 **保存并测速**！
2. 打开客户端（桌面端：**设置 → 网络与窗口 → 自定义 STUN / TURN 中继**；移动端：**设置 → 自定义 STUN / TURN 中继**），选择「仅用自建」或「合并自建与服务端」，填入 **2 项必填**（`TURN 服务器地址（必填）` = `<你的公网IP>:3478`、`共享密钥（必填）`）与可选的节点名称 / 带宽上限 Mbps，点击 **保存并测速** 即可自动同步至名下全部控制端与被控端。

---

## 方案 A-TCP：单端口零 UDP 兜底方案（安全组控不了 / 仅开放 1 个 TCP 端口）

> **取舍说明**：能开 UDP 时仍优先使用上方 `coturn`（延迟更低、抗丢包抖动更好）；本方案是零 UDP 兜底（丢包时 TCP 队头阻塞可能略增抖动），但保持完整 WebRTC 端到端 DTLS-SRTP 加密与零 SSRF，且兼容 Windows/macOS/Linux/Android/iOS（含 `v0.0.60+` 客户端）。

- **模式 1（独立单端口中继 — 任意 1 个 TCP 端口，免 `coturn`、免 UDP、免证书、免填内网 IP）**：
  ```bash
  # 方式 1（推荐）：一键脚本自动生成密钥并校验就绪（443 可改任意已开放 TCP 端口）
  cd deploy/docker
  bash init-turn.sh --tcp-only --port 443

  # 方式 2（免克隆仓库）：一行 docker run（改 PORT 为任意已开放宿主机 TCP 端口；容器内固定非特权 3478）
  SECRET="$(openssl rand -hex 32)"
  PORT=3478
  docker run -d --name deskpeer-tcp-relay --restart unless-stopped \
    -p "${PORT}:3478/tcp" \
    -e "DESKPEER_TURN_SECRET=${SECRET}" \
    ghcr.io/syngnat/deskpeer-server:latest relay
  docker logs --tail=20 deskpeer-tcp-relay   # 看到 ✅ 启动成功 / READY: ... udp_ports_required=0 即就绪
  ```
  客户端 **自定义 STUN / TURN 中继** 填入 **`turn:<你的公网IP>:<开放的TCP端口>?transport=tcp`**（配置了 TLS 证书则填 **`turns:<你的域名>:443?transport=tcp`**）+ 共享密钥，点击 **保存并测速** 即可。
- **模式 2（方案 B 一体化单端口 `443/tcp` 复用）**：在 `server.env` 启用直连 TLS（非 root 容器内监听 `DESKPEER_LISTEN=0.0.0.0:8443`，`DESKPEER_PUBLIC_URL=https://signal.example.com` + `DESKPEER_TLS_CERT`/`KEY`）与 `DESKPEER_TCP_RELAY_MUX=1`（注释掉 `DESKPEER_TURN_URLS` 自动派生 `turns://<域名>:443?transport=tcp`），在 `docker-compose.yml` 取消 `"443:8443"` 与 `./tls` 注释并仅运行 `docker compose up -d deskpeer-server`，即可用 **1 个 `443/tcp` 端口**同时承载 HTTPS REST + WebSocket `/ws` + `turns://` 媒体中继，零 UDP、免 `coturn`（详细说明见 [自部署指南](../../docs/self-hosting.md#单端口零-udp-兜底方案安全组控不了--仅开放-1-个-tcp-端口)）。

---

## 方案 B：完整自建 Signal + STUN/TURN

```bash
cd deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 600 server.env
chmod 644 turnserver.conf
openssl rand -hex 32
```

1. **保持两份文件一致**：
   - `server.env` 的 `DESKPEER_TURN_SECRET` **必须与** `turnserver.conf` 的 `static-auth-secret` 完全一致；
   - `server.env` 中 `DESKPEER_TURN_LABELS` 与 `DESKPEER_TURN_MAX_KBPS` 等号前的主机名/IP **必须与** `DESKPEER_TURN_URLS` 中的主机一致；
   - Docker 容器内 `DESKPEER_LISTEN` **必须为 `0.0.0.0:8080`**（`docker-compose.yml` 已通过 `127.0.0.1:8080:8080` 限制仅宿主机本机可访问），`DESKPEER_TRUSTED_PROXIES` 保持 `127.0.0.1/32,::1/128,172.16.0.0/12`。
2. 按实际带宽设置 `server.env` 的 `DESKPEER_TURN_MAX_KBPS`（单位 **kbps**，约机器带宽 80%）与 `turnserver.conf` 的 `max-bps`（单位 **bytes/sec**），详细换算表见 [自部署指南](../../docs/self-hosting.md#带宽单位对照表)。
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

---

## 故障排查

- **`Error response from daemon: client version 1.43 is too old. Minimum supported API version is 1.44, please upgrade your client to a newer version`**：Docker Engine 29+ 已将最低 API 版本提升至 `1.44`，旧版 `docker-compose-plugin` / `docker-ce-cli` 仍发送 `1.43`。
  - **最快一行修复**：`DOCKER_API_VERSION=1.44 docker compose -f docker-compose.turn-only.yml up -d`
  - **永久修复**：Ubuntu/Debian 执行 `sudo apt-get update && sudo apt-get install -y docker-ce-cli docker-compose-plugin`；Alibaba Cloud Linux/CentOS/Rocky 执行 `sudo yum update -y docker-ce-cli docker-compose-plugin`。
  - **可选免 Compose `docker run` 等价命令**（在 `deploy/docker` 目录执行）：
    ```bash
    docker run -d --name deskpeer-coturn --restart unless-stopped --network host \
      -v "$(pwd)/turnserver.conf:/etc/coturn/turnserver.conf:ro" \
      coturn/coturn:4.6-alpine -c /etc/coturn/turnserver.conf
    ```
