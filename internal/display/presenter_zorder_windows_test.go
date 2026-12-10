//go:build windows

package display

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsPresenterZOrderSetPosAndSetVisibleParams(t *testing.T) {
	posAfter, posFlags := presenterSetPosParams()
	if posAfter != hwndTop {
		t.Fatalf("SetPos hwndAfter = %v, want HWND_TOP (%v)", posAfter, hwndTop)
	}
	if posFlags&swpNoZOrder != 0 {
		t.Fatalf("SetPos flags 0x%x must not include SWP_NOZORDER", posFlags)
	}
	if posFlags&swpNoActivate == 0 || posFlags&swpAsyncWindowPos == 0 {
		t.Fatalf("SetPos flags 0x%x must include SWP_NOACTIVATE | SWP_ASYNCWINDOWPOS", posFlags)
	}

	showAfter, showFlags := presenterSetVisibleParams(true)
	if showAfter != hwndTop {
		t.Fatalf("SetVisible(true) hwndAfter = %v, want HWND_TOP (%v)", showAfter, hwndTop)
	}
	if showFlags&swpNoZOrder != 0 {
		t.Fatalf("SetVisible(true) flags 0x%x must not include SWP_NOZORDER", showFlags)
	}
	wantShow := swpNoMove | swpNoSize | swpNoActivate | swpShowWindow | swpAsyncWindowPos
	if showFlags != wantShow {
		t.Fatalf("SetVisible(true) flags = 0x%x, want 0x%x", showFlags, wantShow)
	}

	_, hideFlags := presenterSetVisibleParams(false)
	if hideFlags&swpHideWindow == 0 || hideFlags&swpShowWindow != 0 {
		t.Fatalf("SetVisible(false) flags = 0x%x, want SWP_HIDEWINDOW without SWP_SHOWWINDOW", hideFlags)
	}
	if hideFlags&swpNoZOrder == 0 || hideFlags&swpAsyncWindowPos == 0 {
		t.Fatalf("SetVisible(false) flags = 0x%x, want SWP_NOZORDER | SWP_ASYNCWINDOWPOS", hideFlags)
	}
}

func TestResolvePresenterHostHWNDPrefersMyGoSurfaceChild(t *testing.T) {
	if got := resolvePresenterHostHWND(0); got != 0 {
		t.Fatalf("resolvePresenterHostHWND(0) = %v, want 0", got)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	parentCls, err := windows.UTF16PtrFromString("DeskPeerTestParentHost")
	if err != nil {
		t.Fatal(err)
	}
	surfaceCls, err := windows.UTF16PtrFromString("MyGoSurface")
	if err != nil {
		t.Fatal(err)
	}
	register := func(cls *uint16) {
		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   procDefWindowProcW.Addr(),
			HInstance:     hInst,
			LpszClassName: cls,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	}
	register(parentCls)
	register(surfaceCls)

	parentHWND, _, _ := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(parentCls)), 0,
		0, 0, 0, 320, 240, 0, 0, hInst, 0,
	)
	if parentHWND == 0 {
		t.Skip("headless Windows environment cannot create Win32 HWND")
	}
	defer procDestroyWindow.Call(parentHWND)

	// Without a MyGoSurface child, fall back to the parent HWND itself.
	if got := resolvePresenterHostHWND(parentHWND); got != parentHWND {
		t.Fatalf("resolvePresenterHostHWND without MyGoSurface = 0x%x, want parent 0x%x", got, parentHWND)
	}

	surfaceHWND, _, _ := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(surfaceCls)), 0,
		wsChild|wsClipSiblings, 0, 0, 320, 240, parentHWND, 0, hInst, 0,
	)
	if surfaceHWND == 0 {
		t.Fatal("failed to create mock MyGoSurface child window")
	}
	defer procDestroyWindow.Call(surfaceHWND)

	if got := resolvePresenterHostHWND(parentHWND); got != surfaceHWND {
		t.Fatalf("resolvePresenterHostHWND with MyGoSurface = 0x%x, want surface 0x%x", got, surfaceHWND)
	}
}

func TestWindowsPresentSyncParamsNeverDoubleWaitVSync(t *testing.T) {
	if si, flags := windowsPresentSyncParams(true, true); si != 0 || flags != dxgiPresentAllowTearing {
		t.Fatalf("VRR tearing params = (%d, 0x%x), want (0, 0x%x)", si, flags, dxgiPresentAllowTearing)
	}
	if si, flags := windowsPresentSyncParams(true, false); si != 0 || flags != 0 {
		t.Fatalf("non-tearing VRR params = (%d, 0x%x), want (0, 0) to avoid serial double-VSync stall", si, flags)
	}
	if si, flags := windowsPresentSyncParams(false, false); si != 0 || flags != 0 {
		t.Fatalf("standard params = (%d, 0x%x), want (0, 0)", si, flags)
	}
}

func TestUploadTextureBindFlagsKeepRenderTargetForVideoProcessorInput(t *testing.T) {
	cases := []struct {
		name    string
		fmtCode uint32
		want    []uint32
	}{
		{"BGRA", dxgiFormatBGRA8UNorm, []uint32{0x28, 0x20, 0}},
		{"NV12", dxgiFormatNV12, []uint32{0x20, 0x28, 0}},
		{"AYUV", dxgiFormatAYUV, []uint32{0x20, 0}},
	}
	for _, tc := range cases {
		got := d3d11UploadTextureBindFlagsOrder(tc.fmtCode)
		if len(got) != len(tc.want) {
			t.Fatalf("%s BindFlags order = %v, want %v", tc.name, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("%s BindFlags order = %v, want %v", tc.name, got, tc.want)
			}
		}
		if got[0]&d3d11BindRenderTarget == 0 {
			t.Fatalf("%s first BindFlags 0x%x must include D3D11_BIND_RENDER_TARGET (required by CreateVideoProcessorInputView)", tc.name, got[0])
		}
	}
}
