//go:build darwin

package audio

import (
	"bytes"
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

const darwinCaptureFrameBytes = 48000 * 2 * 2 / 50

type darwinCapture struct{}

func newPlatformCapture() Capture { return darwinCapture{} }

func (darwinCapture) Run(ctxDone <-chan struct{}, source Source, onPCM func(PCM) error) error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return errors.New("macOS audio capture requires ffmpeg with AVFoundation support")
	}
	inputSpec, err := darwinAudioInputSpec(source)
	if err != nil {
		return err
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
	cmd := exec.CommandContext(ctx, "ffmpeg", darwinFFmpegCaptureArgs(inputSpec)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}
	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()
	defer func() {
		cancel()
		_ = cmd.Process.Kill()
	}()

	sequence := uint32(0)
	buffer := make([]byte, darwinCaptureFrameBytes)
	for {
		select {
		case <-ctxDone:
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
				return err
			}
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return nil
			}
			select {
			case err := <-waitErr:
				if err != nil {
					return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
				}
			default:
			}
			if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
				return nil
			}
			return readErr
		}
	}
}

type darwinPlayer struct {
	mu      sync.Mutex
	queue   chan PCM
	done    chan struct{}
	stopped chan struct{}
	closed  atomic.Bool
	muted   atomic.Bool
	err     error

	cmd   *exec.Cmd
	stdin io.WriteCloser
}

func newPlatformPlayer() Player {
	p := &darwinPlayer{queue: make(chan PCM, 16), done: make(chan struct{}), stopped: make(chan struct{})}
	go p.run()
	return p
}

func (p *darwinPlayer) Write(pcm PCM) error {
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

func (p *darwinPlayer) SetMuted(muted bool) { p.muted.Store(muted) }

func (p *darwinPlayer) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *darwinPlayer) Close() error {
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
	cmd := p.cmd
	p.mu.Unlock()
	if cmd != nil {
		_ = cmd.Wait()
	}
	return p.Err()
}

func (p *darwinPlayer) run() {
	defer close(p.stopped)
	for {
		select {
		case <-p.done:
			return
		case pcm := <-p.queue:
			if err := p.writePCM(pcm); err != nil {
				p.mu.Lock()
				if p.err == nil {
					p.err = err
				}
				p.mu.Unlock()
			}
		}
	}
}

func (p *darwinPlayer) writePCM(pcm PCM) error {
	p.mu.Lock()
	if p.err != nil {
		err := p.err
		p.mu.Unlock()
		return err
	}
	stdin := p.stdin
	if stdin == nil {
		if _, err := exec.LookPath("ffplay"); err != nil {
			p.mu.Unlock()
			return errors.New("macOS audio playback requires ffplay")
		}
		cmd := exec.Command("ffplay", darwinFFplayArgs(pcm.SampleRate, pcm.Channels)...)
		pipe, err := cmd.StdinPipe()
		if err != nil {
			p.mu.Unlock()
			return err
		}
		if err := cmd.Start(); err != nil {
			p.mu.Unlock()
			return fmt.Errorf("start ffplay: %w", err)
		}
		p.cmd = cmd
		p.stdin = pipe
		stdin = pipe
	}
	p.mu.Unlock()
	if _, err := stdin.Write(pcm.Data); err != nil {
		return fmt.Errorf("ffplay write: %w", err)
	}
	return nil
}
