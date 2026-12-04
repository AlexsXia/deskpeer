//go:build windows

package audio

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	waveMapper         = 0xFFFFFFFF
	whdrDone           = 0x00000001
	gptrAlloc          = 0x0040
	waverrStillPlaying = 33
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
	mem uintptr
	hdr *waveHdr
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
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	winmm                = syscall.NewLazyDLL("winmm.dll")
	procWaveOutOpen      = winmm.NewProc("waveOutOpen")
	procWaveOutClose     = winmm.NewProc("waveOutClose")
	procWaveOutPrepare   = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepare = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite     = winmm.NewProc("waveOutWrite")
	procWaveOutReset     = winmm.NewProc("waveOutReset")
)

func unmanagedPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func freeWaveBuffer(buffer *waveBuffer) {
	if buffer != nil && buffer.mem != 0 {
		_, _, _ = procGlobalFree.Call(buffer.mem)
		buffer.mem = 0
		buffer.hdr = nil
	}
}

func newPlatformPlayer() Player {
	p := &pcmPlayer{
		queue:   make(chan PCM, 6),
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
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(p.stopped)
	var ticker *time.Ticker
	var tickC <-chan time.Time
	defer func() {
		if ticker != nil {
			ticker.Stop()
		}
	}()
	for {
		var queueCh <-chan PCM
		p.mu.Lock()
		if p.err == nil && len(p.outstanding) < 4 {
			queueCh = p.queue
		}
		needTicker := len(p.outstanding) > 0
		p.mu.Unlock()
		if needTicker && ticker == nil {
			ticker = time.NewTicker(5 * time.Millisecond)
			tickC = ticker.C
		} else if !needTicker && ticker != nil {
			ticker.Stop()
			ticker = nil
			tickC = nil
		}
		select {
		case <-p.done:
			p.shutdown()
			return
		case pcm := <-queueCh:
			p.prepareDevice(pcm)
		case <-tickC:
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

func unprepareAndFreeLocked(handle uintptr, buffer *waveBuffer) {
	if buffer == nil {
		return
	}
	if buffer.hdr != nil && handle != 0 {
		var ret uintptr
		for attempt := 0; attempt < 25; attempt++ {
			ret, _, _ = procWaveOutUnprepare.Call(handle, buffer.mem, unsafe.Sizeof(waveHdr{}))
			if ret != waverrStillPlaying {
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
		if ret != 0 {
			// Driver still owns the header; do not GlobalFree memory under its feet.
			buffer.hdr = nil
			buffer.mem = 0
			return
		}
	}
	freeWaveBuffer(buffer)
}

func (p *pcmPlayer) resetDeviceLocked() {
	if p.handle != 0 {
		_, _, _ = procWaveOutReset.Call(p.handle)
		for _, buffer := range p.outstanding {
			unprepareAndFreeLocked(p.handle, buffer)
		}
		_, _, _ = procWaveOutClose.Call(p.handle)
		p.handle = 0
	} else {
		for _, buffer := range p.outstanding {
			freeWaveBuffer(buffer)
		}
	}
	p.outstanding = nil
	p.deviceReady = false
}

func (p *pcmPlayer) enqueueLocked(pcm PCM) {
	if p.err != nil {
		return
	}
	if p.deviceReady {
		if pcm.SampleRate == p.format.SamplesPerSec && pcm.Channels == uint8(p.format.Channels) {
			p.pendingLocked(pcm)
			return
		}
		p.resetDeviceLocked()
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
	if len(p.outstanding) >= 4 || len(pcm.Data) == 0 {
		return
	}
	hdrSize := unsafe.Sizeof(waveHdr{})
	totalSize := hdrSize + uintptr(len(pcm.Data))
	mem, _, _ := procGlobalAlloc.Call(gptrAlloc, totalSize)
	if mem == 0 {
		p.err = errors.New("GlobalAlloc failed")
		return
	}
	base := unmanagedPointer(mem)
	hdr := (*waveHdr)(base)
	dataPtr := unsafe.Add(base, hdrSize)
	copy(unsafe.Slice((*byte)(dataPtr), len(pcm.Data)), pcm.Data)
	hdr.Data = (*byte)(dataPtr)
	hdr.BufferLength = uint32(len(pcm.Data))
	buffer := &waveBuffer{mem: mem, hdr: hdr}
	hdrPtr := uintptr(base)
	if result, _, _ := procWaveOutPrepare.Call(p.handle, hdrPtr, hdrSize); result != 0 {
		freeWaveBuffer(buffer)
		p.err = errors.New("waveOutPrepareHeader failed")
		return
	}
	if result, _, _ := procWaveOutWrite.Call(p.handle, hdrPtr, hdrSize); result != 0 {
		_, _, _ = procWaveOutUnprepare.Call(p.handle, hdrPtr, hdrSize)
		freeWaveBuffer(buffer)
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
		if buffer.hdr != nil && atomic.LoadUint32(&buffer.hdr.Flags)&whdrDone != 0 {
			unprepareAndFreeLocked(p.handle, buffer)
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
			unprepareAndFreeLocked(p.handle, buffer)
		}
		_, _, _ = procWaveOutClose.Call(p.handle)
		p.handle = 0
	} else {
		for _, buffer := range p.outstanding {
			freeWaveBuffer(buffer)
		}
	}
	p.outstanding = nil
}
