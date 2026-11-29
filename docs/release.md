# 发布与在线更新

DeskPeer 使用 MyGo 自带的签名更新器。版本从 `0.0.1` 开始，每次发布只增加补丁号：`0.0.1`、`0.0.2`、`0.0.3`。

## 签名密钥

发布密钥位于仓库之外，例如：

```text
%APPDATA%\DeskPeer\release\update-keys\mygo-update.key
%APPDATA%\DeskPeer\release\update-keys\mygo-update.pub
```

`mygo-update.pub` 的内容已经写入 `mygo.json` 的 `updates.publicKey`。私钥同时保存在 GitHub 仓库 secret `MYGO_UPDATER_PRIVATE_KEY`，但绝不能提交到仓库或发到聊天里。丢失私钥后，已安装客户端将无法接受后续更新。

## 发布步骤

1. 修改 `mygo.json` 的 `version`，例如从 `0.0.1` 改为 `0.0.2`。
2. 在 `CHANGELOG.md` 增加完全匹配版本的二级标题，例如 `## 0.0.2`；该段会显示在应用内更新窗口。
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

`mygo build -upload` 会先执行 `mygo.json` 的 `buildCommand`，把 `deskpeer-agent.exe` 构建到 Windows 平台资源目录，然后上传包含托管 Agent 的 Windows 安装器、签名更新归档、delta（从旧版本发布后）和 `update-windows-amd64.json`。普通用户只需安装客户端，客户端会自行启动并管理托管 Agent。

`mygo build -upload` 不上传独立的 Agent/控制面包和总校验和。发布时还需要生成并上传 `deskpeer-agent-<version>-windows-amd64.zip`、`deskpeer-server-<version>-linux-amd64.zip`，最后为全部发布资产生成 `deskpeer-<version>-CHECKSUMS.txt`。

5. 检查 draft release，然后发布为 latest：

```powershell
gh release edit v0.0.2 --draft=false --latest
```

发布后，`0.0.1` 客户端会从 `Syngnat/deskpeer` 读取 `update-windows-amd64.json`，验证 Ed25519 签名后应用内安装并重启。

## 本地验收

- 关于/登录页显示当前版本，`Check for updates` 能打开更新窗口。
- 已发布最新版时显示 up to date。
- 发布一个补丁版本后，旧版能显示 release notes、下载并安装。
- 签名错误或文件被篡改时必须拒绝安装。