//go:build windows

package audio

import (
	"errors"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	waveMapper = 0xFFFFFFFF
	whdrDone   = 0x00000001
)

type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	Size           uint16
}

type waveHdr struct {
	Data          *byte
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

type waveBuffer struct {
	data []byte
	hdr  waveHdr
}

type pcmPlayer struct {
	mu      sync.Mutex
	queue   chan PCM
	done    chan struct{}
	stopped chan struct{}
	closed  atomic.Bool
	muted   atomic.Bool
	err     error

	handle      uintptr
	format      waveFormatEx
	deviceReady bool
	outstanding []*waveBuffer
}

var (
	winmm                = syscall.NewLazyDLL("winmm.dll")
	procWaveOutOpen      = winmm.NewProc("waveOutOpen")
	procWaveOutClose     = winmm.NewProc("waveOutClose")
	procWaveOutPrepare   = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepare = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite     = winmm.NewProc("waveOutWrite")
	procWaveOutReset     = winmm.NewProc("waveOutReset")
)

func newPlatformPlayer() Player {
	p := &pcmPlayer{
		queue:   make(chan PCM, 16),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	go p.run()
	return p
}

func (p *pcmPlayer) Write(pcm PCM) error {
	if p.closed.Load() {
		return errors.New("audio player is closed")
	}
	if p.muted.Load() {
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
		return nil
	default:
		select {
		case <-p.queue:
		default:
		}
		select {
		case p.queue <- pcm:
		default:
		}
		return nil
	}
}

func (p *pcmPlayer) SetMuted(muted bool) { p.muted.Store(muted) }

func (p *pcmPlayer) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *pcmPlayer) Close() error {
	if p.closed.Swap(true) {
		<-p.stopped
		return nil
	}
	close(p.done)
	<-p.stopped
	return p.Err()
}

func (p *pcmPlayer) run() {
	defer close(p.stopped)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var queueCh <-chan PCM
		p.mu.Lock()
		if p.err == nil && len(p.outstanding) < 4 {
			queueCh = p.queue
		}
		p.mu.Unlock()
		select {
		case <-p.done:
			p.shutdown()
			return
		case pcm := <-queueCh:
			p.prepareDevice(pcm)
		case <-ticker.C:
			p.reap()
			p.pump()
		}
	}
}

func (p *pcmPlayer) prepareDevice(pcm PCM) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enqueueLocked(pcm)
}

func (p *pcmPlayer) enqueueLocked(pcm PCM) {
	if p.err != nil {
		return
	}
	if p.deviceReady {
		if pcm.SampleRate != p.format.SamplesPerSec || pcm.Channels != uint8(p.format.Channels) {
			return
		}
		p.pendingLocked(pcm)
		return
	}
	format := waveFormatEx{
		FormatTag:     1,
		Channels:      uint16(pcm.Channels),
		SamplesPerSec: pcm.SampleRate,
		BlockAlign:    uint16(pcm.Channels) * 2,
		BitsPerSample: 16,
	}
	format.AvgBytesPerSec = format.SamplesPerSec * uint32(format.BlockAlign)
	var handle uintptr
	result, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&handle)),
		uintptr(waveMapper),
		uintptr(unsafe.Pointer(&format)),
		0, 0, 0,
	)
	if result != 0 {
		p.err = errors.New("waveOutOpen failed")
		return
	}
	p.handle = handle
	p.format = format
	p.deviceReady = true
	p.pendingLocked(pcm)
}

func (p *pcmPlayer) pendingLocked(pcm PCM) {
	if len(p.outstanding) >= 4 {
		return
	}
	data := append([]byte(nil), pcm.Data...)
	buffer := &waveBuffer{data: data}
	buffer.hdr.Data = &buffer.data[0]
	buffer.hdr.BufferLength = uint32(len(buffer.data))
	if result, _, _ := procWaveOutPrepare.Call(p.handle, uintptr(unsafe.Pointer(&buffer.hdr)), unsafe.Sizeof(buffer.hdr)); result != 0 {
		p.err = errors.New("waveOutPrepareHeader failed")
		return
	}
	if result, _, _ := procWaveOutWrite.Call(p.handle, uintptr(unsafe.Pointer(&buffer.hdr)), unsafe.Sizeof(buffer.hdr)); result != 0 {
		_, _, _ = procWaveOutUnprepare.Call(p.handle, uintptr(unsafe.Pointer(&buffer.hdr)), unsafe.Sizeof(buffer.hdr))
		p.err = errors.New("waveOutWrite failed")
		return
	}
	p.outstanding = append(p.outstanding, buffer)
}

func (p *pcmPlayer) pump() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.outstanding) < 4 {
		select {
		case pcm := <-p.queue:
			p.enqueueLocked(pcm)
		default:
			return
		}
	}
}

func (p *pcmPlayer) reap() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.outstanding) == 0 {
		return
	}
	kept := p.outstanding[:0]
	for _, buffer := range p.outstanding {
		if buffer.hdr.Flags&whdrDone != 0 {
			_, _, _ = procWaveOutUnprepare.Call(p.handle, uintptr(unsafe.Pointer(&buffer.hdr)), unsafe.Sizeof(buffer.hdr))
			continue
		}
		kept = append(kept, buffer)
	}
	p.outstanding = kept
}

func (p *pcmPlayer) shutdown() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle != 0 {
		_, _, _ = procWaveOutReset.Call(p.handle)
		for _, buffer := range p.outstanding {
			_, _, _ = procWaveOutUnprepare.Call(p.handle, uintptr(unsafe.Pointer(&buffer.hdr)), unsafe.Sizeof(buffer.hdr))
		}
		_, _, _ = procWaveOutClose.Call(p.handle)
		p.handle = 0
	}
	p.outstanding = nil
}
