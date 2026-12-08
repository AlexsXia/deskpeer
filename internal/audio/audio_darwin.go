//go:build darwin

package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"syngnat.top/deskpeer/internal/mediaexec"
)

const darwinCaptureFrameBytes = 48000 * 2 * 2 / 50

type darwinCapture struct{}

func newPlatformCapture() Capture { return darwinCapture{} }

func (darwinCapture) Run(ctxDone <-chan struct{}, source Source, onPCM func(PCM) error) error {
	ffmpegPath, err := mediaexec.FindFFmpeg()
	if err != nil {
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
	cmd := exec.CommandContext(ctx, ffmpegPath, darwinFFmpegCaptureArgs(inputSpec)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr boundedStderr
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}

	sequence := uint32(0)
	buffer := make([]byte, darwinCaptureFrameBytes)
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
					return fmt.Errorf("ffmpeg: %w: %s", err, msg)
				}
				return fmt.Errorf("ffmpeg: %w", err)
			}
			if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
				return nil
			}
			return readErr
		}
	}
}

type darwinPlayer struct {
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
	p := &darwinPlayer{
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

func (p *darwinPlayer) SetMuted(muted bool) {
	p.muted.Store(muted)
	if muted {
		drainPCMQueue(p.queue)
		select {
		case p.muteReset <- struct{}{}:
		default:
		}
	}
}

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

func (p *darwinPlayer) run() {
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

func (p *darwinPlayer) writePCM(pcm PCM) error {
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
		ffplayPath, err := findDarwinFFplay()
		if err != nil {
			p.mu.Unlock()
			return err
		}
		cmd := exec.CommandContext(p.ctx, ffplayPath, darwinFFplayArgs(pcm.SampleRate, pcm.Channels)...)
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
		p.sampleRate = pcm.SampleRate
		p.channels = pcm.Channels
		stdin = pipe
	}
	p.mu.Unlock()
	if _, err := stdin.Write(pcm.Data); err != nil {
		// ffplay can exit transiently on CoreAudio route changes; tear down once and retry on a fresh process.
		p.mu.Lock()
		if p.closed.Load() {
			p.mu.Unlock()
			return nil
		}
		if p.stdin == stdin {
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
		}
		if p.closed.Load() {
			p.mu.Unlock()
			return nil
		}
		ffplayPath, findErr := findDarwinFFplay()
		if findErr != nil {
			p.mu.Unlock()
			return findErr
		}
		cmd := exec.CommandContext(p.ctx, ffplayPath, darwinFFplayArgs(pcm.SampleRate, pcm.Channels)...)
		pipe, pipeErr := cmd.StdinPipe()
		if pipeErr != nil {
			p.mu.Unlock()
			return pipeErr
		}
		if startErr := cmd.Start(); startErr != nil {
			p.mu.Unlock()
			return fmt.Errorf("ffplay write (%v); restart failed: %w", err, startErr)
		}
		p.cmd = cmd
		p.stdin = pipe
		p.sampleRate = pcm.SampleRate
		p.channels = pcm.Channels
		p.mu.Unlock()
		if _, retryErr := pipe.Write(pcm.Data); retryErr != nil {
			return fmt.Errorf("ffplay write: %w", retryErr)
		}
	}
	return nil
}

func findDarwinFFplay() (string, error) {
	var candidates []string
	if ffmpegPath, err := mediaexec.FindFFmpeg(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(ffmpegPath), "ffplay"))
	}
	candidates = append(candidates,
		"/opt/homebrew/bin/ffplay",
		"/usr/local/bin/ffplay",
		"/opt/local/bin/ffplay",
	)
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	if path, err := exec.LookPath("ffplay"); err == nil {
		return path, nil
	}
	return "", errors.New("macOS audio playback requires ffplay")
}
