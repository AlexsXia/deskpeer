# DeskPeer repository rules

## Product

DeskPeer is a self-hosted, P2P-first remote desktop application. Read `docs/architecture.md` before changing protocol, security, deployment, or media behavior.

## Agent workflow

Before changing code, read in order:

1. [`LESSONS.md`](./LESSONS.md): error ledger ("错题本/记账本") of recurring engineering lessons;
2. [`docs/code-standards.md`](./docs/code-standards.md): merge/release acceptance standards;
3. [`docs/subsystems/README.md`](./docs/subsystems/README.md) and [`docs/architecture.md`](./docs/architecture.md): current subsystem boundaries and architecture.

- When fixing or discovering a recurring or error-prone pitfall, record it in [`LESSONS.md`](./LESSONS.md) with concrete evidence (commit / PR / CI run / issue) and date (`Seen`). Once seen on **3 distinct dates**, promote it to [`docs/code-standards.md`](./docs/code-standards.md) and add a guard test in `internal/repoguard/` or CI check when automatable.
- PRs must use [`.github/pull_request_template.md`](./.github/pull_request_template.md) with falsifiable test evidence (old code fail + new code pass). PRs opened at the owner's direct request must be created as **Ready (non-Draft)** with GitHub auto-merge enabled (`gh pr merge --auto --merge`) so they merge automatically once `CI Gate` is green; unattended/scheduled background loop PRs (`docs/agents/loops.md`) still open as Draft and never auto-merge or auto-release.
- Recurring loop templates are in [`docs/agents/loops.md`](./docs/agents/loops.md); branch protection setup is in [`docs/branch-protection.md`](./docs/branch-protection.md).

## UI work

The user requires every UI design and interaction-layout task to consult the `modern-web-guidance` skill before implementation, even though the desktop UI is rendered with MyGo native widgets rather than HTML.

Before changing a window, dialog, form, list, navigation, theme, accessibility behavior, or interaction state:

1. Read the skill instructions at `C:\Users\yangguofeng\.codex\skills\magpie-skills\.skills\modern-web-guidance\SKILL.md`.
2. Run the required focused `modern-web-guidance` search/retrieve commands for the UI capability being built.
3. Adapt the guidance to MyGo native UI without adding a WebView.
4. In the final response, include the required `### Modern Web Guidance` disclosure for retrieved guides that shaped the UI.

## Engineering

- Go module: `syngnat.top/deskpeer`.
- Keep secrets, private keys, Cloudflare tokens, TURN secrets, and database files out of the repository.
- Enable the repo Git hook once per clone: `git config core.hooksPath .githooks`.
- Run `go test ./...` and `go vet ./...` before completing Go changes, and run `bash tools/verify-local.sh` (or `bash tools/verify-local.sh --all` before release or cross-platform changes) before every commit and push — never treat GitHub Actions as the first compiler.
- When modifying a platform whose full local compiler is unavailable (for example `ios/` on a CommandLineTools-only Mac without Xcode), push to a PR branch and let `CI Gate` pass before merging to `main`.
- Never trigger `release.yml` until `CI Gate` is green on the target commit.
- Do not commit or push unless the user explicitly asks.
## Cloudflare

- Use the `cf-cli` and `cloudflare` skills for Cloudflare work; prefer `cf` over hand-written API calls.
- `turn` and `stun` records must stay DNS-only (grey cloud). Never enable the Cloudflare proxy for TURN/STUN. `signal` may enable Cloudflare Proxy (orange cloud or Cloudflare for SaaS optimized CNAME on `:8443` with `SSL/TLS: Full (strict)` and `WebSockets: On`) only after `DESKPEER_TRUST_CF_PROXY=1` is enabled on `deskpeer-server`.
- Keep Cloudflare tokens out of the repository and out of command output.