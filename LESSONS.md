<!-- reviewed-through: 2026-12-02 (seed audit; nightly review not started yet) -->
# Lessons from merged work

这份文件只记录“已经发生过、以后还可能再犯”的工程教训（错题本 / 记账本）。每条必须能指向证据：commit、PR、失败 CI、reopen 的 issue，或一次真实的用户复现。

格式：

- **规则**：一句话，能直接执行。
- **原因**：为什么这条规则存在。
- **证据**：具体 commit / PR / run / issue，不接受“感觉”。
- **Seen**：这个错误在多少个不同日期被看到；同一天只算一次。
- **正确做法**：下次应该怎么做。

规则在 **3 个不同日期**被看到后，移入 [`docs/code-standards.md`](docs/code-standards.md)，并尽量落成一个 guard test 或 CI 检查。只写进文档、没有执行机制的规则，优先级低于 guard test。

---

## 种子教训（2026-12-02 仓库审计）

> 这些是本次审计已经能证实的结构性问题，先作为种子记录；夜间复盘开始后，用真实事故证据替换或补充，不要把它们当成“已经验证过很多次”的结论。

### L-001 发布门禁必须验证 `CI Gate`，不能跳过跨平台测试与 Lint

- **规则**：任何正式发版必须等待当前 commit 的 `CI Gate`（汇总桌面三平台测试、交叉编译、Android 单测+Lint、iOS Core 单测与无签名构建）通过；改名/移动检查名先搜全仓引用。
- **原因**：`.github/workflows/ci.yml` 原先没有统一的 `CI Gate` 聚合 job，`.github/workflows/release.yml` 也只校验版本号和签名密钥，未等 `CI Gate` 完成就拉起发布构建，导致多次发版后紧跟 CI / Lint / 平台修复补丁。
- **证据**：`4e0e020` 发版后紧跟 `2fa6187`（Linux 黑屏单测关闭顺序与 Android 编译错误）、`725f945`（Android Compose `LocalContextGetResourceValueCall` Lint）；`060bb24` 发版后紧跟 `6a83c26`（Android 视觉测试签名不匹配与服务端竞态）；`5ceed07` 发版后紧跟 `3e0a29b` / `b4322b4` / `ac9b142`。本次已补齐 `ci.yml` 的 `CI Gate`、`release.yml` 的 `Verify CI Gate` 及 `internal/repoguard` 契约测试。
- **Seen**：1×（2026-12-02，种子审计；后续按真实复发日期累加）
- **正确做法**：`release.yml` 的 `verify` 依赖 `verify_ci`；旧提交重跑仅允许维护者显式传入 `allow_missing_ci`；修改门禁名时同步更新 `ci.yml`、`release.yml`、`tools/apply-branch-protection.sh` 与 `internal/repoguard/workflow_contract_test.go`。

### L-002 跨端 wire 协议变更必须同步 Go / Android / iOS 三端，并防御 `omitempty` 与平台换行差异

- **规则**：修改 `internal/protocol/` 或 WebSocket / DataChannel wire 结构时，必须同步核对 Go、Android、iOS 三端编解码，并显式兼容 Go `omitempty` 缺省字段和 `\r\n` / `\n` 换行。
- **原因**：Go 侧 `omitempty` 会省略空值或零值字段，而 Swift `Codable` 若使用非可选字段会直接解码失败；WebRTC SDP / 二进制 SCTP 帧在不同系统或 Pion 版本下存在 CRLF 与帧类型差异。
- **证据**：`e8feadb`（Go `omitempty` 导致 iOS `ProtocolModels.swift` 解码失败、Pion 二进制 SCTP 控制帧被跳过）；`c05314e`（Swift 按字符拆分 CRLF 导致 SDP 指纹提取失败 `CryptoError 4`）；`b562597`（Android/iOS 偏好同步未保留高码率上限从而覆盖桌面端配置）。
- **Seen**：1×（2026-12-02，种子审计；后续按真实复发日期累加）
- **正确做法**：Swift/Kotlin 对 Go `omitempty` 字段统一使用缺省兼容解码（`decodeIfPresent` / 默认值）；SDP 按 `\r\n` 与 `\n` 归一化拆行；在 `internal/protocol`、Android `ProtocolModelsTest` 与 `ios/DeskPeerCoreTests` 同步补测边界 payload。

### L-003 跨平台测试、Android Compose Lint 与 iOS 跨模块可见性不可互相替代

- **规则**：涉及平台条件编译、Android Compose 或 iOS `DeskPeerCore` 公开接口的修改，必须在对应目标平台检查单元测试、Lint 与跨模块符号可见性，不能只靠本机单端绿灯推定通过。
- **原因**：macOS 本机只跑 `go test ./...` 无法发现 Linux/Windows 无支持路径分支、Android Compose Lint 规则报错，以及 iOS `DeskPeerApp` 引用 `DeskPeerCore` 时缺失 `public` 构造或属性的问题。
- **证据**：`2fa6187`（Linux 无黑屏路径在 `Close` 后才验 `ErrUnsupported`，且 `SystemImeBridge.kt` `apply` 内属性被外层参数遮蔽）；`725f945`（`QrScannerDialog.kt` 触发 Compose `LocalContextGetResourceValueCall` Lint）；`aa3c6d1`（iOS `SessionEndPayload` 缺 `public init`、`VideoCodec.wireValue` 缺失、Windows 单测 15ms 超时抖动）。
- **Seen**：1×（2026-12-02，种子审计；后续按真实复发日期累加）
- **正确做法**：改 Android UI 跑 `./gradlew testDebugUnitTest lintDebug`；改 iOS `DeskPeerCore` 跑 `swift test` 并核对 `public` 成员及 `DeskPeerApp` 调用；平台 stub/unsupported 分支单独测；避免 10–20ms 等易受 CI 计时粒度影响的脆弱超时。

### L-004 精简 FFmpeg 构建脚本与五处版本号必须保持单一契约，避免易拆分的 Shell 引号

- **规则**：发版前五处版本号必须同提交对齐且受 `repoguard` 校验；三端精简 FFmpeg 脚本改动后必须验证编解码器与许可证清单，复杂命令行使用数组/临时脚本而非易拆分的拼接字符串。
- **原因**：DeskPeer 的统一版本分散在 `mygo.json`、`android/app/build.gradle.kts`、`internal/server/server.go`、`ios/project.yml` 和 `CHANGELOG.md`；精简 FFmpeg 跨 bash/PowerShell/MSYS2 运行，参数引号或内置解码器/许可证缺失会直接打断发布流水线。
- **证据**：`3fbfe77`（移除与 FFmpeg 9 不兼容的 `thread_queue_size` 参数）；`0462c83`（补齐精简 FFmpeg `rawvideo` 解码器）；`b4322b4`（PowerShell 引号拆分导致 Windows FFmpeg 运行时 DLL 收集失败，改用临时脚本）；`3e0a29b`（补充 `libvpx` 许可证文件兜底）。
- **Seen**：1×（2026-12-02，种子审计；后续按真实复发日期累加）
- **正确做法**：改版本号前先查五处同步并跑 `go test ./internal/repoguard`；改 `tools/build-ffmpeg-minimal*` 时避免复杂内联引号拼接，并核对编码器、解码器与第三方许可证产物。

### L-005 超大核心文件禁止继续膨胀，新逻辑必须拆文件并配回归测试

- **规则**：`cmd/deskpeer/session_controller.go`、`cmd/deskpeer-agent/main.go`、`SessionEngine.kt`、`SessionView.swift`、`WebRTCSessionEngine.swift`、`SessionScreen.kt`、`devices_view.go` 等超标文件禁止继续净增大量逻辑，新功能或复杂修复必须拆分到独立文件。
- **原因**：核心会话与主界面文件已超过 1000–2900 行，把新状态机、平台补丁和 UI 交互继续堆进同一文件会放大并发与生命周期回归概率，也降低可读性与可测性。
- **证据**：2026-12-02 行数审计：`cmd/deskpeer/session_controller.go`（2978 行）、`cmd/deskpeer-agent/main.go`（2294 行）、`SessionEngine.kt`（2188 行）、`SessionView.swift`（1524 行）、`WebRTCSessionEngine.swift`（1460 行）、`SessionScreen.kt`（1152 行）、`cmd/deskpeer/devices_view.go`（1078 行）。
- **Seen**：1×（2026-12-02，种子审计；后续按真实复发日期累加）
- **正确做法**：新建生产源文件推荐 ≤ 400 行、上限 800 行（新版前端手写文件由 `internal/repoguard/ui_architecture_test.go` 强制限制 `≤ 400` 行且单函数 `≤ 150` 行）；触碰上述超标文件时把新策略/解析/视图拆到同包或同目录新文件，旧文件只做接线，且桌面旧 UI 文件不得突破 `TestLegacyUIFilesDoNotBloat` 行数上限。

### L-006 多端并发状态、锁接管与 UI 线程队列必须显式覆盖竞态

- **规则**：涉及多端状态同步、进程锁接管、WebSocket 推送、媒体轨切换或原生回调生命周期的改动，必须明确线程/协程归属并运行竞态或生命周期测试。
- **原因**：桌面 UI 回调、后台 WebSocket、Agent 单实例锁以及 Android/iOS WebRTC 原生对象销毁之间极易发生竞态或使用已释放对象，且普通单测在无 `-race` 时经常漏过。
- **证据**：`b562597`（桌面端待同步偏好上传移入 UI 线程队列并原子化 `signalingPinged`、Android 切轨回读旧轨与 JNI disposed 竞态）；`6a83c26`（服务端偏好推送竞态）；`0462c83` 与 `d99e8ca`（双实例 Agent 锁互抢与旧进程锁接管）。
- **Seen**：1×（2026-12-02，种子审计；后续按真实复发日期累加）
- **正确做法**：涉及并发状态/锁/通道的 Go 包至少跑 `go test -race`；Android/iOS 异步回调必须检查销毁状态或切回主线程，并补充并发/竞态单测。

