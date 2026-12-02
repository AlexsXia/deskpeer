# DeskPeer

**English** | [简体中文](README.zh-CN.md)

DeskPeer is a self-hosted, P2P-first remote desktop application. It consists of a native Windows client, a native Android controller, a bundled managed Agent, and a self-hostable control plane. Screen data prefers a direct peer-to-peer connection and only falls back to a TURN relay when direct connectivity fails. The desktop UI uses Go + [MyGo](https://github.com/egoist/mygo), while the Android controller uses Jetpack Compose + WebRTC. Neither uses a WebView.

> DeskPeer supports Windows x64/ARM64 and provides an Android 8.0+ controller. The release workflow also builds macOS 13+ arm64/amd64 packages with a fixed self-signed certificate; macOS and Linux still need the listed physical-device acceptance. Linux has no packaged client yet.

## Contents

- [For users](#for-users)
  - [Download and install](#download-and-install)
  - [Android controller](#android-controller)
  - [No account: remote code](#no-account-remote-code)
  - [Using an account: device list and unattended access](#using-an-account-device-list-and-unattended-access)
  - [Remote clipboard and files](#remote-clipboard-and-files)
  - [Updates](#updates)
  - [FAQ](#faq)
- [Self-hosted control plane](#self-hosted-control-plane)
- [Development and contributing](#development-and-contributing)
- [Project status](#project-status)
- [Documentation](#documentation)
- [License](#license)

## For users

### Download and install

The latest release is [DeskPeer 0.0.22](https://github.com/Syngnat/deskpeer/releases/tag/v0.0.22). Windows, macOS, Android, and the optional self-hosted Server package use the same release tags instead of separate platform-specific tags. Choose the Windows installer for your architecture:

- [DeskPeer 0.0.22 Windows x64 installer (12.8 MiB)](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-setup-0.0.22-amd64.exe)
- [DeskPeer 0.0.22 Windows ARM64 installer (11.2 MiB)](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-setup-0.0.22-arm64.exe)

macOS 13+ packages use a fixed self-signed certificate and are not notarized:

- [DeskPeer 0.0.22 macOS Apple silicon (14.2 MiB)](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-0.0.22-macos-arm64.zip)
- [DeskPeer 0.0.22 macOS Intel (16.1 MiB)](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-0.0.22-macos-amd64.zip)

If Gatekeeper blocks the first macOS launch, use System Settings > Privacy & Security > Open Anyway, then allow DeskPeer (or DeskPeer Agent if macOS lists it) under Screen Recording and Accessibility.

All published assets and checksums are listed in [SHA256SUMS](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/SHA256SUMS).

Auto-update archives and their signed manifests are published in [Syngnat/deskpeer-updates](https://github.com/Syngnat/deskpeer-updates/releases). The main release keeps installers plus four small migration manifests for clients upgrading from older versions; the large `.tar.gz` update archives are intentionally not listed there.

The installer installs per user into `%LOCALAPPDATA%\Programs\DeskPeer` and does not require administrator privileges. If another location is selected during a new installation, the files are placed under a `DeskPeer` subdirectory of that location. Existing installations keep their current directory so they can be upgraded in place. The installation directory contains `Uninstall.exe`, and the Start menu also provides an “Uninstall DeskPeer” shortcut. The managed Agent and a pinned, SHA-256-verified FFmpeg LGPL-2.1-or-later runtime are included in the installer; they do not need to be downloaded, installed, or started separately.

The installer is not currently signed with Windows Authenticode. After downloading it through a browser, SmartScreen may report an “Unknown publisher” warning. Select `More info` → `Run anyway`. In-app updates use a separate Ed25519 signature; this is not the same thing as Windows Authenticode.

### Android controller

The Android client is a controller only: it controls a computer running the DeskPeer Agent and does not support being controlled. The current version requires Android 8.0 or newer.

Android 0.0.22 has been released under the same `v0.0.22` release as the desktop packages:

- [Android arm64-v8a APK (recommended, 27.5 MiB)](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-android-0.0.22-arm64-v8a.apk)
- [Android universal APK (emulators and older devices, 61.7 MiB)](https://github.com/Syngnat/deskpeer/releases/download/v0.0.22/deskpeer-android-0.0.22-universal.apk)

The arm64 build omits x86, x86_64, and 32-bit ARM WebRTC libraries. The in-app updater selects it automatically on arm64 phones and falls back to the universal APK when needed. The UI language follows the Android system language: English systems show English, and Simplified Chinese systems show Chinese. The Settings page checks the unified DeskPeer release feed and downloads future versions.

The APK uses the project's self-signed certificate, so Android will ask you to allow installation from unknown apps. After installation, sign in with an existing account. The phone can see the online status of computers under the same account, and devices on the same account can start a remote session directly without confirmation on the computer. Guest remote codes still require local confirmation on the computer, and the 6-digit unattended PIN remains available.

Remote sessions default to landscape and support both direct touch and trackpad modes, left/right clicks, scrolling, the soft keyboard, key combinations, multiple monitors, and 720p/1080p/native quality. v1 does not yet support the phone as a target, clipboard, file transfer, or audio. See [Android controller](docs/android.md) for detailed installation, usage, and development instructions.

### No account: remote code

This is the simplest way to start a temporary remote session. Neither the sharing computer nor the controller needs a DeskPeer account.

1. Install and open DeskPeer on the computer to be controlled, then open “This device”.
2. In the “Share this device” card, copy the 9-digit remote code and send it to the controller.
3. On the controller, open “Remote code”, enter the code, and start the connection.
4. The controlled computer shows a local confirmation prompt. The screen and input are shared only after the owner approves. During the session, the controlled computer keeps showing a controlled-session banner and a system notification, and the owner can disconnect locally at any time.

The remote code refreshes approximately every 8 minutes, and the previous code expires after 10 minutes. The controlled computer must keep DeskPeer running; closing the client ends remote access. Every new session still requires confirmation on the target, and a remote code cannot bypass the unattended PIN.

Treat a remote code as a temporary access credential. Do not post it in public chats or public repositories.

### Using an account: device list and unattended access

If you frequently control multiple computers, sign in to the same DeskPeer account on each device. After sign-in, the local computer registers as a `target` under the account, and other clients signed in to the same account can see it in the device list.

- Same-account devices connect directly with a server-validated `trusted` session; the target does not ask for confirmation.
- Guest remote codes still show a local confirmation prompt on the target computer.
- Unattended connection: first enable a 6-digit numeric unattended PIN in the target computer's Settings, then choose unattended mode on the controller. An incorrect PIN or a disabled PIN is rejected.
- After upgrading from an older version, if an unattended password was configured previously, set a new 6-digit PIN on the target computer.
- The signed-in session is stored in the local secure store, and the client tries to restore it after restart. Account passwords are not stored.
- Signing out stops the account-managed Agent and switches back to anonymous sharing mode.

### Remote clipboard and files

- Text and PNG images support bidirectional clipboard sync: copy on either side, then paste with `Ctrl+V` on the other side.
- Windows supports file clipboard: copy up to 32 regular files in Explorer (2 GiB total), and the other side saves them to `Downloads\DeskPeer` first. They can then be pasted directly in Explorer or an app that supports file paste with `Ctrl+V`. Directories are not yet supported.
- “Send file…” in the session toolbar sends a file from the controller to the target. The controlled-session banner on the target also provides “Send file…” for reverse transfers.
- File clipboard requires both “File clipboard” and “File transfer” permissions. Text/image clipboard has a separate permission, and explicit file sends require “File transfer”.

### Updates

The app checks for updates approximately 10 seconds after startup and then once per day. You can also check manually from Settings; the signed-out home screen also provides an update entry point.

- Update packages are downloaded from GitHub Releases, and the app restarts automatically after installation.
- Update archives and manifests are signed with Ed25519; the app will not install an update whose signature does not match.
- If an update fails, download the latest installer manually from [Releases](https://github.com/Syngnat/deskpeer/releases) and install it over the existing version.
- Account sign-in state and window positions are preserved where possible when upgrading. If something looks wrong after an upgrade, sign out and sign in again first.

### FAQ

**“Share this device” stays on “Preparing”**

Confirm that you are using `0.0.22` or a newer development build, and check `%APPDATA%\DeskPeer\managed-agent.log`. If you are still on an older version, upgrade first. If the log contains `agent exited`, include the log and version information when reporting the problem in [Issues](https://github.com/Syngnat/deskpeer/issues).

**The remote code is invalid**

A remote code is valid for 10 minutes by default. Keep DeskPeer open on the target computer and copy the current code again. Do not keep using an expired code.

**The other device is not visible**

Confirm that both sides use the same control plane, are signed in to the same account, and that the target computer is online. DeskPeer tries a TURN relay when P2P fails, but network policies may still block the connection.

**Input or screen permission is missing**

If Windows shows a firewall or security prompt on first run, allow DeskPeer to access the local network. The lock screen, UAC secure desktop, and sign-in screen are still outside the supported scope.

**Can I use macOS / Linux directly?**

The release workflow builds signed but not notarized macOS arm64/amd64 packages. If Gatekeeper blocks the first launch, use System Settings > Privacy & Security > Open Anyway, then grant DeskPeer (or DeskPeer Agent if macOS lists it) Screen Recording and Accessibility. Linux still requires building from source with the [platform documentation](docs/platforms.md).

## Self-hosted control plane

The control plane handles accounts, the device directory, signaling, and temporary TURN credentials. It does not carry ordinary P2P media; coturn relay is used only when ICE cannot establish a direct connection.

For development, run it directly:

```sh
go run ./cmd/deskpeer-server serve
```

For production deployment, coturn, certificates, and systemd configuration, see the [ONIE deployment guide](deploy/onie/README.md). For headless Agent operation, the Windows service, and diagnostic variables, see [Agent operation and deployment](docs/agent.md). Cloudflare `signal`, `turn`, and `stun` records must remain DNS-only (grey cloud). Never place TURN/STUN behind the Cloudflare proxy.

Production operators are responsible for:

- The control-plane database and backups.
- TLS certificates and renewal.
- TURN secrets, Cloudflare tokens, private keys, and other credentials.
- Firewalls, rate limiting, log retention, and server upgrades.

Do not commit these files or credentials to the repository, and do not post them in public issues.

## Development and contributing

### Requirements

- Go 1.27.3.
- The Android controller requires JDK 21, Android SDK Platform 36, and Build Tools 36.0.0.
- The Android project is in `android/` and uses Jetpack Compose, the WebRTC Android SDK, and the Gradle Wrapper.
- Windows desktop builds require CGO and a MinGW/UCRT64 toolchain.
- The repository uses MyGo; invoke it from the command line with `go tool mygo`, with no global `mygo` installation required.
- Normal builds only read the minimal media package in `third_party/ffmpeg/`. Regenerating FFmpeg requires make, asm, and pkgconf from MSYS2 UCRT64.
- Windows and macOS users do not need to install FFmpeg. Windows `mygo build` verifies and extracts the minimal LGPL FFmpeg runtime in `third_party/ffmpeg/`; macOS Release CI builds a static minimal FFmpeg on each architecture runner, embeds it in `DeskPeerAgent.app/Contents/Resources/ffmpeg/`, and signs it with the app. Development builds may still use an FFmpeg already on `PATH`; to produce the same macOS bundle locally, run `tools/build-ffmpeg-minimal-macos.sh` and pass the result to `deskpeer-buildprep -macos-ffmpeg-root`.
- The real macOS capture backend requires macOS + Xcode/CGO. A Linux cross-build cannot be treated as macOS physical-device acceptance.

Windows PowerShell example:

```powershell
$env:GOTOOLCHAIN='local'
$env:CGO_ENABLED='1'
$env:CC='C:\msys64\ucrt64\bin\gcc.exe'
$env:PATH='C:\msys64\ucrt64\bin;'+$env:PATH

go mod download

go tool mygo dev
```

`mygo dev` does not run `buildCommand`. The checked-in `devCommand` therefore runs `cmd/deskpeer-devprep` first: it rebuilds the native Agent, prepares the Windows FFmpeg runtime, and only then opens the readiness URL that lets MyGo launch the app. Editing Agent code and pressing `r` still rebuilds the Agent on Windows through the development stale check.

`go tool mygo dev` starts a development build whose title includes a `-dev` suffix such as `v0.0.22-dev`. Official packaged builds do not include that suffix. `mygo build` continues to run the production `buildCommand`, so release and update archives are unaffected by the development gate.

On macOS, plain `go tool mygo dev` stays attached to the terminal so live logs and hot reload work without detaching or spawning duplicate windows (while packaged non-dev runs launched from a terminal still relaunch once through LaunchServices). Because terminal-launched dev runs inherit Screen Recording and Accessibility from the terminal, verify macOS permissions with a signed bundle via `make mac-dev-open` (or set `DESKPEER_MAC_RELAUNCH=1`):

```sh
make mac-dev-open
```

Android controller:

```powershell
cd android
.\gradlew.bat testDebugUnitTest lintDebug assembleDebug
```

After connecting an emulator or physical device, you can run the Compose screenshot and interaction tests:

```powershell
.\gradlew.bat connectedDebugAndroidTest
```

### Common commands

```powershell
# Run all tests and static checks
go test ./...
go vet ./...

# Build the client without the NSIS installer
go tool mygo build -skip-installer

# Build the Windows installer
go tool mygo build

# Makefile shortcuts
make test vet client
```

See the [Makefile](Makefile) for individual build commands for the Agent, probe, service helper, and control plane.

### Connect a fork to your own server

During development, point `DESKPEER_URL` at your own control plane:

```powershell
$env:DESKPEER_URL='https://signal.example.com:8443'
go tool mygo dev
```

To publish your own client that connects to your server by default, update:

- `defaultServerURL` in `cmd/deskpeer/main.go` and `cmd/deskpeer-agent/main.go`.
- The domain, certificate, TURN address, and firewall configuration in `deploy/onie/`.
- `mygo.json`'s `updates.github` to your own update repository.
- The update signing public key in `mygo.json.updates.publicKey`. Generate your own key pair with `go tool mygo keygen`, and keep the private key only on your machine or in a CI secret.

Do not reuse the upstream update private key in a fork, and never commit private keys, databases, TURN secrets, or Cloudflare tokens. See [Release and in-app updates](docs/release.md) and [ONIE deployment](deploy/onie/README.md) for configuration details.

### Architecture overview

```text
Android (Jetpack Compose controller)      DeskPeer.exe (Windows controller + UI)
                 \                         /
                  \  WebSocket signaling + WebRTC /
                   ▼                       ▼
              deskpeer-server: accounts, device directory, signaling, guest tokens, temporary TURN credentials
                   │
                   ▼
deskpeer-agent.exe (controlled target)
        │
        ├── Signed in: persistent target under the account
        └── Signed out: anonymous temporary target + remote code

Media: VP9/VP8/AV1 RTP + DataChannel; direct P2P by default, with coturn TURN relay only when selected manually
```

See [Architecture](docs/architecture.md) for the complete trust boundaries, session flow, message formats, and deployment design. Read it before changing protocol, security, deployment, or media behavior.

### Repository layout

```text
cmd/
  deskpeer/           Client UI, device management, managed Agent lifecycle
  deskpeer-agent/     Target Agent, capture, input, audio, and sessions
  deskpeer-server/    Control plane
  deskpeer-service/   Windows service helper
  deskpeer-probe/     Headless media acceptance probe
  deskpeer-mediaprep/ Build-time minimal FFmpeg LGPL runtime preparation
  android/            Android controller (Jetpack Compose + WebRTC)
internal/             Protocol, authentication, sessions, capture, clipboard, file transfer, and more
deploy/               Agent and ONIE deployment resources
docs/                 Architecture, platforms, release, and implementation status
resources/            Client packaging resources
third_party/          Minimal FFmpeg runtime archive, licenses, and build notes
tools/                Reproducible media build tooling
```

### Tests and acceptance

```sh
go test ./...
go vet ./...
go tool mygo build -skip-installer
```

Android:

```sh
cd android
./gradlew testDebugUnitTest lintDebug assembleDebug
```

When adding protocol, client, or platform code, add corresponding unit or integration tests. UI interaction, window, and layout changes must follow [AGENTS.md](AGENTS.md), and the commit description must state the acceptance scope. Do not use “the build passes” as a substitute for real-device or real-session acceptance.

### Contribution workflow

1. Search [Issues](https://github.com/Syngnat/deskpeer/issues) first to avoid duplicate work.
2. Fork the repository and create a branch from `main`.
3. Keep changes focused. Before submitting, run `go test ./...` and `go vet ./...`.
4. Update affected documentation. Protocol, security, or deployment changes must update the architecture documentation.
5. Submit a pull request describing the changes, how they were tested, uncovered edge cases, and platform validation status.

Never submit passwords, private keys, databases, TURN secrets, Cloudflare tokens, or real remote codes in pull requests, logs, screenshots, or issues.

Release and update-signing workflows are performed only by maintainers. See [Release and in-app updates](docs/release.md).

## Project status

- The `0.0.22` release publishes Windows x64/ARM64 installers, macOS arm64/amd64 zips with bundled static FFmpeg, and Android APKs. P2P is the default; TURN relay is selected manually. Windows ARM64 uses the bundled x64 FFmpeg runtime through Windows 11 emulation, with explicit RTP video errors instead of a JPEG fallback.
- Windows 11 x64 has completed acceptance for the core session, screen, input, system audio, and unattended access. Bidirectional text/PNG/file clipboard and bidirectional file transfer are implemented, but file clipboard still needs two-machine manual acceptance. Anonymous sharing has passed remote-code generation and anonymous join validation; cross-machine screen/input acceptance is still pending.
- Windows 10 22H2, macOS 13+, and Ubuntu 24.04 still require physical-device acceptance on their respective platforms.
- The screen path defaults to VP8 RTP in Auto mode, keeps VP9 as an explicit higher-compression option, and keeps AV1 as experimental only when both ends advertise it. VP9/AV1 failures stop at VP8; a VP8 failure stops video with an explicit error instead of switching to JPEG. The local VP9/VP8 encode, RTP loopback, IVF reconstruction, and FFmpeg decode paths have passed; two-machine 1080p30/60 frame rate, clarity, input latency, and packet-loss recovery still need acceptance. H.264 is no longer negotiated or encoded. Opus RTP, AEC/NS/AGC, and high-frame-rate game streaming remain future work.
- The installer is not yet signed with Windows Authenticode. Capture of the lock screen, sign-in screen, and UAC secure desktop is not yet supported.
- The Android controller has completed the Compose UI, account/remote-code, PIN, VP9/VP8/AV1 RTP display paths, localized macOS permission errors, and input handling. Codec capability discovery, multi-track pre-negotiation, and VP9/AV1→VP8 fallback are implemented; a VP8 failure reports a video error. Physical-phone 1080p temperature, Wi-Fi/TURN, and long-duration stability acceptance is still required.
- See [Current implementation and acceptance](docs/implementation-status.md) for detailed acceptance records. It is not a user installation guide.

## Documentation

- [Architecture](docs/architecture.md)
- [Current implementation and acceptance](docs/implementation-status.md)
- [Android controller](docs/android.md)
- [macOS and Linux platforms](docs/platforms.md)
- [Release and in-app updates](docs/release.md)
- [Third-party components and licenses](THIRD_PARTY_NOTICES.md)
- [Agent operation and deployment](docs/agent.md)
- [ONIE deployment](deploy/onie/README.md)

## License

This project is licensed under the [MIT License](LICENSE), Copyright (c) 2026 Syngnat.

You may use, modify, merge, publish, sublicense, or sell this project provided that the copyright notice and license text are retained. Third-party dependencies remain subject to the licenses in their respective repositories.
