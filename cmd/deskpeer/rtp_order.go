package main

import "github.com/pion/rtp"

const rtpReorderWindow = 384

type rtpReorderer struct {
	next    uint16
	started bool
	pending map[uint16]*rtp.Packet
}

func newRTPReorderer() *rtpReorderer {
	return &rtpReorderer{pending: make(map[uint16]*rtp.Packet)}
}

func (r *rtpReorderer) push(packet *rtp.Packet) ([]*rtp.Packet, bool) {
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
		r.pending[packet.SequenceNumber] = packet
		return nil, false
	case delta < 1<<15:
		r.pending = make(map[uint16]*rtp.Packet)
		r.next = packet.SequenceNumber + 1
		return []*rtp.Packet{packet}, true
	default:
		return nil, false
	}
}

func (r *rtpReorderer) flush() ([]*rtp.Packet, bool) {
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
		r.pending = make(map[uint16]*rtp.Packet)
		return nil, false
	}
	gap := bestSeq != r.next
	packet := r.pending[bestSeq]
	delete(r.pending, bestSeq)
	r.next = bestSeq + 1
	ready := []*rtp.Packet{packet}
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
		packet, ok := r.pending[r.next]
		if !ok {
			return ready
		}
		delete(r.pending, r.next)
		r.next++
		ready = append(ready, packet)
	}
}

func (r *rtpReorderer) hasPending() bool {
	return len(r.pending) > 0
}
