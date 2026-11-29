# 第三方组件与许可证

DeskPeer 本身采用 [MIT License](LICENSE)。下列第三方组件分别遵循自己的许可证。

## FFmpeg

Windows 安装包包含 FFmpeg 8.1 LGPL-3.0-or-later shared build，用于屏幕采集、Media Foundation H.264 硬件编码和解码。FFmpeg 以独立进程运行，DeskPeer 不把 FFmpeg 静态链接进客户端或 Agent。

- 归档：`ffmpeg-n8.1.3-1004-g8524289d26-win64-lgpl-shared-8.1.zip`
- SHA-256：`2e38ba854a985c50a7aa75ddff5a7390fb5eadb541854a5e70636eccfdbfdcd3`
- FFmpeg 源码：<https://github.com/FFmpeg/FFmpeg/tree/8524289d26>
- 构建脚本：<https://github.com/BtbN/FFmpeg-Builds/tree/autobuild-2026-11-28-13-45>
- 许可证：GNU Lesser General Public License v3.0 or later（LGPL-3.0-or-later）
- 完整许可证：安装目录下的 `ffmpeg/LICENSE.txt`
- 来源与校验说明：安装目录下的 `ffmpeg/SOURCE.txt`

`cmd/deskpeer-mediaprep` 只提取运行所需的 `ffmpeg.exe`、DLL 和许可证，不包含 libx264、libx265 等 GPL 编码器。第三方 Go 模块的许可证以其模块仓库中的声明为准。

## Android 控制端依赖

Android APK 由 Gradle 解析并打包以下主要第三方组件；各自许可证以依赖包内声明为准：

- AndroidX / Jetpack Compose：Apache License 2.0
- Kotlin、kotlinx.coroutines、kotlinx.serialization、OkHttp：Apache License 2.0
- Bouncy Castle（Ed25519/X25519 与 HKDF）：Bouncy Castle License（MIT-style）
- `io.github.webrtc-sdk:android:150.7871.09`：BSD 3-Clause License，包含 WebRTC 原生库

Android 工程版本锁定和依赖声明位于 `android/app/build.gradle.kts`。发布 APK 前应保留对应依赖的许可证文本；第三方源码与许可入口见各依赖仓库。
