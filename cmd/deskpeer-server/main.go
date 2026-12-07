package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/natprobe"
	"syngnat.top/deskpeer/internal/server"
	"syngnat.top/deskpeer/internal/store"
	"syngnat.top/deskpeer/internal/tcprelay"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "deskpeer-server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return serve()
	}
	switch args[0] {
	case "serve":
		return serve()
	case "relay":
		return relayCommand(args[1:])
	case "admin":
		return adminCommand(args[1:])
	case "version", "--version", "-version":
		fmt.Println("deskpeer-server " + server.Version)
		return nil
	case "help", "--help", "-h":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func usage() {
	fmt.Println(`DeskPeer control plane

Usage:
  deskpeer-server serve
  deskpeer-server relay
  deskpeer-server admin create-user --email <email> [--db path] [--role user]
  deskpeer-server version`)
}

func newLogger(dev bool) *slog.Logger {
	level := slog.LevelInfo
	if dev {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

func loadTLSConfig(certFile, keyFile string, nextProtos []string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
		NextProtos:   nextProtos,
	}, nil
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := newLogger(cfg.Dev)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return serveWithContext(ctx, cfg, logger, os.Stderr, nil)
}

func serveWithContext(ctx context.Context, cfg config.Config, logger *slog.Logger, bannerOut io.Writer, onReady func(listenAddr string, relayAddrs []string)) error {
	if logger == nil {
		logger = slog.Default()
	}
	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer st.Close()

	srv := server.New(cfg, st, logger)
	defer srv.Close()

	app := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	for _, stunAddr := range cfg.EffectiveSTUNListenAddrs() {
		stunSrv, stunErr := natprobe.StartSTUNServer(ctx, stunAddr, logger)
		if stunErr != nil {
			logger.Warn("stun responder failed to start", "addr", stunAddr, "err", stunErr)
		} else {
			defer stunSrv.Close()
			logger.Info("stun responder listening", "addr", stunSrv.Addr().String())
		}
	}

	var (
		relays             []*tcprelay.Server
		muxLn              *tcprelay.MuxListener
		relayAddrs         []string
		dedicatedAddr      string
		dedicatedRelayIP   string
		dedicatedClientURL string
		cleanupOnce        sync.Once
		cleanupExtra       = func() {
			cleanupOnce.Do(func() {
				for _, r := range relays {
					_ = r.Close()
				}
				if muxLn != nil {
					_ = muxLn.Close()
				}
			})
		}
	)
	defer cleanupExtra()

	if cfg.TCPRelayListen != "" {
		rawRelayLn, err := net.Listen("tcp", cfg.TCPRelayListen)
		if err != nil {
			return fmt.Errorf("listen tcp relay %s: %w", cfg.TCPRelayListen, err)
		}
		relayLn := rawRelayLn
		if cfg.TCPRelayTLSConfigured() {
			tlsCfg, err := loadTLSConfig(cfg.TCPRelayTLSCert, cfg.TCPRelayTLSKey, nil)
			if err != nil {
				_ = rawRelayLn.Close()
				return fmt.Errorf("load tcp relay TLS config: %w", err)
			}
			relayLn = tls.NewListener(rawRelayLn, tlsCfg)
		}
		dedicatedRelay, err := tcprelay.NewServer(tcprelay.Config{
			Secret:     cfg.TURNSecret,
			Realm:      cfg.TCPRelayRealm,
			ExplicitIP: cfg.TCPRelayPublicIP,
			PublicURL:  cfg.PublicURL,
			MaxKbps:    cfg.TCPRelayMaxKbps,
			Logger:     logger,
		}, relayLn)
		if err != nil {
			_ = relayLn.Close()
			return err
		}
		relays = append(relays, dedicatedRelay)
		dedicatedAddr = rawRelayLn.Addr().String()
		dedicatedRelayIP = dedicatedRelay.RelayIP().String()
		dedicatedClientURL = formatRelayClientURL(cfg.TCPRelayTLSConfigured(), cfg.TCPRelayPublicIP, cfg.PublicURL, cfg.TCPRelayListen, dedicatedAddr)
		relayAddrs = append(relayAddrs, dedicatedAddr)
		logger.Info("READY: zero-udp tcp relay listening",
			"addr", dedicatedAddr,
			"udp_ports_required", 0,
			"tls", cfg.TCPRelayTLSConfigured(),
			"virtual_relay_ip", dedicatedRelayIP,
			"realm", dedicatedRelay.Realm(),
			"max_kbps", cfg.TCPRelayMaxKbps,
			"client_url", dedicatedClientURL,
		)
	}

	rawLn, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen control plane %s: %w", cfg.Listen, err)
	}
	boundHTTPAddr := rawLn.Addr().String()

	errCh := make(chan error, 1)
	if cfg.TCPRelayMux {
		baseLn := rawLn
		if cfg.TLSConfigured() {
			// Pin ALPN to http/1.1 so HTTP/1.1 + WebSocket upgrades + turns://
			// share the same TLS listener without ALPN mismatch.
			tlsCfg, err := loadTLSConfig(cfg.TLSCert, cfg.TLSKey, []string{"http/1.1"})
			if err != nil {
				_ = rawLn.Close()
				return fmt.Errorf("load control plane TLS config: %w", err)
			}
			baseLn = tls.NewListener(rawLn, tlsCfg)
		}
		muxLn = tcprelay.NewMuxListener(baseLn)
		muxRelay, err := tcprelay.NewServer(tcprelay.Config{
			Secret:     cfg.TURNSecret,
			Realm:      cfg.TCPRelayRealm,
			ExplicitIP: cfg.TCPRelayPublicIP,
			PublicURL:  cfg.PublicURL,
			MaxKbps:    cfg.TCPRelayMaxKbps,
			Logger:     logger,
		}, muxLn.TURNListener())
		if err != nil {
			return err
		}
		relays = append(relays, muxRelay)
		relayAddrs = append(relayAddrs, boundHTTPAddr)
		muxClientURL := formatRelayClientURL(cfg.TLSConfigured(), cfg.TCPRelayPublicIP, cfg.PublicURL, cfg.Listen, boundHTTPAddr)
		logger.Info("READY: control plane + zero-udp tcp relay mux listening",
			"addr", boundHTTPAddr,
			"udp_ports_required", 0,
			"tls", cfg.TLSConfigured(),
			"public_url", cfg.PublicURL,
			"virtual_relay_ip", muxRelay.RelayIP().String(),
			"realm", muxRelay.Realm(),
			"max_kbps", cfg.TCPRelayMaxKbps,
			"client_url", muxClientURL,
			"turn_urls", cfg.TURNURLs,
		)
		writeStartupBanner(bannerOut, formatServeReadyBanner(cfg, boundHTTPAddr, muxRelay.RelayIP().String(), muxClientURL, dedicatedAddr, dedicatedRelayIP, dedicatedClientURL))
		if onReady != nil {
			onReady(boundHTTPAddr, relayAddrs)
		}
		go func() {
			errCh <- app.Serve(muxLn.HTTPListener())
		}()
	} else {
		if cfg.TLSConfigured() {
			logger.Info("READY: control plane listening with TLS", "addr", boundHTTPAddr, "public_url", cfg.PublicURL)
		} else {
			logger.Info("READY: control plane listening", "addr", boundHTTPAddr, "public_url", cfg.PublicURL)
		}
		writeStartupBanner(bannerOut, formatServeReadyBanner(cfg, boundHTTPAddr, "", "", dedicatedAddr, dedicatedRelayIP, dedicatedClientURL))
		if onReady != nil {
			onReady(boundHTTPAddr, relayAddrs)
		}
		go func() {
			if cfg.TLSConfigured() {
				errCh <- app.ServeTLS(rawLn, cfg.TLSCert, cfg.TLSKey)
				return
			}
			errCh <- app.Serve(rawLn)
		}()
	}

	select {
	case err := <-errCh:
		cleanupExtra()
		srv.Close()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := app.Shutdown(shutdownCtx)
		cleanupExtra()
		srv.Close()
		return err
	}
}

func relayCommand(args []string) error {
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
			usage()
			return nil
		}
		return fmt.Errorf("unexpected arguments for relay: %v", args)
	}
	cfg, err := config.LoadRelay()
	if err != nil {
		return err
	}
	logger := newLogger(cfg.Dev)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return serveRelayWithContext(ctx, cfg, logger, os.Stderr, nil)
}

