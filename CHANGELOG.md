# Changelog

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