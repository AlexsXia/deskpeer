# Android 全功能被控端（Android Host）

## 职责与边界

- 负责：
  - 将 Android 8.0+（API 26–36）手机/平板作为 DeskPeer `target` 被控端上线，同时保留本机作为控制端的能力（`controller` 与 `target` 身份密钥、设备 ID 完全解耦）。
  - 提供**免 Root（Rootless）**与**特权（Privileged：Shizuku `UserService` / Root `su` / ADB `app_process` 守护进程）**双引擎统一抽象（`AndroidHostBackend`），按用户偏好（`AUTO` / `PRIVILEGED_ONLY` / `ROOTLESS_ONLY`）自动择优或显式锁定。
  - 承载 WebRTC Answerer 画面推流（仅协商 AV1 / VP9 / VP8，禁止 H.264）、竖屏/横屏旋转实时适配、键鼠与多点触控注入、11 项移动端系统动作、特权物理息屏（`screen.off`）、系统内录音频（`DPA1` 24 字节头 PCM16 DataChannel）、剪贴板文本同步、双栏文件管理（`fs` + `files` DataChannel）以及特权远程 Shell（`terminal` DataChannel）。
  - 支持账号模式（`/ws`：同账号 `trusted`、6 位加密 `unattended` PIN、30 秒 `attended` 人工审批）与匿名分享模式（`/ws/share` + 9 位临时远控码），并由三端控制端（Desktop 12T/N4、iOS 12T/N4、Android）提供对应导航栏、徽标与模式门控。
- 不负责：
  - 远程 Agent CLI 模式（`session_kind = "agent"` 在 `AndroidHostController` 与控制端均明确拒绝/隐藏，`agent_cli_unsupported`）。
  - 麦克风采集（`audioMic = false`）与文件剪贴板批次（`clipboardFiles = false`）。
  - iOS 被控端（`isRemoteControllable` 继续阻断 `platform == "ios"` 与 `role == "controller"`）。
  - 绕过 Android 系统锁屏凭据或 DRM `FLAG_SECURE` 硬件保护层（Rootless 模式由系统安全策略限制，Privileged 仅在用户主动授权的 Shizuku/Root/ADB 权限范围内工作）。

## 真源

- 跨端协议与服务端元数据缓存：
  - Go 协议真源：`internal/protocol/messages.go`（`CapabilityMobileNav` / `CapabilityPrivilegedInput` / `CapabilityScreenOff` / `CapabilityMultiTouch` / `CapabilityAudio` / `CapabilityClipboard`、`HostModeRootless` / `HostModePrivileged`、`ClientHelloPayload.{HostMode,Arch}`、`PresencePayload`、`SessionAcceptPayload`）、`internal/protocol/datachannel.go`（`ControlScreenOff = "screen.off"`、`ErrorCodeScreenOffUnsupported`、`SupportedMobileSystemActions(privileged)`、`ControlMessage.{ScreenOffSupported,ScreenOffActive}`、`MonitorInfo.Rotation`）、`internal/protocol/video.go`（短边缩放 `ResolutionPresets` 与旋转保持 `NormalizeVideoSettings`）、`internal/input/input.go`（`TouchPoint` 与 `type="touch"` 1..10 指针校验）。
  - 控制面与 Go 客户端：`internal/server/{hub,ws,share,handlers}.go`（`metaMu` 缓存在线 `capabilities`/`host_mode`，不放宽 REST `DisallowUnknownFields()`）、`internal/client/client.go`。
  - 移动端协议镜像：`android/.../core/model/ProtocolModels.kt`、`ios/DeskPeerCore/Sources/DeskPeerCore/{ProtocolModels,SessionMediaState,RemoteCodeFormatter,RemoteSessionPolicy}.swift`。
- Android 被控端核心与双引擎：
  - 统一接口与路由：`android/.../host/core/{HostBackend,HostBackendSelector,AndroidHostController,HostSessionEngine,HostDataChannelRouter,HostVideoEncoderFilter,HostForegroundService,HostFsResponder,HostTerminalBridge,DpaAudioFramer}.kt`。
  - Rootless 引擎：`android/.../host/rootless/{RootlessHostBackend,DeskPeerAccessibilityService,MouseGestureTranslator}.kt`、`android/app/src/main/res/xml/deskpeer_accessibility_service.xml`。
  - Privileged 引擎（零 NDK）：
    - AIDL：`android/app/src/main/aidl/top/syngnat/deskpeer/host/privileged/IPrivilegedHostService.aidl`。
    - 服务端进程：`android/.../host/privileged/server/{DisplayCompat,PrivilegedInputMapping,PrivilegedInputInjector,PrivilegedClipboard,PrivilegedAudioCapturer,PrivilegedShellRunner,PrivilegedHostService,DaemonVideoEncoder,PrivilegedHostMain}.kt`。
    - 客户端桥接：`android/.../host/privileged/client/{PrivilegedHostBackend,ShizukuBridge,RootAdbDaemonBridge,PrivilegedFrameProtocol,PassthroughVideoEncoder}.kt`。
