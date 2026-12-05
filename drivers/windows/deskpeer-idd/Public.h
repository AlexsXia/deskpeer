#pragma once

#include <minwindef.h>
#include <winioctl.h>
#include <guiddef.h>

// Distinct Device Interface GUID dedicated to DeskPeerIddDriver so DeskPeer
// never collides with RustDesk or any other installed virtual display driver.
// {8E4C1B2A-6D39-4F1E-9B72-3A5C8D4E10F7}
static const GUID GUID_DEVINTERFACE_DESKPEER_IDD = {
    0x8e4c1b2a, 0x6d39, 0x4f1e, { 0x9b, 0x72, 0x3a, 0x5c, 0x8d, 0x4e, 0x10, 0xf7 }
};

#define IOCTL_DESKPEER_IDD_PLUG_IN CTL_CODE( \
    IOCTL_CHANGER_BASE, \
    0x801, \
    METHOD_BUFFERED, \
    FILE_READ_ACCESS | FILE_WRITE_ACCESS)

#define IOCTL_DESKPEER_IDD_PLUG_OUT CTL_CODE( \
    IOCTL_CHANGER_BASE, \
    0x802, \
    METHOD_BUFFERED, \
    FILE_READ_ACCESS | FILE_WRITE_ACCESS)

#define IOCTL_DESKPEER_IDD_UPDATE_MONITOR_MODE CTL_CODE( \
    IOCTL_CHANGER_BASE, \
    0x803, \
    METHOD_BUFFERED, \
    FILE_READ_ACCESS | FILE_WRITE_ACCESS)

#define DESKPEER_IDD_STATUS_ADAPTER_NOT_INIT      ((NTSTATUS)0xC000000B)
#define DESKPEER_IDD_STATUS_MONITOR_EXISTS        ((NTSTATUS)0xC0000033)
#define DESKPEER_IDD_STATUS_MONITOR_NOT_EXISTS    ((NTSTATUS)0xC0000034)
#define DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM ((NTSTATUS)0xC0000035)
#define DESKPEER_IDD_STATUS_MONITOR_OOM           ((NTSTATUS)0xC0000036)
#define DESKPEER_IDD_STATUS_INDEX_OOR             ((NTSTATUS)0xC0000037)

#define DESKPEER_IDD_MAX_MONITORS 4
#define DESKPEER_IDD_MAX_MODES    32

#define DESKPEER_IDD_EDID_STANDARD_FHD 0
#define DESKPEER_IDD_EDID_STANDARD_QHD 1
#define DESKPEER_IDD_EDID_NONE         0xFFFFFFFF

typedef struct _DeskPeerCtlPlugIn {
    UINT32 ConnectorIndex;
    UINT32 MonitorEDID;
    GUID   ContainerId;
} DeskPeerCtlPlugIn, *PDeskPeerCtlPlugIn;

typedef struct _DeskPeerCtlPlugOut {
    UINT32 ConnectorIndex;
} DeskPeerCtlPlugOut, *PDeskPeerCtlPlugOut;

typedef struct _DeskPeerMonitorMode {
    DWORD Width;
    DWORD Height;
    DWORD Sync;
} DeskPeerMonitorMode, *PDeskPeerMonitorMode;

typedef struct _DeskPeerCtlMonitorModes {
    UINT32              ConnectorIndex;
    UINT32              ModeCount;
    DeskPeerMonitorMode Modes[1];
} DeskPeerCtlMonitorModes, *PDeskPeerCtlMonitorModes;

#define DESKPEER_IDD_HARDWARE_ID L"DeskPeerIddDriver"
#define DESKPEER_IDD_SYMBOLIC_LINK_NAME L"\\Device\\DeskPeerIddDriver"
