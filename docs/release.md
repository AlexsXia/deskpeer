# 发布与在线更新

DeskPeer 的 Windows 客户端、Android 控制端和可选的自托管 Server 包共用一条版本线，并发布到同一个 GitHub Release。

一个版本只对应一个标签，例如 `v0.0.10`。不要创建 `android-v*` 或 `server-v*` 标签，也不要为单个平台另建 Release。这样 Windows、Android 和 Server 的版本号、下载入口、校验清单和发布说明始终一致。

## 发布物边界

统一 Release `v<version>` 可以包含：

| 资产 | 用途 |
| --- | --- |
| `deskpeer-setup-<version>-amd64.exe` | Windows 安装器，普通 Windows 用户只需要这个文件 |
| `deskpeer-<version>-windows-amd64.tar.gz` | Windows 完整签名更新归档，由客户端自动下载 |
| `update-windows-amd64.json` | Windows 在线更新清单，由客户端自动读取 |
| `install.ps1` | Windows 脚本安装备用入口 |
| `deskpeer-android-<version>-universal.apk` | Android 通用 APK，普通 Android 用户只需要这个文件 |
| `deskpeer-server-<version>-linux-amd64.zip` | 可选的自托管控制面包，普通客户端用户不需要下载 |
| `SHA256SUMS` | 同一个 Release 内所有上传资产的统一 SHA-256 清单 |

自动更新文件继续放在当前仓库的 Release 中，不迁移到独立更新仓库或 R2。`mygo.json` 将 `updates.deltas` 设为 `0`，后续版本不生成 delta，旧客户端直接下载完整签名归档。

不要再上传以下文件：

- `deskpeer-agent-<version>-windows-amd64.zip`：托管 Agent 已经内置在安装器中。
- `deskpeer-<version>-CHECKSUMS.txt`：与统一 `SHA256SUMS` 重复。
- 单独的平台 `SHA256SUMS`：统一清单由发布流程持续合并，不要用只包含一个 APK 的文件覆盖它。

GitHub 自动附加的 Source code 压缩包无法关闭；它们不是平台安装包，不需要写进统一校验清单。

## 版本同步

每次发布前同时更新以下位置：

1. `mygo.json` 的 `version`，例如从 `0.0.9` 改为 `0.0.10`。
2. `android/app/build.gradle.kts` 的 `versionName`，必须与 `mygo.json` 完全相同。
3. Android 的 `versionCode`，必须严格递增。当前 `0.0.10` 对应 `10`；不要为了对齐版本号而降低 versionCode。
4. `internal/server/server.go` 的 `Version`，健康检查和 `deskpeer-server version` 必须与统一版本一致。
5. `CHANGELOG.md` 增加完全匹配版本的二级标题，例如 `## 0.0.10`；该段会显示在 DeskPeer 右侧更新抽屉。
6. `README.md`、`README.zh-CN.md`、Android 文档和发布说明里的下载链接、APK 名称与 SHA-256。

平台不各自维护版本线。Android 不再使用 `0.1.x`，Server 不再使用独立的 `server-v*` 版本标签。

## Windows 发布

1. 运行测试：

```powershell
go test ./...
go vet ./...
```

2. 用仓库外的私钥执行签名构建并上传到 GitHub draft release：

```powershell
$env:MYGO_UPDATER_PRIVATE_KEY = Get-Content "$env:APPDATA\DeskPeer\release\update-keys\mygo-update.key" -Raw
go tool mygo build -upload
Remove-Item Env:MYGO_UPDATER_PRIVATE_KEY
```

`mygo build -upload` 会先执行 `mygo.json` 的 `buildCommand`：`cmd/deskpeer-mediaprep` 校验仓库内 `third_party/ffmpeg/deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip` 的 SHA-256，并解压最小 FFmpeg 8.1 LGPL-2.1-or-later shared runtime 到 `resources/windows-amd64/ffmpeg/`，随后构建 `deskpeer-agent.exe`。归档约 2.4 MiB，运行时解压后约 6.2 MiB，常规构建不需要联网。媒体包只保留 `gdigrab`、`h264_mf`、H.264 解码、`scale`/`format`、raw H.264 和 Y4M 管道；重新生成方法见 `third_party/ffmpeg/README.md`。

3. 在同一个 draft release 的说明顶部加入所有平台的下载入口：

```markdown
## 同一版本下载

Windows 用户：

[DeskPeer <version> Windows 安装器](https://github.com/Syngnat/deskpeer/releases/download/v<version>/deskpeer-setup-<version>-amd64.exe)

Android 用户：

[DeskPeer <version> Android 通用 APK](https://github.com/Syngnat/deskpeer/releases/download/v<version>/deskpeer-android-<version>-universal.apk)

自托管 Server 包是可选项，普通客户端用户不需要下载。
```

Windows 安装后直接运行，托管 Agent 会自动启动。更新归档、更新清单和校验和由客户端自动使用，不需要手动下载。

## Android 发布

Android 版本由 `android/app/build.gradle.kts` 读取，并与桌面使用同一个标签。发布前先把 `versionName` 改为当前桌面版本，并让 `versionCode` 严格递增。