- 配置与安全状态：
  - `android/.../core/security/{HostPinHasher,SecureStore,IdentityManager}.kt`：`HostSettings`（偏好引擎、PBKDF2-HMAC-SHA256 120k 迭代 PIN 哈希与 16 字节盐、`allowTrustedSameAccount`、`allowExternalPin`、`autoLockOnDisconnect`、`defaultScreenOff`、`rightClickBack`、`allowRootSystemFs`）及独立的 `target` Ed25519+X25519 密钥对均经 Android Keystore AES-GCM 持久化于 `SecureStore`。
  - 唯一写入点：`AndroidHostController.updateSettings` / `SecureStore.saveHostSettings`（策略）、`AndroidHostController.ensureRegisteredAndToken`（`targetDeviceId` 与匿名分享 `shareDeviceId`）。
- 三端控制端 Android 被控支持：
  - Desktop：`cmd/deskpeer/{main,devices_view,session_controller,session_android_bar,session_toolbar,session_system_actions,ui_bridge,ui_bridge_session,i18n}.go`、`cmd/deskpeer/uibridge/`、`cmd/deskpeer/ui_n4/{devices/{page,carousel,list},session/{window,popovers,android_rail}}.go`。
  - iOS：`ios/DeskPeerApp/{AppViewModel.swift,Session/WebRTCSessionEngine.swift,Views/{HomeView,SessionView,DeskPeerComponents}.swift,UI/N4/Screens/{N4HomeView,N4SessionView,N4SessionOverlays,N4AndroidNavBar}.swift}`。
  - Android 控制端：`android/.../core/session/{InputMappings,SessionEngine}.kt`。

## 运行时路径

```text
控制端（Desktop 12T/N4 · iOS 12T/N4 · Android）
  ├─ 识别 Android target（capabilities + host_mode 徽标；隐藏 Agent CLI；按 shell/privileged 门控 Remote Shell）
  ├─ 信令：/ws 或 /ws/guest -> deskpeer-server (转发 session.request / offer / answer / ice / presence.update)
  └─ Android 被控端（AndroidHostController + HostForegroundService）
       ├─ 身份与鉴权：target Ed25519+X25519 独立密钥；trusted / unattended(X25519+HKDF+AES-GCM+PBKDF2) / attended(30s)
       ├─ HostSessionEngine（WebRTC Answerer；校验 Offer Ed25519 签名、签发 Answer 签名；仅 AV1/VP9/VP8）
       ├─ HostDataChannelRouter（control / input / pointer / clipboard / fs / files / audio-system / terminal）
       └─ HostBackendSelector（AUTO: Shizuku > Root su > ADB daemon > Rootless）
            ├─ [Rootless] RootlessHostBackend
            │    ├─ 画面：MediaProjection + ScreenCapturerAndroid（DisplayListener 实时上报旋转）
            │    ├─ 音频：复用同一 MediaProjection 实例 -> AudioPlaybackCaptureConfiguration (API 29+) -> DPA1
            │    ├─ 输入：MouseGestureTranslator + DeskPeerAccessibilityService（GestureDescription / 全局导航 / SET_TEXT）
            │    └─ 剪贴板/文件：ClipboardManager + HostFsResponder（LocalFsProvider / FileTransferReceiver）
            └─ [Privileged] PrivilegedHostBackend
                 ├─ Shizuku 路径：IPrivilegedHostService (UserService) -> DisplayCompat 零拷贝写入 Parcelable Surface -> WebRTC 原生编码
                 ├─ Root su / ADB 路径：app_process (PrivilegedHostMain) 监听抽象域套接字 @deskpeer_priv_${appId}
                 │    ├─ 双向认证：SO_PEERCRED UID 校验 + stdin 32 字节密钥常量时间比对（严禁经 argv 传递，3s 超时）
                 │    ├─ 画面：DisplayCompat (API 34+ VirtualDisplayConfig / API 26–33 SurfaceControl) -> DaemonVideoEncoder (HW MediaCodec) -> DPP1 -> PassthroughVideoEncoder (含 BWE/PLI 回传)
                 │    └─ 音频/Shell：PrivilegedAudioCapturer (REMOTE_SUBMIX -> DPA1) / PrivilegedShellRunner (/system/bin/script -qfc 或 /system/bin/sh -i)
                 └─ 输入/息屏/剪贴板：PrivilegedInputInjector (InputManagerGlobal/InputManager，10 指 PointerStateMachine，CJK 走 IClipboard 粘贴+180ms 恢复) + DisplayCompat.setDisplayPowerMode
```