### L-007 禁止缺少本地真实编译验证时直推 main 并触发发布，跨平台改动必须通过统一预检

- **规则**：提交和推送前必须执行 `bash tools/verify-local.sh` 并启用 `.githooks/pre-push`；本机缺少对应端完整编译器（如无 Xcode 改 iOS）时禁止直推 `main` 或提前触发 `release.yml`，必须走 PR 分支等 `CI Gate` 绿灯后再合并发布。
- **原因**：批量跨 Go / Android / iOS 提交直推 `main` 且未在本地运行目标端编译器与跨平台交叉单测编译，会导致语法/类型错误或 `*_linux_test.go` 断言错在云端逐层暴露，并连带触发失败的发布工作流。
- **证据**：`1f139aa` / CI `#46904742674`（`SessionEngine.kt` 多余大括号导致 `:app:compileDebugKotlin` 失败、`command_linux_test.go` 断言与 `--latency-msec=20` 失配）与 `3ba525c` / CI `#46912025403`（`WebRtcStatsParser.kt` `Pair` 与 `Map.Entry` 类型退化为 `Any` 导致二次失败）。
- **Seen**：1×（2026-12-02）
- **正确做法**：所有修改均先通过 `tools/verify-local.sh`（覆盖 Go 全量测试、`linux`/`windows` 交叉测试编译与 vet、本地 Android SDK 36 Gradle 单测+Lint+构建、iOS `DeskPeerCoreVerify` + `swiftc -parse`），`main` 开启 `main-protection` 强制 PR 与 `CI Gate`。

### L-008 自定义 `transport.Net.ListenUDP` 包装禁止包裹组播/广播 socket，且原生端 WebRTC 应禁用未使用的 Pion mDNS 监听

- **规则**：为 Pion `SettingEngine.SetNet` 实现自定义 `ListenUDP` 包装（如 NAT 打洞/端口映射拦截）时，必须在调整缓冲区与包装之前同时基于 `locAddr` 和 `c.LocalAddr()` 原样透传所有组播与广播 UDP socket；同时，对于仅含原生 Go/Android/iOS 客户端（不发送浏览器 `.local` mDNS 候选）的会话层，显式调用 `settingEngine.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)`，并用单测同时验证 `x/net/ipv4.NewPacketConn` 兼容性和 P2P/Relay 会话零 mDNS 协程与 socket。
- **原因**：`pion/ice` 默认启用 `MulticastDNSModeQueryOnly`，会为每个会话（包括 `ForceRelay`）打开 `224.0.0.251:5353` / `[ff02::fb]:5353` 组播连接并交给 `golang.org/x/net/ipv4.NewPacketConn` / `ipv6.NewPacketConn`，后者依赖底层 `*net.UDPConn` 实现 `SyscallConn()` 与 `ReadMsgUDP()`；一旦被 `trackedUDPConn` 包装，`ipv4.PacketConn.ReadFrom` 与 `Close` 都会立即返回 `errInvalidConn`，导致 `pion/mdns/v2.(*Conn).readLoop` 在非 `net.ErrClosed` 错误上无限空转打日志、触发高频 GC 与唤醒，且在会话关闭后永久泄漏无法退出；此外即使不包装，上游 `pion/mdns/v2@v2.2.2` 在遇到持续性 OS 读错（如 macOS 本地网络权限拒绝/防火墙 `EPERM`）时同样无退避空转，且无端接收局域网 Bonjour 广播造成唤醒。
- **证据**：2026-12-03 用户反馈 iOS 控 Mac 时 `deskpeer-agent` 在活动监视器占用 `313.0%` CPU 与 `111,883` 闲置唤醒；本地 `go tool pprof` 复现空载 P2P 会话占用 `264.6%` CPU，热点直指 `github.com/pion/mdns/v2.(*Conn).readLoop`，且每次 `Peer.Close()` 泄漏一个空转 goroutine；进一步复测确认未禁用 mDNS 时 P2P 与 `ForceRelay` 会话各自仍会拉起 4 个 `pion/mdns/v2` 协程。
- **Seen**：1×（2026-12-03）
- **正确做法**：在 `internal/session/peer.go` 中设置 `settingEngine.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)`，并在 `internal/session/natpunch.go` 的 `punchNet.ListenUDP` 与 `bufferedUDPNet.ListenUDP` 中优先检测 `locAddr` 与 `LocalAddr()` 的组播/广播地址并原样返回底层连接；配套 `TestPunchNetSkipsWrappingMulticastAndBroadcastSockets`、`TestPunchNetMulticastSocketWorksWithIPv4PacketConn`、`TestPeerDisablesMDNSInP2PAndRelayModes` 与 `TestPeerCloseDoesNotLeakMDNSReadLoop` 回归校验。

### L-009 桌面端“直接退出”不能依赖 `lastWindowClosed`，隐藏辅助窗口必须销毁且退出时必须同步回收托管 Agent 进程树

