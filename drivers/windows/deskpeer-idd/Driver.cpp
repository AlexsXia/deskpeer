/*++

Copyright (c) Microsoft Corporation
Modifications Copyright (c) 2026 DeskPeer Contributors

Licensed under the Microsoft Public License (MS-PL). See LICENSE in this directory.

Abstract:

    DeskPeer Indirect Display Driver (UMDF 2.0 / IddCx 1.2).
    Provides dynamic virtual monitor plug-in, plug-out, and mode update via
    LocalSystem/Administrator-only IOCTLs, targeting Windows 10 1803/1809
    (LTSC 2019, Build 17763) through Windows 11.

--*/

#include <tchar.h>
#include <stddef.h>

#include "Driver.h"
#include "Public.h"

using namespace std;
using namespace DeskPeer::IndirectDisp;
using namespace Microsoft::WRL;

namespace
{
    struct SrwExclusiveGuard
    {
        SRWLOCK* Lock;
        explicit SrwExclusiveGuard(SRWLOCK* lock) : Lock(lock) { AcquireSRWLockExclusive(Lock); }
        ~SrwExclusiveGuard() { ReleaseSRWLockExclusive(Lock); }
        SrwExclusiveGuard(const SrwExclusiveGuard&) = delete;
        SrwExclusiveGuard& operator=(const SrwExclusiveGuard&) = delete;
    };

    static SRWLOCK s_AdapterInitLock = SRWLOCK_INIT;

    static const IndirectSampleMonitor::SampleMonitorMode s_CommonModes[] =
    {
        { 1920, 1080,  60 },
        { 1920, 1080,  90 },
        { 1920, 1080, 120 },
        { 1920, 1080, 144 },
        { 2560, 1440,  60 },
        { 2560, 1440, 120 },
        { 2560, 1440, 144 },
        { 3840, 2160,  60 },
        { 2560, 1600,  60 },
        { 2560, 1600, 120 },
        { 1920, 1200,  60 },
        { 1680, 1050,  60 },
        { 1600,  900,  60 },
        { 1440,  900,  60 },
        { 1366,  768,  60 },
        { 1280,  800,  60 },
        { 1280,  720,  60 },
        { 1024,  768,  60 },
    };

    static const struct IndirectSampleMonitor s_SampleMonitors[] =
    {
        // Standard 1080p/1440p EDID profile (derived from Microsoft IndirectDisplay sample)
        {
            {
                0x00,0xFF,0xFF,0xFF,0xFF,0xFF,0xFF,0x00,0x10,0xAC,0xE6,0xD0,0x55,0x5A,0x4A,0x30,0x24,0x1D,0x01,
                0x04,0xA5,0x3C,0x22,0x78,0xFB,0x6C,0xE5,0xA5,0x55,0x50,0xA0,0x23,0x0B,0x50,0x54,0x00,0x02,0x00,
                0xD1,0xC0,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x58,0xE3,0x00,
                0xA0,0xA0,0xA0,0x29,0x50,0x30,0x20,0x35,0x00,0x55,0x50,0x21,0x00,0x00,0x1A,0x00,0x00,0x00,0xFF,
                0x00,0x37,0x4A,0x51,0x58,0x42,0x59,0x32,0x0A,0x20,0x20,0x20,0x20,0x20,0x00,0x00,0x00,0xFC,0x00,
                0x53,0x32,0x37,0x31,0x39,0x44,0x47,0x46,0x0A,0x20,0x20,0x20,0x20,0x00,0x00,0x00,0xFD,0x00,0x28,
                0x9B,0xFA,0xFA,0x40,0x01,0x0A,0x20,0x20,0x20,0x20,0x20,0x20,0x00,0x2C
            },
            {
                { 1920, 1080,  60 },
                { 2560, 1440, 144 },
                { 1280,  720,  60 },
            },
            0
        },
        // Standard 4K/QHD EDID profile
        {
            {
                0x00,0xFF,0xFF,0xFF,0xFF,0xFF,0xFF,0x00,0x30,0xAE,0xBF,0x65,0x01,0x01,0x01,0x01,0x20,0x1A,0x01,
                0x04,0xA5,0x3C,0x22,0x78,0x3B,0xEE,0xD1,0xA5,0x55,0x48,0x9B,0x26,0x12,0x50,0x54,0x00,0x08,0x00,
                0xA9,0xC0,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x01,0x68,0xD8,0x00,
                0x18,0xF1,0x70,0x2D,0x80,0x58,0x2C,0x45,0x00,0x53,0x50,0x21,0x00,0x00,0x1E,0x00,0x00,0x00,0x10,
                0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0xFD,0x00,
                0x30,0x92,0xB4,0xB4,0x22,0x01,0x0A,0x20,0x20,0x20,0x20,0x20,0x20,0x00,0x00,0x00,0xFC,0x00,0x4C,
                0x45,0x4E,0x20,0x59,0x32,0x37,0x66,0x41,0x0A,0x20,0x20,0x20,0x00,0x11
            },
            {
                { 3840, 2160, 60 },
                { 2560, 1440, 60 },
                { 1920, 1080, 60 },
            },
            0
        }
    };

