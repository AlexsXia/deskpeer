# 实现状态与验收记录

更新时间：2026-11-29
环境：Windows 11 客户端 + ONIE（Ubuntu 26.04，4 vCPU / 8 GiB，越南胡志明，公网 23.132.252.108）

## 1. 结论

Windows 核心会话闭环已打通并通过两条真实传输路径验收：

- P2P：选中 `srflx ↔ host`。
- 强制 TURN：双方均只收集 relay 候选，选中 `relay ↔ relay`。
- 两条路径均验证了 2560×1440 画面、鼠标注入、剪贴板回写、840,000 字节文件、系统声音和麦克风。

这证明控制面、coturn、信令、WebRTC、DataChannel 和 Windows 采集/输入链路不是只通过了单元测试，而是完成了实际转发与会话。

## 2. 控制面与 coturn

- `deskpeer-server.service`：active。
- `coturn.service`：active。
- 公网 `https://signal.syngnat.top:8443/healthz`：HTTP 200。
- Cloudflare DNS：2026-11-28 用 `cf` CLI 复核，`signal`、`turn`、`stun` 均为 A 记录、指向 `23.132.252.108`、`proxied=false`。
- 证书：Let's Encrypt，SAN 包含 `signal`、`turn`、`stun`，有效期至 2027-02-26；2026-11-28 `certbot renew --dry-run` 成功。
- UFW：8443/tcp、3478/udp、3478/tcp、5349/tcp、50000-60000/udp 已放行。
- `turnutils_uclient`：完成 relay allocation、channel bind，双方各发送/接收 300 字节，丢包 0。
- 10 路 TURN 并发：5 个 `turnutils_uclient` 进程各 2 个 client，10 个 allocation 全部成功，每进程双向 6000 字节，丢包 0。
- 通过公网向 3478/udp 和 relay 端口发送探针，ONIE 的 tcpdump 收到全部数据，确认 1:1 NAT 的 relay 端口段可达。

### TURN 配额根因修复

原先 `/ice` 对同一用户每次返回相同 TURN 用户名。Pion 在 offerer 上创建多个 relay allocation 后，answerer 再申请时收到：

```text
486 Allocation Quota Reached
```

修复方式是 TURN 用户名加入每次请求的 8 字节随机 nonce：

```text
<expiry>:<user_id>:<nonce>
```

coturn 的 `user-quota=4`、`total-quota=40` 保持不变；控制器和 Agent 各自获取独立用户名后，forced TURN 成功。回归测试已覆盖“两次 `/ice` 用户名必须不同”。

> 2026-11-29 起无人值守凭据改为 6 位数字 PIN；以下 2026-11-28 的验收记录保留当时原文。

### 无人值守验收

2026-11-28 用真实测试账号、真实 ONIE 控制面和独立 Agent 进程完成：

```text
attended: accepted
correct password: accepted
wrong password: rejected (Unattended access is not enabled or the password is incorrect.)
disabled: rejected (Unattended access is not enabled or the password is incorrect.)
```

- 密码只以 Argon2id 哈希保存在 Agent 本机；Unix 平台写入后设为 0600，Windows 依赖当前用户配置目录 ACL。
- 控制端使用目标设备已注册的 X25519 公钥，以 HKDF-SHA256 + AES-GCM 加密密码。
- 加密封装绑定 `<session_id>:<controller_device_id>:<target_device_id>`，不能跨会话重放。
- Agent 只对通过认证的请求签发 30 秒、单次使用的 offer 授权；错误密码和关闭状态不会创建 PeerConnection。
- 当前 Agent 进程内连续 5 次失败会阻止无人值守尝试 30 秒；重启后计数重置。

### Attended 本地确认验收

2026-11-28 用真实 ONIE 控制面、独立 Agent 和 `DESKPEER_AUTO_APPROVE_ATTENDED=1` 自动化开关完成：

```text
awaiting local approval
session request approved mode=attended
session accepted
peer state=connected
ice local=srflx remote=host
screen frame 2560x1440 jpeg=130697 bytes
```

这验证了 attended 确认状态机、确认前 offer/ICE 暂存、确认后 accept/answer 和真实 WebRTC 画面链路。Windows `MessageBoxTimeoutW` 已用原生窗口消息自动点击 Yes/No，验证两种返回值和默认 No 按钮；Linux zenity、macOS osascript 的逐平台人工验收仍需补。

