package natprobe

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"sync"
)

// STUNServer is a minimal stateless RFC 5389 UDP STUN Binding responder used on the
// alternate UDP port (for example :3479) so single-IP self-hosted deployments support
// dual-port Cone vs. Symmetric NAT and port-stride classification without extra daemons.
type STUNServer struct {
	conn      net.PacketConn
	logger    *slog.Logger
	closeOnce sync.Once
	stopCtx   func() bool
	wg        sync.WaitGroup
}

// StartSTUNServer binds a UDP socket on listenAddr and responds to RFC 5389 STUN Binding
// Requests with XOR-MAPPED-ADDRESS until ctx is canceled or Close is called.
func StartSTUNServer(ctx context.Context, listenAddr string, logger *slog.Logger) (*STUNServer, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := net.ListenPacket("udp", listenAddr)
	if err != nil {
		return nil, err
	}
	srv := &STUNServer{
		conn:   conn,
		logger: logger,
	}
	srv.stopCtx = context.AfterFunc(ctx, func() {
		_ = srv.Close()
	})
	srv.wg.Add(1)
	go srv.serve()
	return srv, nil
}

// Addr returns the bound local UDP address of the STUN server.
func (s *STUNServer) Addr() net.Addr {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.LocalAddr()
}

// Close stops the STUN responder and waits for its receive loop to exit.
func (s *STUNServer) Close() error {
	if s == nil {
		return nil
	}
	var closeErr error
	s.closeOnce.Do(func() {
		if s.stopCtx != nil {
			s.stopCtx()
		}
		if s.conn != nil {
			closeErr = s.conn.Close()
		}
	})
	s.wg.Wait()
	return closeErr
}

func (s *STUNServer) serve() {
	defer s.wg.Done()
	buf := make([]byte, 1500)
	for {
		n, addr, err := s.conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		udpAddr, ok := addr.(*net.UDPAddr)
		if !ok || udpAddr.Port <= 0 {
			continue
		}
		resp := buildBindingSuccessResponse(buf[:n], udpAddr)
		if resp == nil {
			continue
		}
		_, _ = s.conn.WriteTo(resp, addr)
	}
}

func buildBindingSuccessResponse(req []byte, remote *net.UDPAddr) []byte {
	if len(req) < stunHeaderSize || remote == nil || remote.IP == nil || remote.Port <= 0 || remote.Port > 65535 {
		return nil
	}
	if binary.BigEndian.Uint16(req[0:2]) != stunBindingRequest {
		return nil
	}
	msgLen := int(binary.BigEndian.Uint16(req[2:4]))
	if stunHeaderSize+msgLen > len(req) {
		return nil
	}
	if binary.BigEndian.Uint32(req[4:8]) != stunMagicCookie {
		return nil
	}

	cookieBytes := [4]byte{0x21, 0x12, 0xa4, 0x42}
	xPort := uint16(remote.Port) ^ uint16(stunMagicCookie>>16)

	if ip4 := remote.IP.To4(); ip4 != nil {
		resp := make([]byte, stunHeaderSize+12)
		binary.BigEndian.PutUint16(resp[0:2], stunBindingSuccess)
		binary.BigEndian.PutUint16(resp[2:4], 12)
		binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
		copy(resp[8:20], req[8:20])
		binary.BigEndian.PutUint16(resp[20:22], attrXORMappedAddress)
		binary.BigEndian.PutUint16(resp[22:24], 8)
		resp[24] = 0x00
		resp[25] = 0x01 // IPv4
		binary.BigEndian.PutUint16(resp[26:28], xPort)
		for i := 0; i < 4; i++ {
			resp[28+i] = ip4[i] ^ cookieBytes[i]
		}
		return resp
	}

	ip16 := remote.IP.To16()
	if ip16 == nil {
		return nil
	}
	resp := make([]byte, stunHeaderSize+24)
	binary.BigEndian.PutUint16(resp[0:2], stunBindingSuccess)
	binary.BigEndian.PutUint16(resp[2:4], 24)
	binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
	copy(resp[8:20], req[8:20])
	binary.BigEndian.PutUint16(resp[20:22], attrXORMappedAddress)
	binary.BigEndian.PutUint16(resp[22:24], 20)
	resp[24] = 0x00
	resp[25] = 0x02 // IPv6
	binary.BigEndian.PutUint16(resp[26:28], xPort)
	for i := 0; i < 4; i++ {
		resp[28+i] = ip16[i] ^ cookieBytes[i]
	}
	for i := 0; i < 12; i++ {
		resp[32+i] = ip16[4+i] ^ req[8+i]
	}
	return resp
}
