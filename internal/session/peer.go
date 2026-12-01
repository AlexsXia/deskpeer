package session

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
)

type Options struct {
	ForceRelay bool
	P2POnly    bool
}

type Peer struct {
	pc        *webrtc.PeerConnection
	p2pOnly   bool
	relayOnly bool
}

func New(creds client.ICECredentials) (*Peer, error) {
	return NewWithOptions(creds, Options{})
}

func NewWithOptions(creds client.ICECredentials, options Options) (*Peer, error) {
	iceServers := buildICEServers(creds, options)
	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetSCTPMaxMessageSize(16 << 20)
	settingEngine.SetSCTPRTOMax(400 * time.Millisecond)
	settingEngine.SetRelayAcceptanceMinWait(relayAcceptanceMinWait())
	settingEngine.SetIPFilter(allowICEIP)
	mediaEngine, err := newVideoMediaEngine()
	if err != nil {
		return nil, err
	}
	interceptorRegistry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptorsWithOptions(
		mediaEngine,
		interceptorRegistry,
		webrtc.WithNackGeneratorOptions(nack.GeneratorInterval(10*time.Millisecond)),
	); err != nil {
		return nil, fmt.Errorf("register interceptors: %w", err)
	}
	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(mediaEngine),
		webrtc.WithSettingEngine(settingEngine),
		webrtc.WithInterceptorRegistry(interceptorRegistry),
	)
	configuration := webrtc.Configuration{
		ICEServers:   iceServers,
		BundlePolicy: webrtc.BundlePolicyMaxBundle,
	}
	if options.ForceRelay {
		configuration.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	pc, err := api.NewPeerConnection(configuration)
	if err != nil {
		return nil, fmt.Errorf("create peer connection: %w", err)
	}
	return &Peer{pc: pc, p2pOnly: options.P2POnly && !options.ForceRelay, relayOnly: options.ForceRelay}, nil
}

func buildICEServers(creds client.ICECredentials, options Options) []webrtc.ICEServer {
	urls := filterICEURLs(creds.URLs, options)
	var stunURLs, turnURLs []string
	for _, raw := range urls {
		value := strings.ToLower(strings.TrimSpace(raw))
		if strings.HasPrefix(value, "turn:") || strings.HasPrefix(value, "turns:") {
			turnURLs = append(turnURLs, raw)
		} else if strings.HasPrefix(value, "stun:") || strings.HasPrefix(value, "stuns:") {
			stunURLs = append(stunURLs, raw)
		}
	}
	servers := make([]webrtc.ICEServer, 0, 2)
	if len(stunURLs) > 0 {
		servers = append(servers, webrtc.ICEServer{URLs: stunURLs})
	}
	if len(turnURLs) > 0 {
		server := webrtc.ICEServer{URLs: turnURLs}
		if creds.Username != "" {
			server.Username = creds.Username
			server.Credential = creds.Credential
		}
		servers = append(servers, server)
	}
	return servers
}

func filterICEURLs(urls []string, options Options) []string {
	if !options.ForceRelay && !options.P2POnly {
		return append([]string(nil), urls...)
	}
	out := make([]string, 0, len(urls))
	for _, raw := range urls {
		value := strings.ToLower(strings.TrimSpace(raw))
		isTURN := strings.HasPrefix(value, "turn:") || strings.HasPrefix(value, "turns:")
		isSTUN := strings.HasPrefix(value, "stun:") || strings.HasPrefix(value, "stuns:")
		if options.ForceRelay && isTURN {
			out = append(out, raw)
		}
		if options.P2POnly && isSTUN {
			out = append(out, raw)
		}
	}
	if options.P2POnly && len(out) == 0 {
		if derived := stunURLFromTURN(urls); derived != "" {
			out = append(out, derived)
		}
	}
	return out
}

func stunURLFromTURN(urls []string) string {
	for _, raw := range urls {
		value := strings.TrimSpace(raw)
		lower := strings.ToLower(value)
		var rest string
		switch {
		case strings.HasPrefix(lower, "turns:"):
			rest = value[len("turns:"):]
		case strings.HasPrefix(lower, "turn:"):
			rest = value[len("turn:"):]
		default:
			continue
		}
		hostPort, _, _ := strings.Cut(rest, "?")
		host, _, err := net.SplitHostPort(hostPort)
		if err != nil || host == "" {
			continue
		}
		if net.ParseIP(host) == nil {
			host = "stun." + strings.TrimPrefix(strings.ToLower(host), "turn.")
		}
		return "stun:" + net.JoinHostPort(host, "3478")
	}
	return ""
}

func allowICEIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return false
	}
	return true
}

func relayAcceptanceMinWait() time.Duration {
	const defaultWait = time.Second
	raw := strings.TrimSpace(os.Getenv("DESKPEER_RELAY_ACCEPTANCE_MS"))
	if raw == "" {
		return defaultWait
	}
	milliseconds, err := strconv.Atoi(raw)
	if err != nil || milliseconds < 0 || milliseconds > 10_000 {
		return defaultWait
	}
	return time.Duration(milliseconds) * time.Millisecond
}

