<div align="center">
  <img src="resources/icon.png" alt="DeskPeer logo" width="88" />
  <h1>DeskPeer</h1>
  <p><strong>自托管、P2P 优先的跨端原生远程桌面（支持桌面端、Android 与 iOS，零 WebView）</strong></p>
  <p>
    <a href="https://github.com/Syngnat/deskpeer/releases/latest">
      <img src="https://img.shields.io/github/v/release/Syngnat/deskpeer?style=flat-square&label=release&color=D97736" alt="Latest Release" />
    </a>
    <a href="https://github.com/Syngnat/deskpeer/actions/workflows/ci.yml">
      <img src="https://img.shields.io/github/actions/workflow/status/Syngnat/deskpeer/ci.yml?branch=main&style=flat-square&label=CI" alt="CI Status" />
    </a>
    <a href="LICENSE">
      <img src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square" alt="MIT License" />
    </a>
  </p>
  <p><a href="README.md">English</a> | <strong>简体中文</strong></p>
</div>

---

DeskPeer 是一个自托管、P2P 优先的远程桌面套件，聚焦低延迟媒体传输、清晰的本地安全边界，以及完全自主可控的信令与中继基础设施。

- **全端原生 N4 UI（零 WebView）**：桌面端基于 **Go + [MyGo](https://github.com/egoist/mygo)**，Android 基于 **Jetpack Compose + WebRTC**，iOS 基于 **SwiftUI + WebRTC + Metal**；三端采用统一 `ui-spec` 瓷感（Ceramic）设计规范并保留旧版界面回退。
- **P2P 直连优先 + 多 TURN 智能选路**：屏幕画面、系统音频、剪贴板、文件传输与键鼠/触控输入默认走 WebRTC P2P 直连（IPv6 优先），仅在明确启用或建连受阻后才经由自托管 `coturn` 多节点中继（自动测速择优 / 手动切换，优先单跳中继减半服务器带宽开销）。
- **免登录 / 固定设备码 / 同账号三模式**：临时协助可使用每 8 分钟刷新的 9 位**临时远控码**（需被控端弹窗同意），已登录设备分配**永久 9 位固定设备码**（可配 6 位无人值守 PIN 跨账号连接），同账号设备支持免确认直连、局域网唤醒（WOL）与实时偏好同步。

## 目录

- [核心特性](#核心特性)
- [平台与产物支持](#平台与产物支持)
- [下载与快速上手](#下载与快速上手)
- [常见使用方式](#常见使用方式)
- [系统架构](#系统架构)
- [自托管控制面与 STUN / TURN](#自托管控制面与-stun--turn)
- [开发与本地预检](#开发与本地预检)
- [常见问题](#常见问题)
- [更多文档](#更多文档)
- [许可证](#许可证)

## 核心特性

- **跨网 IPv6 优先直连与多出口 NAT 穿透**：内置双端口 STUN NAT 拓扑与端口步长探测（`internal/natprobe`）、UPnP / NAT-PMP / PCP 自动端口映射（`internal/natmap`）、全局单播 IPv6 优先与 SPI 穿通、多 WAN / 随机对称型 NAT 生日打洞（`internal/session/natpunch.go`），以及 P2P 失败后的无感重试与手动 TURN 切换。
- **2K 30–120 FPS 稳定低延迟视频（`AV1 → VP9 → VP8`）**：支持最高 `2560×1440`、30/60/90/120 FPS（自动夹紧被采集显示器真实刷新率，iOS 解锁 ProMotion 120 FPS），内置精简静态 FFmpeg（`SVT-AV1`、`dav1d`、`libvpx`），具备目标码率 RTP 发包整形、编码重启冷静期、软编速度档自动按主机性能选档/降档与手动切换，以及会话菜单实时调节码率、编码与 Sharp Text 4:4:4。
- **多 TURN 节点测速与动态中继带宽限速（1 Mbps–1 Gbps）**：服务端支持配置多台异构带宽 `coturn` 节点（`DESKPEER_TURN_LABELS` / `DESKPEER_TURN_MAX_KBPS`），全端并发测速自动择优或手动锁定，优先单跳中继减半中继流量；Agent 码率/帧率/4:4:4/发包整形与三端滑块随当前节点动态伸缩（如 3M/4M 节点防丢包且不覆盖 P2P 偏好，200M/1G 节点完整开放 100 Mbps / 120 FPS）。
- **跨平台快捷键与系统操作**：桌面端双向支持 Windows/Linux ↔ macOS 自动 `Cmd↔Ctrl` 互换（含零 CGO Windows `WH_KEYBOARD_LL` Win 键捕获与会话动作菜单开关）；Android / iOS 快捷键条与修饰键按被控端平台自动切换，并支持全端一键「展开所有窗口」与「显示桌面」。
- **纯 CLI Linux 无头终端与文件模式**：在无 X11/Wayland 桌面环境的 Linux 服务器上，独立 `deskpeer-agent`（提供 `linux/amd64` 与 `linux/arm64` 无界面包）自动进入无视频终端 + 文件传输模式，基于 WebRTC `terminal` DataChannel 直连远端交互式 PTY Shell（覆盖桌面端、Android 与 iOS 全部界面）；如需图形桌面亦可使用随包 `deskpeer-xvfb.sh` 一键拉起虚拟 X11。
- **跨端隐私黑屏幕布与 Windows 锁屏/UAC 远控**：Windows（防捕获置顶层）、macOS（CoreGraphics Gamma LUT）、Linux X11（XRandR Gamma LUT）均支持隐私黑屏及紧急快捷键恢复（`Ctrl+Alt+P` / `Control+Option+P`）；Windows `DeskPeerService`（`LocalSystem`）支持跨桌面采集（`Winlogon` ↔ `Default`）、`SendSAS`（`Ctrl+Alt+Del`）与 DPAPI 同账号自动解锁。
- **专为手机端打磨的交互与断点续传更新**：Android 与 iOS 提供吸边悬浮球、直触/虚拟触控板、双指缩放滚动、系统输入法桥接、三指手势与切后台保活重连；桌面端支持双向文本/PNG/Windows 文件剪贴板与显式文件传输；全端支持断点续传与 Ed25519 签名校验的应用内更新。

## 平台与产物支持

| 平台 | 角色 | 架构与安装包 | 说明 |
|---|---|---|---|
| **Windows 10/11** | 控制端 & 被控端 | `amd64`, `arm64`（`.exe` 安装包） | 内置托管 Agent、`DeskPeerService`（支持锁屏/UAC）与精简 LGPL FFmpeg 运行时 |
| **macOS 13+** | 控制端 & 被控端 | `arm64`, `amd64`（`.dmg`） | 使用固定自签名证书（未公证）；内置静态精简 FFmpeg |
| **Linux (X11 / Wayland / 无头 CLI)** | 控制端 & 被控端 | 桌面套件 `amd64`（`.deb`, `.rpm`）；独立无界面 Agent `amd64`, `arm64`（`deskpeer-agent-*.tar.gz`） | 桌面端支持 X11（`xcbgrab`/XRandR）与 Wayland（Portal/PipeWire）；无桌面服务器可直接装独立 Agent 自动进入纯 CLI 终端 + 文件模式，或用 `deskpeer-xvfb.sh` 启虚拟桌面，详见 [Agent 指南](docs/agent.md) |
| **Android 8.0+** | 控制端 | `arm64-v8a`, `universal`（`.apk`） | 基于 `TextureViewRenderer`（`EglRenderer`）硬件加速渲染，使用项目自签名证书 |
| **iOS 16.0+** | 控制端 | `arm64`（未签名 `.ipa`） | SwiftUI + Metal 渲染；可通过 AltStore、SideStore 或 TrollStore 自签安装 |
| **Server** | 自托管控制面 | Linux / macOS / Windows（`amd64`, `arm64` `.zip`）与多架构 Docker 镜像（`ghcr.io/syngnat/deskpeer-server`） | 账号管理、设备目录、WebSocket 信令、扫码登录与临时 TURN 凭证签发；含 `docker-compose.yml`（`deskpeer-server` + `coturn`） |

## 下载与快速上手

请从 [GitHub Releases](https://github.com/Syngnat/deskpeer/releases/latest) 下载最新版本安装包，并可核对 [SHA256SUMS](https://github.com/Syngnat/deskpeer/releases/latest/download/SHA256SUMS) 校验值。应用内增量/更新包与 Ed25519 签名清单统一发布在 [Syngnat/deskpeer-updates](https://github.com/Syngnat/deskpeer-updates/releases)。

### 各端首次运行提示

- **Windows**：安装器默认安装到当前用户目录 `%LOCALAPPDATA%\Programs\DeskPeer`（无需管理员权限；安装或开启系统服务 `DeskPeerService` 可解锁锁屏/UAC 控制）。安装包暂无 Windows Authenticode 签名，SmartScreen 若提示“未知发布者”，点击 **更多信息** → **仍要运行**；应用内更新另行使用 Ed25519 签名校验。
- **macOS**：打开 `.dmg` 后将 `DeskPeer.app` 拖入 **应用程序（Applications）**。首次启动如被 Gatekeeper 拦截，请在 **系统设置 → 隐私与安全性** 点击 **仍要打开**，并在 **屏幕录制** 与 **辅助功能**（如需传输音频还需 **麦克风**）中允许 `DeskPeer` / `DeskPeer Agent`。
- **Linux**：直接安装 `.deb` 或 `.rpm`，在 X11 会话下运行即可使用屏幕共享与隐私黑屏功能。
- **Android**：现代手机推荐下载 `arm64-v8a` APK（体积更小）；模拟器或旧架构设备可使用 `universal` APK，安装时按系统提示允许“安装未知应用”。
- **iOS**：Release 提供未签名 `.ipa`，可使用 AltStore、SideStore 或 TrollStore 自签名侧载安装。

## 常见使用方式

### 1. 免账号临时远控（远控码）

1. 在被控电脑打开 DeskPeer，进入 **本机** 页面。
2. 复制 9 位**远控码**（约每 8 分钟自动刷新，旧码 10 分钟后过期）发给控制方。
3. 控制方（桌面端、Android 或 iOS）进入 **远控码** 页面输入连接。
4. 被控端机主点击本地确认弹窗同意后才会开始共享屏幕和输入；受控期间桌面会持续显示受控横幅，可随时本机断开。

### 2. 登录账号（设备列表、无人值守与 WOL 唤醒）

- 在多台设备登录同一账号后，电脑会自动注册并实时同步在线状态。
- 同账号发起控制默认建立服务端签发的 `trusted` 会话，无需在被控端手动点同意。
- 如需二次密码保护，可在被控端设置 **6 位数字无人值守 PIN**；关机或休眠主机支持通过局域网内其他在线节点发送 **Wake-on-LAN** 魔术包唤醒。
- Windows 被控端启用 `DeskPeerService` 后，可在设置中安全配置本地 DPAPI 加密保存的解锁凭据，实现锁屏/UAC 状态自动解锁。

### 3. 剪贴板、文件与签名更新

- **剪贴板与文件**：桌面端支持双向文本/PNG 剪贴板同步，Windows 额外支持资源管理器文件复制粘贴（最多 32 个文件 / 2 GiB，保存至 `Downloads\DeskPeer`），控制条提供双向 **发送文件…** 入口。
- **安全更新**：桌面端与 Android 启动后会自动检查更新，也可在设置手动检查；更新内容会根据客户端当前语言自动筛选对应中文/英文说明。

## 系统架构

<p align="center">
  <img src="docs/assets/architecture-zh.png" alt="DeskPeer 系统架构图" width="100%" />
</p>

修改协议、安全边界、媒体传输或部署行为前，请先阅读 [系统架构设计](docs/architecture.md)。

## 自托管控制面与 STUN / TURN

客户端只需在设置中填写一个 **Signal 控制面地址**（例如 `https://signal.example.com` 或纯公网 IP `https://203.0.113.10`）；STUN / TURN 节点列表、展示名、12 小时短期凭证与单节点动态带宽上限全部由 `deskpeer-server` 通过 `/api/v1/ice` 自动下发，客户端无需单独配置 STUN/TURN。

> 当前版本（`v0.0.55`）暂不支持“账号/信令走官方服、STUN/TURN 单独走用户自建”的混合模式；如需使用自建 TURN 中继，请一同部署轻量的 `deskpeer-server`（单文件 Go 二进制，内存约 20 MB）与 `coturn`。

本地开发可直接启动控制面：

```sh
DESKPEER_DEV=1 go run ./cmd/deskpeer-server serve
```

生产环境支持 **Docker Compose 一键部署**（[deploy/docker/README.zh-CN.md](deploy/docker/README.zh-CN.md)，含官方多架构镜像 `ghcr.io/syngnat/deskpeer-server` + `coturn` 模板）或原生 `systemd` 部署；完整说明（含 `server.env`、`coturn`、`Nginx`、多 TURN 节点与动态带宽 `1 Mbps–1 Gbps`）请阅读 **[通用服务端自部署指南（Signal / STUN / TURN）](docs/self-hosting.md)**，自动化脚本参考 [ONIE 部署指南](deploy/onie/README.zh-CN.md) 与 [Agent 运维指南](docs/agent.md)。

### DNS 与网络配置要点

- **通用 DNS 原则**：`stun` 与 `turn` 必须通过标准 `A`/`AAAA` 记录**直连服务器公网 IP**，严禁挂接任何 HTTP CDN、WAF 或代理转发；`signal` 可直连，也可置于支持 HTTPS + WebSocket 的反代/CDN 之后。
- **国内云厂商（阿里云 DNS / 腾讯云 DNSPod）**：默认即直连解析，直接为 `signal` / `stun` / `turn` 添加 `A` 记录即可（不要给 `stun`/`turn` 绑定 CDN）；若 `signal` 前置了 SLB/CLB/Nginx 反代，需开启 WebSocket 升级并在 `server.env` 配置 `DESKPEER_TRUSTED_PROXIES`。
- **Cloudflare DNS**：`turn` 与 `stun` **必须保持仅 DNS（灰云）**；`signal` 可用灰云直连，若开启橙云代理（或 Cloudflare for SaaS 优选），需先在 `deskpeer-server` 启用 `DESKPEER_TRUST_CF_PROXY=1`，并在 Cloudflare 控制台开启 **SSL/TLS: Full (strict)** 与 **WebSockets**。
- **没有域名、只有公网 IP**：**完全可行**（Windows / macOS / Linux / Android / iOS 全端支持）。生产客户端强制要求受系统信任的 HTTPS 证书，可使用 **Let's Encrypt 免费公网 IP 证书**（`certbot >= 5.x` 配合 `--preferred-profile shortlived --ip-address <公网IP>` 自动续期）+ Nginx 反代提供 `https://<公网IP>`，`DESKPEER_STUN_URLS` / `DESKPEER_TURN_URLS` 直接填公网 IP 即可，详见 [无域名纯公网 IP 部署示例](docs/self-hosting.md#4-场景二没有域名只有公网-ip-怎么自部署完全可行)。
- **安全红线**：切勿将私钥、数据库文件、`DESKPEER_TURN_SECRET`、Android Keystore 或云厂商 API Token 提交进仓库或日志；每台 `coturn` 节点务必放行 `3478/udp,tcp` 与中继端口段（如 `49000-49500/udp`）。

## 开发与本地预检

### 环境要求

- **Go**：`1.27.3`（桌面 UI 需开启 CGO；Windows 需 MSYS2 MinGW/UCRT64，macOS 需 CommandLineTools / Xcode）
- **Android**：JDK 21、Android SDK Platform `36`、Build Tools `36.0.0`（位于 `android/`）
- **iOS**：Swift 5.9+ / Xcode 16+（位于 `ios/`）
- **精简 FFmpeg**：Windows 随仓提供于 `third_party/ffmpeg/`；三端可复现构建脚本位于 `tools/build-ffmpeg-minimal*`

### 常用开发与验证命令

```sh
# 首次克隆仓库启用 pre-push 门禁钩子
git config core.hooksPath .githooks

# 根据本次改动自动跑对应的本地校验（repoguard / Go [+ 远程 Linux Docker] / Android / iOS）
bash tools/verify-local.sh

# 发版或跨端改动前执行全量校验
bash tools/verify-local.sh --all

# 桌面端开发热重载 / 打包
go tool mygo dev
go tool mygo build -skip-installer
```

将开发客户端指向自建控制面：

```sh
DESKPEER_URL=https://signal.example.com:8443 go tool mygo dev
```

如基于本项目二开并替换默认服务器及更新公钥（`go tool mygo keygen`），请参阅 [发布与更新指南](docs/release.md)。

### 仓库结构

```text
cmd/
  deskpeer/             桌面端 UI、设备工作台、更新抽屉与托管 Agent 生命周期
  deskpeer-agent/       被控端 Agent：采屏、编码、输入注入、音频与隐私黑屏
  deskpeer-server/      自托管控制面与无状态备用端口 STUN 应答器
  deskpeer-service/     Windows LocalSystem 服务（锁屏与 UAC 桌面切换）
  deskpeer-probe/       无界面媒体链路验收探针
  deskpeer-buildprep/   跨平台打包前置准备
  deskpeer-devprep/     开发模式 Agent 与 FFmpeg 运行时准备
  deskpeer-mediaprep/   精简 LGPL FFmpeg 运行时准备
android/                Android 控制端（Jetpack Compose + WebRTC）
ios/                    iOS 控制端与 DeskPeerCore Swift 包（SwiftUI + WebRTC + Metal）
internal/               协议、NAT 探测/映射/打洞、WebRTC 会话、采集、输入、隐私幕布、仓库守卫
deploy/                 Agent 与 ONIE 服务端/TURN 部署配置
docs/                   架构、平台指南、子系统索引、验收标准与分支保护文档
resources/              应用图标、Windows 清单与多语言资源
third_party/            随仓精简 FFmpeg 归档、许可证与构建溯源说明
tools/                  FFmpeg 构建脚本、verify-local.sh 与分支保护脚本
```

## 常见问题

**Windows 遇到锁屏界面或管理员 UAC 弹窗能控制吗？**
可以。Windows 端安装并运行 `DeskPeerService`（`LocalSystem`）后，支持跨 `winsta0\Winlogon` 与 `winsta0\Default` 桌面采集与输入、发送 `SendSAS`，并可配置同账号自动解锁。

**为什么部分手机网络或公司内网下 P2P 直连仍可能失败？**
当双方或其中一方处于端口完全随机的对称型 NAT，或防火墙封锁了外部 UDP 时，即便经过端口步长预测打洞和一次静默重试仍可能受阻；此时可点击界面上的 **使用 TURN 中继重试** 通过 `coturn` 中继建立连接。

**为什么 Windows/macOS/Android 安装时会遇到安全提示？**
目前安装包采用项目自签名证书（macOS `.dmg`、Android `.apk`）或未购买商业代码签名证书（Windows `.exe`、iOS 未签名 `.ipa`）；而应用内自动更新包与清单另行使用 Ed25519 非对称签名做端到端完整性校验。

**各平台的真机验证与已知状态在哪里查看？**
请参阅 [当前实现与验收状态](docs/implementation-status.md)。

## 更多文档

- [系统架构设计](docs/architecture.md)
- [子系统索引](docs/subsystems/README.md)
- [当前实现与验收状态](docs/implementation-status.md)
- [Android 控制端说明](docs/android.md)
- [macOS 与 Linux 平台说明](docs/platforms.md)
- [Agent 运行与部署](docs/agent.md)
- [通用服务端自部署指南（Signal / STUN / TURN / 纯公网 IP）](docs/self-hosting.md) · [Docker Compose 部署](deploy/docker/README.zh-CN.md)
- [ONIE 自动化部署参考](deploy/onie/README.zh-CN.md)
- [发布与应用内更新](docs/release.md)
- [变更验收标准](docs/code-standards.md) · [工程规范](AGENTS.md) · [错题本与教训](LESSONS.md) · [分支保护配置](docs/branch-protection.md)
- [第三方组件与许可证声明](THIRD_PARTY_NOTICES.md)

## 许可证

本项目基于 [MIT 许可证](LICENSE) 开源，版权归 (c) 2026 Syngnat 所有；第三方依赖仍遵循各自许可证，详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