    static inline void FillSignalInfo(DISPLAYCONFIG_VIDEO_SIGNAL_INFO& Mode, DWORD Width, DWORD Height, DWORD VSync, bool bMonitorMode)
    {
        Mode.totalSize.cx = Mode.activeSize.cx = Width;
        Mode.totalSize.cy = Mode.activeSize.cy = Height;
        Mode.AdditionalSignalInfo.vSyncFreqDivider = bMonitorMode ? 0 : 1;
        Mode.AdditionalSignalInfo.videoStandard = 255;
        Mode.vSyncFreq.Numerator = VSync;
        Mode.vSyncFreq.Denominator = 1;
        Mode.hSyncFreq.Numerator = VSync * Height;
        Mode.hSyncFreq.Denominator = 1;
        Mode.scanLineOrdering = DISPLAYCONFIG_SCANLINE_ORDERING_PROGRESSIVE;
        Mode.pixelRate = static_cast<UINT64>(VSync) * static_cast<UINT64>(Width) * static_cast<UINT64>(Height);
    }

    static IDDCX_MONITOR_MODE CreateIddCxMonitorMode(DWORD Width, DWORD Height, DWORD VSync, IDDCX_MONITOR_MODE_ORIGIN Origin = IDDCX_MONITOR_MODE_ORIGIN_DRIVER)
    {
        IDDCX_MONITOR_MODE Mode = {};
        Mode.Size = sizeof(Mode);
        Mode.Origin = Origin;
        FillSignalInfo(Mode.MonitorVideoSignalInfo, Width, Height, VSync, true);
        return Mode;
    }

    static IDDCX_TARGET_MODE CreateIddCxTargetMode(DWORD Width, DWORD Height, DWORD VSync)
    {
        IDDCX_TARGET_MODE Mode = {};
        Mode.Size = sizeof(Mode);
        FillSignalInfo(Mode.TargetVideoSignalInfo.targetVideoSignalInfo, Width, Height, VSync, false);
        return Mode;
    }
}

extern "C" DRIVER_INITIALIZE DriverEntry;

EVT_WDF_DRIVER_UNLOAD DeskPeerIddDriverUnload;
EVT_WDF_DRIVER_DEVICE_ADD DeskPeerIddDeviceAdd;
EVT_WDF_DEVICE_D0_ENTRY DeskPeerIddDeviceD0Entry;

EVT_IDD_CX_DEVICE_IO_CONTROL DeskPeerIddIoDeviceControl;
EVT_IDD_CX_ADAPTER_INIT_FINISHED DeskPeerIddAdapterInitFinished;
EVT_IDD_CX_ADAPTER_COMMIT_MODES DeskPeerIddAdapterCommitModes;
EVT_IDD_CX_PARSE_MONITOR_DESCRIPTION DeskPeerIddParseMonitorDescription;
EVT_IDD_CX_MONITOR_GET_DEFAULT_DESCRIPTION_MODES DeskPeerIddMonitorGetDefaultModes;
EVT_IDD_CX_MONITOR_QUERY_TARGET_MODES DeskPeerIddMonitorQueryModes;
EVT_IDD_CX_MONITOR_ASSIGN_SWAPCHAIN DeskPeerIddMonitorAssignSwapChain;
EVT_IDD_CX_MONITOR_UNASSIGN_SWAPCHAIN DeskPeerIddMonitorUnassignSwapChain;

struct IndirectDeviceContextWrapper
{
    IndirectDeviceContext* pContext;

    void Cleanup()
    {
        delete pContext;
        pContext = nullptr;
    }
};

struct IndirectAdapterContextWrapper
{
    IndirectDeviceContext* pContext;
    bool                   InitFinished;
    NTSTATUS               InitStatus;
};

struct IndirectMonitorContextWrapper
{
    IndirectMonitorContext* pContext;

    void Cleanup()
    {
        delete pContext;
        pContext = nullptr;
    }
};

WDF_DECLARE_CONTEXT_TYPE(IndirectDeviceContextWrapper);
WDF_DECLARE_CONTEXT_TYPE(IndirectAdapterContextWrapper);
WDF_DECLARE_CONTEXT_TYPE(IndirectMonitorContextWrapper);

static WDF_OBJECT_ATTRIBUTES CreateMonitorObjectAttributes()
{
    WDF_OBJECT_ATTRIBUTES attributes;
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, IndirectMonitorContextWrapper);
    attributes.EvtCleanupCallback = [](WDFOBJECT monitor)
    {
        auto* wrapper = WdfObjectGet_IndirectMonitorContextWrapper(monitor);
        if (wrapper)
        {
            wrapper->Cleanup();
        }
    };
    return attributes;
}

extern "C" BOOL WINAPI DllMain(
    _In_ HINSTANCE hInstance,
    _In_ UINT dwReason,
    _In_opt_ LPVOID lpReserved)
{
    UNREFERENCED_PARAMETER(hInstance);
    UNREFERENCED_PARAMETER(lpReserved);
    UNREFERENCED_PARAMETER(dwReason);
    return TRUE;
}

