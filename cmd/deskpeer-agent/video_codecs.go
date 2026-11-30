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

type videoCodecSupport struct {
	codecs   []protocol.VideoCodec
	encoders map[protocol.VideoCodec]string
}

var (
	videoCodecSupportOnce sync.Once
	videoCodecSupportData videoCodecSupport
)

func detectVideoCodecSupport() videoCodecSupport {
	videoCodecSupportOnce.Do(func() {
		videoCodecSupportData = loadVideoCodecSupport()
	})
	return videoCodecSupportData
}

func loadVideoCodecSupport() videoCodecSupport {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		return videoCodecSupport{encoders: map[protocol.VideoCodec]string{}}
	}
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		return videoCodecSupport{encoders: map[protocol.VideoCodec]string{}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders").CombinedOutput()
	if err != nil {
		return videoCodecSupport{encoders: map[protocol.VideoCodec]string{}}
	}
	text := string(output)
	support := videoCodecSupport{encoders: map[protocol.VideoCodec]string{}}
	if hasEncoder(text, "libvpx-vp9") {
		support.codecs = append(support.codecs, protocol.VideoCodecVP9)
		support.encoders[protocol.VideoCodecVP9] = "libvpx-vp9"
	}
	if hasEncoder(text, "libvpx") {
		support.codecs = append(support.codecs, protocol.VideoCodecVP8)
		support.encoders[protocol.VideoCodecVP8] = "libvpx"
	}
	for _, name := range []string{"libsvtav1", "libaom-av1", "av1_mf", "av1_nvenc", "av1_qsv"} {
		if hasEncoder(text, name) {
			support.codecs = append(support.codecs, protocol.VideoCodecAV1)
			support.encoders[protocol.VideoCodecAV1] = name
			break
		}
	}
	return support
}

func hasEncoder(output, name string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == name {
			return true
		}
	}
	return false
}

func (a *agent) videoCodecCapabilities() []protocol.VideoCodec {
	return append([]protocol.VideoCodec(nil), detectVideoCodecSupport().codecs...)
}

func (a *agent) videoEncoder(codec protocol.VideoCodec) string {
	return detectVideoCodecSupport().encoders[codec]
}
