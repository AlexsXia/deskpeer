//go:build windows

package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

type windowsCapture struct{}

func newPlatformCapture() Capture { return windowsCapture{} }

type waveFormatExtensible struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	Size           uint16
	Samples        uint16
	ChannelMask    uint32
	SubFormat      [16]byte
}

const (
	comSFalse           uintptr = 0x00000001
	comRPCChangedMode   uintptr = 0x80010106
	audclntSBufferEmpty uintptr = 0x08890001
)

func initCOMMultithreaded() (needUninit bool, err error) {
	err = ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED)
	if err == nil {
		return true, nil
	}
	var oleErr *ole.OleError
	if errors.As(err, &oleErr) {
		switch oleErr.Code() {
		case comSFalse:
			return true, nil
		case comRPCChangedMode:
			return false, nil
		}
	}
	return false, err
}

func isBufferEmptyError(err error) bool {
	if err == nil {
		return false
	}
	var oleErr *ole.OleError
	return errors.As(err, &oleErr) && oleErr.Code() == audclntSBufferEmpty
}

func activateAudioClient(endpoint *wca.IMMDevice) (*wca.IAudioClient, error) {
	if endpoint == nil {
		return nil, errors.New("audio endpoint is nil")
	}
	// go-wca@v0.3.0 passes &ctx instead of ctx in IMMDevice::Activate; invoke the COM slot directly with value CLSCTX_ALL.
	var client *wca.IAudioClient
	hr, _, _ := syscall.Syscall6(
		endpoint.VTable().Activate,
		5,
		uintptr(unsafe.Pointer(endpoint)),
		uintptr(unsafe.Pointer(wca.IID_IAudioClient)),
		uintptr(wca.CLSCTX_ALL),
		0,
		uintptr(unsafe.Pointer(&client)),
		0,
	)
	if hr != 0 {
		return nil, ole.NewError(hr)
	}
	if client == nil {
		return nil, errors.New("activated audio client is nil")
	}
	return client, nil
}

func (windowsCapture) Run(ctxDone <-chan struct{}, source Source, onPCM func(PCM) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	needUninit, err := initCOMMultithreaded()
	if err != nil {
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	if needUninit {
		defer ole.CoUninitialize()
	}

	var enumerator *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enumerator); err != nil {
		return fmt.Errorf("audio device enumerator: %w", err)
	}
	defer enumerator.Release()

	flow := uint32(wca.ERender)
	if source == SourceMicrophone {
		flow = wca.ECapture
	}
	var endpoint *wca.IMMDevice
	if err := enumerator.GetDefaultAudioEndpoint(flow, wca.EConsole, &endpoint); err != nil {
		return fmt.Errorf("default audio endpoint: %w", err)
	}
	defer endpoint.Release()

	client, err := activateAudioClient(endpoint)
	if err != nil {
		return fmt.Errorf("activate audio client: %w", err)
	}
	defer client.Release()

	var format *wca.WAVEFORMATEX
	if err := client.GetMixFormat(&format); err != nil {
		return fmt.Errorf("get mix format: %w", err)
	}
	if format == nil {
		return errors.New("audio mix format is nil")
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(format)))
	if format.NChannels == 0 || format.NBlockAlign == 0 {
		return errors.New("audio mix format is invalid")
	}

	flags := uint32(0)
	if source == SourceSystem {
		flags = wca.AUDCLNT_STREAMFLAGS_LOOPBACK
	}
	if err := client.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, flags, 100*10000, 0, format, nil); err != nil {
		return fmt.Errorf("initialize audio client: %w", err)
	}
	var captureClient *wca.IAudioCaptureClient
	if err := client.GetService(wca.IID_IAudioCaptureClient, &captureClient); err != nil {
		return fmt.Errorf("audio capture client: %w", err)
	}
	defer captureClient.Release()
	if err := client.Start(); err != nil {
		return fmt.Errorf("start audio capture: %w", err)
	}
	defer client.Stop()

	info := inspectFormat(format)
	if !info.supported() {
		return errors.New("unsupported WASAPI sample format")
	}
	var sequence uint32
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctxDone:
			return nil
		case <-ticker.C:
		}
		for {
			var frames uint32
			if err := captureClient.GetNextPacketSize(&frames); err != nil {
				if isBufferEmptyError(err) {
					break
				}
				return fmt.Errorf("audio next packet: %w", err)
			}
			if frames == 0 {
				break
			}
			var data *byte
			var bufferFlags uint32
			var devicePosition, qpcPosition uint64
			if err := captureClient.GetBuffer(&data, &frames, &bufferFlags, &devicePosition, &qpcPosition); err != nil {
				if isBufferEmptyError(err) {
					break
				}
				return fmt.Errorf("audio capture buffer: %w", err)
			}
			if frames == 0 || data == nil || bufferFlags&wca.AUDCLNT_BUFFERFLAGS_SILENT != 0 {
				_ = captureClient.ReleaseBuffer(frames)
				continue
			}
			raw := unsafe.Slice(data, int(frames)*int(format.NBlockAlign))
			payload := convertToPCM16(raw, int(frames), format.NChannels, info)
			_ = captureClient.ReleaseBuffer(frames)
			if len(payload) == 0 {
				continue
			}
			outChannels := uint8(format.NChannels)
			if format.NChannels > 2 {
				payload, outChannels = downmixToStereo(payload, format.NChannels)
			}
			if source == SourceSystem && pcmSilent(payload) {
				continue
			}
			sequence++
			if err := onPCM(PCM{
				SampleRate: format.NSamplesPerSec,
				Channels:   outChannels,
				Sequence:   sequence,
				CapturedAt: time.Now(),
				Data:       payload,
			}); err != nil {
				return err
			}
		}
	}
}