func (p *Peer) OnICECandidate(fn func(*webrtc.ICECandidate)) {
	p.pc.OnICECandidate(fn)
}

func (p *Peer) OnConnectionStateChange(fn func(webrtc.PeerConnectionState)) {
	p.pc.OnConnectionStateChange(fn)
}

func (p *Peer) OnICEConnectionStateChange(fn func(webrtc.ICEConnectionState)) {
	p.pc.OnICEConnectionStateChange(fn)
}

// SummarizeICECandidate extracts non-sensitive transport metadata (type, protocol,
// address:port) from an SDP ICE candidate attribute value for diagnostic logging.
func SummarizeICECandidate(raw string) (typ, proto, addr string) {
	fields := strings.Fields(raw)
	if len(fields) >= 6 {
		proto = strings.ToLower(fields[2])
		addr = net.JoinHostPort(fields[4], fields[5])
	}
	for i := 0; i+1 < len(fields); i++ {
		if strings.EqualFold(fields[i], "typ") {
			typ = strings.ToLower(fields[i+1])
			break
		}
	}
	if typ == "" {
		typ = "unknown"
	}
	if proto == "" {
		proto = "unknown"
	}
	if addr == "" {
		addr = "unknown"
	}
	return typ, proto, addr
}

func (p *Peer) AddVideoReceiver(codec protocol.VideoCodec) error {
	parameters, err := VideoCodecParameters(codec)
	if err != nil {
		return err
	}
	transceiver, err := p.pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly})
	if err != nil {
		return fmt.Errorf("add video receiver: %w", err)
	}
	if err := transceiver.SetCodecPreferences(parameters); err != nil {
		_ = transceiver.Stop()
		return fmt.Errorf("set %s codec preference: %w", codec, err)
	}
	return nil
}

func (p *Peer) AddVideoTrack(codec protocol.VideoCodec) (*webrtc.TrackLocalStaticRTP, *webrtc.RTPSender, error) {
	mimeType := VideoCodecMime(codec)
	if mimeType == "" {
		return nil, nil, fmt.Errorf("unsupported video codec %q", codec)
	}
	track, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{
		MimeType:    mimeType,
		ClockRate:   90000,
		SDPFmtpLine: VideoCodecFmtp(codec),
	}, "screen-"+string(codec), "deskpeer")
	if err != nil {
		return nil, nil, fmt.Errorf("create %s track: %w", codec, err)
	}
	sender, err := p.pc.AddTrack(track)
	if err != nil {
		return nil, nil, fmt.Errorf("add %s track: %w", codec, err)
	}
	return track, sender, nil
}

func (p *Peer) RemoveTrack(sender *webrtc.RTPSender) error {
	if sender == nil {
		return nil
	}
	if err := p.pc.RemoveTrack(sender); err != nil {
		return fmt.Errorf("remove video track: %w", err)
	}
	return nil
}

func (p *Peer) OnTrack(fn func(*webrtc.TrackRemote, *webrtc.RTPReceiver)) {
	p.pc.OnTrack(fn)
}

func (p *Peer) SetRemoteOffer(offer webrtc.SessionDescription) error {
	if err := p.pc.SetRemoteDescription(offer); err != nil {
		return fmt.Errorf("set remote offer: %w", err)
	}
	return nil
}

func (p *Peer) CreateAnswer(ctx context.Context) (webrtc.SessionDescription, error) {
	if err := ctx.Err(); err != nil {
		return webrtc.SessionDescription{}, err
	}
	answer, err := p.pc.CreateAnswer(nil)
	if err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("create answer: %w", err)
	}
	if err := p.pc.SetLocalDescription(answer); err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("set local answer: %w", err)
	}
	local := p.pc.LocalDescription()
	if local == nil {
		return webrtc.SessionDescription{}, fmt.Errorf("local answer is missing")
	}
	return *local, nil
}

func (p *Peer) CreateOffer(ctx context.Context) (webrtc.SessionDescription, error) {
	if err := ctx.Err(); err != nil {
		return webrtc.SessionDescription{}, err
	}
	offer, err := p.pc.CreateOffer(nil)
	if err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("create offer: %w", err)
	}
	if err := p.pc.SetLocalDescription(offer); err != nil {
		return webrtc.SessionDescription{}, fmt.Errorf("set local offer: %w", err)
	}
	local := p.pc.LocalDescription()
	if local == nil {
		return webrtc.SessionDescription{}, fmt.Errorf("local offer is missing")
	}
	return *local, nil
}

