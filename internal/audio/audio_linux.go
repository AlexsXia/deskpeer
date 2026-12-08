//go:build linux

package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const linuxCaptureFrameBytes = 48000 * 2 * 2 / 50

type linuxCapture struct{}

func newPlatformCapture() Capture { return linuxCapture{} }

func (linuxCapture) Run(ctxDone <-chan struct{}, source Source, onPCM func(PCM) error) error {
	args := []string{"--format=s16le", "--rate=48000", "--channels=2", "--latency-msec=20"}
	if source == SourceSystem {
		sink, err := defaultPulseSink()
		if err != nil {
			return err
		}
		args = append(args, "--device="+pulseMonitorSource(sink))
	}
	if _, err := exec.LookPath("parec"); err != nil {
		return errors.New("Linux audio capture requires parec (pulseaudio-utils or pipewire-pulse)")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-ctxDone:
			cancel()
		case <-ctx.Done():
		}
	}()
	cmd := exec.CommandContext(ctx, "parec", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr boundedStderr
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start parec: %w", err)
	}

	sequence := uint32(0)
	buffer := make([]byte, linuxCaptureFrameBytes)
	for {
		select {
		case <-ctxDone:
			cancel()
			_ = cmd.Wait()
			return nil
		default:
		}
		n, readErr := io.ReadFull(stdout, buffer)
		if n > 0 && n%(2*2) == 0 {
			sequence++
			if err := onPCM(PCM{
				SampleRate: 48000,
				Channels:   2,
				Sequence:   sequence,
				CapturedAt: time.Now(),
				Data:       append([]byte(nil), buffer[:n]...),
			}); err != nil {
				cancel()
				_ = cmd.Wait()
				return err
			}
		}
		if readErr != nil {
			if ctx.Err() != nil {
				_ = cmd.Wait()
				return nil
			}
			if err := cmd.Wait(); err != nil {
				if msg := stderr.String(); msg != "" {
					return fmt.Errorf("parec: %w: %s", err, msg)
				}
				return fmt.Errorf("parec: %w", err)
			}
			if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
				return nil
			}
			return readErr
		}
	}
}

type linuxPlayer struct {
	mu        sync.Mutex
	queue     chan PCM
	muteReset chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	stopped   chan struct{}
	closed    atomic.Bool
	muted     atomic.Bool
	err       error

	cmd        *exec.Cmd
	stdin      io.WriteCloser
	sampleRate uint32
	channels   uint8
}

func newPlatformPlayer() Player {
	ctx, cancel := context.WithCancel(context.Background())
	p := &linuxPlayer{
		queue:     make(chan PCM, 16),
		muteReset: make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
		stopped:   make(chan struct{}),
	}
	go p.run()
	return p
}

func (p *linuxPlayer) Write(pcm PCM) error {
	if p.closed.Load() || p.muted.Load() {
		return nil
	}
	if err := ValidatePCM(pcm); err != nil {
		return err
	}
	p.mu.Lock()
	err := p.err
	p.mu.Unlock()
	if err != nil {
		return err
	}
	pcm.Data = append([]byte(nil), pcm.Data...)
	select {
	case p.queue <- pcm:
	default:
		select {
		case <-p.queue:
		default:
		}
		select {
		case p.queue <- pcm:
		default:
		}
	}
	return nil
}

func (p *linuxPlayer) SetMuted(muted bool) {
	p.muted.Store(muted)
	if muted {
		drainPCMQueue(p.queue)
		select {
		case p.muteReset <- struct{}{}:
		default:
		}
	}
}

