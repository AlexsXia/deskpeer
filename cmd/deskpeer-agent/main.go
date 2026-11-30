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
	"net/http"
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
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/permission"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/sessionstore"
	"syngnat.top/deskpeer/internal/unattended"
	"syngnat.top/deskpeer/internal/videostream"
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
	hostStatePath   string
	hostCommandPath string
	prompter        consent.Prompter
	ensureAuth      func(context.Context) error
	refreshAuth     func(context.Context, bool) error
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
	agent            *agent
	id               string
	controllerID     string
	peer             *session.Peer
	channels         session.Channels
	permissions      protocol.Permissions
	iceMu            sync.Mutex
	remoteOfferReady bool
	pendingRemoteICE []webrtc.ICECandidateInit

	cancel           context.CancelFunc
	cancelOnce       sync.Once
	doneOnce         sync.Once
	startOnce        sync.Once
	hostPresenceOnce sync.Once
	done             chan struct{}
	hostStartedAt    time.Time

	monitorID  atomic.Int32
	monitorsMu sync.RWMutex
	monitors   []capture.Monitor
	sequence   atomic.Uint32

	clipboardOnce       sync.Once
	clipboardMu         sync.Mutex
	clipboardHash       [32]byte
	clipboardEnabled    atomic.Bool
	clipboardFileMu     sync.Mutex
	clipboardFileCancel context.CancelFunc
	clipboardFileSeq    uint64
	audioSystemEnabled  atomic.Bool
	audioMicEnabled     atomic.Bool
	audioMu             sync.Mutex
	audioCancels        map[audio.Source]context.CancelFunc

	fileOnce            sync.Once
	fileRx              *filetransfer.Receiver
	incomingFileActive  atomic.Bool
	outgoingFileActive  atomic.Bool
	filesReady          atomic.Bool
	clipboardBatch      filetransfer.ClipboardBatch
	sendFilesMu         sync.Mutex
	relayTransport      atomic.Bool
	videoSettings       atomic.Pointer[protocol.VideoSettings]
	videoChanged        chan struct{}
	videoFallback       chan struct{}
	videoFallbackOnce   sync.Once
	videoBitrateScale   atomic.Uint32
	lastBitrateChange   atomic.Int64
	lastKeyframeRequest atomic.Int64
	videoRTP            atomic.Bool
	videoTracks         map[protocol.VideoCodec]*webrtc.TrackLocalStaticRTP
	videoSenders        map[protocol.VideoCodec]*webrtc.RTPSender
	videoPacketizers    map[protocol.VideoCodec]*videostream.Packetizer
	videoCodec          atomic.Value
	videoCodecs         []protocol.VideoCodec
	videoPolicyMu       sync.Mutex
	ffmpegPath          string
	lastCaptureError    atomic.Int64
	lastInputError      atomic.Int64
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
	if len(args) > 0 && args[0] == "doctor" {
		if err := runDoctor(args[1:]); err != nil {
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
		writeAgentExitError(err)
		os.Exit(1)
	}
}

func writeAgentExitError(err error) {
	fmt.Fprintln(os.Stderr, "deskpeer-agent:", err)
	path := strings.TrimSpace(os.Getenv("DESKPEER_LOG_FILE"))
	if path == "" {
		return
	}
	file, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if openErr != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "time=%s level=ERROR msg=\"agent exited\" err=%q\n", time.Now().Format(time.RFC3339), err)
}

