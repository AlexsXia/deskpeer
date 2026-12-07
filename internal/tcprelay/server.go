package tcprelay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v5"
)

const (
	DefaultRealm      = "deskpeer"
	defaultInboundMTU = 4096
)

var defaultFallbackVirtualRelayIP = net.IPv4(192, 0, 2, 1).To4()

// ResolveVirtualRelayIP resolves the virtual relay IP using:
//  1. valid explicitIP (IPv4 or IPv6 passing ValidateVirtualRelayIP)
//  2. valid IPv4 host parsed from publicURL
//  3. safe RFC 5737 TEST-NET-1 fallback 192.0.2.1
func ResolveVirtualRelayIP(explicitIP, publicURL string) net.IP {
	if trimmed := strings.Trim(strings.TrimSpace(explicitIP), "[]"); trimmed != "" {
		if ip := net.ParseIP(trimmed); ip != nil && ValidateVirtualRelayIP(ip) == nil {
			return normalizeIP(ip)
		}
	}
	if rawURL := strings.TrimSpace(publicURL); rawURL != "" {
		candidate := rawURL
		if !strings.Contains(candidate, "://") {
			candidate = "https://" + candidate
		}
		if u, err := url.Parse(candidate); err == nil {
			if host := strings.TrimSpace(u.Hostname()); host != "" {
				if ip := net.ParseIP(host); ip != nil {
					if ip4 := ip.To4(); ip4 != nil && ValidateVirtualRelayIP(ip4) == nil {
						return normalizeIP(ip4)
					}
				}
			}
		}
	}
	return normalizeIP(defaultFallbackVirtualRelayIP)
}

// Config configures a Zero-UDP TURN-TCP/TLS virtual relay server.
type Config struct {
	Secret         string
	Realm          string
	RelayIP        net.IP
	ExplicitIP     string
	PublicURL      string
	MaxAllocations int
	MaxPerUser     int
	MaxKbps        int
	PortMin        int
	PortMax        int
	Logger         *slog.Logger
	Now            func() time.Time
}

// Server runs an embedded pion/turn v5 server over a single TCP/TLS net.Listener
// backed exclusively by an in-memory VirtualRelayBus (zero OS UDP sockets).
type Server struct {
	turnServer *turn.Server
	bus        *VirtualRelayBus
	ln         net.Listener
	realm      string

	closeOnce sync.Once
	closeErr  error
}

// NewServer creates and starts a Zero-UDP virtual TURN-TCP/TLS server on ln.
func NewServer(cfg Config, ln net.Listener) (*Server, error) {
	if ln == nil {
		return nil, errors.New("tcprelay: listener is required")
	}
	if strings.TrimSpace(cfg.Secret) == "" {
		return nil, errors.New("tcprelay: shared secret is required")
	}
	if cfg.MaxKbps < 0 {
		return nil, errors.New("tcprelay: max kbps must be >= 0")
	}

	realm := strings.TrimSpace(cfg.Realm)
	if realm == "" {
		realm = DefaultRealm
	}

	var relayIP net.IP
	switch {
	case cfg.RelayIP != nil:
		if err := ValidateVirtualRelayIP(cfg.RelayIP); err != nil {
			return nil, err
		}
		relayIP = normalizeIP(cfg.RelayIP)
	case strings.TrimSpace(cfg.ExplicitIP) != "":
		parsed := net.ParseIP(strings.Trim(strings.TrimSpace(cfg.ExplicitIP), "[]"))
		if err := ValidateVirtualRelayIP(parsed); err != nil {
			return nil, err
		}
		relayIP = normalizeIP(parsed)
	default:
		relayIP = ResolveVirtualRelayIP("", cfg.PublicURL)
	}

	bus, err := NewVirtualRelayBus(BusConfig{
		RelayIP:        relayIP,
		MaxAllocations: cfg.MaxAllocations,
		MaxPerUser:     cfg.MaxPerUser,
		MaxKbps:        cfg.MaxKbps,
		PortMin:        cfg.PortMin,
		PortMax:        cfg.PortMax,
		Now:            cfg.Now,
	})
	if err != nil {
		return nil, err
	}

	ts, err := turn.NewServer(turn.ServerConfig{
		Realm:               realm,
		AuthHandler:         NewHMACAuthHandler(cfg.Secret, realm, cfg.Now),
		QuotaHandler:        bus.QuotaHandler(),
		StrictAddressFamily: bus.RelayIP().To4() != nil,
		InboundMTU:          defaultInboundMTU,
		LoggerFactory:       newSlogLoggerFactory(cfg.Logger),
		ListenerConfigs: []turn.ListenerConfig{
			{
				Listener:              ln,
				RelayAddressGenerator: bus.RelayGenerator(),
				PermissionHandler:     bus.PermissionHandler(),
			},
		},
	})
	if err != nil {
		_ = bus.Close()
		return nil, fmt.Errorf("tcprelay: start TURN server: %w", err)
	}

	return &Server{
		turnServer: ts,
		bus:        bus,
		ln:         ln,
		realm:      realm,
	}, nil
}

