package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	xdraw "golang.org/x/image/draw"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/audio"
	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/consent"
	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/unattended"
)

const defaultServerURL = "https://signal.syngnat.top:8443"

type agent struct {
	client          *client.Client
	identity        *identity.Identity
	ws              *client.SignalConn
	injector        input.Injector
	log             *slog.Logger
	forceRelay      bool
	gate            *unattended.Gate
	statePath       string
	prompter        consent.Prompter
	offerMu         sync.Mutex
	approvalMu      sync.Mutex
	approvalBusy    bool
	approvalSession string
	approvalCancel  context.CancelFunc
	pending         map[string]*pendingApproval

	mu      sync.Mutex
	current *liveSession
}

type liveSession struct {
	agent        *agent
	id           string
	controllerID string
	peer         *session.Peer
	channels     session.Channels

	cancel     context.CancelFunc
	cancelOnce sync.Once
	doneOnce   sync.Once
	startOnce  sync.Once
	done       chan struct{}

	monitorID  atomic.Int32
	monitorsMu sync.RWMutex
	monitors   []capture.Monitor
	sequence   atomic.Uint32

	clipboardOnce      sync.Once
	clipboardMu        sync.Mutex
	clipboardHash      [32]byte
	clipboardEnabled   atomic.Bool
	audioSystemEnabled atomic.Bool
	audioMicEnabled    atomic.Bool
	audioMu            sync.Mutex
	audioCancels       map[audio.Source]context.CancelFunc

	fileOnce       sync.Once
	fileRx         *filetransfer.Receiver
	fileActive     atomic.Bool
	relayTransport atomic.Bool
}