func run() error {
	baseURL := strings.TrimSpace(os.Getenv("DESKPEER_URL"))
	if baseURL == "" {
		baseURL = defaultServerURL
	}
	if envFlag("DESKPEER_SHARE_ONLY") {
		return runShareOnly(baseURL)
	}
	email, password, credentialErr := loadCredentials()
	var savedSession sessionstore.Session
	if credentialErr != nil {
		var sessionErr error
		savedSession, sessionErr = sessionstore.LoadSession(sessionstore.DefaultPath())
		if sessionErr != nil {
			return credentialErr
		}
	}

	logger, closeLog, err := newAgentLogger()
	if err != nil {
		return fmt.Errorf("open agent log: %w", err)
	}
	defer closeLog()
	startParentWatch(logger)
	logger.Info("starting agent", "url", baseURL, "session", savedSession.RefreshToken != "")
	writeStartupPermissionReport(logger)
	c := client.New(baseURL)
	persistSession := func() {
		access, refresh, expiresAt := c.Session()
		if refresh == "" {
			return
		}
		saved := sessionstore.Session{RefreshToken: refresh}
		if access != "" && expiresAt.After(time.Now().Add(30*time.Second)) {
			saved.AccessToken = access
			saved.AccessExpiresAt = expiresAt.UTC()
		}
		if err := sessionstore.SaveSession(sessionstore.DefaultPath(), saved); err != nil {
			logger.Warn("save agent session", "err", err)
		}
	}
	loginCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	var user client.User
	if savedSession.RefreshToken != "" {
		c.SetSession(savedSession.AccessToken, savedSession.RefreshToken, savedSession.AccessExpiresAt)
		if c.AccessValid(time.Now(), 30*time.Second) {
			user, err = c.Me(loginCtx)
		}
		if user.ID == "" {
			c.SetSession("", savedSession.RefreshToken, time.Time{})
			if err := c.Refresh(loginCtx); err != nil {
				cancel()
				logger.Error("restore session failed", "err", err)
				return fmt.Errorf("restore agent session: %w", err)
			}
			persistSession()
			user, err = c.Me(loginCtx)
		}
	} else {
		user, err = c.Login(loginCtx, email, password)
		if err == nil {
			persistSession()
		}
	}
	cancel()
	if err != nil {
		logger.Error("authentication failed", "err", err)
		return fmt.Errorf("authenticate: %w", err)
	}
	logger.Info("signed in", "user", user.Email)
	var refreshMu sync.Mutex
	refreshAuth := func(ctx context.Context, force bool) error {
		return refreshAgentSession(ctx, c, &refreshMu, sessionstore.DefaultPath(), force, email, password, persistSession, agentRefreshRetryDelay)
	}
	ensureAuth := func(ctx context.Context) error {
		return refreshAuth(ctx, false)
	}

	id, err := identity.LoadOrCreate(identityPath())
	if err != nil {
		return fmt.Errorf("load identity: %w", err)
	}
	a := &agent{
		client: c, identity: id, injector: input.New(), log: logger, forceRelay: envFlag("DESKPEER_FORCE_TURN"),
		gate: unattended.NewGate(), statePath: unattendedPath(),
		hostStatePath: hostsession.StatePath(), hostCommandPath: hostsession.CommandPath(),
		prompter: newApprovalPrompter(), pending: make(map[string]*pendingApproval),
		ensureAuth: ensureAuth, refreshAuth: refreshAuth,
	}
	logger.Info("turn settings", "force_turn", a.forceRelay, "turn_ip", os.Getenv("DESKPEER_TURN_IP"))
	deviceID, err := a.ensureDevice(context.Background())
	if err != nil {
		return err
	}
	logger.Info("device ready", "device_id", deviceID, "name", deviceName())

	guestCtx, guestCancel := context.WithCancel(context.Background())
	defer guestCancel()
	go a.runGuestCodeLoop(guestCtx, deviceID, func(ctx context.Context) (client.GuestCode, error) {
		if err := ensureAuth(ctx); err != nil {
			return client.GuestCode{}, err
		}
		return a.client.CreateGuestCode(ctx, deviceID)
	})

	wsCtx, wsCancel := context.WithCancel(context.Background())
	defer wsCancel()
	go a.watchHostCommands(wsCtx)
	backoff := time.Second
	for {
		refreshCtx, refreshCancel := context.WithTimeout(context.Background(), 20*time.Second)
		if err := ensureAuth(refreshCtx); err != nil {
			refreshCancel()
			logger.Warn("token refresh failed", "err", err)
			time.Sleep(backoff)
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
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
		connCtx, connCancel := context.WithCancel(wsCtx)
		go a.keepSignalAlive(connCtx, ws)
		err = a.listen(connCtx, ws)
		connCancel()
		_ = ws.Close()
		logger.Warn("signal disconnected; reconnecting", "err", err)
		if backoff < 30*time.Second {
			backoff *= 2
		}
		time.Sleep(backoff)
	}
}

func (a *agent) keepSignalAlive(ctx context.Context, ws *client.SignalConn) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := ws.Ping(pingCtx)
			cancel()
			if err != nil {
				a.log.Warn("signal heartbeat failed", "err", err)
				_ = ws.Close()
				return
			}
		}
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
	device, err := a.client.CreateDevice(ctx, deviceName(), runtime.GOOS, publicKey, "target")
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
	case protocol.SessionModeTrusted:
		return a.acceptTrustedRequest(env, mode)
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
			a.sendReject(env, "Unattended access is not enabled or the PIN is incorrect.")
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = a.ws.Send(ctx, reply)
}

const agentRefreshRetryDelay = 200 * time.Millisecond

func refreshAgentSession(
	ctx context.Context,
	c *client.Client,
	mu *sync.Mutex,
	sessionPath string,
	force bool,
	email string,
	password string,
	persistSession func(),
	retryDelay time.Duration,
) error {
	if mu != nil {
		mu.Lock()
		defer mu.Unlock()
	}
	if !force && c.AccessValid(time.Now(), 30*time.Second) {
		return nil
	}
	if retryDelay <= 0 {
		retryDelay = agentRefreshRetryDelay
	}
	currentAccess, currentRefresh, _ := c.Session()
	if sessionPath != "" {
		if latest, loadErr := sessionstore.LoadSession(sessionPath); loadErr == nil {
			if adopted, err := tryAdoptAgentDiskSession(ctx, c, latest, currentAccess); err != nil {
				return err
			} else if adopted {
				return nil
			}
			if latest.RefreshToken != "" && latest.RefreshToken != currentRefresh {
				c.SetSession("", latest.RefreshToken, time.Time{})
				currentRefresh = latest.RefreshToken
			}
		}
	}
	if err := c.Refresh(ctx); err == nil {
		if persistSession != nil {
			persistSession()
		}
		return nil
	}
	if sessionPath != "" {
		for attempt := 0; attempt < 3; attempt++ {
			if err := sleepWithContext(ctx, retryDelay); err != nil {
				return err
			}
			latest, loadErr := sessionstore.LoadSession(sessionPath)
			if loadErr != nil || latest.RefreshToken == "" || latest.RefreshToken == currentRefresh {
				continue
			}
			currentRefresh = latest.RefreshToken
			if adopted, err := tryAdoptAgentDiskSession(ctx, c, latest, currentAccess); err != nil {
				return err
			} else if adopted {
				return nil
			}
			c.SetSession("", latest.RefreshToken, time.Time{})
			if err := c.Refresh(ctx); err == nil {
				if persistSession != nil {
					persistSession()
				}
				return nil
			}
		}
	}
	if password == "" {
		return errors.New("agent session expired")
	}
	if _, err := c.Login(ctx, email, password); err != nil {
		return err
	}
	if persistSession != nil {
		persistSession()
	}
	return nil
}

