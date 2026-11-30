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
	desktopVideoCodecsOnce sync.Once
	desktopVideoCodecsList []protocol.VideoCodec
)

func desktopVideoCodecs() []protocol.VideoCodec {
	desktopVideoCodecsOnce.Do(func() {
		if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
			return
		}
		ffmpeg, err := mediaexec.FindFFmpeg()
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-decoders").CombinedOutput()
		if err != nil {
			return
		}
		text := string(output)
		if strings.Contains(text, " vp9 ") {
			desktopVideoCodecsList = append(desktopVideoCodecsList, protocol.VideoCodecVP9)
		}
		if strings.Contains(text, " vp8 ") {
			desktopVideoCodecsList = append(desktopVideoCodecsList, protocol.VideoCodecVP8)
		}
		if strings.Contains(text, " av1 ") {
			desktopVideoCodecsList = append(desktopVideoCodecsList, protocol.VideoCodecAV1)
		}
	})
	return append([]protocol.VideoCodec(nil), desktopVideoCodecsList...)
}
