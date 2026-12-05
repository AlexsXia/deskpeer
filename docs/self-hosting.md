# DeskPeer 服务端自部署指南（Signal / STUN / TURN）

[English](self-hosting.en.md) | **简体中文**

本指南面向希望自建控制面与中继服务的用户，完整覆盖 **有域名（阿里云 / 腾讯云 / Cloudflare 等）**、**无域名纯公网 IP** 以及 **多 TURN 节点异构带宽** 三种场景。

> **当前架构说明（`v0.0.55`）**：客户端只需在设置中填写一个 **Signal 地址**（例如 `https://signal.example.com` 或 `https://203.0.113.10`）；登录或建立会话后，STUN/TURN 节点列表、展示名、12 小时短期凭证与单节点带宽上限都会由 `deskpeer-server` 通过 `/api/v1/ice` 自动下发，客户端无需单独填写 STUN/TURN。  
> 目前尚未支持“账号/信令走官方服、STUN/TURN 单独走自建节点”的混合模式；如需使用自己的中继服务器，请同时部署轻量的 `deskpeer-server`（单文件 Go 二进制，内存占用约 20 MB）与 `coturn`。

---

## 1. 组件与端口规划

| 组件 | 作用 | 必须放行的端口（防火墙 / 云安全组） |
|---|---|---|
| **Signal（`deskpeer-server`）** | 账号、设备在线状态、WebSocket 信令、签发 TURN 临时凭证 | `443/tcp`（经 Nginx/Caddy 反代，推荐）或 `8443/tcp`（直连 TLS）；无域名用 Let's Encrypt IP 证书时需临时/持续放行 `80/tcp` 给 ACME HTTP-01 验证 |
| **STUN 备用端口（可选）** | `deskpeer-server` 内置无状态 STUN，用于双端口检测对称型 NAT 与端口步长 | `3479/udp`（与 `DESKPEER_STUN_ALT_LISTEN` 一致） |
| **STUN / TURN（`coturn`）** | P2P 公网地址探测（STUN）与受限网络中继转发（TURN） | `3478/udp`、`3478/tcp`；若启用 `turns:` 另开 `5349/tcp`；**`49000-49500/udp`**（与 `min-port`/`max-port` 一致，**漏开会导致 TURN 超时**） |

---

## 2. DNS 解析配置（通用原则 + 分厂商示例）

### 通用原则（适用于所有 DNS 服务商）

- **`stun` 与 `turn` 记录必须直连服务器公网 IP**：使用标准 `A`（IPv4）或 `AAAA`（IPv6）记录，**切勿接入任何 HTTP CDN、WAF 或四层代理加速**（STUN/TURN 是 UDP/TCP 原始中继协议，经过 HTTP 代理会直接失效）。
- **`signal` 记录（控制面 HTTPS + WebSocket）**：可直接解析到源站公网 IP；也可以放在支持 **HTTPS + WebSocket 长连接** 的反向代理或 CDN 后面（但需正确透传真实客户端 IP，避免所有人共享同一出口 IP 触发登录限流）。

### 示例 A：国内云厂商（阿里云 DNS / 腾讯云 DNSPod）

阿里云解析 DNS 与腾讯云 DNSPod 默认就是直连解析（没有类似 Cloudflare 的橙云/灰云开关），直接添加 `A` 记录即可：

| 主机记录 | 记录类型 | 记录值 | 说明 |
|---|---|---|---|
| `signal` | `A` | `203.0.113.10` | 信令控制面（`https://signal.example.com`） |
| `stun` | `A` | `203.0.113.10` | STUN 探测（直连，勿绑 CDN） |
| `turn`（或 `turn1`） | `A` | `203.0.113.10` | TURN 节点 1（直连，勿绑 CDN） |
| `turn2`（可选） | `A` | `203.0.113.20` | 多节点场景：TURN 节点 2（直连） |