type formatInfo struct {
	float bool
	bits  uint16
}

func (f formatInfo) supported() bool {
	if f.float {
		return f.bits == 32
	}
	return f.bits == 16 || f.bits == 24 || f.bits == 32
}

func inspectFormat(format *wca.WAVEFORMATEX) formatInfo {
	if format.WFormatTag == 3 {
		return formatInfo{float: true, bits: format.WBitsPerSample}
	}
	if format.WFormatTag == 1 {
		return formatInfo{bits: format.WBitsPerSample}
	}
	if format.WFormatTag == 65534 && format.CbSize >= 22 {
		ext := (*waveFormatExtensible)(unsafe.Pointer(format))
		subFormat := binary.LittleEndian.Uint32(ext.SubFormat[:4])
		if subFormat == 3 {
			return formatInfo{float: true, bits: format.WBitsPerSample}
		}
		if subFormat == 1 {
			return formatInfo{bits: format.WBitsPerSample}
		}
	}
	return formatInfo{}
}

func convertToPCM16(raw []byte, frames int, channels uint16, info formatInfo) []byte {
	samples := frames * int(channels)
	if samples <= 0 || channels == 0 {
		return nil
	}
	out := make([]byte, samples*2)
	switch {
	case info.float && info.bits == 32:
		if len(raw) < samples*4 {
			return nil
		}
		for i := 0; i < samples; i++ {
			value := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
			if value > 1 {
				value = 1
			} else if value < -1 {
				value = -1
			}
			binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(math.Round(float64(value)*32767))))
		}
	case info.bits == 16:
		if len(raw) < len(out) {
			return nil
		}
		copy(out, raw[:len(out)])
	case info.bits == 24:
		if len(raw) < samples*3 {
			return nil
		}
		for i := 0; i < samples; i++ {
			off := i * 3
			sample24 := int32(int8(raw[off+2]))<<16 | int32(raw[off+1])<<8 | int32(raw[off])
			binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(sample24>>8)))
		}
	case info.bits == 32:
		if len(raw) < samples*4 {
			return nil
		}
		for i := 0; i < samples; i++ {
			value := int32(binary.LittleEndian.Uint32(raw[i*4:]))
			binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(value>>16)))
		}
	default:
		return nil
	}
	return out
}

func downmixToStereo(pcm16 []byte, channels uint16) ([]byte, uint8) {
	if channels <= 2 || len(pcm16) == 0 {
		return pcm16, uint8(channels)
	}
	ch := int(channels)
	frameBytes := ch * 2
	frames := len(pcm16) / frameBytes
	if frames == 0 {
		return nil, 2
	}
	out := make([]byte, frames*4)
	for f := 0; f < frames; f++ {
		base := f * frameBytes
		var leftSum, rightSum int32
		var leftCount, rightCount int32
		for c := 0; c < ch; c++ {
			if c == 3 && ch >= 4 {
				// Skip LFE channel when downmixing 5.1/7.1 to stereo.
				continue
			}
			sample := int32(int16(binary.LittleEndian.Uint16(pcm16[base+c*2:])))
			if c == 2 {
				// Fold center channel evenly into both left and right.
				leftSum += sample / 2
				rightSum += sample / 2
				leftCount++
				rightCount++
				continue
			}
			if c%2 == 0 {
				leftSum += sample
				leftCount++
			} else {
				rightSum += sample
				rightCount++
			}
		}
		if leftCount > 1 {
			leftSum /= leftCount
		}
		if rightCount > 1 {
			rightSum /= rightCount
		}
		binary.LittleEndian.PutUint16(out[f*4:], uint16(clampPCM16(leftSum)))
		binary.LittleEndian.PutUint16(out[f*4+2:], uint16(clampPCM16(rightSum)))
	}
	return out, 2
}

func clampPCM16(v int32) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

func pcmSilent(data []byte) bool {
	var energy uint64
	for i := 0; i+1 < len(data); i += 2 {
		value := int32(int16(binary.LittleEndian.Uint16(data[i:])))
		if value < 0 {
			value = -value
		}
		energy += uint64(value)
	}
	return energy < uint64(len(data)/2)*2
}
