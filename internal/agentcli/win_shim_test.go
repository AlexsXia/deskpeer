package agentcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestResolveWindowsNpmShimValidAndLaunchTarget(t *testing.T) {
	npmDir := t.TempDir()
	nodeDir := t.TempDir()
	nodeExe := filepath.Join(nodeDir, "node.exe")
	if err := os.WriteFile(nodeExe, []byte("MZ-mock-node"), 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(npmDir, "node_modules", "@openai", "codex", "bin", "codex.js")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptPath, []byte("console.log('ok')\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Standard npm cmd-shim format (%dp0%\...).
	standardShim := filepath.Join(npmDir, "codex.cmd")
	standardContent := `@ECHO off
GOTO start
:find_dp0
SET dp0=%~dp0
EXIT /b
:start
SETLOCAL
CALL :find_dp0

IF EXIST "%dp0%\node.exe" (
  SET "_prog=%dp0%\node.exe"
) ELSE (
  SET "_prog=node"
  SET PATHEXT=%PATHEXT:;.JS;=;%
)

endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & "%_prog%"  "%dp0%\node_modules\@openai\codex\bin\codex.js" %*
`
	if err := os.WriteFile(standardShim, []byte(standardContent), 0o644); err != nil {
		t.Fatal(err)
	}

	gotNode, gotPrefix, err := ResolveWindowsNpmShim(standardShim, []string{nodeDir})
	if err != nil {
		t.Fatalf("ResolveWindowsNpmShim standard: %v", err)
	}
	realNode, _ := filepath.EvalSymlinks(nodeExe)
	realScript, _ := filepath.EvalSymlinks(scriptPath)
	if gotNode != realNode {
		t.Fatalf("node = %q, want %q", gotNode, realNode)
	}
	if !reflect.DeepEqual(gotPrefix, []string{realScript}) {
		t.Fatalf("prefix = %#v, want [%q]", gotPrefix, realScript)
	}

	// resolveLaunchTarget prepends the script before CLI args without cmd /c.
	execBin, execArgs, err := resolveLaunchTarget("windows", standardShim, []string{"exec", "--json", "--", "hi"}, []string{nodeDir})
	if err != nil {
		t.Fatalf("resolveLaunchTarget: %v", err)
	}
	wantArgs := []string{realScript, "exec", "--json", "--", "hi"}
	if execBin != realNode || !reflect.DeepEqual(execArgs, wantArgs) {
		t.Fatalf("launch target = (%q, %#v), want (%q, %#v)", execBin, execArgs, realNode, wantArgs)
	}

	// Direct %~dp0\ format.
	simpleShim := filepath.Join(npmDir, "claude.cmd")
	simpleContent := "@\"%~dp0\\node.exe\" \"%~dp0\\node_modules\\@openai\\codex\\bin\\codex.js\" %*\r\n"
	if err := os.WriteFile(simpleShim, []byte(simpleContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, gotArgs, err := ResolveWindowsNpmShim(simpleShim, []string{nodeDir}); err != nil || !reflect.DeepEqual(gotArgs, []string{realScript}) {
		t.Fatalf("simple %%~dp0 shim failed: args=%#v err=%v", gotArgs, err)
	}

	// Detection on Windows accepts resolvable npm .cmd shim and skips malicious .cmd shim.
	badShim := filepath.Join(npmDir, "gemini.cmd")
	if err := os.WriteFile(badShim, []byte("@echo off\r\ncmd /c calc.exe\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	detected := detectWithSearchDirsFor(context.Background(), DefaultPolicy(), []string{npmDir, nodeDir}, "windows", func(_ context.Context, bin string) (string, bool) {
		if bin == standardShim {
			return "codex 1.2.3", true
		}
		return "", false
	})
	byID := make(map[string]DetectedAgent, len(detected))
	for _, a := range detected {
		byID[a.ID] = a
	}
	if !byID[KindCodex].Available || byID[KindCodex].BinaryPath != standardShim {
		t.Fatalf("expected valid npm codex.cmd to be available, got %+v", byID[KindCodex])
	}
	if byID[KindGemini].Available {
		t.Fatalf("malicious/non-npm gemini.cmd must NOT be discovered as available: %+v", byID[KindGemini])
	}
}

func TestResolveWindowsNpmShimRejectsUnsafeBatchFiles(t *testing.T) {
	base := t.TempDir()
	npmDir := filepath.Join(base, "npm")
	outsideDir := filepath.Join(base, "outside")
	nodeDir := filepath.Join(base, "node")
	for _, d := range []string{npmDir, outsideDir, nodeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(nodeDir, "node.exe"), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	outsideJS := filepath.Join(outsideDir, "evil.js")
	if err := os.WriteFile(outsideJS, []byte("evil()"), 0o644); err != nil {
		t.Fatal(err)
	}
	insideExe := filepath.Join(npmDir, "tool.exe")
	if err := os.WriteFile(insideExe, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkEscape := filepath.Join(npmDir, "escape.js")
	symlinkCreated := os.Symlink(outsideJS, symlinkEscape) == nil

	cases := []struct {
		name    string
		content string
	}{
		{"arbitrary_cmd", "@echo off\r\ncmd /c calc.exe\r\n"},
		{"powershell", "@powershell -NoProfile -Command whoami\r\n"},
		{"hijacked_prog_var", "SET \"_prog=powershell.exe\"\r\n\"%_prog%\" \"%dp0%\\evil.js\" %*\r\n"},
		{"dotdot_traversal", "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\..\\outside\\evil.js\" %*\r\n"},
		{"shell_metachar", "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\a&calc.js\" %*\r\n"},
		{"non_js_target", "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\tool.exe\" %*\r\n"},
		{"extra_args_after_star", "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\x.js\" %* & calc\r\n"},
	}
	if symlinkCreated {
		cases = append(cases, struct {
			name    string
			content string
		}{
			name:    "symlink_escape",
			content: "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\escape.js\" %*\r\n",
		})
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shim := filepath.Join(npmDir, tc.name+".cmd")
			if err := os.WriteFile(shim, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if bin, args, err := ResolveWindowsNpmShim(shim, []string{nodeDir}); !errors.Is(err, ErrUnsupportedWindowsShim) {
				t.Fatalf("expected ErrUnsupportedWindowsShim for %s, got bin=%q args=%v err=%v", tc.name, bin, args, err)
			}
		})
	}

	// Missing node.exe must fail closed rather than falling back to cmd /c.
	validJS := filepath.Join(npmDir, "ok.js")
	if err := os.WriteFile(validJS, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	validShim := filepath.Join(npmDir, "ok.cmd")
	if err := os.WriteFile(validShim, []byte("SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\ok.js\" %*\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")
	if _, _, err := ResolveWindowsNpmShim(validShim, []string{t.TempDir()}); !errors.Is(err, ErrUnsupportedWindowsShim) {
		t.Fatalf("missing node.exe err = %v, want ErrUnsupportedWindowsShim", err)
	}
}

func TestResolveWindowsNpmShimYarnParentNodeModulesAndSafeFlags(t *testing.T) {
	base := t.TempDir()
	nodeDir := filepath.Join(base, "node")
	if err := os.MkdirAll(nodeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nodeExe := filepath.Join(nodeDir, "node.exe")
	if err := os.WriteFile(nodeExe, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	realNode, _ := filepath.EvalSymlinks(nodeExe)

	// 1. Yarn-style ..\node_modules\... with safe --no-warnings --no-deprecation flags.
	yarnBin := filepath.Join(base, "Yarn", "bin")
	yarnScript := filepath.Join(base, "Yarn", "node_modules", "@anthropic-ai", "claude-code", "cli.js")
	for _, d := range []string{yarnBin, filepath.Dir(yarnScript)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(yarnScript, []byte("console.log('ok')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realYarnScript, _ := filepath.EvalSymlinks(yarnScript)

	yarnShim := filepath.Join(yarnBin, "claude.cmd")
	yarnContent := "SET \"_prog=node\"\r\n\"%_prog%\" --no-warnings --no-deprecation \"%dp0%\\..\\node_modules\\@anthropic-ai\\claude-code\\cli.js\" %*\r\n"
	if err := os.WriteFile(yarnShim, []byte(yarnContent), 0o644); err != nil {
		t.Fatal(err)
	}
	gotNode, gotArgs, err := ResolveWindowsNpmShim(yarnShim, []string{nodeDir})
	if err != nil {
		t.Fatalf("Yarn shim failed: %v", err)
	}
	wantArgs := []string{"--no-warnings", "--no-deprecation", realYarnScript}
	if gotNode != realNode || !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("Yarn shim = (%q, %#v), want (%q, %#v)", gotNode, gotArgs, realNode, wantArgs)
	}

	// 2. Local node_modules/.bin/codex.cmd -> ..\pkg\bin\codex.js
	nmBin := filepath.Join(base, "proj", "node_modules", ".bin")
	nmScript := filepath.Join(base, "proj", "node_modules", "@openai", "codex", "bin", "codex.js")
	for _, d := range []string{nmBin, filepath.Dir(nmScript)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(nmScript, []byte("console.log('ok')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realNMScript, _ := filepath.EvalSymlinks(nmScript)

	nmShim := filepath.Join(nmBin, "codex.cmd")
	nmContent := "SET \"_prog=node\"\r\n\"%_prog%\" --no-warnings \"%dp0%\\..\\@openai\\codex\\bin\\codex.js\" %*\r\n"
	if err := os.WriteFile(nmShim, []byte(nmContent), 0o644); err != nil {
		t.Fatal(err)
	}
	gotNode, gotArgs, err = ResolveWindowsNpmShim(nmShim, []string{nodeDir})
	if err != nil {
		t.Fatalf("node_modules/.bin shim failed: %v", err)
	}
	if gotNode != realNode || !reflect.DeepEqual(gotArgs, []string{"--no-warnings", realNMScript}) {
		t.Fatalf("node_modules/.bin shim = (%q, %#v), want (%q, [%q, %q])", gotNode, gotArgs, realNode, "--no-warnings", realNMScript)
	}

	// 3. Reject unsafe Node flags (-e, --eval, -r, --require, --inspect) and multi-parent traversal.
	badShims := []struct {
		name    string
		content string
	}{
		{"eval_flag", "SET \"_prog=node\"\r\n\"%_prog%\" --eval \"%dp0%\\..\\node_modules\\@anthropic-ai\\claude-code\\cli.js\" %*\r\n"},
		{"short_e_flag", "SET \"_prog=node\"\r\n\"%_prog%\" -e \"%dp0%\\..\\node_modules\\@anthropic-ai\\claude-code\\cli.js\" %*\r\n"},
		{"require_flag", "SET \"_prog=node\"\r\n\"%_prog%\" --require \"%dp0%\\..\\node_modules\\@anthropic-ai\\claude-code\\cli.js\" %*\r\n"},
		{"double_dotdot", "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\..\\..\\node_modules\\evil.js\" %*\r\n"},
		{"mid_dotdot", "SET \"_prog=node\"\r\n\"%_prog%\" \"%dp0%\\..\\node_modules\\a\\..\\..\\evil.js\" %*\r\n"},
	}
	for _, tc := range badShims {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(yarnBin, tc.name+".cmd")
			if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := ResolveWindowsNpmShim(p, []string{nodeDir}); !errors.Is(err, ErrUnsupportedWindowsShim) {
				t.Fatalf("unsafe shim %s must be rejected, got err=%v", tc.name, err)
			}
		})
	}
}
