# 第三方组件与许可证

DeskPeer 本身采用 [MIT License](LICENSE)。下列第三方组件分别遵循自己的许可证。

## FFmpeg

Windows 安装包包含 FFmpeg 8.1 LGPL-2.1-or-later shared build，用于屏幕采集、libvpx VP9/VP8 编码和 VP8/VP9/AV1 解码。FFmpeg 以独立进程运行，DeskPeer 不把 FFmpeg 静态链接进客户端或 Agent。

- 归档：`deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip`
- SHA-256：`e0bcb4418de81144aac96b1327901f1032dee176c4f90cbbe4c6b7182349f3c3`
- FFmpeg 源码：<https://github.com/FFmpeg/FFmpeg/tree/8524289d26289716f667e3386378a02c69272332>
- 构建脚本：仓库内 `tools/build-ffmpeg-minimal.ps1`
- 许可证：GNU Lesser General Public License v2.1 or later（LGPL-2.1-or-later）
- 完整许可证：安装目录下的 `ffmpeg/LICENSE.txt`
- 来源与校验说明：安装目录下的 `ffmpeg/SOURCE.txt`

libvpx 以 BSD 许可证静态链接进 FFmpeg，许可证文本见安装目录下的 `ffmpeg/LIBVPX-LICENSE.txt`。`cmd/deskpeer-mediaprep` 只提取运行所需的 `ffmpeg.exe`、DLL 和许可证，不包含 libx264、libx265 等 GPL 编码器。第三方 Go 模块的许可证以其模块仓库中的声明为准。

## Android 控制端依赖

Android APK 由 Gradle 解析并打包以下主要第三方组件；各自许可证以依赖包内声明为准：

- AndroidX / Jetpack Compose：Apache License 2.0
- Kotlin、kotlinx.coroutines、kotlinx.serialization、OkHttp：Apache License 2.0
- Bouncy Castle（Ed25519/X25519 与 HKDF）：Bouncy Castle License（MIT-style）
- `io.github.webrtc-sdk:android:150.7871.09`：BSD 3-Clause License，包含 WebRTC 原生库

Android 工程版本锁定和依赖声明位于 `android/app/build.gradle.kts`。发布 APK 前应保留对应依赖的许可证文本；第三方源码与许可入口见各依赖仓库。
