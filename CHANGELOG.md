# Changelog

## 0.0.7

- Move the Windows screen path to H.264 RTP with Media Foundation hardware encoding (`h264_mf`), up to 60 fps, 1-second keyframes, resolution-aware bitrates, and SDP profile levels that match the encoded stream.
- Keep JPEG/DataChannel as an automatic low-latency fallback, with resolution/transport frame caps, a bounded SCTP queue, 500 ms screen retransmits, and stale-frame dropping.
- Bundle the pinned FFmpeg 8.1 LGPL-3.0-or-later shared runtime under `ffmpeg/` in the Windows package, so users no longer need a separate FFmpeg installation.
- Retain the displayed YUV frame until the next `UpdateYUV` upload and accept new Y4M dimensions when the encoder restarts, fixing tearing, corruption, and resolution-change decoder failures.
- Start WebRTC with trickle ICE instead of waiting for full candidate gathering, and buffer early ICE candidates until the remote SDP is ready so first-frame setup is shorter and reliable.
- Decode only the newest received screen frame off the DataChannel callback, so JPEG decoding cannot block input, audio, or control processing.
- Show a persistent topmost controlled-session strip and native notification on the controlled PC, with a local Disconnect action that sends `session.end` to the controller.
- Stage the managed Agent into a private temporary directory in development builds, so `mygo dev` can replace the built Agent on Windows instead of failing on the running executable lock.

## 0.0.6

- Switch unattended access from a free-form password to an exact 6-digit numeric PIN while keeping Argon2id storage, X25519/AES-GCM encryption and the failed-attempt gate.
- Fix remote-code input so 3-digit grouping preserves the caret after the 4th and 7th digits, and pasted spaces or hyphens normalize to the same format.
- Fix successful remote-code joins stopping silently before starting the session; the Connect button now shows a visible connecting state.
- Remove the duplicate language selector from the title bar while keeping language selection in Settings.
- Place new Windows installs in a `DeskPeer` folder below the chosen parent and add an `Uninstall DeskPeer` Start menu shortcut to the generated `Uninstall.exe`.

## 0.0.5

- Add account-free remote-code sharing on both sides. When signed out, the managed Agent now starts in anonymous share mode, registers an ephemeral target, and publishes a temporary code without writing that target into the account device list.
- Add anonymous share registration, share tokens, code creation, TURN credentials, and `/ws/share` signaling routes; ephemeral targets live only in server memory and still require local approval for every session.
- Keep signed-in and signed-out target lifecycles separate: login switches to the persistent target Agent, while sign-out returns to anonymous sharing.
- Fix the stuck “preparing this PC for remote sharing” state by starting the share Agent without an account and logging fatal Agent startup errors.
- Mark local development builds with a `-dev` version suffix so they are distinguishable from packaged releases.
- Deploy the updated control plane with role-aware device registration and anonymous share routes.
## 0.0.4

- Unify signed-in and signed-out navigation into four top-level entries: account/devices, remote code, local PC, and settings.
- Isolate guest remote-code sessions on a separate API client, so entering a guest code cannot overwrite the signed-in account's access or refresh tokens.
- Clear guest session state when leaving remote code while keeping the account chip and sign-out action available.
- Make the managed Agent the sole owner of target-device registration, fixing duplicate identity writes and Windows access-denied races.
- Keep signed update assets in the desktop release, publish full updates only without delta packages, and stop bundling standalone Agent/server archives or duplicate checksum files in the client release.

## 0.0.3

- Add login-free remote code sharing with 9-digit codes, 10-minute expiry, target-side approval and a 12-hour in-memory guest session.
- Add self-service registration with disposable-email detection, per-IP login/registration limits and SQL-injection/security-header hardening.
- Persist refresh tokens securely and restore the main and session window geometry across restarts.
- Ship the managed target Agent inside the desktop client and start it automatically after login; no separate Agent installation or manual start is required.
- Auto-register controller and target devices, hide controller identities and remove manual local-device registration.
- Redesign the native login, devices, local PC and settings screens with theme, language and copy-feedback support.
- Document guest pairing, `/ws/guest` and role-aware device routing.

## 0.0.2

- Add 30/60/120/240 fps target options, defaulting to the highest option at or below the remote monitor refresh rate.
- Add native-ratio resolution presets, defaulting to the remote monitor's native resolution.
- Enforce the 1280x720 relay frame cap and fix the overwritten ICE transport-state callback.
- Report measured fps and the last frame size from the media probe.

## 0.0.1

- First public Windows release.
- P2P-first remote desktop with TURN relay fallback.
- Screen, keyboard, mouse, system audio, microphone, clipboard, file transfer and monitor selection.
- Signed in-app updates from GitHub Releases.