func main() {
	args, configPath, err := parseAgentArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "deskpeer-agent:", err)
		os.Exit(2)
	}
	if configPath == "" {
		configPath = strings.TrimSpace(os.Getenv("DESKPEER_CONFIG"))
	}
	if configPath != "" {
		if err := agentcfg.Apply(configPath); err != nil {
			fmt.Fprintln(os.Stderr, "deskpeer-agent:", err)
			os.Exit(1)
		}
	}
	if len(args) > 0 && args[0] == "unattended" {
		if err := runUnattendedCommand(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "deskpeer-agent:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && args[0] == "autostart" {
		if err := runAutostart(args[1:], configPath); err != nil {
			fmt.Fprintln(os.Stderr, "deskpeer-agent:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 {
		fmt.Fprintf(os.Stderr, "deskpeer-agent: unknown command %q\n", args[0])
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "deskpeer-agent:", err)
		os.Exit(1)
	}
}

func run() error {
	baseURL := strings.TrimSpace(os.Getenv("DESKPEER_URL"))
	if baseURL == "" {
		baseURL = defaultServerURL
	}
	email, password, err := loadCredentials()
	if err != nil {
		return err
	}

	logger, closeLog, err := newAgentLogger()
	if err != nil {
		return fmt.Errorf("open agent log: %w", err)
	}
	defer closeLog()
	logger.Info("starting agent", "url", baseURL)
	c := client.New(baseURL)
	loginCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	user, err := c.Login(loginCtx, email, password)
	cancel()
	if err != nil {
		logger.Error("login failed", "err", err)
		return fmt.Errorf("login: %w", err)
	}
	logger.Info("signed in", "user", user.Email)

	id, err := identity.LoadOrCreate(identityPath())
	if err != nil {
		return fmt.Errorf("load identity: %w", err)
	}
	a := &agent{
		client: c, identity: id, injector: input.New(), log: logger, forceRelay: envFlag("DESKPEER_FORCE_TURN"),
		gate: unattended.NewGate(), statePath: unattendedPath(),
		prompter: consent.New(), pending: make(map[string]*pendingApproval),
	}
	logger.Info("turn settings", "force_turn", a.forceRelay, "turn_ip", os.Getenv("DESKPEER_TURN_IP"))
	deviceID, err := a.ensureDevice(context.Background())
	if err != nil {
		return err
	}
	logger.Info("device ready", "device_id", deviceID, "name", deviceName())

	wsCtx, wsCancel := context.WithCancel(context.Background())
	defer wsCancel()
	backoff := time.Second
	for {
		refreshCtx, refreshCancel := context.WithTimeout(context.Background(), 20*time.Second)
		if err := c.Refresh(refreshCtx); err != nil {
			if _, err := c.Login(refreshCtx, email, password); err != nil {
				refreshCancel()
				logger.Warn("token refresh failed", "err", err)
				time.Sleep(backoff)
				if backoff < 30*time.Second {
					backoff *= 2
				}
				continue
			}
		}
		refreshCancel()
		ws, err := c.DialSignal(wsCtx)
		if err != nil {
			logger.Warn("connect signal failed", "err", err)
			time.Sleep(backoff)
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		a.ws = ws
		hello, err := protocol.NewEnvelope(protocol.TypeClientHello, "", deviceID, "", protocol.ClientHelloPayload{
			Platform: runtime.GOOS, DeviceName: deviceName(), Capabilities: []string{"screen", "input", "clipboard", "files", "audio-system", "audio-mic"},
		})
		if err == nil {
			err = ws.Send(wsCtx, hello)
		}
		if err != nil {
			logger.Warn("register signal connection failed", "err", err)
			_ = ws.Close()
			time.Sleep(backoff)
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		logger.Info("agent online", "device_id", deviceID)
		err = a.listen(wsCtx, ws)
		_ = ws.Close()
		logger.Warn("signal disconnected; reconnecting", "err", err)
		if backoff < 30*time.Second {
			backoff *= 2
		}
		time.Sleep(backoff)
	}
}

func (a *agent) listen(ctx context.Context, ws *client.SignalConn) error {
	for {
		env, err := ws.Receive(ctx)
		if err != nil {
			return err
		}
		switch env.Type {
		case protocol.TypeSessionRequest:
			if err := a.handleRequest(env); err != nil {
				a.log.Warn("session request rejected", "session_id", env.SessionID, "err", err)
			}
		case protocol.TypeSignalOffer:
			if err := a.handleOffer(env); err != nil {
				a.log.Error("handle offer", "err", err)
			}
		case protocol.TypeSignalICE:
			if err := a.handleICE(env); err != nil {
				a.log.Debug("handle ICE", "err", err)
			}
		case protocol.TypeSessionEnd:
			a.endSession(env.SessionID)
		}
	}
}

func loadCredentials() (string, string, error) {
	email := strings.TrimSpace(os.Getenv("DESKPEER_EMAIL"))
	password := os.Getenv("DESKPEER_PASSWORD")
	if path := strings.TrimSpace(os.Getenv("DESKPEER_CREDENTIALS_FILE")); path != "" {
		fileEmail, filePassword, err := readCredentialFile(path)
		if err != nil {
			return "", "", err
		}
		if email == "" {
			email = fileEmail
		}
		if password == "" {
			password = filePassword
		}
	}
	if email == "" || password == "" {
		return "", "", errors.New("DESKPEER_EMAIL and DESKPEER_PASSWORD, or DESKPEER_CREDENTIALS_FILE, are required")
	}
	return email, password, nil
}

func readCredentialFile(path string) (string, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", fmt.Errorf("open credentials file: %w", err)
	}
	defer file.Close()
	var email, password string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "email":
			email = strings.TrimSpace(value)
		case "password":
			password = strings.TrimSpace(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return "", "", fmt.Errorf("read credentials file: %w", err)
	}
	return email, password, nil
}

func (a *agent) ensureDevice(ctx context.Context) (string, error) {
	publicKey, err := a.identity.PublicBundle()
	if err != nil {
		return "", err
	}
	if a.identity.DeviceID != "" {
		devices, err := a.client.ListDevices(ctx)
		if err == nil {
			for _, device := range devices {
				if device.ID == a.identity.DeviceID {
					return device.ID, nil
				}
			}
		}
	}
	device, err := a.client.CreateDevice(ctx, deviceName(), runtime.GOOS, publicKey)
	if err != nil {
		return "", fmt.Errorf("create device: %w", err)
	}
	a.identity.DeviceID = device.ID
	if err := a.identity.Save(identityPath()); err != nil {
		return "", err
	}
	return device.ID, nil
}

func (a *agent) handleRequest(env protocol.Envelope) error {
	var payload protocol.SessionRequestPayload
	if err := env.DecodePayload(&payload); err != nil {
		a.sendReject(env, "invalid session request")
		return err
	}
	mode := payload.Mode
	if mode == "" {
		mode = protocol.SessionModeAttended
	}
	switch mode {
	case protocol.SessionModeAttended:
		return a.startAttendedApproval(env)
	case protocol.SessionModeUnattended:
		if a.gate == nil {
			a.gate = unattended.NewGate()
		}
		if err := a.gate.BeginAttempt(); err != nil {
			a.sendReject(env, "Too many attempts. Try again later.")
			return err
		}
		if err := unattended.VerifyEncrypted(a.statePath, a.identity, payload.Unattended, env.SessionID, env.DeviceID, a.identity.DeviceID); err != nil {
			a.gate.FailedAttempt()
			a.sendReject(env, "Unattended access is not enabled or the password is incorrect.")
			return err
		}
		a.gate.SucceededAttempt()
		a.gate.Approve(env.SessionID, env.DeviceID)
		return a.acceptApprovedRequest(env, mode)
	default:
		a.sendReject(env, "unsupported session mode")
		return errors.New("unsupported session mode")
	}
}
func (a *agent) sendReject(env protocol.Envelope, reason string) {
	if a.ws == nil {
		return
	}
	reply, err := protocol.NewEnvelope(protocol.TypeSessionReject, env.SessionID, a.identity.DeviceID, env.DeviceID, protocol.SessionAcceptPayload{Accepted: false, Reason: reason})
	if err != nil {
		return
	}
	_ = a.ws.Send(context.Background(), reply)
}

func (a *agent) handleOffer(env protocol.Envelope) error {
	a.offerMu.Lock()
	defer a.offerMu.Unlock()
	return a.handleOfferLocked(env)
}

func (a *agent) handleOfferLocked(env protocol.Envelope) error {
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()
	if current != nil && current.id == env.SessionID {
		return nil
	}
	if err := a.gate.Consume(env.SessionID, env.DeviceID); err != nil {
		if a.holdOfferForApproval(env) {
			return nil
		}
		a.sendReject(env, "session request was not approved")
		return err
	}
	var payload protocol.SignalPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	if payload.SDP == "" {
		return errors.New("empty offer SDP")
	}
	iceCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	creds, err := a.client.ICE(iceCtx)
	if err == nil {
		creds = client.OverrideTurnIP(creds, os.Getenv("DESKPEER_TURN_IP"))
		a.log.Info("ice credentials", "urls", len(creds.URLs), "force_turn", a.forceRelay)
		a.log.Info("ice urls", "urls", creds.URLs)
	}
	cancel()
	if err != nil {
		return fmt.Errorf("get ICE credentials: %w", err)
	}
	peer, err := session.NewWithOptions(creds, session.Options{ForceRelay: a.forceRelay})
	if err != nil {
		return err
	}
	ls := &liveSession{agent: a, id: env.SessionID, controllerID: env.DeviceID, peer: peer, done: make(chan struct{}), audioCancels: make(map[audio.Source]context.CancelFunc)}
	ls.monitorID.Store(-1)
	ls.clipboardEnabled.Store(true)
	ls.audioSystemEnabled.Store(true)
	ls.audioMicEnabled.Store(false)
	a.mu.Lock()
	old := a.current
	a.current = ls
	a.mu.Unlock()
	pendingICE := a.takePendingForOffer(env.SessionID, env.DeviceID)
	if old != nil {
		old.close()
	}

	peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		a.log.Info("peer state", "state", state.String())
		if state != webrtc.PeerConnectionStateConnected {
			return
		}
		pair, err := peer.SelectedCandidatePair()
		if err != nil || pair == nil || pair.Local == nil || pair.Remote == nil {
			return
		}
		relay := pair.Local.Typ == webrtc.ICECandidateTypeRelay || pair.Remote.Typ == webrtc.ICECandidateTypeRelay
		ls.relayTransport.Store(relay)
		a.log.Info("selected transport", "relay", relay)
	})
	peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			go ls.close()
		}
	})
	peer.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		a.log.Info("ice candidate", "type", candidate.Typ.String(), "protocol", candidate.Protocol.String())
		init := candidate.ToJSON()
		payload := protocol.ICEPayload{Candidate: init.Candidate}
		if init.SDPMid != nil {
			payload.SDPMid = *init.SDPMid
		}
		if init.SDPMLineIndex != nil {
			payload.SDPMLineIndex = *init.SDPMLineIndex
		}
		ice, err := protocol.NewEnvelope(protocol.TypeSignalICE, env.SessionID, a.identity.DeviceID, env.DeviceID, payload)
		if err == nil {
			_ = a.ws.Send(context.Background(), ice)
		}
	})
	peer.OnDataChannel(ls.attachDataChannel)
	answer, err := peer.AcceptOffer(context.Background(), webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: payload.SDP})
	if err != nil {
		ls.close()
		a.mu.Lock()
		if a.current == ls {
			a.current = nil
		}
		a.mu.Unlock()
		return err
	}
	for _, candidate := range pendingICE {
		if err := a.handleICE(candidate); err != nil {
			a.log.Debug("replay pending ICE", "session_id", env.SessionID, "err", err)
		}
	}
	reply, err := protocol.NewEnvelope(protocol.TypeSignalAnswer, env.SessionID, a.identity.DeviceID, env.DeviceID, protocol.SignalPayload{Type: "answer", SDP: answer.SDP})
	if err != nil {
		return err
	}
	if err := a.ws.Send(context.Background(), reply); err != nil {
		return err
	}
	a.log.Info("session accepted", "session_id", env.SessionID)
	return nil
}

