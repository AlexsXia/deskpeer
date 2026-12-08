//go:build linux && cgo

package media

/*
#cgo linux LDFLAGS: -ldl
#include "linux_vaapi_cgo.h"
*/
import "C"

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

func vaProfileForCodec(codec Codec) (C.int, bool) {
	switch codec {
	case CodecH264:
		return C.DP_VA_PROFILE_H264_HIGH, true
	case CodecHEVC:
		return C.DP_VA_PROFILE_HEVC_MAIN, true
	case CodecAV1:
		return C.DP_VA_PROFILE_AV1_PROFILE0, true
	default:
		return 0, false
	}
}

func isLinuxBackendAllowed(prefer string) bool {
	switch prefer {
	case "", "auto", "vaapi":
		return true
	default:
		return false
	}
}

type vaapiEncoder struct {
	mu          sync.Mutex
	ctx         C.DPVACtx
	cfg         EncoderConfig
	forceIDR    atomic.Bool
	intraPeriod atomic.Int32
	closed      bool
}

func newPlatformVideoEncoder(cfg EncoderConfig) (VideoEncoder, error) {
	if !isLinuxBackendAllowed(cfg.PreferBackend) {
		return nil, ErrNativeUnavailable
	}
	// Full VA-API sequence/picture/slice RBSP parameter packing is not yet
	// wired; fail closed so Route B never advertises a partial Linux encoder.
	return nil, ErrNativeUnavailable
}

func (e *vaapiEncoder) Backend() string { return "vaapi" }

func (e *vaapiEncoder) SetBitrate(bps int64) error {
	if bps <= 0 {
		return fmt.Errorf("invalid bitrate %d", bps)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errEncoderClosed
	}
	if C.dp_va_submit_misc(&e.ctx, C.DP_VA_MISC_RATE_CONTROL, C.uint32_t(bps), 0) != 0 {
		return fmt.Errorf("VA-API SetBitrate failed")
	}
	e.cfg.BitrateBps = bps
	return nil
}

func (e *vaapiEncoder) ForceIDR() error {
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return errEncoderClosed
	}
	e.forceIDR.Store(true)
	return nil
}

func (e *vaapiEncoder) SetIntraRefresh(periodFrames int) error {
	if periodFrames < 0 {
		return fmt.Errorf("invalid intra-refresh period %d", periodFrames)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errEncoderClosed
	}
	e.intraPeriod.Store(int32(periodFrames))
	if C.dp_va_submit_misc(&e.ctx, C.DP_VA_MISC_RIR, C.uint32_t(periodFrames), C.uint32_t(max(periodFrames/4, 1))) != 0 {
		return fmt.Errorf("VA-API SetIntraRefresh failed")
	}
	return nil
}

func (e *vaapiEncoder) Encode(ctx context.Context, frame FrameSurface) (EncodedPacket, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return EncodedPacket{}, err
		}
	}
	if frame == nil {
		return EncodedPacket{}, fmt.Errorf("nil frame surface")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return EncodedPacket{}, errEncoderClosed
	}

	surf := e.ctx.surface_id
	imported := false
	if dmabuf := frame.NativeHandle(); dmabuf != 0 {
		var extSurf C.VASurfaceID
		if C.dp_va_import_dmabuf(&e.ctx, C.uintptr_t(dmabuf), &extSurf) == C.DP_VA_STATUS_SUCCESS {
			surf = extSurf
			imported = true
		}
	}
	if imported {
		defer C.dp_va_destroy_surface(&e.ctx, surf)
	}

	isKey := e.forceIDR.Swap(false)
	forceFlag := C.int(0)
	if isKey {
		forceFlag = 1
	}
	start := time.Now()
	var outBuf *C.uint8_t
	var outLen C.size_t
	rc := C.dp_va_encode_surface(&e.ctx, surf, forceFlag, &outBuf, &outLen)
	if outBuf != nil {
		defer C.free(unsafe.Pointer(outBuf))
	}
	if rc != 0 {
		return EncodedPacket{}, fmt.Errorf("VA-API encode failed: %d", int(rc))
	}
	var data []byte
	if outBuf != nil && outLen > 0 {
		data = C.GoBytes(unsafe.Pointer(outBuf), C.int(outLen))
	}
	return EncodedPacket{
		Data:           data,
		PTS:            frame.Timestamp(),
		IsKeyframe:     isKey,
		EncodeDuration: time.Since(start),
		Release:        func() {},
	}, nil
}

func (e *vaapiEncoder) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	C.dp_va_close(&e.ctx)
	return nil
}

type vaapiDecoder struct {
	mu     sync.Mutex
	ctx    C.DPVACtx
	cfg    DecoderConfig
	closed bool
}

func newPlatformVideoDecoder(cfg DecoderConfig) (VideoDecoder, error) {
	if !isLinuxBackendAllowed(cfg.PreferBackend) {
		return nil, ErrNativeUnavailable
	}
	// Full VA-API VLD slice decoding is not yet wired; fail closed so Route B
	// falls back cleanly to software/FFmpeg codecs (AV1/VP9/VP8).
	return nil, ErrNativeUnavailable
}

func (d *vaapiDecoder) Backend() string { return "vaapi" }

func (d *vaapiDecoder) Decode(ctx context.Context, accessUnit []byte, _ time.Duration, _ bool) ([]DecodedSurface, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if len(accessUnit) == 0 {
		return nil, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, errDecoderClosed
	}
	return nil, nil
}

func (d *vaapiDecoder) Reset() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errDecoderClosed
	}
	return nil
}

func (d *vaapiDecoder) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true
	C.dp_va_close(&d.ctx)
	return nil
}

func queryPlatformDisplayPixelSize(_ int) (int, int, float64, bool) {
	return 0, 0, 1.0, false
}

func isPlatformScreenLocked() bool {
	return false
}