func (p *linuxPlayer) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *linuxPlayer) Close() error {
	if p.closed.Swap(true) {
		<-p.stopped
		return nil
	}
	close(p.done)
	p.mu.Lock()
	stdin := p.stdin
	p.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	<-p.stopped
	p.mu.Lock()
	stdin = p.stdin
	cmd := p.cmd
	p.stdin = nil
	p.cmd = nil
	p.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil {
		doneWait := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(doneWait)
		}()
		select {
		case <-doneWait:
			p.cancel()
		case <-time.After(200 * time.Millisecond):
			p.cancel()
			<-doneWait
		}
	} else {
		p.cancel()
	}
	return p.Err()
}
func (p *linuxPlayer) run() {
	defer close(p.stopped)
	jb := newAudioJitterBuffer()
	var prefillTimer *time.Timer
	var prefillC <-chan time.Time
	stopPrefillTimer := func() {
		if prefillTimer != nil {
			if !prefillTimer.Stop() {
				select {
				case <-prefillTimer.C:
				default:
				}
			}
			prefillC = nil
		}
	}
	armPrefillTimer := func() {
		if prefillTimer == nil {
			prefillTimer = time.NewTimer(audioJitterPrefillFlushTimeout)
		} else {
			stopPrefillTimer()
			prefillTimer.Reset(audioJitterPrefillFlushTimeout)
		}
		prefillC = prefillTimer.C
	}
	defer stopPrefillTimer()

	writeBatch := func(batch []PCM) {
		for _, pkt := range batch {
			if p.muted.Load() || p.closed.Load() {
				jb.Reset()
				return
			}
			if err := p.writePCM(pkt); err != nil {
				p.mu.Lock()
				if p.err == nil {
					p.err = err
				}
				p.mu.Unlock()
				return
			}
		}
	}

	for {
		select {
		case <-p.done:
			return
		case <-p.muteReset:
			stopPrefillTimer()
			drainPCMQueue(p.queue)
			jb.Reset()
		case <-prefillC:
			prefillC = nil
			if p.muted.Load() {
				jb.Reset()
				continue
			}
			writeBatch(jb.FlushPending(time.Now()))
		case pcm := <-p.queue:
			if p.muted.Load() {
				stopPrefillTimer()
				jb.Reset()
				continue
			}
			batch := jb.Push(pcm, time.Now())
			if len(batch) == 0 {
				armPrefillTimer()
				continue
			}
			stopPrefillTimer()
			writeBatch(batch)
		}
	}
}

func (p *linuxPlayer) writePCM(pcm PCM) error {
	p.mu.Lock()
	if p.closed.Load() {
		p.mu.Unlock()
		return nil
	}
	if p.err != nil {
		err := p.err
		p.mu.Unlock()
		return err
	}
	if p.stdin != nil && (p.sampleRate != pcm.SampleRate || p.channels != pcm.Channels) {
		oldStdin := p.stdin
		oldCmd := p.cmd
		p.stdin = nil
		p.cmd = nil
		p.mu.Unlock()
		_ = oldStdin.Close()
		if oldCmd != nil {
			if oldCmd.Process != nil {
				_ = oldCmd.Process.Kill()
			}
			_ = oldCmd.Wait()
		}
		p.mu.Lock()
		if p.closed.Load() {
			p.mu.Unlock()
			return nil
		}
		if p.err != nil {
			err := p.err
			p.mu.Unlock()
			return err
		}
	}
	stdin := p.stdin
	if stdin == nil {
		if _, err := exec.LookPath("paplay"); err != nil {
			p.mu.Unlock()
			return errors.New("Linux audio playback requires paplay (pulseaudio-utils or pipewire-pulse)")
		}
		cmd := exec.CommandContext(p.ctx, "paplay", paPlaybackArgs(pcm.SampleRate, pcm.Channels)...)
		pipe, err := cmd.StdinPipe()
		if err != nil {
			p.mu.Unlock()
			return err
		}
		if err := cmd.Start(); err != nil {
			p.mu.Unlock()
			return fmt.Errorf("start paplay: %w", err)
		}
		p.cmd = cmd
		p.stdin = pipe
		p.sampleRate = pcm.SampleRate
		p.channels = pcm.Channels
		stdin = pipe
	}
	p.mu.Unlock()
	if _, err := stdin.Write(pcm.Data); err != nil {
		return fmt.Errorf("paplay write: %w", err)
	}
	return nil
}
func defaultPulseSink() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "pactl", "get-default-sink").Output(); err == nil {
		if sink := strings.TrimSpace(string(out)); sink != "" {
			return sink, nil
		}
	}
	if _, err := exec.LookPath("pactl"); err != nil {
		return "", errors.New("Linux system audio requires pactl")
	}
	out, err := exec.CommandContext(ctx, "pactl", "info").Output()
	if err != nil {
		return "", fmt.Errorf("pactl info: %w", err)
	}
	if sink := parsePactlDefaultSink(string(out)); sink != "" {
		return sink, nil
	}
	return "", errors.New("could not determine PulseAudio default sink")
}
