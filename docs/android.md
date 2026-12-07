# Android 手机控制端与被控端

状态：Android 客户端已同时实现**控制端**与**全功能被控端（Android Host，免 Root `Rootless` + Shizuku/Root/ADB `Privileged` 双引擎）**，并通过单元测试、lint、repoguard 与 Debug APK 构建校验；VP9/VP8/AV1 能力探测、多轨预协商及三端控制端对 Android 目标的适配（导航栏、物理息屏、多点触控、竖屏/横屏短边清晰度保持）均已实现。设置页提供自动/硬件/软件三态解码，硬件模式只协商本机 `MediaCodec` 真正标记为硬件加速且支持 DeskPeer 所用 profile 的 codec，自动模式才允许失败后软回退。尚未在跨 Android 8–16 实体手机矩阵上完成长时间编码/解码、温度、弱网与各厂商 ROM 特权反射全量验收；被控端详细子系统契约见 [`docs/subsystems/android-host.md`](subsystems/android-host.md)。

## 能力范围

### 作为控制端（控制桌面与 Android 被控端）

- 账号登录、设备列表（展示桌面与 Android 目标的在线状态及 `Privileged`/`Rootless` 模式徽标，过滤自身 `targetDeviceId` 防止自控）与同账号免确认 `trusted` 直连。
- 免登录 9 位远控码与永久固定设备码；临时远控码目标仍须本地确认。
- 账号设备的 6 位无人值守 PIN；加密在手机本地完成（X25519 + HKDF-SHA256 + AES-GCM），服务端无法读取 PIN。
- VP9/VP8/AV1 RTP 解码显示；自动/硬件/软件三态由 `DecoderMode` 持久化。硬件模式使用 `LowLatencyHardwareOnlyVideoDecoderFactory`，其 supported codecs 来自 `MediaCodec.isHardwareAccelerated` 且要求 VP8 Main / VP9 Profile 0 / AV1 Main8 profile；若本机没有满足条件的硬解 codec，设置页不显示硬件选项。首帧 watchdog 只认 `SurfaceViewRenderer.onFirstFrameRendered()`，不再把“解码器产帧”误判为“屏幕已显示”。
- 直接触控和虚拟触控板双模式、左/右键、滚轮、软键盘、组合键、多显示器、竖屏/横屏短边清晰度切换；控制 Android 被控端时默认直触、支持多点触控（`multi_touch`）及移动端导航动作与特权息屏开关（`screen.off`）。
- 剪贴板同步、双栏文件管理（`fs` + `files`）、远程 Shell（`terminal`）与桌面目标的远程 Agent CLI（`agent`）。
- 前台会话服务、通知栏断开按钮、沉浸会话。

### 作为全功能被控端（Android Host，`role="target"`）

- **双身份隔离**：被控端使用独立的 `target` 设备 ID 与 Ed25519/X25519 密钥对，支持账号模式（`/ws`：同账号 `trusted`、本地 6 位 PBKDF2-HMAC-SHA256 120k 迭代无人值守 PIN、30 秒人工 `attended` 审批）与匿名分享模式（`/ws/share` + 9 位临时远控码）。
- **免 Root 引擎（Rootless，`host_mode="rootless"`）**：
  - `MediaProjection` + `ScreenCapturerAndroid` 采集（AV1/VP9/VP8，不含 H.264）与 `DisplayListener` 旋转追踪；
  - Android 10+（API 29+）复用同一 `MediaProjection` 实例进行 `AudioPlaybackCaptureConfiguration` 系统内录（24 字节头 `DPA1` 48 kHz 立体声 PCM16 DataChannel）；
  - `DeskPeerAccessibilityService` + `MouseGestureTranslator` 实现点击/长按/连续拖拽/滚轮滑动、右键返回、文本输入与 8 项系统导航动作（`nav_back`/`nav_home`/`nav_recents`/`nav_notifications`/`nav_quick_settings`/`screen_lock`/`volume_up`/`volume_down`）；
  - `ClipboardManager` 文本剪贴板同步与 `HostFsResponder` 双向文件浏览传输（`fs` + `files` DataChannel）。
