package media

import (
	"fmt"
	"image"
	"strings"
	"sync/atomic"
	"time"
)

const (
	mftEnumFlagSyncMFT  uint32 = 0x00000001
	mftEnumFlagAsyncMFT uint32 = 0x00000002
	mftEnumFlagHardware uint32 = 0x00000004
	mftEnumFlagLocalMFT uint32 = 0x00000010
	mftEnumFlagSort     uint32 = 0x00000040

	d3d11CreateBgraSupport  uintptr = 0x0020
	d3d11CreateVideoSupport uintptr = 0x0800
)

type mfGUIDSpec struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func (g mfGUIDSpec) String() string {
	return fmt.Sprintf(
		"%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		g.Data1, g.Data2, g.Data3,
		g.Data4[0], g.Data4[1], g.Data4[2], g.Data4[3],
		g.Data4[4], g.Data4[5], g.Data4[6], g.Data4[7],
	)
}

var (
	// Windows SDK mfapi.h: MFT_CATEGORY_VIDEO_ENCODER {f79eac7d-e545-4387-bdee-d647d7bde42a}
	mftCategoryVideoEncoderSpec = mfGUIDSpec{Data1: 0xf79eac7d, Data2: 0xe545, Data3: 0x4387, Data4: [8]byte{0xbd, 0xee, 0xd6, 0x47, 0xd7, 0xbd, 0xe4, 0x2a}}
	// Windows SDK mfapi.h: MFT_CATEGORY_VIDEO_DECODER {d6c02d4b-6833-45b4-971a-05a4b04bab91}
	mftCategoryVideoDecoderSpec = mfGUIDSpec{Data1: 0xd6c02d4b, Data2: 0x6833, Data3: 0x45b4, Data4: [8]byte{0x97, 0x1a, 0x05, 0xa4, 0xb0, 0x4b, 0xab, 0x91}}
	// Windows SDK codecapi.h: CODECAPI_AVEncCommonMaxBitRate {9651eae4-39b9-4ebf-85ef-d7f444ec7465}
	codecAPIMaxBitRateSpec = mfGUIDSpec{Data1: 0x9651eae4, Data2: 0x39b9, Data3: 0x4ebf, Data4: [8]byte{0x85, 0xef, 0xd7, 0xf4, 0x44, 0xec, 0x74, 0x65}}
	// Windows SDK codecapi.h: CODECAPI_AVLowLatencyMode {9c27891a-ed7a-40e1-88e8-b22727a024ee}
	codecAPILowLatencyModeSpec = mfGUIDSpec{Data1: 0x9c27891a, Data2: 0xed7a, Data3: 0x40e1, Data4: [8]byte{0x88, 0xe8, 0xb2, 0x27, 0x27, 0xa0, 0x24, 0xee}}
	// Windows SDK codecapi.h: CODECAPI_AVEncMPVDefaultBPictureCount {8d390aac-dc5c-4200-b57f-814d04babab2}
	codecAPIDefaultBPictureCountSpec = mfGUIDSpec{Data1: 0x8d390aac, Data2: 0xdc5c, Data3: 0x4200, Data4: [8]byte{0xb5, 0x7f, 0x81, 0x4d, 0x04, 0xba, 0xba, 0xb2}}
)

// d3d11DecodedTextureBindFlagsOrder returns the ordered D3D11 BindFlags to try
// when allocating a standalone ArraySize=1 decoded frame texture for
// CopySubresourceRegion + CreateVideoProcessorInputView.
//
// ID3D11VideoDevice::CreateVideoProcessorInputView requires the texture to be
// created with D3D11_BIND_RENDER_TARGET (Microsoft D3D11 docs); SHADER_RESOURCE
// is optional and DXGI_FORMAT_AYUV rejects it on most drivers. Try
// RENDER_TARGET first, then RENDER_TARGET|SHADER_RESOURCE for callers that also
// sample the texture, and only fall back to 0 when a driver refuses a
// render-target NV12/AYUV texture (CopySubresourceRegion still works, but the
// VideoProcessor input view may then be rejected).
func d3d11DecodedTextureBindFlagsOrder(dxgiFormat uint32) []uint32 {
	const (
		dxgiFmtAYUV uint32 = 100
		dxgiFmtNV12 uint32 = 103
		bindShader  uint32 = 0x8
		bindRT      uint32 = 0x20
	)
	switch dxgiFormat {
	case dxgiFmtAYUV:
		return []uint32{bindRT, 0}
	case dxgiFmtNV12:
		return []uint32{bindRT, bindRT | bindShader, 0}
	default:
		return []uint32{bindRT | bindShader, bindRT, 0}
	}
}