func serveRelayWithContext(ctx context.Context, cfg config.RelayConfig, logger *slog.Logger, bannerOut io.Writer, onReady func(addr string, relayIP net.IP)) error {
	if logger == nil {
		logger = slog.Default()
	}
	rawLn, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen tcp relay %s: %w", cfg.Listen, err)
	}
	relayLn := rawLn
	if cfg.TLSConfigured() {
		tlsCfg, err := loadTLSConfig(cfg.TLSCert, cfg.TLSKey, nil)
		if err != nil {
			_ = rawLn.Close()
			return fmt.Errorf("load tcp relay TLS config: %w", err)
		}
		relayLn = tls.NewListener(rawLn, tlsCfg)
	}

	relaySrv, err := tcprelay.NewServer(tcprelay.Config{
		Secret:     cfg.TURNSecret,
		Realm:      cfg.Realm,
		ExplicitIP: cfg.PublicIP,
		PublicURL:  cfg.PublicURL,
		MaxKbps:    cfg.MaxKbps,
		Logger:     logger,
	}, relayLn)
	if err != nil {
		_ = relayLn.Close()
		return err
	}

	boundAddr := rawLn.Addr().String()
	clientURL := formatClientRelayURL(cfg, boundAddr)
	logger.Info("READY: standalone zero-udp tcp relay listening",
		"addr", boundAddr,
		"udp_ports_required", 0,
		"tls", cfg.TLSConfigured(),
		"virtual_relay_ip", relaySrv.RelayIP().String(),
		"realm", relaySrv.Realm(),
		"max_kbps", cfg.MaxKbps,
		"client_url", clientURL,
	)
	writeStartupBanner(bannerOut, formatRelayReadyBanner(boundAddr, cfg.TLSConfigured(), relaySrv.RelayIP().String(), clientURL, cfg.MaxKbps))
	if onReady != nil {
		onReady(boundAddr, relaySrv.RelayIP())
	}

	<-ctx.Done()
	logger.Info("shutting down tcp relay")
	return relaySrv.Close()
}

