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
	if srcWidth <= 0 {
		srcWidth = width
	}
	if srcHeight <= 0 {
		srcHeight = height
	}
	bitrate := effectiveVideoBitrate(width, height, relay, fileActive, scale, maxBitrateKbps)
	targetPixFmt := videoCapturePixelFormat(encoder)

	var vf string
	if srcWidth == width && srcHeight == height {
		if inputPixelFormat == targetPixFmt {
			vf = "format=" + targetPixFmt
		} else if inputPixelFormat == "nv12" {
			vf = fmt.Sprintf("scale=in_color_matrix=bt709:out_color_matrix=bt709,format=%s", targetPixFmt)
		} else {
			vf = fmt.Sprintf("scale=out_color_matrix=bt709,format=%s", targetPixFmt)
		}
	} else if inputPixelFormat == "nv12" {
		vf = fmt.Sprintf("scale=%d:%d:flags=bilinear:in_color_matrix=bt709:out_color_matrix=bt709,format=%s", width, height, targetPixFmt)
	} else {
		vf = fmt.Sprintf("scale=%d:%d:flags=bilinear:out_color_matrix=bt709,format=%s", width, height, targetPixFmt)
	}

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
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}

func videoY4MStdinArgs(
	codec protocol.VideoCodec,
	encoder string,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
) []string {
	bitrate := effectiveVideoBitrate(width, height, relay, fileActive, scale, maxBitrateKbps)
	targetPixFmt := videoCapturePixelFormat(encoder)
	vf := fmt.Sprintf("scale=%d:%d:flags=bilinear:out_color_matrix=bt709,format=%s", width, height, targetPixFmt)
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
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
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