// d3d11VADecoderEnumFlags returns the MFTEnumEx flags required to discover all
// Windows D3D11VA hardware decoders: built-in sync DXVA MFTs, async vendor HW
// MFTs, and Store-packaged local MFTs (e.g., HEVC Video Extensions).
func d3d11VADecoderEnumFlags() uint32 {
	return mftEnumFlagSyncMFT | mftEnumFlagAsyncMFT | mftEnumFlagHardware | mftEnumFlagLocalMFT | mftEnumFlagSort
}

// d3d11VADecoderUseOutputPrefilter reports whether MFTEnumEx should pre-filter
// by output subtype. For 4:4:4 (AYUV), many HEVC MFTs only advertise NV12 in
// registry metadata and expose AYUV dynamically after SetInputType, so 4:4:4
// omits the MFTEnumEx output filter and verifies AYUV in selectOutputType.
func d3d11VADecoderUseOutputPrefilter(chroma444 bool) bool {
	return !chroma444
}

// d3d11DeviceCreateFlagsOrder returns the ordered D3D11CreateDevice flag sets
// to try: prefer BGRA+VIDEO_SUPPORT for D3D11VA hardware decode, falling back
// to BGRA_SUPPORT alone for drivers/WARP adapters that reject VIDEO_SUPPORT.
func d3d11DeviceCreateFlagsOrder() []uintptr {
	return []uintptr{
		d3d11CreateBgraSupport | d3d11CreateVideoSupport,
		d3d11CreateBgraSupport,
	}
}

// tryMFTCandidates tries every candidate index [0..count) in order and returns
// the first successful result, or an aggregated ErrNativeUnavailable error
// listing every candidate's failure reason.
func tryMFTCandidates[T any](count int, attempt func(idx int) (T, error)) (T, error) {
	var zero T
	if count <= 0 {
		return zero, fmt.Errorf("%w: no MFT candidates enumerated", ErrNativeUnavailable)
	}
	var errs []string
	for i := 0; i < count; i++ {
		res, err := attempt(i)
		if err == nil {
			return res, nil
		}
		errs = append(errs, fmt.Sprintf("mft[%d]: %v", i, err))
	}
	return zero, fmt.Errorf("%w: all %d MFT candidate(s) failed (%s)", ErrNativeUnavailable, count, strings.Join(errs, "; "))
}

// tryMFTCandidatesPreferred tries all preferred candidates first (in original
// order) and falls through to non-preferred candidates if every preferred
// candidate fails.
func tryMFTCandidatesPreferred[T any](count int, isPreferred func(idx int) bool, attempt func(idx int) (T, error)) (T, error) {
	return tryMFTCandidatesLazyPreferred(
		count,
		func(idx int) (int, bool, error) {
			return idx, isPreferred == nil || isPreferred(idx), nil
		},
		func(_ int, cand int) (T, error) {
			return attempt(cand)
		},
		nil,
	)
}

