package session

import (
	"encoding/json"
	"errors"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
)

type Channels struct {
	Control     *webrtc.DataChannel
	Screen      *webrtc.DataChannel
	Input       *webrtc.DataChannel
	Clipboard   *webrtc.DataChannel
	Files       *webrtc.DataChannel
	AudioSystem *webrtc.DataChannel
	AudioMic    *webrtc.DataChannel
}

// OpenChannels creates the DeskPeer channel set before the offer is made.
// Screen frames allow bounded retransmits, and audio skips them, so slow media
// never stalls control or input. Interactive state stays on reliable channels.
func (p *Peer) OpenChannels() (*Channels, error) {
	noRetransmits := uint16(0)
	screenLifetime := uint16(2000)
	defs := []struct {
		label             string
		ordered           bool
		maxRetransmits    *uint16
		maxPacketLifeTime *uint16
		assign            func(*Channels, *webrtc.DataChannel)
	}{
		{protocol.DataChannelControl, true, nil, nil, func(c *Channels, dc *webrtc.DataChannel) { c.Control = dc }},
		{protocol.DataChannelScreen, false, nil, &screenLifetime, func(c *Channels, dc *webrtc.DataChannel) { c.Screen = dc }},
		{protocol.DataChannelInput, true, nil, nil, func(c *Channels, dc *webrtc.DataChannel) { c.Input = dc }},
		{protocol.DataChannelClipboard, true, nil, nil, func(c *Channels, dc *webrtc.DataChannel) { c.Clipboard = dc }},
		{protocol.DataChannelFiles, true, nil, nil, func(c *Channels, dc *webrtc.DataChannel) { c.Files = dc }},
		{protocol.DataChannelAudioSystem, false, &noRetransmits, nil, func(c *Channels, dc *webrtc.DataChannel) { c.AudioSystem = dc }},
		{protocol.DataChannelAudioMic, false, &noRetransmits, nil, func(c *Channels, dc *webrtc.DataChannel) { c.AudioMic = dc }},
	}
	out := &Channels{}
	for _, def := range defs {
		ordered := def.ordered
		init := &webrtc.DataChannelInit{Ordered: &ordered}
		init.MaxRetransmits = def.maxRetransmits
		init.MaxPacketLifeTime = def.maxPacketLifeTime
		dc, err := p.CreateDataChannel(def.label, init)
		if err != nil {
			return nil, err
		}
		def.assign(out, dc)
	}
	return out, nil
}
func SendControl(dc *webrtc.DataChannel, message protocol.ControlMessage) error {
	if dc == nil {
		return errors.New("control channel is not ready")
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return dc.Send(payload)
}

func DecodeControl(data []byte) (protocol.ControlMessage, error) {
	var message protocol.ControlMessage
	if err := json.Unmarshal(data, &message); err != nil {
		return protocol.ControlMessage{}, err
	}
	if message.Type == "" {
		return protocol.ControlMessage{}, errors.New("control message type is required")
	}
	return message, nil
}