> 如果为 `signal.example.com` 额外挂了国内 CDN / 负载均衡（SLB / CLB），请确认已开启 **WebSocket 协议支持** 并透传 `X-Forwarded-For`，同时在 `server.env` 中通过 `DESKPEER_TRUSTED_PROXIES` 配置可信反代网段。

### 示例 B：Cloudflare DNS

| 名称 | 类型 | 目标 IP | 代理状态（Proxy status） | 说明 |
|---|---|---|---|---|
| `stun` | `A` | `203.0.113.10` | **仅 DNS（灰云）** | 严禁开启橙云代理 |
| `turn` | `A` | `203.0.113.10` | **仅 DNS（灰云）** | 严禁开启橙云代理 |
| `signal` | `A` | `203.0.113.10` | **仅 DNS（灰云）** 或 **已代理（橙云）** | 直连推荐灰云；如需走 Cloudflare 橙云/优选，见下方说明 |

若 `signal` 开启 Cloudflare 橙云代理（或 Cloudflare for SaaS 优选）：
1. 在 `server.env` 中设置 `DESKPEER_TRUST_CF_PROXY=1` 并重启 `deskpeer-server`（仅对 Cloudflare 官方回源 IP 段信任 `CF-Connecting-IP`）；
2. Cloudflare 控制台设置 **SSL/TLS → 加密模式：完全（严格）/ Full (strict)**，并在 **网络 → WebSockets** 中保持开启；
3. 若不使用默认 `443` 端口，Cloudflare 代理 HTTPS 支持 `:8443`。

---

## 3. 场景一：有域名自部署（推荐）

> **想用 Docker 一键部署？** 直接使用 [deploy/docker/docker-compose.yml](../deploy/docker/docker-compose.yml)（官方多架构镜像 `ghcr.io/syngnat/deskpeer-server:latest`，支持 `linux/amd64` 与 `linux/arm64`，内置 `deskpeer-server` + `coturn` 完整模板），详见 [Docker 部署说明](../deploy/docker/README.zh-CN.md)。下方为宿主机原生 `systemd` 手动安装步骤。

### 步骤 1：准备二进制与目录