// tryMFTCandidatesLazyPreferred activates at most one candidate at a time:
// Pass 1 probes candidates sequentially; preferred candidates are attempted
// immediately (short-circuiting on the first winner without activating later
// candidates), while non-preferred candidates are released and deferred.
// Pass 2 re-activates deferred candidates only if all preferred candidates fail.
func tryMFTCandidatesLazyPreferred[C any, T any](
	count int,
	activate func(idx int) (cand C, preferred bool, err error),
	attempt func(idx int, cand C) (T, error),
	release func(idx int, cand C),
) (T, error) {
	var zero T
	if count <= 0 {
		return zero, fmt.Errorf("%w: no MFT candidates enumerated", ErrNativeUnavailable)
	}
	var deferred []int
	var errs []string
	for i := 0; i < count; i++ {
		cand, preferred, aerr := activate(i)
		if aerr != nil {
			errs = append(errs, fmt.Sprintf("mft[%d]: %v", i, aerr))
			continue
		}
		if !preferred {
			if release != nil {
				release(i, cand)
			}
			deferred = append(deferred, i)
			continue
		}
		res, err := attempt(i, cand)
		if err == nil {
			return res, nil
		}
		if release != nil {
			release(i, cand)
		}
		errs = append(errs, fmt.Sprintf("mft[%d]: %v", i, err))
	}
	for _, idx := range deferred {
		cand, _, aerr := activate(idx)
		if aerr != nil {
			errs = append(errs, fmt.Sprintf("mft[%d]: %v", idx, aerr))
			continue
		}
		res, err := attempt(idx, cand)
		if err == nil {
			return res, nil
		}
		if release != nil {
			release(idx, cand)
		}
		errs = append(errs, fmt.Sprintf("mft[%d]: %v", idx, err))
	}
	return zero, fmt.Errorf("%w: all %d MFT candidate(s) failed (%s)", ErrNativeUnavailable, count, strings.Join(errs, "; "))
}

// copyNV12ToStaging copies planar NV12 Y and UV planes into a D3D11_USAGE_STAGING
// mapped buffer respecting mapped.RowPitch (Y rows at row*pitch, UV rows at (h+row)*pitch).
func copyNV12ToStaging(dst []byte, pitch, w, h int, yPlane []byte, yStride int, uvPlane []byte, uvStride int) error {
	if w <= 0 || h <= 0 {
		return fmt.Errorf("invalid NV12 dimensions %dx%d", w, h)
	}
	if pitch < w {
		return fmt.Errorf("NV12 staging RowPitch %d < width %d", pitch, w)
	}
	if yStride < w || uvStride < w {
		return fmt.Errorf("NV12 source strides (%d, %d) < width %d", yStride, uvStride, w)
	}
	uvH := (h + 1) / 2
	needDst := pitch * (h + uvH)
	if len(dst) < needDst {
		return fmt.Errorf("NV12 staging buffer too small (%d < %d)", len(dst), needDst)
	}
	if len(yPlane) < (h-1)*yStride+w {
		return fmt.Errorf("NV12 Y plane truncated")
	}
	if uvH > 0 && len(uvPlane) < (uvH-1)*uvStride+w {
		return fmt.Errorf("NV12 UV plane truncated")
	}
	for row := 0; row < h; row++ {
		copy(dst[row*pitch:row*pitch+w], yPlane[row*yStride:row*yStride+w])
	}
	for row := 0; row < uvH; row++ {
		off := (h + row) * pitch
		copy(dst[off:off+w], uvPlane[row*uvStride:row*uvStride+w])
	}
	return nil
}

// mfDXGISurfaceBufferLength computes the fallback contiguous byte length to
// pass to IMFMediaBuffer::SetCurrentLength when IMF2DBuffer::GetContiguousLength
// is unavailable on a DXGI surface buffer.
func mfDXGISurfaceBufferLength(w, h int, format PixelFormat, chroma444 bool) uint32 {
	if w <= 0 || h <= 0 {
		return 0
	}
	switch format {
	case PixelFormatNV12:
		uvH := (h + 1) / 2
		return uint32(w * (h + uvH))
	case PixelFormatAYUV, PixelFormatBGRA, PixelFormatRGBA:
		return uint32(w * h * 4)
	default:
		if chroma444 {
			return uint32(w * h * 4)
		}
		uvH := (h + 1) / 2
		return uint32(w * (h + uvH))
	}
}

