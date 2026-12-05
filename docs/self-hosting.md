# DeskPeer 服务端与中继自部署指南

[English](self-hosting.en.md) | **简体中文**

> **先选一条路线，直接跳到对应章节即可，无需从头看到尾。**

| 路线 | 适合谁 | 需要准备什么 | 预计耗时 | 直达 |
|---|---|---|---|---|
| **路线 A：官方信令 + 自建 STUN/TURN（推荐）** | 想用自己的高带宽 VPS 做中继，但不想折腾账号库、域名和 HTTPS 证书 | 1 台公网 VPS（无需域名、无需证书） | **3 分钟** | [第 2 节](#2-路线-a官方信令--只自建-stunturn推荐) |
| **路线 B：完整自建 Signal + STUN/TURN（Docker）** | 希望账号、设备列表与中继完全私有部署 | 1 台公网 VPS（有域名或纯公网 IP 均可） | **5–10 分钟** | [第 3 节](#3-路线-b完整自建-signal--stunturn-docker-一键) |
| **路线 C：不用 Docker，宿主机二进制 + systemd** | 极简系统、低内存机器或受限环境 | Linux 二进制包 + `coturn` | **10 分钟** | [第 6 节](#6-宿主机原生二进制部署与-faq) |

---

## 1. 防火墙 / 云安全组端口清单

| 端口 | 协议 | 作用 | 哪些路线需要 |
|---|---|---|---|
| `3478` | `UDP + TCP` | `coturn` STUN 探测与 TURN 中继入口 | **路线 A / B / C 必开** |
| `49000-49500` | `UDP` | `coturn` 媒体中继端口段（**漏开必超时**） | **路线 A / B / C 必开** |
| `443`（或 `8443`） | `TCP` | 自建 `deskpeer-server` 的 HTTPS + WebSocket 入口 | **仅路线 B / C** |
| `80` | `TCP` | 申请/续期 Let's Encrypt 证书（含纯 IP 证书） | **仅路线 B / C（自动签发证书时）** |
| `3479` | `UDP` | `deskpeer-server` 备用 STUN 端口（辅助对称 NAT 探测） | 可选（路线 B / C） |
| `5349` | `TCP` | `turns://` TLS 中继（有域名证书且严格防火墙仅放行 TLS 时） | 可选 |

---

## 2. 路线 A：官方信令 + 只自建 STUN/TURN（推荐）

**原理**：账号登录、设备在线状态和信令握手继续使用官方信令服务器；你只需要在自己的 VPS 上跑一个 `coturn` 容器，然后在任意客户端里填一次地址与密钥。信令服会将你的密钥 **AES-256-GCM 加密保存**，并在每次建连时自动为你的控制端与全部被控端（含 Windows / macOS / Linux / 无桌面服务器 / 手机）动态签发 12 小时临时凭证，**无需修改任何被控端配置文件**。

### 第 1 步：在 VPS 上启动 `coturn`

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
cp turnserver.conf.example turnserver.conf
chmod 640 turnserver.conf

# 生成 32 字节随机共享密钥（妥善保存，下一步填入客户端）
openssl rand -hex 32
```

编辑 `turnserver.conf`，只需要改 3 处：

```ini
# 1. 云主机（1:1 NAT）填 "公网IP/内网IP"；独立公网网卡直接填公网IP
relay-ip=10.0.0.10
external-ip=203.0.113.10/10.0.0.10

# 2. 替换为上一步 openssl 生成的密钥
static-auth-secret=你的32字节随机密钥

# 3. 单会话带宽上限，注意单位是 bytes/sec（字节/秒），不是 bits/sec！
#    4M -> 400000 | 10M -> 1000000 | 20M -> 2000000 | 200M -> 20000000
max-bps=20000000
```

确认云安全组已放行 `3478/udp,tcp` 与 `49000-49500/udp`，启动容器：

```bash
docker compose -f docker-compose.turn-only.yml up -d
docker compose -f docker-compose.turn-only.yml logs --tail=30
```

### 第 2 步：在客户端填入你的节点

打开已登录的 **Desktop / Android / iOS** 客户端 → **设置 → 自定义 STUN / TURN 中继**：

1. **选择模式**：
   - **仅用自建（Custom only）**：完全替换官方 STUN/TURN，所有中继流量只走你自己的服务器；
   - **合并自建与服务端（Merge）**：把你的自建节点与官方节点合并，自动测速择优或随时手动切换。
2. **填写节点信息**：
   - **TURN 地址**：直接填 `203.0.113.10:3478`（或域名 `turn.example.com:3478`，自动展开 UDP+TCP；也可手动填完整 `turn:`/`turns:` URL）；
   - **节点展示名**（可选）：例如 `香港高配 200M`；
   - **带宽上限 Mbps**（可选）：按机器带宽 × 80% 填（如 200M 填 `160`，4M 填 `3`），客户端滑块与被控端码率会自动对齐；
   - **认证方式**：默认选 **共享密钥 (coturn)**，粘贴刚才的 `static-auth-secret`（若使用第三方或已有静态账密 TURN，也可切换为 **静态用户名 / 密码**）；
   - **自定义 STUN**（可选）：留空会自动从 TURN 地址推导 `stun:203.0.113.10:3478`。
3. 点击 **保存并测速**：
   - 几秒内即可在下方 **TURN 中继节点** 列表看到带 `[自建]` 标识与实时 `ms` 延迟的新节点；
   - 支持添加多个自建节点（最多 8 台）；后续修改备注或带宽时密钥留空即可保持原值不变。

> 路线 A 到此已完成！你在其他设备上无需重复填写，连自建信令服（路线 B）的账号同样支持这套自定义中继配置。

---

## 3. 路线 B：完整自建 Signal + STUN/TURN（Docker 一键）

如果你希望账号数据、设备目录和信令全部跑在自己的服务器上，使用官方多架构镜像 `ghcr.io/syngnat/deskpeer-server:latest`（同时支持 `linux/amd64` 与 `linux/arm64`）与 `coturn` 一键拉起：

```bash
git clone --depth 1 https://github.com/Syngnat/deskpeer.git
cd deskpeer/deploy/docker
cp server.env.example server.env
cp turnserver.conf.example turnserver.conf
chmod 640 server.env turnserver.conf

# 生成共享密钥
openssl rand -hex 32
```

### 编辑 `server.env`（关键项）

```bash
# === 信令控制面（默认由宿主机 Caddy/Nginx 反代 HTTPS 到本机 8080）===
DESKPEER_LISTEN=127.0.0.1:8080
DESKPEER_PUBLIC_URL=https://signal.example.com     # 无域名纯 IP 时改成 https://203.0.113.10
DESKPEER_TRUSTED_PROXIES=127.0.0.1/32,::1/128
# 若前置 Cloudflare 橙云代理，取消下一行注释：
# DESKPEER_TRUST_CF_PROXY=1

DESKPEER_DB=/var/lib/deskpeer/deskpeer.db
DESKPEER_REGISTRATION_OPEN=1                       # 自己注册完账号后可改为 0 关闭公开注册

# === STUN / TURN ===
DESKPEER_STUN_URLS=stun:stun.example.com:3478      # 无域名纯 IP 时改成 stun:203.0.113.10:3478
DESKPEER_STUN_ALT_LISTEN=:3479
DESKPEER_TURN_SECRET=填入刚才生成的随机密钥
# 可选：单独指定用于加密账号自定义中继配置的密钥（未填时默认派生自 DESKPEER_TURN_SECRET）
# DESKPEER_DATA_KEY=另一个32字节随机密钥
DESKPEER_TURN_TTL=12h
DESKPEER_TURN_URLS=turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp
DESKPEER_TURN_LABELS=turn.example.com=主节点 (20M)
DESKPEER_TURN_MAX_KBPS=turn.example.com=16000      # 单位 kbps（支持 1000~1000000，即 1M~1G）
```

同时编辑 `turnserver.conf`（与第 2 节相同：填入 `relay-ip`、`external-ip`、一致的 `static-auth-secret` 与 `max-bps`），然后启动：

```bash
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz
# 预期输出：{"service":"deskpeer-server","status":"ok","version":"..."}
```

接着按第 4 节配好 HTTPS 入口即可使用。

---

## 4. 为自建 Signal 配置 HTTPS 入口（二选一）

生产版客户端（含 Android / iOS）强制要求公网控制面使用**受系统根证书信任的 HTTPS**，不支持 `http://<公网IP>` 或自签名证书。

### 4A. 有域名（最省心）

#### 1) DNS 解析规则（适用于所有 DNS 服务商）

- **`stun` 与 `turn` 必须直连服务器公网 IP**：使用标准 `A` / `AAAA` 记录，**严禁绑定任何 HTTP CDN、WAF 或代理**。
- **`signal`（HTTPS + WebSocket）**：可直接解析到公网 IP；也可前置支持 WebSocket 的反代/CDN（记得开启 WebSocket 并透传真实 IP）。

**国内云厂商（阿里云 DNS / 腾讯云 DNSPod）**——默认即直连，直接添加 `A` 记录即可：

| 主机记录 | 类型 | 记录值 | 说明 |
|---|---|---|---|
| `signal` | `A` | `203.0.113.10` | 信令入口（`https://signal.example.com`） |
| `stun` | `A` | `203.0.113.10` | STUN 直连（勿绑 CDN） |
| `turn` | `A` | `203.0.113.10` | TURN 直连（勿绑 CDN） |

**Cloudflare DNS**：

| 名称 | 类型 | 目标 IP | 代理状态 |
|---|---|---|---|
| `stun` / `turn` | `A` | `203.0.113.10` | **必须仅 DNS（灰云）** |
| `signal` | `A` | `203.0.113.10` | **仅 DNS（灰云）**（推荐）；若开橙云需在 `server.env` 设 `DESKPEER_TRUST_CF_PROXY=1` 并在 CF 开 **Full (strict)** + **WebSockets** |

#### 2) 反向代理（Caddy 3 行自动签证书，或用 Nginx）

**Caddy（最简单，自动 HTTPS + 原生支持 WebSocket）**：

```caddyfile
signal.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

> Nginx 完整反代模板见下方 4B（把证书路径换成你的域名证书即可）。

---

### 4B. 没有域名、只有公网 IP（完全可行）

通过 **Let's Encrypt 免费公网 IP 证书**（`certbot >= 5.x` 的 `shortlived` 配置文件，6 天短周期自动续期），Windows / macOS / Linux / Android / iOS 五端均可直接信任连接。

1. **只改第 3 节 `server.env` 的 3 行**（将域名替换为你的公网 IP `203.0.113.10`）：
   ```bash
   DESKPEER_PUBLIC_URL=https://203.0.113.10
   DESKPEER_STUN_URLS=stun:203.0.113.10:3478
   DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp
   ```
   并在 `turnserver.conf` 中设置 `realm=203.0.113.10`（纯 3478 UDP/TCP 已足够，WebRTC 媒体本身走 DTLS-SRTP 端到端加密）。
2. **申请 Let's Encrypt IP 证书**（确保 `80/tcp` 与 `443/tcp` 已放行）：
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
3. **配置 Nginx**（`/etc/nginx/conf.d/deskpeer-signal.conf`）：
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
4. **验证与客户端填入**：
   ```bash
   curl -fsS https://203.0.113.10/healthz
   ```
   在三端客户端 **设置 → 服务器地址** 中填入 `https://signal.example.com` 或 `https://203.0.113.10` 即可。

---

## 5. 多 TURN 节点与异构带宽扩展（3M / 4M / 200M / 1G）

- **走路线 A（账号自定义中继）**：直接在客户端「自定义 STUN / TURN 中继」里连续添加多台节点（可不同密钥、不同带宽），点击「保存并测速」立即生效。
- **走路线 B（自建信令服全局池）**：在新 VPS 上用 `docker-compose.turn-only.yml` 起 `coturn`（填相同的 `static-auth-secret` 与对应 `max-bps`），然后在信令服 `server.env` 追加节点并重启即可，无需客户端发版：

```bash
DESKPEER_TURN_URLS=turn:203.0.113.10:3478?transport=udp,turn:203.0.113.10:3478?transport=tcp,turn:203.0.113.20:3478?transport=udp,turn:203.0.113.30:3478?transport=udp
DESKPEER_TURN_LABELS=203.0.113.10=广州 1 (4M),203.0.113.20=广州 2 (3M),203.0.113.30=香港高配 (200M)
DESKPEER_TURN_MAX_KBPS=203.0.113.10=3200,203.0.113.20=2400,203.0.113.30=160000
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
2. 将第 3 节的 `server.env` 放到 `/etc/deskpeer/server.env`（权限 `0640`，属组 `deskpeer`），系统安装 `coturn` 并把 `turnserver.conf` 放到 `/etc/turnserver.conf`（Debian/Ubuntu）或 `/etc/coturn/turnserver.conf`（RHEL/OpenCloudOS）。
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

- **Q：路线 A 中把 `coturn` 的 `static-auth-secret` 填在客户端，安全吗？**  
  服务端不会明文落库或返回该密钥：存储时使用 AES-256-GCM 绑定账号 AAD 加密，接口查询仅返回 `has_secret: true`，WebRTC 建连时只向你名下设备签发 12 小时有效的临时 HMAC 凭证。
- **Q：已经开了 `3478` 端口，为什么开启 TURN 还是连不上？**  
  90% 是漏开了 `49000-49500/udp`，或云主机 NAT 场景下 `turnserver.conf` 漏写了 `external-ip=公网IP/内网IP`。
- **Q：相关文档**  
  - Docker 模板目录：[deploy/docker/README.zh-CN.md](../deploy/docker/README.zh-CN.md)
  - 无桌面 Linux 服务器被控端部署：[docs/agent.md](agent.md)
  - 协议与安全架构：[docs/architecture.md](architecture.md)