签名密钥位于仓库之外：

```text
%APPDATA%\DeskPeer\release\android\deskpeer-release.jks
%APPDATA%\DeskPeer\release\android\keystore.properties
```

本地 `android/keystore.properties` 会自动读取；GitHub Actions 需要以下 secrets：

- `ANDROID_KEYSTORE_BASE64`
- `ANDROID_KEYSTORE_PASSWORD`
- `ANDROID_KEY_ALIAS`
- `ANDROID_KEY_PASSWORD`

统一发布流程由 `.github/workflows/android-release.yml` 执行：

1. 从 Gradle 文件读取 `versionName` 和 `versionCode`。
2. 确认已存在对应的 `v<version>` Release；不存在时失败，不会创建平台专用 Release。
3. 运行 Android 单元测试和 lint，构建签名 `assembleRelease`。
4. 用 `apksigner verify` 校验签名，并用 `aapt2 dump badging` 校验 APK 的版本名和 versionCode。
5. 上传 `deskpeer-android-<version>-universal.apk` 到 `v<version>`。
6. 下载已有的统一 `SHA256SUMS`，替换或追加 APK 条目，再上传回去。不要覆盖 Windows 和 Server 的条目。

Android 更新器只检查标签以 `v` 开头、且包含 `*-universal.apk` 的非草稿、非预发布 Release。`android-v*` 和 `server-v*` 不会被识别。

Android `0.1.x` 的旧更新器只查找 `android-v*`。这些独立标签删除后，旧安装必须手动覆盖安装一次 `0.0.10`；`0.0.10` 起的新更新器会读取统一的 `v*` Release。

Android 不允许普通应用静默覆盖自身。首次安装更新时需要在系统设置中允许 DeskPeer 安装未知应用，之后每次更新仍需在系统安装界面确认。开发版 `top.syngnat.deskpeer.dev` 不执行应用内更新。

## Server 发布

Server 是可选的自托管控制面，仍然和客户端使用同一个版本号。构建 Linux amd64 包：

```powershell
$version = (Get-Content mygo.json -Raw | ConvertFrom-Json).version
$env:CGO_ENABLED = '0'
$env:GOOS = 'linux'
$env:GOARCH = 'amd64'
go build -trimpath -ldflags "-s -w" -o "build/deskpeer-server-$version-linux-amd64" ./cmd/deskpeer-server
Compress-Archive -Path "build/deskpeer-server-$version-linux-amd64" -DestinationPath "dist/deskpeer-server-$version-linux-amd64.zip" -Force
gh release upload "v$version" "dist/deskpeer-server-$version-linux-amd64.zip" --clobber
```

Server 资产只追加到统一 Release，不创建 `server-v*` 标签，也不改变 latest 状态。

## 统一 SHA256SUMS

所有平台资产上传完成后，用远端 Release 重新生成一次统一清单：

```powershell
$tag = 'v0.0.10'
$dir = 'build/release-assets'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$assets = gh release view $tag --json assets --jq '.assets[].name' | Where-Object { $_ -ne 'SHA256SUMS' }
foreach ($asset in $assets) {
  gh release download $tag --pattern $asset --dir $dir --clobber
}
$lines = Get-ChildItem $dir -File | Where-Object { $_.Name -ne 'SHA256SUMS' } | ForEach-Object {
  $hash = (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
  "$hash  $($_.Name)"
}
$utf8 = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllLines((Join-Path $dir 'SHA256SUMS'), ($lines | Sort-Object), $utf8)
gh release upload $tag "$dir\SHA256SUMS" --clobber
```

清单必须覆盖安装器、Windows 更新归档和清单、`install.ps1`、Android APK 和 Server ZIP；不要包含 `SHA256SUMS` 自身或 GitHub 自动生成的源码压缩包。

## 发布 latest

所有平台资产和统一校验清单就绪后，把 draft 发布为 latest：

```powershell
gh release edit v0.0.10 --draft=false --latest
```

发布后，旧版 Windows 客户端会从 `Syngnat/deskpeer` 读取 `update-windows-amd64.json`，验证 Ed25519 签名后直接下载完整更新归档并重启。Android 客户端会检查统一 `v*` Release，下载 universal APK 后校验 SHA-256 和签名。

## 本地验收

- 关于/登录页显示当前版本，`Check for updates` 能打开右侧更新抽屉。
- 已发布最新版时显示 up to date。
- 发布一个补丁版本后，旧版能显示 release notes、下载并安装。
- 签名错误或文件被篡改时必须拒绝安装。
- `gh release view v<version> --json assets` 中，Windows 安装器、Android APK 和 Server ZIP 位于同一个 Release；不再出现 `android-v*` 或 `server-v*` Release。
- 统一 `SHA256SUMS` 同时包含 Windows、Android 和 Server 资产，且每一行都能与远端文件摘要一致。
- 新构建的 Windows 安装器应约为 12–15 MiB；若回到约 60 MiB，检查 `resources/windows-amd64/ffmpeg` 是否被完整 FFmpeg 覆盖，并确认 `ffmpeg -encoders` 仍包含 `h264_mf` 和 `wrapped_avframe`。