- **规则**：MyGo 桌面应用启用“关闭窗口直接退出”时，主窗口 `OnClose` 必须显式触发 `mygo.App.Quit()` 并在退出钩子中同步等待托管子进程退出；辅助窗口（如 `hostSessionWin`）在会话结束或清理时必须 `Destroy()` 而非仅 `Hide()`；桌面端入口必须启用 `mygo.App.RequestSingleInstanceLock()`，托管 Agent 在 Windows 上绑定 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` Job Object、在 Unix 上绑定独立进程组并在退出时回收整棵子进程树。
- **原因**：`hostSessionWin` 以 `SkipTaskbar: true` + `DisableClose: true` 创建并在会话结束后仅调用 `Hide()`，导致 `len(mygo.Windows())` 永久大于 0；主窗口 `handleWindowClose` 在 `!closeToTray` 时未主动调用 `mygo.App.Quit()`，致使 MyGo 的 `lastWindowClosed()` 永不触发、`OnWillQuit` 和 `stopManagedAgent()` 永不执行，`DeskPeer` 与 `deskpeer-agent` 留在后台继续保持信令在线、远控码仍可连接；叠加未启用单实例锁，用户再次启动会产生多个残留 `DeskPeer` 进程。
- **证据**：2026-12-03 用户 Windows 真机复现与任务管理器截图显示：设置“直接退出”关闭窗口后任务管理器仍残留 2 个 `DeskPeer` 进程和 1 个活跃的 `deskpeer-agent` 进程（64.9% CPU / 0.1 Mbps），且控制端输入已退出被控端的远控码仍可发起连接等待被控同意。
- **Seen**：1×（2026-12-03）
- **正确做法**：在 `cmd/deskpeer/close_behavior.go` 的 `handleWindowClose` 中 `!closeToTray` 直接调用 `beginQuit()`（置 `quitting`、销毁托盘与 `hostSessionWin` 并调用 `mygo.App.Quit()`）；在 `cmd/deskpeer/host_session.go` 的非活跃与清理路径销毁 `hostSessionWin`；在 `cmd/deskpeer/main.go` 接入 `RequestSingleInstanceLock()` 与幂等 `shutdown()`（调用 `stopManagedAgentAndWait()`）；在 `managed_agent_windows.go` / `managed_agent_other.go` 分别用 Job Object / 进程组确保子进程树同步回收，并以 `cmd/deskpeer/close_behavior_test.go` 覆盖回归。

### L-010 Windows `LocalSystem` 服务子进程不能依赖 `os.UserHomeDir()` 作为下载目录，会话瞬态反馈不得仅写入会被帧率轮询覆盖的 `cs.status`

- **规则**：由 `DeskPeerService`（`LocalSystem`）在用户会话中拉起 `deskpeer-agent` 时，服务配置与 Agent 必须显式透传并兜底解析活动控制台用户的 Profile 路径，禁止让 `downloadDir()` 静默落入 `systemprofile\Downloads\DeskPeer`；同时，控制端用户主动操作（如文件发送、接收、报错）的进度与结果必须渲染在独立、持久可见的会话浮层/卡片中，不得只依赖每秒会被视频帧率刷新覆盖的 `cs.status`。
- **原因**：`deskpeer-service.exe` 复制自身 `LocalSystem` Token 并用 `CreateEnvironmentBlock` 创建 Agent 环境，若未配置 `DESKPEER_DOWNLOAD_DIR`，`os.UserHomeDir()` 会解析到受系统保护的 `C:\Windows\System32\config\systemprofile`；而控制端 `chooseAndSendFile()` 全程只更新顶部状态栏小字 `cs.status`，`videoDisplayLoop` 每 1 秒都会把 `cs.status` 无条件覆盖为视频流帧率，导致文件传输无论是瞬间完成还是失败报错都像“毫无反应”。
- **证据**：2026-12-03 用户反馈 Mac 控制 Windows 时选择文件传输毫无提示且被控端未收到文件；排查确认 `cmd/deskpeer/win_service_windows.go` 的 `syncWindowsServiceConfig` 未注入 `DownloadDir` / `DESKPEER_DOWNLOAD_DIR`，`cmd/deskpeer-agent/main.go` 的 `downloadDir()` 直接使用 `os.UserHomeDir()`，`cmd/deskpeer/session_controller.go` 的 `chooseAndSendFile()` 未调用 Toast/独立进度卡且被 `cmd/deskpeer/session_video_rtp.go:827` 每秒覆盖。
- **Seen**：1×（2026-12-03）
- **正确做法**：在 `syncWindowsServiceConfig` 注入当前登录用户的 `DESKPEER_DOWNLOAD_DIR` 并在 `cmd/deskpeer-agent/main.go` 的 `resolveDownloadDir` 中对 `LocalSystem` / `systemprofile` 通过 `winlock.ActiveConsoleUserHomeDir()` 回退到活动控制台用户目录（及 `PUBLIC\Downloads\DeskPeer`）；收紧分片 `ChunkSize = 60 << 10`（含 41B 帧头严格 `< 64 KiB`）；控制端使用独立不抢焦点的 `renderFileTransferCard` 展示传输进度、远端保存回执与需关闭才消失的错误提示，被控端在完成后写入 `LastReceivedFile` 并发送 Toast/系统通知。

### L-011 macOS 断开自动锁屏不得直接调用 `pmset displaysleepnow`，息屏重连前必须先唤醒显示管线并轮询活动显示器

- **规则**：macOS 被控端“断开会话自动锁屏”必须通过 `SACLockScreenImmediate`（`login.framework`）锁定当前登录会话，严禁在常态 CGO 构建中直接调用 `pmset displaysleepnow` 将显示器硬件置入休眠；同时，`deskpeer-agent` 在枚举显示器、开启隐私黑屏与远控期间必须通过 `capture.EnsureMonitors()`（触发 `IOPMAssertionDeclareUserActivity` 唤醒并短暂轮询）与 `capture.HoldDisplayAwake()`（`kIOPMAssertionTypePreventUserIdleDisplaySleep`）确保显示器处于活动在线状态。
- **原因**：`pmset displaysleepnow` 会关闭 macOS 显示硬件供电与显示管线，致使 `CGGetActiveDisplayList()`（以及 `screenshot.NumActiveDisplays()`）返回 `0` 个活动显示器；第一次会话退出后若触发该命令，随后所有重连会话在开启隐私黑屏与启动视频采集时都会直接失败（`no active macOS displays found` / `no monitor is available for RTP capture`），并在退出时再次执行 `pmset displaysleepnow` 形成死循环。
- **证据**：2026-12-03 用户反馈 Android 控 Mac 首次正常、退出后第 2/3/4 次重连均报 `RTP screen video failed: no monitor is available for RTP capture`；实机 `managed-agent.log` 记录 `auto-locked workstation on disconnect` 后紧随的 3 次重连均在 `enable privacy curtain failed err="no active macOS displays found"` 与 `no monitor is available for RTP capture` 处中止。
- **Seen**：1×（2026-12-03）
- **正确做法**：在 `internal/screenlock/lock_darwin.go` 动态加载 `SACLockScreenImmediate` 完成即时锁屏而不熄灭活动显示器；在 `internal/capture/wake*.go` 实现跨平台 `EnsureMonitors` / `WakeDisplay` / `HoldDisplayAwake` 并接入 `cmd/deskpeer-agent/main.go` 的 `monitorList()` / `refreshMonitorList()` 与 `cmd/deskpeer-agent/host_session.go` 的 `startHostPresence()`，配套符号加载、显示器唤醒轮询及休眠保持回归测试。

### L-012 改动服务端代码发版后必须同步部署线上信令服务器，禁止客户端新特性先于信令服务端上线

- **规则**：凡涉及 `internal/server/`、`internal/store/`、`internal/unattended/` 或协议字段变更并发布新版本时，必须在 Release 发布完成后同步将线上信令服务器（`signal.syngnat.top`）升级至对应版本并验证 `/healthz` 返回最新版本号；该过程必须由 `.github/workflows/release.yml` 的 `deploy-server` 任务在 `publish` 成功后自动完成（SHA-256 校验、备份 SQLite 与二进制、升级重启、健康探测及失败回滚）。
- **原因**：客户端与被控端发布至 `v0.0.44` 后，若未同步重启升级运行在 `ONIE-VN-HCM` 上的 `/usr/local/bin/deskpeer-server`（仍停留在 `v0.0.36`），服务端既不会迁移 `devices.device_code` 字段也不会路由固定设备码访客请求，导致客户端“固定设备码”卡片长期卡在“启动中”且跨账号 PIN 无法命中。
- **证据**：2026-12-03 用户反馈 `v0.0.44` 桌面端固定设备码一直显示 `启动中`；排查发现 `https://signal.syngnat.top:8443/healthz` 仍返回 `"version":"0.0.36"`，且 `managed-guest-code.json` 缺少 `device_code` 字段，`.github/workflows/release.yml` 仅构建上传 `deskpeer-server-*.zip` 而无自动部署步骤。
- **Seen**：1×（2026-12-03）
- **正确做法**：维护可复用的 `deploy/onie/upgrade-server.sh`（按 `SHA256SUMS` 校验归档、停服备份 SQLite、原子替换并在 `/healthz` 探测失败时自动回滚至 `.prev`），并在 `.github/workflows/release.yml` 的 `publish` 之后追加 `deploy-server` job 通过 GitHub Actions SSH Deploy Key 自动升级线上信令服务器，同时由 `internal/repoguard/workflow_contract_test.go` 守卫该发布契约。

### L-013 Windows NSIS `InstallDir` 未设尾部反斜杠时浏览选同名目录会触发双层 `\DeskPeer\DeskPeer`

- **规则**：Windows 安装包在 `packaging/windows/installer.nsh` 的 `NormalizeDeskPeerInstallDir` 中必须循环裁剪 `$INSTDIR` 末尾所有 `\` 与空格、在不命中既有 `$INSTDIR\DeskPeer.exe` 时折叠重复的末尾 `\DeskPeer\DeskPeer` 段，并在 `.onVerifyInstDir` 触发折叠时通过 `WM_SETTEXT` 同步更新目录页输入框（`#32770` 子控件 `1019`）。
- **原因**：MyGo 生成的 NSIS 脚本使用 `InstallDir "$LOCALAPPDATA\Programs\DeskPeer"`（无尾部 `\`），导致 NSIS 将 `DeskPeer` 设为目录浏览的自动追加子目录名；当用户在安装向导点击“浏览”并选中或新建名为 `DeskPeer` 的目录（如 `D:\DeskPeer`）时，NSIS 会自动追加一层变成 `D:\DeskPeer\DeskPeer`，而原宏仅检查末级目录名是否为 `DeskPeer` 即直接跳过，且仅剥离单次 `\`、未处理尾部空格和空路径，最终造成套娃安装路径 `...\DeskPeer\DeskPeer`。
- **证据**：2026-12-03 用户反馈 Windows 安装选择目录后落入 `\DeskPeer\DeskPeer` 两层目录；核查 `packaging/windows/installer.nsh` 原 `NormalizeDeskPeerInstallDir` 与 `github.com/egoist/mygo@v0.10.0/cmd/mygo/nsis.go` 确认 `InstallDir` 自动追加行为与末级 `StrCmp $0 "DeskPeer" done_${ID}` 盲区。
- **Seen**：1×（2026-12-03）
- **正确做法**：保持 `.onInit` 中的 `!insertmacro NormalizeDeskPeerInstallDir init 0` 与 `.onVerifyInstDir` 中的 `!insertmacro NormalizeDeskPeerInstallDir verify 1`，并通过 `internal/repoguard/windows_installer_test.go` 验证去双层逻辑、UI 同步不死循环及（Windows CI 上的）`makensis` 编译与运行时结果。

### L-014 高延迟下 Agent `5s` 心跳自杀与 Cloudflare 代理接入前的真实 IP / Fake-IP 隔离

- **规则**：`deskpeer-agent` 信令保活不得因单次短超时（5s）直接断连进入 30s 退避循环，必须允许至少连续 2 次心跳失败后再主动断连；同时，将 `signal.` 接入 Cloudflare 橙云/优选前，服务端必须开启可信代理白名单校验（仅对 Cloudflare IP 段信任 `CF-Connecting-IP`），且客户端 `RepairFakeTurnDNS` 禁止将 `signal.` 作为 STUN/TURN 真实 IP 回退候选。
- **原因**：用户 Mac 直连越南信令服务器出现 5000ms+ 波动时，`keepSignalAlive` 原 15s 周期 + 5s 超时在 20s 内自杀断连，未达到 30s 稳定阈值导致退避锁死在 30s，iOS 5G 侧持续收到 `target device is offline`；而若直接给 `signal.` 开启 Cloudflare 橙云，服务端原 `r.RemoteAddr` 限流会让全员共享 CF 回源 IP 触发 `429`，且 `resolveSiblingRealIP` 会把 TURN/STUN 错导至 CF 代理 IP。
- **证据**：2026-12-03 用户实机反馈 iOS（5G）控制跟前 Mac 报 `target device is offline` 且 Mac 端信令测速 5000+ ms / 显示离线；核查 `cmd/deskpeer-agent/main.go:534-552`、`cmd/deskpeer/account_sync.go:314-344`、`internal/server/server.go:264-285` 与 `internal/client/client.go:714-740` 确认上述三处放大链条。
- **Seen**：1×（2026-12-03）
- **正确做法**：在 `cmd/deskpeer-agent/reconnect.go` 通过 `runSignalKeepalive` 使用 `20s` 间隔、`10s` 超时与连续 2 次失败断连，并同步放宽桌面端 `pingSignalingNow()` 超时至 `10s` 且给账号同步 WS 加 `25s` 保活；在 `internal/server/proxy_ip.go` 按 `DESKPEER_TRUST_CF_PROXY=1` 校验 Cloudflare CIDR 后提取 `CF-Connecting-IP`；在 `internal/client/client.go` 仅查 `stun.`/`turn.` 并过滤 Cloudflare CIDR；在三端客户端将 `target device is offline` 本地化为可排查提示。

### L-015 切换默认信令服务器时必须在全端自动迁移本地持久化的旧默认地址

- **规则**：更换客户端默认信令服务器地址（如 `defaultServerURL` / `DEFAULT_SERVER_URL`）时，Desktop、Agent、Android、iOS 必须同步把历代旧默认地址纳入 `isDefaultServerURL` / 入口解析并在启动读取本地配置时自动迁移回当前默认地址（清空自定义覆盖值），禁止仅修改编译期默认常量。
- **原因**：`v0.0.45` 及更早版本会把当时生效的默认地址（`https://signal.syngnat.top:8443`）作为明文持久化写入本地 `ui-prefs.json` 或客户端存储；同时 Windows 客户端在决定是否托管被控端时仅检查 `DeskPeerService` 是否 `Running`，未校验 SCM 中的 `--agent` / `--config` 是否指向当前安装目录的 `deskpeer-agent.exe` 与 `C:\ProgramData\DeskPeer\service-agent.json`。切换默认节点为 `https://43.139.148.5` 后，旧服务若仍指向历史目录（如 `2026/11/28`）与旧 `agent.json`，就会让桌面端连新服而托管 Agent 连旧服，各自在线却处于两个独立内存 `hub`，互相看不到对方在线（脑裂）。
- **证据**：`2d6274b`（2026-12-03 将默认信令切换至 `https://43.139.148.5`）；2026-12-04 用户实机反馈已升至最新 `v0.0.47` 的 Windows 与 Android 同时在线却互相看不到对方在线，实测 `https://signal.syngnat.top:8443/healthz` 仍在运行 `v0.0.45` 而 `https://43.139.148.5/healthz` 运行 `v0.0.47`，且 Windows 上 `DeskPeer.exe` 已连 `43.139.148.5` 而旧安装目录的 `DeskPeerService` / `deskpeer-agent.exe`（读取旧 `agent.json`）仍在连 `https://signal.syngnat.top:8443`。
- **Seen**：1×（2026-12-04）
- **正确做法**：在 `cmd/deskpeer`（`account_sync.go` / `local_prefs.go` / `main.go` / `win_service_windows.go`）、`cmd/deskpeer-agent`（`server_url.go`）、`android/.../ApiClient.kt` 与 `ios/DeskPeerCore/.../ApiClient.swift` 中统一维护历史默认地址迁移清单与启动自动清零回迁；在 `internal/winlock/service_config.go` 与 `win_service_windows.go` 校验 `DeskPeerService` 的 `--agent` 与 `--config` 指向当前安装后再跳过用户态托管，在 `cmd/deskpeer-service/runner.go` 同时监听 `configPath` 与 `agentPath` 变更自动重启，并在全端补充单元测试。

