package main

import (
	"time"

	"github.com/pion/rtp"
)

const (
	rtpReorderWindow = 4096
	rtpReorderMask   = rtpReorderWindow - 1
)

type rtpPending struct {
	packet  *rtp.Packet
	addedAt time.Time
	seq     uint16
	used    bool
}

type rtpReorderer struct {
	next          uint16
	started       bool
	count         int
	minPendingSeq uint16
	hasMinPending bool
	slots         [rtpReorderWindow]rtpPending
}

func newRTPReorderer() *rtpReorderer {
	return &rtpReorderer{}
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
		slot := &r.slots[packet.SequenceNumber&rtpReorderMask]
		if !slot.used {
			*slot = rtpPending{
				packet:  packet,
				addedAt: now,
				seq:     packet.SequenceNumber,
				used:    true,
			}
			r.count++
			if !r.hasMinPending || delta < uint16(r.minPendingSeq-r.next) {
				r.minPendingSeq = packet.SequenceNumber
				r.hasMinPending = true
			}
		}
		return nil, false
	case delta < 1<<15:
		r.resetPending()
		r.next = packet.SequenceNumber + 1
		return []*rtp.Packet{packet}, true
	default:
		return nil, false
	}
}

func (r *rtpReorderer) resetPending() {
	if r.count > 0 {
		clear(r.slots[:])
		r.count = 0
	}
	r.hasMinPending = false
}

func (r *rtpReorderer) flush() ([]*rtp.Packet, bool) {
	return r.flushNext(time.Time{}, 0, true)
}

func (r *rtpReorderer) flushExpired(now time.Time, timeout time.Duration) ([]*rtp.Packet, bool) {
	var ready []*rtp.Packet
	anyGap := false
	for r.count > 0 {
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
	if r.count == 0 || !r.hasMinPending || timeout <= 0 {
		return time.Time{}, false
	}
	entry := r.slots[r.minPendingSeq&rtpReorderMask]
	if !entry.used || entry.addedAt.IsZero() {
		return time.Time{}, false
	}
	return entry.addedAt.Add(timeout), true
}

func (r *rtpReorderer) flushNext(now time.Time, timeout time.Duration, force bool) ([]*rtp.Packet, bool) {
	if r.count == 0 || !r.hasMinPending {
		return nil, false
	}
	bestSeq := r.minPendingSeq
	slot := &r.slots[bestSeq&rtpReorderMask]
	if !slot.used || slot.seq != bestSeq {
		r.refreshMinPending()
		if !r.hasMinPending {
			return nil, false
		}
		bestSeq = r.minPendingSeq
		slot = &r.slots[bestSeq&rtpReorderMask]
	}
	if !force && (slot.addedAt.IsZero() || now.Sub(slot.addedAt) < timeout) {
		return nil, false
	}
	gap := bestSeq != r.next
	pkt := slot.packet
	*slot = rtpPending{}
	r.count--
	r.next = bestSeq + 1
	ready := []*rtp.Packet{pkt}
	ready = r.drain(ready)
	return ready, gap
}

func (r *rtpReorderer) drain(ready []*rtp.Packet) []*rtp.Packet {
	for r.count > 0 {
		slot := &r.slots[r.next&rtpReorderMask]
		if !slot.used || slot.seq != r.next {
			break
		}
		ready = append(ready, slot.packet)
		*slot = rtpPending{}
		r.count--
		r.next++
	}
	if r.count == 0 {
		r.hasMinPending = false
		return ready
	}
	if !r.hasMinPending || !r.slots[r.minPendingSeq&rtpReorderMask].used || r.slots[r.minPendingSeq&rtpReorderMask].seq != r.minPendingSeq || uint16(r.minPendingSeq-r.next) >= 1<<15 {
		r.refreshMinPending()
	}
	return ready
}

func (r *rtpReorderer) refreshMinPending() {
	if r.count == 0 {
		r.hasMinPending = false
		return
	}
	for d := uint16(1); d <= rtpReorderWindow; d++ {
		seq := r.next + d
		slot := &r.slots[seq&rtpReorderMask]
		if slot.used && slot.seq == seq {
			r.minPendingSeq = seq
			r.hasMinPending = true
			return
		}
	}
	r.resetPending()
}

func (r *rtpReorderer) hasPending() bool {
	return r.count > 0
}