func (a *agent) handleICE(env protocol.Envelope) error {
	var payload protocol.ICEPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()
	if current == nil || current.peer == nil {
		a.holdICEForApproval(env)
		return nil
	}
	mid := payload.SDPMid
	index := payload.SDPMLineIndex
	init := webrtc.ICECandidateInit{Candidate: payload.Candidate}
	if mid != "" {
		init.SDPMid = &mid
	}
	if index != 0 || mid != "" {
		init.SDPMLineIndex = &index
	}
	return current.peer.AddICECandidate(init)
}

func (a *agent) endSession(sessionID string) {
	a.cancelApproval(sessionID)
	if sessionID != "" {
		a.gate.Revoke(sessionID)
	}
	a.mu.Lock()
	current := a.current
	if current != nil && (sessionID == "" || current.id == sessionID) {
		a.current = nil
	}
	a.mu.Unlock()
	if current != nil {
		current.close()
	}
}

func (s *liveSession) attachDataChannel(dc *webrtc.DataChannel) {
	switch dc.Label() {
	case protocol.DataChannelControl:
		s.channels.Control = dc
		dc.OnOpen(func() {
			s.sendMonitors()
		})
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			s.handleControl(msg.Data)
		})
	case protocol.DataChannelScreen:
		s.channels.Screen = dc
		dc.OnOpen(func() {
			s.startOnce.Do(s.startCapture)
		})
	case protocol.DataChannelInput:
		s.channels.Input = dc
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			var event input.Event
			if err := json.Unmarshal(msg.Data, &event); err != nil {
				return
			}
			event, mapErr := s.mapInput(event)
			if mapErr != nil {
				s.agent.log.Debug("input mapping rejected", "err", mapErr)
				return
			}
			if err := s.agent.injector.Inject(event); err != nil {
				s.agent.log.Debug("input rejected", "err", err)
			}
		})
	case protocol.DataChannelClipboard:
		s.channels.Clipboard = dc
		dc.OnOpen(func() {
			s.clipboardOnce.Do(s.startClipboard)
		})
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			s.handleClipboard(msg.Data)
		})
	case protocol.DataChannelFiles:
		s.channels.Files = dc
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			s.handleFile(msg.Data)
		})
	case protocol.DataChannelAudioSystem:
		s.channels.AudioSystem = dc
		dc.OnOpen(func() { s.startAudio(audio.SourceSystem) })
	case protocol.DataChannelAudioMic:
		s.channels.AudioMic = dc
		dc.OnOpen(func() { s.startAudio(audio.SourceMicrophone) })
	}
}

