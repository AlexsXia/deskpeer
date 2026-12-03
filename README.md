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

- **Native UI everywhere (no WebView)**: Desktop uses **Go + [MyGo](https://github.com/egoist/mygo)**, Android uses **Jetpack Compose + WebRTC**, and iOS uses **SwiftUI + WebRTC + Metal**.
- **P2P-first connectivity**: Screen, audio, clipboard, file transfer, and input run directly peer-to-peer over WebRTC by default, falling back to self-hosted `coturn` TURN relay only when explicitly chosen or retried.
- **No-account or same-account control**: Share a computer temporarily via a 9-digit **Remote Code** with local approval, or sign in across devices for instant trusted connections, 6-digit unattended PINs, Wake-on-LAN, and live preference sync.

## Contents

- [Highlights](#highlights)
- [Platform support](#platform-support)
- [Download and quick start](#download-and-quick-start)
- [Core workflows](#core-workflows)
- [Architecture](#architecture)
- [Self-hosted control plane](#self-hosted-control-plane)
- [Development and verification](#development-and-verification)
- [FAQ](#faq)
- [Documentation](#documentation)
- [License](#license)

## Highlights

- **Cross-network NAT traversal**: Dual-port STUN NAT topology & stride probing (`internal/natprobe`), UPnP / NAT-PMP / PCP port mapping (`internal/natmap`), predictive multi-wave UDP hole punching (`internal/session/natpunch.go`), IPv6/NAT64 probing, and one silent P2P auto-retry before offering manual TURN relay.
- **Low-latency 60 FPS video (`AV1 → VP9 → VP8`)**: Hardware/software capture and real-time RTP streaming up to `2560×1440` with bundled minimal static FFmpeg (`SVT-AV1`, `dav1d`, `libvpx`), adaptive bitrate caps, and runtime codec switching.
- **Cross-platform Privacy Blackout Curtain**: Hide the controlled screen locally on **Windows** (capture-excluded overlay), **macOS** (CoreGraphics Gamma LUT), and **Linux X11** (XRandR CRTC Gamma LUT), with local emergency restore shortcuts (`Ctrl+Alt+P` on Windows/Linux, `Control+Option+P` on macOS) and automatic restore on disconnect or exit.
- **Windows Lock Screen, UAC & Trusted Auto-Unlock**: `DeskPeerService` runs in `LocalSystem` with console desktop switching (`winsta0\Winlogon` ↔ `winsta0\Default`), `SendSAS` (`Ctrl+Alt+Del`), and DPAPI-protected local sign-in credential storage for seamless same-account unlock.
- **Mobile controllers designed for real work**: Drag-anywhere edge-snapping floating dock, direct touch & virtual trackpad modes, pinch-zoom & pan, two-finger scroll, physical/system IME bridge, and 3-finger gestures on both Android and iOS.
- **Clipboard, files & signed updates**: Bidirectional text/PNG clipboard, Windows file clipboard (up to 32 files / 2 GiB), explicit file transfer, and Ed25519-signed in-app updates with localized bilingual release notes.

## Platform support

| Platform | Role | Architectures & Artifacts | Notes |
|---|---|---|---|
| **Windows 10/11** | Controller & Target | `amd64`, `arm64` (`.exe` installer) | Includes managed Agent, Windows Service (`LocalSystem`), and minimal LGPL FFmpeg runtime |
| **macOS 13+** | Controller & Target | `arm64`, `amd64` (`.dmg`) | Fixed self-signed certificate (not notarized); bundled static minimal FFmpeg |
| **Linux (X11)** | Controller & Target | `amd64` (`.deb`, `.rpm`) | X11 screen capture (`x11grab`) & XRandR privacy curtain; Wayland support see [Platforms](docs/platforms.md) |
| **Android 8.0+** | Controller | `arm64-v8a`, `universal` (`.apk`) | Hardware-accelerated `TextureViewRenderer` (`EglRenderer`), self-signed APK |
| **iOS 16.0+** | Controller | `arm64` (unsigned `.ipa`) | SwiftUI + Metal renderer; install via AltStore, SideStore, or TrollStore |
| **Server** | Self-hosted Control Plane | Linux / macOS / Windows (`amd64`, `arm64` `.zip`) | Accounts, device directory, WebSocket signaling, QR login, and ephemeral TURN credentials |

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

```text
   Android (Compose)        iOS (SwiftUI + Metal)        Desktop (Go + MyGo)
          \                          |                          /
           \_______ WebSocket Signaling + WebRTC DTLS/SRTP ____/
                                     │
                                     ▼
     deskpeer-server: accounts, device directory, QR auth, signaling, ephemeral TURN creds
                                     │
                                     ▼
               deskpeer-agent (+ Windows DeskPeerService for Session 0 / UAC)
                   ├── Signed in: persistent trusted target + WOL + unattended PIN
                   └── Signed out: anonymous temporary target (Remote Code)

   Media: AV1 / VP9 / VP8 RTP + DataChannels (control, ordered input, unordered pointer, files)
   Path:  Direct P2P first (STUN + UPnP/PCP + predictive UDP punch); manual coturn TURN relay fallback
```

Read [Architecture](docs/architecture.md) before changing protocol, security, media, or deployment behavior.

## Self-hosted control plane

Run a development control plane locally with:

```sh
go run ./cmd/deskpeer-server serve
```

For production Linux + `coturn` + TLS + `systemd` setup, see the [ONIE deployment guide](deploy/onie/README.md) and [Agent operation guide](docs/agent.md).

- Keep Cloudflare `signal`, `turn`, and `stun` DNS records **DNS-only (grey cloud)** — never proxy TURN/STUN through Cloudflare.
- Keep private keys, databases, TURN secrets, keystore files, and Cloudflare tokens out of the repository and logs.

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
- [Agent operation and deployment](docs/agent.md)
- [ONIE server & TURN deployment](deploy/onie/README.md)
- [Release and in-app updates](docs/release.md)
- [Repository standards](docs/code-standards.md) · [Engineering rules](AGENTS.md) · [Lessons ledger](LESSONS.md) · [Branch protection](docs/branch-protection.md)
- [Third-party components and licenses](THIRD_PARTY_NOTICES.md)

## License

Licensed under the [MIT License](LICENSE), Copyright (c) 2026 Syngnat. Third-party dependencies remain subject to their respective licenses listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
