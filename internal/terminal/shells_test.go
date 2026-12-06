package terminal

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestSanitizeChildEnvStripsDeskPeerAndClaudeMarkers(t *testing.T) {
	in := []string{
		"PATH=/usr/bin:/bin",
		"HOME=/Users/alice",
		"DESKPEER_PASSWORD=super-secret",
		"deskpeer_session_path=/tmp/session.json",
		"DESKPEER_AUTH_TOKEN=tok-123",
		"CLAUDECODE=1",
		"claudecode=1",
		"CLAUDE_CODE_ENTRYPOINT=cli",
		"claude_code_entrypoint=sdk",
		"CUSTOM_APP=keep-me",
		"MALFORMED_NO_EQUALS",
	}
	got := SanitizeChildEnv(in)
	want := []string{
		"PATH=/usr/bin:/bin",
		"HOME=/Users/alice",
		"CUSTOM_APP=keep-me",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SanitizeChildEnv =\n%#v\nwant =\n%#v", got, want)
	}
}

func TestDiscoverShellsForOSWindowsPreferenceAndOverrides(t *testing.T) {
	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	t.Setenv("SystemRoot", `C:\Windows`)
	t.Setenv("LOCALAPPDATA", `C:\Users\Alice\AppData\Local`)
	t.Setenv("COMSPEC", `C:\Windows\System32\cmd.exe`)

	available := map[string]bool{
		`c:\program files\powershell\7\pwsh.exe`:                         true,
		`c:\windows\system32\windowspowershell\v1.0\powershell.exe`:      true,
		`c:\windows\system32\cmd.exe`:                                    true,
		`c:\program files\git\bin\bash.exe`:                              true,
		`c:\windows\system32\wsl.exe`:                                    true,
		`c:\windows\system32\bash.exe`:                                   true, // WSL legacy alias; must NOT be misidentified as git-bash
	}
	lookup := func(cand string) (string, bool) {
		if available[strings.ToLower(cand)] {
			return cand, true
		}
		return "", false
	}

	// Auto default prefers pwsh -> powershell -> cmd.
	shells := DiscoverShellsForOS("windows", nil, lookup, "")
	if len(shells) != 5 {
		t.Fatalf("windows shells len = %d, want 5: %+v", len(shells), shells)
	}
	wantIDs := []string{"pwsh", "powershell", "cmd", "git-bash", "wsl"}
	for i, wantID := range wantIDs {
		if shells[i].ID != wantID {
			t.Fatalf("shells[%d].ID = %q, want %q", i, shells[i].ID, wantID)
		}
	}
	if !shells[0].IsDefault || shells[1].IsDefault || shells[2].IsDefault {
		t.Fatalf("auto default should pick pwsh, got %+v", shells)
	}

	// Explicit defaultShellID overrides auto selection.
	override := DiscoverShellsForOS("windows", nil, lookup, "git-bash")
	for _, s := range override {
		if want := s.ID == "git-bash"; s.IsDefault != want {
			t.Fatalf("shell %s IsDefault=%v, want %v", s.ID, s.IsDefault, want)
		}
	}

	// Without pwsh, auto falls back to powershell; without Git install, System32\bash.exe must NOT appear as git-bash.
	delete(available, `c:\program files\powershell\7\pwsh.exe`)
	delete(available, `c:\program files\git\bin\bash.exe`)
	noPwsh := DiscoverShellsForOS("windows", []string{`C:\Windows\System32`}, lookup, "pwsh")
	var foundPS, foundGitBash bool
	for _, s := range noPwsh {
		if s.ID == "powershell" && s.IsDefault {
			foundPS = true
		}
		if s.ID == "git-bash" {
			foundGitBash = true
		}
	}
	if !foundPS {
		t.Fatalf("expected powershell as fallback default when pwsh unavailable: %+v", noPwsh)
	}
	if foundGitBash {
		t.Fatalf("System32\\bash.exe must NOT be discovered as git-bash: %+v", noPwsh)
	}

	// LOCALAPPDATA\Microsoft\WindowsApps\pwsh.exe is discovered too.
	available[`c:\users\alice\appdata\local\microsoft\windowsapps\pwsh.exe`] = true
	withAppStorePwsh := DiscoverShellsForOS("windows", nil, lookup, "")
	if len(withAppStorePwsh) == 0 || withAppStorePwsh[0].ID != "pwsh" || !withAppStorePwsh[0].IsDefault {
		t.Fatalf("expected WindowsApps pwsh to be discovered and default, got %+v", withAppStorePwsh)
	}
}