## 状态与不变量

- **双身份解耦与自控防护**：Android 本机 `controller` 与 `target` 各自持有独立 Ed25519+X25519 密钥对与 `device_id`，不会复用控制端 ID 注册被控端；控制端设备列表过滤自身 `targetDeviceId`，防止本机控本机。
- **单次 `MediaProjection` 令牌不变量**：Android 14+/15+ 禁止重复调用 `getMediaProjection()`；`RootlessHostBackend.startAudio` 必须复用 `ScreenCapturerAndroid.mediaProjection` 同一实例，绝不再取新 token；`HostForegroundService` 须先以 `FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION`（API 34+ 且有录音权限时附加 `MICROPHONE`）进入前台再启动 Rootless 采集，待机或 Privileged 模式使用 `FOREGROUND_SERVICE_TYPE_SPECIAL_USE`。
- **特权物理息屏恢复不变量**：开启 `screen.off` 后，`DisplayCompat` 注册 JVM `ShutdownHook`，且 `HostSessionEngine.close`、`AndroidHostController.teardownActiveSession` 与 `PrivilegedHostMain` 退出 `finally` 均强制恢复 `POWER_MODE_NORMAL`，确保断连、取消或守护进程崩溃不会把实体屏幕永久锁黑。
- **特权守护进程 IPC 安全不变量**：`PrivilegedHostMain` 绑定抽象 Unix 套接字 `deskpeer_priv_${appId}`，连接建立 3 秒内必须完成 `TYPE_AUTH` 帧认证，同时验证内核 `SO_PEERCRED` UID 等于启动参数 `--app-uid` 且 32 字节随机共享密钥常量时间相等；`RootAdbCommandBuilder` 对 `su` 仅用 `--stdin-secret` 管道喂密，绝不把密钥暴露在进程 `argv` 中。
- **能力与会话权限门控**：
  - Rootless 声明 `mobile_nav`、`clipboard`、`files`（API 29+ 且授予 `RECORD_AUDIO` 时附加 `audio`）；Privileged 声明完整 8 项能力（额外包含 `privileged_input`、`screen_off`、`multi_touch`、`shell`）。
  - 服务端在 `handleHello` / `handleShareHello` 与 `forwardPresence` 缓存归一化后的 `capabilities`（上限 32 项、单项 ≤ 64 字符）和 `host_mode`，保持 `POST /api/v1/devices` 与 `/api/v1/share/register` 的严格 `DisallowUnknownFields()` 不变。
  - `HostFsResponder` 默认仅暴露应用/用户可读写存储目录，`HostSettings.allowRootSystemFs` 默认 `false`（显式开启才允许 Root 文件系统浏览）。
  - 竖屏/横屏切换时，编码端与三端控制端均以**短边**（`min(width, height)`）保持所选清晰度档位（例如 `1080×2400` ↔ `2400×1080` 下 `720p` 保持 `720×1600` ↔ `1600×720`），并随 `MonitorInfo.rotation` 同步更新而不重置为默认档位。

## 失败语义

- **引擎不可用与回退**：
  - `AUTO` 模式下 Privileged 未就绪时，`HostBackendSelector` 自动回退至 `RootlessHostBackend` 并附带 `fallbackReason = "privileged_not_ready"`；`PRIVILEGED_ONLY` 下绝不静默降级，返回 `privileged_backend_unavailable`。
  - Shizuku 就绪但零拷贝 `Surface` 创建失败时，`PrivilegedHostBackend.startVideo` 自动尝试回退至已连接的 Root/ADB 守护进程；守护进程也不可用时上报 `privileged_daemon_unavailable`。
  - Rootless 缺少 `MediaProjection` 授权时在 `handleSessionRequest` 阶段拒绝（`screen_capture_permission_required`）；会话中途被系统回收投影时 `MediaProjection.Callback.onStop` 清空旧授权并触发 `media_projection_stopped` 结束会话。
