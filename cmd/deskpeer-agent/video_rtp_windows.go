//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/h264stream"
	"syngnat.top/deskpeer/internal/mediaexec"
)

func (s *liveSession) rtpVideoLoop(ctx context.Context) error {
	if s.videoTrack == nil || s.ffmpegPath == "" {
		return errors.New("H264 RTP is not configured")
	}
	if s.videoPacketizer == nil {
		s.videoPacketizer = h264stream.NewPacketizer(60)
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		select {
		case <-s.videoFallback:
			return errVideoFallbackRequested
		default:
		}
		for {
			select {
			case <-s.videoChanged:
				continue
			default:
			}
			break
		}
		monitor, ok := s.currentMonitor()
		if !ok {
			return errors.New("no monitor is available for H264 capture")
		}
		settings := s.currentVideoSettings()
		relay := s.relayTransport.Load()
		fileActive := s.fileTransferActive()
		width, height := videoFrameSize(settings, relay)
		fps := effectiveH264FPS(settings.FPS, width, height, relay)
		if fileActive {
			fps = min(fps, 15)
		}
		scale := int(s.videoBitrateScale.Load())
		if scale <= 0 {
			scale = 100
		}
		s.videoPacketizer.SetFPS(fps)
		s.sendVideoPolicy()

		args := h264CaptureArgs(monitor, width, height, fps, relay, fileActive, scale)
		procCtx, cancel := context.WithCancel(ctx)
		cmd := exec.CommandContext(procCtx, s.ffmpegPath, args...)
		mediaexec.ConfigureProcess(cmd)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			cancel()
			return fmt.Errorf("open ffmpeg stdout: %w", err)
		}
		stderr := &limitedLogBuffer{limit: 16 << 10}
		cmd.Stderr = stderr
		if err := cmd.Start(); err != nil {
			cancel()
			return fmt.Errorf("start H264 encoder: %w", err)
		}
		s.agent.log.Info("H264 encoder started", "path", s.ffmpegPath, "width", width, "height", height, "fps", fps, "relay", relay, "file_active", fileActive)

		done := make(chan error, 1)
		readerDone := make(chan struct{})
		go func() {
			defer close(readerDone)
			reader := h264stream.NewAccessUnitReader(stdout)
			for {
				accessUnit, err := reader.ReadAccessUnit()
				if err != nil {
					if errors.Is(err, io.EOF) {
						done <- nil
					} else {
						done <- err
					}
					return
				}
				for _, packet := range s.videoPacketizer.Packetize(accessUnit) {
					if err := s.videoTrack.WriteRTP(packet); err != nil {
						done <- err
						return
					}
				}
			}
		}()

		select {
		case <-ctx.Done():
			cancel()
			<-readerDone
			_ = cmd.Wait()
			return nil
		case <-s.videoChanged:
			cancel()
			// The old reader shares the packetizer with the next encoder.
			// Let it leave before changing the frame rate or restarting.
			<-readerDone
			_ = cmd.Wait()
			continue
		case <-s.videoFallback:
			cancel()
			<-readerDone
			_ = cmd.Wait()
			return errVideoFallbackRequested
		case err := <-done:
			cancel()
			<-readerDone
			waitErr := cmd.Wait()
			if ctx.Err() != nil {
				return nil
			}
			if err == nil {
				err = waitErr
			}
			if err != nil {
				return fmt.Errorf("H264 encoder stopped: %w; %s", err, stderr.String())
			}
			return errors.New("H264 encoder exited without an error")
		}
	}
}

func h264CaptureArgs(monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	captureWidth := monitor.Bounds.Dx()
	captureHeight := monitor.Bounds.Dy()
	bitrate := scaledH264Bitrate(h264Bitrate(width, height, relay, fileActive), scale)
	maxRate := bitrate * 6 / 5
	return []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "gdigrab",
		"-framerate", strconv.Itoa(fps),
		"-draw_mouse", "1",
		"-offset_x", strconv.Itoa(monitor.Bounds.Min.X),
		"-offset_y", strconv.Itoa(monitor.Bounds.Min.Y),
		"-video_size", fmt.Sprintf("%dx%d", captureWidth, captureHeight),
		"-i", "desktop",
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bicubic,format=nv12", width, height),
		"-c:v", "h264_mf",
		"-hw_encoding", "1",
		"-scenario", "display_remoting",
		"-rate_control", "pc_vbr",
		"-quality", "80",
		"-b:v", strconv.Itoa(bitrate),
		"-maxrate", strconv.Itoa(maxRate),
		"-bufsize", strconv.Itoa(bitrate / 2),
		"-g", strconv.Itoa(max(fps, 1)),
		"-keyint_min", strconv.Itoa(max(fps, 1)),
		"-bf", "0",
		"-pix_fmt", "nv12",
		"-flush_packets", "1",
		"-f", "h264",
		"pipe:1",
	}
}

type limitedLogBuffer struct {
	mu    sync.Mutex
	limit int
	buf   bytes.Buffer
}

func (b *limitedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if b.limit > 0 {
		if len(p) > b.limit {
			p = p[:b.limit]
		}
		if b.buf.Len()+len(p) > b.limit {
			trim := b.buf.Len() + len(p) - b.limit
			data := b.buf.Bytes()
			if trim >= len(data) {
				b.buf.Reset()
			} else {
				copy(data, data[trim:])
				b.buf.Truncate(len(data) - trim)
			}
		}
	}
	_, _ = b.buf.Write(p)
	return n, nil
}

func (b *limitedLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