_Use_decl_annotations_
extern "C" NTSTATUS DriverEntry(
    PDRIVER_OBJECT pDriverObject,
    PUNICODE_STRING pRegistryPath)
{
    WDF_DRIVER_CONFIG Config;
    WDF_OBJECT_ATTRIBUTES Attributes;
    WDF_OBJECT_ATTRIBUTES_INIT(&Attributes);

    WDF_DRIVER_CONFIG_INIT(&Config, DeskPeerIddDeviceAdd);
    Config.EvtDriverUnload = DeskPeerIddDriverUnload;

    return WdfDriverCreate(pDriverObject, pRegistryPath, &Attributes, &Config, WDF_NO_HANDLE);
}

_Use_decl_annotations_
void DeskPeerIddDriverUnload(_In_ WDFDRIVER Driver)
{
    UNREFERENCED_PARAMETER(Driver);
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddDeviceAdd(WDFDRIVER Driver, PWDFDEVICE_INIT pDeviceInit)
{
    UNREFERENCED_PARAMETER(Driver);

    WDF_PNPPOWER_EVENT_CALLBACKS PnpPowerCallbacks;
    WDF_PNPPOWER_EVENT_CALLBACKS_INIT(&PnpPowerCallbacks);
    PnpPowerCallbacks.EvtDeviceD0Entry = DeskPeerIddDeviceD0Entry;
    WdfDeviceInitSetPnpPowerEventCallbacks(pDeviceInit, &PnpPowerCallbacks);

    IDD_CX_CLIENT_CONFIG IddConfig;
    IDD_CX_CLIENT_CONFIG_INIT(&IddConfig);
    IddConfig.EvtIddCxDeviceIoControl = DeskPeerIddIoDeviceControl;
    IddConfig.EvtIddCxAdapterInitFinished = DeskPeerIddAdapterInitFinished;
    IddConfig.EvtIddCxParseMonitorDescription = DeskPeerIddParseMonitorDescription;
    IddConfig.EvtIddCxMonitorGetDefaultDescriptionModes = DeskPeerIddMonitorGetDefaultModes;
    IddConfig.EvtIddCxMonitorQueryTargetModes = DeskPeerIddMonitorQueryModes;
    IddConfig.EvtIddCxAdapterCommitModes = DeskPeerIddAdapterCommitModes;
    IddConfig.EvtIddCxMonitorAssignSwapChain = DeskPeerIddMonitorAssignSwapChain;
    IddConfig.EvtIddCxMonitorUnassignSwapChain = DeskPeerIddMonitorUnassignSwapChain;

    NTSTATUS Status = IddCxDeviceInitConfig(pDeviceInit, &IddConfig);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }

    WDF_OBJECT_ATTRIBUTES Attr;
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&Attr, IndirectDeviceContextWrapper);
    Attr.EvtCleanupCallback = [](WDFOBJECT Object)
    {
        auto* pContext = WdfObjectGet_IndirectDeviceContextWrapper(Object);
        if (pContext)
        {
            pContext->Cleanup();
        }
    };

    WDFDEVICE Device = nullptr;
    Status = WdfDeviceCreate(&pDeviceInit, &Attr, &Device);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }

    Status = WdfDeviceCreateDeviceInterface(Device, &GUID_DEVINTERFACE_DESKPEER_IDD, nullptr);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }

    Status = IddCxDeviceInitialize(Device);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }

    auto* pContext = WdfObjectGet_IndirectDeviceContextWrapper(Device);
    pContext->pContext = new (std::nothrow) IndirectDeviceContext(Device);
    if (!pContext->pContext)
    {
        return STATUS_INSUFFICIENT_RESOURCES;
    }
    return Status;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddDeviceD0Entry(WDFDEVICE Device, WDF_POWER_DEVICE_STATE PreviousState)
{
    UNREFERENCED_PARAMETER(PreviousState);
    auto* pContext = WdfObjectGet_IndirectDeviceContextWrapper(Device);
    if (pContext && pContext->pContext)
    {
        pContext->pContext->InitAdapter();
    }
    return STATUS_SUCCESS;
}

Direct3DDevice::Direct3DDevice(LUID AdapterLuid)
    : AdapterLuid(AdapterLuid)
{
}

Direct3DDevice::Direct3DDevice()
    : AdapterLuid(LUID{})
{
}

HRESULT Direct3DDevice::Init()
{
    HRESULT hr = CreateDXGIFactory2(0, IID_PPV_ARGS(&DxgiFactory));
    if (FAILED(hr))
    {
        return hr;
    }

    hr = DxgiFactory->EnumAdapterByLuid(AdapterLuid, IID_PPV_ARGS(&Adapter));
    if (FAILED(hr))
    {
        return hr;
    }

    hr = D3D11CreateDevice(
        Adapter.Get(),
        D3D_DRIVER_TYPE_UNKNOWN,
        nullptr,
        D3D11_CREATE_DEVICE_BGRA_SUPPORT,
        nullptr,
        0,
        D3D11_SDK_VERSION,
        &Device,
        nullptr,
        &DeviceContext);
    return hr;
}