func (s *liveSession) sendMonitors() {
	monitors := s.monitorList()
	out := make([]protocol.MonitorInfo, 0, len(monitors))
	for _, monitor := range monitors {
		out = append(out, protocol.MonitorInfo{
			ID: monitor.ID, Name: monitor.Name, Width: monitor.Bounds.Dx(), Height: monitor.Bounds.Dy(), Primary: monitor.Primary,
		})
	}
	if err := session.SendControl(s.channels.Control, protocol.ControlMessage{Type: protocol.ControlMonitors, Monitors: out}); err != nil {
		s.agent.log.Debug("send monitors", "err", err)
	}
}

func (s *liveSession) handleControl(data []byte) {
	message, err := session.DecodeControl(data)
	if err != nil {
		return
	}
	switch message.Type {
	case protocol.ControlSelectMonitor:
		monitors := s.monitorList()
		if _, err := capture.SelectMonitor(monitors, message.MonitorID); err == nil {
			s.monitorID.Store(int32(message.MonitorID))
		}
	case protocol.ControlClipboardState:
		if message.Enabled != nil {
			s.clipboardEnabled.Store(*message.Enabled)
		}
	case protocol.ControlAudioSystem:
		if message.Enabled != nil {
			s.audioSystemEnabled.Store(*message.Enabled)
			if *message.Enabled {
				s.startAudio(audio.SourceSystem)
			} else {
				s.stopAudio(audio.SourceSystem)
			}
		}
	case protocol.ControlAudioMic:
		if message.Enabled != nil {
			s.audioMicEnabled.Store(*message.Enabled)
			if *message.Enabled {
				s.startAudio(audio.SourceMicrophone)
			} else {
				s.stopAudio(audio.SourceMicrophone)
			}
		}
	}
}