type mftQueuedPacket struct {
	data       []byte
	pts        time.Duration
	isKeyframe bool
}

// mftOutputQueue preserves drained MFT encoded packets in strict FIFO order so
// early outputs (especially frame-0 IDR with VPS/SPS/PPS) are never dropped or
// overwritten when additional outputs arrive during the same Encode call.
type mftOutputQueue struct {
	items []mftQueuedPacket
}

func (q *mftOutputQueue) Push(data []byte, pts time.Duration, isKey bool) {
	if len(data) == 0 {
		return
	}
	q.items = append(q.items, mftQueuedPacket{
		data:       data,
		pts:        pts,
		isKeyframe: isKey,
	})
}

func (q *mftOutputQueue) Pop() (mftQueuedPacket, bool) {
	if len(q.items) == 0 {
		return mftQueuedPacket{}, false
	}
	p := q.items[0]
	q.items[0] = mftQueuedPacket{}
	q.items = q.items[1:]
	if len(q.items) == 0 {
		q.items = q.items[:0]
	}
	return p, true
}

func (q *mftOutputQueue) Len() int {
	return len(q.items)
}

func (q *mftOutputQueue) Reset() {
	clear(q.items)
	q.items = q.items[:0]
}

// classifyD3D11AcquireFrame decides whether an AcquireNextFrame result should
// CopyResource into the persistent bgraTex and whether a frame should be blitted.
//   - Before the first real desktop present (!hasFrame): ignore pre-present /
//     mouse-only acquires (LastPresentTime == 0 && AccumulatedFrames == 0) so
//     bgraTex is never primed with zeroed BGRA(0,0,0,0) -> pure black NV12.
//   - After the first real frame (hasFrame): only CopyResource when
//     LastPresentTime != 0 so cursor-only updates never overwrite bgraTex.
func classifyD3D11AcquireFrame(hasFrame bool, lastPresentTime int64, accumulatedFrames uint32, hideCursor, pointerChanged bool) (shouldCopyDesktop bool, shouldEmit bool) {
	if !hasFrame {
		if lastPresentTime == 0 && accumulatedFrames == 0 {
			return false, false
		}
		return true, true
	}
	if lastPresentTime != 0 {
		return true, true
	}
	return false, !hideCursor && pointerChanged
}

// matchD3D11OutputIndex selects the DXGI output matching target bounds
// (DesktopCoordinates), falling back to origin match, displayIndex, or 0.
func matchD3D11OutputIndex(candidates []image.Rectangle, target image.Rectangle, displayIndex int) int {
	if len(candidates) == 0 {
		return -1
	}
	if !target.Empty() {
		for i, c := range candidates {
			if c == target {
				return i
			}
		}
		for i, c := range candidates {
			if c.Min == target.Min {
				return i
			}
		}
	}
	if displayIndex >= 0 && displayIndex < len(candidates) {
		return displayIndex
	}
	return 0
}

func scaleD3D11CursorDestRect(px, py, cw, ch, srcW, srcH, dstW, dstH int) (left, top, right, bottom int32) {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 || (srcW == dstW && srcH == dstH) {
		return int32(px), int32(py), int32(px + cw), int32(py + ch)
	}
	l := px * dstW / srcW
	t := py * dstH / srcH
	sw := max(1, (cw*dstW+srcW/2)/srcW)
	sh := max(1, (ch*dstH+srcH/2)/srcH)
	return int32(l), int32(t), int32(l + sw), int32(t + sh)
}