### L-016 `identity.Save` 禁止持久化不完整/损坏密钥，桌面端单测必须隔离用户配置目录且加载与报错需具备自愈与可操作指引

- **规则**：`(*identity.Identity).Save` 必须在落盘前校验 Ed25519 与 X25519 公私钥完整且配对一致；`identity.LoadOrRecover` / Android `IdentityManager` / iOS `SecureStore` 在遇到空文件、畸形 JSON 或残缺/失配密钥时必须隔离备份并自动重建；`cmd/deskpeer` 必须通过 `TestMain` 将所有配置路径环境变量隔离到临时目录，且控制端对身份/签名错误必须给出国际化、可直接按提示操作的恢复指引。
- **原因**：原 `identity.Save` 对零值 `Identity{}` 不做校验直接原子覆盖写入磁盘；`cmd/deskpeer/main.go:identityPath()` 缺少环境变量覆盖且 `cmd/deskpeer` 无 `TestMain` 隔离，导致测试路径或未初始化的 `&identity.Identity{DeviceID: ...}` 调用 `clearLocalDeviceIdentity()` / `Save()` 时会把空密钥 JSON 写入真实用户目录 `identity.json`；叠加 `LoadOrCreate` 仅在 `os.ErrNotExist` 时重建，一旦写入空密钥便永久锁死并在发起远控时直接抛出未翻译的原始错误 `identity is incomplete`。
- **证据**：2026-12-04 用户反馈 Mac 控制 Windows 报错 `identity is incomplete`，实机取证 `~/Library/Application Support/DeskPeer/identity.json.bak`（mtime `2026-12-03 11:21:41`，138 字节）内容为全空字段的标准 `Identity{}` JSON（`ed25519_private: ""` 等，且 `created_at` 为 `"0001-01-01T00:00:00Z"`）。
- **Seen**：1×（2026-12-04）
- **正确做法**：在 `internal/identity/identity.go` 增加 `Validate()`、`ErrIncomplete`、`ErrCorrupted` 与 `LoadOrRecover()`，并在 `Save()` 入口强制校验；在 `cmd/deskpeer` 增加 `DESKPEER_CONTROLLER_IDENTITY_PATH`、`TestMain` 全路径隔离与 `clearLocalDeviceIdentity()` 写入守卫；在 Desktop（`session_auth.go` / `i18n.go`）、Android（`SecureMessageCrypto.isValidIdentity` / `SessionErrorClassifier` / `strings.xml`）与 iOS（`SecureMessageCrypto.isValidIdentity` / `SecureStore` / `SignalErrorFormatter`）统一落地自愈与国际化可操作提示。

### L-017 macOS 控制端必须在 `interpretKeyEvents:` 之后才决定可打印按键的物理键透传，且组合结束后不得禁用同键文本去重

- **规则**：macOS 控制端收到无命令修饰键的可打印 `InputKeyDown` 时，必须先暂存为 `pendingTextKey` 延迟发送，等待随后的 `InputCompose` / `InputText`（或下一个按键）决定其归属：仅当未处于组合态且随后同步 `InputText` 为匹配的单个 ASCII 字符时才补发物理 `KeyDown` 并写入 `heldKeys`（并丢弃未持有按键的孤立 `KeyUp`）；非延迟平台在组合结束后的短窗口内也必须继续对在 `lastComposeEnded` 之后按下且与当前物理键匹配的单一 ASCII `InputText` 执行去重。
- **原因**：`mygo@v0.10.0/internal/darwin/surface.go:1384-1404` 在 `hasMarkedText()` 为空时（如每个拼音音节的首字母 `n`、`h`，以及搜狗/微信/豆包/百度等第三方输入法使用独立悬浮候选窗不写 `markedText` 的全过程），会在调用 AppKit `interpretKeyEvents:` 之前就向应用派发 `KeyPressed`；叠加 `cmd/deskpeer/session_controller.go:1866-1872` 在 `lastComposeEnded` 后 250ms 内无条件关闭 `InputText` 去重，导致控制端把拼音首字母（如输入 `你好` 末尾多出 `h`）、选词空格/数字键、中文标点对应的英文物理键以及组合后紧接的英文按键重复发送到被控端。
- **证据**：2026-12-04 用户真机复现 Mac 控制 Windows 使用第三方中文拼音输入法输入 `你好` 总是重复/多出拼音字母（末尾多出 `h`）；核查 `mygo@v0.10.0/internal/darwin/surface.go:1384-1404`（`if !withheld { s.send(key) }` 先于 `interpretKeys(self, ev)`）与 `cmd/deskpeer/session_controller.go:1866-1872`（`!recentCompose` 一刀切跳过物理键去重）证实两条成因链路。
- **Seen**：1×（2026-12-04）
- **正确做法**：将输入法与延迟物理按键状态机收敛在 `cmd/deskpeer/session_ime.go`（遵守 `L-005` 仅在 `session_controller.go` 接线），以 `shouldDeferTextKeys()` 隔离 `darwin` 延迟判定与 `handles` 逻辑，在 `cmd/deskpeer/session_ime_test.go` 覆盖行内拼音、连续音节、无 `InputCompose` 第三方悬浮窗输入法、中文标点、英文/空格/Shift 符号/连按以及非延迟端组合后按键去重回归。

### L-018 Pion 接收端禁止协商 RTX（会绕过 `nack.GeneratorInterceptor` 引发 7–10× NACK 重传风暴），且 `libsvtav1` 全采集链路禁止叠加 `-fps_mode cfr -r <fps>`