func formatClientRelayURL(cfg config.RelayConfig, boundAddr string) string {
	return formatRelayClientURL(cfg.TLSConfigured(), cfg.PublicIP, cfg.PublicURL, cfg.Listen, boundAddr)
}

func writeStartupBanner(w io.Writer, banner string) {
	if w == nil || banner == "" {
		return
	}
	_, _ = io.WriteString(w, banner)
}

func formatRelayReadyBanner(boundAddr string, useTLS bool, virtualRelayIP, clientURL string, maxKbps int) string {
	limitText := "不限速 / unlimited"
	if maxKbps > 0 {
		limitText = fmt.Sprintf("%d kbps", maxKbps)
	}
	var b strings.Builder
	b.WriteString("\n================================================================\n")
	b.WriteString("✅ DeskPeer 单端口零 UDP 中继启动成功！(READY)\n")
	fmt.Fprintf(&b, "   监听地址 / Listen:           %s (仅需 1 个 TCP 端口，无需任何 UDP 端口)\n", boundAddr)
	fmt.Fprintf(&b, "   虚拟中继 IP / Virtual IP:    %s\n", virtualRelayIP)
	fmt.Fprintf(&b, "   TLS 加密 / TLS:              %t\n", useTLS)
	fmt.Fprintf(&b, "   单连接限速 / Max Kbps:       %s\n", limitText)
	fmt.Fprintf(&b, "   客户端中继地址 / Client URL: %s\n", clientURL)
	b.WriteString("\n接下来做什么 / Next Steps:\n")
	b.WriteString("  1. 确认云安全组/防火墙已放行对外映射的 1 个 TCP 端口（无需放行任何 UDP 端口）。\n")
	b.WriteString("  2. 打开 DeskPeer 客户端 → 设置 → 网络与窗口 → 自定义 STUN / TURN 中继。\n")
	fmt.Fprintf(&b, "  3. 填入 TURN 服务器地址：%s，共享密钥填启动时配置的 DESKPEER_TURN_SECRET。\n", clientURL)
	b.WriteString("  4. 点击「保存并测速」，看到绿色 ms 延迟即表示自建中继已连通！\n")
	b.WriteString("================================================================\n")
	return b.String()
}