SwapChainProcessor::SwapChainProcessor(IDDCX_SWAPCHAIN hSwapChain, unique_ptr<Direct3DDevice> Device, HANDLE NewFrameEvent)
    : m_hSwapChain(hSwapChain)
    , m_Device(move(Device))
    , m_hAvailableBufferEvent(NewFrameEvent)
    , m_hThread(nullptr)
{
    m_hTerminateEvent.Attach(CreateEvent(nullptr, FALSE, FALSE, nullptr));
    if (m_hTerminateEvent.IsValid())
    {
        m_hThread = CreateThread(nullptr, 0, RunThread, this, 0, nullptr);
    }
}

SwapChainProcessor::~SwapChainProcessor()
{
    if (m_hTerminateEvent.IsValid())
    {
        SetEvent(m_hTerminateEvent.Get());
    }
    if (m_hThread != nullptr)
    {
        WaitForSingleObject(m_hThread, INFINITE);
        CloseHandle(m_hThread);
        m_hThread = nullptr;
    }
    if (m_hSwapChain != nullptr)
    {
        WdfObjectDelete(reinterpret_cast<WDFOBJECT>(m_hSwapChain));
        m_hSwapChain = nullptr;
    }
}

DWORD CALLBACK SwapChainProcessor::RunThread(LPVOID Argument)
{
    reinterpret_cast<SwapChainProcessor*>(Argument)->Run();
    return 0;
}

void SwapChainProcessor::Run()
{
    DWORD AvTask = 0;
    HANDLE AvTaskHandle = AvSetMmThreadCharacteristics(_T("Distribution"), &AvTask);

    RunCore();

    WdfObjectDelete(reinterpret_cast<WDFOBJECT>(m_hSwapChain));
    m_hSwapChain = nullptr;

    if (AvTaskHandle)
    {
        AvRevertMmThreadCharacteristics(AvTaskHandle);
    }
}

static bool CompleteDiscardedFrame(IDDCX_SWAPCHAIN swapChain, const IDDCX_METADATA& metadata)
{
    LARGE_INTEGER acquireTime = {};
    QueryPerformanceCounter(&acquireTime);

    ComPtr<IDXGIResource> acquiredBuffer;
    acquiredBuffer.Attach(metadata.pSurface);
    acquiredBuffer.Reset();

    const HRESULT finishResult = IddCxSwapChainFinishedProcessingFrame(swapChain);
    if (FAILED(finishResult))
    {
        return false;
    }

    if (metadata.PresentationFrameNumber == 0)
    {
        return true;
    }

    IDARG_IN_REPORTFRAMESTATISTICS report = {};
    auto& statistics = report.FrameStatistics;
    statistics.Size = sizeof(statistics);
    statistics.PresentationFrameNumber = metadata.PresentationFrameNumber;
    statistics.FrameStatus = IDDCX_FRAME_STATUS_DROPPED;
    statistics.FrameSliceTotal = 1;
    statistics.FrameAcquireQpcTime = static_cast<UINT64>(acquireTime.QuadPart);

    const NTSTATUS reportStatus = IddCxSwapChainReportFrameStatistics(swapChain, &report);
    return NT_SUCCESS(reportStatus);
}

void SwapChainProcessor::RunCore()
{
    ComPtr<IDXGIDevice> DxgiDevice;
    HRESULT hr = m_Device->Device.As(&DxgiDevice);
    if (FAILED(hr))
    {
        return;
    }

    IDARG_IN_SWAPCHAINSETDEVICE SetDevice = {};
    SetDevice.pDevice = DxgiDevice.Get();

    hr = IddCxSwapChainSetDevice(m_hSwapChain, &SetDevice);
    if (FAILED(hr))
    {
        return;
    }

    for (;;)
    {
        IDARG_OUT_RELEASEANDACQUIREBUFFER Buffer = {};
        hr = IddCxSwapChainReleaseAndAcquireBuffer(m_hSwapChain, &Buffer);

        if (hr == E_PENDING)
        {
            HANDLE WaitHandles[] =
            {
                m_hAvailableBufferEvent,
                m_hTerminateEvent.Get()
            };
            DWORD WaitResult = WaitForMultipleObjects(ARRAYSIZE(WaitHandles), WaitHandles, FALSE, 16);
            if (WaitResult == WAIT_OBJECT_0 || WaitResult == WAIT_TIMEOUT)
            {
                continue;
            }
            break;
        }
        else if (SUCCEEDED(hr))
        {
            if (!CompleteDiscardedFrame(m_hSwapChain, Buffer.MetaData))
            {
                break;
            }
        }
        else
        {
            break;
        }
    }
}

IndirectDeviceContext::IndirectDeviceContext(_In_ WDFDEVICE WdfDevice)
    : m_Lock(SRWLOCK_INIT)
    , m_AdapterInitStatus(DESKPEER_IDD_STATUS_ADAPTER_NOT_INIT)
    , m_WdfDevice(WdfDevice)
    , m_Adapter{}
{
    for (UINT i = 0; i < DESKPEER_IDD_MAX_MONITORS; i++)
    {
        m_Monitors[i] = nullptr;
    }
}