- **规则**：Go 桌面端 Pion `AddVideoReceiver` 的 Offer 必须使用不含 `video/rtx` 的 `VideoReceiverCodecParameters`（同时保留 `newVideoMediaEngine` 中的 `MimeTypeRTX` 以兼容 Android/iOS libwebrtc），并同步将 `SetSRTPReplayProtectionWindow(4096)` 与 `nack.GeneratorInterval(15ms)`、`GeneratorSize(4096)`、`GeneratorSkipLastN(2)`、`GeneratorMaxNacksPerPacket(16)` 及按实测 RTT 动态伸缩的 `videoReorderTimeoutForRTT` 配套配置；同时，`cmd/deskpeer-agent` 对 `libsvtav1` 的全采集路径（DXGI/SCK/Wayland 管道与 `gdigrab`/`avfoundation`/`x11grab` 采集设备）必须统一使用 `-fps_mode passthrough` 并在 `-svtav1-params` 中显式指定 `fps-num=<fps>:fps-denom=1`（原始/Y4M 管道同时省略 `-use_wallclock_as_timestamps 1`），禁止使用 `-fps_mode cfr -r <fps>`。
- **原因**：在 `pion/webrtc/v4@v4.2.29/rtpreceiver.go:704-777` 中，RTX 重传包由独立的 `maybeStartRepairStreamReader` 解包后直接写入 `repairStreamChannel`，完全绕过主轨 `rtpInterceptor` 链上的 `nack.GeneratorInterceptor.receiveLog` 与 RTCP 丢包统计；叠加原 `GeneratorInterval(10ms)`、`GeneratorSize(4096)` 与未设 `GeneratorMaxNacksPerPacket`（默认 0=无限），只要 P2P 链路出现 1–2% 常规丢包，每个丢失包都会在 4096 包窗口内被每 10ms 重复 NACK 数百次，引发 7×–10× UDP 带宽放大风暴、打满 50 槽 `repairStreamChannel` 并拖垮无线/P2P 链路直至 1fps/冻帧；若仅移除 RTX 而不扩大 SRTP 重放保护窗口，RFC 3711 默认 64 包窗口又会在 1440p60（200–400 包关键帧突发）下静默丢弃主 SSRC 重传包；若 NACK 重试预算过短（如 `20ms × 6 = 120ms`）或 P2P 重排超时写死 `100ms`，在 80–110ms 跨区 RTT 下重传包仍会超窗触发关键帧断流/PLI 重启。此外，Windows 精简 FFmpeg 的唯一 AV1 编码器 `libsvtav1` 在原始管道或 `DeskPeerService`（`LocalSystem`）使用的 `gdigrab` 上叠加 `-fps_mode cfr -r 60` 时，一旦采集或 CPU 编码慢于 16.67ms 就会按墙钟跳变指数级复制旧帧，导致真实输入采集帧率从 44→34→19→14→7fps 螺旋塌陷并将单帧突发体积放大 3.5×（299KB vs 84KB）。
- **证据**：2026-12-04 用户反馈 Mac 控 Windows（双端 `v0.0.49`、P2P 1440p、AV1）FPS 从 60 逐步跌至 1fps 并最终冻帧；实测真实 Pion P2P + 1440p60 AV1 + 2% 丢包在修复前产生 `96,704` UDP 包（约 7–8× 放大、`nack=1158`、解码跌至 10fps 并出现 gap），修复后降至 `18,836` UDP 包（1.04×、`nack=218`、全程 50–60fps 且 `gaps=0`）；单测 `TestPeerNACKDoesNotAmplifyUnderLoss` 旧代码 `3.42x` FAIL、新代码 `1.02x` PASS；`TestPeerNACKRecoversUnderWANLatencyAndSeqWraparound` 验证 60ms WAN 丢包+序号回绕与 110ms Relay 10% 二次丢包均 100% 恢复（此前 110ms/10% 漏收 4/1500 包且 80ms P2P 有 22–28% 重传包超过写死的 100ms 重排超时）；`libsvtav1` 15fps 慢墙钟输入实测 `gdigrab` 旧 `-fps_mode cfr -r 60` 复制至 63 帧（4.2×），改为 `-fps_mode passthrough` + `fps-num=<fps>:fps-denom=1` 后在慢墙钟输入（14/15 帧）及真实 macOS `avfoundation`（53 帧、零错误）均无重复帧且不再触发 `240 fps` 限制。
- **Seen**：1×（2026-12-04）
- **正确做法**：在 `internal/session/codec.go` 与 `internal/session/peer.go` 分离 `VideoReceiverCodecParameters`（无 RTX）与 `newVideoMediaEngine`（保留 RTX 给移动端），配套 `SetSRTPReplayProtectionWindow(4096)`、有界 NACK 生成器（`15ms` / `maxNacks=16`）与 `cmd/deskpeer/session_video_rtp.go` 的 `videoReorderTimeoutForRTT`，并用 `internal/session/peer_nack_test.go` 守卫低放大率、250 包关键帧突发恢复、WAN/Relay 延迟丢包+回绕与移动端 RTX 协商；在 `cmd/deskpeer-agent/video_policy.go` 与 `video_raw_args.go` 统一 `videoCaptureFPSArgs`（`libsvtav1` 用 `-fps_mode passthrough` + `fps-num=<fps>:fps-denom=1`）并在 `video_raw_args_test.go` 用真实 FFmpeg 校验原始管道与墙钟采集均无 CFR 复制。

### L-019 移动端切换后台必须在 `willResignActive`/`onStop` 同步暂停 GPU 渲染并在后台期间暂缓拆除 WebRTC 会话，切回前台自动续连

- **规则**：iOS 在收到 `willResignActive` / `didEnterBackground` 时必须在当前主线程 RunLoop 同步停用远端视频渲染、摘除帧代理（以锁护卫帧递交边界）并暂停 `MTKView`，同时声明后台保活窗口（`UIBackgroundTaskIdentifier` + 静音混音 `AVAudioSession`）；Android 需在 `SessionForegroundService` 持有有界 `PARTIAL_WAKE_LOCK`（10 分钟超时、`setReferenceCounted(false)`）并在 `onStop` 同步停用渲染。双端在处于后台且会话曾建连（`everConnected`）期间收到 `.disconnected`/`.failed`/`.closed` 时不得立即结束会话或停止前台服务，而应登记为 `droppedWhileBackgrounded` 延迟到回到前台后由策略状态机（`SessionBackgroundPolicy`）按是否仍连通决定原位恢复渲染或自动无感重连（可信设备 / 访客无人值守 PIN 自动重连，需人工同意的一次性访客仅在明确降落前台后提示）。
- **原因**：iOS 切后台（如切到微信）后 UIKit 随时挂起进程：如果通过 `DispatchQueue.main.async` 异步暂停 Metal/WebRTC 渲染，OS 会在异步块执行前回收 GPU 命令队列权限，后台 libwebrtc 解码线程继续调用 `MTKView` Metal 绘制导致 `gpus_ReturnNotPermittedKillClient` 直接杀掉 App；同时系统冻结套接字触发 WebRTC `disconnected`/`failed`/`closed` 回调，若直接清理会话，`UIBackgroundTask`/前台服务提前销毁，切回时会话已退回设备列表。
- **证据**：2026-12-04 用户反馈 iOS 远控电脑切后台到微信后直接中断控制并闪退（Android 存在同类 Doze/断开计时器撕毁风险）；已在 `ios/DeskPeerCore` `SessionBackgroundPolicy.swift`、`DeskPeerApp` `SessionBackgroundCoordinator.swift` / `WebRTCSessionEngine.swift` / `AppViewModel.swift` 及 `android/...` `SessionBackgroundPolicy.kt` / `SessionForegroundService.kt` / `SessionEngine.kt` / `AppViewModel.kt` 落地并经 `DeskPeerCoreVerify` 与 `testDebugUnitTest` 单测验证。
- **Seen**：1×（2026-12-04）
- **正确做法**：将后台保活与断线延后决策收敛至纯状态机 `SessionBackgroundPolicy`（iOS/Android 双端同名同语义互校）并在单元测试覆盖全部转换矩阵；渲染摘除严格同步于生命周期回调之前，避免后台 GPU 调用。

### L-020 macOS 采集分辨率与逻辑坐标必须物理像素/DIP 分离，且默认 Agent 身份文件与实例锁必须规范对齐、设备注册严禁在列表查询失败时兜底新建

- **规则**：macOS `capture.Monitor.Bounds` 必须保持为 CoreGraphics 逻辑 DIP 点位以服务鼠标坐标映射（`CGEventCreateMouseEvent`），而视频分辨率上限、显示器分辨率汇报与 ScreenCaptureKit/WebRTC 推流尺寸必须读取独立的 `PixelWidth`/`PixelHeight`（经 `Monitor.CaptureWidth()`/`CaptureHeight()` 获取 `CGDisplayModeGetPixelWidth/Height`）；独立运行与客户端托管的 `deskpeer-agent` 在默认身份路径下必须复用既有 `managed-agent-identity.json` 并共用单一规范锁文件 `deskpeer-agent.lock`，且 `ensureDevice` 在 `ListDevices` 失败时必须 fail-closed 返回错误并优先按 `publicKey` 复用已有 `target` 记录，禁止错误兜底新建重复设备；桌面端检查 Windows `DeskPeerService` 时对 SCM 查询失败或服务配置写入失败（如非管理员 `ACCESS_DENIED`）必须fail-safe 回退用户态托管 Agent。
- **原因**：(1) `screenshot.GetDisplayBounds` 在 macOS Retina 下返回 1× 逻辑点位（14" MBP 为 `1512×982`），`sendMonitors` 与 `applyVideoSettings` 直接引用 `Monitor.Bounds` 导致原生分辨率低于 1080p 且手选 `1080p` 也被 `NormalizeVideoSettings` 夹死在 `1512×982`；(2) `managed_agent.go` 用 `managed-agent-identity.json` 而独立 `deskpeer-agent` 用 `agent-identity.json`，`instance_lock` 按身份文件名派生 `.lock` 导致同一台 Mac 并发两个 Agent，叠加 `ensureDevice` 忽略 `ListDevices` 错误兜底 `CreateDevice`，同一台 Mac 在设备列表出现两条在线记录；(3) `windowsServiceMatchesCurrentInstall()` 在 SCM 查询失败时误返 `true`，且 `startManagedAgentWithReplaceMode` 忽略 `syncWindowsServiceConfig` 错误直接退让，导致非管理员桌面端已在线但 Windows 被控服务离线 19 小时却永远不拉起用户态 Agent。
- **证据**：2026-12-04 用户反馈 + 广州信令库与日志核验：`dracula_zz@qq.com` 账号下 `DESKTOP-HME4T6D (controller)` 当日 14:25 在线而 `DESKTOP-HME4T6D` (`target`) 离线约 19 小时零上线记录；`z1078354986@gmail.com` 库中存在两条同机同平台 `zzrdeMacBook-Pro.local` (`8749·C571` 与 `FAE0·0D09`) 且另一 darwin 设备 `2307708b...` 每 4 秒触发 `device connection replaced`；Retina MBP `1512×982` 下手选 `1080p` 仍输出 `1512×982`；`jimboo7339@foxmail.com` 等用户出现 `[NAT: local=symmetric-random, remote=cone; srflx: local=2,remote=2]`（`natprobe` 跨海分流误判及多轮扫描时间漂移超 15s / 生日包总量与多网卡挑选问题）。
- **Seen**：1×（2026-12-04）
- **正确做法**：分治落地并各自配套单测：`internal/capture` 物理/逻辑双尺寸、`cmd/deskpeer-agent/instance_lock.go` 规范锁与 `ensureDevice` 公钥复用/fail-closed、`cmd/deskpeer/managed_agent_service_policy.go` 服务回退判定，以及 `internal/natprobe` 同主机备选端口复核与 `internal/session` 墙钟波次/多网卡 candidate-port 协同打洞。

