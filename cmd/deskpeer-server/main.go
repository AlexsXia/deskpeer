package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/natprobe"
	"syngnat.top/deskpeer/internal/server"
	"syngnat.top/deskpeer/internal/store"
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
  deskpeer-server admin create-user --email <email> [--db path] [--role user]
  deskpeer-server version`)
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	level := slog.LevelInfo
	if cfg.Dev {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.STUNAltListen != "" {
		stunAlt, stunErr := natprobe.StartSTUNServer(ctx, cfg.STUNAltListen, logger)
		if stunErr != nil {
			logger.Warn("alt stun responder failed to start; dual-port NAT probing disabled", "addr", cfg.STUNAltListen, "err", stunErr)
		} else {
			defer stunAlt.Close()
			logger.Info("alt stun responder listening", "addr", stunAlt.Addr().String())
		}
	}

	errCh := make(chan error, 1)
	go func() {
		if cfg.TLSConfigured() {
			logger.Info("control plane listening with TLS", "addr", cfg.Listen, "public_url", cfg.PublicURL)
			errCh <- app.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
			return
		}
		logger.Info("control plane listening", "addr", cfg.Listen, "public_url", cfg.PublicURL)
		errCh <- app.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := app.Shutdown(shutdownCtx)
		srv.Close()
		return err
	}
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
	if len(password) < 10 {
		return errors.New("password must be at least 10 characters")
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
	return strings.TrimSpace(line), nil
}
