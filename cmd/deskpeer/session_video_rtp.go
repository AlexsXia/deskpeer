package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

const (
	maxY4MWidth  = 8192
	maxY4MHeight = 8192
	maxY4MPixels = 16_777_216
)

func (cs *controllerSession) attachVideoTrack(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
	if track == nil || track.Kind() != webrtc.RTPCodecTypeVideo {
		return
	}
	cs.mu.Lock()
	cs.remoteVideoTrack = track
	cs.videoReceiver = receiver
	cs.mu.Unlock()
	cs.maybeStartVideoDecoder()
}

func (cs *controllerSession) maybeStartVideoDecoder() {
	cs.mu.Lock()
	if cs.closed || cs.videoFallbackPending.Load() || cs.videoDecoderStarted || cs.remoteVideoTrack == nil || cs.videoTransport != "h264-rtp" || cs.videoSettings.Width <= 0 || cs.videoSettings.Height <= 0 {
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
		cs.reportVideoDecoderFailure(generation, tr("H.264 decoding requires ffmpeg on this PC."))
		return
	}
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer", "-flags", "low_delay",
		"-probesize", "32", "-analyzeduration", "0",
		"-max_pixels", fmt.Sprintf("%d", maxY4MPixels),
		"-f", "h264", "-i", "pipe:0",
		"-pix_fmt", "yuv420p", "-f", "yuv4mpegpipe", "pipe:1",
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	mediaexec.ConfigureProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cs.reportVideoDecoderFailure(generation, tr("Could not start the H.264 decoder.")+": "+err.Error())
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		cs.reportVideoDecoderFailure(generation, tr("Could not start the H.264 decoder.")+": "+err.Error())
		return
	}
	stderr := newTailBuffer(16 << 10)
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		cs.reportVideoDecoderFailure(generation, tr("Could not start the H.264 decoder.")+": "+err.Error())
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
		cs.reportVideoDecoderFailure(generation, detail)
	}
}

func (cs *controllerSession) feedVideoRTP(ctx context.Context, track *webrtc.TrackRemote, dst io.Writer) {
	packets := make(chan *rtp.Packet, 256)
	readerDone := make(chan struct{})
	readerCtx, readerCancel := context.WithCancel(ctx)
	go func() {
		defer close(readerDone)
		for {
			packet, _, err := track.ReadRTP()
			if err != nil {
				return
			}
			select {
			case packets <- packet:
			case <-readerCtx.Done():
				return
			}
		}
	}()
	defer func() {
		readerCancel()
		_ = track.SetReadDeadline(time.Now())
		<-readerDone
	}()

	reorderer := newRTPReorderer()
	depacketizer := &codecs.H264Packet{}
	waitingForKeyframe := true
	var timer *time.Timer
	var timerC <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
			timerC = nil
		}
	}
	armTimer := func() {
		if timer == nil {
			timer = time.NewTimer(30 * time.Millisecond)
			timerC = timer.C
		}
	}
	writePackets := func(batch []*rtp.Packet, gap bool) bool {
		if gap {
			depacketizer = &codecs.H264Packet{}
			waitingForKeyframe = true
			cs.requestVideoKeyframe(track)
		}
		for _, packet := range batch {
			if len(packet.Payload) == 0 {
				continue
			}
			if !acceptH264Packet(packet.Payload, &waitingForKeyframe) {
				continue
			}
			nal, err := depacketizer.Unmarshal(packet.Payload)
			if err != nil || len(nal) == 0 {
				if err != nil {
					depacketizer = &codecs.H264Packet{}
					waitingForKeyframe = true
					cs.requestVideoKeyframe(track)
				}
				continue
			}
			if _, err := dst.Write(nal); err != nil {
				return false
			}
		}
		return true
	}
	for {
		select {
		case <-ctx.Done():
			stopTimer()
			return
		case <-readerDone:
			stopTimer()
			return
		case packet := <-packets:
			ready, gap := reorderer.push(packet)
			if len(ready) > 0 && !writePackets(ready, gap) {
				stopTimer()
				return
			}
			if reorderer.hasPending() {
				armTimer()
			} else {
				stopTimer()
			}
		case <-timerC:
			timer = nil
			timerC = nil
			ready, gap := reorderer.flush()
			if len(ready) > 0 && !writePackets(ready, gap) {
				return
			}
			if reorderer.hasPending() {
				armTimer()
			}
		}
	}
}

