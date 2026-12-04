## 背景与问题

<!-- 关联 issue、用户场景、复现环境；不要只写“修复了一个 bug”。 -->

- 关联 Issue：
- 涉及端 / 平台 / 版本（Desktop / Agent / Server / Android / iOS、OS、编解码、是否经过 TURN）：
- 根因：

## 变更

<!-- 只写本 PR 的目标；无关重构请拆出去。 -->

- 变更点：
- 兄弟端 / 兄弟平台核对情况（Go / Android / iOS、Win / macOS / Linux）：

## 验证证据（必填）

> Agent 生成的 PR 也必须填写。没有“旧代码失败”证据的测试，不算回归测试。

- [ ] 旧代码失败，命令与关键输出：
  ```text

  ```
- [ ] 新代码通过，命令与关键输出：
  ```text

  ```
- [ ] Go 测试与静态检查（`go test ./...`、`go vet ./...`、涉及并发时 `go test -race`）：
- [ ] 仓库契约守卫（`go test ./internal/repoguard`）：
- [ ] Android 检查（涉及 Android 时：`./gradlew testDebugUnitTest lintDebug`）：
- [ ] iOS 检查（涉及 iOS 时：`cd ios/DeskPeerCore && swift test` / 无签名构建）：
- [ ] 真机 / 硬件采集 / NAT 与 TURN 实测（涉及时填写环境与结果）：

**未运行项（必须逐条列出，不能省略）**

- 未运行项：

## 风险与回滚

- 影响范围：
- 兼容性 / 协议变更（`omitempty` / 旧版服务端或客户端）：
- 回滚方式：

## 安全与红线确认

- [ ] 未提交密码、私钥、TURN secret、Cloudflare token、keystore、P12、本地数据库或未脱敏日志
- [ ] Cloudflare `signal` / `turn` / `stun` 记录保持 DNS-only（灰云）
- [ ] 未绕过 `internal/consent`、`internal/securemsg`、`internal/privacycurtain` 或更新签名校验
- [ ] 未擅自修改 `.github/`、`tools/build-ffmpeg-*`、`deploy/` 或发布脚本（如有，已由维护者单独 review）
- [ ] 如同步修改版本号，已同步 `mygo.json`、`android/app/build.gradle.kts`、`internal/server/server.go`、`ios/project.yml`、`CHANGELOG.md`

## UI 与多语言（涉及界面时）

<!-- 桌面 UI 需注明所依据的 LESSONS.md UI 条目（### UI Lessons，如 L-021 / L-022 / L-023）、截图或录屏，以及中英文资源同步情况。 -->
