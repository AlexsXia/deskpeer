# DeskPeer Virtual Display Driver (`DeskPeerIddDriver`) Notice & License

This directory (`drivers/windows/deskpeer-idd/`) contains a standalone Windows User-Mode
Driver Framework (UMDF 2.0 / IddCx 1.2) Indirect Display Driver distributed under the
**Microsoft Public License (MS-PL)** (see `LICENSE` in this directory).

## Attribution

- Derived from the official Microsoft Windows Driver Samples **Indirect Display Driver**
  sample (`Copyright (c) Microsoft Corporation`, licensed under MS-PL).
- Inspired by the dynamic plug-in / plug-out / mode-update IOCTL design of
  `rustdesk-org/RustDeskIddDriver` (also licensed under MS-PL).
- Adapted for DeskPeer with:
  - Distinct Hardware ID (`DeskPeerIddDriver` / `Root\DeskPeerIddDriver`), Device Interface
    GUID, and WUDF DeviceGroupId so it never conflicts with third-party virtual display drivers;
  - Strict `IddCx 1.2` target (`IDDCX_VERSION_MAJOR=1`, `IDDCX_VERSION_MINOR=2`,
    `IDDCX_MINIMUM_VERSION_REQUIRED=2`, `UmdfExtensions = IddCx0102`) for full compatibility
    with Windows 10 1709 / 1803 / 1809 (Enterprise LTSC 2019, Build 17763) through Windows 11;
  - Restricted device security descriptor (`D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;UD)`) limiting
    IOCTL access to LocalSystem, Administrators, and the UMDF host (`WUDFHost`, `S-1-5-84-0-0-0-0-0`)
    while blocking all unprivileged user accounts (`BU`/`AU`/`WD`);
  - Hardened IOCTL buffer-length validation, `SRWLOCK`-synchronized monitor state, race-free
    adapter init completion, and clean monitor departure during device context teardown.

## License Boundary

The rest of the DeskPeer repository remains licensed under the MIT License (root `LICENSE`).
The compiled `DeskPeerIddDriver.dll` runs out-of-process inside Windows `WUDFHost.exe` and
communicates with DeskPeer solely via standard Win32 `SwDeviceCreate` / `DeviceIoControl`
APIs; distributions include this `NOTICE.md` and `LICENSE` alongside the driver files.
