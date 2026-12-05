<div align="center">
  <img src="resources/icon.png" alt="DeskPeer logo" width="88" />
  <h1>DeskPeer</h1>
  <p><strong>Self-hosted, P2P-first remote desktop across Desktop, Android, and iOS — zero WebView.</strong></p>
  <p>
    <a href="https://github.com/Syngnat/deskpeer/releases/latest">
      <img src="https://img.shields.io/github/v/release/Syngnat/deskpeer?style=flat-square&label=release&color=D97736" alt="Latest Release" />
    </a>
    <a href="https://github.com/Syngnat/deskpeer/actions/workflows/ci.yml">
      <img src="https://img.shields.io/github/actions/workflow/status/Syngnat/deskpeer/ci.yml?branch=main&style=flat-square&label=CI" alt="CI Status" />
    </a>
    <a href="LICENSE">
      <img src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square" alt="MIT License" />
    </a>
  </p>
  <p><strong>English</strong> | <a href="README.zh-CN.md">简体中文</a></p>
</div>

---

DeskPeer is a self-hosted, P2P-first remote desktop suite built for low latency, clear trust boundaries, and full control over your own signaling and relay infrastructure.

- **Native N4 UI everywhere (no WebView)**: Desktop uses **Go + [MyGo](https://github.com/egoist/mygo)**, Android uses **Jetpack Compose + WebRTC**, and iOS uses **SwiftUI + WebRTC + Metal**, sharing unified `ui-spec` Ceramic design tokens with legacy UI fallback.
- **P2P-first + smart multi-TURN relay**: Screen, audio, clipboard, file transfer, and input run directly peer-to-peer over WebRTC by default (IPv6-first), falling back to self-hosted multi-node `coturn` relays (auto lowest-RTT selection or manual pinning, preferring single-leg relay to halve server load) only when chosen or retried.
- **Temporary code, permanent device code, or account sign-in**: Share a computer temporarily via a rotating 9-digit **Remote Code** with local approval, connect cross-account via a target's permanent 9-digit **Device Code** + 6-digit unattended PIN, or sign in across devices for instant trusted connections, Wake-on-LAN, and live preference sync.

## Contents

- [Highlights](#highlights)
- [Platform support](#platform-support)
- [Download and quick start](#download-and-quick-start)
- [Core workflows](#core-workflows)
- [Architecture](#architecture)
- [Self-hosted control plane & STUN / TURN](#self-hosted-control-plane--stun--turn)
- [Development and verification](#development-and-verification)
- [FAQ](#faq)
- [Documentation](#documentation)
- [License](#license)

## Highlights

- **IPv6-first P2P & Multi-WAN NAT traversal**: Dual-port STUN NAT topology & stride probing (`internal/natprobe`), UPnP / NAT-PMP / PCP port mapping (`internal/natmap`), global unicast IPv6 prioritization with SPI pinhole probing, multi-WAN symmetric-NAT birthday hole punching (`internal/session/natpunch.go`), and automatic retry before offering TURN relay.
- **Stable 2K 30–120 FPS video (`AV1 → VP9 → VP8`)**: Real-time RTP streaming up to `2560×1440` and 30/60/90/120 FPS (clamped to the target monitor's real refresh rate, with iOS ProMotion 120 FPS unlocked), bundled minimal static FFmpeg (`SVT-AV1`, `dav1d`, `libvpx`), target-bitrate RTP packet pacing, post-restart settle window, automatic performance-based software encoder speed selection with manual override, and live in-session bitrate, codec, and Sharp Text 4:4:4 controls.
- **Multi-TURN node probing & dynamic relay bandwidth scaling (`1 Mbps–1 Gbps`)**: Advertise heterogeneous `coturn` nodes via `DESKPEER_TURN_LABELS` and `DESKPEER_TURN_MAX_KBPS`; clients concurrently probe RTTs (auto lowest-latency or manual pin) and prefer single-leg relay; Agent bitrate/FPS/4:4:4/pacing and UI bitrate sliders scale dynamically per node (protecting 3M/4M relays without clobbering P2P preferences while unlocking full 100 Mbps / 120 FPS on 200M/1G relays).
- **Cross-OS shortcuts & system actions**: Bidirectional automatic `Cmd↔Ctrl` swapping across Windows/Linux ↔ macOS (with a zero-CGO Windows `WH_KEYBOARD_LL` Win-key hook and in-session toggle), target-OS-aware shortcut strips & modifier chips on Android and iOS, and one-click **Show All Windows** / **Show Desktop** actions across all clients.
- **Pure-CLI Linux Headless Terminal + File Mode**: On Linux servers without X11 or Wayland, standalone `deskpeer-agent` packages (`linux/amd64` & `linux/arm64`) automatically switch into video-free interactive PTY shell + file-transfer mode over the WebRTC `terminal` DataChannel across Desktop, Android, and iOS — or launch a virtual X11 desktop on demand with the bundled `deskpeer-xvfb.sh`.
- **Privacy blackout curtain & Windows lock-screen / UAC control**: Hide the controlled screen locally on Windows (capture-excluded overlay), macOS (CoreGraphics Gamma LUT), and Linux X11 (XRandR Gamma LUT) with emergency restore hotkeys (`Ctrl+Alt+P` / `Control+Option+P`); `DeskPeerService` (`LocalSystem`) tracks desktop switches (`winsta0\Winlogon` ↔ `winsta0\Default`), injects `SendSAS` (`Ctrl+Alt+Del`), and supports DPAPI-protected same-account auto-unlock.
- **Mobile ergonomics & resumable signed updates**: Drag-anywhere floating dock, direct touch & virtual trackpad, pinch-zoom/pan, two-finger scroll, system IME bridge, 3-finger gestures, and background keep-alive/auto-reconnect on Android & iOS; bidirectional clipboard/file transfer and resumable Ed25519-signed updates with localized release notes.

## Platform support

| Platform | Role | Architectures & Artifacts | Notes |
|---|---|---|---|
| **Windows 10/11** | Controller & Target | `amd64`, `arm64` (`.exe` installer) | Includes managed Agent, Windows Service (`LocalSystem`), and minimal LGPL FFmpeg runtime |
| **macOS 13+** | Controller & Target | `arm64`, `amd64` (`.dmg`) | Fixed self-signed certificate (not notarized); bundled static minimal FFmpeg |
| **Linux (X11 / Wayland / Headless CLI)** | Controller & Target | Desktop bundles `amd64` (`.deb`, `.rpm`); standalone Agent `amd64`, `arm64` (`deskpeer-agent-*.tar.gz`) | X11 (`xcbgrab`/XRandR) & Wayland (Portal/PipeWire); headless servers run standalone `deskpeer-agent` in automatic CLI terminal + file mode (or virtual X11 via `deskpeer-xvfb.sh`), see [Agent Guide](docs/agent.en.md) |
| **Android 8.0+** | Controller | `arm64-v8a`, `universal` (`.apk`) | Hardware-accelerated `TextureViewRenderer` (`EglRenderer`), self-signed APK |
| **iOS 16.0+** | Controller | `arm64` (unsigned `.ipa`) | SwiftUI + Metal renderer; install via AltStore, SideStore, or TrollStore |
| **Server** | Self-hosted Control Plane | Linux / macOS / Windows (`amd64`, `arm64` `.zip`) & multi-arch Docker (`ghcr.io/syngnat/deskpeer-server`) | Accounts, device directory, WebSocket signaling, QR login, and ephemeral TURN credentials; includes `docker-compose.yml` (`deskpeer-server` + `coturn`) |

## Download and quick start

Download the latest unified release from [GitHub Releases](https://github.com/Syngnat/deskpeer/releases/latest) and verify asset hashes against [SHA256SUMS](https://github.com/Syngnat/deskpeer/releases/latest/download/SHA256SUMS). In-app delta/update archives and Ed25519-signed manifests are hosted in [Syngnat/deskpeer-updates](https://github.com/Syngnat/deskpeer-updates/releases).

### First-run notes by platform

- **Windows**: Installs per user to `%LOCALAPPDATA%\Programs\DeskPeer` without requiring admin rights (optional `DeskPeerService` enables lock-screen/UAC control). Because installers do not yet carry a Windows Authenticode certificate, SmartScreen may warn about an unknown publisher — choose **More info** → **Run anyway**. In-app updates are separately verified with Ed25519.
- **macOS**: Drag `DeskPeer.app` from the `.dmg` into **Applications**. On first launch, if Gatekeeper blocks the self-signed app, open **System Settings → Privacy & Security → Open Anyway**, then grant **Screen Recording** and **Accessibility** (and **Microphone** if sharing audio) to `DeskPeer` / `DeskPeer Agent`.
- **Linux**: Install the `.deb` or `.rpm` package and run on an X11 session for screen sharing and privacy blackout support.
- **Android**: Allow installing unknown apps when prompted (`arm64-v8a` is recommended for modern phones; `universal` targets emulators and 32-bit/x86 devices).
- **iOS**: The release publishes an unsigned `.ipa` for sideloading or self-signing with AltStore, SideStore, or TrollStore.

## Core workflows

### 1. Temporary support without an account (Remote Code)

1. Open DeskPeer on the target computer and go to **This device**.
2. Copy the 9-digit **Remote Code** (refreshes ~every 8 minutes, expires after 10 minutes) and share it with the controller.
3. On the controller (Desktop, Android, or iOS), open **Remote code**, enter the code, and connect.
4. The target user must explicitly accept the local approval popup before screen and input are shared, and can disconnect anytime from the persistent controlled banner.

### 2. Multi-device access (Account, Unattended PIN & Wake-on-LAN)

- Sign in with the same account on your devices so targets appear in **My devices** with live online presence.
- Same-account connections establish server-verified `trusted` sessions without local confirmation popups.
- Configure a **6-digit numeric unattended PIN** on a target when explicit PIN verification is preferred, or enable **Wake-on-LAN** to wake powered-down hosts on your LAN.
- On Windows targets with `DeskPeerService`, you can also configure DPAPI-protected local sign-in credentials for automatic trusted unlock from lock screen / UAC prompts.

### 3. Clipboard, file transfer & in-app updates

- **Clipboard**: Bidirectional text and PNG image sync on desktop; Windows also supports copying regular files directly across Explorer (up to 32 files / 2 GiB total, saved under `Downloads\DeskPeer`).
- **File transfer**: Use **Send file…** from either side's session toolbar/banner (controlled by granular session permissions).
- **Signed updates**: Desktop and Android check signed manifests automatically after startup and manually from **Settings**. Release notes automatically follow your client language (`English` / `简体中文`).

## Architecture

<p align="center">
  <img src="docs/assets/architecture-en.png" alt="DeskPeer System Architecture" width="100%" />
</p>

Read [Architecture](docs/architecture.md) before changing protocol, security, media, or deployment behavior.

## Self-hosted control plane & STUN / TURN

Clients only need a single **Signal server URL** (e.g. `https://signal.example.com` or an IP-only `https://203.0.113.10`). STUN/TURN URLs, display labels, 12-hour ephemeral credentials, and per-node bandwidth caps are served automatically by `deskpeer-server` via `/api/v1/ice`.

> As of `v0.0.55`, mixing the official Signal server with separate user-owned STUN/TURN servers is not yet supported — to use your own TURN relays, deploy the lightweight `deskpeer-server` (~20 MB RAM single binary) alongside `coturn`.

Run a development control plane locally with:

```sh
DESKPEER_DEV=1 go run ./cmd/deskpeer-server serve
```

Production deployment supports **Docker Compose** ([deploy/docker/README.md](deploy/docker/README.md), using official multi-arch `ghcr.io/syngnat/deskpeer-server` + `coturn`) or native `systemd`; for complete setup (`server.env`, `coturn`, Nginx, multi-TURN pools, and dynamic `1 Mbps–1 Gbps` caps), read the **[Self-Hosting Guide (Signal / STUN / TURN)](docs/self-hosting.en.md)**, plus the [ONIE automated deployment reference](deploy/onie/README.md) and [Agent operation guide](docs/agent.en.md).

### DNS & networking notes

- **General DNS rule (all providers)**: `stun` and `turn` must resolve directly to the server's public IP via standard `A`/`AAAA` records — **never route STUN/TURN through an HTTP CDN, WAF, or L7 proxy**. `signal` (HTTPS + WebSocket) can resolve directly or sit behind a WebSocket-capable reverse proxy/CDN with client IP forwarding.
- **Standard direct DNS (Alibaba Cloud DNS, Tencent Cloud DNSPod, Route 53, etc.)**: Direct resolution is the default — create plain `A` records for `signal`, `stun`, and `turn` (do not bind a CDN to `stun`/`turn`). If `signal` sits behind Nginx/SLB/CLB, enable WebSocket upgrades and configure `DESKPEER_TRUSTED_PROXIES`.
- **Cloudflare DNS**: Keep `turn` and `stun` **DNS-only (grey cloud)**; `signal` can stay grey-cloud direct, or enable orange-cloud proxy / Cloudflare for SaaS after setting `DESKPEER_TRUST_CF_PROXY=1` on `deskpeer-server` with **SSL/TLS: Full (strict)** and **WebSockets: On**.
- **Public IP only (no domain)**: **Fully supported across Windows, macOS, Linux, Android, and iOS.** Because production clients require publicly trusted HTTPS, issue a free **Let's Encrypt IP certificate** (`certbot >= 5.x` with `--preferred-profile shortlived --ip-address <PUBLIC_IP>`) behind Nginx for `https://<PUBLIC_IP>` and put the raw IP directly in `DESKPEER_STUN_URLS` / `DESKPEER_TURN_URLS`. See the [IP-only deployment walkthrough](docs/self-hosting.en.md#4-scenario-2-public-ip-only--no-domain-required).
- **Security & firewall**: Keep private keys, SQLite databases, `DESKPEER_TURN_SECRET`, keystore files, and cloud tokens out of Git and logs; open `3478/udp,tcp` and the configured `coturn` relay UDP range (e.g. `49000-49500/udp`) on every TURN host.

## Development and verification

### Toolchain requirements

- **Go**: `1.27.3` (desktop UI requires CGO; MinGW/UCRT64 on Windows, CommandLineTools/Xcode on macOS)
- **Android**: JDK 21, Android SDK Platform `36`, Build Tools `36.0.0` (under `android/`)
- **iOS**: Swift 5.9+ / Xcode 16+ (under `ios/`)
- **Minimal FFmpeg**: Bundled for Windows under `third_party/ffmpeg/`; reproducible scripts for macOS/Linux/Windows live in `tools/build-ffmpeg-minimal*`

### Local commands

```sh
# Enable repo pre-push hook once per clone
git config core.hooksPath .githooks

# Auto-detect changed scopes (repoguard, go [+ remote Linux Docker], android, ios)
bash tools/verify-local.sh

# Run full cross-platform local verification before releases
bash tools/verify-local.sh --all

# Individual desktop dev / build commands
go tool mygo dev
go tool mygo build -skip-installer
```

To point a development client at your own control plane:

```sh
DESKPEER_URL=https://signal.example.com:8443 go tool mygo dev
```

For customizing defaults in a fork (server URLs, `mygo.json` update repo, and `go tool mygo keygen` release signing key), see [Release and in-app updates](docs/release.md).

### Repository layout

```text
cmd/
  deskpeer/             Desktop UI, device workbench, update drawer, managed Agent lifecycle
  deskpeer-agent/       Target Agent: capture, encoding, input injection, audio, privacy curtain
  deskpeer-server/      Self-hosted control plane & stateless alternate-port STUN responder
  deskpeer-service/     Windows LocalSystem service for lock-screen & UAC desktop switching
  deskpeer-probe/       Headless media acceptance probe
  deskpeer-buildprep/   Cross-platform packaging prep
  deskpeer-devprep/     Dev-mode Agent & FFmpeg prep
  deskpeer-mediaprep/   Minimal LGPL FFmpeg runtime prep
android/                Android controller (Jetpack Compose + WebRTC)
ios/                    iOS controller & DeskPeerCore Swift package (SwiftUI + WebRTC + Metal)
internal/               Protocol, NAT probe/punch/map, WebRTC session, capture, input, privacy, repoguard
deploy/                 Systemd, ONIE, and coturn deployment configs
docs/                   Architecture, platform guides, subsystems, standards, branch protection
resources/              Icons, Windows manifests, localized resources
third_party/            Bundled minimal FFmpeg archive, notices, and build provenance
tools/                  FFmpeg build scripts, verify-local.sh, branch protection script
```

## FAQ

**Can DeskPeer control Windows UAC prompts and the lock screen?**
Yes, when `DeskPeerService` is installed/active on Windows (`LocalSystem`), it tracks desktop switches (`winsta0\Winlogon` ↔ `winsta0\Default`), injects `SendSAS`, and supports optional DPAPI-stored same-account auto-unlock.

**Why does P2P fail on some mobile or strict corporate networks?**
Symmetric NATs with random port allocation or UDP-blocking firewalls can prevent direct hole punching even after STUN stride prediction and one silent retry. Use the **Retry with TURN relay** action to route traffic through your `coturn` relay.

**Why do Windows/macOS/Android show unverified publisher or unknown app prompts?**
Release binaries currently use project self-signed certificates (macOS `.dmg`, Android `.apk`) or unsigned installers (Windows `.exe`, iOS `.ipa`), while in-app updates are separately verified end-to-end with Ed25519 keys.

**Which document covers current test/acceptance status per platform?**
See [Current implementation and acceptance](docs/implementation-status.md).

## Documentation

- [Architecture](docs/architecture.md)
- [Subsystems index](docs/subsystems/README.md)
- [Current implementation and acceptance](docs/implementation-status.md)
- [Android controller](docs/android.md)
- [macOS and Linux platforms](docs/platforms.md)
- [Agent operation and deployment](docs/agent.en.md)
- [Self-hosting guide (Signal / STUN / TURN / IP-only)](docs/self-hosting.en.md) · [Docker Compose stack](deploy/docker/README.md)
- [ONIE server & TURN reference](deploy/onie/README.md)
- [Release and in-app updates](docs/release.md)
- [Repository standards](docs/code-standards.md) · [Engineering rules](AGENTS.md) · [Lessons ledger](LESSONS.md) · [Branch protection](docs/branch-protection.md)
- [Third-party components and licenses](THIRD_PARTY_NOTICES.md)

## License

Licensed under the [MIT License](LICENSE), Copyright (c) 2026 Syngnat. Third-party dependencies remain subject to their respective licenses listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