从 [GitHub Releases](https://github.com/Syngnat/deskpeer/releases/latest) 下载对应架构的 `deskpeer-server-<ver>-linux-<arch>.zip`（或源码编译 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o deskpeer-server ./cmd/deskpeer-server`）：

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin deskpeer || true
sudo install -m 0755 deskpeer-server /usr/local/bin/deskpeer-server
sudo mkdir -p /etc/deskpeer /var/lib/deskpeer
sudo chown deskpeer:deskpeer /var/lib/deskpeer
```

### 步骤 2：生成共享密钥并编写 `/etc/deskpeer/server.env`

先生成一个至少 32 字节的随机密钥（不要提交到任何代码仓库）：

```bash
openssl rand -hex 32
```

创建 `/etc/deskpeer/server.env`（权限 `0640`，属组 `deskpeer`）：

```bash
# === 信令控制面 ===
# 方式 A：由 Nginx / Caddy 终结 HTTPS 反代（推荐）
DESKPEER_LISTEN=127.0.0.1:8080
DESKPEER_PUBLIC_URL=https://signal.example.com
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
# 若前置 Cloudflare 橙云代理，取消下一行注释：
# DESKPEER_TRUST_CF_PROXY=1

# 方式 B：deskpeer-server 直接监听 HTTPS（无反代）
# DESKPEER_LISTEN=:8443
# DESKPEER_PUBLIC_URL=https://signal.example.com:8443
# DESKPEER_TLS_CERT=/etc/deskpeer/tls/fullchain.pem
# DESKPEER_TLS_KEY=/etc/deskpeer/tls/privkey.pem

DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1      # 个人自用注册完账号后可改为 0 关闭公开注册

# === STUN（P2P 探测）===
DESKPEER_STUN_URLS=stun:stun.example.com:3478
# 可选：启用 3479/udp 备用 STUN 端口，帮助精确识别对称型 NAT
DESKPEER_STUN_ALT_LISTEN=:3479

# === TURN（中继与多节点动态带宽）===
DESKPEER_TURN_SECRET=替换为上一步生成的随机密钥
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp,turns:turn.example.com:5349?transport=tcp

# 可选：给客户端展示的节点名称与单会话可用视频码率上限（kbps，支持 1000~1000000）
# 建议按服务器带宽 × 80% 设置，例如 4M->3200、20M->16000、200M->160000、1G->800000
DESKPEER_TURN_LABELS=turn.example.com=主节点 (20M)
DESKPEER_TURN_MAX_KBPS=turn.example.com=16000
```

> 完整 `systemd` 服务单元可参考 [deploy/onie/deskpeer-server.service](../deploy/onie/deskpeer-server.service)。

### 步骤 3：配置 `coturn`（STUN + TURN）

安装 `coturn` 后，参考 [deploy/onie/turnserver.conf.example](../deploy/onie/turnserver.conf.example) 编写 `/etc/turnserver.conf`（Debian/Ubuntu）或 `/etc/coturn/turnserver.conf`（RHEL/OpenCloudOS）：

```ini
listening-port=3478
# 如需启用 turns:// 5349，取消以下三行注释并配置证书（保证 turnserver 进程可读）
# tls-listening-port=5349
# cert=/etc/coturn/certs/fullchain.pem
# pkey=/etc/coturn/certs/privkey.pem

# 云主机多为 1:1 NAT，必须写 "公网IP/内网IP"；独立公网网卡可直接写公网IP
listening-ip=10.0.0.10
relay-ip=10.0.0.10
external-ip=203.0.113.10/10.0.0.10

# 中继 UDP 端口段（必须在防火墙/安全组全段放行 UDP）
min-port=49000
max-port=49500

realm=example.com
use-auth-secret
static-auth-secret=与DESKPEER_TURN_SECRET完全一致的密钥

# 单会话带宽上限，注意单位是 bytes/sec（字节/秒），不是 bits/sec！
# 3M->330000，4M->400000，20M->2000000，200M->20000000（高带宽机也可注释掉不限）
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

# 屏蔽私网段防止中继 SSRF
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

## 4. 场景二：没有域名、只有公网 IP 怎么自部署？（完全可行）

**完全行得通，Windows / macOS / Linux / Android / iOS 五端均可直接连接**（DeskPeer 自身线上节点也是纯公网 IP 运行）。

关键点在于：**生产版客户端（含 Android / iOS）强制要求公网控制面使用 HTTPS 且证书受操作系统根证书信任**——不能填 `http://<公网IP>`，也不能用自签名证书。解决方案是直接向 **Let's Encrypt 免费申请公网 IP 证书**（`shortlived` 配置文件，签发有效期约 6 天，自动续期）。

下面以公网 IP `203.0.113.10`、内网 IP `10.0.0.10` 为例：

### 步骤 1：用 Nginx 放行 HTTP-01 验证并申请 Let's Encrypt IP 证书

确保 `80/tcp` 与 `443/tcp` 已在防火墙与云安全组放行，安装 `nginx` 和 `certbot`（需 `certbot >= 5.x` 支持 `--preferred-profile shortlived` 与 `--ip-address`）：

```bash
sudo mkdir -p /var/www/acme

# 首次仅用 80 端口配合 webroot 申请公网 IP 证书（替换 203.0.113.10 为你的真实公网 IP）
sudo certbot certonly \
  --webroot -w /var/www/acme \
  --preferred-profile shortlived \
  --ip-address 203.0.113.10 \
  --cert-name 203.0.113.10 \
  --agree-tos --register-unsafely-without-email \
  --deploy-hook "systemctl reload nginx"
```

> 确认 `systemctl enable --now certbot-renew.timer`（或 cron）已启用；因为 IP 证书是 6 天短周期，系统定时任务会自动续期并重载 Nginx。

### 步骤 2：配置 Nginx 反代 `/etc/nginx/conf.d/deskpeer-signal.conf`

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

### 步骤 3：纯公网 IP 的 `/etc/deskpeer/server.env` 示例

```bash
DESKPEER_LISTEN=127.0.0.1:8080
DESKPEER_PUBLIC_URL=https://203.0.113.10
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1

# STUN / TURN 直接使用公网 IP（无需域名）
DESKPEER_STUN_URLS=stun:203.0.113.10:3478
DESKPEER_STUN_ALT_LISTEN=:3479
DESKPEER_TURN_SECRET=替换为随机密钥
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp
DESKPEER_TURN_LABELS=203.0.113.10=自建中继 (4M)
DESKPEER_TURN_MAX_KBPS=203.0.113.10=3200
```

`coturn` 配置中同样把 `realm` 改为 `203.0.113.10`（或任意标识字符串），`external-ip=203.0.113.10/10.0.0.10`，若不需要 `turns:` 5349 可不配 `tls-listening-port`（纯 UDP/TCP `3478` 已经足够，WebRTC 媒体本身走 DTLS-SRTP 端到端加密）。

### 步骤 4：验证与客户端填写

```bash
curl -fsS https://203.0.113.10/healthz
# 预期输出：{"service":"deskpeer-server","status":"ok","version":"0.0.55"}
```

在 Desktop / Android / iOS 客户端的 **设置 → 服务器地址** 中直接填入：

```text
https://203.0.113.10
```

---

## 5. 多 TURN 节点与异构带宽扩展（3M / 4M / 200M / 1G）

只需要一台 `deskpeer-server`，即可管理多台不同地区、不同带宽的 `coturn` 中继服务器：

1. 在每台新增的 TURN 机器上安装 `coturn`，填入**与信令服完全相同的 `static-auth-secret`**，按机器带宽设置 `max-bps`（单位字节/秒）并放行 `3478/udp,tcp` 与 `49000-49500/udp`；
2. 在信令服 `/etc/deskpeer/server.env` 中追加节点 URL、展示名和单节点视频码率上限，重启 `deskpeer-server` 即可，客户端无需发版或重配：

```bash
DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp,turn:203.0.113.20:3478?transport=udp,turn:203.0.113.30:3478?transport=udp
DESKPEER_TURN_LABELS=203.0.113.10=广州 1 (4M),203.0.113.20=广州 2 (3M),203.0.113.30=上海高配 (200M)
DESKPEER_TURN_MAX_KBPS=203.0.113.10=3200,203.0.113.20=2400,203.0.113.30=160000
```

效果：
- 控制端会自动对所有节点并发测速（UDP STUN 优先、TCP 回退），自动模式选择最低延迟节点，也支持在设置页或会话菜单中手动切换；
- 连在 `3M`（`2400`）节点时滑块自动收敛为 `1..2 Mbps`（`TURN ≤ 2.4 Mbps`，≤ 30 fps），且改动不会覆盖你保存的 P2P 码率偏好；
- 切到 `200M`（`160000`）或 `1G`（`800000`）节点时，滑块与 Agent 自动放开至完整 `4..100 Mbps`、120 fps 与 Sharp Text 4:4:4。

---

## 6. 相关文档

- Docker 一键部署模板（`deskpeer-server` + `coturn`）：[deploy/docker/README.zh-CN.md](../deploy/docker/README.zh-CN.md)
- ONIE 自动化安装脚本示例：[deploy/onie/README.zh-CN.md](../deploy/onie/README.zh-CN.md)
- 无界面 Linux / 独立 Agent 与服务部署：[docs/agent.md](agent.md)
- 系统架构与协议细节：[docs/architecture.md](architecture.md)