### 单客户端托管 Agent 验收（2026-11-29）

使用本地临时控制面和临时账号，只启动 `build/windows-amd64/DeskPeer.exe` 验证：

- 客户端自动恢复登录，静默注册 controller 和本机 `target` 设备。
- 客户端自动拉起同目录的 `deskpeer-agent.exe`，Agent 日志显示 `session=true`、`agent online`。
- 本机卡片显示“已就绪”，分享卡生成 9 位远控码。
- 退出登录后，托管 Agent 进程数从 1 变为 0。
- 强制杀死客户端进程后，父进程看门狗在 5 秒内回收托管 Agent。
- 本轮未执行真实跨账号双机画面验收。

### 匿名分享验收（2026-11-29）

- 生产控制面曾因旧版本拒绝 `role` 字段导致托管 Agent 登录后反复退出；更新 ONIE 服务端后已恢复。
- 开发客户端退出账号后，托管 Agent 以 `DESKPEER_SHARE_ONLY=1` 启动，日志出现 `starting share agent`、`share target ready`、`share target online`。
- “本机”页生成 9 位远控码，没有再卡在“准备本机远控分享”。
- 使用该远控码调用 `POST /api/v1/guest/join` 成功，返回临时 target、访客设备 ID 和访客令牌。
- 尚未执行匿名分享的跨机真实画面/输入会话验收。

## 3. P2P 验收

结果摘要：

```text
ice local=srflx remote=host
screen frame 2560x1440 jpeg=129816 bytes
screen_frames=46 screen_bytes=5615748
audio_packets=473 audio_bytes=919512
mic_packets=10 mic_bytes=19440
file transfer verified 840000 bytes
input cursor moved (989,389) -> (341,191), restored
clipboard text+PNG verified
```

通过项：

- 浏览器外的 MyGo 会话窗口构建通过。
- 屏幕通道使用 unordered DataChannel，并设 2 秒重传上限；relay 模式自动缩放到 1280×720、降低质量与帧率，避免大 JPEG 分片阻塞音频/控制。
- 鼠标通过 SendInput 注入并恢复原位。
- 剪贴板文本写入远端后被本机读取验证。
- 文件经过分块、`.part`、SHA-256 和目录边界校验后落盘。
- 系统声音和麦克风分别走独立 DataChannel。

### 视频档位与刷新率验收（2026-11-28）

本轮新增目标帧率和分辨率档位后，使用新编译的 Windows Agent、控制端探针和真实 ONIE 控制面复测。测试机显示器上报 `2560×1440 @ 240Hz`。

默认档位（探针不发送 `video.settings`）：

```text
monitor id=0 name="Display 1" size=2560x1440 refresh=240Hz primary=true
video settings fps=240 width=2560 height=1440 refresh_hz=240
first screen frame 2560x1440 header=2560x1440 seq=1
probe result screen_frames=156 screen_bytes=13402040 measured_fps=10.4
```

显式 `--fps 60 --width 1280 --height 720`：

```text
requested video fps=60 size=1280x720
first screen frame 1280x720 header=1280x720 seq=1
probe result screen_frames=125 screen_bytes=3376500 measured_fps=12.6 last_screen=1280x720
```

强制 TURN（`--force-turn`）：

```text
ice local=udp4 relay 23.132.252.108:59236 remote=udp4 relay 23.132.252.108:50837
first screen frame 1280x720 header=1280x720 seq=1 bytes=24601
probe result screen_frames=4 screen_bytes=98404 measured_fps=0.3 last_screen=1280x720
```

Agent 日志同时记录：

```text
peer state=connected
selected transport relay=true
video settings fps=240 width=2560 height=1440 refresh_hz=240
relay frame size capped width=1280 height=720 requested_width=2560 requested_height=1440
```

结论：

