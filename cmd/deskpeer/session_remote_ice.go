package main

import (
	"log"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func (cs *controllerSession) recordAcceptedRemoteICECandidateLocked(typ, cand string) {
	switch typ {
	case "host":
		cs.remoteHostCands++
	case "srflx":
		cs.remoteSrflxCands++
	}
	if session.IsGlobalIPv6CandidateSDP(cand) {
		cs.remoteIPv6Cands++
	}
}

func (cs *controllerSession) handleRemoteICECandidate(payload protocol.ICEPayload) {
	typ, proto, addr := session.SummarizeICECandidate(payload.Candidate)
	log.Printf("session %s remote ICE candidate: type=%s protocol=%s addr=%s", cs.id, typ, proto, addr)
	if !session.IsAllowedRemoteICECandidate(payload.Candidate, cs.p2pOnly, cs.forceRelay) {
		return
	}
	mid := payload.SDPMid
	index := payload.SDPMLineIndex
	init := session.PrioritizeICECandidateInit(webrtc.ICECandidateInit{Candidate: payload.Candidate})
	if mid != "" {
		init.SDPMid = &mid
	}
	if index != 0 || mid != "" {
		init.SDPMLineIndex = &index
	}
	cs.mu.Lock()
	if !cs.remoteDescriptionReady {
		cs.recordAcceptedRemoteICECandidateLocked(typ, init.Candidate)
		cs.pendingRemoteICE = append(cs.pendingRemoteICE, init)
		cs.mu.Unlock()
		return
	}
	peer := cs.peer
	cs.mu.Unlock()
	if peer != nil {
		if err := peer.AddICECandidate(init); err != nil {
			return
		}
	}
	cs.mu.Lock()
	cs.recordAcceptedRemoteICECandidateLocked(typ, init.Candidate)
	cs.mu.Unlock()
}
