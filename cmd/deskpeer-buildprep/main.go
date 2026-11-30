package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	if err := prepare(runtime.GOOS, runtime.GOARCH); err != nil {
		log.Fatal(err)
	}
}

func prepare(goos, goarch string) error {
	if goos == "windows" {
		if err := run("go", "run", "./cmd/deskpeer-mediaprep"); err != nil {
			return err
		}
	}
	return buildAgent(goos, goarch)
}

func buildAgent(goos, goarch string) error {
	if goos == "darwin" {
		return buildDarwinAgent(goarch)
	}
	output := agentResourcePath(goos, goarch)
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fmt.Errorf("create agent resource directory: %w", err)
	}
	cgo := "0"
	if goos == "darwin" {
		if os.Getenv("CGO_ENABLED") == "0" {
			return errors.New("the macOS Agent needs CGO for ScreenCaptureKit and CGEvent; unset CGO_ENABLED or set it to 1")
		}
		cgo = "1"
	}
	command := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", output, "./cmd/deskpeer-agent")
	command.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED="+cgo)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("build DeskPeer Agent for %s/%s: %w", goos, goarch, err)
	}
	fmt.Println("DeskPeer Agent ready:", output)
	return nil
}

func buildDarwinAgent(goarch string) error {
	if os.Getenv("CGO_ENABLED") == "0" {
		return errors.New("the macOS Agent needs CGO for ScreenCaptureKit and CGEvent; unset CGO_ENABLED or set it to 1")
	}
	_ = os.Remove(agentResourcePath("darwin", goarch))
	bundle := agentBundlePath(goarch)
	executable := filepath.Join(bundle, "Contents", "MacOS", "deskpeer-agent")
	if err := os.RemoveAll(bundle); err != nil {
		return fmt.Errorf("replace Agent bundle: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(executable), 0o755); err != nil {
		return fmt.Errorf("create Agent bundle: %w", err)
	}
	version, err := projectVersion()
	if err != nil {
		return err
	}
	command := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", executable, "./cmd/deskpeer-agent")
	command.Env = append(os.Environ(), "GOOS=darwin", "GOARCH="+goarch, "CGO_ENABLED=1")
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("build DeskPeer Agent for darwin/%s: %w", goarch, err)
	}
	if err := writeAgentInfoPlist(filepath.Join(bundle, "Contents", "Info.plist"), version); err != nil {
		return err
	}
	localized := filepath.Join(bundle, "Contents", "Resources", "zh-Hans.lproj")
	if err := os.MkdirAll(localized, 0o755); err != nil {
		return fmt.Errorf("create Agent localization: %w", err)
	}
	if err := os.WriteFile(filepath.Join(localized, "InfoPlist.strings"), []byte(agentInfoPlistStrings), 0o644); err != nil {
		return fmt.Errorf("write Agent localization: %w", err)
	}
	fmt.Println("DeskPeer Agent ready:", bundle)
	return nil
}

func agentResourcePath(goos, goarch string) string {
	name := "deskpeer-agent"
	if goos == "windows" {
		name += ".exe"
	}
	return filepath.Join("resources", goos+"-"+goarch, name)
}

func agentBundlePath(goarch string) string {
	return filepath.Join("resources", "darwin-"+goarch, "DeskPeerAgent.app")
}

func projectVersion() (string, error) {
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		return "", fmt.Errorf("read mygo.json: %w", err)
	}
	var config struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("decode mygo.json: %w", err)
	}
	if config.Version == "" {
		return "0.0.0", nil
	}
	return config.Version, nil
}

func writeAgentInfoPlist(path, version string) error {
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleDisplayName</key><string>DeskPeer Agent</string>
  <key>CFBundleExecutable</key><string>deskpeer-agent</string>
  <key>CFBundleIdentifier</key><string>top.syngnat.deskpeer.agent</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleName</key><string>DeskPeer Agent</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>%s</string>
  <key>CFBundleVersion</key><string>%s</string>
  <key>LSUIElement</key><true/>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSMicrophoneUsageDescription</key><string>DeskPeer Agent sends microphone audio during a remote session when you enable it.</string>
  <key>NSScreenCaptureUsageDescription</key><string>DeskPeer Agent shares this Mac's screen when you approve a remote session.</string>
</dict>
</plist>
`, version, version)
	if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
		return fmt.Errorf("write Agent Info.plist: %w", err)
	}
	return nil
}

const agentInfoPlistStrings = `"NSScreenCaptureUsageDescription" = "DeskPeer Agent 在你允许远程会话时共享这台 Mac 的屏幕。";
"NSMicrophoneUsageDescription" = "DeskPeer Agent 在远程会话中启用麦克风时发送麦克风声音。";
`

func run(name string, args ...string) error {
	command := exec.Command(name, args...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}
