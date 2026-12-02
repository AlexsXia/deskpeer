# 分支保护规则

Agent 工作流依赖 `main-protection` 规则集：

- `main-protection`：要求 PR、可 merge commit、`CI Gate` 成功、禁止强推/删除。

## 先 dry-run

```bash
REPO=Syngnat/deskpeer bash tools/apply-branch-protection.sh
```

脚本会检查当前规则集 `main-protection`（若不存在则生成默认创建载荷），合并或附带 `required_status_checks`（`CI Gate`），不会修改 GitHub。

## 确认后应用

```bash
REPO=Syngnat/deskpeer bash tools/apply-branch-protection.sh --apply
```

应用后：

- `main` 必须走 PR，禁止强推与删除；
- PR 合并前必须有成功的 `CI Gate`。

## 注意事项

- 规则集带有管理员 bypass（role id 5）；确认你仍能在紧急情况下用管理员身份合并。
- 如果 `main-protection` 原本没有 `bypass_actors`，脚本会自动补上仓库管理员紧急 bypass（`RepositoryRole` id `5`），避免 CI 故障时把自己锁死。
- `require_code_owner_review` 默认关闭。若要启用，维护者自己开的 PR 需要另一个账号批准，否则会被 `.github/CODEOWNERS` 卡住。
- `strict_required_status_checks_policy` 默认关闭，避免每次 `main` 更新都强制 rebase；需要“必须基于最新 `main`”时再改成 `true`。
- 如果 `CI Gate` 改名，必须同步修改：
  1. `.github/workflows/ci.yml` 的 `gate` job `name`；
  2. `.github/workflows/release.yml` 的 `Verify CI Gate` 查询名；
  3. `tools/apply-branch-protection.sh` 的 `required_status_checks`；
  4. `internal/repoguard/workflow_contract_test.go` 与本文档。