func tryAdoptAgentDiskSession(ctx context.Context, c *client.Client, latest sessionstore.Session, skipAccess string) (bool, error) {
	if latest.AccessToken == "" || latest.AccessToken == skipAccess {
		return false, nil
	}
	if !latest.AccessExpiresAt.After(time.Now().Add(30 * time.Second)) {
		return false, nil
	}
	c.SetSession(latest.AccessToken, latest.RefreshToken, latest.AccessExpiresAt)
	if _, err := c.Me(ctx); err != nil {
		if agentAuthInvalid(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (a *agent) handleOffer(env protocol.Envelope) error {
	a.offerMu.Lock()
	defer a.offerMu.Unlock()
	return a.handleOfferLocked(env)
}

func (a *agent) iceCredentials(ctx context.Context) (client.ICECredentials, error) {
	if a.ensureAuth != nil {
		if err := a.ensureAuth(ctx); err != nil {
			return client.ICECredentials{}, fmt.Errorf("refresh auth before ICE: %w", err)
		}
	}
	creds, err := a.client.ICE(ctx)
	if err == nil || !agentAuthInvalid(err) || a.refreshAuth == nil {
		return creds, err
	}
	if refreshErr := a.refreshAuth(ctx, true); refreshErr != nil {
		return client.ICECredentials{}, fmt.Errorf("refresh rejected ICE token: %w", refreshErr)
	}
	return a.client.ICE(ctx)
}

func agentAuthInvalid(err error) bool {
	var httpErr *client.HTTPError
	return errors.As(err, &httpErr) && httpErr.Status == http.StatusUnauthorized
}

func offerFailureReason(err error) string {
	if err == nil {
		return "Remote device could not initialize the WebRTC media session."
	}
	if agentAuthInvalid(err) || strings.Contains(err.Error(), "agent session expired") {
		return "Remote device authentication expired. Sign in again on the target PC."
	}
	if strings.Contains(err.Error(), "ICE credentials") {
		return "Remote device could not obtain ICE credentials."
	}
	return "Remote device could not initialize the WebRTC media session."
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
	failOffer := func(ls *liveSession, err error) error {
		if ls != nil {
			ls.close()
			a.mu.Lock()
			if a.current == ls {
				a.current = nil
			}
			a.mu.Unlock()
		}
		a.sendReject(env, offerFailureReason(err))
		return err
	}
	var payload protocol.SignalPayload
	if err := env.DecodePayload(&payload); err != nil {
		return failOffer(nil, err)
	}
	if payload.SDP == "" {
		return failOffer(nil, errors.New("empty offer SDP"))
	}
	iceCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	creds, err := a.iceCredentials(iceCtx)
	if err == nil {
		creds = client.OverrideTurnIP(creds, os.Getenv("DESKPEER_TURN_IP"))
		a.log.Info("ice credentials", "urls", len(creds.URLs), "force_turn", a.forceRelay)
		a.log.Info("ice urls", "urls", creds.URLs)
	}
	cancel()
	if err != nil {
		return failOffer(nil, fmt.Errorf("get ICE credentials: %w", err))
	}
	peer, err := session.NewWithOptions(creds, session.Options{ForceRelay: a.forceRelay})
	if err != nil {
		return failOffer(nil, err)
	}
	ls := &liveSession{agent: a, id: env.SessionID, controllerID: env.DeviceID, peer: peer, done: make(chan struct{}), videoChanged: make(chan struct{}, 1), videoFallback: make(chan struct{}), audioCancels: make(map[audio.Source]context.CancelFunc)}
	ls.monitorID.Store(-1)
	ls.videoBitrateScale.Store(100)
	a.mu.Lock()
	old := a.current
	a.current = ls
	a.mu.Unlock()
	if old != nil {
		old.close()
	}
	pendingICE, permissions := a.takePendingForOffer(env.SessionID, env.DeviceID)
	ls.permissions = permissions
	ls.clipboardEnabled.Store(permissions.Clipboard)
	ls.audioSystemEnabled.Store(permissions.AudioSystem)
	ls.audioMicEnabled.Store(permissions.AudioMic)

	peer.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		a.log.Info("peer state", "state", state.String())
		if state == webrtc.PeerConnectionStateConnected {
			go ls.detectRelayTransport(peer)
			ls.startHostPresence()
		}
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
	if err := peer.SetRemoteOffer(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: payload.SDP}); err != nil {
		return failOffer(ls, err)
	}
	ls.markRemoteOfferReady(pendingICE)
	if (runtime.GOOS == "windows" || runtime.GOOS == "darwin") && strings.Contains(payload.SDP, "m=video") {
		if ffmpeg, ffmpegErr := mediaexec.FindFFmpeg(); ffmpegErr == nil {
			offered, parseErr := session.VideoCodecsFromSDP(payload.SDP)
			if parseErr != nil {
				a.log.Warn("parse video codecs from offer", "err", parseErr)
			}
			supported := a.videoCodecCapabilities()
			ls.videoTracks = make(map[protocol.VideoCodec]*webrtc.TrackLocalStaticRTP)
			ls.videoSenders = make(map[protocol.VideoCodec]*webrtc.RTPSender)
			ls.videoPacketizers = make(map[protocol.VideoCodec]*videostream.Packetizer)
			var setupErr error
			for _, codec := range offered {
				if !protocol.VideoCodecSupported(codec, supported) {
					setupErr = fmt.Errorf("unsupported offered codec %s", codec)
					break
				}
			}
			if setupErr == nil {
				for _, codec := range offered {
					track, sender, trackErr := peer.AddVideoTrack(codec)
					if trackErr != nil {
						setupErr = fmt.Errorf("add %s track: %w", codec, trackErr)
						break
					}
					ls.videoTracks[codec] = track
					ls.videoSenders[codec] = sender
					ls.videoCodecs = append(ls.videoCodecs, codec)
					go ls.readVideoRTCP(sender)
				}
			}
			if setupErr != nil {
				for _, sender := range ls.videoSenders {
					if err := peer.RemoveTrack(sender); err != nil {
						a.log.Warn("rollback video track", "err", err)
					}
				}
				ls.videoTracks = make(map[protocol.VideoCodec]*webrtc.TrackLocalStaticRTP)
				ls.videoSenders = make(map[protocol.VideoCodec]*webrtc.RTPSender)
				ls.videoPacketizers = make(map[protocol.VideoCodec]*videostream.Packetizer)
				ls.videoCodecs = nil
				ls.videoRTP.Store(false)
				a.log.Warn("video disabled: could not bind every offered codec", "err", setupErr, "offered", offered)
			}
			if setupErr == nil && len(ls.videoCodecs) > 0 {
				ls.setVideoCodec(ls.videoCodecs[0])
				ls.ffmpegPath = ffmpeg
				ls.videoRTP.Store(true)
				a.log.Info("video tracks ready", "codecs", ls.videoCodecs, "ffmpeg", ffmpeg)
			} else if setupErr == nil {
				a.log.Warn("video disabled: no common RTP codec", "offered", offered, "supported", supported)
			}
		} else {
			a.log.Warn("video disabled: ffmpeg unavailable", "err", ffmpegErr)
		}
	}
	answer, err := peer.CreateAnswer(context.Background())
	if err != nil {
		return failOffer(ls, err)
	}
	reply, err := protocol.NewEnvelope(protocol.TypeSignalAnswer, env.SessionID, a.identity.DeviceID, env.DeviceID, protocol.SignalPayload{Type: "answer", SDP: answer.SDP})
	if err != nil {
		return failOffer(ls, err)
	}
	if err := a.ws.Send(context.Background(), reply); err != nil {
		return failOffer(ls, err)
	}
	a.log.Info("session accepted", "session_id", env.SessionID)
	return nil
}

func decodeICECandidate(payload protocol.ICEPayload) webrtc.ICECandidateInit {
	mid := payload.SDPMid
	index := payload.SDPMLineIndex
	init := webrtc.ICECandidateInit{Candidate: payload.Candidate}
	if mid != "" {
		init.SDPMid = &mid
	}
	if index != 0 || mid != "" {
		init.SDPMLineIndex = &index
	}
	return init
}

func (s *liveSession) addRemoteICE(init webrtc.ICECandidateInit) error {
	s.iceMu.Lock()
	if !s.remoteOfferReady {
		s.pendingRemoteICE = append(s.pendingRemoteICE, init)
		s.iceMu.Unlock()
		return nil
	}
	s.iceMu.Unlock()
	return s.peer.AddICECandidate(init)
}

func (s *liveSession) markRemoteOfferReady(queued []protocol.Envelope) {
	for _, env := range queued {
		var payload protocol.ICEPayload
		if err := env.DecodePayload(&payload); err != nil {
			continue
		}
		if err := s.peer.AddICECandidate(decodeICECandidate(payload)); err != nil {
			s.agent.log.Debug("replay pending ICE", "session_id", env.SessionID, "err", err)
		}
	}
	s.iceMu.Lock()
	s.remoteOfferReady = true
	pending := append([]webrtc.ICECandidateInit(nil), s.pendingRemoteICE...)
	s.pendingRemoteICE = nil
	s.iceMu.Unlock()
	for _, candidate := range pending {
		if err := s.peer.AddICECandidate(candidate); err != nil {
			s.agent.log.Debug("replay buffered ICE", "session_id", s.id, "err", err)
		}
	}
}

func (a *agent) handleICE(env protocol.Envelope) error {
	var payload protocol.ICEPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()
	if current == nil || current.peer == nil || current.id != env.SessionID {
		a.holdICEForApproval(env)
		return nil
	}
	return current.addRemoteICE(decodeICECandidate(payload))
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
	if current == nil || (sessionID != "" && current.id != sessionID) {
		return
	}
	current.close()
}

func (s *liveSession) attachDataChannel(dc *webrtc.DataChannel) {
	switch dc.Label() {
	case protocol.DataChannelControl:
		s.channels.Control = dc
		dc.OnOpen(func() {
			s.sendPermissions()
			s.sendMonitors()
			s.sendVideoPolicy()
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
		if !s.permissions.Mouse && !s.permissions.Keyboard {
			dc.OnOpen(func() { _ = dc.Close() })
			return
		}
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			var event input.Event
			if err := json.Unmarshal(msg.Data, &event); err != nil {
				return
			}
			if !s.inputAllowed(event.Type) {
				return
			}
			event, mapErr := s.mapInput(event)
			if mapErr != nil {
				s.agent.log.Debug("input mapping rejected", "err", mapErr)
				return
			}
			if err := s.agent.injector.Inject(event); err != nil {
				s.reportInputError(err)
			}
		})
	case protocol.DataChannelClipboard:
		s.channels.Clipboard = dc
		if !s.permissions.Clipboard && !s.permissions.ClipboardFiles {
			dc.OnOpen(func() { _ = dc.Close() })
			return
		}
		dc.OnOpen(func() {
			s.clipboardOnce.Do(s.startClipboard)
		})
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			s.handleClipboard(msg.Data)
		})
	case protocol.DataChannelFiles:
		s.channels.Files = dc
		if !s.permissions.Files {
			dc.OnOpen(func() { _ = dc.Close() })
			return
		}
		dc.OnOpen(func() { s.filesReady.Store(true) })
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			s.handleFile(msg.Data)
		})
	case protocol.DataChannelAudioSystem:
		s.channels.AudioSystem = dc
		if !s.permissions.AudioSystem {
			dc.OnOpen(func() { _ = dc.Close() })
			return
		}
		dc.OnOpen(func() { s.startAudio(audio.SourceSystem) })
	case protocol.DataChannelAudioMic:
		s.channels.AudioMic = dc
		if !s.permissions.AudioMic {
			dc.OnOpen(func() { _ = dc.Close() })
			return
		}
		dc.OnOpen(func() { s.startAudio(audio.SourceMicrophone) })
	}
}

