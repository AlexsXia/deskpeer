package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/mediaexec"
)

func (cs *controllerSession) attachVideoTrack(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
	if track == nil || track.Kind() != webrtc.RTPCodecTypeVideo {
		return
	}
	cs.mu.Lock()
	cs.remoteVideoTrack = track
	cs.mu.Unlock()
	cs.maybeStartVideoDecoder()
}

func (cs *controllerSession) maybeStartVideoDecoder() {
	cs.mu.Lock()
	if cs.videoDecoderStarted || cs.remoteVideoTrack == nil || cs.videoTransport != "h264-rtp" || cs.videoSettings.Width <= 0 || cs.videoSettings.Height <= 0 {
		cs.mu.Unlock()
		return
	}
	track := cs.remoteVideoTrack
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	generation := cs.videoDecoderGeneration + 1
	cs.videoDecoderGeneration = generation
	cs.videoDecoderStarted = true
	cs.videoDecoderCancel = cancel
	cs.videoDecoderDone = done
	cs.mu.Unlock()
	go cs.runVideoDecoder(ctx, cancel, track, generation, done)
}

func (cs *controllerSession) stopVideoDecoder() {
	cs.mu.Lock()
	cancel := cs.videoDecoderCancel
	track := cs.remoteVideoTrack
	done := cs.videoDecoderDone
	cs.videoDecoderGeneration++
	cs.videoDecoderCancel = nil
	cs.videoDecoderDone = nil
	cs.videoDecoderStarted = false
	cs.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if track != nil {
		_ = track.SetReadDeadline(time.Now())
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (cs *controllerSession) runVideoDecoder(ctx context.Context, cancel context.CancelFunc, track *webrtc.TrackRemote, generation uint64, done chan struct{}) {
	unblockCleanup := func() {}
	defer func() {
		unblockCleanup()
		cancel()
		_ = track.SetReadDeadline(time.Time{})
		close(done)
		cs.mu.Lock()
		if cs.videoDecoderGeneration == generation {
			cs.videoDecoderStarted = false
			cs.videoDecoderCancel = nil
			cs.videoDecoderDone = nil
		}
		cs.mu.Unlock()
	}()
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		cs.setVideoStatus(tr("H.264 decoding requires ffmpeg on this PC."))
		return
	}
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer", "-flags", "low_delay",
		"-probesize", "32", "-analyzeduration", "0",
		"-f", "h264", "-i", "pipe:0",
		"-pix_fmt", "yuv420p", "-f", "yuv4mpegpipe", "pipe:1",
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	mediaexec.ConfigureProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cs.setVideoStatus(tr("Could not start the H.264 decoder."))
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		cs.setVideoStatus(tr("Could not start the H.264 decoder."))
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		cs.setVideoStatus(tr("Could not start the H.264 decoder."))
		return
	}
	unblockDone := make(chan struct{})
	stopUnblock := context.AfterFunc(ctx, func() {
		defer close(unblockDone)
		_ = track.SetReadDeadline(time.Now())
		_ = stdin.Close()
		_ = cmd.Process.Kill()
	})
	unblockCleanup = func() {
		if !stopUnblock() {
			<-unblockDone
		}
	}

	feedDone := make(chan struct{})
	go func() {
		defer close(feedDone)
		cs.feedVideoRTP(ctx, track, stdin)
	}()
	err = cs.readY4MFrames(ctx, stdout)
	_ = stdin.Close()
	_ = track.SetReadDeadline(time.Now())
	_ = cmd.Process.Kill()
	waitErr := cmd.Wait()
	<-feedDone
	if ctx.Err() != nil {
		return
	}
	if err == nil && waitErr != nil {
		err = waitErr
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		cs.setVideoStatus(tr("H.264 decoder stopped: ") + detail)
	}
}

func (cs *controllerSession) feedVideoRTP(ctx context.Context, track *webrtc.TrackRemote, dst io.Writer) {
	depacketizer := &codecs.H264Packet{}
	for {
		if err := ctx.Err(); err != nil {
			return
		}
		packet, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		if len(packet.Payload) == 0 {
			continue
		}
		nal, err := depacketizer.Unmarshal(packet.Payload)
		if err != nil || len(nal) == 0 {
			continue
		}
		if _, err := dst.Write(nal); err != nil {
			return
		}
	}
}