func (s *liveSession) startAudio(source audio.Source) {
	if (source == audio.SourceSystem && !s.audioSystemEnabled.Load()) || (source == audio.SourceMicrophone && !s.audioMicEnabled.Load()) {
		return
	}
	s.audioMu.Lock()
	if _, exists := s.audioCancels[source]; exists {
		s.audioMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.audioCancels[source] = cancel
	s.audioMu.Unlock()
	go func() {
		err := audio.NewCapture().Run(ctx.Done(), source, func(pcm audio.PCM) error {
			enabled := s.audioSystemEnabled.Load()
			channel := s.channels.AudioSystem
			if source == audio.SourceMicrophone {
				enabled = s.audioMicEnabled.Load()
				channel = s.channels.AudioMic
			}
			if !enabled || channel == nil || channel.BufferedAmount() > 2<<20 {
				return nil
			}
			return channel.Send(audio.EncodePacket(pcm))
		})
		s.audioMu.Lock()
		delete(s.audioCancels, source)
		s.audioMu.Unlock()
		if err != nil && ctx.Err() == nil {
			s.agent.log.Debug("audio capture stopped", "source", source, "err", err)
		}
	}()
}

func (s *liveSession) stopAudio(source audio.Source) {
	s.audioMu.Lock()
	cancel := s.audioCancels[source]
	delete(s.audioCancels, source)
	s.audioMu.Unlock()
	if cancel != nil {
		cancel()
	}
}
func (s *liveSession) handleFile(data []byte) {
	s.fileOnce.Do(func() {
		receiver, err := filetransfer.NewReceiver(downloadDir())
		if err != nil {
			s.agent.log.Error("file receiver", "err", err)
			return
		}
		s.fileRx = receiver
	})
	if s.fileRx == nil {
		return
	}
	event, err := s.fileRx.Handle(data)
	if err != nil {
		_ = session.SendControl(s.channels.Control, protocol.ControlMessage{Type: protocol.ControlError, Message: "File transfer: " + err.Error()})
		s.fileActive.Store(false)
		return
	}
	switch event.Type {
	case "start":
		s.fileActive.Store(true)
	case "cancel":
		s.fileActive.Store(false)
	case "progress", "complete":
		_ = session.SendControl(s.channels.Control, protocol.ControlMessage{
			Type: protocol.ControlFileProgress, FileID: event.Manifest.ID, FileName: event.Manifest.Name, Sent: event.Sent, Total: event.Total,
		})
		if event.Type == "complete" {
			s.fileActive.Store(false)
			s.agent.log.Info("file received", "name", event.Manifest.Name, "path", event.Path)
		}
	}
}

func downloadDir() string {
	if dir := strings.TrimSpace(os.Getenv("DESKPEER_DOWNLOAD_DIR")); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "DeskPeer")
	}
	return filepath.Join(home, "Downloads", "DeskPeer")
}
func (s *liveSession) startClipboard() {
	go s.clipboardLoop()
}

