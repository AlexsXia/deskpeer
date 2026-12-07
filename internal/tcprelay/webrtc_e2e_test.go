package tcprelay_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/rtp"
	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/server"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/store"
	"syngnat.top/deskpeer/internal/tcprelay"
)

func generateSelfSignedCertFiles(t *testing.T) (certPath, keyPath string, tlsCert tls.Certificate, rootPool *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	dir := t.TempDir()
	certPath = filepath.Join(dir, "server.crt")
	keyPath = filepath.Join(dir, "server.key")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	tlsCert, err = tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	rootPool = x509.NewCertPool()
	if !rootPool.AppendCertsFromPEM(certPEM) {
		t.Fatal("failed to add self-signed cert to root pool")
	}
	return certPath, keyPath, tlsCert, rootPool
}

func TestWebRTCE2EZeroUDPVirtualTCPRelay(t *testing.T) {
	t.Setenv("DESKPEER_RELAY_ACCEPTANCE_MS", "50")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	secret := "e2e-zero-udp-turn-secret"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	relaySrv, err := tcprelay.NewServer(tcprelay.Config{
		Secret: secret,
		Realm:  tcprelay.DefaultRealm,
		Logger: logger,
	}, ln)
	if err != nil {
		t.Fatal(err)
	}
	defer relaySrv.Close()

	turnURL := fmt.Sprintf("turn:%s?transport=tcp", ln.Addr().String())
	now := time.Now()
	ctrlUser, ctrlPass := auth.TURNCredentials(secret, "ctrl-1", time.Hour, now)
	agentUser, agentPass := auth.TURNCredentials(secret, "agent-1", time.Hour, now)

	ctrlCreds := client.ICECredentials{
		URLs:       []string{turnURL},
		Username:   ctrlUser,
		Credential: ctrlPass,
	}
	agentCreds := client.ICECredentials{
		URLs:       []string{turnURL},
		Username:   agentUser,
		Credential: agentPass,
	}

	controller, err := session.NewWithOptions(ctrlCreds, session.Options{
		ForceRelay:      true,
		DisableNATMap:   true,
		DisableNATPunch: true,
		Logger:          logger,
	})
	if err != nil {
		t.Fatalf("new controller peer: %v", err)
	}
	defer controller.Close()

	agent, err := session.NewWithOptions(agentCreds, session.Options{
		ForceRelay:      false,
		P2POnly:         false,
		DisableNATMap:   true,
		DisableNATPunch: true,
		Logger:          logger,
	})
	if err != nil {
		t.Fatalf("new agent peer: %v", err)
	}
	defer agent.Close()

	// Add video RTP transceiver on controller (recvonly) and static RTP track on agent.
	if err := controller.AddVideoReceiver(protocol.VideoCodecVP8); err != nil {
		t.Fatalf("controller AddVideoReceiver: %v", err)
	}
	videoTrack, _, err := agent.AddVideoTrack(protocol.VideoCodecVP8)
	if err != nil {
		t.Fatalf("agent AddVideoTrack: %v", err)
	}

	rtpReceived := make(chan *rtp.Packet, 4)
	controller.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		pkt, _, readErr := remote.ReadRTP()
		if readErr == nil && pkt != nil {
			select {
			case rtpReceived <- pkt:
			default:
			}
		}
	})

	ctrlConnected := make(chan struct{})
	agentConnected := make(chan struct{})
	var ctrlOnce, agentOnce sync.Once
	controller.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			ctrlOnce.Do(func() { close(ctrlConnected) })
		}
	})
	agent.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			agentOnce.Do(func() { close(agentConnected) })
		}
	})

	// DataChannel echo between controller and agent.
	dcEcho := make(chan string, 1)
	dcOpen := make(chan *webrtc.DataChannel, 1)
	agent.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			_ = dc.SendText("pong:" + string(msg.Data))
		})
	})

	ctrlDC, err := controller.CreateDataChannel("control", nil)
	if err != nil {
		t.Fatalf("CreateDataChannel: %v", err)
	}
	ctrlDC.OnOpen(func() {
		select {
		case dcOpen <- ctrlDC:
		default:
		}
	})
	ctrlDC.OnMessage(func(msg webrtc.DataChannelMessage) {
		select {
		case dcEcho <- string(msg.Data):
		default:
		}
	})

	// Exchange trickle ICE candidates (buffered safely until remote description is set).
	var iceMu sync.Mutex
	var ctrlRemoteReady, agentRemoteReady bool
	var pendingForCtrl, pendingForAgent []webrtc.ICECandidateInit

	controller.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		iceMu.Lock()
		if agentRemoteReady {
			iceMu.Unlock()
			_ = agent.AddICECandidate(init)
			return
		}
		pendingForAgent = append(pendingForAgent, init)
		iceMu.Unlock()
	})
	agent.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		iceMu.Lock()
		if ctrlRemoteReady {
			iceMu.Unlock()
			_ = controller.AddICECandidate(init)
			return
		}
		pendingForCtrl = append(pendingForCtrl, init)
		iceMu.Unlock()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	offerSDP, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatalf("CreateOffer: %v", err)
	}
	answerSDP, err := agent.AcceptOffer(ctx, offerSDP)
	if err != nil {
		t.Fatalf("AcceptOffer: %v", err)
	}
	iceMu.Lock()
	agentRemoteReady = true
	toAgent := append([]webrtc.ICECandidateInit(nil), pendingForAgent...)
	pendingForAgent = nil
	iceMu.Unlock()
	for _, init := range toAgent {
		_ = agent.AddICECandidate(init)
	}

	if err := controller.SetAnswer(answerSDP); err != nil {
		t.Fatalf("SetAnswer: %v", err)
	}
	iceMu.Lock()
	ctrlRemoteReady = true
	toCtrl := append([]webrtc.ICECandidateInit(nil), pendingForCtrl...)
	pendingForCtrl = nil
	iceMu.Unlock()
	for _, init := range toCtrl {
		_ = controller.AddICECandidate(init)
	}

	deadline := time.After(15 * time.Second)
	select {
	case <-ctrlConnected:
	case <-deadline:
		t.Fatal("controller did not reach PeerConnectionStateConnected over zero-UDP TURN-TCP")
	}
	select {
	case <-agentConnected:
	case <-deadline:
		t.Fatal("agent did not reach PeerConnectionStateConnected over zero-UDP TURN-TCP")
	}

	// Verify selected candidate pair is relay <-> relay using the virtual relay IP.
	pair, err := controller.SelectedCandidatePair()
	if err != nil || pair == nil {
		t.Fatalf("SelectedCandidatePair: pair=%v err=%v", pair, err)
	}
	if pair.Local.Typ != webrtc.ICECandidateTypeRelay || pair.Remote.Typ != webrtc.ICECandidateTypeRelay {
		t.Fatalf("expected relay <-> relay candidate pair, got local=%s (%s) remote=%s (%s)",
			pair.Local.Typ, pair.Local.Address, pair.Remote.Typ, pair.Remote.Address)
	}
	wantRelayIP := relaySrv.RelayIP().String()
	if pair.Local.Address != wantRelayIP || pair.Remote.Address != wantRelayIP {
		t.Fatalf("expected virtual relay IP %s on both sides, got local=%s remote=%s",
			wantRelayIP, pair.Local.Address, pair.Remote.Address)
	}

	// Verify DataChannel message round-trip.
	select {
	case dc := <-dcOpen:
		if err := dc.SendText("ping-zero-udp"); err != nil {
			t.Fatalf("SendText: %v", err)
		}
	case <-deadline:
		t.Fatal("DataChannel did not open")
	}
	select {
	case msg := <-dcEcho:
		if msg != "pong:ping-zero-udp" {
			t.Fatalf("DataChannel echo = %q, want pong:ping-zero-udp", msg)
		}
	case <-deadline:
		t.Fatal("timed out waiting for DataChannel echo")
	}

	// Verify Video RTP packet delivery over the virtual TURN-TCP relay.
	wantPayload := []byte{0x65, 0x88, 0x84, 0x21, 0xde, 0xad, 0xbe, 0xef}
	rtpStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(30 * time.Millisecond)
		defer ticker.Stop()
		var seq uint16 = 1
		var ts uint32 = 90000
		for {
			select {
			case <-rtpStop:
				return
			case <-ticker.C:
				_ = videoTrack.WriteRTP(&rtp.Packet{
					Header: rtp.Header{
						Version:        2,
						PayloadType:    96,
						SequenceNumber: seq,
						Timestamp:      ts,
						SSRC:           0x12345678,
						Marker:         true,
					},
					Payload: wantPayload,
				})
				seq++
				ts += 3000
			}
		}
	}()
	select {
	case gotPkt := <-rtpReceived:
		close(rtpStop)
		if string(gotPkt.Payload) != string(wantPayload) {
			t.Fatalf("RTP payload mismatch: got %x, want %x", gotPkt.Payload, wantPayload)
		}
	case <-deadline:
		close(rtpStop)
		t.Fatal("timed out waiting for Video RTP packet over zero-UDP TURN-TCP")
	}

	_ = controller.Close()
	_ = agent.Close()

	// Confirm virtual relay allocations drain cleanly once TCP TURN sockets close.
	waitDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(waitDeadline) && relaySrv.AllocationCount() > 0 {
		time.Sleep(25 * time.Millisecond)
	}
	if got := relaySrv.AllocationCount(); got != 0 {
		t.Fatalf("expected 0 active allocations after peers closed, got %d", got)
	}
}