func scaleD3D11DirtyRects(rects []DirtyRect, srcW, srcH, dstW, dstH int) []DirtyRect {
	if len(rects) == 0 || srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 || (srcW == dstW && srcH == dstH) {
		return rects
	}
	out := make([]DirtyRect, 0, len(rects))
	for _, r := range rects {
		x0 := int(r.X) * dstW / srcW
		y0 := int(r.Y) * dstH / srcH
		x1 := (int(r.X+r.Width)*dstW + srcW - 1) / srcW
		y1 := (int(r.Y+r.Height)*dstH + srcH - 1) / srcH
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		if x1 > dstW {
			x1 = dstW
		}
		if y1 > dstH {
			y1 = dstH
		}
		if x1 > x0 && y1 > y0 {
			out = append(out, DirtyRect{
				X:      int32(x0),
				Y:      int32(y0),
				Width:  int32(x1 - x0),
				Height: int32(y1 - y0),
			})
		}
	}
	return out
}

// isBGRAPitchedFrameMostlyBlack samples a uniform 16x16 grid across a pitched
// BGRA buffer (matching capture.IsBGRAFrameMostlyBlack, allowing 1 non-black
// sample for a cursor hit).
func isBGRAPitchedFrameMostlyBlack(buf []byte, pitch, width, height int) bool {
	if width <= 0 || height <= 0 || pitch < width*4 {
		return false
	}
	if len(buf) < (height-1)*pitch+width*4 {
		return false
	}
	const grid = 16
	samples := 0
	black := 0
	for gy := 0; gy < grid; gy++ {
		y := (gy*height + height/2) / grid
		if y >= height {
			y = height - 1
		}
		rowOff := y * pitch
		for gx := 0; gx < grid; gx++ {
			x := (gx*width + width/2) / grid
			if x >= width {
				x = width - 1
			}
			off := rowOff + x*4
			if buf[off] <= 8 && buf[off+1] <= 8 && buf[off+2] <= 8 {
				black++
			}
			samples++
		}
	}
	return samples > 0 && black >= samples-1
}

// IsSurfaceMostlyBlack samples a CPU-backed FrameSurface (BGRA, NV12, or AYUV)
// on a uniform 16x16 grid and reports whether the frame is near pure black.
func IsSurfaceMostlyBlack(surf FrameSurface) (bool, bool) {
	if surf == nil {
		return false, false
	}
	planes, strides, ok := surf.CPUPlanes()
	if !ok || len(planes) == 0 || len(strides) == 0 {
		return false, false
	}
	w, h := surf.Size()
	if w <= 0 || h <= 0 {
		return false, false
	}
	switch surf.Format() {
	case PixelFormatBGRA, PixelFormatRGBA:
		return isBGRAPitchedFrameMostlyBlack(planes[0], strides[0], w, h), true
	case PixelFormatNV12:
		pitch := strides[0]
		if pitch < w || len(planes[0]) < (h-1)*pitch+w {
			return false, false
		}
		const grid = 16
		samples := 0
		black := 0
		for gy := 0; gy < grid; gy++ {
			y := (gy*h + h/2) / grid
			if y >= h {
				y = h - 1
			}
			rowOff := y * pitch
			for gx := 0; gx < grid; gx++ {
				x := (gx*w + w/2) / grid
				if x >= w {
					x = w - 1
				}
				if planes[0][rowOff+x] <= 20 {
					black++
				}
				samples++
			}
		}
		return samples > 0 && black >= samples-1, true
	case PixelFormatAYUV:
		pitch := strides[0]
		if pitch < w*4 || len(planes[0]) < (h-1)*pitch+w*4 {
			return false, false
		}
		const grid = 16
		samples := 0
		black := 0
		for gy := 0; gy < grid; gy++ {
			y := (gy*h + h/2) / grid
			if y >= h {
				y = h - 1
			}
			rowOff := y * pitch
			for gx := 0; gx < grid; gx++ {
				x := (gx*w + w/2) / grid
				if x >= w {
					x = w - 1
				}
				// AYUV byte layout: [V, U, Y, A]
				if planes[0][rowOff+x*4+2] <= 20 {
					black++
				}
				samples++
			}
		}
		return samples > 0 && black >= samples-1, true
	default:
		return false, false
	}
}

