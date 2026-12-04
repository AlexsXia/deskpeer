//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"syngnat.top/deskpeer/internal/agentcfg"
)

const serviceName = "DeskPeerService"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: deskpeer-service check|install|uninstall|status|run [--agent <path> --config <path>]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "install":
		err = installService(os.Args[2:])
	case "uninstall":
		err = uninstallService()
	case "status":
		err = serviceStatus()
	case "check":
		err = checkService(os.Args[2:])
	case "run":
		err = runService(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "deskpeer-service:", err)
		os.Exit(1)
	}
}

func checkService(args []string) error {
	cfg, err := parseServiceArgs(args)
	if err != nil {
		return err
	}
	if err := agentcfg.Apply(cfg.ConfigPath); err != nil {
		return err
	}
	command, err := buildAgentCommand(cfg)
	if err != nil {
		return err
	}
	credentials := strings.TrimSpace(os.Getenv("DESKPEER_CREDENTIALS_FILE"))
	if credentials != "" {
		if _, err := os.Stat(credentials); err != nil {
			return fmt.Errorf("credentials file: %w", err)
		}
	}
	logFile := strings.TrimSpace(os.Getenv("DESKPEER_LOG_FILE"))
	fmt.Printf("check OK\nAgent: %s\nConfig: %s\nCredentials: %s\nLog: %s\nCommand: %s\n", cfg.AgentPath, cfg.ConfigPath, credentials, logFile, command)
	return nil
}

func installService(args []string) error {
	cfg, err := parseServiceArgs(args)
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}
	enableSoftwareSASGeneration()
	ensureSharedServiceDataDir(cfg.OwnerSID)

	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager (run as administrator): %w", err)
	}
	defer manager.Disconnect()

	if existing, openErr := manager.OpenService(serviceName); openErr == nil {
		_, _ = existing.Control(svc.Stop)
		stopDeadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(stopDeadline) {
			status, qErr := existing.Query()
			if qErr == nil && status.State == svc.Stopped {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		_ = existing.Delete()
		_ = existing.Close()
		deleteDeadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deleteDeadline) {
			probe, pErr := manager.OpenService(serviceName)
			if pErr != nil {
				if errors.Is(pErr, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
					break
				}
				break
			}
			_ = probe.Close()
			time.Sleep(250 * time.Millisecond)
		}
	}

	service, err := manager.CreateService(serviceName, executable, mgr.Config{
		DisplayName: "DeskPeer Agent Service",
		Description: "Launches the DeskPeer Agent in the active user session with lock screen and UAC support.",
		StartType:   mgr.StartAutomatic,
	}, "run", "--agent", cfg.AgentPath, "--config", cfg.ConfigPath)
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	defer service.Close()
	if err := service.Start(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	fmt.Printf("DeskPeer service installed and started.\nAgent: %s\nConfig: %s\n", cfg.AgentPath, cfg.ConfigPath)
	return nil
}

func enableSoftwareSASGeneration() {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.SetDWordValue("SoftwareSASGeneration", 3)
}

func ensureSharedServiceDataDir(ownerSID string) {
	programData := strings.TrimSpace(os.Getenv("ProgramData"))
	if programData == "" {
		return
	}
	dir := filepath.Join(programData, "DeskPeer")
	if err := os.MkdirAll(dir, 0o700); err != nil || isReparsePoint(dir) {
		return
	}
	_ = applyServiceDACLWithOwner(dir, ownerSID)
}

func uninstallService() error {
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager (run as administrator): %w", err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("open service: %w", err)
	}
	defer service.Close()
	_, _ = service.Control(svc.Stop)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		status, err := service.Query()
		if err == nil && status.State == svc.Stopped {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err := service.Delete(); err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	fmt.Println("DeskPeer service removed.")
	return nil
}

func serviceStatus() error {
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("open service: %w", err)
	}
	defer service.Close()
	status, err := service.Query()
	if err != nil {
		return fmt.Errorf("query service: %w", err)
	}
	fmt.Printf("state=%v pid=%d\n", status.State, status.ProcessId)
	return nil
}

func runService(args []string) error {
	cfg, err := parseServiceArgs(args)
	if err != nil {
		return err
	}
	return svc.Run(serviceName, &serviceHandler{config: cfg, log: newServiceLogger()})
}

type serviceHandler struct {
	config serviceConfig
	log    *slog.Logger
}

func (h *serviceHandler) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		runner := &sessionRunner{
			source:     windowsSessionSource{},
			launcher:   windowsLauncher{config: h.config},
			log:        h.log,
			configPath: h.config.ConfigPath,
			agentPath:  h.config.AgentPath,
		}
		runner.Run(ctx)
		close(finished)
	}()
	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for request := range requests {
		switch request.Cmd {
		case svc.Interrogate:
			changes <- request.CurrentStatus
		case svc.Stop, svc.Shutdown:
			changes <- svc.Status{State: svc.StopPending}
			cancel()
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				if h.log != nil {
					h.log.Warn("session runner did not stop before service deadline")
				}
			}
			return false, 0
		}
	}
	cancel()
	return false, 0
}

func applyServiceDACL(path string) error {
	return applyServiceDACLWithOwner(path, "")
}

func applyServiceDACLWithOwner(path, ownerSID string) error {
	sddl := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if ownerSID = strings.TrimSpace(ownerSID); ownerSID != "" {
		if sid, err := windows.StringToSid(ownerSID); err == nil && sid != nil {
			sddl += fmt.Sprintf("(A;OICI;FA;;;%s)", sid.String())
		}
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	)
}

func isReparsePoint(path string) bool {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	attrs, err := windows.GetFileAttributes(ptr)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func newServiceLogger() *slog.Logger {
	fallback := slog.New(slog.NewTextHandler(os.Stderr, nil))
	programData := strings.TrimSpace(os.Getenv("ProgramData"))
	if programData == "" {
		return fallback
	}
	dir := filepath.Join(programData, "DeskPeer")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fallback
	}
	if isReparsePoint(dir) {
		return fallback
	}
	_ = applyServiceDACL(dir)
	logPath := filepath.Join(dir, "service.log")
	if info, err := os.Lstat(logPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || isReparsePoint(logPath) {
			return fallback
		}
	} else if !os.IsNotExist(err) {
		return fallback
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fallback
	}
	_ = applyServiceDACL(logPath)
	return slog.New(slog.NewTextHandler(file, nil))
}
