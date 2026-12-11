package repoguard

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// iosOnChangeTwoParamRe matches the iOS 17+ onChange(of:initial:_:) overload that
// takes a two-parameter (oldValue, newValue) closure.
var iosOnChangeTwoParamRe = regexp.MustCompile(`\.onChange\(of:[^\n]*\)\s*\{\s*[A-Za-z_][A-Za-z0-9_]*\s*,\s*[A-Za-z_][A-Za-z0-9_]*\s+in`)

// TestIOSAppUsesIOS16CompatibleOnChange protects the iOS 16 deployment target.
//
// The local `swiftc -parse` step in tools/verify-local.sh only checks syntax: it
// resolves no availability metadata, so `onChange(of:) { old, new in ... }` parses
// happily on a CommandLineTools-only Mac while `xcodebuild -destination iphoneos`
// fails with "'onChange(of:initial:_:)' is only available in iOS 17.0 or newer".
// That exact regression failed CI job ios (run 48677003564) on 2026-12-11, so the
// single-parameter closure is enforced here, where the local gate can see it.
func TestIOSAppUsesIOS16CompatibleOnChange(t *testing.T) {
	root := repoPath("ios")
	checked := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || !strings.HasSuffix(path, ".swift") {
			return walkErr
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		checked++
		src := strings.ReplaceAll(string(data), "\r\n", "\n")
		if loc := iosOnChangeTwoParamRe.FindStringIndex(src); loc != nil {
			line := 1 + strings.Count(src[:loc[0]], "\n")
			t.Errorf("%s:%d uses .onChange(of:) { old, new in }, which needs iOS 17+; use the single-parameter closure so the iOS 16 deployment target keeps building",
				filepath.ToSlash(filepath.Join("ios", rel)), line)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk ios sources: %v", err)
	}
	if checked == 0 {
		t.Fatal("no iOS Swift sources were scanned; the guard is not looking at the app")
	}
}