- 默认档位会选择不超过刷新率的最高选项；本机 240Hz 实测为 240，分辨率默认为原生 2560×1440。
- 显式 60fps + 1280×720 的控制消息生效，最后收到的画面为 1280×720。
- TURN 下不再发送 2560×1440 大帧，强制中继首帧即为 1280×720。
- 240fps 是可配置目标档位，不代表当前 JPEG DataChannel 管线已达到 240fps；2560×1440 P2P 实测约 10.4fps，60fps/720p 约 12.6fps。若要真正达到 240fps，需要后续 H.264/VP9 硬件编码和 RTP 媒体管线。
- 期间发现 Agent 连续注册两个 `OnConnectionStateChange`，后注册的回调覆盖了中继检测回调，导致 `relayTransport` 永远为 false；已合并为单一回调，并由本次强制 TURN 日志验证。

## 4. 强制 TURN 验收

> 以下为视频档位改动前的早期记录；新版强制 TURN 首帧已限制为 1280×720，结果见上一节。

通过 `DESKPEER_FORCE_TURN=1` 强制双方 relay-only；本机 DNS 被代理 Fake-IP 污染时使用 `DESKPEER_TURN_IP=23.132.252.108` 做诊断覆盖。

结果摘要：

```text
answer candidate lines 6
ice local=relay remote=relay
screen frame 2560x1440 jpeg=112817 bytes
screen_frames=5 screen_bytes=561983
audio_packets=273 audio_bytes=530712
mic_packets=2 mic_bytes=3888
file transfer verified 840000 bytes
input cursor moved (989,389) -> (341,191), restored
clipboard text+PNG verified
```

TURN 下画面帧率明显低于 P2P。文件传输期间 Agent 将画面降到 1 fps、质量降到 40，并限制 screen 缓冲，避免可靠画面帧饿死文件通道。

### TURN 长会话与信令韧性（最终 Agent）

2026-11-28 23:03:07 至 23:14:29，使用最终 Agent 完成 682.6 秒强制 TURN 会话，并在线重启了一次控制面：

- ICE 选中 `relay ↔ relay`，TURN 用户名默认有效期改为 12 小时；旧的 10 分钟值会在第 10 分钟刷新 allocation 时收到 401，已修正。
- 控制面 WebSocket 中断时，探针记录 `signal disconnected; keeping media session`，未结束已建立的媒体；Agent 约 4 秒后重连信令。
- 最终结果：`screen_frames=33`、`screen_bytes=2832534`、`audio_packets=1080`、`audio_bytes=2099520`、`control=1`。
- 12 次分钟采样全部 `Running`，Agent PID 35132 / SessionId 3 始终未变；Agent 内存 19.3–86.7 MB，探针 16.5–26.9 MB。
- 结束时无人值守关闭、临时凭据与身份删除、探针设备删除，设备表恢复为 3 条。
- relay 模式目标为 1280×720、约 2.5 fps；当前 ONIE 中继链路实测吞吐仍明显低于 P2P，33 帧/11.4 分钟，属于可用的低带宽兜底而非高清串流。

## 5. 音频底层验收

本机 WASAPI 混音格式为 48 kHz、双声道、32 位 IEEE float。转换到 PCM16 后：

- 系统回环：193 包，370,560 字节，峰值 32,761。
- 麦克风：139 包，266,880 字节，峰值 1,214。
- WinMM 播放器：无错误。
- 独立 WASAPI 探针与应用内 DataChannel 验收均通过。

当前使用 PCM16 over DataChannel，不依赖 libopus DLL。Opus/RTP、AEC/NS/AGC 属于后续目标。

## 6. 构建与测试

已通过：

```text
go test ./...
go vet ./...
DESKPEER_INPUT_E2E=1 go test -count=1 -run TestWindowsInputInjectionE2E -v ./internal/input
DESKPEER_CAPTURE_E2E=1 go test -count=1 -run TestCaptureCurrentMonitorE2E -v ./internal/capture
DESKPEER_CONSENT_E2E=1 go test -count=1 -run TestWindowsConsentDialogClick -v ./internal/consent
go build ./cmd/deskpeer-agent
go tool mygo build
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build ./cmd/deskpeer-agent
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./cmd/deskpeer-agent
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build ./cmd/deskpeer-server
```

Windows 自启注册表闭环已实测：`deskpeer-agent autostart install --config <tmp>` → `status` 返回带引号的启动命令 → `uninstall` → `status` 返回未安装。测试值已清理。