- **特权引擎（Privileged，`host_mode="privileged"`，零 NDK，优先级 Shizuku > Root `su` > ADB `app_process`）**：
  - 无需 `MediaProjection` 弹窗与无障碍服务；通过 `DisplayCompat` 兼容 Android 8–16（API 34+ `VirtualDisplayConfig` / API 26–33 `SurfaceControl`）：Shizuku `UserService`（`IPrivilegedHostService.aidl`）零拷贝写入 Parcelable `Surface` 直喂 WebRTC；Root `su` / ADB 无线调试 `app_process`（`PrivilegedHostMain`）通过抽象域套接字 `@deskpeer_priv_${appId}`（强制 `SO_PEERCRED` UID + `stdin` 32 字节密钥认证）与 `DPP1` 帧承载硬件 `MediaCodec` 编码透传；
  - 完整 8 项能力：额外提供 10 指多点触控（`type="touch"`）、`InputManagerGlobal`/`InputManager` 系统级键鼠与 CJK 剪贴板粘贴恢复、物理息屏控制（`screen.off`，断连/异常退出强制亮屏恢复）、`power_toggle`/`screen_wake`/`rotate_screen` 动作、`REMOTE_SUBMIX` 系统内录与 `/system/bin/sh` 远程 Shell（`terminal` DataChannel）。
- **前台保活与安全边界**：`HostForegroundService` 按模式切换 `mediaProjection`（+ 可选 `microphone`）或 `specialUse` 前台类型并提供通知栏一键断开；支持断连自动锁屏与默认隐藏 Root `/` 系统目录（`allowRootSystemFs` 默认关闭）。

当前明确不支持：

- Android 被控端不提供远程 Agent CLI（`session_kind="agent"` 明确拒绝 `agent_cli_unsupported`）、麦克风采集（`audioMic=false`）与文件剪贴板批次（`clipboardFiles=false`）。
- 同账号免确认直连需要更新后的桌面 Agent；旧版 Agent 不支持 `trusted`，会拒绝该模式。
- Google Play 分发。

## 安装