### L-021 Windows 托盘 `OnRightClick` 禁止手动再调 `PopUpMenu()`，`destroyTray` 必须在 `Destroy()` 前先清空 `SetMenu(nil)`

- **规则**：使用 MyGo 托盘菜单时，`cmd/deskpeer/close_behavior.go` 的 `configureTray` 必须按平台分流：Windows 仅在 `OnRightClick` 中调用 `tray.SetMenu(a.trayMenu())`（不得调用 `tray.PopUpMenu()` 或 `defer tray.SetMenu(nil)`），macOS 仍由 `OnRightClick` 调 `PopUpMenu()` 并 `defer SetMenu(nil)`，Linux 直接 `SetMenu`；同时 `destroyTray()` 必须在调用 `a.tray.Destroy()` 之前先执行 `a.tray.SetMenu(nil)`。
- **原因**：`mygo@v0.10.0/internal/windows/tray.go:405-411` 处理 `WM_RBUTTONUP` 时会先回调 `t.h.RightClicked()`，紧接着只要 `t.menu != nil` 就会自动再调用 `t.PopUpMenu(t.menu)`。此前 Windows 与 macOS 共用回调，在 `OnRightClick` 中手动调用 `tray.PopUpMenu()`；当用户在首个弹窗中点击“退出 DeskPeer”时，`quitFromTray()` → `destroyTray()` 先把 `mygo.Tray.native` 置 `nil`，导致后续 `defer tray.SetMenu(nil)` 被 `Tray.do` 空跳过、底层 Windows `t.menu` 仍为非空，回到 `tray.go:409` 后立即再弹出一轮模态菜单，必须点两次“退出 DeskPeer”才能结束事件循环。
- **证据**：2026-12-04 用户 Windows 实机录屏复现最小化到托盘后右键点“退出 DeskPeer”需点击两次才退出；核查 `github.com/egoist/mygo@v0.10.0/internal/windows/tray.go:405-411` 与 `modules.go:965-971,1020-1025` 证实该二次弹窗链路。
- **Seen**：1×（2026-12-04）
- **正确做法**：通过 `trayController` 接口与 `configureTray(tray, runtime.GOOS)` 隔离 Windows / Darwin / Linux 托盘菜单生命周期，在 `destroyTray()` 中先 `SetMenu(nil)` 再 `Destroy()`，并在 `cmd/deskpeer/close_behavior_test.go` 用模拟 MyGo `Destroy()` 与 `wmRButtonUp` 行为的 `fakeTray` 覆盖回归测试。

### L-022 Windows 共享服务目录禁止被覆盖为仅 `SY+BA` DACL，`deskpeer-agent` 必须先认证再抢锁且支持跨权限 `shareOnly` 协作让锁

- **规则**：`C:\ProgramData\DeskPeer` 共享配置目录及 `service-agent.json`/`service-session.json` 必须通过 `buildSharedServiceSDDL` 同时授予 `SY`、`BA` 与登录用户 SID 完全控制权限（`service.go` 日志与 `unlock-cred.bin` 仅保护文件自身），`DeskPeerService` 启动与活动控制台会话切换时需自动自愈该 DACL；`deskpeer-agent` 账号模式必须先完成 HTTP/Refresh 鉴权再调用 `acquireInstanceLockWithLogger`，禁止在未认证或 401 时强杀运行中的托管实例；`shareOnly` Agent 必须监听 `.yield` 协作让锁标记以便非提权用户态账户 Agent 接管，桌面端 `managedAgentState` 在已登录切回时若当前托管子进程处于 `shareOnly=true` 必须停止替换。
- **原因**：`newServiceLogger()` 与 `SaveCredential()` 对目录调用 `applyServiceDACL(dir)`/`applyLockedFileDACL(dir)` 把目录 DACL 覆盖为 `SY+BA`（而 SCM `run` 参数未传递 `--owner-sid`），导致 UAC 下非提权桌面端写 `service-session.json` 持续 `ACCESS_DENIED`；叠加旧版 `LocalSystem` 服务以 `DESKPEER_REPLACE_LOCK_MODE=force` 启动并在认证前即抢占并 `TerminateProcess` 健康用户态 `deskpeer-agent`，约每 9 秒打断会话（`peer disconnected`）并高频刷新访客码；此外若桌面端在 `finishAuth` / `restoreSession` 早于 `a.user` 赋值写入后台兜底先拉起了 `shareOnly` 子进程，后续 `a.managed.cmd != nil` 会直接早退而锁死在匿名模式或被 `LocalSystem` 持有锁拒绝退避，造成账号设备“离线（`target device is offline`）”。
- **证据**：2026-12-04 `v0.0.51` 发布后 Windows 用户实机反馈 `dracula_zz@qq.com`（`DESKTOP-HME4T6D`）临时远控码每 ~10 秒刷新一次、连入画面 `<2s` 报 `peer disconnected`，且多用户移动端看到 Windows 在线却报错“目标设备当前未连接到信令服务器”。
- **Seen**：1×（2026-12-04）
- **正确做法**：通过 `cmd/deskpeer-service/dacl_policy.go`、`dacl_windows.go` 与 `sessionRunner` 活动会话自愈修补 DACL，在 `packaging/windows/installer.nsh` 升级后拉起服务完成零干预自愈；在 `cmd/deskpeer-agent/main.go` 将 `acquireInstanceLockWithLogger` 移至认证成功之后，在 `instance_lock_yield.go`/`share.go` 实现 `.yield` 协作让锁；在 `cmd/deskpeer/managed_agent.go` 记录 `shareOnly` 并在 `syncWindowsServiceSession` UI 队列安全检查后强制替换模式。

### L-023 `natprobe` 禁止用同 IP 相同端口覆盖多出口结果且 STUN 回退需优先国内节点，双栈默认优先全局 IPv6 直连并主动穿通 SPI

- **规则**：`internal/natprobe` 在 `ip1 != ip2` 时，必须先查询独立 IP 的国内备用 STUN 节点（`stun.chat.bilibili.com:3478`）区分跨海分流与多公网 IP CGNAT，仅当同主机备选端口（`port+1`）确实返回 `portAlt != port1` 时才用于判定 Port-Dependent 对称 NAT，严禁因 `portAlt == port1` 而把多出口对称 NAT / ADM NAT 误判为 `cone`；Go / Android / iOS 三端对全局单播 IPv6 UDP 候选（`2000::/3`，排除 `fc00::/7` 代理 Fake-IPv6、`fe80::`、Teredo `2001:0::/32` 与 6to4 `2002::/16`）自动提升 ICE 优先级高于 IPv4，Pion 侧通过 `SrflxAcceptanceMinWait(250ms)` 与 `ObserveRemoteIPv6` 主动发包穿通有状态 IPv6 SPI 防火墙。
- **原因**：`23.132.252.108:3478`（越南 STUN）与中国直连超时后，`1200ms` 二次 STUN 预算耗尽或跨海代理分流回落到 `stun.cloudflare.com:3478`；而 `natprobe` 将同主机 `43.139.148.5:3479` 返回的同端口结果无条件覆盖为 `TypeCone`，把依赖目的 IP 哈希的多出口对称 NAT / ADM NAT 误标为 `cone` 并关闭端口扫描/丢弃非同端口生日包；同时双栈设备上 IPv4 与全局单播 IPv6 并存时默认未给予 IPv6 绝对优先级与家用路由 SPI 洞口主动打洞。
- **证据**：2026-12-04 实测 `23.132.252.108:3478` 超时、`stun.cloudflare.com:3478` 超时而 `stun.chat.bilibili.com:3478` 稳定 `~58ms` 响应；线上出现 `[NAT: local=symmetric-random, remote=cone; srflx: local=2, remote=2]` 误判；新增 `TestProbeSplitTunnelRecoversViaSameHostAltPort/adm_same_host_alt_same_port_stays_multi_ip_symmetric` 与 `TestPeerIPv6DirectPrioritizedAndPunchesSPIFirewall` 验证误判修复及双栈/SPI 下 IPv6 优先建连。
- **Seen**：1×（2026-12-04）
- **正确做法**：缩减 `secondarySTUNBudget` 至 `380ms` 并将 `stun.chat.bilibili.com:3478` 置为三端首选回退，全端移动端 P2P 宽限期对齐 Go 的 `18s`；在 Go（`internal/session/ipv6_priority.go`）、Android（`IceIpv6Policy.kt`）与 iOS（`IceIpv6Policy.swift`）统一落地全局 IPv6 校验、优先级塑形与队列前置排序。

