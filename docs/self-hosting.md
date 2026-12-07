# DeskPeer 服务端与中继自部署指南

[English](self-hosting.en.md) | **简体中文**

> **先选一条路线，直接跳到对应章节即可，无需从头看到尾。**

| 路线 | 适合谁 | 需要准备什么 | 预计耗时 | 直达 |
|---|---|---|---|---|
| **路线 A：官方信令 + 自建 STUN/TURN（推荐）** | 想用自己的高带宽 VPS 做中继，但不想折腾账号库、域名和 HTTPS 证书 | 1 台公网 VPS（无需域名、无需证书） | **3 分钟** | [第 2 节](#2-路线-a官方信令--只自建-stunturn推荐) |
| **兜底方案：单端口零 UDP 虚拟 TURN-TCP/TLS 中继** | 安全组控不了、防火墙封禁 UDP，或仅开放 1 个 TCP 端口（如 `443`/`8443`/`3478`） | 任意 **1 个 TCP 端口**（零 UDP、免 `coturn`、免内网 IP） | **1 分钟** | [零 UDP 兜底](#单端口零-udp-兜底方案安全组控不了--仅开放-1-个-tcp-端口) |
| **路线 B：完整自建 Signal + STUN/TURN（Docker）** | 希望账号、设备列表与中继完全私有部署 | 1 台公网 VPS（有域名或纯公网 IP 均可） | **5–10 分钟** | [第 3 节](#3-路线-b完整自建-signal--stunturn-docker-一键) |
| **路线 C：不用 Docker，宿主机二进制 + systemd** | 极简系统、低内存机器或受限环境 | Linux 二进制包 + `coturn` | **10 分钟** | [第 6 节](#6-宿主机原生二进制部署与-faq) |

---

## 1. 防火墙 / 云安全组端口清单

> **务必两处同时放行**：请在 **云厂商安全组 / 控制面板防火墙** 与 **服务器系统防火墙（`ufw` / `firewalld`）** 两处均放行所需端口，漏开任意一处都会导致超时。

| 端口 | 协议 | 作用 | 哪些路线需要 |
|---|---|---|---|
| `3478` | `UDP + TCP` | `coturn` STUN 探测与 TURN 中继入口（可在 `turnserver.conf` 改为其他已开放端口） | **路线 A / B / C 必开** |
| `49000-49500` | `UDP` | `coturn` 媒体中继端口段（**漏开必超时**；个人 1–5 会话缩至 10–20 个端口即可） | **路线 A / B / C 必开** |
| `443`（或 `8443`） | `TCP` | 自建 `deskpeer-server` 的 HTTPS + WebSocket 入口 | **仅路线 B / C** |
| `80` | `TCP` | 申请/续期 Let's Encrypt 证书（含纯 IP 证书） | **仅路线 B / C（自动签发证书时）** |
| `3479` | `UDP` | `deskpeer-server` 备用 STUN 端口（辅助对称 NAT 探测） | 可选（路线 B / C） |
| `5349` | `TCP` | `turns://` TLS 中继（有域名证书且严格防火墙仅放行 TLS 时） | 可选 |

> **安全组控不了 / 无法改云防火墙怎么办？**
> 1. **先别假设被封**：很多海外 VPS 或预先放行的机器默认全端口开放，直接启动 `coturn` 并在客户端点 **保存并测速** 验证即可。
> 2. **`3478` 和 `49000-49500` 不是写死的**：若服务器已有任意开放的端口段（例如 `10000-10100` 或 `20000-20020`），只需在 `turnserver.conf` 改 `listening-port` + `min-port`/`max-port` 复用已开放端口（客户端填 `<你的公网IP>:<端口>` 即可）。个人使用（1–5 并发会话）只需 **10–20 个 UDP 端口**（如 `min-port=10001`、`max-port=10020`），无需 500 个！
> 3. **若入站 UDP 完全被封（例如只开了 `443/tcp` 或任意 1 个 TCP 端口）**：直接改用 DeskPeer 内置的 [**单端口零 UDP 虚拟 TURN-TCP/TLS 兜底方案**](#单端口零-udp-兜底方案安全组控不了--仅开放-1-个-tcp-端口)（`deskpeer-server relay` 或 `DESKPEER_TCP_RELAY_MUX=1`）——只需 **1 个 TCP 端口**、**0 个 UDP 端口**、**无需 `coturn`**，即可中继完整 WebRTC 画面与数据！

### 带宽单位对照表

三处配置单位不同（**bytes/sec** vs **kbps** vs **Mbps**），直接按 VPS 标称带宽查表填写即可，避免写错数量级：

| VPS 标称带宽 | `turnserver.conf` `max-bps`（**bytes/sec**） | `server.env` `DESKPEER_TURN_MAX_KBPS`（**kbps**，约 80%） | 客户端界面 **带宽上限 Mbps**（约 80%） |
|---|---|---|---|
| `3 Mbps` | `330000` | `2400` | `2` |
| `4 Mbps` | `400000` | `3200` | `3` |
| `10 Mbps` | `1000000` | `8000` | `8` |
| `20 Mbps` | `2000000` | `16000` | `16` |
| `100 Mbps` | `10000000` | `80000` | `80` |
| `200 Mbps` | `20000000` | `160000` | `160` |
| `1 Gbps` | `100000000` | `800000` | `800` |

---

## 2. 路线 A：官方信令 + 只自建 STUN/TURN（推荐）

**原理**：账号登录、设备在线状态和信令握手继续使用官方信令服务器；你只需要在自己的 VPS 上跑一个 `coturn` 容器，然后在任意客户端里填一次地址与密钥。信令服会将你的密钥 **AES-256-GCM 加密保存**，并在每次建连时自动为你的控制端与全部被控端（含 Windows / macOS / Linux / 无桌面服务器 / 手机）动态签发 12 小时临时凭证，**无需修改任何被控端配置文件**。

### 第 1 步：在 VPS 上生成配置并启动 `coturn`

#### 方式 1：一键自动配置并启动 `init-turn.sh`（推荐）

直接运行 `deploy/docker/init-turn.sh`，脚本会自动识别 **云主机 1:1 NAT** 与 **独立公网网卡 VPS**，生成 32 字节随机密钥与权限正确的 `turnserver.conf`，自动兼容 Docker 29+（必要时自动附带 `DOCKER_API_VERSION=1.44`），启动容器并校验健康状态，最后打印可直接复制进客户端的地址、密钥与下一步引导：

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker

# 默认端口 3478 + 49000-49500/udp（10M 模板）：
bash init-turn.sh

# 常见可选参数示例：
# bash init-turn.sh --bandwidth 200                              # 200M 带宽自动换算 max-bps 与客户端上限
# bash init-turn.sh --port 10000 --min-port 10001 --max-port 10020  # 复用任意已开放端口段
```

> 运行成功后终端会直接输出 `✅ DeskPeer coturn 中继启动成功！` 与完整可复制配置，可直接跳到下方 **第 2 步**。

#### 方式 2：手动编辑 `turnserver.conf`（对照你的服务器网络类型）

如果你需要手动修改 `turnserver.conf`（先执行 `cp turnserver.conf.example turnserver.conf && chmod 644 turnserver.conf`）：

- **情况 A：1:1 NAT 云主机**（阿里云 / 腾讯云 / AWS / GCP / Oracle 等，网卡上是内网 IP，对外绑定弹性公网 IP）：
  ```ini
  relay-ip=<你的内网IP>
  external-ip=<你的公网IP>/<你的内网IP>
  ```
- **情况 B：独立公网网卡 VPS / 裸金属**（Vultr / Hetzner / 搬瓦工 / RackNerd 等，网卡直接配置公网 IP）：
  ```ini
  relay-ip=<你的公网IP>
  external-ip=<你的公网IP>
  ```
  > **警告**：独立公网网卡机器**切勿**在 `relay-ip` 中保留不存在的 `10.x` 私有 IP，否则 `coturn` 无法绑定中继网卡！
- 其余两项：
  ```ini
  static-auth-secret=<使用 openssl rand -hex 32 生成的密钥>
  max-bps=20000000   # 单位 bytes/sec，按上方带宽单位对照表填写
  ```

> **文件权限提醒**：`coturn/coturn:4.6-alpine` 容器以非 root 用户 `nobody`（UID `65534`）运行，默认使用 `chmod 644 turnserver.conf`；若在多用户主机上需要收紧权限，请先改属主再设 `640`：`sudo chown 65534:65534 turnserver.conf && sudo chmod 640 turnserver.conf`。切勿保持 `root:root` + `chmod 640`，否则容器启动会报 `Permission denied`。

确认云安全组与系统防火墙均已放行 `3478/udp,tcp` 与 `49000-49500/udp`，启动容器：

```bash
docker compose -f docker-compose.turn-only.yml up -d
docker compose -f docker-compose.turn-only.yml logs --tail=30
```

#### 怎么确认启动成功？

```bash
# 1) 确认容器状态为 Up (healthy)（而不是 Restarting / Exited）
docker compose -f docker-compose.turn-only.yml ps

# 2) 确认宿主机 3478 的 UDP 和 TCP 端口都已在监听
ss -tulnp | grep 3478
```

- **预期日志**：`docker compose -f docker-compose.turn-only.yml logs --tail=30` 底部会直接打印清晰的启动成功与下一步引导：
  ```text
  ✅ DeskPeer coturn 中继启动成功！(READY on TCP+UDP :3478)
  接下来做什么 / Next Steps:
    1. 确认云安全组 & 系统防火墙已放行: 3478/UDP+TCP 与 49000-49500/UDP
    2. 打开任意已登录的 DeskPeer 客户端 -> 自定义 STUN / TURN 中继
    3. 填入 <你的公网IP>:3478 与 static-auth-secret -> 点击「保存并测速」
  ```
- **日志说明**：上方出现的 `INFO: Wait for relay ports initialization...` / `Total General servers` 与单 IP 云主机提示的 `STUN CHANGE_REQUEST not supported` 均为正常待命信息（**不是卡死或报错**）。

> **下一步该做什么**：服务端已经就绪，无需在服务器上继续操作——直接进入下方 **第 2 步**，打开任意已登录的 DeskPeer 客户端，填入 `<你的公网IP>:3478` 与上一步生成的 `static-auth-secret`，点击 **保存并测速** 即可生效！

### 第 2 步：在客户端填入你的节点

打开已登录客户端：
- **桌面端**：**设置 → 网络与窗口 → 自定义 STUN / TURN 中继**
- **Android / iOS**：**设置 → 自定义 STUN / TURN 中继**

1. **选择模式**：
   - **仅用自建（Custom only）**：屏蔽官方默认中继，所有中继流量只走你自己的 TURN 节点；
   - **合并自建与服务端（Merge）**：将你的自建节点与官方默认节点合并测速，自动选择延迟最低的节点或随时手动切换。
2. **填写 2 项必填 + 3 项可选**：
   - **TURN 服务器地址（必填）**：直接填 `<你的公网IP>:3478`（或域名 `turn.example.com:3478`，自动生成 UDP + TCP 地址；也支持填完整 `turn:` / `turns:` URL）；
   - **共享密钥 static-auth-secret（必填）**：选择默认认证方式 **共享密钥 (coturn)**，粘贴第 1 步生成的 `static-auth-secret`（若接入第三方静态账密 TURN，可切换为 **用户名 / 密码** 并填 `用户名（必填）` + `密码（必填）`）；
   - **节点名称（可选）**：例如 `香港自建 200M`；
   - **带宽上限 Mbps（可选）**：参考 [带宽单位对照表](#带宽单位对照表) 填约 80% 带宽（如 200M 填 `160`，留空或 `0` 不限速）；
   - **自定义 STUN 地址（可选）**：留空即可，默认自动复用上方 TURN 服务器作为 STUN。
3. 点击 **保存并测速**：
   - 几秒内即可在下方 **TURN 中继节点** 列表看到带 `[自建]` 标识与实时 `ms` 延迟的新节点；
   - 支持添加多个自建节点（最多 8 台）；后续修改备注或带宽时密钥留空即可保持原值不变。

> 路线 A 到此已完成！你在其他设备上无需重复填写，连自建信令服（路线 B）的账号同样支持这套自定义中继配置。

### 单端口零 UDP 兜底方案（安全组控不了 / 仅开放 1 个 TCP 端口）

> **协议取舍说明**：**能开 UDP 时，仍优先使用上方 `coturn` UDP 中继**（延迟最低、抗丢包抖动最好）。本方案是面向「安全组改不了 / 仅开放 1 个 TCP 端口 / 严格企业防火墙封禁 UDP」场景的 **零 UDP 兜底方案**：丢包环境下 TCP 队头阻塞可能比 UDP 略增抖动，但仍保持 **100% WebRTC 端到端 DTLS-SRTP 加密**，且内置内存虚拟总线严格隔离同机连接，**天生零 SSRF、零外网开放中继风险**。

#### 模式 1：路线 A 独立单端口中继（任意 1 个 TCP 端口，免 `coturn`、免 UDP、免证书、免内网 IP）

**方式 A：一键脚本启动 `init-turn.sh --tcp-only`（推荐，自动探测公网 IP、生成密钥并校验就绪）**

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
bash init-turn.sh --tcp-only --port 443   # 可把 443 改成任意已开放 TCP 端口（如 3478 / 8443 / 8080 / 10000）
```

**方式 B：不克隆仓库，直接一行 `docker run`（1 分钟启动）**

```bash
SECRET="$(openssl rand -hex 32)"
PORT=3478   # 改成你机器上任意已开放的单个 TCP 端口，如 443 / 8443 / 8080 / 10000
docker run -d --name deskpeer-tcp-relay --restart unless-stopped \
  -p "${PORT}:3478/tcp" \
  -e "DESKPEER_TURN_SECRET=${SECRET}" \
  ghcr.io/syngnat/deskpeer-server:latest relay

docker logs --tail=20 deskpeer-tcp-relay
printf "\n=== 粘贴到客户端：设置 -> 网络与窗口 -> 自定义 STUN / TURN 中继 ===\n"
printf "TURN 服务器地址（必填）: turn:<你的公网IP>:%s?transport=tcp\n" "$PORT"
printf "共享密钥（必填）:        %s\n" "$SECRET"
```

> 容器内固定监听非特权端口 `:3478`（兼容非 root `UID 10001`、旧内核与 Rootless Docker/Podman），只需改宿主机 `PORT`（如 `PORT=443`）即可直接映射到外部端口。

**方式 C：手动编辑 Docker Compose（`deploy/docker/docker-compose.tcp-relay.yml`）**

```bash
cd deskpeer/deploy/docker
cp tcp-relay.env.example tcp-relay.env && chmod 600 tcp-relay.env
# 编辑 tcp-relay.env 填入 DESKPEER_TURN_SECRET（openssl rand -hex 32）；
# 如需改为 443 / 8443 等任意宿主机 TCP 端口，只需传 DESKPEER_TCP_RELAY_PORT=443（容器内保持 :3478 不变）
DESKPEER_TCP_RELAY_PORT=3478 docker compose -f docker-compose.tcp-relay.yml up -d
docker compose -f docker-compose.tcp-relay.yml logs --tail=20
```

- **确认启动成功**：日志输出 `READY: standalone zero-udp tcp relay listening`（包含 `udp_ports_required=0`）以及 **`✅ DeskPeer 单端口零 UDP 中继启动成功！(READY)` + 接下来做什么** 引导卡片。
- **客户端填写**（桌面端：**设置 → 网络与窗口 → 自定义 STUN / TURN 中继**；移动端：**设置 → 自定义 STUN / TURN 中继**）：
  - **TURN 服务器地址（必填）**：务必填写带 `?transport=tcp` 的完整 URL —— **`turn:<你的公网IP>:<开放的TCP端口>?transport=tcp`**（若在 `tcp-relay.env` 挂载了 TLS 证书并配了 `DESKPEER_TCP_RELAY_TLS_CERT`/`KEY`，则填 **`turns:<你的域名>:443?transport=tcp`**）；
  - **共享密钥（必填）**：粘贴上面的 `DESKPEER_TURN_SECRET`；
  - 点击 **保存并测速** 即可生效——全面兼容 Windows / macOS / Linux / Android / iOS（含现有 `v0.0.60+` 客户端，无需升级客户端协议）！

#### 模式 2：路线 B 一体化单端口 `443/tcp` 复用（HTTPS + WebSocket + `turns://` 共用 1 个端口）

如果你同时自建信令服且服务器**只开放 `443/tcp`（或 `8443/tcp`）一个端口**，让 `deskpeer-server serve` 直接终结 TLS 并开启 `DESKPEER_TCP_RELAY_MUX=1`（不经 Nginx/Caddy 7 层反代），即可在**同一个端口**同时提供 HTTPS REST API、WebSocket `/ws` 与 `turns://` 媒体中继，**零 UDP 端口、无需启动 `coturn`**：

```bash
# server.env（直连 TLS + 单端口复用；容器内监听非特权 8443，宿主机映射 443:8443）
DESKPEER_LISTEN=0.0.0.0:8443
DESKPEER_PUBLIC_URL=https://signal.example.com
DESKPEER_TLS_CERT=/etc/deskpeer/tls/fullchain.pem
DESKPEER_TLS_KEY=/etc/deskpeer/tls/privkey.pem
DESKPEER_TCP_RELAY_MUX=1
DESKPEER_TURN_SECRET=<32字节随机密钥>
# 注释掉或留空 DESKPEER_TURN_URLS，服务端会自动按 DESKPEER_PUBLIC_URL 派生 turns:signal.example.com:443?transport=tcp
```

在 `deploy/docker/docker-compose.yml` 中启用 `"443:8443"` 与 `./tls:/etc/deskpeer/tls:ro` 挂载（可注释掉 `3479/udp`），只启动 `deskpeer-server` 即可：

```bash
docker compose up -d deskpeer-server
docker compose logs --tail=20 deskpeer-server
# 预期看到：READY: control plane + zero-udp tcp relay mux listening ... udp_ports_required=0
```

---

## 3. 路线 B：完整自建 Signal + STUN/TURN（Docker 一键）

如果你希望账号数据、设备目录和信令全部跑在自己的服务器上，使用官方多架构镜像 `ghcr.io/syngnat/deskpeer-server:latest`（同时支持 `linux/amd64` 与 `linux/arm64`）与 `coturn` 一键拉起：

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 600 server.env          # 由宿主机 docker compose 读取，仅当前用户可读写
chmod 644 turnserver.conf     # 由 coturn 容器内 nobody (UID 65534) 读取；收紧请用 chown 65534:65534 + chmod 640

# 生成共享密钥（两份文件必须使用同一个密钥）
openssl rand -hex 32
```

### 编辑 `server.env`（关键项）

```bash
# === 信令控制面（默认由宿主机 Caddy/Nginx 反代 HTTPS 到本机 8080）===
# 注意：Docker 容器内必须监听 0.0.0.0:8080（宿主机暴露已由 docker-compose.yml 限制为 127.0.0.1:8080:8080）；
# 只有第 6 节不用 Docker 的宿主机原生 systemd 才填 127.0.0.1:8080！
DESKPEER_LISTEN=0.0.0.0:8080
DESKPEER_PUBLIC_URL=https://signal.example.com          # 无域名纯 IP 时改成 https://<你的公网IP>
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128,172.16.0.0/12
# 若前置 Cloudflare 橙云代理，取消下一行注释：
# DESKPEER_TRUST_CF_PROXY=1

DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1                            # 自己注册完账号后可改为 0 关闭公开注册

# === STUN / TURN ===
DESKPEER_STUN_URLS=stun:stun.example.com:3478           # 无域名纯 IP 时改成 stun:<你的公网IP>:3478
DESKPEER_STUN_ALT_LISTEN=:3479
DESKPEER_TURN_SECRET=<填入刚才生成的随机密钥>           # 必须与 turnserver.conf 的 static-auth-secret 完全一致！
# 可选：单独指定用于加密账号自定义中继配置的密钥（未填时默认派生自 DESKPEER_TURN_SECRET）
# DESKPEER_DATA_KEY=<另一个32字节随机密钥>
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp
DESKPEER_TURN_LABELS=turn.example.com=主节点 (20M)      # "=" 前的主机必须与 DESKPEER_TURN_URLS 一致
DESKPEER_TURN_MAX_KBPS=turn.example.com=16000           # 单位 kbps（查第 1 节带宽单位对照表）
```

> **配置一致性核对**：
> 1. `server.env` 中的 `DESKPEER_TURN_SECRET` **必须与** `turnserver.conf` 中的 `static-auth-secret` 逐字一致；
> 2. `DESKPEER_TURN_LABELS` 与 `DESKPEER_TURN_MAX_KBPS` 中等号 `=` 前的主机名/IP **必须与** `DESKPEER_TURN_URLS` 中的主机名/IP 一致，否则标签和带宽上限不会命中对应节点。

同时编辑 `turnserver.conf`（与第 2 节相同：区分 1:1 NAT 与独立公网网卡填写 `relay-ip`/`external-ip`，填入一致的 `static-auth-secret` 与对应 `max-bps`），然后启动：

```bash
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz
# 预期输出：{"service":"deskpeer-server","status":"ok","version":"..."}
```

接着按第 4 节配好 HTTPS 入口即可使用。

---

## 4. 为自建 Signal 配置 HTTPS 入口（二选一）

生产版客户端（含 Android / iOS）强制要求公网控制面使用**受系统根证书信任的 HTTPS**，不支持 `http://<你的公网IP>` 或自签名证书。

### 4A. 有域名（最省心）

#### 1) DNS 解析规则（适用于所有 DNS 服务商）

- **`stun` 与 `turn` 必须直连服务器公网 IP**：使用标准 `A` / `AAAA` 记录，**严禁绑定任何 HTTP CDN、WAF 或代理**。
- **`signal`（HTTPS + WebSocket）**：可直接解析到公网 IP；也可前置支持 WebSocket 的反代/CDN（记得开启 WebSocket 并透传真实 IP）。

**国内云厂商（阿里云 DNS / 腾讯云 DNSPod）**——默认即直连，直接添加 `A` 记录即可：

| 主机记录 | 类型 | 记录值 | 说明 |
|---|---|---|---|
| `signal` | `A` | `<你的公网IP>` | 信令入口（`https://signal.example.com`） |
| `stun` | `A` | `<你的公网IP>` | STUN 直连（勿绑 CDN） |
| `turn` | `A` | `<你的公网IP>` | TURN 直连（勿绑 CDN） |

**Cloudflare DNS**：

| 名称 | 类型 | 目标 IP | 代理状态 |
|---|---|---|---|
| `stun` / `turn` | `A` | `<你的公网IP>` | **必须仅 DNS（灰云）** |
| `signal` | `A` | `<你的公网IP>` | **仅 DNS（灰云）**（推荐）；若开橙云需在 `server.env` 设 `DESKPEER_TRUST_CF_PROXY=1` 并在 CF 开 **Full (strict)** + **WebSockets** |

#### 2) 反向代理（Caddy 3 行自动签证书，或用 Nginx）

**Caddy（最简单，自动 HTTPS + 原生支持 WebSocket）**：

```caddyfile
signal.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

> 若使用 Nginx，可参考下方 4B 的 HTTPS 反代模板（将证书路径与 `server_name` 替换为你的域名即可）。

---

### 4B. 没有域名、只有公网 IP（完全可行）

通过 **Let's Encrypt 免费公网 IP 证书**（`certbot >= 5.1` 的 `shortlived` 配置文件，6 天短周期自动续期），Windows / macOS / Linux / Android / iOS 五端均可直接信任连接。

#### 1) 修改 `server.env` 中的全部 5 处地址与 `turnserver.conf` 的 `realm`

将第 3 节 `server.env` 的这 5 行全部改为 `<你的公网IP>`（确保 `LABELS` 和 `MAX_KBPS` 等号前的 IP 与 `URLS` 一致）：

```bash
DESKPEER_PUBLIC_URL=https://<你的公网IP>
DESKPEER_STUN_URLS=stun:<你的公网IP>:3478
DESKPEER_TURN_URLS=turn:<你的公网IP>:3478?transport=udp,turn:<你的公网IP>:3478?transport=tcp
DESKPEER_TURN_LABELS=<你的公网IP>=主节点 (20M)
DESKPEER_TURN_MAX_KBPS=<你的公网IP>=16000
```

同时在 `turnserver.conf` 中设置 `realm=<你的公网IP>`，并重启容器：`docker compose up -d`（纯 `3478` UDP/TCP 已足够，WebRTC 媒体本身走 DTLS-SRTP 端到端加密）。

#### 2) 安装新版 Certbot（`>= 5.1`）

> **注意**：Ubuntu / Debian 官方 `apt` 仓库自带的 Certbot 1.x / 2.x **不支持 `--ip-address`**！请通过 `snap` 安装新版并校验版本号：

```bash
sudo apt remove -y certbot || true
sudo snap install --classic certbot
sudo ln -sf /snap/bin/certbot /usr/bin/certbot
certbot --version   # 确认版本 >= 5.1.0
```

#### 3) 先用纯 HTTP（80 端口）完成签发，再切换完整 HTTPS（443 端口）

> 必须分三步走，避免证书尚未签发前 Nginx 因找不到 `/etc/letsencrypt/live/...` 而启动失败（先有鸡还是先有蛋问题）。请确认云安全组与系统防火墙均已放行 `80/tcp` 与 `443/tcp`。

- **第 2a 步：写入临时纯 HTTP（80 端口）Nginx 配置并重载**：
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

- **第 2b 步：申请 Let's Encrypt 公网 IP 证书**（将 `<你的公网IP>` 替换为实际公网 IP）：
  ```bash
  sudo certbot certonly \
    --webroot -w /var/www/acme \
    --preferred-profile shortlived \
    --ip-address <你的公网IP> \
    --cert-name <你的公网IP> \
    --agree-tos --register-unsafely-without-email \
    --deploy-hook "systemctl reload nginx"
  ```
  > 通过 `snap` 安装的 Certbot 会自动启用 `snap.certbot.renew.timer` 定时续期（可用 `systemctl list-timers '*certbot*'` 确认）。

- **第 2c 步：替换为完整 HTTP 跳转 + HTTPS `443` Nginx 配置并重载**（同样替换 `<你的公网IP>`）：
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
      location / { return 308 https://<你的公网IP>$request_uri; }
  }

  server {
      listen 443 ssl default_server;
      listen [::]:443 ssl default_server;
      http2 on;
      server_name _;

      ssl_certificate /etc/letsencrypt/live/<你的公网IP>/fullchain.pem;
      ssl_certificate_key /etc/letsencrypt/live/<你的公网IP>/privkey.pem;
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

### 验证并在客户端填入自建信令地址

```bash
curl -fsS https://<你的公网IP>/healthz   # 有域名则测 https://signal.example.com/healthz
```

在客户端填入你的自建信令地址（`https://signal.example.com` 或 `https://<你的公网IP>`）：
- **桌面端**：**设置 → 网络与窗口 → 信令服务器地址**
- **Android / iOS**：**设置 → 信令服务器地址**

> **账号隔离提示**：切换到自建信令服务器后，该服务器使用**完全独立的私有账号库**，需要在新服务器上重新注册或登录你的私有账号（与官方服务器账号不互通）。

---

## 5. 多 TURN 节点与异构带宽扩展（3M / 4M / 200M / 1G）

- **走路线 A（账号自定义中继）**：直接在客户端「自定义 STUN / TURN 中继」里连续添加多台节点（可不同密钥、不同带宽），点击「保存并测速」立即生效。
- **走路线 B（自建信令服全局池）**：在新 VPS 上用 `docker-compose.turn-only.yml` 起 `coturn`（填相同的 `static-auth-secret` 与对应 `max-bps`），然后在信令服 `server.env` 追加节点并重启即可，无需客户端发版：

```bash
DESKPEER_TURN_URLS=turn:<节点1公网IP>:3478?transport=udp,turn:<节点1公网IP>:3478?transport=tcp,turn:<节点2公网IP>:3478?transport=udp,turn:<节点3公网IP>:3478?transport=udp
DESKPEER_TURN_LABELS=<节点1公网IP>=广州 1 (4M),<节点2公网IP>=广州 2 (3M),<节点3公网IP>=香港高配 (200M)
DESKPEER_TURN_MAX_KBPS=<节点1公网IP>=3200,<节点2公网IP>=2400,<节点3公网IP>=160000
```

效果：客户端并发测速选最低延迟节点并优先单跳中继；连在 `3M`/`4M` 节点时自动限速防丢包且不覆盖 P2P 码率偏好，切到 `200M`/`1G` 节点自动解锁完整 `100 Mbps` / `120 FPS` / `Sharp Text 4:4:4`。

---

## 6. 宿主机原生二进制部署与 FAQ

### 不用 Docker：宿主机原生二进制 + `systemd`

1. 从 [GitHub Releases](https://github.com/Syngnat/deskpeer/releases/latest) 下载 `deskpeer-server-<ver>-linux-<arch>.zip` 并解压安装：
   ```bash
   sudo useradd --system --no-create-home --shell /usr/sbin/nologin deskpeer || true
   sudo install -m 0755 deskpeer-server /usr/local/bin/deskpeer-server
   sudo mkdir -p /etc/deskpeer /var/lib/deskpeer
   sudo chown deskpeer:deskpeer /var/lib/deskpeer
   ```
2. 将第 3 节的 `server.env` 放到 `/etc/deskpeer/server.env`（`sudo chown root:deskpeer /etc/deskpeer/server.env && sudo chmod 0640 /etc/deskpeer/server.env`）。**注意非 Docker 宿主机部署需修改这两行**：
   ```bash
   DESKPEER_LISTEN=127.0.0.1:8080
   DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
   ```
   系统安装 `coturn` 并将 `turnserver.conf` 放到 `/etc/turnserver.conf`（Debian/Ubuntu）或 `/etc/coturn/turnserver.conf`（RHEL/OpenCloudOS）。
3. 创建 `/etc/systemd/system/deskpeer-server.service` 并启用：
   ```ini
   [Unit]
   Description=DeskPeer Signaling Server
   After=network-online.target
   Wants=network-online.target

   [Service]
   User=deskpeer
   Group=deskpeer
   EnvironmentFile=/etc/deskpeer/server.env
   ExecStart=/usr/local/bin/deskpeer-server serve
   Restart=always
   RestartSec=3

   [Install]
   WantedBy=multi-user.target
   ```
   ```bash
   sudo systemctl daemon-reload && sudo systemctl enable --now deskpeer-server coturn
   ```

### 常见问题 FAQ

- **Q：`coturn` 容器反复重启，日志报 `Permission denied` 读取 `/etc/coturn/turnserver.conf`？**  
  `coturn/coturn:4.6-alpine` 容器内以非 root 用户 `nobody`（UID `65534`）运行。若宿主机执行了 `chmod 640 turnserver.conf` 且文件属主为 `root:root`，容器无权读取。执行 `chmod 644 turnserver.conf`（或在多用户主机上执行 `sudo chown 65534:65534 turnserver.conf && sudo chmod 640 turnserver.conf`）后 `docker compose restart coturn` 即可解决。
- **Q：执行 `docker compose` 报错 `Error response from daemon: client version 1.43 is too old. Minimum supported API version is 1.44, please upgrade your client to a newer version`？**  
  **原因**：Docker Engine 29+ 将服务端最低支持 API 版本提升到了 `1.44`，但机器上旧版 `docker-compose-plugin` / `docker-ce-cli` 仍默认发 `1.43` 请求（阿里云 ECS 等升级过守护进程的机器很常见）。
  - **最快临时解决（一行命令）**：前缀加上 `DOCKER_API_VERSION=1.44`（同样适用于 `logs`/`ps`/`down` 或完整 `docker compose up -d`）：
    ```bash
    DOCKER_API_VERSION=1.44 docker compose -f docker-compose.turn-only.yml up -d
    ```
  - **永久解决（升级客户端插件）**：
    ```bash
    # Ubuntu / Debian
    sudo apt-get update && sudo apt-get install -y docker-ce-cli docker-compose-plugin
    # Alibaba Cloud Linux / CentOS / Rocky
    sudo yum update -y docker-ce-cli docker-compose-plugin
    ```
  - **可选：不走 `docker compose`，直接用 `docker run` 启动独立 `coturn`**（在 `deploy/docker` 目录执行）：
    ```bash
    docker run -d --name deskpeer-coturn --restart unless-stopped --network host \
      -v "$(pwd)/turnserver.conf:/etc/coturn/turnserver.conf:ro" \
      coturn/coturn:4.6-alpine -c /etc/coturn/turnserver.conf
    ```
- **Q：路线 A 中把 `coturn` 的 `static-auth-secret` 填在客户端，安全吗？**  
  服务端不会明文落库或返回该密钥：存储时使用 AES-256-GCM 绑定账号 AAD 加密，接口查询仅返回 `has_secret: true`，WebRTC 建连时只向你名下设备签发 12 小时有效的临时 HMAC 凭证。
- **Q：已经开了 `3478` 端口，为什么开启 TURN 还是连不上？**  
  最常见原因按顺序排查：（1）漏开了 `49000-49500/udp`（或只开了云安全组、没开宿主机 `ufw`/`firewalld`）；（2）1:1 NAT 云主机漏写了 `external-ip=<你的公网IP>/<你的内网IP>`；（3）独立公网网卡 VPS 在 `relay-ip` 里误留了不存在的 `10.x` 内网 IP。
- **Q：服务器是别人提供的，安全组控不了 / 无法修改云防火墙怎么办？**  
  先直接起 `coturn` 点客户端「保存并测速」，很多机器默认已全端口开放；若仅开放了特定端口段（如 `10000-10100`），可在 `turnserver.conf` 改 `listening-port` + `min-port`/`max-port` 复用该端口段（个人 1–5 并发会话只需 10–20 个 UDP 端口，客户端填 `<你的公网IP>:<端口>`）；**若入站 UDP 完全被封（只剩 1 个 TCP 端口如 `443`/`8443`/`3478`）**，直接使用 [**单端口零 UDP 虚拟 TURN-TCP/TLS 兜底方案**](#单端口零-udp-兜底方案安全组控不了--仅开放-1-个-tcp-端口)（`deskpeer-server relay` 或 `DESKPEER_TCP_RELAY_MUX=1`），零 UDP 端口、免 `coturn` 即可正常中继！
- **Q：相关文档**  
  - Docker 模板目录：[deploy/docker/README.zh-CN.md](../deploy/docker/README.zh-CN.md)
  - 无桌面 Linux 服务器被控端部署：[docs/agent.md](agent.md)
  - 协议与安全架构：[docs/architecture.md](architecture.md)