const (
	mfAsyncPollYieldSpins       = 8
	mfAsyncPollSleep            = 500 * time.Microsecond
	mfAsyncNeedInputOutputGrace = time.Millisecond
	d3d11DecodedPoolSize        = 8

	dxgiVendorIDNVIDIA    uint32 = 0x10DE
	dxgiAdapterFlagSoft   uint32 = 2 // DXGI_ADAPTER_FLAG_SOFTWARE
	nvencBufFmtNV12Policy uint32 = 0x00000001
	nvencBufFmtARGBPolicy uint32 = 0x01000000
	nvencBufFmtAYUVPolicy uint32 = 0x04000000
)

type dxgiAdapterInfo struct {
	VendorID             uint32
	DedicatedVideoMemory uint64
	Flags                uint32
}

// selectNVENCDXGIAdapterIndex chooses the best hardware NVIDIA DXGI adapter on
// multi-GPU / Optimus systems (e.g. Intel/AMD iGPU on Adapter 0 + NVIDIA RTX
// dGPU on Adapter 1), ignoring software adapters and preferring the highest
// dedicated VRAM when multiple NVIDIA GPUs exist.
func selectNVENCDXGIAdapterIndex(adapters []dxgiAdapterInfo) int {
	bestIdx := -1
	var bestVRAM uint64
	for i, a := range adapters {
		if a.Flags&dxgiAdapterFlagSoft != 0 {
			continue
		}
		if a.VendorID != dxgiVendorIDNVIDIA {
			continue
		}
		if bestIdx < 0 || a.DedicatedVideoMemory > bestVRAM {
			bestIdx = i
			bestVRAM = a.DedicatedVideoMemory
		}
	}
	return bestIdx
}

// nvencBufferFormatCandidates returns the ordered NVENC DirectX input buffer
// formats to try during session initialization. For 4:4:4 it tries AYUV first
// (matching D3D11CaptureStream's VideoProcessorBlt output) and falls back to
// ARGB (BGRA8) when a GPU/driver only advertises RGB 4:4:4 input.
func nvencBufferFormatCandidates(chroma444 bool) []uint32 {
	return nvencBufferFormatCandidatesForSession(chroma444, false)
}

// nvencBufferFormatCandidatesForSession chooses NVENC buffer format order:
// when preferBGRA is true on 4:4:4 (cross-adapter Optimus CPU upload from DXGI),
// try ARGB (DXGI_FORMAT_B8G8R8A8_UNORM) first so NVENC performs RGB->YUV444
// in hardware with zero CPU color conversion.
func nvencBufferFormatCandidatesForSession(chroma444, preferBGRA bool) []uint32 {
	if !chroma444 {
		return []uint32{nvencBufFmtNV12Policy}
	}
	if preferBGRA {
		return []uint32{nvencBufFmtARGBPolicy, nvencBufFmtAYUVPolicy}
	}
	return []uint32{nvencBufFmtAYUVPolicy, nvencBufFmtARGBPolicy}
}

// nvencRegisterBufferFormat validates that an incoming FrameSurface format is
// compatible with the NVENC session's initialized BufferFormat.
func nvencRegisterBufferFormat(sessionBufFmt uint32, pf PixelFormat) (uint32, bool) {
	switch sessionBufFmt {
	case nvencBufFmtARGBPolicy:
		if pf == PixelFormatBGRA {
			return nvencBufFmtARGBPolicy, true
		}
	case nvencBufFmtAYUVPolicy:
		if pf == PixelFormatAYUV {
			return nvencBufFmtAYUVPolicy, true
		}
	case nvencBufFmtNV12Policy:
		if pf == PixelFormatNV12 {
			return nvencBufFmtNV12Policy, true
		}
	}
	return 0, false
}

// nvencPreferredCPUFormat maps an initialized NVENC BufferFormat to the CPU
// PixelFormat expected on fallback upload paths.
func nvencPreferredCPUFormat(sessionBufFmt uint32) PixelFormat {
	switch sessionBufFmt {
	case nvencBufFmtARGBPolicy:
		return PixelFormatBGRA
	case nvencBufFmtAYUVPolicy:
		return PixelFormatAYUV
	default:
		return PixelFormatNV12
	}
}