func (s *liveSession) clipboardLoop() {
	backend := clipboard.New()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
		}
		if !s.clipboardEnabled.Load() || s.channels.Clipboard == nil || s.channels.Clipboard.BufferedAmount() > 2<<20 {
			continue
		}
		kind, data, err := backend.Read()
		if err != nil || len(data) == 0 || len(data) > clipboard.MaxBytes {
			continue
		}
		sum := clipboardHash(kind, data)
		s.clipboardMu.Lock()
		same := sum == s.clipboardHash
		s.clipboardMu.Unlock()
		if same {
			continue
		}
		if err := s.channels.Clipboard.Send(session.EncodeFrame(byte(kind), data)); err != nil {
			continue
		}
		s.clipboardMu.Lock()
		s.clipboardHash = sum
		s.clipboardMu.Unlock()
	}
}

func (s *liveSession) handleClipboard(data []byte) {
	if !s.clipboardEnabled.Load() {
		return
	}
	rawKind, payload, err := session.DecodeFrame(data)
	if err != nil {
		return
	}
	kind := clipboard.Kind(rawKind)
	if err := clipboard.Validate(kind, payload); err != nil {
		return
	}
	s.clipboardMu.Lock()
	s.clipboardHash = clipboardHash(kind, payload)
	s.clipboardMu.Unlock()
	if err := clipboard.New().Write(kind, payload); err != nil {
		s.agent.log.Debug("clipboard write", "err", err)
	}
}

func clipboardHash(kind clipboard.Kind, data []byte) [32]byte {
	hash := sha256.New()
	hash.Write([]byte{byte(kind)})
	hash.Write(data)
	var out [32]byte
	copy(out[:], hash.Sum(nil))
	return out
}
func (s *liveSession) startCapture() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.captureLoop(ctx)
}

const (
	relayFrameMaxWidth  = 1280
	relayFrameMaxHeight = 720
)

