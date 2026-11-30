package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/unattended"
)

const defaultServerURL = "https://signal.syngnat.top:8443"

var sessionCapabilities = []string{"screen", "input", "clipboard", "files", "audio-system", "audio-mic", "video-vp9", "video-vp8"}

type options struct {
	configPath     string
	identityPath   string
	device         string
	unattendedFile string
	duration       time.Duration
	forceTurn      bool
	fps            int
	width          int
	height         int
}

func main() {
	configPath := flag.String("config", defaultConfigPath(), "agent.json used for login and credentials")
	identityPath := flag.String("identity", "", "probe controller identity path")
	device := flag.String("device", "", "target device name or ID")
	unattendedFile := flag.String("unattended-file", "", "file containing the target unattended PIN")
	duration := flag.Duration("duration", 60*time.Second, "probe duration")
	forceTurn := flag.Bool("force-turn", false, "use relay-only ICE candidates")
	fps := flag.Int("fps", 0, "override target FPS: 30, 60, 120 or 240")
	width := flag.Int("width", 0, "override target frame width")
	height := flag.Int("height", 0, "override target frame height")
	flag.Parse()

	err := run(options{
		configPath:     *configPath,
		identityPath:   *identityPath,
		device:         *device,
		unattendedFile: *unattendedFile,
		duration:       *duration,
		forceTurn:      *forceTurn,
		fps:            *fps,
		width:          *width,
		height:         *height,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "deskpeer-probe:", err)
		os.Exit(1)
	}
}