IndirectDeviceContext::~IndirectDeviceContext()
{
    IDDCX_ADAPTER adapter = nullptr;
    {
        SrwExclusiveGuard guard(&m_Lock);
        adapter = m_Adapter;
        m_Adapter = nullptr;
        for (UINT i = 0; i < DESKPEER_IDD_MAX_MONITORS; i++)
        {
            if (m_Monitors[i] != nullptr)
            {
                (VOID)IddCxMonitorDeparture(m_Monitors[i]);
                m_Monitors[i] = nullptr;
            }
        }
    }
    if (adapter != nullptr)
    {
        SrwExclusiveGuard initGuard(&s_AdapterInitLock);
        auto* pAdapterCtx = WdfObjectGet_IndirectAdapterContextWrapper(adapter);
        if (pAdapterCtx && pAdapterCtx->pContext == this)
        {
            pAdapterCtx->pContext = nullptr;
        }
    }
}

void IndirectDeviceContext::InitAdapter()
{
    {
        SrwExclusiveGuard guard(&m_Lock);
        if (m_Adapter != nullptr)
        {
            return;
        }
    }

    IDDCX_ADAPTER_CAPS AdapterCaps = {};
    AdapterCaps.Size = sizeof(AdapterCaps);
    AdapterCaps.MaxMonitorsSupported = GetMaxMonitorCount();
    AdapterCaps.EndPointDiagnostics.Size = sizeof(AdapterCaps.EndPointDiagnostics);
    AdapterCaps.EndPointDiagnostics.GammaSupport = IDDCX_FEATURE_IMPLEMENTATION_NONE;
    AdapterCaps.EndPointDiagnostics.TransmissionType = IDDCX_TRANSMISSION_TYPE_WIRED_OTHER;
    AdapterCaps.EndPointDiagnostics.pEndPointFriendlyName = L"DeskPeer Virtual Display";
    AdapterCaps.EndPointDiagnostics.pEndPointManufacturerName = L"DeskPeer";
    AdapterCaps.EndPointDiagnostics.pEndPointModelName = L"DeskPeer Idd Model 1";

    IDDCX_ENDPOINT_VERSION Version = {};
    Version.Size = sizeof(Version);
    Version.MajorVer = 1;
    AdapterCaps.EndPointDiagnostics.pFirmwareVersion = &Version;
    AdapterCaps.EndPointDiagnostics.pHardwareVersion = &Version;

    WDF_OBJECT_ATTRIBUTES Attr;
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&Attr, IndirectAdapterContextWrapper);

    IDARG_IN_ADAPTER_INIT AdapterInit = {};
    AdapterInit.WdfDevice = m_WdfDevice;
    AdapterInit.pCaps = &AdapterCaps;
    AdapterInit.ObjectAttributes = &Attr;

    IDARG_OUT_ADAPTER_INIT AdapterInitOut = {};
    NTSTATUS Status = IddCxAdapterInitAsync(&AdapterInit, &AdapterInitOut);
    if (NT_SUCCESS(Status))
    {
        bool alreadyFinished = false;
        NTSTATUS finishedStatus = DESKPEER_IDD_STATUS_ADAPTER_NOT_INIT;
        {
            SrwExclusiveGuard initGuard(&s_AdapterInitLock);
            auto* pAdapterCtx = WdfObjectGet_IndirectAdapterContextWrapper(AdapterInitOut.AdapterObject);
            if (pAdapterCtx)
            {
                pAdapterCtx->pContext = this;
                if (pAdapterCtx->InitFinished)
                {
                    alreadyFinished = true;
                    finishedStatus = pAdapterCtx->InitStatus;
                }
            }
        }
        SrwExclusiveGuard guard(&m_Lock);
        m_Adapter = AdapterInitOut.AdapterObject;
        if (alreadyFinished)
        {
            m_AdapterInitStatus = finishedStatus;
        }
    }
}

NTSTATUS IndirectDeviceContext::CheckIndex(UINT index) const
{
    if (index >= DESKPEER_IDD_MAX_MONITORS)
    {
        return DESKPEER_IDD_STATUS_INDEX_OOR;
    }
    return STATUS_SUCCESS;
}