// mfAsyncPollBackoff returns the sleep interval for polling an async Media
// Foundation MFT. It yields briefly first so sub-millisecond hardware decode
// completions return immediately without waiting on an OS timer tick, then
// sleeps 500us (paired with timeBeginPeriod(1) on Windows) to avoid busy spin.
func mfAsyncPollBackoff(iter int) time.Duration {
	if iter < mfAsyncPollYieldSpins {
		return 0
	}
	return mfAsyncPollSleep
}

// d3d11VideoProcessorFPS normalizes the target stream FPS for
// D3D11_VIDEO_PROCESSOR_CONTENT_DESC instead of hardcoding 60fps.
func d3d11VideoProcessorFPS(fps int) uint32 {
	if fps <= 0 {
		return 60
	}
	if fps > 240 {
		return 240
	}
	return uint32(fps)
}

// isTransientD3D11CaptureHRESULT reports whether a DXGI DuplicateOutput or
// AcquireNextFrame HRESULT represents a transient lock-screen, secure-desktop,
// or powered-off display state (ErrScreenLocked) rather than permanent hardware
// unavailability.
func isTransientD3D11CaptureHRESULT(op string, hr uint32) bool {
	switch hr {
	case 0x80070005, // E_ACCESSDENIED (Winlogon / secure desktop)
		0x887A0022, // DXGI_ERROR_NOT_CURRENTLY_AVAILABLE (display off / unavailable)
		0x887A0026, // DXGI_ERROR_ACCESS_LOST (desktop switch)
		0x887A0028: // DXGI_ERROR_SESSION_DISCONNECTED
		return true
	case 0x887A0001: // DXGI_ERROR_INVALID_CALL during desktop switch before ACCESS_LOST
		return op == "AcquireNextFrame"
	default:
		return false
	}
}

type decodedPoolSlot[T any] struct {
	item  T
	inUse atomic.Bool
}

// decodedSlotPool manages a fixed-size ring of reusable GPU textures (or test
// resources) keyed by dimensions and format. Callers retain their own reference
// while a slot is checked out so Clear/Close is safe even with surfaces in flight.
type decodedSlotPool[T any] struct {
	slots []decodedPoolSlot[T]
	w     uint32
	h     uint32
	fmt   uint32
	next  int
}

func (p *decodedSlotPool[T]) ensure(w, h, fmt uint32, size int, alloc func() (T, error), release func(T)) error {
	if size <= 0 || w == 0 || h == 0 {
		return nil
	}
	if len(p.slots) == size && p.w == w && p.h == h && p.fmt == fmt {
		return nil
	}
	p.clear(release)
	slots := make([]decodedPoolSlot[T], size)
	for i := range slots {
		item, err := alloc()
		if err != nil {
			for j := 0; j < i; j++ {
				if release != nil {
					release(slots[j].item)
				}
			}
			return err
		}
		slots[i].item = item
	}
	p.slots = slots
	p.w = w
	p.h = h
	p.fmt = fmt
	p.next = 0
	return nil
}

func (p *decodedSlotPool[T]) acquire() (T, func(), bool) {
	var zero T
	n := len(p.slots)
	if n == 0 {
		return zero, nil, false
	}
	for i := 0; i < n; i++ {
		idx := (p.next + i) % n
		slot := &p.slots[idx]
		if slot.inUse.CompareAndSwap(false, true) {
			p.next = (idx + 1) % n
			return slot.item, func() { slot.inUse.Store(false) }, true
		}
	}
	return zero, nil, false
}

func (p *decodedSlotPool[T]) clear(release func(T)) {
	for i := range p.slots {
		if release != nil {
			release(p.slots[i].item)
		}
	}
	p.slots = nil
	p.w = 0
	p.h = 0
	p.fmt = 0
	p.next = 0
}