func run(opts options) error {
	if strings.TrimSpace(opts.configPath) != "" {
		if err := agentcfg.Apply(opts.configPath); err != nil {
			return err
		}
	}
	baseURL := strings.TrimSpace(os.Getenv("DESKPEER_URL"))
	if baseURL == "" {
		baseURL = defaultServerURL
	}
	email, password, err := loadCredentials()
	if err != nil {
		return err
	}
	if strings.TrimSpace(opts.identityPath) == "" {
		opts.identityPath = defaultIdentityPath()
	}
	if opts.duration <= 0 {
		return errors.New("duration must be positive")
	}

	loginCtx, loginCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer loginCancel()
	c := client.New(baseURL)
	if _, err := c.Login(loginCtx, email, password); err != nil {
		return fmt.Errorf("login: %w", err)
	}

	controllerID, err := ensureControllerDevice(loginCtx, c, opts.identityPath)
	if err != nil {
		return err
	}
	target, err := selectTarget(loginCtx, c, controllerID, opts.device)
	if err != nil {
		return err
	}
	fmt.Printf("controller=%s target=%s (%s)\n", controllerID, target.ID, target.Name)

	creds, err := c.ICE(loginCtx)
	if err != nil {
		return fmt.Errorf("ice credentials: %w", err)
	}
	creds = client.OverrideTurnIP(creds, os.Getenv("DESKPEER_TURN_IP"))

	ws, err := c.DialSignal(loginCtx)
	if err != nil {
		return fmt.Errorf("dial signal: %w", err)
	}
	defer ws.Close()

	hello, err := protocol.NewEnvelope(protocol.TypeClientHello, "", controllerID, "", protocol.ClientHelloPayload{
		Platform: runtime.GOOS, DeviceName: "DeskPeer Probe", Capabilities: sessionCapabilities,
	})
	if err != nil {
		return err
	}
	if err := ws.Send(loginCtx, hello); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}

	peer, err := session.NewWithOptions(creds, session.Options{ForceRelay: opts.forceTurn})
	if err != nil {
		return err
	}
	defer peer.Close()
	if err := peer.AddVideoReceiver(protocol.VideoCodecVP9); err != nil {
		return fmt.Errorf("add VP9 video receiver: %w", err)
	}
	if err := peer.AddVideoReceiver(protocol.VideoCodecVP8); err != nil {
		return fmt.Errorf("add VP8 video receiver: %w", err)
	}
	channels, err := peer.OpenChannels()
	if err != nil {
		return err
	}

	sessionID := protocol.NewID()
	var localICEMu sync.Mutex
	localICEReady := false
	var pendingLocalICE []webrtc.ICECandidateInit
	sendLocalICE := func(candidate webrtc.ICECandidateInit) {
		payload := protocol.ICEPayload{Candidate: candidate.Candidate}
		if candidate.SDPMid != nil {
			payload.SDPMid = *candidate.SDPMid
		}
		if candidate.SDPMLineIndex != nil {
			payload.SDPMLineIndex = *candidate.SDPMLineIndex
		}
		if err := sendSignal(ws, protocol.TypeSignalICE, sessionID, controllerID, target.ID, payload); err != nil {
			fmt.Printf("send ICE candidate: %v\n", err)
		}
	}
	peer.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		init := candidate.ToJSON()
		localICEMu.Lock()
		if !localICEReady {
			pendingLocalICE = append(pendingLocalICE, init)
			localICEMu.Unlock()
			return
		}
		localICEMu.Unlock()
		sendLocalICE(init)
	})
	var screenFrames atomic.Int64
	var screenBytes atomic.Int64
	var screenFirstAt atomic.Int64
	var screenLastAt atomic.Int64
	var screenWidth atomic.Int64
	var screenHeight atomic.Int64
	var audioPackets atomic.Int64
	var audioBytes atomic.Int64
	var controlMessages atomic.Int64
	var rtpPackets atomic.Int64
	var rtpBytes atomic.Int64
	var rtpFirstAt atomic.Int64
	var rtpLastAt atomic.Int64
	var firstRTP sync.Once
	peer.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
			return
		}
		go func() {
			for {
				packet, _, err := track.ReadRTP()
				if err != nil {
					return
				}
				rtpPackets.Add(1)
				rtpBytes.Add(int64(len(packet.Payload)))
				now := time.Now().UnixNano()
				rtpFirstAt.CompareAndSwap(0, now)
				rtpLastAt.Store(now)
				firstRTP.Do(func() {
					fmt.Printf("first RTP video packet seq=%d bytes=%d payload_type=%d\n", packet.SequenceNumber, len(packet.Payload), packet.PayloadType)
				})
			}
		}()
	})
	var firstFrame sync.Once
	channels.Screen.OnMessage(func(msg webrtc.DataChannelMessage) {
		header, payload, err := session.DecodeScreenFrame(msg.Data)
		if err != nil {
			return
		}
		screenFrames.Add(1)
		screenBytes.Add(int64(len(msg.Data)))
		now := time.Now().UnixNano()
		screenFirstAt.CompareAndSwap(0, now)
		screenLastAt.Store(now)
		screenWidth.Store(int64(header.Width))
		screenHeight.Store(int64(header.Height))
		firstFrame.Do(func() {
			if cfg, err := jpeg.DecodeConfig(bytes.NewReader(payload)); err == nil {
				fmt.Printf("first screen frame %dx%d header=%dx%d seq=%d bytes=%d\n", cfg.Width, cfg.Height, header.Width, header.Height, header.Sequence, len(msg.Data))
			}
		})
	})
	channels.AudioSystem.OnMessage(func(msg webrtc.DataChannelMessage) {
		audioPackets.Add(1)
		audioBytes.Add(int64(len(msg.Data)))
	})
	channels.AudioMic.OnMessage(func(msg webrtc.DataChannelMessage) {
		audioPackets.Add(1)
		audioBytes.Add(int64(len(msg.Data)))
	})
	channels.Control.OnMessage(func(msg webrtc.DataChannelMessage) {
		controlMessages.Add(1)
		if message, err := session.DecodeControl(msg.Data); err == nil && message.Type == protocol.ControlMonitors {
			fmt.Printf("monitors=%d\n", len(message.Monitors))
			for _, monitor := range message.Monitors {
				fmt.Printf("monitor id=%d name=%q size=%dx%d refresh=%dHz primary=%t\n", monitor.ID, monitor.Name, monitor.Width, monitor.Height, monitor.RefreshRate, monitor.Primary)
			}
		}
	})
	controlOpen := make(chan struct{})
	channels.Control.OnOpen(func() {
		select {
		case <-controlOpen:
		default:
			close(controlOpen)
		}
	})

	accepted := make(chan struct{}, 1)
	connected := make(chan struct{}, 1)
	failures := make(chan error, 8)
	peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		fmt.Printf("peer state=%s\n", state)
		if state == webrtc.PeerConnectionStateConnected {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			pushFailure(failures, fmt.Errorf("peer state %s", state))
		}
	})
	var mediaReady atomic.Bool
	go receiveSignals(ws, peer, accepted, failures, &mediaReady)

	payload := protocol.SessionRequestPayload{Mode: protocol.SessionModeAttended, Capabilities: sessionCapabilities}
	if strings.TrimSpace(opts.unattendedFile) != "" {
		raw, err := os.ReadFile(opts.unattendedFile)
		if err != nil {
			return fmt.Errorf("read unattended PIN: %w", err)
		}
		unattendedPIN := strings.TrimSpace(string(raw))
		if err := unattended.ValidatePIN(unattendedPIN); err != nil {
			return err
		}
		if strings.TrimSpace(target.PublicKey) == "" {
			return errors.New("target device has no encryption key")
		}
		encrypted, err := securemsg.Encrypt(target.PublicKey, []byte(unattendedPIN), securemsg.SessionContext(sessionID, controllerID, target.ID))
		if err != nil {
			return err
		}
		payload.Mode = protocol.SessionModeUnattended
		payload.Unattended = encrypted
	}

	offerCtx, offerCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer offerCancel()
	offer, err := peer.CreateOffer(offerCtx)
	if err != nil {
		return err
	}
	if err := sendSignal(ws, protocol.TypeSessionRequest, sessionID, controllerID, target.ID, payload); err != nil {
		return err
	}
	if err := sendSignal(ws, protocol.TypeSignalOffer, sessionID, controllerID, target.ID, protocol.SignalPayload{Type: "offer", SDP: offer.SDP}); err != nil {
		return err
	}
	localICEMu.Lock()
	localICEReady = true
	pending := append([]webrtc.ICECandidateInit(nil), pendingLocalICE...)
	pendingLocalICE = nil
	localICEMu.Unlock()
	for _, candidate := range pending {
		sendLocalICE(candidate)
	}

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer waitCancel()
	if err := waitFor(waitCtx, accepted, connected, failures, "session accepted", "peer connected"); err != nil {
		return err
	}
	mediaReady.Store(true)

	select {
	case <-controlOpen:
	case <-time.After(5 * time.Second):
		fmt.Println("control channel did not open before timeout; continuing")
	}
	enabled := true
	if opts.fps > 0 || opts.width > 0 || opts.height > 0 {
		video := protocol.VideoSettings{FPS: opts.fps, Width: opts.width, Height: opts.height, Codec: protocol.VideoCodecAuto}
		if err := session.SendControl(channels.Control, protocol.ControlMessage{Type: protocol.ControlVideo, Video: &video}); err != nil {
			fmt.Printf("set video settings: %v\n", err)
		} else {
			fmt.Printf("requested video fps=%d size=%dx%d\n", video.FPS, video.Width, video.Height)
		}
	}
	if err := session.SendControl(channels.Control, protocol.ControlMessage{Type: protocol.ControlAudioSystem, Enabled: &enabled}); err != nil {
		fmt.Printf("enable system audio: %v\n", err)
	}
	if err := session.SendControl(channels.Control, protocol.ControlMessage{Type: protocol.ControlAudioMic, Enabled: &enabled}); err != nil {
		fmt.Printf("enable microphone: %v\n", err)
	}

	if pair, err := peer.SelectedCandidatePair(); err == nil && pair != nil {
		fmt.Printf("ice local=%+v remote=%+v\n", pair.Local, pair.Remote)
	}

	deadline := time.Now().Add(opts.duration)
	for time.Now().Before(deadline) {
		wait := 30 * time.Second
		if remaining := time.Until(deadline); remaining < wait {
			wait = remaining
		}
		select {
		case err := <-failures:
			return err
		case <-time.After(wait):
		}
		fmt.Printf("progress screen_frames=%d screen_bytes=%d audio_packets=%d audio_bytes=%d control=%d\n",
			screenFrames.Load(), screenBytes.Load(), audioPackets.Load(), audioBytes.Load(), controlMessages.Load())
		fmt.Printf("progress rtp_packets=%d rtp_bytes=%d\n", rtpPackets.Load(), rtpBytes.Load())
		if state := peer.ConnectionState(); state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			return fmt.Errorf("peer state %s", state)
		}
	}

	fmt.Printf("probe result screen_frames=%d screen_bytes=%d measured_fps=%.1f last_screen=%dx%d audio_packets=%d audio_bytes=%d control=%d rtp_packets=%d rtp_bytes=%d rtp_fps=%.1f\n",
		screenFrames.Load(), screenBytes.Load(), measureScreenFPS(screenFrames.Load(), screenFirstAt.Load(), screenLastAt.Load()), screenWidth.Load(), screenHeight.Load(), audioPackets.Load(), audioBytes.Load(), controlMessages.Load(), rtpPackets.Load(), rtpBytes.Load(), measureScreenFPS(rtpPackets.Load(), rtpFirstAt.Load(), rtpLastAt.Load()))
	if screenFrames.Load() == 0 && rtpPackets.Load() == 0 {
		return errors.New("no screen frames or RTP video received")
	}
	_ = sendSignal(ws, protocol.TypeSessionEnd, sessionID, controllerID, target.ID, protocol.SessionEndPayload{Reason: "probe complete"})
	return nil
}

