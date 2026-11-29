# DeskPeer

DeskPeer 是一套面向个人和小团队的自托管远程桌面应用：设备之间优先直连，NAT 穿透失败时才通过 TURN 中继；桌面端使用 Go + [MyGo](https://github.com/egoist/mygo) 原生 UI，不依赖 WebView。

Windows 11 已完成核心会话闭环；Windows 10 22H2、macOS 13+ 与 Ubuntu 24.04 仍以真机验收为准。macOS/Linux 已有构建骨架和平台接口。

## 下载与安装

当前正式支持 Windows x64。普通用户只需要下载这一个安装器：

- [DeskPeer 0.0.4 Windows 安装器](https://github.com/Syngnat/deskpeer/releases/download/v0.0.4/deskpeer-setup-0.0.4-amd64.exe)

安装后直接运行即可；托管 Agent 已打包在安装器内，不需要单独下载或启动。完整更新归档、更新清单和校验和由客户端或安装脚本使用；服务端包属于单独的运维发布，不是普通用户需要手动下载的文件。

macOS 13+ 和 Linux 客户端尚未发布正式安装包，仍处于构建和真机验收阶段。

## 已实测能力

- 自助注册、账号登录、设备注册、设备列表和短期令牌；refresh token 使用本机安全存储，重启或开发热重载后自动恢复登录，不保存密码。
- 单客户端模式：安装包内置托管 Agent，登录后自动注册本机 `target`、启动后台远控并生成远控码；无需单独安装、配置或启动 Agent。
- WebRTC 会话协商，P2P 优先，强制 TURN 时实际选中 `relay ↔ relay`。
- 2560×1440 屏幕采集与传输，支持 30/60/120/240 目标帧率和原生/比例分辨率档位；MyGo 会话窗口已构建通过，逐按钮交互回归待补。
- 鼠标移动/点击/滚轮，以及键盘 Unicode 文本、VK 和物理 HID 键码注入均已实测。
- Windows WASAPI 系统声音回环与麦克风采集，WinMM PCM16 播放。
- 文本与 PNG 剪贴板双向同步已实测，8 MiB 上限，内容哈希抑制回环。
- 840 KB 文件分块传输、`.part` 临时文件、路径穿越防护和 SHA-256 校验。
- 显示器列表与按 ID 切换已实现并有选择单测；当前测试机只有一块物理显示器，双屏切换尚待真机复核。
- Agent 信令断线自动重连和令牌刷新。
- 主窗口与会话窗口通过 MyGo `StateKey` 记住位置、尺寸和最大化状态；显示器变化导致旧坐标不可用时自动回退到可见区域。
- 无人值守密码：本机 Argon2id 哈希、目标设备 X25519/AES-GCM 加密、单次会话授权和失败限流；真实控制面验收为正确密码接受、错误密码拒绝、关闭后拒绝。
- Attended 本地确认：确认前暂存 offer/ICE，确认后建立真实 P2P 会话；自动批准 E2E 收到 2560×1440 画面，系统弹窗真人点击仍待逐平台验收。

控制面和 coturn 已部署在 ONIE（越南胡志明），Cloudflare 的 `signal`、`turn`、`stun` 记录均为 DNS-only 灰云；2026-11-28 用 `cf` CLI 复核为 A 记录、`23.132.252.108`、`proxied=false`。完整验收记录见 [实现状态](docs/implementation-status.md)。

## 当前实现与设计目标

当前屏幕通过独立 DataChannel 发送 JPEG：帧率可选 30/60/120/240，默认由被控端显示器的刷新率决定（240Hz → 240，165Hz → 120，60Hz → 60）；分辨率默认目标显示器原生尺寸，并提供按宽高比生成的 1080p/720p 等档位。检测到 TURN relay 时，发送尺寸会自动限制为 1280×720 并降低质量；文件传输期间降到 1 fps。2026-11-28 的实机 P2P 测试中，2560×1440 约 10.4 fps，60 fps + 1280×720 约 12.6 fps；240 fps 是可选目标档位，不代表当前 JPEG 管线已经达到 240 fps，真正的高帧率仍需要后续 H.264/VP9 硬件编码和 RTP 媒体管线。音频通过独立 DataChannel 发送 PCM16。macOS/Linux 的平台后端代码已补齐；Linux 已交叉构建并执行纯逻辑测试，macOS 的 CGO 后端仍需在 Mac 上编译和真机验收，见平台文档。

后续目标是 H.264/VP9 + Opus RTP、硬件编码、AEC/NS/AGC 和 UAC 安全桌面输入，这些仍是未完成项。Windows 服务助手已完成管理员安装并实测；attended 会话已接入目标端本地确认弹窗，Windows 原生弹窗已自动点击验证，Linux/macOS 仍需人工验收。

## 构建

要求 Go 1.27.3+、Windows 上可用的 CGO/MinGW 工具链。

```sh
go test ./...
go vet ./...
go build -o dist/deskpeer-agent-windows-amd64.exe ./cmd/deskpeer-agent
go build -trimpath -ldflags "-s -w" -o dist/deskpeer-probe-windows-amd64.exe ./cmd/deskpeer-probe
go tool mygo build -skip-installer  # 仅构建 DeskPeer.exe
go tool mygo build                  # 额外生成 NSIS 安装包
```

Linux/macOS Agent 可交叉编译；macOS 的真实 ScreenCaptureKit/CGEvent 后端需要在本机使用 CGO：

```sh
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -o dist/deskpeer-agent-linux-amd64  ./cmd/deskpeer-agent
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o dist/deskpeer-agent-darwin-amd64 ./cmd/deskpeer-agent
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o dist/deskpeer-agent-darwin-arm64 ./cmd/deskpeer-agent
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -o dist/deskpeer-server-linux-amd64 ./cmd/deskpeer-server
```

macOS 真机后端在 macOS 上使用 CGO 构建：

```sh
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -o dist/deskpeer-agent-darwin-arm64 ./cmd/deskpeer-agent
CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -o dist/deskpeer-agent-darwin-amd64 ./cmd/deskpeer-agent
```

## 运行

控制面：

```sh
go run ./cmd/deskpeer-server serve
```

默认开放自助注册。需要关闭注册时设置 `DESKPEER_REGISTRATION_OPEN=0`。管理员仍可用 `deskpeer-server admin create-user` 预建账号。

### 单客户端运行

普通用户只需要安装并登录 DeskPeer。客户端会自动从安装目录启动随包分发的托管 Agent，使用当前账号的受保护会话注册本机 `target` 设备并生成远控码；不需要再单独安装、配置或启动 Agent。托管 Agent 随客户端正常退出而停止；客户端异常退出时，父进程看门狗会在 5 秒内结束它。

### 免登录远控码

目标电脑的 DeskPeer 客户端登录后会自动启动随包分发的托管 Agent，并使用当前账号注册本机为被控端；临时控制它的电脑不需要 DeskPeer 账号。托管 Agent 启动后会立即生成 9 位远控码，每 8 分钟刷新一次，码有效期为 10 分钟；桌面端在“分享本机”卡片里显示并允许复制。

控制端打开 **Remote code**，输入远控码即可发起连接。成功后服务端签发仅内存保存的访客令牌（默认 12 小时），访客会话只能连接到配对的目标设备，且每次都走目标端本地确认；访客不能使用无人值守模式绕过确认。访客 ID 不写入设备表，也不会出现在账号设备列表或在线状态广播中。`deskpeer-server` 重启会清空服务端内存中的远控码和访客令牌；托管 Agent 重启会重新生成并覆盖本机显示的远控码，旧码在服务端 10 分钟 TTL 内仍可能有效。

当前状态：服务端集成测试已覆盖远控码配对、访客 WebSocket 路由、令牌有效期和拒绝无人值守绕过；真实跨账号双机画面验收尚未执行。

### 独立/无界面 Agent（可选）

桌面客户端会自动管理自己的托管 Agent。以下环境变量和独立 `deskpeer-agent.exe` 仅用于无界面、服务或诊断场景：

```sh
DESKPEER_URL=https://signal.syngnat.top:8443
DESKPEER_EMAIL=user@example.com
DESKPEER_PASSWORD=...
DESKPEER_DEVICE_NAME=Office-PC
```

或用 `DESKPEER_CREDENTIALS_FILE` 指向包含 `email=`、`password=` 的 0600 文件。可选诊断变量：

- `DESKPEER_FORCE_TURN=1`：只使用 relay 候选，验证 coturn 兜底。
- `DESKPEER_TURN_IP=<ip>`：在被本地代理 Fake-IP 拦截时，把 `turn:` UDP/TCP URL 显式改到真实 IP；`turns:` 仍保留域名以匹配证书。
- `DESKPEER_DOWNLOAD_DIR`：文件接收目录，默认 `Downloads/DeskPeer`。
- `DESKPEER_GUEST_CODE_PATH`：独立 Agent 的远控码状态文件，默认 `%AppData%\DeskPeer\guest-code.json`；桌面客户端使用自动管理的托管远控码文件。
- `DESKPEER_UNATTENDED_PATH`：无人值守状态文件，默认 `%AppData%\DeskPeer\unattended.json`；Agent 与控制端必须指向同一文件。
- `DESKPEER_AUTO_APPROVE_ATTENDED=1`：仅用于 headless/CI，自动同意 attended 会话；生产设备不要设置。

控制端顶栏的 `Security` 可为本机托管 Agent 设置无人值守密码。密码只在本机保存 Argon2id 哈希；连接时控制端用目标设备的 X25519 公钥加密。未启用或密码错误时 Agent 会拒绝无人值守会话。

### 独立 Agent 配置文件与开机启动（可选）

`deskpeer-agent --config <path>` 读取 JSON 配置；环境变量仍优先于配置文件。示例：

```json
{
  "url": "https://signal.syngnat.top:8443",
  "email": "agent@example.com",
  "credentials_file": "credentials.txt",
  "device_name": "Office-PC",
  "force_turn": false,
  "log_file": "agent.log"
}
```

`credentials.txt` 使用 `email=` / `password=` 两行，放在用户配置目录并限制 ACL。相对路径按 `agent.json` 所在目录解析。配置样例见 `deploy/agent/agent.json.example` 和 `deploy/agent/credentials.example`。

当前用户登录后自启（Windows）：

```powershell
deskpeer-agent.exe autostart install --config "$env:APPDATA\DeskPeer\agent.json"
deskpeer-agent.exe autostart status
deskpeer-agent.exe autostart uninstall
```

自启写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`；它只覆盖登录后的用户会话，不包含 Windows 服务、预登录启动或 UAC 安全桌面。当前启动的是控制台版 Agent，登录时可能短暂出现控制台窗口。

### Windows 服务助手（试验性）

需要管理员权限。服务以 LocalSystem 运行，在活动控制台用户会话中以隐藏窗口启动 Agent：

```powershell
deskpeer-service.exe check --agent "C:\DeskPeer\deskpeer-agent.exe" --config "$env:APPDATA\DeskPeer\agent.json"
deskpeer-service.exe install --agent "C:\DeskPeer\deskpeer-agent.exe" --config "$env:APPDATA\DeskPeer\agent.json"
deskpeer-service.exe status
deskpeer-service.exe uninstall
```

服务只负责会话启动和 Agent 重启，不承载媒体。2026-11-28 已用管理员 PowerShell 完成安装与验收：`DeskPeerService` 为 Running/Automatic/LocalSystem，Agent 在控制台会话 3 启动且 SessionId 匹配，杀 Agent 后自动重启，停止/启动服务均通过；HKCU Run 已清空避免双开。登录界面、锁屏和 UAC 安全桌面的采集仍未实现。Agent 自身日志写到配置的 `log_file`（示例为同目录 `agent.log`），服务日志在 `%ProgramData%\DeskPeer\service.log`。

自动化验收脚本：`deploy/agent/verify-service.ps1`。非管理员先运行 `-CheckOnly`；管理员运行会安装服务、检查 Agent 是否在用户会话、测试 Agent 自动重启和停启服务；`-Uninstall` 可在验收后卸载。

## 应用内更新

从 `0.0.1` 起，DeskPeer 使用 MyGo 原生 Updater 从公开仓库 `Syngnat/deskpeer` 的 GitHub Releases 更新：

- 启动约 10 秒后检查一次，之后每天检查；登录页和设备页都有 **Check for updates**。
- 更新窗口显示版本与 release notes，支持安装、跳过此版本、稍后提醒和以后自动下载安装。
- 更新包使用 Ed25519 签名，客户端内置对应公钥；签名不匹配的包不会安装。
- Windows 安装器安装到当前用户的 `%LOCALAPPDATA%\Programs\DeskPeer`，不需要管理员权限即可原地更新。

当前发布：[DeskPeer 0.0.4](https://github.com/Syngnat/deskpeer/releases/tag/v0.0.4)。

发布流程见 [发布与在线更新](docs/release.md)。签名私钥只保存在本机发布目录或 GitHub Actions secret 中，不能提交到仓库。

## 目录

```text
cmd/
  deskpeer/           MyGo 客户端 + 托管 Agent 管理
  deskpeer-agent/     托管/独立被控端 Agent
  deskpeer-service/   Windows 服务助手（LocalSystem 会话启动）
  deskpeer-probe/     无 UI 媒体会话验收探针
  deskpeer-server/    ONIE 控制面
internal/
  agentcfg/           Agent JSON 配置
  autostart/          多平台用户登录自启
  auth/               密码、令牌、TURN HMAC
  capture/            屏幕与显示器采集
  input/              Windows SendInput 与跨平台接口
  clipboard/          Windows 原生剪贴板
  filetransfer/       文件分块和接收端校验
  audio/              WASAPI 采集、PCM 帧、WinMM 播放
  session/            Pion Peer 与 DataChannel
  protocol/           信令和数据通道消息
  securemsg/          无人值守密码的 X25519/HKDF/AES-GCM 封装
  unattended/         本机 Argon2id 状态、授权门禁和失败限流
  consent/            attended 会话目标端本地确认
  server/             控制面 HTTP/WebSocket
deploy/onie/          systemd、coturn、证书和 UFW
```

## 文档

- [整体架构](docs/architecture.md)
- [当前实现与验收](docs/implementation-status.md)
- [macOS 与 Linux 平台后端](docs/platforms.md)
- [ONIE 部署](deploy/onie/README.md)
- [发布与在线更新](docs/release.md)

## 非目标

- 不做商业多租户计费、运营后台和跨组织权限系统。
- 不做服务端画面转码或录制；TURN 只转发加密流量。
- 不做 HDR、4K60 游戏串流和主机级指针锁定。
- 不把 Cloudflare 当 TURN 代理。
