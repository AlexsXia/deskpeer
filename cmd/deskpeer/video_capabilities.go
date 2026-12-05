package main

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/protocol"
)

var (
	desktopVideoCodecsMu     sync.Mutex
	desktopVideoCodecsLoaded bool
	desktopVideoCodecsList   []protocol.VideoCodec
	desktopHasLibdav1d       bool
	desktopHardwareDevices   map[protocol.VideoCodec]string
)

func desktopVideoCodecs() []protocol.VideoCodec {
	desktopVideoCodecsMu.Lock()
	defer desktopVideoCodecsMu.Unlock()
	if desktopVideoCodecsLoaded {
		return append([]protocol.VideoCodec(nil), desktopVideoCodecsList...)
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		desktopVideoCodecsLoaded = true
		return nil
	}
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		desktopVideoCodecsLoaded = true
		desktopHardwareDevices = nil
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-decoders")
	mediaexec.ConfigureProcess(cmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		desktopVideoCodecsLoaded = true
		desktopHardwareDevices = nil
		return nil
	}
	text := string(output)
	var list []protocol.VideoCodec
	if hasAV1Decoder(text) {
		list = append(list, protocol.VideoCodecAV1)
	}
	if strings.Contains(text, " vp9 ") {
		list = append(list, protocol.VideoCodecVP9)
	}
	if strings.Contains(text, " vp8 ") {
		list = append(list, protocol.VideoCodecVP8)
	}
	desktopVideoCodecsList = list
	desktopHasLibdav1d = strings.Contains(text, " libdav1d ")
	desktopVideoCodecsLoaded = true
	if len(list) == 0 {
		desktopHardwareDevices = nil
		return nil
	}
	hardware := make(map[protocol.VideoCodec]string)
	for _, codec := range list {
		probeCtx, probeCancel := context.WithTimeout(context.Background(), 3*time.Second)
		device := probeDesktopHardwareDecoder(probeCtx, ffmpeg, codec)
		probeCancel()
		if device != "" {
			hardware[codec] = device
		}
	}
	desktopHardwareDevices = hardware
	return append([]protocol.VideoCodec(nil), list...)
}

func desktopHardwareDecodeDevice(codec protocol.VideoCodec) (string, bool) {
	if codec == protocol.VideoCodecAuto {
		return "", false
	}
	_ = desktopVideoCodecs()
	desktopVideoCodecsMu.Lock()
	device, ok := desktopHardwareDevices[codec]
	desktopVideoCodecsMu.Unlock()
	return device, ok && device != ""
}

func probeDesktopHardwareDecoder(ctx context.Context, ffmpeg string, codec protocol.VideoCodec) string {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-h", "decoder="+string(codec))
	mediaexec.ConfigureProcess(cmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return selectDesktopHardwareDeviceForOS(runtime.GOOS, parseSupportedHardwareDevices(string(output)))
}

func parseSupportedHardwareDevices(output string) []string {
	for _, line := range strings.Split(output, "\n") {
		index := strings.Index(line, "Supported hardware devices:")
		if index < 0 {
			continue
		}
		return strings.Fields(line[index+len("Supported hardware devices:"):])
	}
	return nil
}

func selectDesktopHardwareDeviceForOS(goos string, devices []string) string {
	if len(devices) == 0 {
		return ""
	}
	var preferred []string
	switch goos {
	case "windows":
		preferred = []string{"d3d11va", "dxva2"}
	case "darwin":
		preferred = []string{"videotoolbox"}
	case "linux":
		preferred = []string{"vaapi", "vulkan"}
	default:
		preferred = []string{"d3d11va", "dxva2", "videotoolbox", "vaapi", "cuda", "vulkan"}
	}
	for _, want := range preferred {
		for _, got := range devices {
			if strings.EqualFold(strings.TrimSpace(got), want) {
				return want
			}
		}
	}
	return ""
}

func desktopSupportsLibdav1d() bool {
	desktopVideoCodecsMu.Lock()
	loaded := desktopVideoCodecsLoaded
	has := desktopHasLibdav1d
	desktopVideoCodecsMu.Unlock()
	if loaded {
		return has
	}
	_ = desktopVideoCodecs()
	desktopVideoCodecsMu.Lock()
	has = desktopHasLibdav1d
	desktopVideoCodecsMu.Unlock()
	return has
}

func hasAV1Decoder(decoderList string) bool {
	return strings.Contains(decoderList, " libdav1d ") ||
		strings.Contains(decoderList, " libaom-av1 ") ||
		hasHardwareAV1Decoder(decoderList)
}

func hasHardwareAV1Decoder(decoderList string) bool {
	for _, name := range []string{
		" av1_videotoolbox ",
		" av1_d3d11va ",
		" av1_dxva2 ",
		" av1_cuda ",
		" av1_qsv ",
		" av1_vaapi ",
		" av1_vulkan ",
	} {
		if strings.Contains(decoderList, name) {
			return true
		}
	}
	return false
}