func (s *liveSession) sendMonitors() {
	monitors := s.monitorList()
	out := make([]protocol.MonitorInfo, 0, len(monitors))
	for _, monitor := range monitors {
		out = append(out, protocol.MonitorInfo{
			ID: monitor.ID, Name: monitor.Name, Width: monitor.Bounds.Dx(), Height: monitor.Bounds.Dy(), RefreshRate: monitor.RefreshRate, Primary: monitor.Primary,
		})
	}
	if err := session.SendControl(s.channels.Control, protocol.ControlMessage{Type: protocol.ControlMonitors, Monitors: out}); err != nil {
		s.agent.log.Debug("send monitors", "err", err)
	}
}

func (s *liveSession) inputAllowed(eventType string) bool {
	switch eventType {
	case "mouse":
		return s.permissions.Mouse
	case "key", "text":
		return s.permissions.Keyboard
	default:
		return true
	}
}

func (s *liveSession) sendPermissions() {
	if s.channels.Control == nil {
		return
	}
	permissions := s.permissions
	_ = session.SendControl(s.channels.Control, protocol.ControlMessage{Type: protocol.ControlPermissions, Permissions: &permissions})
}

func (s *liveSession) sendVideoPolicy() {
	if s.channels.Control == nil {
		return
	}
	s.videoPolicyMu.Lock()
	defer s.videoPolicyMu.Unlock()
	settings := s.currentVideoSettings()
	relay := s.relayTransport.Load()
	codec := s.currentVideoCodec()
	width, height := videoFrameSize(settings, relay)
	transport := protocol.VideoTransport(protocol.VideoCodecJPEG)
	fps := effectiveScreenFPS(settings.FPS, width, height, relay)
	if s.videoRTP.Load() {
		width, height = videoFrameSizeForCodec(settings, relay, codec)
		transport = protocol.VideoTransport(codec)
		fps = effectiveVideoFPS(codec, settings.FPS, width, height, relay)
		if s.fileTransferActive() {
			fps = min(fps, 15)
		}
	} else {
		codec = protocol.VideoCodecJPEG
		if s.fileTransferActive() {
			fps = 1
		}
	}
	_ = session.SendControl(s.channels.Control, protocol.ControlMessage{
		Type: protocol.ControlVideoStatus, Transport: transport, Codec: codec, Codecs: s.videoCodecs,
		Video: &protocol.VideoSettings{FPS: fps, Width: width, Height: height, Codec: codec},
	})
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
			s.applyVideoSettings(nil)
		}
	case protocol.ControlVideo:
		if message.Video != nil {
			s.applyVideoSettings(message.Video)
		}
	case protocol.ControlClipboardState:
		if message.Enabled != nil && s.permissions.Clipboard {
			s.clipboardEnabled.Store(*message.Enabled)
		}
	case protocol.ControlAudioSystem:
		if message.Enabled != nil {
			enabled := *message.Enabled && s.permissions.AudioSystem
			s.audioSystemEnabled.Store(enabled)
			if enabled {
				s.startAudio(audio.SourceSystem)
			} else {
				s.stopAudio(audio.SourceSystem)
			}
		}
	case protocol.ControlAudioMic:
		if message.Enabled != nil {
			enabled := *message.Enabled && s.permissions.AudioMic
			s.audioMicEnabled.Store(enabled)
			if enabled {
				s.startAudio(audio.SourceMicrophone)
			} else {
				s.stopAudio(audio.SourceMicrophone)
			}
		}
	case protocol.ControlVideoFallback:
		s.fallbackVideo(message.Message, message.Codec)
	case protocol.ControlFileProgress:
		s.agent.log.Debug("controller file status", "file_id", message.FileID, "name", message.FileName, "sent", message.Sent, "total", message.Total)
	case protocol.ControlError:
		s.agent.log.Warn("controller reported error", "message", message.Message)
	}
}