func (cs *controllerSession) requestVideoKeyframe(track *webrtc.TrackRemote) {
	if track == nil {
		return
	}
	now := time.Now().UnixNano()
	last := cs.lastPLI.Load()
	if now-last < int64(300*time.Millisecond) || !cs.lastPLI.CompareAndSwap(last, now) {
		return
	}
	cs.mu.Lock()
	receiver := cs.videoReceiver
	closed := cs.closed
	cs.mu.Unlock()
	if closed || receiver == nil {
		return
	}
	transport := receiver.Transport()
	if transport == nil {
		return
	}
	go func() {
		_, _ = transport.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(track.SSRC())}})
	}()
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
	if width > maxY4MWidth || height > maxY4MHeight || int64(width)*int64(height) > maxY4MPixels {
		return 0, 0, fmt.Errorf("Y4M frame size %dx%d exceeds the supported limit", width, height)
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
	lastReport := time.Now()
	decodedFrames := 0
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
				cs.captureYUVPreview(frame.image)
				decodedFrames++
				if time.Since(lastReport) >= time.Second {
					fps := decodedFrames
					decodedFrames = 0
					lastReport = time.Now()
					width, height := frame.image.Width, frame.image.Height
					cs.app.update(func() {
						if cs.app.session == cs {
							cs.status = fmt.Sprintf(tr("H.264 stream: %d fps · %dx%d"), fps, width, height)
						}
					})
				}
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

func (cs *controllerSession) restartVideoDecoderForSize(width, height int) {
	cs.videoRestartMu.Lock()
	defer cs.videoRestartMu.Unlock()
	cs.mu.Lock()
	if cs.closed || cs.videoFallbackPending.Load() || cs.videoTransport != "h264-rtp" || cs.videoSettings.Width != width || cs.videoSettings.Height != height {
		cs.mu.Unlock()
		return
	}
	cs.videoDecoderFailures.Store(0)
	cs.mu.Unlock()
	cs.stopVideoDecoder()
	cs.maybeStartVideoDecoder()
}

func (cs *controllerSession) reportVideoDecoderFailure(generation uint64, detail string) {
	if cs.handleVideoDecoderFailure(generation, detail) {
		return
	}
	cs.mu.Lock()
	active := !cs.closed && cs.videoTransport == "h264-rtp" && cs.videoDecoderGeneration == generation
	cs.mu.Unlock()
	if active {
		cs.setVideoStatus(tr("H.264 decoder stopped: ") + detail)
	}
}

func (cs *controllerSession) handleVideoDecoderFailure(generation uint64, detail string) bool {
	cs.mu.Lock()
	if cs.closed || cs.videoDecoderGeneration != generation || cs.videoTransport != "h264-rtp" {
		cs.mu.Unlock()
		return false
	}
	if cs.videoFallbackPending.Load() {
		cs.mu.Unlock()
		return true
	}
	cs.mu.Unlock()

	now := time.Now()
	if lastFailure := cs.videoLastFailureAt.Swap(now.UnixNano()); lastFailure != 0 && now.Sub(time.Unix(0, lastFailure)) >= 30*time.Second {
		cs.videoDecoderFailures.Store(0)
	}
	failures := cs.videoDecoderFailures.Add(1)
	if failures >= 3 {
		if cs.videoFallbackPending.CompareAndSwap(false, true) {
			cs.setVideoStatus(tr("H.264 decoder failed; switching to JPEG fallback"))
			go cs.requestAgentVideoFallback(detail)
		}
		return true
	}
	time.AfterFunc(500*time.Millisecond, cs.maybeStartVideoDecoder)
	return false
}

func (cs *controllerSession) requestAgentVideoFallback(detail string) {
	detail = strings.TrimSpace(detail)
	if len(detail) > 1024 {
		detail = detail[:1024]
	}
	for {
		cs.mu.Lock()
		if cs.closed || cs.videoTransport != "h264-rtp" || !cs.videoFallbackPending.Load() {
			cs.mu.Unlock()
			return
		}
		control := cs.channels.Control
		cs.mu.Unlock()
		if control != nil {
			_ = session.SendControl(control, protocol.ControlMessage{
				Type:    protocol.ControlVideoFallback,
				Message: detail,
			})
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-cs.done:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