func TestDiscoverShellsForOSDarwinLinuxAndCustomShell(t *testing.T) {
	unixAvail := map[string]bool{
		"/bin/zsh":               true,
		"/bin/bash":              true,
		"/opt/homebrew/bin/fish": true,
		"/usr/bin/fish":          true,
		"/bin/sh":                true,
		"/opt/homebrew/bin/nu":   true,
	}
	lookup := func(cand string) (string, bool) {
		if unixAvail[cand] {
			return cand, true
		}
		return "", false
	}

	// macOS auto default: zsh -> bash -> sh (without custom $SHELL).
	macShells := discoverShellsWithEnv("darwin", shellEnvConfig{}, nil, lookup, "")
	if len(macShells) != 4 || macShells[0].ID != "zsh" || !macShells[0].IsDefault {
		t.Fatalf("macOS shells mismatch: %+v", macShells)
	}

	// Linux auto default: bash -> zsh -> sh.
	linuxShells := discoverShellsWithEnv("linux", shellEnvConfig{}, nil, lookup, "")
	if len(linuxShells) != 4 || linuxShells[0].ID != "bash" || !linuxShells[0].IsDefault {
		t.Fatalf("linux shells mismatch: %+v", linuxShells)
	}

	// Custom $SHELL is discovered and preferred when defaultShellID == "".
	customShells := discoverShellsWithEnv("darwin", shellEnvConfig{shellEnv: "/opt/homebrew/bin/nu"}, nil, lookup, "")
	var foundNu bool
	for _, s := range customShells {
		if s.ID == "nu" && s.Path == "/opt/homebrew/bin/nu" && s.IsDefault {
			foundNu = true
		}
	}
	if !foundNu {
		t.Fatalf("expected custom $SHELL nu to be discovered and default: %+v", customShells)
	}
}

func TestResolveShellLaunchFromProfilesSecurityAndArgs(t *testing.T) {
	profiles := []protocol.ShellProfile{
		{ID: "pwsh", Name: "PowerShell 7", Path: `C:\Program Files\PowerShell\7\pwsh.exe`, IsDefault: true},
		{ID: "git-bash", Name: "Git Bash", Path: `C:\Program Files\Git\bin\bash.exe`},
		{ID: "cmd", Name: "Command Prompt (CMD)", Path: `C:\Windows\System32\cmd.exe`},
	}

	// Empty request selects default profile.
	prof, args, err := ResolveShellLaunchFromProfiles(profiles, "", "")
	if err != nil || prof.ID != "pwsh" || len(args) != 0 {
		t.Fatalf("default resolve = (%+v, %#v, %v)", prof, args, err)
	}

	// Git Bash receives interactive login args.
	prof, args, err = ResolveShellLaunchFromProfiles(profiles, "git-bash", "")
	if err != nil || prof.ID != "git-bash" || !reflect.DeepEqual(args, []string{"--login", "-i"}) {
		t.Fatalf("git-bash resolve = (%+v, %#v, %v)", prof, args, err)
	}

	// Arbitrary path injection or unknown shell_id MUST fail closed.
	for _, bad := range []string{
		"/bin/sh",
		`C:\Windows\System32\calc.exe`,
		`..\..\evil.exe`,
		"pwsh; calc.exe",
		"nonexistent",
	} {
		if p, a, err := ResolveShellLaunchFromProfiles(profiles, bad, ""); !errors.Is(err, ErrShellNotFound) {
			t.Fatalf("requestedID %q must fail closed with ErrShellNotFound, got prof=%+v args=%v err=%v", bad, p, a, err)
		}
	}
}

func TestVTScreenDECCKMApplicationCursorKeys(t *testing.T) {
	scr := NewScreen(80, 24)
	if scr.ApplicationCursorKeys() {
		t.Fatal("ApplicationCursorKeys must default to false")
	}
	scr.Write([]byte("\x1b[?1h"))
	if !scr.ApplicationCursorKeys() {
		t.Fatal("expected ApplicationCursorKeys() == true after CSI ?1h")
	}
	// Alt screen enter/leave must not unexpectedly clobber DECCKM until CSI ?1l or full reset.
	scr.Write([]byte("\x1b[?1049hTUI\x1b[?1049l"))
	if !scr.ApplicationCursorKeys() {
		t.Fatal("expected ApplicationCursorKeys() to stay true across ?1049l until ?1l")
	}
	scr.Write([]byte("\x1b[?1l"))
	if scr.ApplicationCursorKeys() {
		t.Fatal("expected ApplicationCursorKeys() == false after CSI ?1l")
	}
	// Combined DEC private modes (?1;1049h) and RIS (ESC c) reset.
	scr.Write([]byte("\x1b[?1;1049h"))
	if !scr.ApplicationCursorKeys() || !scr.AltScreen() {
		t.Fatalf("expected combined ?1;1049h to enable both DECCKM and altScreen (app=%v alt=%v)", scr.ApplicationCursorKeys(), scr.AltScreen())
	}
	scr.Write([]byte("\x1bc"))
	if scr.ApplicationCursorKeys() || scr.AltScreen() {
		t.Fatalf("ESC c full reset must clear DECCKM and altScreen (app=%v alt=%v)", scr.ApplicationCursorKeys(), scr.AltScreen())
	}
}