type decodedVideoFrame struct {
	image  *ui.YUVImage
	buffer []byte
}

func (cs *controllerSession) readY4MFrames(ctx context.Context, src io.Reader) error {
	reader := bufio.NewReaderSize(src, 1<<20)
	header, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	width, height, err := parseY4MHeader(header)
	if err != nil {
		return err
	}
	chromaWidth, chromaHeight := (width+1)/2, (height+1)/2
	frameSize := width*height + 2*chromaWidth*chromaHeight
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "YUV4MPEG2") {
			width, height, err = parseY4MHeader(line)
			if err != nil {
				return err
			}
			chromaWidth, chromaHeight = (width+1)/2, (height+1)/2
			frameSize = width*height + 2*chromaWidth*chromaHeight
			continue
		}
		if !strings.HasPrefix(line, "FRAME") {
			return fmt.Errorf("unexpected Y4M frame header %q", line)
		}
		var frame []byte
		select {
		case frame = <-cs.videoFree:
		default:
			frame = make([]byte, frameSize)
		}
		if len(frame) != frameSize {
			frame = make([]byte, frameSize)
		}
		if _, err := io.ReadFull(reader, frame); err != nil {
			return err
		}
		ySize := width * height
		cSize := chromaWidth * chromaHeight
		img := &ui.YUVImage{
			Format: ui.I420,
			Width:  width,
			Height: height,
			Planes: [3][]byte{
				frame[:ySize],
				frame[ySize : ySize+cSize],
				frame[ySize+cSize:],
			},
			Strides: [3]int{width, chromaWidth, chromaWidth},
			Matrix:  ui.BT709,
		}
		cs.queueVideoFrame(&decodedVideoFrame{image: img, buffer: frame})
	}
}

func parseY4MHeader(header string) (int, int, error) {
	fields := strings.Fields(strings.TrimSpace(header))
	if len(fields) == 0 || fields[0] != "YUV4MPEG2" {
		return 0, 0, fmt.Errorf("unexpected Y4M header %q", strings.TrimSpace(header))
	}
	width, height := 0, 0
	for _, field := range fields[1:] {
		switch {
		case strings.HasPrefix(field, "W"):
			_, _ = fmt.Sscanf(field, "W%d", &width)
		case strings.HasPrefix(field, "H"):
			_, _ = fmt.Sscanf(field, "H%d", &height)
		}
	}
	if width <= 0 || height <= 0 {
		return 0, 0, fmt.Errorf("Y4M header has no frame size: %q", strings.TrimSpace(header))
	}
	return width, height, nil
}

func (cs *controllerSession) queueVideoFrame(frame *decodedVideoFrame) {
	for {
		select {
		case cs.videoFrames <- frame:
			return
		default:
			select {
			case dropped := <-cs.videoFrames:
				cs.recycleVideoBuffer(dropped)
			default:
			}
		}
	}
}

func (cs *controllerSession) recycleVideoBuffer(frame *decodedVideoFrame) {
	if frame == nil || len(frame.buffer) == 0 {
		return
	}
	select {
	case cs.videoFree <- frame.buffer:
	default:
	}
}

func (cs *controllerSession) videoDisplayLoop() {
	var previous *decodedVideoFrame
	for {
		select {
		case <-cs.done:
			return
		case frame := <-cs.videoFrames:
			if frame == nil {
				continue
			}
			if cs.app.sessionWin == nil {
				cs.recycleVideoBuffer(frame)
				continue
			}
			done := make(chan struct{})
			cs.app.sessionWin.Update(func() {
				if cs.bitmap != nil {
					cs.bitmap.UpdateYUV(frame.image)
				}
				close(done)
			})
			select {
			case <-done:
				// MyGo reads I420 planes until the next UpdateYUV. Keep the
				// frame that is on screen and recycle it after the next
				// upload has replaced it.
				if previous != nil {
					cs.recycleVideoBuffer(previous)
				}
				previous = frame
			case <-cs.done:
				return
			}
		}
	}
}

func (cs *controllerSession) setVideoStatus(message string) {
	cs.app.update(func() {
		if cs.app.session == cs {
			cs.status = message
		}
	})
}