Android 0.0.14 已发布，和 Windows 共用同一个 [`v0.0.14` Release](https://github.com/Syngnat/deskpeer/releases/tag/v0.0.14)。

- 推荐：[deskpeer-android-0.0.14-arm64-v8a.apk](https://github.com/Syngnat/deskpeer/releases/download/v0.0.14/deskpeer-android-0.0.14-arm64-v8a.apk)，约 27.43 MiB
- 兼容：[deskpeer-android-0.0.14-universal.apk](https://github.com/Syngnat/deskpeer/releases/download/v0.0.14/deskpeer-android-0.0.14-universal.apk)，约 61.64 MiB

```text
SHA-256 arm64-v8a: d09d9e0783e441a43bb218bd69c1b3a1e6f20fcec61614c4d9d8ba69d0889d8c
SHA-256 universal: 5035e6da8327b63029c6fc7becbc99e84becd9c35afce27046e270f6224ea508
```

> 0.0.10 起 Android 与桌面使用同一版本号和同一个 Release。曾安装 Android 0.1.x 的用户需要手动覆盖安装一次 0.0.10；之后的应用内更新会继续从统一的 `v*` Release 检查。

Android 8.0（API 26）或更新版本可用。界面跟随系统语言，当前提供英文和简体中文。APK 使用项目自签名证书，不走 Google Play，因此系统会要求允许浏览器或文件管理器“安装未知应用”。arm64 包只包含 `arm64-v8a` WebRTC 原生库；universal 包包含 `arm64-v8a`、`armeabi-v7a`、`x86_64` 和 `x86`。

首次启动不再立即请求通知权限；进入第一个远程会话时，Android 13+ 会询问通知权限，用于保持前台会话和提供通知栏断开入口。拒绝通知权限仍可控制电脑，但系统通知可能不可见。

## 使用

### 服务器地址

首次使用自托管控制面时，可在欢迎页右上角打开 **Server**，填写控制面地址并保存。未登录也能修改地址；切换服务器会清除旧服务器的登录状态。正式包的服务器地址必须使用 HTTPS，只有 Debug 包允许本地 `http://` 测试地址。

### 账号控制

1. 用现有 DeskPeer 账号登录。Android 会静默注册一个隐藏的 `controller` 设备，不需要手动“注册本机”。
2. 手机设备列表会显示同账号电脑及其在线状态。
3. 选择在线电脑并点击“直接控制”。同账号设备使用服务端校验的 `trusted` 会话，不再等待电脑端确认。
4. 如需兼容旧版 Agent 或使用无人值守场景，仍可输入目标电脑已开启的 6 位 PIN。
5. 会话默认横屏。顶部握柄可唤出控制栏，5 秒无操作自动隐藏。

### 应用内更新

正式包在“设置 → 应用更新”中检查 GitHub 上最新的统一 DeskPeer Release（`v<version>`）。发现新版本后可下载通用 APK，客户端会校验 SHA-256，并校验 APK 包名与当前应用签名；随后交回 Android 系统安装器。

Android 不允许普通应用静默覆盖自身。第一次安装更新时需要在系统设置中允许 DeskPeer 安装未知应用，之后每次更新仍需在系统安装界面确认。开发版 `top.syngnat.deskpeer.dev` 不执行应用内更新，避免覆盖开发包。

### 远控码

不登录也能进入“远控码”，输入电脑上显示的 9 位远控码。远控码只用于建立临时访客连接，目标电脑仍会弹窗确认；不能绕过无人值守 PIN。

### 会话手势

- 直接触控：单指点按/拖拽，双指轻点右键，双指上下滑动滚轮。
- 触控板：单指拖动移动远端鼠标，轻点左键，双指轻点右键，双指上下滑动滚轮。
- 键盘按钮发送已上屏的文本；拼音组合阶段不会发送到电脑。
- 画质默认 `1080p60`，可在会话控制栏切换 `720p`、`1080p`、原生分辨率和 30/60 帧。

## 本地构建

需要：

- JDK 21。
- Android SDK Platform 36。
- Build Tools 36.0.0。
- Platform Tools 和可选的真机/模拟器。

PowerShell：

```powershell
$env:ANDROID_HOME = 'C:\path\to\Android\Sdk'
$env:ANDROID_SDK_ROOT = $env:ANDROID_HOME

cd android
.\gradlew.bat testDebugUnitTest lintDebug assembleDebug
```

正式双包构建：

```powershell
.\gradlew.bat assembleRelease -PdeskpeerAbiSplits=true
```

输出：

```text
android/app/build/outputs/apk/release/app-arm64-v8a-release.apk
android/app/build/outputs/apk/release/app-universal-release.apk
```

macOS/Linux：

```sh
export ANDROID_HOME="$HOME/Android/Sdk"
export ANDROID_SDK_ROOT="$ANDROID_HOME"
cd android
./gradlew testDebugUnitTest lintDebug assembleDebug
```

正式双包构建：

```sh
./gradlew assembleRelease -PdeskpeerAbiSplits=true
```

Debug APK：

```text
android/app/build/outputs/apk/debug/app-debug.apk
```

Debug 包名是 `top.syngnat.deskpeer.dev`，版本名带 `-dev`，可与正式包并存。

Compose 截图测试在连接了模拟器或真机时运行：

```sh
cd android
./gradlew connectedDebugAndroidTest
```

测试会把 `welcome.png`、`server-settings.png`、`home.png`、`settings.png`、`guest-code.png`、`connection-sheet.png` 写入目标应用的 `files/screens/` 目录。
其中 `GuestSessionE2ETest` 是可选测试，不传参时会跳过。需要本地开发控制面运行在 `10.0.2.2:8080`、分享 Agent 已启动，并传入当前远控码：

```powershell
adb shell am instrument -w -r `
  -e class top.syngnat.deskpeer.ui.GuestSessionE2ETest `
  -e guestCode 123456789 `
  top.syngnat.deskpeer.dev.test/androidx.test.runner.AndroidJUnitRunner
```

该测试会从欢迎页写入本地服务器地址、加入远控码，并等待 `SessionEngine` 进入已连接状态后截图。

## Release 签名

Android 发布必须签名。签名密钥位于仓库之外，例如：

```text
%APPDATA%\DeskPeer\release\android\deskpeer-release.jks
%APPDATA%\DeskPeer\release\android\keystore.properties
```

本地 `android/keystore.properties` 与 keystore 已被 `.gitignore` 排除，不能提交。GitHub Actions 使用以下 secrets：

- `ANDROID_KEYSTORE_BASE64`
- `ANDROID_KEYSTORE_PASSWORD`
- `ANDROID_KEY_ALIAS`
- `ANDROID_KEY_PASSWORD`

Release 工作流：

- 文件：`.github/workflows/android-release.yml`
- 版本：与 Windows、Server 共用 `v<version>`，不再创建 `android-v*` 标签。
- 行为：读取 `android/app/build.gradle.kts` 的版本，构建签名 APK，验证 `versionCode`/`versionName` 后上传到已有的统一 Release。
- 资产：只新增或替换 `deskpeer-android-<version>-universal.apk`，并把 APK 条目合并进已有的统一 `SHA256SUMS`；不创建新 Release，也不修改 latest 状态。
- 版本号：每次发版同步更新 `versionName`，并确保 `versionCode` 严格递增。

## 架构

```text
Android (Jetpack Compose, 零 NDK)
  ├── REST: 登录、刷新、设备（controller + target）、ICE、远控码加入、匿名分享注册
  ├── WebSocket: /ws、/ws/guest、/ws/share，协议 deskpeer.v1（client.hello 携带 capabilities / host_mode / arch）
  ├── Controller (SessionEngine): AV1/VP9/VP8 RTP 解码 + control/input/pointer/clipboard/fs/files/audio/terminal/agent DataChannel
  ├── Host (AndroidHostController + HostSessionEngine):
  │     ├── RootlessHostBackend: MediaProjection + AccessibilityService + AudioPlaybackCapture(DPA1) + HostFsResponder
  │     └── PrivilegedHostBackend: Shizuku UserService (零拷贝 Surface) / Root su & ADB app_process (SO_PEERCRED+stdin 32B secret LocalSocket + DPP1 + MediaCodec + REMOTE_SUBMIX + screen.off + shell)
  ├── Android Keystore (SecureStore): refresh token、独立的 controller/target ID 与 Ed25519/X25519 身份、HostSettings (PBKDF2 PIN 哈希)
  └── Foreground Services: 控制会话保活 + HostForegroundService (mediaProjection|specialUse|microphone + 通知栏断开)
```

- 控制器设备静默注册为 `role=controller`，Android 被控端使用独立密钥注册为 `role=target`（或匿名 `/api/v1/share/register`），两端身份完全隔离，且本地设备列表过滤自身 `targetDeviceId`。
- 无人值守 PIN 使用目标设备 X25519 公钥，HKDF-SHA256 + AES-GCM，绑定 `sessionID:controllerID:targetID`；Android 被控端本地以 PBKDF2-HMAC-SHA256（120,000 次迭代 + 16 字节随机盐）保存并常量时间比对。
- 屏幕视频只使用 RTP（AV1/VP9/VP8）；不再创建 `screen` DataChannel，也不再解析 `DPS1` JPEG 帧，也不协商 H.264。
- 输入事件沿用 `internal/input.Event` JSON（坐标归一化到 `0..1`），并扩展多点触控 `type="touch"`（`pointers` 1..10 指）；被控端按能力声明支持 `control` 中的 11 项移动端系统动作与 `screen.off` 物理息屏。
- Android UI 使用 Jetpack Compose 和 `io.github.webrtc-sdk:android`，不使用 WebView 或 MyGo Android 视频插件。

## 已知限制

- 真实 Android 物理机跨 Android 8–16（API 26–36）与国产定制 ROM（MIUI/HyperOS、ColorOS、OriginOS、OneUI 等）的 `DisplayCompat` 特权反射、`screen.off` 物理息屏、`REMOTE_SUBMIX` 内录、1080p60 编码/解码温度、弱网与长时间保活仍需真机矩阵验收；当前已通过单元测试、lint、repoguard 与模拟器/APK 构建校验。
- Rootless 模式受 Android 系统安全策略限制，无法穿透 `FLAG_SECURE` 窗口、系统权限弹窗及系统锁屏；在部分国产 ROM 上开启 ADB 特权模式需同时打开开发者选项中的「USB 调试（安全设置）」。
- Android 被控端暂不支持远程 Agent CLI、麦克风采集与文件剪贴板批次。
- 手机横屏被系统分屏或多窗口限制时，布局会自动适配；Android 16 大屏设备可能忽略强制横屏请求。
