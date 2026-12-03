# ONIE 部署指南

[English](README.md) | **简体中文**

安装脚本需要把 Linux amd64 架构的 `deskpeer-server` 二进制放在 `/tmp/deskpeer-server`，并将本目录复制到同级路径下：

```sh
scp dist/deskpeer-server-linux-amd64 root@ONIE:/tmp/deskpeer-server
scp -r deploy/onie root@ONIE:/tmp/deskpeer-onie
scp .cloudflare-token root@ONIE:/root/.cloudflare-token
ssh ONIE 'DESKPEER_CLOUDFLARE_API_TOKEN_FILE=/root/.cloudflare-token bash /tmp/deskpeer-onie/install.sh'
```

请先在本地以 `0600` 权限创建 Token 文件；该 API Token 只需要 `Zone:DNS:Edit` 权限。**严禁将 Token 提交进 Git 仓库。**

安装脚本会自动完成以下步骤：

- 安装 `coturn`、`certbot` 以及 Cloudflare DNS 插件；
- 创建 `deskpeer` 系统用户和数据目录 `/var/lib/deskpeer`；
- 安装 `deskpeer-server` 二进制及其 `systemd` 服务单元；
- 在 `/etc/deskpeer/turn.secret` 生成 TURN 共享密钥；
- 以 `0640` 权限写入 `/etc/deskpeer/server.env` 与 `/etc/turnserver.conf`；
- 在防火墙中仅放行 DeskPeer 所需的 TCP/UDP 端口；
- 通过 Cloudflare DNS-01 申请一张多域名（SAN）证书，并安装自动续期部署钩子；
- 启动 `coturn` 与 `deskpeer-server`。

## 安全与配置边界

- Cloudflare 中的 `turn` 与 `stun` 记录**必须保持 DNS-only（灰云）**，严禁为 TURN/STUN 开启橙云代理（Cloudflare 普通代理不转发 TURN UDP）。
- 如需为信令域名 `signal.syngnat.top`（`:8443`）开启 **Cloudflare 橙云代理或 Cloudflare for SaaS 优选 CNAME**（改善部分宽带直连越南的高延迟/丢包）：
  1. 先升级 `deskpeer-server`，在 `/etc/deskpeer/server.env` 中设置 `DESKPEER_TRUST_CF_PROXY=1` 并执行 `systemctl restart deskpeer-server`（仅信任官方 Cloudflare IP 段携带的 `CF-Connecting-IP`，避免所有用户共享回源 IP 触发 `429` 限流）；
  2. 在 Cloudflare 控制台将 Zone 的 `SSL/TLS` 设为 **`Full (strict)`**，在 `Network` 中开启 **`WebSockets`**；
  3. **CF 优选（方案 B）**：可通过 Cloudflare for SaaS 在其他 Zone 配置回源域名（Fallback Origin 指向开橙云的回源记录），再将 `signal.syngnat.top` 的国内解析 CNAME 到优选边缘域名/节点（仍保持 SNI 与证书域名为 `signal.syngnat.top`）；同时建议保留一条灰云记录（如 `signal-direct.syngnat.top`）用于直连诊断；
  4. 切橙云并稳定后，可选将 UFW 的 `8443/tcp` 收紧为仅放行 Cloudflare 官方 IP 段。
- 安装脚本不会预创建默认账号。客户端默认开放自助注册，用户可直接在客户端注册登录；如需关闭注册，请在 `/etc/deskpeer/server.env` 中设置 `DESKPEER_REGISTRATION_OPEN=0` 并重启 `deskpeer-server`，随后可使用 `deskpeer-server admin create-user` 预创建账号。
- 控制面会对登录与注册接口按 IP 限流，注册时拦截常见一次性邮箱域名，在密码哈希或查库前拒绝格式异常或超长的凭据，密码仅以 Argon2id 哈希存储。
- 若服务器启用了 Portspoof 防护（把未批准的 TCP 端口流量重定向到 `4444`），安装脚本会把 `8443`、`3478`、`5349` 写入 `/etc/portspoof/firewall.json` 并重新应用规则；缺少这一步时，外部访问 TLS 服务会收到伪造的 Apache 横幅。

签发后的证书与 Cloudflare 凭据仅保存在服务端本地：

- `/etc/deskpeer/tls/`：`deskpeer-server` 使用的 TLS 证书；
- `/etc/coturn/certs/`：`coturn` 使用的 TLS 证书；
- `/etc/letsencrypt/cloudflare.ini`（权限 `0600`）：`certbot` 自动续期凭据。

可执行以下命令验证 DNS-01 自动续期链路是否正常：

```sh
certbot renew --dry-run --cert-name signal.syngnat.top
```

## TURN 分配配额（Allocation Quota）

`/etc/turnserver.conf` 中配置了 `user-quota=4` 与 `total-quota=40`。`/api/v1/ice` 每次请求都会签发唯一临时用户名：

```text
<expiry>:<user_id>:<random-nonce>
```

如果没有结尾的随机 nonce，会话双方会共用同一个 TURN 用户名，Pion 很容易耗尽单用户分配配额，导致应答端报 `486 Allocation Quota Reached`。如后续调整 TURN 凭证格式，务必保留该随机 nonce。

## 构建 Linux 服务端二进制

待部署到 ONIE 的二进制**必须是 Linux amd64 版本**。若在 Windows 下直接用默认 `GOOS` 编译并上传，会报 `Exec format error` 导致控制面崩溃：

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/deskpeer-server-linux-amd64 ./cmd/deskpeer-server
```