func measureScreenFPS(frames, firstAt, lastAt int64) float64 {
	if frames < 2 || firstAt <= 0 || lastAt <= firstAt {
		return 0
	}
	return float64(frames-1) / time.Duration(lastAt-firstAt).Seconds()
}

func receiveSignals(ws *client.SignalConn, peer *session.Peer, accepted chan<- struct{}, failures chan<- error, mediaReady *atomic.Bool) {
	for {
		env, err := ws.Receive(context.Background())
		if err != nil {
			if mediaReady.Load() {
				fmt.Fprintf(os.Stderr, "signal disconnected; keeping media session: %v\n", err)
				return
			}
			pushFailure(failures, err)
			return
		}
		switch env.Type {
		case protocol.TypeSessionAccept:
			select {
			case accepted <- struct{}{}:
			default:
			}
		case protocol.TypeSignalAnswer:
			var payload protocol.SignalPayload
			if err := env.DecodePayload(&payload); err != nil {
				continue
			}
			if err := peer.SetAnswer(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: payload.SDP}); err != nil {
				pushFailure(failures, err)
				return
			}
		case protocol.TypeSignalICE:
			var payload protocol.ICEPayload
			if err := env.DecodePayload(&payload); err != nil {
				continue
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
			if err := peer.AddICECandidate(init); err != nil {
				continue
			}
		case protocol.TypeSessionReject:
			var payload protocol.SessionAcceptPayload
			_ = env.DecodePayload(&payload)
			reason := payload.Reason
			if reason == "" {
				reason = "session rejected"
			}
			pushFailure(failures, errors.New(reason))
			return
		case protocol.TypeSessionEnd:
			pushFailure(failures, errors.New("session ended by peer"))
			return
		case protocol.TypeError:
			var payload protocol.ErrorPayload
			_ = env.DecodePayload(&payload)
			pushFailure(failures, errors.New(payload.Message))
			return
		}
	}
}

