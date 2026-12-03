# DeskPeer 变更验收标准

这份文件是“什么算完成”的硬标准，和 `AGENTS.md`（工作守则）分工不同：`AGENTS.md` 说明工作守则与约束，这里规定**什么时候可以合并/发布**。

## 1. 一个变更只做一个目标

- 一个 PR 只解决一个问题；顺手发现的 bug 单独开 issue/PR。
- 不混入无关重构、格式化、依赖升级或 UI 改版。
- 超大核心文件（`cmd/deskpeer/session_controller.go`、`cmd/deskpeer-agent/main.go`、`SessionEngine.kt`、`SessionView.swift`、`WebRTCSessionEngine.swift`、`SessionScreen.kt`、`devices_view.go`）不继续膨胀；新逻辑优先拆到独立文件（新建生产源文件推荐 ≤ 400 行、上限 800 行），旧文件只保留接线。

## 2. Bug 修复必须能证伪

每个 bug 修复至少要有：

1. **复现**：用报告者的系统、客户端（Desktop / Agent / Server / Android / iOS）、编解码与网络环境复现；
2. **旧代码失败**：把新测试放到 base commit 上，必须出现真实 `FAIL`（不是编译错、不是 skip）；
3. **新代码通过**：回到 head，同一测试通过；
4. **同类兄弟端/兄弟平台**：grep Windows / macOS / Linux 及 Go / Android / iOS 同类实现，确认没有只修单一端。

提交/PR 必须贴出：失败命令与关键输出、通过命令与关键输出。

## 3. 测试分层，不要求每步在本地跑齐全部真机

- **PR 快检**：受影响 Go 包单测、`go vet ./...`、`go test ./internal/repoguard`；涉及桌面 UI / Android / iOS 时分别跑 `go test ./cmd/deskpeer`、`./gradlew testDebugUnitTest lintDebug`、`swift test`。
- **合并门禁**：`CI Gate` 汇总的 `test`（Ubuntu / Windows / macOS）、`cross-build`、`android`（含 `lintDebug` 与 `assembleDebugAndroidTest`）、`ios`（`DeskPeerCore` `swift test` + 无签名 IPA 构建）。
- **发版门禁**：`Verify CI Gate` + 五处版本同步 + `Syngnat/deskpeer` 与 `Syngnat/deskpeer-updates` 全量资产与 `SHA256SUMS` 校验。
- 涉及并发、锁、WebSocket 推送、NAT 打洞、取消或媒体轨切换：受影响 Go 包至少跑 `go test -race`。

## 4. 平台、端与媒体链路不能互相替代

- Windows（DXGI/WGC、Windows Service、安装器）、macOS（ScreenCaptureKit、TCC 权限、DMG 签名）、Linux（X11/Wayland/Portal）互不替代。
- Android Compose Lint / 真机编解码与 iOS `DeskPeerCore` / Xcode 构建互不替代。
- 真实 STUN/TURN 穿透、硬件采集、黑屏隐私幕布不能只靠 mock 宣称“真机已验证”；无法真机验证时，PR 必须明确写“未运行/未验证”，不能写“已修复”。

## 5. 协议、UI 与多语言

- 修改 `internal/protocol/` 或 wire payload 时，必须同步检查并测试 Go、Android（`ProtocolModels.kt`）、iOS（`ProtocolModels.swift`），确保兼容 Go `omitempty` 缺省字段。
- 桌面端 UI 变更必须先按 `AGENTS.md` 执行 `modern-web-guidance` 检索并适配到 MyGo 原生控件（禁止引入 WebView），并在最终答复中附带 `### Modern Web Guidance` 披露。
- 用户可见文案同步更新桌面端 `cmd/deskpeer/i18n.go` 与 Android `values/strings.xml`、`values-zh/strings.xml`（及对应多语言资源）。

## 6. 安全、隐私与 Cloudflare 红线

- 不把私钥、密码、TURN secret、Cloudflare API Token、Android keystore、macOS P12、本地 SQLite 数据库提交进代码、测试、日志、PR 或 issue。
- Cloudflare `turn`、`stun` 记录必须保持 DNS-only（灰云），绝不开橙云代理；`signal` 仅在服务端启用 `DESKPEER_TRUST_CF_PROXY=1` 后允许接入橙云/Cloudflare for SaaS 优选；操作 Cloudflare 优先走 `cf` CLI。
- 不得绕过设备授权/同意流程（`internal/consent`）、安全签名（`internal/securemsg`）、隐私黑屏（`internal/privacycurtain`）和更新签名校验。

## 7. 提交与 PR 记录

- commit 格式：`emoji type(scope): 中文描述`（如 `🐛 fix(ios,input): ...`、`🔧 chore(ci): ...`）。
- commit body 写清：根因、用户可见变化、验证命令、未运行项；不把验证结果只留在聊天里。
- PR 使用 [`.github/pull_request_template.md`](../.github/pull_request_template.md)；没有“旧代码失败/新代码通过”证据的 PR 不进入 review。
- 维护者直接指示发起的 PR 默认创建为 **非草稿（Ready）** 并立即开启 GitHub 自动合并（`gh pr merge --auto --merge`），待 `CI Gate` 全绿后由 GitHub 自动合并入 `main`；无人值守/定时后台巡检（`docs/agents/loops.md`）生成的 PR 仍保持 Draft 且禁止自动合并，正式发版仍需等 `main` 的 `CI Gate` 绿灯。

## 8. 发布契约

- 正式发布统一由 `.github/workflows/release.yml` 从 `main` 触发。
- `mygo.json`、`android/app/build.gradle.kts`（`versionName` 与递增的 `versionCode`）、`internal/server/server.go`（`const Version`）、`ios/project.yml`（`MARKETING_VERSION` 与 `CURRENT_PROJECT_VERSION`）和 `CHANGELOG.md`（`## <version>`）五处必须同提交一致。
- `release.yml` 的 `Verify CI Gate` 未通过时不得创建 tag 或发布资产；历史提交重跑必须由维护者显式传入 `allow_missing_ci: true`。
- 不在本地单独执行 `android-release` / `ios-release` 替代统一发布，也不修改 `Syngnat/deskpeer` 与 `Syngnat/deskpeer-updates` 的统一 `v<version>` 标签契约。

## 9. 规则晋升

- 同一类问题在 [`LESSONS.md`](../LESSONS.md) 中出现 **3 个不同日期**，移入本文件。
- 能自动检测的规则，必须同时落成 `internal/repoguard/` guard test 或 CI 检查；只写文字不算完成。
- 规则或门禁改名/移动时，搜索 `.github/`、`tools/`、`internal/repoguard/`、`AGENTS.md`、`CLAUDE.md` 的全部引用。
