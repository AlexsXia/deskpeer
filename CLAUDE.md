# DeskPeer — Claude Code

仓库工作守则正文见根目录 [`AGENTS.md`](./AGENTS.md)。动手改代码前先读完，并在整个任务中遵守。

配套：[`AGENTS.md`](./AGENTS.md)（通用 Agent / Codex / Cursor）、[`LESSONS.md`](./LESSONS.md)（错题本 / 记账本）、[`docs/code-standards.md`](./docs/code-standards.md)（验收标准）。

必读顺序：

1. [`LESSONS.md`](./LESSONS.md)：已经发生过、以后还可能再犯的工程教训；
2. [`docs/code-standards.md`](./docs/code-standards.md)：什么算完成、什么能合并/发布；
3. [`docs/subsystems/README.md`](./docs/subsystems/README.md) 与 [`docs/architecture.md`](./docs/architecture.md)：当前子系统边界与总架构；
4. [`AGENTS.md`](./AGENTS.md)：仓库硬约束。

硬性底线：

1. 桌面端 UI 改版或新增界面前，必须先读 [`LESSONS.md`](./LESSONS.md) 中全部 UI 条目（`L-027` 架构门禁、`L-028` 布局稳定与动效、`L-029` 视觉质感与可读性）并适配到 MyGo 原生控件（不引入 WebView），发现新坑先记入错题本再修，并在答复末尾披露 `### UI Lessons`；同时遵守 [`ui-spec/README.md`](./ui-spec/README.md) 令牌真源、新旧前端四层物理隔离与 [`internal/repoguard/ui_architecture_test.go`](./internal/repoguard/ui_architecture_test.go) AST 门禁（禁手改生成文件、禁页面裸写色值/SVG/阴影/渐变/动效与跨 feature 互引、手写 UI ≤ 400 行且单函数 ≤ 150 行）。
2. 修改 `internal/protocol/` 或 wire payload 时同步检查 Go、Android（`ProtocolModels.kt`）、iOS（`ProtocolModels.swift`），防御 Go `omitempty` 缺省字段与 CRLF 差异。
3. 保持密钥、私钥、Cloudflare token、TURN secret、keystore、P12 与数据库文件在仓库外；`signal`、`turn`、`stun` 保持 DNS-only（灰云）。
4. 完成 Go 改动前必须跑 `go test ./...`（含 `internal/repoguard`）与 `go vet ./...`；未得到用户明确要求时不 commit、不 push。
