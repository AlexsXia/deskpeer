package audio

import "time"

const (
	// audioJitterPrefillPackets accumulates 2 packets (40ms at 20ms/packet) on
	// playback start or after an underrun so 10-20ms network jitter does not
	// cause audio clicks/crackles.
	audioJitterPrefillPackets      = 2
	audioJitterPrefillFlushTimeout = 60 * time.Millisecond
	audioJitterUnderrunGap         = 80 * time.Millisecond
)

// audioJitterBuffer implements a lightweight 2-packet (40ms) pre-fill state
// machine shared by darwin, linux, and windows PCM players.
type audioJitterBuffer struct {
	buffering bool
	prefill   []PCM
	lastEmit  time.Time
}

func newAudioJitterBuffer() *audioJitterBuffer {
	return &audioJitterBuffer{
		buffering: true,
		prefill:   make([]PCM, 0, audioJitterPrefillPackets),
	}
}

func (b *audioJitterBuffer) Reset() {
	b.buffering = true
	b.prefill = b.prefill[:0]
	b.lastEmit = time.Time{}
}

func (b *audioJitterBuffer) MarkUnderrun() {
	b.buffering = true
}

func (b *audioJitterBuffer) HasPending() bool {
	return len(b.prefill) > 0
}

func (b *audioJitterBuffer) Push(pcm PCM, now time.Time) []PCM {
	if !b.buffering && !b.lastEmit.IsZero() && now.Sub(b.lastEmit) >= audioJitterUnderrunGap {
		b.buffering = true
	}
	if b.buffering {
		b.prefill = append(b.prefill, pcm)
		if len(b.prefill) < audioJitterPrefillPackets {
			return nil
		}
		out := append([]PCM(nil), b.prefill...)
		b.prefill = b.prefill[:0]
		b.buffering = false
		b.lastEmit = now
		return out
	}
	b.lastEmit = now
	return []PCM{pcm}
}

func (b *audioJitterBuffer) FlushPending(now time.Time) []PCM {
	if len(b.prefill) == 0 {
		return nil
	}
	out := append([]PCM(nil), b.prefill...)
	b.prefill = b.prefill[:0]
	b.buffering = false
	b.lastEmit = now
	return out
}

func drainPCMQueue(q chan PCM) {
	for {
		select {
		case <-q:
		default:
			return
		}
	}
}