func scaleRelayFrame(src image.Image) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= relayFrameMaxWidth && height <= relayFrameMaxHeight {
		return src
	}
	targetWidth, targetHeight := relayFrameMaxWidth, relayFrameMaxHeight
	if width*relayFrameMaxHeight > height*relayFrameMaxWidth {
		targetHeight = max(1, height*targetWidth/width)
	} else {
		targetWidth = max(1, width*targetHeight/height)
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)
	return dst
}
func (s *liveSession) captureLoop(ctx context.Context) {
	backend := capture.New()
	monitors := s.monitorList()
	s.agent.log.Info("screen capture started", "monitors", len(monitors))
	if len(monitors) == 0 {
		s.agent.log.Error("no monitors available")
		return
	}
	if s.monitorID.Load() < 0 {
		s.monitorID.Store(int32(monitors[0].ID))
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var lastFrame time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.channels.Screen == nil {
				continue
			}
			relay := s.relayTransport.Load()
			minInterval := 100 * time.Millisecond
			quality := 62
			bufferLimit := uint64(512 << 10)
			if relay {
				minInterval = 400 * time.Millisecond
				quality = 50
				bufferLimit = 256 << 10
			}
			fileActive := s.fileActive.Load()
			if fileActive {
				quality = 40
			}
			if fileActive && time.Since(lastFrame) < time.Second {
				continue
			}
			if time.Since(lastFrame) < minInterval || s.channels.Screen.BufferedAmount() > bufferLimit {
				continue
			}
			if fileActive && s.channels.Screen.BufferedAmount() > 256<<10 {
				continue
			}
			monitorID := int(s.monitorID.Load())
			frame, err := backend.Capture(ctx, monitorID)
			if err != nil {
				continue
			}
			img := frame.Image
			if relay {
				img = scaleRelayFrame(img)
			}
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
				continue
			}
			lastFrame = time.Now()
			bounds := img.Bounds()
			packet := session.EncodeScreenFrame(s.sequence.Add(1), frame.CapturedAt, frame.MonitorID, bounds.Dx(), bounds.Dy(), buf.Bytes())
			if err := s.channels.Screen.Send(packet); err != nil {
				s.agent.log.Warn("screen send failed", "err", err)
				return
			}
		}
	}
}
func (s *liveSession) close() {
	s.doneOnce.Do(func() { close(s.done) })
	s.cancelOnce.Do(func() {
		s.stopAudio(audio.SourceSystem)
		s.stopAudio(audio.SourceMicrophone)
		if s.cancel != nil {
			s.cancel()
		}
		if s.peer != nil {
			_ = s.peer.Close()
		}
	})
}

func newAgentLogger() (*slog.Logger, func(), error) {
	path := strings.TrimSpace(os.Getenv("DESKPEER_LOG_FILE"))
	if path == "" {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})), func() {}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, err
	}
	return slog.New(slog.NewTextHandler(file, &slog.HandlerOptions{Level: slog.LevelInfo})), func() { _ = file.Close() }, nil
}

func envFlag(name string) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}
func deviceName() string {
	if name := strings.TrimSpace(os.Getenv("DESKPEER_DEVICE_NAME")); name != "" {
		return name
	}
	hostname, err := os.Hostname()
	if err == nil && hostname != "" {
		return hostname
	}
	return "DeskPeer Agent"
}

func identityPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_IDENTITY_PATH")); path != "" {
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return dir + string(os.PathSeparator) + "DeskPeer" + string(os.PathSeparator) + "agent-identity.json"
}

func unattendedPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_UNATTENDED_PATH")); path != "" {
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "unattended.json")
}

func (s *liveSession) monitorList() []capture.Monitor {
	s.monitorsMu.Lock()
	defer s.monitorsMu.Unlock()
	if len(s.monitors) == 0 {
		s.monitors = capture.New().Monitors()
	}
	return append([]capture.Monitor(nil), s.monitors...)
}

func (s *liveSession) mapInput(event input.Event) (input.Event, error) {
	if event.Type != "mouse" {
		return event, nil
	}
	monitors := s.monitorList()
	monitorID := int(s.monitorID.Load())
	if monitorID < 0 && len(monitors) > 0 {
		monitorID = monitors[0].ID
	}
	x, y, err := capture.MapMonitorPoint(monitors, monitorID, event.X, event.Y)
	if err != nil {
		return event, err
	}
	event.X = x
	event.Y = y
	return event, nil
}
