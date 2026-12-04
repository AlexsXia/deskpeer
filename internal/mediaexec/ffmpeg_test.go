package mediaexec

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindFFmpegFindsBundledRuntime(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(root, "resources", runtime.GOOS+"-"+runtime.GOARCH, "ffmpeg")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bundled, name)
	if err := os.WriteFile(executable, []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "1")
	t.Setenv("DESKPEER_FFMPEG_PATH", "")
	t.Setenv("PATH", "")
	got, err := FindFFmpeg()
	if err != nil {
		t.Fatal(err)
	}
	gotResolved, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	wantResolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(gotResolved) != filepath.Clean(wantResolved) {
		t.Fatalf("FindFFmpeg() = %s, want %s", got, executable)
	}
}

func TestFindFFmpegFindsNestedAgentRuntime(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(root, "resources", runtime.GOOS+"-"+runtime.GOARCH, "DeskPeerAgent.app", "Contents", "Resources", "ffmpeg")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bundled, name)
	if err := os.WriteFile(executable, []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "1")
	t.Setenv("DESKPEER_FFMPEG_PATH", "")
	t.Setenv("PATH", "")
	got, err := FindFFmpeg()
	if err != nil {
		t.Fatal(err)
	}
	gotResolved, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	wantResolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(gotResolved) != filepath.Clean(wantResolved) {
		t.Fatalf("FindFFmpeg() = %s, want %s", got, executable)
	}
}

func TestFindFFmpegIgnoresUntrustedCWDWithoutDevFlag(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cwdBin := filepath.Join(root, name)
	if err := os.WriteFile(cwdBin, []byte("planted"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "")
	t.Setenv("DESKPEER_FFMPEG_PATH", "")
	t.Setenv("PATH", "")
	got, err := FindFFmpeg()
	if err == nil && filepath.Clean(got) == filepath.Clean(cwdBin) {
		t.Fatalf("FindFFmpeg() picked planted CWD binary %s", got)
	}
}

func TestFindFFmpegCandidatesPreservesPriorityOrder(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })

	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	overrideDir := filepath.Join(root, "override")
	bundledDir := filepath.Join(root, "resources", runtime.GOOS+"-"+runtime.GOARCH, "ffmpeg")
	pathDir := filepath.Join(root, "pathbin")
	for _, dir := range []string{overrideDir, bundledDir, pathDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	overrideBin := filepath.Join(overrideDir, name)
	bundledBin := filepath.Join(bundledDir, name)
	pathBin := filepath.Join(pathDir, name)
	for _, p := range []string{overrideBin, bundledBin, pathBin} {
		if err := os.WriteFile(p, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "1")
	t.Setenv("DESKPEER_FFMPEG_PATH", overrideBin)
	t.Setenv("PATH", pathDir)

	candidates := FindFFmpegCandidates()
	resolve := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Clean(real)
		}
		return filepath.Clean(p)
	}
	pos := map[string]int{}
	for idx, c := range candidates {
		pos[resolve(c)] = idx
	}
	iOverride, okOverride := pos[resolve(overrideBin)]
	iBundled, okBundled := pos[resolve(bundledBin)]
	iPath, okPath := pos[resolve(pathBin)]
	if !okOverride || !okBundled || !okPath {
		t.Fatalf("missing candidates in %v (override=%v bundled=%v path=%v)", candidates, okOverride, okBundled, okPath)
	}
	if !(iOverride < iBundled && iBundled < iPath) {
		t.Fatalf("unexpected candidate priority order: override=%d bundled=%d path=%d in %v", iOverride, iBundled, iPath, candidates)
	}
}

func TestFindFFmpegSystemModeOnlyResolvesRelativeToExecutable(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })

	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name = "ffmpeg.exe"
	}

	exeDir := filepath.Join(root, "install", "bin")
	trustedDir := filepath.Join(exeDir, "ffmpeg")
	parentEscapeDir := filepath.Join(root, "install", "Resources", "ffmpeg")
	overrideDir := filepath.Join(root, "attacker-override")
	pathDir := filepath.Join(root, "attacker-path")
	cwdDir := filepath.Join(root, "attacker-cwd")
	for _, dir := range []string{trustedDir, parentEscapeDir, overrideDir, pathDir, cwdDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	trustedBin := filepath.Join(trustedDir, name)
	parentBin := filepath.Join(parentEscapeDir, name)
	overrideBin := filepath.Join(overrideDir, name)
	pathBin := filepath.Join(pathDir, name)
	cwdBin := filepath.Join(cwdDir, name)
	for _, p := range []string{trustedBin, parentBin, overrideBin, pathBin, cwdBin} {
		if err := os.WriteFile(p, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chdir(cwdDir); err != nil {
		t.Fatal(err)
	}

	prevSys := isRunningAsSystemFn
	prevExe := osExecutableFn
	isRunningAsSystemFn = func() bool { return true }
	osExecutableFn = func() (string, error) { return filepath.Join(exeDir, "deskpeer-agent.exe"), nil }
	t.Cleanup(func() {
		isRunningAsSystemFn = prevSys
		osExecutableFn = prevExe
	})

	t.Setenv("DESKPEER_FFMPEG_PATH", overrideBin)
	t.Setenv("DESKPEER_DEV_CWD", "1")
	t.Setenv("PATH", pathDir)

	candidates := FindFFmpegCandidates()
	if len(candidates) != 1 {
		t.Fatalf("system mode candidates = %v, want only [%s]", candidates, trustedBin)
	}
	got, err := FindFFmpeg()
	if err != nil {
		t.Fatalf("FindFFmpeg in system mode: %v", err)
	}
	if filepath.Clean(got) != filepath.Clean(trustedBin) {
		t.Fatalf("FindFFmpeg in system mode = %q, want %q", got, trustedBin)
	}

	// Remove trusted binary -> must NOT fall back to env/PATH/CWD/parent.
	if err := os.Remove(trustedBin); err != nil {
		t.Fatal(err)
	}
	if got, err := FindFFmpeg(); err == nil {
		t.Fatalf("system mode fell back to untrusted ffmpeg %q", got)
	}
}
