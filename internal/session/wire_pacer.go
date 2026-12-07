package session

import (
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

const (
	videoWirePacerOverheadBytes = 56
	videoWirePacerBurstPackets  = 2
	videoWirePacerMTU           = 1200
	videoWirePacerMinSleep      = time.Millisecond
	videoWirePacerMaxDebt       = 500 * time.Millisecond
)

// videoWireRateLimiter bounds combined outgoing video RTP wire rate (primary
// frames + NACK retransmissions) when a relay wire ceiling is active.
// When rateBps <= 0 (P2P default), the fast path is a single atomic load with
// zero mutex contention or timer allocation.
type videoWireRateLimiter struct {
	rateBps   atomic.Int64
	mu        sync.Mutex
	debtEnd   time.Time
	closeOnce sync.Once
	closed    chan struct{}
}

func newVideoWireRateLimiter() *videoWireRateLimiter {
	return &videoWireRateLimiter{
		closed: make(chan struct{}),
	}
}

func (l *videoWireRateLimiter) SetRateBps(bps int) {
	if l == nil {
		return
	}
	if bps < 0 {
		bps = 0
	}
	l.rateBps.Store(int64(bps))
	if bps == 0 {
		l.mu.Lock()
		l.debtEnd = time.Time{}
		l.mu.Unlock()
	}
}

func (l *videoWireRateLimiter) Close() {
	if l == nil {
		return
	}
	l.closeOnce.Do(func() {
		close(l.closed)
	})
}

func (l *videoWireRateLimiter) schedule(now time.Time, wireBytes int) time.Time {
	if l == nil || wireBytes <= 0 {
		return now
	}
	if l.rateBps.Load() <= 0 {
		return now
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	rateBps := l.rateBps.Load()
	if rateBps <= 0 {
		return now
	}
	if l.debtEnd.Before(now) {
		l.debtEnd = now
	}
	burstBytes := int64(videoWirePacerBurstPackets * (videoWirePacerMTU + videoWirePacerOverheadBytes))
	burstWindow := time.Duration(burstBytes * 8 * int64(time.Second) / rateBps)
	pktDur := time.Duration(int64(wireBytes) * 8 * int64(time.Second) / rateBps)
	sendAt := l.debtEnd.Add(-burstWindow)
	if sendAt.Before(now) {
		sendAt = now
	}
	maxSendAt := now.Add(videoWirePacerMaxDebt)
	if sendAt.After(maxSendAt) {
		sendAt = maxSendAt
	}
	l.debtEnd = l.debtEnd.Add(pktDur)
	maxDebtEnd := maxSendAt.Add(burstWindow)
	if l.debtEnd.After(maxDebtEnd) {
		l.debtEnd = maxDebtEnd
	}
	return sendAt
}

func (l *videoWireRateLimiter) wait(wireBytes int) error {
	if l == nil || l.rateBps.Load() <= 0 || wireBytes <= 0 {
		return nil
	}
	now := time.Now()
	sendAt := l.schedule(now, wireBytes)
	wait := sendAt.Sub(now)
	if wait < videoWirePacerMinSleep {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-l.closed:
		return io.ErrClosedPipe
	case <-timer.C:
		return nil
	}
}

type videoWirePacerFactory struct {
	limiter *videoWireRateLimiter
}

func (f videoWirePacerFactory) NewInterceptor(_ string) (interceptor.Interceptor, error) {
	return &videoWirePacerInterceptor{limiter: f.limiter}, nil
}

// videoWirePacerInterceptor sits below Pion's nack.ResponderInterceptor in
// interceptor.Chain.BindLocalStream so NACK retransmissions share the active
// TURN wire-rate ceiling with primary video packets instead of dumping 25 KB+
// bursts at line rate into coturn's 20 KB token bucket.
type videoWirePacerInterceptor struct {
	interceptor.NoOp
	limiter *videoWireRateLimiter
}

func (p *videoWirePacerInterceptor) BindLocalStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	if p.limiter == nil || info == nil || !strings.HasPrefix(strings.ToLower(info.MimeType), "video/") {
		return writer
	}
	return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		if p.limiter.rateBps.Load() <= 0 {
			return writer.Write(header, payload, attributes)
		}
		wireBytes := header.MarshalSize() + len(payload) + videoWirePacerOverheadBytes
		if err := p.limiter.wait(wireBytes); err != nil {
			return 0, err
		}
		return writer.Write(header, payload, attributes)
	})
}

func (p *videoWirePacerInterceptor) Close() error {
	if p.limiter != nil {
		p.limiter.Close()
	}
	return nil
}