NTSTATUS IndirectDeviceContext::PlugInMonitor(_In_ const DeskPeerCtlPlugIn* Param)
{
    if (!Param)
    {
        return DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM;
    }

    SrwExclusiveGuard guard(&m_Lock);
    const UINT ConnectorIndex = Param->ConnectorIndex;
    NTSTATUS Status = CheckIndex(ConnectorIndex);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }
    if (!NT_SUCCESS(m_AdapterInitStatus))
    {
        return m_AdapterInitStatus;
    }
    if (m_Monitors[ConnectorIndex] != nullptr)
    {
        return DESKPEER_IDD_STATUS_MONITOR_EXISTS;
    }

    WDF_OBJECT_ATTRIBUTES Attr = CreateMonitorObjectAttributes();

    IDDCX_MONITOR_INFO MonitorInfo = {};
    MonitorInfo.Size = sizeof(MonitorInfo);
    MonitorInfo.MonitorType = DISPLAYCONFIG_OUTPUT_TECHNOLOGY_HDMI;
    MonitorInfo.ConnectorIndex = ConnectorIndex;
    MonitorInfo.MonitorDescription.Size = sizeof(MonitorInfo.MonitorDescription);
    MonitorInfo.MonitorDescription.Type = IDDCX_MONITOR_DESCRIPTION_TYPE_EDID;
    if (Param->MonitorEDID >= ARRAYSIZE(s_SampleMonitors))
    {
        MonitorInfo.MonitorDescription.DataSize = 0;
        MonitorInfo.MonitorDescription.pData = nullptr;
    }
    else
    {
        MonitorInfo.MonitorDescription.DataSize = IndirectSampleMonitor::szEdidBlock;
        MonitorInfo.MonitorDescription.pData = const_cast<BYTE*>(s_SampleMonitors[Param->MonitorEDID].pEdidBlock);
    }
    MonitorInfo.MonitorContainerId = Param->ContainerId;

    IDARG_IN_MONITORCREATE MonitorCreate = {};
    MonitorCreate.ObjectAttributes = &Attr;
    MonitorCreate.pMonitorInfo = &MonitorInfo;

    IDARG_OUT_MONITORCREATE MonitorCreateOut = {};
    Status = IddCxMonitorCreate(m_Adapter, &MonitorCreate, &MonitorCreateOut);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }

    auto* pMonitorContextWrapper = WdfObjectGet_IndirectMonitorContextWrapper(MonitorCreateOut.MonitorObject);
    pMonitorContextWrapper->pContext = new (std::nothrow) IndirectMonitorContext(MonitorCreateOut.MonitorObject);
    if (!pMonitorContextWrapper->pContext)
    {
        WdfObjectDelete(reinterpret_cast<WDFOBJECT>(MonitorCreateOut.MonitorObject));
        return DESKPEER_IDD_STATUS_MONITOR_OOM;
    }

    IDARG_OUT_MONITORARRIVAL ArrivalOut = {};
    Status = IddCxMonitorArrival(MonitorCreateOut.MonitorObject, &ArrivalOut);
    if (NT_SUCCESS(Status))
    {
        m_Monitors[ConnectorIndex] = MonitorCreateOut.MonitorObject;
    }
    else
    {
        WdfObjectDelete(reinterpret_cast<WDFOBJECT>(MonitorCreateOut.MonitorObject));
    }
    return Status;
}

NTSTATUS IndirectDeviceContext::PlugOutMonitor(_In_ const DeskPeerCtlPlugOut* Param)
{
    if (!Param)
    {
        return DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM;
    }

    SrwExclusiveGuard guard(&m_Lock);
    const UINT ConnectorIndex = Param->ConnectorIndex;
    NTSTATUS Status = CheckIndex(ConnectorIndex);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }
    if (m_Monitors[ConnectorIndex] == nullptr)
    {
        return DESKPEER_IDD_STATUS_MONITOR_NOT_EXISTS;
    }

    Status = IddCxMonitorDeparture(m_Monitors[ConnectorIndex]);
    if (NT_SUCCESS(Status))
    {
        m_Monitors[ConnectorIndex] = nullptr;
    }
    return Status;
}

NTSTATUS IndirectDeviceContext::UpdateMonitorModes(_In_ const DeskPeerCtlMonitorModes* Param, size_t BufferSize)
{
    if (!Param || BufferSize < sizeof(DeskPeerCtlMonitorModes))
    {
        return DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM;
    }

    const UINT ModeCount = Param->ModeCount;
    if (ModeCount == 0 || ModeCount > DESKPEER_IDD_MAX_MODES)
    {
        return DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM;
    }
    const size_t RequiredBytes = offsetof(DeskPeerCtlMonitorModes, Modes) + static_cast<size_t>(ModeCount) * sizeof(DeskPeerMonitorMode);
    if (BufferSize < RequiredBytes)
    {
        return DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM;
    }

    SrwExclusiveGuard guard(&m_Lock);
    const UINT ConnectorIndex = Param->ConnectorIndex;
    NTSTATUS Status = CheckIndex(ConnectorIndex);
    if (!NT_SUCCESS(Status))
    {
        return Status;
    }
    if (m_Monitors[ConnectorIndex] == nullptr)
    {
        return DESKPEER_IDD_STATUS_MONITOR_NOT_EXISTS;
    }

    IDDCX_TARGET_MODE targetModes[DESKPEER_IDD_MAX_MODES] = {};
    for (UINT i = 0; i < ModeCount; ++i)
    {
        const DWORD w = Param->Modes[i].Width;
        const DWORD h = Param->Modes[i].Height;
        const DWORD s = Param->Modes[i].Sync;
        if (w < 640 || w > 7680 || h < 480 || h > 4320 || s < 24 || s > 240)
        {
            return DESKPEER_IDD_STATUS_MONITOR_INVALID_PARAM;
        }
        targetModes[i] = CreateIddCxTargetMode(w, h, s);
    }

    IDARG_IN_UPDATEMODES UpdateModes = {};
    UpdateModes.Reason = IDDCX_UPDATE_REASON_OTHER;
    UpdateModes.TargetModeCount = ModeCount;
    UpdateModes.pTargetModes = targetModes;
    return IddCxMonitorUpdateModes(m_Monitors[ConnectorIndex], &UpdateModes);
}

