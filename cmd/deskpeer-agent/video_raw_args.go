//go:build windows || darwin || linux

package main

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"

	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/protocol"
)

func videoRawStdinArgs(
	inputPixelFormat string,
	srcWidth, srcHeight int,
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
) []string {
	return videoRawStdinArgsWithChroma(inputPixelFormat, srcWidth, srcHeight, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, false)
}

func videoRawStdinArgsWithChroma(
	inputPixelFormat string,
	srcWidth, srcHeight int,
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
	chroma444 bool,
) []string {
	return videoRawStdinArgsWithRelayCap(inputPixelFormat, srcWidth, srcHeight, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, 0, chroma444)
}

func videoRawStdinArgsWithRelayCap(
	inputPixelFormat string,
	srcWidth, srcHeight int,
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps, relayNodeMaxKbps int,
	chroma444 bool,
) []string {
	if srcWidth <= 0 {
		srcWidth = width
	}
	if srcHeight <= 0 {
		srcHeight = height
	}
	bitrate := effectiveVideoBitrateForFPSWithRelayCap(width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps)
	targetPixFmt := videoCapturePixelFormatWithChroma(encoder, chroma444)
	vf := videoScaleFilter(srcWidth, srcHeight, width, height, inputPixelFormat, targetPixFmt)

	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats",
		"-fflags", "nobuffer",
	}
	if encoder != "libsvtav1" {
		args = append(args, "-use_wallclock_as_timestamps", "1")
	}
	args = append(args,
		"-f", "rawvideo",
		"-pixel_format", inputPixelFormat,
		"-video_size", fmt.Sprintf("%dx%d", srcWidth, srcHeight),
		"-framerate", strconv.Itoa(max(fps, 1)),
		"-i", "pipe:0",
		"-an",
		"-vf", vf,
	)
	args = append(args, videoCaptureFPSArgs(encoder, fps)...)
	return append(args, videoEncoderArgsWithChroma(codec, encoder, bitrate, fps, chroma444)...)
}

func videoY4MStdinArgs(
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
) []string {
	return videoY4MStdinArgsWithChroma(codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, false)
}

func videoY4MStdinArgsWithChroma(
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
	chroma444 bool,
) []string {
	return videoY4MStdinArgsWithRelayCap(codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, 0, chroma444)
}

func videoY4MStdinArgsWithRelayCap(
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps, relayNodeMaxKbps int,
	chroma444 bool,
) []string {
	bitrate := effectiveVideoBitrateForFPSWithRelayCap(width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps)
	targetPixFmt := videoCapturePixelFormatWithChroma(encoder, chroma444)
	vf := fmt.Sprintf("scale=%d:%d:flags=lanczos+accurate_rnd+full_chroma_int:out_color_matrix=bt709,format=%s", width, height, targetPixFmt)
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats",
		"-fflags", "nobuffer",
	}
	if encoder != "libsvtav1" {
		args = append(args, "-use_wallclock_as_timestamps", "1")
	}
	args = append(args,
		"-f", "yuv4mpegpipe",
		"-i", "pipe:0",
		"-an",
		"-vf", vf,
	)
	args = append(args, videoCaptureFPSArgs(encoder, fps)...)
	return append(args, videoEncoderArgsWithChroma(codec, encoder, bitrate, fps, chroma444)...)
}

type rawPipeCaptureProcess struct {
	cmd      *exec.Cmd
	stdout   io.ReadCloser
	stopOnce sync.Once
	stopFn   func()
	pumpDone chan struct{}
	pumpErr  error
	desktop  string
}

func startRawPipeEncoder(
	ctx context.Context,
	ffmpegPath string,
	args []string,
	stderr io.Writer,
	desktop string,
	pump func(stdin io.WriteCloser) error,
	stopFn func(),
) (captureProcess, error) {
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	mediaexec.ConfigureProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		if stopFn != nil {
			stopFn()
		}
		return nil, fmt.Errorf("open ffmpeg stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		if stopFn != nil {
			stopFn()
		}
		return nil, fmt.Errorf("open ffmpeg stdout: %w", err)
	}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		if stopFn != nil {
			stopFn()
		}
		return nil, err
	}
	pumpDone := make(chan struct{})
	proc := &rawPipeCaptureProcess{
		cmd:      cmd,
		stdout:   stdout,
		stopFn:   stopFn,
		pumpDone: pumpDone,
		desktop:  desktop,
	}
	go func() {
		defer close(pumpDone)
		defer func() { _ = stdin.Close() }()
		if pump != nil {
			proc.pumpErr = pump(stdin)
		}
	}()
	return proc, nil
}

func (p *rawPipeCaptureProcess) Stdout() io.ReadCloser { return p.stdout }
func (p *rawPipeCaptureProcess) Desktop() string       { return p.desktop }

func (p *rawPipeCaptureProcess) Wait() error {
	p.stopOnce.Do(func() {
		if p.stopFn != nil {
			p.stopFn()
		}
	})
	if p.pumpDone != nil {
		<-p.pumpDone
	}
	waitErr := p.cmd.Wait()
	if waitErr == nil && p.pumpErr != nil {
		return p.pumpErr
	}
	if waitErr != nil && p.pumpErr != nil {
		return fmt.Errorf("%w (capture pump: %w)", waitErr, p.pumpErr)
	}
	return waitErr
}