func TestSinglePortTLSMuxHTTPSWebSocketAndTURNS(t *testing.T) {
	certPath, keyPath, tlsCert, rootPool := generateSelfSignedCertFiles(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	secret := "single-port-tls-mux-secret"
	cfg := config.Config{
		Listen:        "127.0.0.1:0",
		PublicURL:     "https://127.0.0.1",
		TLSCert:       certPath,
		TLSKey:        keyPath,
		TURNSecret:    secret,
		TURNURLs:      []string{"turns:127.0.0.1:443?transport=tcp"},
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		EnrollmentTTL: 10 * time.Minute,
		TURNTTL:       time.Hour,
		TCPRelayMux:   true,
		TCPRelayRealm: tcprelay.DefaultRealm,
	}
	srv := server.New(cfg, st, logger)
	defer srv.Close()

	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serverTLS := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{tlsCert},
		NextProtos:   []string{"http/1.1"},
	}
	muxLn := tcprelay.NewMuxListener(tls.NewListener(rawLn, serverTLS))
	defer muxLn.Close()

	relaySrv, err := tcprelay.NewServer(tcprelay.Config{
		Secret: secret,
		Realm:  tcprelay.DefaultRealm,
		Logger: logger,
	}, muxLn.TURNListener())
	if err != nil {
		t.Fatal(err)
	}
	defer relaySrv.Close()

	// Mount real server.Handler() (including HSTS security headers) plus a WebSocket echo route.
	baseHandler := srv.Handler()
	combinedHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/test-ws" {
			c, acceptErr := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
			if acceptErr != nil {
				return
			}
			defer c.Close(websocket.StatusNormalClosure, "")
			typ, data, readErr := c.Read(r.Context())
			if readErr != nil {
				return
			}
			_ = c.Write(r.Context(), typ, data)
			return
		}
		baseHandler.ServeHTTP(w, r)
	})
	httpSrv := &http.Server{Handler: combinedHandler}
	go func() { _ = httpSrv.Serve(muxLn.HTTPListener()) }()
	defer httpSrv.Close()

	addr := rawLn.Addr().String()
	clientTLS := &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    rootPool,
		ServerName: "127.0.0.1",
	}

	// 1. HTTPS GET /healthz with Strict-Transport-Security header on muxed TLS port.
	httpClient := &http.Client{
		Transport: &http.Transport{TLSClientConfig: clientTLS},
		Timeout:   5 * time.Second,
	}
	resp, err := httpClient.Get("https://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("HTTPS GET /healthz: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, body=%s", resp.StatusCode, string(body))
	}
	if hsts := resp.Header.Get("Strict-Transport-Security"); !strings.Contains(hsts, "max-age=") {
		t.Fatalf("missing Strict-Transport-Security header over TLS MuxListener, got %q", hsts)
	}

	// 2. WSS WebSocket upgrade + message echo on the EXACT SAME TLS port.
	wsCtx, wsCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer wsCancel()
	wsConn, _, err := websocket.Dial(wsCtx, "wss://"+addr+"/test-ws", &websocket.DialOptions{
		HTTPClient: httpClient,
	})
	if err != nil {
		t.Fatalf("WSS dial: %v", err)
	}
	if err := wsConn.Write(wsCtx, websocket.MessageText, []byte("hello-single-port-wss")); err != nil {
		t.Fatalf("WSS write: %v", err)
	}
	_, wsEcho, err := wsConn.Read(wsCtx)
	if err != nil {
		t.Fatalf("WSS read: %v", err)
	}
	_ = wsConn.Close(websocket.StatusNormalClosure, "")
	if string(wsEcho) != "hello-single-port-wss" {
		t.Fatalf("WSS echo = %q, want hello-single-port-wss", string(wsEcho))
	}

	// 3. turns:// TURN-TLS allocation + relay echo between two clients on the EXACT SAME TLS port.
	now := time.Now()
	dialTURNS := func(user string) (*turn.Client, net.PacketConn, net.Addr) {
		t.Helper()
		tlsConn, err := tls.Dial("tcp", addr, clientTLS)
		if err != nil {
			t.Fatalf("tls.Dial(%s): %v", user, err)
		}
		u, p := auth.TURNCredentials(secret, user, time.Hour, now)
		tc, err := turn.NewClient(&turn.ClientConfig{
			STUNServerAddr: addr,
			TURNServerAddr: addr,
			Conn:           turn.NewSTUNConn(tlsConn),
			Username:       u,
			Password:       p,
			Realm:          tcprelay.DefaultRealm,
		})
		if err != nil {
			_ = tlsConn.Close()
			t.Fatalf("turn.NewClient(%s): %v", user, err)
		}
		if err := tc.Listen(); err != nil {
			tc.Close()
			t.Fatalf("turn.Listen(%s): %v", user, err)
		}
		relayConn, err := tc.Allocate()
		if err != nil {
			tc.Close()
			t.Fatalf("turn.Allocate(%s): %v", user, err)
		}
		t.Cleanup(func() {
			_ = relayConn.Close()
			tc.Close()
			_ = tlsConn.Close()
		})
		return tc, relayConn, relayConn.LocalAddr()
	}

	clientA, relayA, addrA := dialTURNS("turns-user-a")
	clientB, relayB, addrB := dialTURNS("turns-user-b")

	// Verify SSRF CreatePermission to external/loopback IP is rejected by PermissionHandler.
	if err := clientA.CreatePermission(&net.UDPAddr{IP: net.ParseIP("8.8.8.8"), Port: 53}); err == nil {
		t.Fatal("expected CreatePermission(8.8.8.8) to be rejected by SSRF PermissionHandler")
	}

	// RFC 5766: clientB must grant permission for addrA's virtual IP before receiving packets from A.
	if err := clientB.CreatePermission(addrA); err != nil {
		t.Fatalf("clientB.CreatePermission(addrA): %v", err)
	}

	// Relay echo A -> B -> A over turns:// on the muxed TLS port.
	echoDone := make(chan error, 1)
	go func() {
		buf := make([]byte, 256)
		_ = relayB.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, from, readErr := relayB.ReadFrom(buf)
		if readErr != nil {
			echoDone <- readErr
			return
		}
		_, writeErr := relayB.WriteTo(append([]byte("echo:"), buf[:n]...), from)
		echoDone <- writeErr
	}()

	if _, err := relayA.WriteTo([]byte("turns-mux-ping"), addrB); err != nil {
		t.Fatalf("relayA.WriteTo: %v", err)
	}
	replyBuf := make([]byte, 256)
	_ = relayA.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, from, err := relayA.ReadFrom(replyBuf)
	if err != nil {
		t.Fatalf("relayA.ReadFrom: %v", err)
	}
	if err := <-echoDone; err != nil {
		t.Fatalf("relayB echo error: %v", err)
	}
	if string(replyBuf[:n]) != "echo:turns-mux-ping" {
		t.Fatalf("turns relay echo = %q, want echo:turns-mux-ping", string(replyBuf[:n]))
	}
	if from.String() != addrB.String() || !relaySrv.RelayIP().Equal(addrA.(*net.UDPAddr).IP) {
		t.Fatalf("unexpected relayed addresses: from=%s addrA=%s addrB=%s", from, addrA, addrB)
	}
}