### L-024 `LocalSystem` 进程绝不能无过滤加载用户可写环境变量，且 `sessionRunner` 与锁探测必须避免误杀在线实例与烧毁单次 Refresh Token

- **规则**：运行于 `NT AUTHORITY\SYSTEM` 的 `deskpeer-agent` 必须通过严格白名单（`agentcfg.ApplySystemSafe`）过滤来自用户可写目录的 `service-agent.json`，且 `ffmpeg.exe` 只能相对于 `os.Executable()` 解析；`C:\ProgramData\DeskPeer` 的用户 ACE 禁止包含 `FILE_DELETE_CHILD`，显式配置 `OwnerSID` 时禁止将其他控制台用户并入 `service-session.json` 权限；`sessionRunner` 在子进程存活期间收到 `service-session.json` 刷新不得杀进程；跨权限 `.yield` 必须先于 `OpenProcess` 校验写入；账户态 Agent 必须在调用 `ensureAuth`/`Refresh` 之前先无损探测实例锁是否允许接管。
- **原因**：给普通用户授予 `C:\ProgramData\DeskPeer` 与 `service-agent.json` `FA` 权限后，无过滤导入 `DESKPEER_FFMPEG_PATH` 会直接构成 `Standard User -> LocalSystem` 本地提权且 `FILE_DELETE_CHILD` 可删 `service.log`/`unlock-cred.bin`；`sessionRunner` 对存活子进程监听 `service-session.json` 变化会在每 ~15 分钟令牌刷新时直接 `TerminateProcess` 正在远控的 Agent；非提权用户对 `LocalSystem` 调用 `OpenProcess` 必返 `ERROR_ACCESS_DENIED` 令 `.yield` 永不可达；先刷令牌再抢锁会烧毁存活服务 Agent 的单次旋转 Refresh Token。
- **证据**：2026-12-04 对 `v0.0.52`（`1a9261f..a5873dc`）全量对抗性 CR 核实上述 8 项阻断级缺陷（commit `b438433`，覆盖 `internal/agentcfg/sanitize_test.go`、`cmd/deskpeer-service/runner_test.go`、`cmd/deskpeer-agent/instance_lock_test.go`、`cmd/deskpeer/managed_agent_test.go`）。
- **Seen**：1×（2026-12-04）
- **正确做法**：坚持最小权限目录/文件分离与 `LocalSystem` 环境变量白名单，运行期令牌刷新仅同步指纹而不强杀健康子进程，跨权限让锁与锁可接管性探测与 OS 强杀解耦。

### L-025 Offer/Answer 内嵌 SDP 候选与断点续传校验必须与 Trickle/完整下载同权防护，显式切编码与 iOS 120FPS 需同步重置渲染与流状态

- **规则**：ICE 候选过滤、RFC 8445 优先级重塑（确保 IPv4 `host` 上限 `112` 高于标准 `prflx=110`）与打洞观测必须同时覆盖 Offer/Answer 内嵌 `a=candidate:` 行与 Trickle 候选，防止 Pion/libwebrtc 因按地址去重而永久锁定原始高优先 IPv4 候选；三端断点续传更新器必须坚持 SHA-256 强制 fail-closed（元数据落 `Application Support`）、将停滞超时（`ErrDownloadStalled`）与用户主动取消（`ctx.Err() != nil`）解耦、在重定向链强制 HTTPS 校验并只对强 ETag 发送 `If-Range`；显式切换编码器必须同步清零 `videoFrameSent`/`videoFrameAt`/PLI 计数，iOS 开放 `90/120 FPS` 必须声明 `CADisableMinimumFrameDurationOnPhone` 并提升 `MTKView.preferredFramesPerSecond`。
- **原因**：`LocalDescription()` 与 `SetRemoteDescription()` 携带的原始 `a=candidate:` 会绕过 trickle 优先级塑形并在 `candidateBase.Equal` 去重下永久锁死；`ipv4HostTypePrefCap=108 < 110` 与 `PrflxAcceptanceMinWait=250ms` 会导致 IPv4 `prflx` 反而压过 LAN IPv4 `host` 与 IPv6 SPI 打洞；`stallReader` 包装 `context.Canceled` 会让上层误判为用户取消并清空 90% `.part` 缓存；iOS 缺 `CADisableMinimumFrameDurationOnPhone` 与 `MTKView` 帧率设置会让 90/120 FPS 静默锁死 60Hz。
- **证据**：2026-12-04 对 `v0.0.52` 全量 CR 核实并修复于 commits `fe3d165`（NAT/IPv6/SDP）、`424b57d`（全端断点续传加固）与 `d65e73c`（SCK/PLI/ProMotion/90-120FPS）。
- **Seen**：1×（2026-12-04）
- **正确做法**：在 Go/Android/iOS 三端提供统一 `SanitizeAndPrioritizeSDP` / `prioritizeAndFilterSdp` 并在发包与收包双侧调用；所有更新下载器统一强校验、强 ETag 与取消隔离；视频编码器切换统一调用 `resetVideoCodecStreamState()`。

### L-026 多线 Multi-WAN / 随机对称 NAT 必须保障多出口 `srflx` 发现、按 IP 公平预留打洞槽位且移动端参与生日端口碰撞

- **规则**：信令侧 `DESKPEER_STUN_URLS` 必须包含多个低延迟国内独立 STUN 端点（如自建 `:3478`/`:3479` 与 `stun.chat.bilibili.com:3478`），确保多线 ECMP/Multi-WAN 宿主机（如同一办公网同时从两个 `/16` 公网 IP 出口）通过 ICE 发现并广播全部公网出口 IP；Go `hardNATPuncher` 必须按本地公网 IP 去重本地 `srflx` 套接字、按对端公网 IP 限额分配 `ObserveRemoteSrflx` 与生日打洞槽位避免第一个 WAN IP 的多端口候选饿死第二 WAN IP；Android / iOS `PeerNatPunchPlanner` 不可只支持 `symmetric-sequential`，必须对 `symmetric-random`（与 `1.5s` 延后的 `unknown`）在最多 2 个对端公网 IP 上分波注入去重随机 `srflx` 候选并收紧弱连通期 `iceCheckMinInterval`/`iceCheckIntervalWeakConnectivity`，才能与被控端生日套接字形成双向生日碰撞。
- **原因**：线上排查 `jimboo7339@foxmail.com`（办公网双 WAN 出口 `222.133.26.227` 与 `222.174.58.11`，且 `default_turn=0`）时发现三处叠加盲区：（1）生产 `DESKPEER_STUN_URLS` 仅含单个国内 STUN 与 `446ms` 越南节点，导致 Multi-WAN 宿主机只广播一个公网 IP，发往对端的 UDP 落到另一条 WAN 时被对端受限锥型 NAT 100% 丢弃；（2）Go 侧 `maxPunchTargets=4` 与 `birthdayTargetsLaunched=2` 未按对端 IP 隔离，单 IP 多端口候选可直接饿死第二 WAN IP；（3）Android/iOS `PeerNatPunchPlanner` 遇到 `symmetric-random`（或旧端 `unknown`）直接返回空列表，导致即使 Windows 侧开启 384/512 个生日套接字，手机端也只打 1 个端口（碰撞概率 `< 0.6%`）。
- **证据**：2026-12-04 广州信令服 `access.log` 与 `audit_events` 实证 `jimboo7339@foxmail.com` 设备 `YW020100010100` 在同一分钟内交替以 `222.133.26.227` 和 `222.174.58.11` 访问 `43.139.148.5`，手机端 `0.0.52` 多次 P2P 在 `18s` ICE 超时断开；新增 Go `TestRecordLocalSrflxWithIPDeduplicatesSingleWANAndPreservesDualWAN`、`TestObserveRemoteSrflxReservesSlotsAcrossDistinctWANIPs`、`TestReserveBirthdaySocketCountForIPNeverStarvesSecondWANIP`，Android `planPeerPunchWavesGeneratesRandomBirthdaySprayForSymmetricRandomAndMultiIp` 与 iOS `testPeerNatPunchPlannerRandomAndMultiIpWaves`。
- **Seen**：1×（2026-12-04）
- **正确做法**：多线/对称 NAT 排查同时核对服务端 STUN 多样性、Go 按 IP 去重与公平配额、移动端随机端口喷射与弱连通 ICE 节奏四环缺一不可。

### L-027 前端改版禁止在旧视图堆叠缝合或页面裸写样式/SVG/动效，必须遵守 `ui-spec` 真源、四层隔离与 AST 门禁