Windows 服务预检已实测：`deskpeer-service check --agent <exe> --config <tmp>` 输出 `check OK` 和最终 Agent 命令；`deploy/agent/verify-service.ps1 -CheckOnly` 也已通过。Agent `log_file` 已用不可达控制面做端到端验证，日志写入 `starting agent` 和 `login failed`。

macOS 真机后端必须在 macOS + CGO 环境构建；本 Windows 环境只验证了 `CGO_ENABLED=0` 的构建骨架，不能视为 macOS 真机通过。

Linux 平台纯逻辑测试已把交叉编译的 `input`、`audio`、`clipboard`、`capture` 测试二进制复制到 ONIE（Ubuntu 26.04）执行，全部通过；其中 `TestCaptureWaylandUsesGrim`、Wayland 显示器回退和跨屏坐标映射测试通过。`capture` 的真实桌面 E2E 因服务器无图形会话按预期跳过。

当前产物：

- `build/windows-amd64/DeskPeer.exe`
- `build/windows-amd64/deskpeer-setup-0.0.5-amd64.exe`
- `build/windows-amd64/deskpeer-0.0.5-windows-amd64.tar.gz`（签名完整更新归档）
- `build/windows-amd64/update-windows-amd64.json`（Ed25519 签名清单）
- `build/windows-amd64/install.ps1`（脚本安装）
- `build/SHA256SUMS`（Windows 发布资产校验和）
- `dist/deskpeer-agent-windows-amd64.exe`（独立 Agent/服务/诊断场景）
- `dist/deskpeer-agent-linux-amd64`
- `dist/deskpeer-agent-darwin-amd64`
- `dist/deskpeer-agent-darwin-arm64`
- `dist/deskpeer-service-windows-amd64.exe`
- `dist/deskpeer-server-linux-amd64`（控制面独立构建产物）

### Windows 服务助手验收

2026-11-28 20:55 管理员安装验证：

- `DeskPeerService`：Running、Automatic、LocalSystem。
- 服务命令行：`"C:\Program Files\DeskPeer\deskpeer-service.exe" run --agent "C:\Program Files\DeskPeer\deskpeer-agent.exe" --config C:\Users\yangguofeng\AppData\Roaming\DeskPeer\agent.json`。
- Agent：`C:\Program Files\DeskPeer\deskpeer-agent.exe`，PID 14652，SessionId 3；`query session` 显示 console session 3 Active。
- Agent 日志：`signed in`、`device ready`、`agent online`。
- 杀 Agent：新 PID 32808，SessionId 3；服务日志记录 `agent exited; restarting`。
- 停止/启动服务：Agent 被结束并重新拉起，PID 14652，SessionId 3。
- HKCU Run `DeskPeer Agent` 已清空。
- 未覆盖：登录界面、锁屏、UAC 安全桌面；开机后无用户登录时不会启动 Agent。

## 7. 能力矩阵