func (p *Peer) AcceptOffer(ctx context.Context, offer webrtc.SessionDescription) (webrtc.SessionDescription, error) {
	if err := p.SetRemoteOffer(offer); err != nil {
		return webrtc.SessionDescription{}, err
	}
	return p.CreateAnswer(ctx)
}
func (p *Peer) SetAnswer(answer webrtc.SessionDescription) error {
	if err := p.pc.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("set remote answer: %w", err)
	}
	return nil
}

func (p *Peer) AddICECandidate(candidate webrtc.ICECandidateInit) error {
	if !candidateAllowed(candidate.Candidate, p.p2pOnly, p.relayOnly) {
		return nil
	}
	if err := p.pc.AddICECandidate(candidate); err != nil {
		return fmt.Errorf("add ICE candidate: %w", err)
	}
	return nil
}

func candidateAllowed(raw string, p2pOnly, relayOnly bool) bool {
	fields := strings.Fields(raw)
	if len(fields) >= 5 {
		if ip := net.ParseIP(strings.Trim(fields[4], "[]")); ip != nil {
			if !allowICEIP(ip) || ip.IsLoopback() || ip.IsUnspecified() {
				return false
			}
		}
	}
	isRelay := strings.Contains(strings.ToLower(raw), " typ relay")
	if p2pOnly && isRelay {
		return false
	}
	if relayOnly && !isRelay {
		return false
	}
	return true
}

func (p *Peer) CreateDataChannel(label string, options *webrtc.DataChannelInit) (*webrtc.DataChannel, error) {
	dc, err := p.pc.CreateDataChannel(label, options)
	if err != nil {
		return nil, fmt.Errorf("create data channel: %w", err)
	}
	return dc, nil
}

func (p *Peer) OnDataChannel(fn func(*webrtc.DataChannel)) {
	p.pc.OnDataChannel(fn)
}

func (p *Peer) ConnectionState() webrtc.PeerConnectionState {
	return p.pc.ConnectionState()
}

func (p *Peer) SelectedCandidatePair() (*webrtc.ICECandidatePair, error) {
	sctp := p.pc.SCTP()
	if sctp == nil {
		return nil, nil
	}
	transport := sctp.Transport()
	if transport == nil || transport.ICETransport() == nil {
		return nil, nil
	}
	return transport.ICETransport().GetSelectedCandidatePair()
}

func (p *Peer) Close() error {
	return p.pc.Close()
}

// TelemetrySnapshot holds live WebRTC transport and inbound video statistics for diagnostics.
type TelemetrySnapshot struct {
	RTTMs           float64
	JitterMs        float64
	PacketsLost     uint32
	PacketsReceived uint32
	BytesReceived   uint64
	TURNRelayBytes  uint64
	LocalCandidate  string
	RemoteCandidate string
	RelayActive     bool
	State           string
}

// CollectTelemetry reads a point-in-time WebRTC StatsReport plus the active ICE candidate pair.
func (p *Peer) CollectTelemetry() TelemetrySnapshot {
	var out TelemetrySnapshot
	if p == nil || p.pc == nil {
		return out
	}
	out.State = p.pc.ConnectionState().String()
	stats := p.pc.GetStats()
	for _, stat := range stats {
		switch s := stat.(type) {
		case webrtc.ICECandidatePairStats:
			if s.Nominated || s.State == webrtc.StatsICECandidatePairStateSucceeded {
				if s.CurrentRoundTripTime > 0 && (out.RTTMs == 0 || s.Nominated) {
					out.RTTMs = s.CurrentRoundTripTime * 1000.0
				}
			}
		case webrtc.InboundRTPStreamStats:
			if strings.EqualFold(s.Kind, "video") || s.BytesReceived > out.BytesReceived {
				if s.Jitter > 0 {
					out.JitterMs = s.Jitter * 1000.0
				}
				if s.PacketsLost > 0 {
					out.PacketsLost = uint32(s.PacketsLost)
				}
				out.PacketsReceived = s.PacketsReceived
				out.BytesReceived = s.BytesReceived
			}
		}
	}
	if pair, err := p.SelectedCandidatePair(); err == nil && pair != nil {
		if pair.Local != nil {
			out.LocalCandidate = fmt.Sprintf("%s %s:%d", pair.Local.Typ.String(), pair.Local.Address, pair.Local.Port)
			if pair.Local.Typ == webrtc.ICECandidateTypeRelay {
				out.RelayActive = true
			}
		}
		if pair.Remote != nil {
			out.RemoteCandidate = fmt.Sprintf("%s %s:%d", pair.Remote.Typ.String(), pair.Remote.Address, pair.Remote.Port)
			if pair.Remote.Typ == webrtc.ICECandidateTypeRelay {
				out.RelayActive = true
			}
		}
		if out.RelayActive {
			for _, stat := range stats {
				if cp, ok := stat.(webrtc.ICECandidatePairStats); ok && cp.Nominated {
					out.TURNRelayBytes = cp.BytesReceived + cp.BytesSent
					break
				}
			}
		}
	}
	return out
}
