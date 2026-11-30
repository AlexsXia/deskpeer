# 发布与在线更新

DeskPeer 使用 MyGo 自带的签名更新器。版本从 `0.0.1` 开始，每次发布只增加补丁号：`0.0.1`、`0.0.2`、`0.0.3`、`0.0.4`、`0.0.5`、`0.0.6`、`0.0.7`、`0.0.8`、`0.0.9`、`0.0.10`。

## 签名密钥

发布密钥位于仓库之外，例如：

```text
%APPDATA%\DeskPeer\release\update-keys\mygo-update.key
%APPDATA%\DeskPeer\release\update-keys\mygo-update.pub
```

`mygo-update.pub` 的内容已经写入 `mygo.json` 的 `updates.publicKey`。私钥同时保存在 GitHub 仓库 secret `MYGO_UPDATER_PRIVATE_KEY`，但绝不能提交到仓库或发到聊天里。丢失私钥后，已安装客户端将无法接受后续更新。

## 发布物边界

桌面客户端 Release 中保留以下资产：

- 用户下载：`deskpeer-setup-<version>-amd64.exe`
- 自动更新：`deskpeer-<version>-windows-amd64.tar.gz`、`update-windows-amd64.json`
- 安装辅助：`SHA256SUMS`、`install.ps1`

自动更新文件继续放在当前仓库的 Release 中，不迁移到独立更新仓库或 R2。`mygo.json` 将 `updates.deltas` 设为 `0`，后续版本不生成 delta，旧客户端直接下载完整签名归档。

不要再往桌面客户端 Release 上传以下文件：

- `deskpeer-agent-<version>-windows-amd64.zip`：托管 Agent 已经内置在安装器中，普通用户不需要单独安装。
- `deskpeer-server-<version>-linux-amd64.zip`：属于自托管控制面，发布到独立服务端 Release 或 CI artifact。
- `deskpeer-<version>-CHECKSUMS.txt`：与 MyGo 自动生成的 `SHA256SUMS` 重复。

GitHub 自动附加的 Source code 压缩包无法关闭。Release 页面必须把 Windows 安装器放在说明顶部，并明确写出“普通用户只需要这一个文件”。

## 发布步骤

1. 修改 `mygo.json` 的 `version`，例如从 `0.0.8` 改为 `0.0.9`。
2. 在 `CHANGELOG.md` 增加完全匹配版本的二级标题，例如 `## 0.0.9`；该段会显示在 DeskPeer 右侧更新抽屉。
3. 运行测试：

```powershell
go test ./...
go vet ./...
```

4. 用私钥执行签名构建并上传到 GitHub draft release：

```powershell
$env:MYGO_UPDATER_PRIVATE_KEY = Get-Content "$env:APPDATA\DeskPeer\release\update-keys\mygo-update.key" -Raw
go tool mygo build -upload
Remove-Item Env:MYGO_UPDATER_PRIVATE_KEY
```

`mygo build -upload` 会先执行 `mygo.json` 的 `buildCommand`：`cmd/deskpeer-mediaprep` 校验仓库内 `third_party/ffmpeg/deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip` 的 SHA-256，并解压最小 FFmpeg 8.1 LGPL-2.1-or-later shared runtime 到 `resources/windows-amd64/ffmpeg/`，随后构建 `deskpeer-agent.exe`。归档约 2.4 MiB，运行时解压后约 6.2 MiB，常规构建不需要联网。媒体包只保留 `gdigrab`、`h264_mf`、H.264 解码、`scale`/`format`、raw H.264 和 Y4M 管道；重新生成方法见 `third_party/ffmpeg/README.md`。构建完成后可检查 `build/windows-amd64/ffmpeg/ffmpeg.exe`、`LICENSE.txt` 和 `BUILD.txt`，再上传安装器、完整更新归档、`SHA256SUMS`、`install.ps1` 和 `update-windows-amd64.json`。

5. 在 draft release 的说明顶部加入下载入口，例如：