| 能力 | 状态 | 证据 |
|---|---|---|
| 账号/设备 | 已实现并实测 | 登录、设备注册、会话目标设备 |
| 单客户端托管 Agent | 已实现并本地 E2E | 不登录也以匿名 share target 生成远控码；登录后另注册账号 target；杀客户端后 5 秒内回收 |
| 无人值守 | 6 位 PIN 已实现；单测通过 | PIN 的 ONIE 端到端复测待补；旧的密码长度版本已实测正确、错误和关闭状态 |
| P2P 优先 | 已实现并实测 | `srflx ↔ host` |
| TURN 兜底 | 已实现并实测 | `relay ↔ relay`；11.4 分钟纯中继会话，跨过 10 分钟 TURN 凭据刷新点并经受控制面重启 |
| 屏幕 | 已实现并实测 | 目标帧率 30/60/120/240，默认跟随被控端刷新率；原生/比例分辨率档位；P2P 2560×1440 约 10.4fps；relay 强制 1280×720、2 秒上限重传 |
| 鼠标 | 已实现并实测 | 绝对坐标注入并恢复 |
| 键盘 | 已实现并实测 | Unicode 文本 + VK + HID scan-code 写入原生 EDIT；IME 组字待补 |
| Attended 确认 | 状态机已自动 E2E；Windows 弹窗已自动点击 Yes/No | 自动批准下真实 P2P 画面通过；Windows MessageBox 两种返回值通过；默认拒绝、30 秒超时；offer/ICE 在同意前暂存 |
| 系统声音 | 已实现并实测 | WASAPI 回环 + DataChannel + PCM16 |
| 麦克风 | 已实现并实测 | 独立通道默认关闭、控制消息开启 |
| 剪贴板 | 已实现并实测 | 文本和 PNG 均通过双向回写验证 |
| 文件传输 | 已实现并实测 | 840 KB、SHA-256 |
| 多显示器 | 协议/列表/切换和跨显示器输入映射已实现，映射单测通过；Agent 已设 Per-Monitor V2 | 测试机仅 1 块物理屏，双屏/DPI 矩阵待真机复核 |
| macOS 后端 | 代码已实现，待 Mac 编译/真机 | ScreenCaptureKit/CGEvent/AVFoundation；需 CGO 和系统权限 |
| Linux 后端 | 代码已实现，待真机 | X11 XTEST、Wayland ydotool、Wayland grim/gnome-screenshot/spectacle 截图回退、显式多屏几何、wl-clipboard/xclip、parec/paplay |
| 断线重连 | 已实现并实测 | Agent EOF 后自动重连、刷新/重新登录；控制面重启不会结束已建立媒体 |
| 登录自启 | Windows HKCU Run 已实测；Linux systemd unit 和 macOS LaunchAgent 内容/交叉构建通过，真实登录待真机 | `deskpeer-agent autostart install`；Windows 写 HKCU Run，Linux 写 systemd user unit，macOS 写 LaunchAgent |
| Windows 服务助手 | 已管理员安装并实测 | `DeskPeerService` Automatic/LocalSystem；Agent SessionId=3 与控制台一致；杀进程自动重启；停启服务通过 |
| 应用内更新 | 已实现并实测 | `0.0.1` 检测到 `0.0.2`，显示 release notes，Install Update 下载/安装/重启后显示 Version 0.0.2；再次检查显示 up to date；安装二进制 SHA-256 与发布构建一致；Ed25519 归档与 delta 签名本地验证通过 |

## 8. 尚未完成

- 会话窗口逐按钮人工回归仍未完成；控制端启动和登录页渲染已冒烟通过（`build/windows-amd64/DeskPeer.exe`，窗口标题 DeskPeer，显示 `signal.syngnat.top:8443`）。
- 中文/日文等 IME 组字、死键和复杂组合键矩阵。
- 双物理显示器下的切换和 DPI/缩放矩阵；Agent 已显式设置 Per-Monitor V2，单屏采集/输入 E2E 通过，双屏硬件矩阵待复核。
- Windows 服务助手已管理员安装并实测：`DeskPeerService` Running/Automatic/LocalSystem，Agent SessionId=3 与控制台会话一致，Agent 重启和服务停启通过；UAC 安全桌面输入和未登录桌面仍未实现。登录后 HKCU Run 自启已实现但验收时已移除以避免双开。
- Attended（有人值守）本地确认弹窗：Windows MessageBox 已通过原生 Yes/No 自动点击；Linux zenity、macOS osascript 的真实桌面交互仍待逐平台人工验收。
- H.264/VP9 硬件编码、FFmpeg 解码、Opus RTP、AEC/NS/AGC。
- 当前 JPEG DataChannel 实机吞吐约 10–13fps（1440p/720p）；30/60/120/240fps 是目标档位而不是已达指标，真正高帧率依赖硬件编码与 RTP 媒体管线。
- Linux/macOS 平台后端已实现代码：Linux 已交叉构建并在 ONIE 执行纯逻辑测试（含 Wayland grim 回退和裁剪测试）；macOS ScreenCaptureKit/CGEvent/AVFoundation FFmpeg 仍待 Mac 上 CGO 编译和真机验收。Linux Wayland ydotool、wl-clipboard/xclip、parec/paplay 的真实桌面行为也待真机。验收步骤见 [平台后端](platforms.md)。
- Authenticode 代码签名和 SmartScreen 体验尚未完成；NSIS 安装包可构建但未签名。应用更新包使用独立的 Ed25519 签名，不等于 Windows Authenticode。
- 长会话稳定性已完成 75.5 分钟 P2P 连续媒体（75 次采样全部正常、Agent PID 未变、29,712 帧、约 6.0 GB 画面、523,671 个音频包），以及 11.4 分钟纯 TURN + 控制面重启测试；未继续跑满 2 小时。断网恢复和 10 路 DeskPeer 全媒体 TURN 压测仍未完成（10 路 coturn allocation/双向小包已通过）。

