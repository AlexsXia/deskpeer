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
	waveMapper           = 0xFFFFFFFF
	whdrDone             = 0x00000001
	gptrAlloc            = 0x0040
	waverrStillPlaying   = 33
	maxPooledWaveBuffers = 6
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
	mem      uintptr
	hdr      *waveHdr
	capBytes int
}

type pcmPlayer struct {
	mu        sync.Mutex
	queue     chan PCM
	muteReset chan struct{}
	done      chan struct{}
	stopped   chan struct{}
	closed    atomic.Bool
	muted     atomic.Bool
	err       error

	handle      uintptr
	format      waveFormatEx
	deviceReady bool
	outstanding []*waveBuffer
	freeBufs    []*waveBuffer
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
		queue:     make(chan PCM, 8),
		muteReset: make(chan struct{}, 1),
		done:      make(chan struct{}),
		stopped:   make(chan struct{}),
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

func (p *pcmPlayer) SetMuted(muted bool) {
	p.muted.Store(muted)
	if muted {
		drainPCMQueue(p.queue)
		select {
		case p.muteReset <- struct{}{}:
		default:
		}
	}
}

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
	jb := newAudioJitterBuffer()
	var ticker *time.Ticker
	var tickC <-chan time.Time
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
	defer func() {
		stopPrefillTimer()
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
		case <-p.muteReset:
			stopPrefillTimer()
			drainPCMQueue(p.queue)
			jb.Reset()
			p.resetActivePlayback()
		case <-prefillC:
			prefillC = nil
			if p.muted.Load() {
				jb.Reset()
				continue
			}
			for _, pkt := range jb.FlushPending(time.Now()) {
				p.prepareDevice(pkt)
			}
		case pcm := <-queueCh:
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
			for _, pkt := range batch {
				p.prepareDevice(pkt)
			}
		case <-tickC:
			p.reap()
			p.pumpWithJitter(jb, armPrefillTimer, stopPrefillTimer)
		}
	}
}

func (p *pcmPlayer) prepareDevice(pcm PCM) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enqueueLocked(pcm)
}

// resetActivePlayback calls waveOutReset and reclaims all queued buffers when
// muting so unmuting never plays stale buffered audio.
func (p *pcmPlayer) resetActivePlayback() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle != 0 && len(p.outstanding) > 0 {
		_, _, _ = procWaveOutReset.Call(p.handle)
		for _, buffer := range p.outstanding {
			p.unprepareAndReleaseLocked(buffer)
		}
		p.outstanding = nil
	}
}

func unprepareHeaderLocked(handle uintptr, buffer *waveBuffer) bool {
	if buffer == nil {
		return false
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
			// Driver still owns the header; do not GlobalFree or reuse memory under its feet.
			buffer.hdr = nil
			buffer.mem = 0
			buffer.capBytes = 0
			return false
		}
	}
	return buffer.mem != 0 && buffer.hdr != nil
}

func unprepareAndFreeLocked(handle uintptr, buffer *waveBuffer) {
	if unprepareHeaderLocked(handle, buffer) {
		freeWaveBuffer(buffer)
	}
}

func (p *pcmPlayer) unprepareAndReleaseLocked(buffer *waveBuffer) {
	if !unprepareHeaderLocked(p.handle, buffer) {
		return
	}
	if len(p.freeBufs) < maxPooledWaveBuffers {
		buffer.hdr.Flags = 0
		buffer.hdr.BytesRecorded = 0
		buffer.hdr.Loops = 0
		buffer.hdr.Next = 0
		buffer.hdr.Reserved = 0
		p.freeBufs = append(p.freeBufs, buffer)
		return
	}
	freeWaveBuffer(buffer)
}

func (p *pcmPlayer) acquireWaveBufferLocked(size int) *waveBuffer {
	for i := len(p.freeBufs) - 1; i >= 0; i-- {
		buf := p.freeBufs[i]
		if buf.capBytes >= size && buf.capBytes <= size*2 {
			p.freeBufs = append(p.freeBufs[:i], p.freeBufs[i+1:]...)
			return buf
		}
	}
	hdrSize := unsafe.Sizeof(waveHdr{})
	totalSize := hdrSize + uintptr(size)
	mem, _, _ := procGlobalAlloc.Call(gptrAlloc, totalSize)
	if mem == 0 {
		return nil
	}
	base := unmanagedPointer(mem)
	return &waveBuffer{
		mem:      mem,
		hdr:      (*waveHdr)(base),
		capBytes: size,
	}
}

func (p *pcmPlayer) freePoolLocked() {
	for _, buffer := range p.freeBufs {
		freeWaveBuffer(buffer)
	}
	p.freeBufs = nil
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
	p.freePoolLocked()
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
	buffer := p.acquireWaveBufferLocked(len(pcm.Data))
	if buffer == nil {
		p.err = errors.New("GlobalAlloc failed")
		return
	}
	base := unmanagedPointer(buffer.mem)
	hdr := buffer.hdr
	dataPtr := unsafe.Add(base, hdrSize)
	copy(unsafe.Slice((*byte)(dataPtr), len(pcm.Data)), pcm.Data)
	hdr.Data = (*byte)(dataPtr)
	hdr.BufferLength = uint32(len(pcm.Data))
	hdr.Flags = 0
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

func (p *pcmPlayer) pumpWithJitter(jb *audioJitterBuffer, armPrefill, stopPrefill func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.outstanding) == 0 && len(p.queue) == 0 && !jb.HasPending() {
		// All submitted waveOut buffers drained with no queued audio -> underrun.
		jb.MarkUnderrun()
		return
	}
	for len(p.outstanding) < 4 {
		select {
		case pcm := <-p.queue:
			if p.muted.Load() {
				stopPrefill()
				jb.Reset()
				return
			}
			batch := jb.Push(pcm, time.Now())
			if len(batch) == 0 {
				armPrefill()
				continue
			}
			stopPrefill()
			for _, pkt := range batch {
				p.enqueueLocked(pkt)
			}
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
			p.unprepareAndReleaseLocked(buffer)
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
	p.freePoolLocked()
	p.outstanding = nil
}