- **鉴权 / 能力 / 协议拒绝**：
  - `session_kind = "agent"` → `agent_cli_unsupported`；无 `shell` 能力请求 `shell` → `shell_unsupported`；未设 PIN 或外部访客被 `allowExternalPin=false` 拦截 → `unattended_disabled`；PIN 解密或 PBKDF2 校验失败 → `invalid_pin`；Offer Ed25519 指纹签名不匹配 → 关闭会话 `offer_signature_invalid`。
  - Rootless 或不支持 `DisplayControl`/`SurfaceControl` 电源模式的机型收到 `screen.off` 时，发送非致命控制错误 `code = "screen_off_unsupported"`，控制端展示提示但不中断画面与会话。
  - 无障碍服务未开启时，Rootless 输入/系统动作返回失败 `accessibility_service_not_enabled`，不崩溃进程。
- **超时与断开**：
  - `attended` 人工审批超时（`30s`）或用户拒绝均发送 `session.reject(reason="rejected")`，不创建 `PeerConnection`。
  - 信令断线时 `AndroidHostController` 以 2 秒起指数退避至 20 秒自动重连；通知栏「断开」经 `HostDisconnectReceiver` → `HostServiceBus` 立即结束当前会话（空闲待机时停止托管）；会话结束且启用 `autoLockOnDisconnect` 时异步触发 `screen_lock`。

## 验证

```bash
# 1. Go 协议、输入、客户端、服务端并发竞态测试 + 桌面控制端与仓库门禁
go test -race -count=1 ./internal/protocol/... ./internal/input/... ./internal/client/... ./internal/server/... ./cmd/deskpeer/...
go vet ./...
go test -count=1 ./internal/repoguard

# 2. Android 单测、Lint 与 APK 构建（JDK 21 + Android SDK 36）
cd android
./gradlew --no-daemon testDebugUnitTest lintDebug assembleDebug assembleDebugAndroidTest

# 3. iOS DeskPeerCore 校验与全量 Swift 语法检查
swift run --package-path ios/DeskPeerCore DeskPeerCoreVerify
```

### 真机验收矩阵（发布前必须实测）

- **OS 版本覆盖**：Android 8–10（API 26–29，`SurfaceControl` + AudioPlaybackCapture 下界）、Android 11–13（API 30–33）、Android 14–16（API 34–36，`VirtualDisplayConfig` + `DisplayControl` + 单次 `MediaProjection` + `FOREGROUND_SERVICE_TYPE_*`）。
- **双引擎与权限路径**：Rootless（MediaProjection + 无障碍 + 内录）、Shizuku `UserService`、Root `su`、ADB 无线调试 `app_process`（覆盖正式包 `top.syngnat.deskpeer` 与开发包 `top.syngnat.deskpeer.dev`）。
- **核心场景**：竖屏 ↔ 横屏旋转保持画质、特权 `screen.off` 息屏及强杀守护进程自动亮屏、10 指多点触控与 CJK 输入法粘贴恢复、受限厂商 ROM（MIUI / HyperOS / ColorOS / OriginOS 开启「USB 调试（安全设置）」）、TURN 窄带码率整形与长时间保活稳定性。

## 已知边界 / 未确认

- 未确认：真实物理机跨 Android 8–16 与主流国产 ROM（MIUI/HyperOS、ColorOS、OriginOS、OneUI、Pixel）的 `DisplayCompat` 私有反射、`REMOTE_SUBMIX` 内录与 `screen.off` 兼容性尚未完成全矩阵真机验收。
- 未确认：Rootless 模式在锁屏界面、系统权限弹窗及标记 `FLAG_SECURE` 的金融/受保护窗口上的黑屏与无障碍拦截属 Android 系统限制，仅 Privileged 模式可绕过普通交互限制（硬件 DRM 层仍不可截获）。
- 已知约束：`AndroidHostController` 当前未在 Android 端单独实现类似桌面端 `unattended.Gate` 的本地连续错 PIN 指数退避（外部 `/ws/guest` 仍受服务端双窗口限流保护）；`PrivilegedHostBackend` 在非 Shizuku 模式下采用 `DaemonVideoEncoder` 硬件 `MediaCodec`，若特定机型无 VP9/VP8/AV1 硬件编码器会经 `video_fallback` 通知报错并需切回 Shizuku 或 Rootless 模式。
