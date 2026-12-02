# DeskPeer

[English](README.md) | **简体中文**

DeskPeer 是一个自托管、P2P 优先的远程桌面应用。它由 Windows 原生客户端、Android 原生控制端、随包运行的托管 Agent 和可自行部署的控制面组成；屏幕数据优先两端直连，直连失败时才通过 TURN 中继。桌面 UI 使用 Go + [MyGo](https://github.com/egoist/mygo)，Android 控制端使用 Jetpack Compose + WebRTC，均不依赖 WebView。

> 支持 Windows x64/ARM64，并提供 Android 8.0+ 手机控制端。发布流水线也会构建 macOS 13+ arm64/amd64 自签名安装包；macOS 和 Linux 仍需完成文档列出的真机验收，Linux 暂未提供打包客户端。

## 目录

- [普通用户](#普通用户)
  - [下载安装](#下载安装)
  - [Android 手机控制端](#android-手机控制端)
  - [不用账号：远控码](#不用账号远控码)
  - [使用账号：设备列表与无人值守](#使用账号设备列表与无人值守)
  - [远程剪贴板与文件](#远程剪贴板与文件)
  - [更新](#更新)
  - [常见问题](#常见问题)
- [自托管控制面](#自托管控制面)
- [开发与贡献](#开发与贡献)
- [项目状态](#项目状态)
- [文档](#文档)
- [许可证](#许可证)

## 普通用户

### 下载安装

当前最新版是 [DeskPeer 0.0.22](https://github.com/Syngnat/deskpeer/releases/tag/v0.0.22)。Windows、macOS、Android 和可选的自托管 Server 包使用同一套 Release 标签，不再拆成平台专用标签。Windows 请按处理器架构选择一个安装器：

- [DeskPeer 0.0.22 Windows x64 安装器（12.8 MiB）](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-setup-0.0.22-amd64.exe)
- [DeskPeer 0.0.22 Windows ARM64 安装器（11.2 MiB）](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-setup-0.0.22-arm64.exe)

macOS 13+ 包使用固定自签名证书，尚未 notarize：

- [DeskPeer 0.0.22 macOS Apple 芯片版（14.2 MiB）](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-0.0.22-macos-arm64.zip)
- [DeskPeer 0.0.22 macOS Intel 版（16.1 MiB）](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-0.0.22-macos-amd64.zip)

macOS 首次启动若被 Gatekeeper 拦截，请到“系统设置 → 隐私与安全性”选择“仍要打开”，再给 DeskPeer（如果系统列出的是 DeskPeer Agent，也请允许）授予屏幕录制和辅助功能。

所有发布资产与校验值见 [SHA256SUMS](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/SHA256SUMS)。

应用内更新归档和签名清单发布在 [Syngnat/deskpeer-updates](https://github.com/Syngnat/deskpeer-updates/releases)。主 Release 只保留用户安装器和 4 个供旧客户端迁移的小体积清单，大体积 `.tar.gz` 更新包不再显示在主 Release。

安装器按当前用户安装到 `%LOCALAPPDATA%\Programs\DeskPeer`，不需要管理员权限。新安装时如果选择了其他位置，文件会放进所选目录下的 `DeskPeer` 子目录；已有安装保持原目录以便覆盖升级。安装目录会生成 `Uninstall.exe`，开始菜单中也有“Uninstall DeskPeer”快捷方式。托管 Agent 和固定版本、SHA-256 校验的 FFmpeg LGPL-2.1-or-later 运行时已包含在安装包内，不需要单独下载、安装或启动。

安装包目前没有 Windows Authenticode 签名。通过浏览器下载后，SmartScreen 可能提示“未知发布者”，需要在提示中选择 `More info` → `Run anyway`。应用内更新包使用独立的 Ed25519 签名，和 Windows Authenticode 不是同一件事。

### Android 手机控制端

Android 客户端只作为控制端：用手机控制运行 DeskPeer Agent 的电脑，不支持手机被控。当前版本要求 Android 8.0 或更新版本。

Android 0.0.22 已发布（与桌面端共用同一个 `v0.0.22` Release）：

- [Android arm64-v8a APK（推荐，27.5 MiB）](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-android-0.0.22-arm64-v8a.apk)
- [Android universal APK（模拟器和旧设备，61.7 MiB）](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-android-0.0.22-universal.apk)

arm64 包不再包含 x86、x86_64 和 32 位 ARM WebRTC 库。应用内更新会在 arm64 手机上自动选择小包，缺少对应资产时回退 universal。界面语言跟随 Android 系统语言：英文系统显示英文，简体中文系统显示中文；设置页会检查统一的 DeskPeer Release 并下载后续版本。

APK 使用项目自签名证书，系统会要求允许“安装未知应用”。安装后用现有账号登录：手机可以看到同账号下电脑的在线状态；同一账号设备可直接发起远控，不需要电脑端确认。免登录远控码仍需要电脑端本地确认，6 位无人值守 PIN 继续保留。

手机控制会话默认横屏，可切换直接触控和触控板，支持左/右键、滚轮、软键盘、组合键、多显示器以及 720p/1080p/原生画质。v1 暂不支持手机被控、剪贴板、文件传输和音频。详细安装、使用和开发说明见 [Android 手机控制端](docs/android.md)。

### 不用账号：远控码

这是最简单的临时远控方式，分享端和控制端都不需要 DeskPeer 账号。

1. 在被控电脑安装并打开 DeskPeer，进入“本机”。
2. 在“分享本机”卡片中复制 9 位远控码，发给控制方。
3. 控制方打开 DeskPeer 的“远控码”，输入远控码并发起连接。
4. 被控电脑会弹出本地确认，必须由机主点击同意后才会共享屏幕和输入；会话开始后，被控电脑会持续显示受控提示条和系统通知，机主可随时在本机断开。

远控码大约每 8 分钟刷新，旧码在 10 分钟后失效。被控电脑需要保持 DeskPeer 运行；关闭客户端后无法继续远控。每次新会话仍然需要目标端确认，远控码不能绕过无人值守 PIN。

远控码相当于临时访问凭证，不要发到公开群聊或公开仓库。

### 使用账号：设备列表与无人值守

如果希望经常控制自己的多台电脑，可以让各端登录同一个 DeskPeer 账号。登录后，本机会注册为账号下的 `target`，其他登录同一账号的客户端会在设备列表里看到它。

- 同账号设备使用服务端校验的 `trusted` 会话直接连接，目标电脑不会弹确认框。
- 免登录远控码仍会在目标电脑上弹出本地确认框。
- 无人值守连接：先在目标电脑的“设置”中开启 6 位数字无人值守 PIN，再从控制端选择无人值守模式；PIN 错误或未开启时会被拒绝。
- 从旧版本升级后，如果之前设置过无人值守密码，请在目标电脑重新设置 6 位 PIN。
- 登录态使用本机安全存储保存，重启客户端会尝试恢复；不保存账号密码。
- 退出登录会停止账号托管的 Agent，并切回免登录分享模式。

### 远程剪贴板与文件

- 文本和 PNG 图片支持双向剪贴板：在任意一端复制，稍候在另一端直接 `Ctrl+V`。
- Windows 支持文件剪贴板：在资源管理器中复制最多 32 个普通文件（总计不超过 2 GiB），另一端会先保存到 `Downloads\DeskPeer`，随后可直接在资源管理器或支持文件粘贴的应用中 `Ctrl+V`。目录暂不支持。
- 会话工具栏的“发送文件…”支持控制端发给被控端；被控端的受控提示条也提供“发送文件…”反向发送。
- 文件剪贴板需要同时允许“文件剪贴板”和“文件传输”权限；文本/图片剪贴板使用独立权限；显式文件发送需要允许“文件传输”权限。

### 更新

应用启动约 10 秒后检查一次更新，之后每天检查。设置页可以手动检查更新；未登录首页也有更新入口。

- 更新包从 GitHub Releases 下载，安装后自动重启。
- 更新归档和清单使用 Ed25519 签名，签名不匹配不会安装。
- 更新失败时可在 [Releases](https://github.com/Syngnat/deskpeer/releases) 手动下载最新安装器覆盖安装。
- 从旧版本升级时，账号登录态和窗口位置会尽量保留；如果升级后出现异常，先退出并重新登录。

### 常见问题

**“分享本机”一直显示正在准备**
确认使用 `0.0.22` 或更新的开发构建，并检查 `%APPDATA%\DeskPeer\managed-agent.log`。如果仍在旧版本，请先升级；如果日志出现 `agent exited`，把日志和版本信息一起反馈到 [Issues](https://github.com/Syngnat/deskpeer/issues)。

**远控码无效**
远控码默认 10 分钟有效。让目标电脑保持 DeskPeer 打开并重新复制当前码；不要继续使用已经过期的码。

**看不到对方设备**
确认两端连接的是同一个控制面、登录的是同一个账号，且目标电脑在线。P2P 失败时会尝试 TURN 中继，但网络策略仍可能阻止连接。

**输入或屏幕没有权限**
Windows 首次运行时如果出现防火墙或系统安全提示，请允许 DeskPeer 访问本地网络；锁屏、UAC 安全桌面和登录界面目前仍不在支持范围内。

**macOS / Linux 能直接用吗**
发布流水线会构建 macOS arm64/amd64 包，使用固定自签名证书、尚未 notarize。若首次启动被 Gatekeeper 拦截，请到“系统设置 → 隐私与安全性”选择“仍要打开”，再给 DeskPeer（如果系统列出的是 DeskPeer Agent，也请允许）授予屏幕录制和辅助功能。Linux 仍需按 [平台文档](docs/platforms.md) 从源码构建。

## 自托管控制面

控制面负责账号、设备目录、信令和 TURN 临时凭证，不承载普通 P2P 媒体；只有在 ICE 无法直连时才使用 coturn 中继。

开发环境可以直接运行：

```sh
go run ./cmd/deskpeer-server serve
```

生产部署、coturn、证书和 systemd 配置见 [ONIE 部署说明](deploy/onie/README.md)。无界面 Agent、Windows 服务和诊断变量见 [Agent 运行与部署](docs/agent.md)。Cloudflare 的 `signal`、`turn`、`stun` 记录必须保持 DNS-only（灰云）；不要把 TURN/STUN 放到 Cloudflare 代理后面。

生产环境需要自行管理：

- 控制面数据库和备份。
- TLS 证书与续期。
- TURN secret、Cloudflare Token、私钥和其他凭据。
- 防火墙、限流、日志保留和服务器升级。

不要把这些文件或凭据提交到仓库，也不要发到公开 Issue。

## 开发与贡献

### 环境要求

- Go 1.27.3。
- Android 控制端需要 JDK 21、Android SDK Platform 36 和 Build Tools 36.0.0。
- Android 工程位于 `android/`，使用 Jetpack Compose、WebRTC Android SDK 和 Gradle Wrapper。
- Windows 桌面构建需要 CGO 和 MinGW/UCRT64 工具链。
- 仓库使用 MyGo；命令行通过 `go tool mygo` 调用，不需要额外安装全局 `mygo`。
- 普通构建只读取 `third_party/ffmpeg/` 的最小媒体包；仅重新生成 FFmpeg 时需要 MSYS2 UCRT64 的 make、
asm 和 pkgconf。
- Windows 和 macOS 用户都不需要单独安装 FFmpeg。Windows `mygo build` 会运行 `cmd/deskpeer-mediaprep`，校验并解压仓库内最小 LGPL FFmpeg 运行时；macOS Release CI 会在对应架构 runner 上构建静态 minimal FFmpeg，嵌入 `DeskPeerAgent.app/Contents/Resources/ffmpeg/` 并随主程序一起签名。开发版仍可使用系统 `PATH` 中的 FFmpeg；macOS 本地开发需要打包运行时可运行 `tools/build-ffmpeg-minimal-macos.sh` 后把产物传给 `deskpeer-buildprep -macos-ffmpeg-root`。
- macOS 真实采集后端需要 macOS + Xcode/CGO，不能把 Linux 交叉构建产物当成 macOS 真机通过。

Windows PowerShell 示例：

```powershell
$env:GOTOOLCHAIN='local'
$env:CGO_ENABLED='1'
$env:CC='C:\msys64\ucrt64\bin\gcc.exe'
$env:PATH='C:\msys64\ucrt64\bin;'+$env:PATH

go mod download

go tool mygo dev
```

`mygo dev` 不会执行 `buildCommand`。仓库通过 `devCommand` 先运行 `cmd/deskpeer-devprep`：它会重建当前平台 Agent、准备 Windows FFmpeg 运行时，完成后才开放 MyGo 等待的就绪地址并启动 App。Windows 上修改 Agent 代码后按 `r`，仍会由开发版过期检查重新构建 Agent。

`go tool mygo dev` 启动的是开发版，标题会显示 `v0.0.22-dev` 这类带 `-dev` 的版本；正式打包构建不会带这个后缀。`mygo build` 仍执行生产 `buildCommand`，发布包和更新包不受开发门闩影响。

在 macOS 上，`go tool mygo dev` 默认会保持挂载在当前终端，以便持续输出日志并在改动保存后正常热重载（仅正式打包版从终端直接启动时仍会自动通过 LaunchServices 拉起一次）；由于从终端启动的开发进程会将“屏幕录制”和“辅助功能”权限归属到终端，验收 macOS 权限时请使用签名包启动命令（或显式设置 `DESKPEER_MAC_RELAUNCH=1`）：

```sh
make mac-dev-open
```

Android 控制端：

```powershell
cd android
.\gradlew.bat testDebugUnitTest lintDebug assembleDebug
```

连接模拟器或真机后可以运行 Compose 截图与交互测试：

```powershell
.\gradlew.bat connectedDebugAndroidTest
```
### 常用命令

```powershell
# 全部测试和静态检查
go test ./...
go vet ./...

# 构建客户端，不含 NSIS 安装器
go tool mygo build -skip-installer

# 构建 Windows 安装器
go tool mygo build

# Makefile 快捷入口
make test vet client
```

Agent、探针、服务助手和控制面的单独构建命令见 [Makefile](Makefile)。

### Fork 后连接自己的服务

开发时可以用 `DESKPEER_URL` 临时指向自己的控制面：

```powershell
$env:DESKPEER_URL='https://signal.example.com:8443'
go tool mygo dev
```

如果要发布自己的客户端默认连接自己的服务器，需要修改：

- `cmd/deskpeer/main.go` 和 `cmd/deskpeer-agent/main.go` 中的 `defaultServerURL`。
- `deploy/onie/` 中的域名、证书、TURN 地址和防火墙配置。
- `mygo.json` 的 `updates.github`，换成自己的更新仓库。
- 更新签名公钥 `mygo.json.updates.publicKey`；用 `go tool mygo keygen` 生成自己的密钥对，私钥只放本机或 CI secret。

不要在 fork 中沿用上游的更新私钥，也不要把任何私钥、数据库、TURN secret 或 Cloudflare Token 提交到仓库。配置说明见 [发布与在线更新](docs/release.md) 和 [ONIE 部署](deploy/onie/README.md)。

### 架构概览

```text
Android（Jetpack Compose 控制端）      DeskPeer.exe（Windows 控制端 + UI）
                 \                         /
                  \  WebSocket 信令 + WebRTC /
                   ▼                       ▼
              deskpeer-server：账号、设备目录、信令、访客令牌、TURN 临时凭证
                   │
                   ▼
deskpeer-agent.exe（被控端）
        │
        ├── 登录模式：账号下持久化 target
        └── 无登录模式：匿名临时 target + 远控码

媒体：VP9/VP8/AV1 RTP + DataChannel；默认只走 P2P 直连，TURN 中继需要手动选择
```

更完整的信任边界、会话流程、消息格式和部署设计见 [整体架构](docs/architecture.md)。修改协议、安全、部署或媒体行为前，先读这份文档。

### 仓库结构

```text
cmd/
  deskpeer/           客户端 UI、设备管理、托管 Agent 生命周期
  deskpeer-agent/     被控端 Agent、采集、输入、音频和会话
  deskpeer-server/    控制面
  deskpeer-service/   Windows 服务助手
  deskpeer-probe/     无 UI 媒体验收探针
  deskpeer-mediaprep/ 构建时准备最小 FFmpeg LGPL 运行时
  android/            Android 控制端（Jetpack Compose + WebRTC）
internal/             协议、认证、会话、采集、剪贴板、文件传输等
deploy/               Agent 和 ONIE 部署资源
docs/                 架构、平台、发布和实现状态
resources/            客户端打包资源
third_party/          FFmpeg 最小运行时归档、许可证和构建说明
tools/                可复现的媒体构建工具
```

### 测试与验收

```sh
go test ./...
go vet ./...
go tool mygo build -skip-installer
```

Android：

```sh
cd android
./gradlew testDebugUnitTest lintDebug assembleDebug
```

新增协议、客户端或平台代码时，请同时补对应单元测试或集成测试。UI 交互、窗口和布局改动遵守 [AGENTS.md](AGENTS.md)，并在提交说明中写清验收范围；不要用“构建通过”代替真实设备/真实会话验收。

### 贡献流程

1. 先搜索 [Issues](https://github.com/Syngnat/deskpeer/issues)，避免重复工作。
2. Fork 仓库并从 `main` 建分支。
3. 保持改动聚焦，提交前运行 `go test ./...` 和 `go vet ./...`。
4. 更新受影响的文档；协议、安全或部署变化必须同步架构文档。
5. 提交 Pull Request，说明改动、测试方式、未覆盖的边界和平台验证情况。

不要在 PR、日志、截图或 Issue 中提交密码、私钥、数据库、TURN secret、Cloudflare Token 或真实远控码。

发布和签名更新流程只由维护者执行，见 [发布与在线更新](docs/release.md)。

## 项目状态

- `0.0.22` 发布 Windows x64/ARM64 安装器、内含静态 FFmpeg 的 macOS arm64/amd64 zip 和 Android APK。默认只走 P2P，TURN 中继需要手动选择。Windows ARM64 通过 Windows 11 x64 模拟使用随包 FFmpeg；失败时报告明确的 RTP 视频错误，不再回退 JPEG。
- Windows 11 x64 已完成核心会话、屏幕、输入、系统音频和无人值守验收；双向文本/PNG/文件剪贴板与双向文件传输已实现，其中文件剪贴板仍需双机人工验收；免登录分享已完成码生成和匿名加入验证，跨机真实画面/输入验收仍待补。
- Windows 10 22H2、macOS 13+、Ubuntu 24.04 仍需对应真机验收。
- 屏幕主链路在自动模式下默认 VP8 RTP，VP9 作为手动选择的高压缩率选项，VP9/AV1 失败最多自动降 VP8，VP8 再失败就停止并明确报错，不再回退 JPEG。AV1 仅在双方都声明支持且用户显式选择时作为实验选项。本机 VP9/VP8 编码、RTP 回环、IVF 重建和 FFmpeg 解码已通过；真实双机 1080p30/60 的帧率、清晰度、输入延迟和丢包恢复仍待验收。H.264 已不再协商、编码或解码。Opus RTP、AEC/NS/AGC 和高帧率游戏串流仍是后续工作。
- 安装器尚未做 Windows Authenticode 签名；锁屏、登录界面和 UAC 安全桌面采集仍未支持。
- Android 控制端已完成 Compose UI、账号/远控码、PIN、VP9/VP8/AV1 RTP 显示、macOS 权限错误中文化和输入链路；codec 能力探测、多轨预协商和 VP9/AV1→VP8 回退已实现，VP8 再失败会报告视频错误。实体手机的 1080p 温度、Wi-Fi/TURN 和长时间稳定性仍需最终验收。
- 详细验收记录见 [当前实现与验收](docs/implementation-status.md)，不要把它当作用户安装说明。

## 文档

- [整体架构](docs/architecture.md)
- [当前实现与验收](docs/implementation-status.md)
- [Android 手机控制端](docs/android.md)
- [macOS 与 Linux 平台](docs/platforms.md)
- [发布与在线更新](docs/release.md)
- [第三方组件与许可证](THIRD_PARTY_NOTICES.md)
- [Agent 运行与部署](docs/agent.md)
- [ONIE 部署](deploy/onie/README.md)

## 许可证

本项目采用 [MIT License](LICENSE)，Copyright (c) 2026 Syngnat。

你可以在保留版权声明和许可证文本的前提下使用、修改、合并、发布、再授权或销售本项目。第三方依赖仍分别遵循各自仓库中的许可证。
