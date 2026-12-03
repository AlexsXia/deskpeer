# Agent 运行与部署

DeskPeer 的桌面客户端自带一个托管 `deskpeer-agent.exe`。普通用户不需要阅读本文；这里面向无界面部署、Windows 服务、诊断和维护人员。

## 托管 Agent

`DeskPeer.exe` 启动时会从安装目录拉起同目录的 Agent，并以客户端进程作为看门狗。客户端正常退出时 Agent 一起退出；客户端异常退出时，看门狗会回收 Agent。

两种模式：

- **未登录/匿名分享模式**：Agent 使用临时 share target，领取 9 位远控码；不会写入账号设备列表。远控码每次会话仍要求目标端人工确认。
- **登录模式**：Agent 使用客户端共享的保护会话，注册当前账号下持久化的 `target` 设备（含永久 9 位固定 `device_code`），可用于设备列表、同账号直连和无人值守连接；持久化 `device_code` 也会同步写入 `managed-guest-code.json`。

托管模式的默认状态文件：

- `%APPDATA%\DeskPeer\managed-agent-identity.json`：托管 Agent 的设备身份。
- `%APPDATA%\DeskPeer\managed-guest-code.json`：当前临时远控码及永久固定 `device_code`。
- `%APPDATA%\DeskPeer\unattended.json`：无人值守状态与 `allow_external` 开关（客户端启动托管 Agent 与同步 Windows 服务配置时均会显式传递 `DESKPEER_UNATTENDED_PATH`）。
- `%APPDATA%\DeskPeer\managed-agent.log`：Agent 日志。

修改客户端或 Agent 的启动逻辑时，至少检查日志中是否出现 `share target ready` / `device ready` 和 `agent online`。

## 独立 Agent

无界面部署、服务或诊断场景可以直接运行 `deskpeer-agent.exe`。独立模式需要配置控制面地址和认证方式：

```sh
DESKPEER_URL=https://signal.syngnat.top:8443
DESKPEER_EMAIL=user@example.com
DESKPEER_PASSWORD=...
DESKPEER_DEVICE_NAME=Office-PC
deskpeer-agent.exe
```

账号密码也可以写入只允许当前用户读取的凭据文件：

```text
email=user@example.com
password=...
```

```sh
DESKPEER_CREDENTIALS_FILE=/path/to/credentials.txt deskpeer-agent.exe
```

### 配置 JSON

`deskpeer-agent.exe --config <path>` 读取 JSON 配置；环境变量优先于配置文件。

```json
{
  "url": "https://signal.syngnat.top:8443",
  "email": "agent@example.com",
  "credentials_file": "credentials.txt",
  "device_name": "Office-PC",
  "force_turn": false,
  "log_file": "agent.log"
}
```

示例文件：

- `deploy/agent/agent.json.example`
- `deploy/agent/credentials.example`

相对路径按配置文件所在目录解析。不要把凭据、数据库、私钥或 TURN secret 提交到仓库。

### 常用环境变量

| 变量 | 用途 |
| --- | --- |
| `DESKPEER_URL` | 控制面地址。 |
| `DESKPEER_EMAIL` / `DESKPEER_PASSWORD` | 账号认证。 |
| `DESKPEER_CREDENTIALS_FILE` | 包含 `email=` / `password=` 的凭据文件。 |
| `DESKPEER_DEVICE_NAME` | 目标设备显示名称。 |
| `DESKPEER_IDENTITY_PATH` | Agent 身份文件路径。 |
| `DESKPEER_GUEST_CODE_PATH` | 远控码状态文件路径。 |
| `DESKPEER_LOG_FILE` | Agent 日志文件路径。 |
| `DESKPEER_SHARE_ONLY=1` | 不登录，匿名分享模式。 |
| `DESKPEER_PARENT_PID` | 托管模式的父进程 PID；父进程消失后退出。 |
| `DESKPEER_DOWNLOAD_DIR` | 文件接收目录，默认 `Downloads/DeskPeer`。 |
| `DESKPEER_UNATTENDED_PATH` | 无人值守状态文件（含 PIN 哈希与 `allow_external`）；托管 Agent 与 Windows 服务配置文件（`unattended_path` 与 `env`）均由桌面端自动透传，确保读写同一文件。 |
| `DESKPEER_FORCE_TURN=1` | 只使用 TURN relay，供诊断使用。 |
| `DESKPEER_TURN_IP` | 在本地 DNS/Fake-IP 干扰时覆盖 TURN 的 IP。 |
| `DESKPEER_RELAY_ACCEPTANCE_MS` | 自然回落时允许 relay 候选被选中的最短等待，默认 `1000` 毫秒；设回 `2000` 可恢复 Pion 原默认。 |
| `DESKPEER_AUTO_APPROVE_ATTENDED=1` | 仅限 headless/CI 自动同意，生产设备不要设置。 |

### 无人值守 CLI 管理

可通过子命令配置或查看无人值守 PIN 与外部设备码访问开关（`allow_external` 默认为 `true`）：

```sh
echo "123456" | deskpeer-agent.exe unattended set
deskpeer-agent.exe unattended allow-external off   # 仅允许同账号设备使用无人值守 PIN
deskpeer-agent.exe unattended allow-external on    # 允许外部固定设备码 + PIN 连接
deskpeer-agent.exe unattended status               # 输出 enabled=... allow_external=... updated_at=...
deskpeer-agent.exe unattended disable
```

`SetPassword` 与 `Disable` 会保留已配置的 `allow_external` 偏好。

### 登录后自启（Windows）

```powershell
deskpeer-agent.exe autostart install --config "$env:APPDATA\DeskPeer\agent.json"
deskpeer-agent.exe autostart status
deskpeer-agent.exe autostart uninstall
```

自启写入 HKCU Run，只覆盖当前用户登录后的会话；不覆盖 Windows 预登录启动或 UAC 安全桌面。

## Windows 服务助手（试验性）

需要管理员权限。服务以 `LocalSystem` 运行，在活动控制台用户会话中启动隐藏 Agent；服务本身不承载媒体。

```powershell
deskpeer-service.exe check --agent "C:\DeskPeer\deskpeer-agent.exe" --config "$env:APPDATA\DeskPeer\agent.json"
deskpeer-service.exe install --agent "C:\DeskPeer\deskpeer-agent.exe" --config "$env:APPDATA\DeskPeer\agent.json"
deskpeer-service.exe status
deskpeer-service.exe uninstall
```

验收脚本：`deploy/agent/verify-service.ps1`。先以普通权限运行 `-CheckOnly`；管理员安装验收使用 `-Uninstall` 清理。

当前限制：

- 登录界面、锁屏和 UAC 安全桌面采集尚未实现。
- 服务重启会在当前用户会话重新拉起 Agent，但不会在未登录会话中提供交互桌面。
- Windows 服务日志默认位于 `%ProgramData%\DeskPeer\service.log`。

## 诊断清单

1. 检查 `managed-agent.log` 或配置的 `log_file`。
2. 确认 `DESKPEER_URL` 与控制端连接的是同一控制面。
3. 检查 Agent 是否拿到 `device ready` 和 `agent online`。
4. 需要 relay 时使用 `DESKPEER_FORCE_TURN=1`，但不要把诊断开关带到生产默认配置。
5. 收集日志前删除 token、密码、私钥、远控码和其他敏感信息。
