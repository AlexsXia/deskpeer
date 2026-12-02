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
- **正确做法**：新建生产源文件推荐 ≤ 400 行、上限 800 行；触碰上述超标文件时把新策略/解析/视图拆到同包或同目录新文件，旧文件只做接线。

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