IndirectMonitorContext::IndirectMonitorContext(_In_ IDDCX_MONITOR Monitor)
    : m_Monitor(Monitor)
{
}

IndirectMonitorContext::~IndirectMonitorContext()
{
    m_ProcessingThread.reset();
}

void IndirectMonitorContext::AssignSwapChain(IDDCX_SWAPCHAIN SwapChain, LUID RenderAdapter, HANDLE NewFrameEvent)
{
    m_ProcessingThread.reset();

    unique_ptr<Direct3DDevice> Device(new (std::nothrow) Direct3DDevice(RenderAdapter));
    if (!Device || FAILED(Device->Init()))
    {
        WdfObjectDelete(reinterpret_cast<WDFOBJECT>(SwapChain));
        return;
    }

    auto* processor = new (std::nothrow) SwapChainProcessor(SwapChain, move(Device), NewFrameEvent);
    if (!processor)
    {
        WdfObjectDelete(reinterpret_cast<WDFOBJECT>(SwapChain));
        return;
    }
    m_ProcessingThread.reset(processor);
}

void IndirectMonitorContext::UnassignSwapChain()
{
    m_ProcessingThread.reset();
}

_Use_decl_annotations_
VOID DeskPeerIddIoDeviceControl(WDFDEVICE Device, WDFREQUEST Request, size_t OutputBufferLength, size_t InputBufferLength, ULONG IoControlCode)
{
    UNREFERENCED_PARAMETER(OutputBufferLength);
    UNREFERENCED_PARAMETER(InputBufferLength);

    NTSTATUS Status = STATUS_SUCCESS;
    PVOID Buffer = nullptr;
    size_t BufSize = 0;
    auto* pContextWrapper = WdfObjectGet_IndirectDeviceContextWrapper(Device);
    if (!pContextWrapper || !pContextWrapper->pContext)
    {
        WdfRequestComplete(Request, STATUS_INVALID_DEVICE_STATE);
        return;
    }

    switch (IoControlCode)
    {
    case IOCTL_DESKPEER_IDD_PLUG_IN:
        Status = WdfRequestRetrieveInputBuffer(Request, sizeof(DeskPeerCtlPlugIn), &Buffer, &BufSize);
        if (NT_SUCCESS(Status))
        {
            Status = pContextWrapper->pContext->PlugInMonitor(static_cast<const DeskPeerCtlPlugIn*>(Buffer));
        }
        break;
    case IOCTL_DESKPEER_IDD_PLUG_OUT:
        Status = WdfRequestRetrieveInputBuffer(Request, sizeof(DeskPeerCtlPlugOut), &Buffer, &BufSize);
        if (NT_SUCCESS(Status))
        {
            Status = pContextWrapper->pContext->PlugOutMonitor(static_cast<const DeskPeerCtlPlugOut*>(Buffer));
        }
        break;
    case IOCTL_DESKPEER_IDD_UPDATE_MONITOR_MODE:
        Status = WdfRequestRetrieveInputBuffer(Request, sizeof(DeskPeerCtlMonitorModes), &Buffer, &BufSize);
        if (NT_SUCCESS(Status))
        {
            Status = pContextWrapper->pContext->UpdateMonitorModes(static_cast<const DeskPeerCtlMonitorModes*>(Buffer), BufSize);
        }
        break;
    default:
        Status = STATUS_NOT_IMPLEMENTED;
        break;
    }

    WdfRequestComplete(Request, Status);
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddAdapterInitFinished(IDDCX_ADAPTER AdapterObject, const IDARG_IN_ADAPTER_INIT_FINISHED* pInArgs)
{
    if (!pInArgs)
    {
        return STATUS_SUCCESS;
    }
    IndirectDeviceContext* devCtx = nullptr;
    {
        SrwExclusiveGuard initGuard(&s_AdapterInitLock);
        auto* pAdapterCtx = WdfObjectGet_IndirectAdapterContextWrapper(AdapterObject);
        if (pAdapterCtx)
        {
            pAdapterCtx->InitFinished = true;
            pAdapterCtx->InitStatus = pInArgs->AdapterInitStatus;
            devCtx = pAdapterCtx->pContext;
        }
    }
    if (devCtx)
    {
        devCtx->SetAdapterInitStatus(pInArgs->AdapterInitStatus);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddAdapterCommitModes(IDDCX_ADAPTER AdapterObject, const IDARG_IN_COMMITMODES* pInArgs)
{
    UNREFERENCED_PARAMETER(AdapterObject);
    UNREFERENCED_PARAMETER(pInArgs);
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddParseMonitorDescription(const IDARG_IN_PARSEMONITORDESCRIPTION* pInArgs, IDARG_OUT_PARSEMONITORDESCRIPTION* pOutArgs)
{
    if (pInArgs->MonitorDescription.DataSize != IndirectSampleMonitor::szEdidBlock || pInArgs->MonitorDescription.pData == nullptr)
    {
        return STATUS_INVALID_PARAMETER;
    }

    const DWORD commonCount = ARRAYSIZE(s_CommonModes);
    for (DWORD idx = 0; idx < ARRAYSIZE(s_SampleMonitors); idx++)
    {
        if (memcmp(pInArgs->MonitorDescription.pData, s_SampleMonitors[idx].pEdidBlock, IndirectSampleMonitor::szEdidBlock) == 0)
        {
            const auto& preferred = s_SampleMonitors[idx].pModeList[s_SampleMonitors[idx].ulPreferredModeIdx];
            pOutArgs->MonitorModeBufferOutputCount = commonCount;
            if (pInArgs->MonitorModeBufferInputCount < commonCount)
            {
                return (pInArgs->MonitorModeBufferInputCount > 0) ? STATUS_BUFFER_TOO_SMALL : STATUS_SUCCESS;
            }

            DWORD preferredIdx = 0;
            for (DWORD modeIdx = 0; modeIdx < commonCount; modeIdx++)
            {
                const bool isPreferred =
                    s_CommonModes[modeIdx].Width == preferred.Width &&
                    s_CommonModes[modeIdx].Height == preferred.Height &&
                    s_CommonModes[modeIdx].VSync == preferred.VSync;
                if (isPreferred)
                {
                    preferredIdx = modeIdx;
                }
                pInArgs->pMonitorModes[modeIdx] = CreateIddCxMonitorMode(
                    s_CommonModes[modeIdx].Width,
                    s_CommonModes[modeIdx].Height,
                    s_CommonModes[modeIdx].VSync,
                    isPreferred ? IDDCX_MONITOR_MODE_ORIGIN_MONITORDESCRIPTOR : IDDCX_MONITOR_MODE_ORIGIN_DRIVER);
            }
            pOutArgs->PreferredMonitorModeIdx = preferredIdx;
            return STATUS_SUCCESS;
        }
    }

    return STATUS_INVALID_PARAMETER;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddMonitorGetDefaultModes(IDDCX_MONITOR MonitorObject, const IDARG_IN_GETDEFAULTDESCRIPTIONMODES* pInArgs, IDARG_OUT_GETDEFAULTDESCRIPTIONMODES* pOutArgs)
{
    UNREFERENCED_PARAMETER(MonitorObject);

    const DWORD count = ARRAYSIZE(s_CommonModes);
    pOutArgs->DefaultMonitorModeBufferOutputCount = count;
    if (pInArgs->DefaultMonitorModeBufferInputCount == 0)
    {
        return STATUS_SUCCESS;
    }
    if (pInArgs->DefaultMonitorModeBufferInputCount < count)
    {
        return STATUS_BUFFER_TOO_SMALL;
    }

    for (DWORD modeIdx = 0; modeIdx < count; modeIdx++)
    {
        pInArgs->pDefaultMonitorModes[modeIdx] = CreateIddCxMonitorMode(
            s_CommonModes[modeIdx].Width,
            s_CommonModes[modeIdx].Height,
            s_CommonModes[modeIdx].VSync,
            IDDCX_MONITOR_MODE_ORIGIN_DRIVER);
    }
    pOutArgs->PreferredMonitorModeIdx = 0;
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddMonitorQueryModes(IDDCX_MONITOR MonitorObject, const IDARG_IN_QUERYTARGETMODES* pInArgs, IDARG_OUT_QUERYTARGETMODES* pOutArgs)
{
    UNREFERENCED_PARAMETER(MonitorObject);

    const UINT count = ARRAYSIZE(s_CommonModes);
    pOutArgs->TargetModeBufferOutputCount = count;
    if (pInArgs->TargetModeBufferInputCount == 0)
    {
        return STATUS_SUCCESS;
    }
    if (pInArgs->TargetModeBufferInputCount < count)
    {
        return STATUS_BUFFER_TOO_SMALL;
    }

    for (UINT modeIdx = 0; modeIdx < count; modeIdx++)
    {
        pInArgs->pTargetModes[modeIdx] = CreateIddCxTargetMode(
            s_CommonModes[modeIdx].Width,
            s_CommonModes[modeIdx].Height,
            s_CommonModes[modeIdx].VSync);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddMonitorAssignSwapChain(IDDCX_MONITOR MonitorObject, const IDARG_IN_SETSWAPCHAIN* pInArgs)
{
    auto* pMonitorContextWrapper = WdfObjectGet_IndirectMonitorContextWrapper(MonitorObject);
    if (pMonitorContextWrapper && pMonitorContextWrapper->pContext && pInArgs)
    {
        pMonitorContextWrapper->pContext->AssignSwapChain(pInArgs->hSwapChain, pInArgs->RenderAdapterLuid, pInArgs->hNextSurfaceAvailable);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS DeskPeerIddMonitorUnassignSwapChain(IDDCX_MONITOR MonitorObject)
{
    auto* pMonitorContextWrapper = WdfObjectGet_IndirectMonitorContextWrapper(MonitorObject);
    if (pMonitorContextWrapper && pMonitorContextWrapper->pContext)
    {
        pMonitorContextWrapper->pContext->UnassignSwapChain();
    }
    return STATUS_SUCCESS;
}