- **规则**：桌面端与移动端新版前端必须在独立目录（`cmd/deskpeer/ui_n4/`、`android/.../ui/n4/`、`ios/.../UI/N4/`）实现并与旧版（`12t` / `classic` / `legacy`）共用唯一业务与媒体内核；视觉与动效令牌只允许修改 `ui-spec/` 并由 `tools/gen-ui-spec` 生成，禁止手改 `*_gen.go` / `*Gen.kt` / `*Gen.swift`、禁止 `internal/ui/desktop/` 导入任何业务包、禁止在 `styles` / `icons` / `motion` 外裸写色值、SVG、阴影、渐变或动画参数、禁止 `ui_n4` 跨 feature 子包互引，且手写新 UI 文件严格 `≤ 400` 行、单函数 `≤ 150` 行。
- **原因**：旧版桌面 UI 长期将色值字面量、阴影渐变、内联 SVG、状态桥接与业务渲染混写在超大 `*_view.go` 文件中，导致前端改版容易退化成“半新半旧缝合怪”、三端令牌漂移，且容易出现高频 FPS/RTT 或心跳刷新触发整树重建、窗口隐藏至托盘仍持续后台轮询等问题。
- **证据**：2026-12-03 N4 前端整理与重构基线（见 [`docs/plans/2026-12-03-ui-standards-and-refactor.md`](docs/plans/2026-12-03-ui-standards-and-refactor.md)、[`ui-spec/README.md`](ui-spec/README.md)、[`ui-spec/motion/README.md`](ui-spec/motion/README.md)）：旧桌面 5 个核心 UI 文件（`session_controller.go`、`devices_view.go`、`components.go`、`quick_connect_view.go`、`home_view.go`）已膨胀至 600–3260 行级别，现已通过 [`internal/repoguard/ui_architecture_test.go`](internal/repoguard/ui_architecture_test.go) 固化 5 项自动化门禁（`TestUISpecGeneratedFilesInSync`、`TestDesktopUIArchitectureRules`、`TestLegacyUIFilesDoNotBloat`、`TestMobileN4DirectoriesCleanWhenPresent`、`TestUIArchitectureASTViolationDetectors`）。
- **Seen**：1×（2026-12-04，N4 前端架构规范与 AST 门禁收口；后续按真实违规/回归日期累加）
- **正确做法**：修改样式/动效令牌只编辑 `ui-spec/styles/n4-tokens.json` 与 `ui-spec/motion/motion-tokens.json`，运行 `go run ./tools/gen-ui-spec`（三端用 `-target all`）并用 `-check` 校验同步；桌面新页面仅消费 `internal/ui/desktop/{styles,icons,motion,kit}` 与 `cmd/deskpeer/uibridge` 只读快照/回调；高频指标仅局部更新叶子节点、窗口不可见时停纯视觉轮询并遵循 `ReduceMotion` 降级；提交前必跑 `go test -count=1 ./internal/repoguard`（已纳入 `tools/verify-local.sh` 与 `CI Gate`）。

### L-028 状态切换时布局必须稳定：共享元素不随模式重建，容器高度与兄弟位置要平滑跟随，禁止整块跳动

- **规则**：同一页面内的模式/子标签切换（登录 ↔ 注册 ↔ 扫码、分段控件、条件行显隐）不得让未变化的元素位移、闪烁或重建：
  1. 禁止用模式值作为**整块内容**的 `Key`/`ApplyPageTransition` 键；两种模式共享的输入框、按钮必须保持同一身份，只对“真正不同的内容种类”换键，且换键时只做原位淡入淡出（`motion.ApplyContentSwap`，先出后进、无 Y 位移），禁止新旧内容反向位移叠加；
  2. 条件显隐的行（确认密码、提示文案、错误 Banner）必须用显式 `Key` + `motion.ApplyCollapseTransition` 展开收起，不得插入在未加 `Key` 的兄弟之前导致兄弟身份错位；
  3. 高度会变的容器用 `motion.ApplyHeightFollow` 让高度弹簧跟随，其下方兄弟用 `motion.ApplyLayoutFollow` 平滑位移；MyGo 的 `ElementTransition` 是“布局后插值”（FLIP），父容器和兄弟不会自动跟随，必须各自声明；
  4. 内容高度随模式变化的卡片禁止垂直居中（`.Center()` / `Justify(Center)`），改为顶部锚定，只向下生长；
  5. 随模式改变文案的标题/副标题要预留最大行数高度并用 `motion.ApplyTextSwap` 交叉淡化；选中态不得改变字重/字号等影响宽度的属性（只改颜色与滑块）。
- **原因**：MyGo 换 `Key` 即视为旧元素离场、新元素入场，旧元素 Exit 副本与新元素 Enter 在同一位置反向运动形成重影；外层 `.Center()` 使卡片高度每变化 `Δ` 顶边就瞬移 `Δ/2`，而 `HeroCard` 未声明高度过渡，导致外框硬切而内容在动画。
- **证据**：2026-12-04 用户真机反馈“新版登录页切换创建账户时登录框整个跳来跳去、动效很别扭”。核查 `cmd/deskpeer/ui_n4/auth/page.go`：`motion.ApplyPageTransition(authBody, a.Mode, …)` 以 `Mode` 为键重建整个表单（邮箱/密码框也淡出再上浮）；外层 `ui.Column(c)…MinHeight(580).Center()` 垂直居中，注册比登录高约 88px → 卡片顶边瞬移约 44px，扫码约 +120px → 瞬移约 60px；三种模式副标题长度不同可在 1/2 行间切换；`internal/ui/desktop/kit/actions.go` `SegmentedGroove` 选中项字重 600→700 改变非全宽 Tab 宽度。守卫测试 `cmd/deskpeer/ui_n4/auth/page_test.go`（`TestAuthModeSwitchKeepsCardAndSharedFieldsStill` / `TestAuthModeSwitchKeepsAnchorsWithReduceMotion`）在旧代码上 FAIL：切到“Create account”第 0 帧分段控件 `y=170.5 → 127.2`（瞬移 43.3px）；修复后 PASS：登录 ↔ 注册 ↔ 扫码全程 45 帧锚点位移 `≤ 0.5px`，卡片下方引导条逐帧平滑跟随（`419.7 → 506.3`，无单帧跳变）。
- **Seen**：1×（2026-12-04）
- **正确做法**：按上述 5 条修改 `auth/page.go` 并在 `internal/ui/desktop/motion/layout.go` 提供 `ApplyHeightFollow` / `ApplyLayoutFollow` / `ApplyContentSwap` / `ApplyTextSwap`；用 `ui.NewTester` + `Advance` 逐帧采样写回归测试，断言模式切换全过程中分段控件与邮箱框的 Y 坐标不变（守卫测试见 `cmd/deskpeer/ui_n4/auth/page_test.go`）。新增页面凡有模式切换，提交前同样补一条“切换前后锚点元素坐标不变”的 Tester 断言。

### L-029 N4 视觉质感：克制立体层级、整数像素、最小字号与悬停不缩放，声明的字体必须真实加载

- **规则**：
  1. 新拟态凸起/凹陷只留给页面主卡片等 1–2 个焦点元素；输入框、分段槽、次级按钮用平面浅填充 + 1px 细线，避免“卡片 → 凹槽 → 滑块 → 凹槽 → 凸按钮”四层以上嵌套浮雕；
  2. 描边、阴影偏移与模糊使用整数像素（1px 描边、禁止 `0.5` 级 blur），字号使用整数（最小 12px，标签 12/500、正文 13–14/400、标题 18–20/600），禁止 10px 粗体中文标签；
  3. 悬停反馈只改颜色/阴影（≤ 120ms），带文字或全宽元素禁止悬停缩放与亚像素位移；按压缩放仅用于小尺寸控件且不低于 0.97；弹簧默认 `bounce = 0`；
  4. 焦点态必须可辨识（2px 实色焦点环或品牌强调色），不得只用灰色渐变倒角表达；
  5. `ui-spec` 声明的字体族必须在对应端真实注册加载，否则令牌改为与实际回退字体一致。
- **原因**：每个 Surface 同时叠加 145° 渐变填充、1.1–1.5px 渐变倒角描边与 2–3 层黑白对向阴影，一屏数十条明暗边显得脏且过时；小数描边/字号与悬停 `Scale 1.012` 在 Windows 100%/125% 缩放下触发抗锯齿与文字重采样发虚；画布与卡片亮度差过小、焦点环为灰色导致层级与焦点难辨。
- **证据**：2026-12-04 用户反馈“新版前端 UI 质感很差”。核查 `ui-spec/styles/n4-tokens.json`：倒角宽 `1.1/1.15/1.2/1.35/1.5`、`heroElevation` 含 `blur 0.5` 内阴影与 `(8,10)` / `(-6,-6)` 黑白对向阴影、字号 `xs 10.0` / `sm 11.5`；`internal/ui/desktop/motion/helpers.go` `ApplyTactilePose` 悬停 `Pose{Y:-1.1, Scale:1.012}`；`cmd/deskpeer/ui_n4/auth/page.go` 字段标签 `TextXS + FontWeight(700)`；令牌 `sansFamily: "Noto Sans SC"` 但桌面端全仓无任何字体注册代码。
- **Seen**：1×（2026-12-04）
- **正确做法**：质感调整属于跨端令牌变更，只改 `ui-spec/styles/n4-tokens.json` / `ui-spec/motion/motion-tokens.json` 后 `go run ./tools/gen-ui-spec -target all` 并 `-check`，三端同步截图对比验收；`motion.ApplyTactilePose` 去除悬停缩放、弹簧 bounce 归零；在未完成令牌整改前，新页面不得再新增嵌套浮雕层或小于 12px 的文字。