func formatServeReadyBanner(cfg config.Config, boundHTTPAddr, muxRelayIP, muxClientURL, dedicatedAddr, dedicatedRelayIP, dedicatedClientURL string) string {
	hasRelay := cfg.TCPRelayMux || dedicatedAddr != ""
	title := "✅ DeskPeer 信令服务端启动成功！(READY)"
	if hasRelay {
		title += " + 单端口零 UDP 中继已就绪"
	}

	_, port, _ := net.SplitHostPort(boundHTTPAddr)
	if port == "" {
		if cfg.TLSConfigured() {
			port = "443"
		} else {
			port = "8080"
		}
	}
	healthCmd := fmt.Sprintf("curl -fsS http://127.0.0.1:%s/healthz", port)
	if cfg.TLSConfigured() {
		healthCmd = fmt.Sprintf("curl -kfsS https://127.0.0.1:%s/healthz", port)
	}

	var b strings.Builder
	b.WriteString("\n================================================================\n")
	b.WriteString(title + "\n")
	fmt.Fprintf(&b, "   监听地址 / Listen:         %s (TLS=%t)\n", boundHTTPAddr, cfg.TLSConfigured())
	fmt.Fprintf(&b, "   公网地址 / Public URL:     %s\n", cfg.PublicURL)
	if cfg.TCPRelayMux {
		fmt.Fprintf(&b, "   单端口复用中继 / Mux TURN: %s (虚拟 IP %s，仅需 1 个 TCP 端口，无需任何 UDP 端口)\n", muxClientURL, muxRelayIP)
	}
	if dedicatedAddr != "" {
		fmt.Fprintf(&b, "   独立零 UDP 中继 / TURN:    %s (监听 %s，虚拟 IP %s，无需任何 UDP 端口)\n", dedicatedClientURL, dedicatedAddr, dedicatedRelayIP)
	}
	b.WriteString("\n接下来做什么 / Next Steps:\n")
	fmt.Fprintf(&b, "  1. 本机健康检查：%s\n", healthCmd)
	if !cfg.TLSConfigured() {
		fmt.Fprintf(&b, "  2. 当前为明文 HTTP 监听，对外提供服务请配置 HTTPS 反向代理（Nginx/Caddy）转发到 %s 并匹配 %s。\n", boundHTTPAddr, cfg.PublicURL)
	} else {
		b.WriteString("  2. 已启用直连 TLS，请确认云安全组/防火墙已放行对外映射端口。\n")
	}
	fmt.Fprintf(&b, "  3. 打开 DeskPeer 客户端 → 设置 → 网络与窗口 → 信令服务器地址（移动端：设置 → 信令服务器地址），填入 %s。\n", cfg.PublicURL)
	if hasRelay {
		primaryURL := muxClientURL
		if primaryURL == "" {
			primaryURL = dedicatedClientURL
		}
		if len(cfg.TURNURLs) > 0 {
			primaryURL = cfg.TURNURLs[0]
		}
		fmt.Fprintf(&b, "  4. 零 UDP 中继已就绪（%s）：登录此信令服即可自动使用；如需手动测速，请填入该地址 + DESKPEER_TURN_SECRET 点击「保存并测速」。\n", primaryURL)
	}
	b.WriteString("================================================================\n")
	return b.String()
}

func formatRelayClientURL(useTLS bool, explicitHost, publicURL, listenAddr, boundAddr string) string {
	scheme := "turn"
	placeholder := "<YOUR_PUBLIC_IP>"
	if useTLS {
		scheme = "turns"
		placeholder = "<YOUR_DOMAIN>"
	}
	host := strings.Trim(strings.TrimSpace(explicitHost), "[]")
	if host == "" && publicURL != "" {
		if u, err := url.Parse(publicURL); err == nil {
			h := strings.Trim(strings.TrimSpace(u.Hostname()), "[]")
			if h != "" && h != "0.0.0.0" && h != "::" {
				host = h
			}
		}
	}
	_, port, err := net.SplitHostPort(boundAddr)
	if err != nil || port == "" {
		_, port, _ = net.SplitHostPort(listenAddr)
	}
	if port == "" {
		if useTLS {
			port = "443"
		} else {
			port = "3478"
		}
	}
	if host == "" {
		return fmt.Sprintf("%s:%s:%s?transport=tcp", scheme, placeholder, port)
	}
	return fmt.Sprintf("%s:%s?transport=tcp", scheme, net.JoinHostPort(host, port))
}

func adminCommand(args []string) error {
	if len(args) == 0 || args[0] != "create-user" {
		usage()
		return errors.New("expected: admin create-user")
	}
	fs := flag.NewFlagSet("admin create-user", flag.ContinueOnError)
	dbPath := fs.String("db", "./data/deskpeer.db", "database path")
	email := fs.String("email", "", "user email")
	role := fs.String("role", "user", "user role")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if strings.TrimSpace(*email) == "" {
		return errors.New("--email is required")
	}

	fmt.Fprint(os.Stderr, "Password: ")
	password, err := readLine(os.Stdin)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr)
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	user, err := st.CreateUser(context.Background(), *email, hash, *role)
	if err != nil {
		return err
	}
	fmt.Printf("created user %s (%s)\n", user.Email, user.ID)
	return nil
}

func readLine(r *os.File) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
