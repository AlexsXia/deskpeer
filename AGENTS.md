# DeskPeer repository rules

## Product

DeskPeer is a self-hosted, P2P-first remote desktop application. Read `docs/architecture.md` before changing protocol, security, deployment, or media behavior.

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
- Run `go test ./...` and `go vet ./...` before completing Go changes.
- Do not commit or push unless the user explicitly asks.
## Cloudflare

- Use the `cf-cli` and `cloudflare` skills for Cloudflare work; prefer `cf` over hand-written API calls.
- `signal`, `turn`, and `stun` records must stay DNS-only (grey cloud). Never enable the Cloudflare proxy for TURN/STUN.
- Keep Cloudflare tokens out of the repository and out of command output.