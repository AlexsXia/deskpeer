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
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-decoders")
	mediaexec.ConfigureProcess(cmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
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
	if len(list) > 0 {
		desktopVideoCodecsList = list
		desktopHasLibdav1d = strings.Contains(text, " libdav1d ")
		desktopVideoCodecsLoaded = true
	}
	return append([]protocol.VideoCodec(nil), list...)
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