```markdown
## Windows 用户下载

只下载一个文件即可：

[DeskPeer <version> Windows 安装器](https://github.com/Syngnat/deskpeer/releases/download/v<version>/deskpeer-setup-<version>-amd64.exe)

安装后直接运行，托管 Agent 会自动启动。更新归档、更新清单和校验和由客户端自动使用，不需要手动下载。

macOS/Linux 客户端尚未正式发布。
```

6. 检查 draft release 的资产，只保留安装器、完整更新归档、更新清单、`SHA256SUMS` 和 `install.ps1`。不要上传 Agent ZIP、Server ZIP 或重复的 `CHECKSUMS` 文件。然后发布为 latest：

```powershell
gh release edit v0.0.9 --draft=false --latest
```

发布后，旧版客户端会从 `Syngnat/deskpeer` 读取 `update-windows-amd64.json`，验证 Ed25519 签名后直接下载完整更新归档并重启。

服务端需要发布时，单独创建服务端 Release，避免覆盖桌面客户端的 latest：

```powershell
gh release create server-v0.0.9 dist/deskpeer-server-0.0.9-linux-amd64.zip --title "DeskPeer Server 0.0.9" --notes "Linux control plane package" --latest=false
```

## Android 控制端发布

Android 版本独立于 Windows 桌面补丁号，首个版本为 `0.1.0`。

Android 正式包通过 GitHub Releases API 检查更新，下载 APK 后校验 `SHA256SUMS` 与 APK 签名，再由 Android 系统安装器确认安装；不依赖 Google Play。`0.1.1` 起提供该能力。

Android Release 必须使用独立标签 `android-v<version>`，例如 `android-v0.1.0`，并且必须使用 `--latest=false`，避免抢走 Windows 客户端使用的 latest Release。

签名密钥位于仓库之外：

```text
%APPDATA%\DeskPeer\release\android\deskpeer-release.jks
%APPDATA%\DeskPeer\release\android\keystore.properties
```

本地构建 `android/keystore.properties` 会自动读取；GitHub Actions 需要以下 secrets：

- `ANDROID_KEYSTORE_BASE64`：keystore 文件的 Base64
- `ANDROID_KEYSTORE_PASSWORD`
- `ANDROID_KEY_ALIAS`
- `ANDROID_KEY_PASSWORD`

发布流程由 `.github/workflows/android-release.yml` 执行：

1. 解码 keystore。
2. 运行 Android 单元测试和 lint。
3. 构建签名 `assembleRelease`。
4. 用 `apksigner verify` 校验签名。
5. 生成 `deskpeer-android-<version>-universal.apk` 和 `SHA256SUMS`。
6. 创建或更新 `android-v<version>` Release，并设置 `--latest=false`。

本地验收：

- APK 包名为 `top.syngnat.deskpeer`，最低 Android 8.0，targetSdk 36。
- `deskpeer-android-<version>-universal.apk` 能安装，且与 Debug 包 `top.syngnat.deskpeer.dev` 并存。
- 登录态在应用重启后恢复，不保存密码。
- 远控码和账号设备都能进入会话；有人值守、无人值守 PIN、拒绝、超时、目标离线和 TURN 路径都要覆盖。
- 真机至少验证 1080p60 画面、直接触控、触控板、右键、滚轮、软键盘、组合键、多显示器、横竖屏切换、切后台和通知栏断开。
- 不把 Android 测试包、AAB、keystore 或密码上传到公开 Release。

## 本地验收

- 关于/登录页显示当前版本，`Check for updates` 能打开右侧更新抽屉。
- 已发布最新版时显示 up to date。
- 发布一个补丁版本后，旧版能显示 release notes、下载并安装。
- 签名错误或文件被篡改时必须拒绝安装。
- `gh release view <tag> --json assets` 中只存在一个面向用户的平台安装器；其余资产为自动更新文件、`SHA256SUMS`、`install.ps1` 或 GitHub 源码附件。
- 新构建的 Windows 安装器应约为 12–15 MiB；若回到约 60 MiB，检查 `resources/windows-amd64/ffmpeg` 是否被完整 FFmpeg 覆盖，并确认 `ffmpeg -encoders` 仍包含 `h264_mf` 和 `wrapped_avframe`。