// RelayIP returns the virtual relay IP advertised in XOR-RELAYED-ADDRESS.
func (s *Server) RelayIP() net.IP {
	return s.bus.RelayIP()
}

// Realm returns the configured TURN realm.
func (s *Server) Realm() string {
	return s.realm
}

// Addr returns the listening TCP/TLS address.
func (s *Server) Addr() net.Addr {
	return s.ln.Addr()
}

// AllocationCount returns the number of active virtual relay allocations.
func (s *Server) AllocationCount() int {
	return s.bus.AllocationCount()
}

// Bus returns the underlying VirtualRelayBus.
func (s *Server) Bus() *VirtualRelayBus {
	return s.bus
}

// Close shuts down the TURN server and closes all virtual allocations.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		err1 := s.turnServer.Close()
		err2 := s.bus.Close()
		s.closeErr = errors.Join(err1, err2)
	})
	return s.closeErr
}

type slogLoggerFactory struct {
	log *slog.Logger
}

func newSlogLoggerFactory(log *slog.Logger) logging.LoggerFactory {
	return &slogLoggerFactory{log: log}
}

func (f *slogLoggerFactory) NewLogger(scope string) logging.LeveledLogger {
	return &slogLeveledLogger{log: f.log, scope: scope}
}

type slogLeveledLogger struct {
	log   *slog.Logger
	scope string
}

func (l *slogLeveledLogger) Trace(string)          {}
func (l *slogLeveledLogger) Tracef(string, ...any) {}
func (l *slogLeveledLogger) Debug(msg string)      { l.emit(slog.LevelDebug, msg) }
func (l *slogLeveledLogger) Debugf(format string, args ...any) {
	l.emit(slog.LevelDebug, fmt.Sprintf(format, args...))
}
func (l *slogLeveledLogger) Info(msg string) { l.emit(slog.LevelDebug, msg) }
func (l *slogLeveledLogger) Infof(format string, args ...any) {
	l.emit(slog.LevelDebug, fmt.Sprintf(format, args...))
}
func (l *slogLeveledLogger) Warn(msg string) { l.emit(slog.LevelWarn, msg) }
func (l *slogLeveledLogger) Warnf(format string, args ...any) {
	l.emit(slog.LevelWarn, fmt.Sprintf(format, args...))
}
func (l *slogLeveledLogger) Error(msg string) { l.emit(slog.LevelWarn, msg) }
func (l *slogLeveledLogger) Errorf(format string, args ...any) {
	l.emit(slog.LevelWarn, fmt.Sprintf(format, args...))
}

func (l *slogLeveledLogger) emit(level slog.Level, msg string) {
	if l.log == nil {
		return
	}
	l.log.Log(context.Background(), level, msg, "component", "tcprelay", "scope", l.scope)
}