## 9. 运维注意

- Cloudflare 只为 `syngnat.top` DNS-01 签发提供 DNS Edit Token，需在 2027-11-28 前轮换。
- TURN relay 会消耗 ONIE 月流量，部署侧必须以 P2P 成功率作为主要指标。
- TURN 的 `turns:` 仍依赖域名证书，不能用 `DESKPEER_TURN_IP` 替换为 IP。

## 10. 发布与在线更新

- GitHub：`https://github.com/Syngnat/deskpeer`
- 发布页：`https://github.com/Syngnat/deskpeer/releases/tag/v0.0.6`（已发布，latest）。
- 初始版本：`0.0.1`；当前版本：`0.0.6`；下一版按补丁号递增为 `0.0.7`。
- Windows 安装器：`deskpeer-setup-0.0.6-amd64.exe`。
- 桌面 Release 保留 5 个上传资产：安装器、完整更新归档、`update-windows-amd64.json`、`SHA256SUMS` 和 `install.ps1`。
- `updates.deltas` 为 `0`，0.0.6 不发布 delta；旧客户端直接下载完整签名归档。
- 独立 Agent ZIP、Linux Server ZIP 和重复的 `CHECKSUMS` 不再混入桌面客户端 Release；控制面需要单独发布并设置 `--latest=false`。
- 应用内更新：MyGo 原生 Updater + GitHub Releases；后台检查、release notes、下载/安装/重启和自动更新偏好。
- 更新归档的 Ed25519 签名已用内置公钥本地验证为 `VALID`；0.0.3 及更早版本的 delta 也通过签名验证。
- 签名私钥保存在仓库之外的 `%APPDATA%\DeskPeer\release\update-keys\mygo-update.key`，并已写入 GitHub secret `MYGO_UPDATER_PRIVATE_KEY`；不得提交到仓库。
- 后续发布流程见 [发布与在线更新](release.md)。
- 2026-11-29：已安装的 `0.0.1` 点击 Check for updates，原生 Software Update 显示 `DeskPeer 0.0.2 is now available—you have 0.0.1` 及四条 release notes；点击 Install Update 后完成下载/安装/重启，版本显示 `Version 0.0.2`，安装文件 SHA-256 与本机构建一致；再次检查显示 `You’re up to date!`。
- 2026-11-29：`0.0.4` 已上传 5 个发布资产并发布为 latest；安装器、`update-windows-amd64.json`、`SHA256SUMS` 的公开下载均返回 HTTP 200，远端 `SHA256SUMS` 与本地构建一致，更新清单无 delta 且包含签名。`0.0.3` 到 `0.0.4` 的应用内安装升级尚未执行。
- 2026-11-29：`0.0.5` 已上传 5 个发布资产并发布为 latest；安装器、`update-windows-amd64.json`、`SHA256SUMS` 的公开下载均返回 HTTP 200，远端摘要与本地构建一致，更新清单无 delta 且包含签名。`0.0.4` 到 `0.0.5` 的应用内安装升级尚未执行。
- 2026-11-29：ONIE 已替换为支持 `role` 字段和匿名分享路由的新控制面，旧二进制备份在 `/usr/local/bin/deskpeer-server.prev`；`/healthz` 正常，`/api/v1/share/register` 路由已存在。
- 2026-11-29：`0.0.3` 已上传 10 个发布资产并发布为 latest；`0.0.2` 到 `0.0.3` 的应用内安装升级尚未执行。
- 2026-11-29：`0.0.6` 已上传 5 个发布资产并发布为 latest；tag `v0.0.6` 指向版本提交 `128a1c7`，安装器、`update-windows-amd64.json`、`SHA256SUMS` 的公开下载均返回 HTTP 200，远端摘要与本地构建一致，更新清单无 delta 且包含签名。`0.0.5` 到 `0.0.6` 的应用内安装升级和新安装器全新安装尚未执行。
- 2026-11-28：使用发布页安装器静默安装 0.0.1，并验证当时最新版本为 up to date。
