package main

import (
	"time"

	"github.com/pion/rtp"
)

const rtpReorderWindow = 1024

type rtpPending struct {
	packet  *rtp.Packet
	addedAt time.Time
}

type rtpReorderer struct {
	next    uint16
	started bool
	pending map[uint16]rtpPending
}

func newRTPReorderer() *rtpReorderer {
	return &rtpReorderer{pending: make(map[uint16]rtpPending)}
}

func (r *rtpReorderer) push(packet *rtp.Packet) ([]*rtp.Packet, bool) {
	return r.pushAt(packet, time.Now())
}

func (r *rtpReorderer) pushAt(packet *rtp.Packet, now time.Time) ([]*rtp.Packet, bool) {
	if packet == nil {
		return nil, false
	}
	if !r.started {
		r.started = true
		r.next = packet.SequenceNumber
		ready := []*rtp.Packet{packet}
		r.next++
		return r.drain(ready), false
	}
	delta := uint16(packet.SequenceNumber - r.next)
	switch {
	case delta == 0:
		ready := []*rtp.Packet{packet}
		r.next++
		return r.drain(ready), false
	case delta <= rtpReorderWindow:
		if _, exists := r.pending[packet.SequenceNumber]; !exists {
			r.pending[packet.SequenceNumber] = rtpPending{packet: packet, addedAt: now}
		}
		return nil, false
	case delta < 1<<15:
		r.pending = make(map[uint16]rtpPending)
		r.next = packet.SequenceNumber + 1
		return []*rtp.Packet{packet}, true
	default:
		return nil, false
	}
}

func (r *rtpReorderer) flush() ([]*rtp.Packet, bool) {
	return r.flushNext(time.Time{}, 0, true)
}

func (r *rtpReorderer) flushExpired(now time.Time, timeout time.Duration) ([]*rtp.Packet, bool) {
	var ready []*rtp.Packet
	anyGap := false
	for len(r.pending) > 0 {
		batch, gap := r.flushNext(now, timeout, false)
		if len(batch) == 0 && !gap {
			break
		}
		ready = append(ready, batch...)
		if gap {
			anyGap = true
		}
	}
	return ready, anyGap
}

func (r *rtpReorderer) nextDeadline(timeout time.Duration) (time.Time, bool) {
	if len(r.pending) == 0 || timeout <= 0 {
		return time.Time{}, false
	}
	var bestSeq uint16
	bestDelta := uint16(1<<15 - 1)
	for sequence := range r.pending {
		delta := uint16(sequence - r.next)
		if delta > 0 && delta < bestDelta {
			bestDelta = delta
			bestSeq = sequence
		}
	}
	if bestDelta == 1<<15-1 {
		return time.Time{}, false
	}
	entry := r.pending[bestSeq]
	if entry.addedAt.IsZero() {
		return time.Time{}, false
	}
	return entry.addedAt.Add(timeout), true
}

func (r *rtpReorderer) flushNext(now time.Time, timeout time.Duration, force bool) ([]*rtp.Packet, bool) {
	if len(r.pending) == 0 {
		return nil, false
	}
	var bestSeq uint16
	bestDelta := uint16(1<<15 - 1)
	for sequence := range r.pending {
		delta := uint16(sequence - r.next)
		if delta > 0 && delta < bestDelta {
			bestDelta = delta
			bestSeq = sequence
		}
	}
	if bestDelta == 1<<15-1 {
		r.pending = make(map[uint16]rtpPending)
		return nil, false
	}
	entry := r.pending[bestSeq]
	if !force && (entry.addedAt.IsZero() || now.Sub(entry.addedAt) < timeout) {
		return nil, false
	}
	gap := bestSeq != r.next
	delete(r.pending, bestSeq)
	r.next = bestSeq + 1
	ready := []*rtp.Packet{entry.packet}
	ready = r.drain(ready)
	for sequence := range r.pending {
		if uint16(sequence-r.next) >= 1<<15 {
			delete(r.pending, sequence)
		}
	}
	return ready, gap
}

func (r *rtpReorderer) drain(ready []*rtp.Packet) []*rtp.Packet {
	for {
		entry, ok := r.pending[r.next]
		if !ok {
			return ready
		}
		delete(r.pending, r.next)
		r.next++
		ready = append(ready, entry.packet)
	}
}

func (r *rtpReorderer) hasPending() bool {
	return len(r.pending) > 0
}
