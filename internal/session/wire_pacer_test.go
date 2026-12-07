package session

import (
	"sync"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

func TestVideoWireRateLimiterZeroCapIsZeroOverheadPassthrough(t *testing.T) {
	limiter := newVideoWireRateLimiter()
	defer limiter.Close()

	ic, err := (videoWirePacerFactory{limiter: limiter}).NewInterceptor("")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	writer := ic.BindLocalStream(&interceptor.StreamInfo{MimeType: "video/VP9"}, interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		calls++
		return len(payload), nil
	}))
	hdr := &rtp.Header{Version: 2, SequenceNumber: 1}
	payload := make([]byte, 1200)
	start := time.Now()
	for i := 0; i < 50; i++ {
		if _, err := writer.Write(hdr, payload, nil); err != nil {
			t.Fatalf("Write(%d): %v", i, err)
		}
	}
	if calls != 50 {
		t.Fatalf("calls = %d, want 50", calls)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Fatalf("uncapped P2P passthrough took %v, want immediate", elapsed)
	}
}

func TestVideoWireRateLimiterPacesNACKRetransmissionBurstWithinRelayCap(t *testing.T) {
	limiter := newVideoWireRateLimiter()
	defer limiter.Close()
	// 3.2 Mbps coturn node -> 94% wire ceiling = 3.008 Mbps.
	const wireCapBps = 3_008_000
	limiter.SetRateBps(wireCapBps)

	// Simulate 20 back-to-back NACK RTX packets (~25 KB) against a strict
	// 3.2 Mbps / 20 KB coturn token bucket. Without pacing, 25 KB in 0ms
	// overflows the 20 KB bucket immediately; with videoWireRateLimiter,
	// every packet fits with 0 drops.
	t0 := time.Unix(1_700_000_000, 0)
	tokens := 20_000.0
	last := t0
	dropped := 0
	const pktWireBytes = 1200 + 12 + videoWirePacerOverheadBytes
	cursor := t0
	for i := 0; i < 20; i++ {
		sendAt := limiter.schedule(cursor, pktWireBytes)
		if sendAt.After(cursor) {
			cursor = sendAt
		}
		if cursor.After(last) {
			tokens += cursor.Sub(last).Seconds() * 3_200_000.0 / 8.0
			if tokens > 20_000.0 {
				tokens = 20_000.0
			}
			last = cursor
		}
		if tokens < float64(pktWireBytes) {
			dropped++
		} else {
			tokens -= float64(pktWireBytes)
		}
	}
	if dropped != 0 {
		t.Fatalf("20-packet NACK RTX burst dropped %d/20 packets in 3.2M/20KB coturn bucket", dropped)
	}
	span := cursor.Sub(t0)
	if span < 45*time.Millisecond {
		t.Fatalf("20-packet RTX burst span = %v, want >= 45ms paced", span)
	}
}

func TestVideoWireRateLimiterConcurrentSafeAndUnblocksOnClose(t *testing.T) {
	limiter := newVideoWireRateLimiter()
	limiter.SetRateBps(1_000_000)

	ic, err := (videoWirePacerFactory{limiter: limiter}).NewInterceptor("")
	if err != nil {
		t.Fatal(err)
	}
	writer := ic.BindLocalStream(&interceptor.StreamInfo{MimeType: "video/AV1"}, interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		return len(payload), nil
	}))

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hdr := &rtp.Header{Version: 2}
			payload := make([]byte, 1200)
			for i := 0; i < 25; i++ {
				if _, err := writer.Write(hdr, payload, nil); err != nil {
					return
				}
			}
		}()
	}
	time.Sleep(15 * time.Millisecond)
	_ = ic.Close()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("videoWirePacerInterceptor did not unblock concurrent writers on Close")
	}
}