func (s *liveSession) startAudio(source audio.Source) {
	if (source == audio.SourceSystem && (!s.permissions.AudioSystem || !s.audioSystemEnabled.Load())) || (source == audio.SourceMicrophone && (!s.permissions.AudioMic || !s.audioMicEnabled.Load())) {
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
			s.agent.log.Warn("audio capture stopped", "source", source, "err", err)
			s.sendControlError(protocol.ErrorCodeAudioCapture, "Audio capture unavailable: "+err.Error())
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
	if !s.permissions.Files {
		return
	}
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
		s.sendControlError(protocol.ErrorCodeFileTransfer, "File transfer: "+err.Error())
		s.setIncomingFileActive(false)
		return
	}
	switch event.Type {
	case "start":
		s.setIncomingFileActive(true)
	case "cancel":
		s.setIncomingFileActive(false)
	case "progress", "complete":
		_ = session.SendControl(s.channels.Control, protocol.ControlMessage{
			Type: protocol.ControlFileProgress, FileID: event.Manifest.ID, FileName: event.Manifest.Name, Sent: event.Sent, Total: event.Total,
		})
		if event.Type == "complete" {
			s.setIncomingFileActive(false)
			s.agent.log.Info("file received", "name", event.Manifest.Name, "path", event.Path)
			if event.Manifest.Purpose == filetransfer.PurposeClipboard && s.permissions.ClipboardFiles && s.permissions.Files {
				if paths, ready := s.clipboardBatch.Add(event); ready {
					s.setClipboardFiles(paths)
				}
			}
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
func (s *liveSession) startClipboardFiles(paths []string) {
	ctx, cancel := context.WithCancel(context.Background())
	s.clipboardFileMu.Lock()
	previous := s.clipboardFileCancel
	seq := s.clipboardFileSeq + 1
	s.clipboardFileSeq = seq
	s.clipboardFileCancel = cancel
	s.clipboardFileMu.Unlock()
	if previous != nil {
		previous()
	}
	go func() {
		select {
		case <-s.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	go func() {
		defer func() {
			s.clipboardFileMu.Lock()
			if s.clipboardFileSeq == seq {
				s.clipboardFileCancel = nil
			}
			s.clipboardFileMu.Unlock()
			cancel()
		}()
		s.sendClipboardFiles(ctx, paths)
	}()
}

func (s *liveSession) cancelClipboardFiles() {
	s.clipboardFileMu.Lock()
	cancel := s.clipboardFileCancel
	s.clipboardFileCancel = nil
	s.clipboardFileSeq++
	s.clipboardFileMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *liveSession) sendClipboardFiles(ctx context.Context, paths []string) {
	s.sendFilesMu.Lock()
	defer s.sendFilesMu.Unlock()
	if ctx.Err() != nil || !s.permissions.ClipboardFiles || !s.permissions.Files || !s.filesReady.Load() || s.channels.Files == nil {
		return
	}
	s.setOutgoingFileActive(true)
	defer s.setOutgoingFileActive(false)
	err := filetransfer.SendClipboardBatch(ctx.Done(), paths, s.channels.Files.Send, s.channels.Files.BufferedAmount, func(event filetransfer.Event) {
		s.agent.log.Debug("clipboard file progress", "name", event.Manifest.Name, "sent", event.Sent, "total", event.Total)
	})
	if err != nil && ctx.Err() == nil {
		s.agent.log.Warn("clipboard file transfer failed", "err", err)
	}
}

func (s *liveSession) sendFileToController(path string) {
	if !s.permissions.Files || !s.filesReady.Load() || s.channels.Files == nil {
		return
	}
	s.sendFilesMu.Lock()
	defer s.sendFilesMu.Unlock()
	s.setOutgoingFileActive(true)
	defer s.setOutgoingFileActive(false)
	manifest, err := filetransfer.SendFile(s.done, path, s.channels.Files.Send, s.channels.Files.BufferedAmount, func(event filetransfer.Event) {
		s.agent.log.Debug("file send progress", "name", event.Manifest.Name, "sent", event.Sent, "total", event.Total)
	})
	if err != nil {
		s.agent.log.Warn("file send failed", "name", manifest.Name, "err", err)
		return
	}
	s.agent.log.Info("file frames sent to controller; awaiting receiver", "name", manifest.Name, "size", manifest.Size)
}

func (s *liveSession) setClipboardFiles(paths []string) {
	data, err := clipboard.EncodeFiles(paths)
	if err != nil {
		s.agent.log.Warn("encode clipboard files", "err", err)
		return
	}
	sum, err := clipboard.FilesHash(paths)
	if err != nil {
		s.agent.log.Warn("hash clipboard files", "err", err)
		return
	}
	s.clipboardMu.Lock()
	s.clipboardHash = sum
	s.clipboardMu.Unlock()
	if err := clipboard.New().Write(clipboard.KindFiles, data); err != nil {
		s.agent.log.Warn("write clipboard files", "err", err)
	}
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
		if (!s.permissions.Clipboard && !s.permissions.ClipboardFiles) || s.channels.Clipboard == nil || s.channels.Clipboard.BufferedAmount() > 2<<20 {
			continue
		}
		kind, data, err := backend.Read()
		if err != nil || len(data) == 0 || len(data) > clipboard.MaxBytes {
			continue
		}
		var sum [32]byte
		var paths []string
		if kind == clipboard.KindFiles {
			paths, err = clipboard.DecodeFiles(data)
			if err != nil {
				continue
			}
			sum, err = clipboard.FilesHash(paths)
			if err != nil {
				continue
			}
		} else {
			sum = clipboardHash(kind, data)
		}
		s.clipboardMu.Lock()
		same := sum == s.clipboardHash
		s.clipboardMu.Unlock()
		if same {
			continue
		}
		if kind == clipboard.KindFiles {
			if !s.permissions.ClipboardFiles || !s.permissions.Files || !s.filesReady.Load() || s.channels.Files == nil {
				continue
			}
			s.clipboardMu.Lock()
			s.clipboardHash = sum
			s.clipboardMu.Unlock()
			s.startClipboardFiles(paths)
			continue
		}
		if !s.permissions.Clipboard || !s.clipboardEnabled.Load() {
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
	if !s.permissions.Clipboard || !s.clipboardEnabled.Load() {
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
	if runtime.GOOS == "darwin" {
		snapshot := permission.Check()
		if snapshot.ScreenRecording != permission.StatusGranted {
			s.agent.log.Warn("macOS Screen Recording preflight is not granted; verifying with the actual capture path")
		}
	}
	if len(s.videoTracks) > 0 && s.videoRTP.Load() {
		go s.videoLoop(ctx)
		return
	}
	go s.captureLoop(ctx)
}

func (s *liveSession) currentMonitor() (capture.Monitor, bool) {
	monitors := s.monitorList()
	if len(monitors) == 0 {
		return capture.Monitor{}, false
	}
	monitorID := int(s.monitorID.Load())
	if monitorID < 0 {
		monitorID = monitors[0].ID
		s.monitorID.Store(int32(monitorID))
	}
	monitor, err := capture.SelectMonitor(monitors, monitorID)
	return monitor, err == nil
}

func (s *liveSession) applyVideoSettings(settings *protocol.VideoSettings) protocol.VideoSettings {
	monitor, ok := s.currentMonitor()
	if !ok {
		return protocol.VideoSettings{}
	}
	normalized := protocol.NormalizeVideoSettings(settings, monitor.Bounds.Dx(), monitor.Bounds.Dy(), monitor.RefreshRate)
	if normalized.Codec == protocol.VideoCodecJPEG {
		s.videoSettings.Store(&normalized)
		if s.videoRTP.Load() {
			s.switchToJPEG()
		}
		return normalized
	}
	if len(s.videoCodecs) > 0 {
		active := s.currentVideoCodec()
		requested := normalized.Codec
		switch {
		case requested == protocol.VideoCodecAuto:
			active = s.videoCodecs[0]
		case protocol.VideoCodecSupported(requested, s.videoCodecs):
			active = requested
		case !protocol.VideoCodecSupported(active, s.videoCodecs):
			active = s.videoCodecs[0]
		}
		if active != s.currentVideoCodec() {
			s.setVideoCodec(active)
		}
		normalized.Codec = active
	}
	s.videoSettings.Store(&normalized)
	if s.videoChanged != nil {
		select {
		case s.videoChanged <- struct{}{}:
		default:
		}
	}
	s.agent.log.Info("video settings", "fps", normalized.FPS, "width", normalized.Width, "height", normalized.Height, "codec", normalized.Codec, "refresh_hz", monitor.RefreshRate)
	return normalized
}

func (s *liveSession) currentVideoSettings() protocol.VideoSettings {
	if settings := s.videoSettings.Load(); settings != nil {
		return *settings
	}
	return s.applyVideoSettings(nil)
}

func scaleFrameToFit(src image.Image, targetWidth, targetHeight int) image.Image {
	if targetWidth <= 0 || targetHeight <= 0 {
		return src
	}
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= targetWidth && height <= targetHeight {
		return src
	}
	if width*targetHeight > height*targetWidth {
		targetHeight = max(1, height*targetWidth/width)
	} else {
		targetWidth = max(1, width*targetHeight/height)
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)
	return dst
}

const (
	relayMaxFrameWidth  = 1280
	relayMaxFrameHeight = 720
)

func videoFrameSize(settings protocol.VideoSettings, relay bool) (int, int) {
	width, height := settings.Width, settings.Height
	if relay {
		width = min(width, relayMaxFrameWidth)
		height = min(height, relayMaxFrameHeight)
	}
	// YUV 4:2:0 needs whole chroma pairs.
	if width > 1 {
		width &^= 1
	}
	if height > 1 {
		height &^= 1
	}
	return width, height
}

func videoFrameSizeForCodec(settings protocol.VideoSettings, relay bool, codec protocol.VideoCodec) (int, int) {
	width, height := videoFrameSize(settings, relay)
	if codec == protocol.VideoCodecJPEG || codec == protocol.VideoCodecAuto {
		return width, height
	}
	const maxWidth, maxHeight = 2560, 1440
	if width > maxWidth {
		height = max(2, height*maxWidth/width)
		width = maxWidth
	}
	if height > maxHeight {
		width = max(2, width*maxHeight/height)
		height = maxHeight
	}
	if width > 1 {
		width &^= 1
	}
	if height > 1 {
		height &^= 1
	}
	return width, height
}

func (s *liveSession) sendControlError(code protocol.ErrorCode, message string) {
	if s.channels.Control == nil {
		return
	}
	_ = session.SendControl(s.channels.Control, protocol.ControlMessage{Type: protocol.ControlError, Code: code, Message: message})
}

func (s *liveSession) reportCaptureError(err error) {
	now := time.Now().Unix()
	if now-s.lastCaptureError.Load() < 5 {
		return
	}
	s.lastCaptureError.Store(now)
	code := protocol.ErrorCodeScreenCapture
	message := "Screen capture failed: " + err.Error()
	if runtime.GOOS == "darwin" && permission.Check().ScreenRecording != permission.StatusGranted {
		code = protocol.ErrorCodeScreenPermission
		message = "Screen Recording access for DeskPeer is unavailable. In System Settings > Privacy & Security > Screen Recording, enable DeskPeer (or DeskPeer Agent if macOS lists it), then click Check again in DeskPeer."
	}
	s.agent.log.Warn("screen capture failed", "err", err)
	s.sendControlError(code, message)
}

func (s *liveSession) reportInputError(err error) {
	now := time.Now().Unix()
	if now-s.lastInputError.Load() < 5 {
		return
	}
	s.lastInputError.Store(now)
	code := protocol.ErrorCodeInput
	message := "Input injection failed: " + err.Error()
	if runtime.GOOS == "darwin" && permission.Check().Accessibility != permission.StatusGranted {
		code = protocol.ErrorCodeAccessibilityPermission
		message = "Accessibility access for DeskPeer is unavailable. In System Settings > Privacy & Security > Accessibility, enable DeskPeer (or DeskPeer Agent if macOS lists it), then click Check again in DeskPeer."
	}
	s.agent.log.Warn("input rejected", "err", err)
	s.sendControlError(code, message)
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
	lastFrameSize := ""
	lastPolicy := ""
	adaptiveQuality := defaultJPEGQuality
	for {
		if err := ctx.Err(); err != nil {
			return
		}
		settings := s.currentVideoSettings()
		relay := s.relayTransport.Load()
		frameWidth, frameHeight := videoFrameSize(settings, relay)
		fps := effectiveScreenFPS(settings.FPS, frameWidth, frameHeight, relay)
		if s.fileTransferActive() {
			fps = 1
		}
		frameInterval := time.Second / time.Duration(fps)
		if frameInterval <= 0 {
			frameInterval = time.Second
		}
		policy := fmt.Sprintf("%dx%d@%d relay=%t", frameWidth, frameHeight, fps, relay)
		if policy != lastPolicy {
			lastPolicy = policy
			s.agent.log.Info("screen delivery policy", "width", frameWidth, "height", frameHeight, "fps", fps, "relay", relay, "jpeg_quality", adaptiveQuality)
			s.sendVideoPolicy()
		}

		frameKey := fmt.Sprintf("%dx%d", frameWidth, frameHeight)
		if frameKey != lastFrameSize {
			lastFrameSize = frameKey
			if relay && (frameWidth != settings.Width || frameHeight != settings.Height) {
				s.agent.log.Info("relay frame size capped", "width", frameWidth, "height", frameHeight, "requested_width", settings.Width, "requested_height", settings.Height)
			}
		}

		started := time.Now()
		screen := s.channels.Screen
		bufferLimit := screenQueueLimit(relay)
		if screen != nil && screen.BufferedAmount() <= bufferLimit/2 {
			monitorID := int(s.monitorID.Load())
			frame, err := backend.Capture(ctx, monitorID)
			if err == nil {
				img := scaleFrameToFit(frame.Image, frameWidth, frameHeight)
				quality := adaptiveQuality
				if s.fileTransferActive() {
					quality = 40
				}
				var buf bytes.Buffer
				if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err == nil {
					bounds := img.Bounds()
					if !s.fileTransferActive() {
						adaptiveQuality = nextJPEGQuality(adaptiveQuality, buf.Len(), targetJPEGBytes(bounds.Dx(), bounds.Dy(), relay))
					}
					if screen.BufferedAmount() <= bufferLimit {
						packet := session.EncodeScreenFrame(s.sequence.Add(1), frame.CapturedAt, frame.MonitorID, bounds.Dx(), bounds.Dy(), buf.Bytes())
						if err := screen.Send(packet); err != nil {
							s.agent.log.Warn("screen send failed", "err", err)
							return
						}
					}
				}
			} else {
				s.reportCaptureError(err)
			}
		}
		wait := frameInterval - time.Since(started)
		if wait < 10*time.Millisecond {
			wait = 10 * time.Millisecond
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.videoChanged:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		case <-timer.C:
		}
	}
}
func (s *liveSession) close() {
	s.cancelClipboardFiles()
	if s.fileRx != nil {
		_ = s.fileRx.Close()
	}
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
		s.agent.sessionClosed(s)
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