func waitFor(ctx context.Context, accepted, connected <-chan struct{}, failures <-chan error, acceptedName, connectedName string) error {
	acceptedOK := false
	connectedOK := false
	for !acceptedOK || !connectedOK {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for %s/%s", acceptedName, connectedName)
		case err := <-failures:
			return err
		case <-accepted:
			acceptedOK = true
		case <-connected:
			connectedOK = true
		}
	}
	return nil
}

func sendSignal(ws *client.SignalConn, messageType protocol.Type, sessionID, controllerID, targetID string, payload any) error {
	env, err := protocol.NewEnvelope(messageType, sessionID, controllerID, targetID, payload)
	if err != nil {
		return err
	}
	return ws.Send(context.Background(), env)
}

func pushFailure(ch chan<- error, err error) {
	select {
	case ch <- err:
	default:
	}
}

func ensureControllerDevice(ctx context.Context, c *client.Client, path string) (string, error) {
	id, err := identity.LoadOrCreate(path)
	if err != nil {
		return "", err
	}
	publicKey, err := id.PublicBundle()
	if err != nil {
		return "", err
	}
	devices, err := c.ListDevices(ctx)
	if err != nil {
		return "", err
	}
	for _, device := range devices {
		if device.ID == id.DeviceID {
			return device.ID, nil
		}
	}
	device, err := c.CreateDevice(ctx, "DeskPeer Probe", runtime.GOOS, publicKey, "controller")
	if err != nil {
		return "", err
	}
	id.DeviceID = device.ID
	if err := id.Save(path); err != nil {
		return "", err
	}
	return device.ID, nil
}

func selectTarget(ctx context.Context, c *client.Client, controllerID, wanted string) (client.Device, error) {
	devices, err := c.ListDevices(ctx)
	if err != nil {
		return client.Device{}, err
	}
	for _, device := range devices {
		if device.ID == controllerID {
			continue
		}
		if wanted == "" || device.ID == wanted || device.Name == wanted {
			return device, nil
		}
	}
	return client.Device{}, fmt.Errorf("target device %q not found", wanted)
}

func loadCredentials() (string, string, error) {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_CREDENTIALS_FILE")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", "", fmt.Errorf("read credentials: %w", err)
		}
		values := map[string]string{}
		for _, line := range strings.Split(string(data), "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok {
				values[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
			}
		}
		email, password := values["email"], values["password"]
		if email == "" || password == "" {
			return "", "", errors.New("credentials file must contain email and password")
		}
		return email, password, nil
	}
	email := strings.TrimSpace(os.Getenv("DESKPEER_EMAIL"))
	password := os.Getenv("DESKPEER_PASSWORD")
	if email == "" || password == "" {
		return "", "", errors.New("DESKPEER_EMAIL/DESKPEER_PASSWORD or DESKPEER_CREDENTIALS_FILE required")
	}
	return email, password, nil
}

func defaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "DeskPeer", "agent.json")
}

func defaultIdentityPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "probe-identity.json"
	}
	return filepath.Join(dir, "DeskPeer", "probe-identity.json")
}
