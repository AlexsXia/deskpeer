# Changelog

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