package repoguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/uispec"
)

const (
	maxHandwrittenUILines = 400
	maxUIFuncLines        = 150
)

var (
	colorSelectorBan = map[string]bool{
		"Hex": true, "RGB": true, "RGBA": true, "Oklch": true,
	}
	svgSelectorBan = map[string]bool{
		"MustParseSVG": true, "ParseSVG": true,
	}
	pageMethodBan = map[string]bool{
		"Shadow": true, "InsetShadow": true,
		"LinearGradient": true, "BorderLinearGradient": true,
		"Animate": true, "AnimateTo": true, "Spring": true,
	}
	mobileRawHexRe = regexp.MustCompile(`(#[0-9A-Fa-f]{6}\b|Color\(\s*0x[0-9A-Fa-f]{8}\s*\))`)
)

func TestUISpecGeneratedFilesInSync(t *testing.T) {
	root := repoPath()
	if _, err := uispec.WriteOrCheck(root, uispec.TargetGo, true); err != nil {
		t.Fatal(err)
	}
	androidGen := repoPath("android", "app", "src", "main", "java", "top", "syngnat", "deskpeer", "ui", "n4", "styles", "N4TokensGen.kt")
	if _, err := os.Stat(androidGen); err == nil {
		if _, err := uispec.WriteOrCheck(root, uispec.TargetAndroid, true); err != nil {
			t.Fatal(err)
		}
	}
	iosGen := repoPath("ios", "DeskPeerApp", "UI", "N4", "Styles", "N4TokensGen.swift")
	if _, err := os.Stat(iosGen); err == nil {
		if _, err := uispec.WriteOrCheck(root, uispec.TargetIOS, true); err != nil {
			t.Fatal(err)
		}
	}
}

func collectNonTestGoFiles(rootDir string) ([]string, error) {
	if _, err := os.Stat(rootDir); os.IsNotExist(err) {
		return nil, nil
	}
	var out []string
	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			out = append(out, path)
		}
		return nil
	})
	return out, err
}

func checkDesktopGoSource(relSlash string, src []byte, inPageDir bool) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, relSlash, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	isStylesPkg := strings.HasPrefix(relSlash, "internal/ui/desktop/styles/")
	isIconsPkg := strings.HasPrefix(relSlash, "internal/ui/desktop/icons/")
	isFoundationPkg := strings.HasPrefix(relSlash, "internal/ui/desktop/")
	isGenerated := strings.HasSuffix(relSlash, "_gen.go")

	var violations []string

	for _, imp := range file.Imports {
		impPath := strings.Trim(imp.Path.Value, `"`)
		if isFoundationPkg && strings.HasPrefix(impPath, "syngnat.top/deskpeer/") &&
			!strings.HasPrefix(impPath, "syngnat.top/deskpeer/internal/ui/desktop/") {
			violations = append(violations, fmt.Sprintf("%s: forbidden business/app import %q in desktop UI foundation", relSlash, impPath))
		}
		if inPageDir && strings.HasPrefix(impPath, "syngnat.top/deskpeer/cmd/deskpeer/ui_n4/") {
			ownSub := pageFeatureName(relSlash)
			targetSub := strings.TrimPrefix(impPath, "syngnat.top/deskpeer/cmd/deskpeer/ui_n4/")
			targetSub = strings.Split(targetSub, "/")[0]
			if ownSub != "" && ownSub != "gallery" && ownSub != targetSub {
				violations = append(violations, fmt.Sprintf("%s: cross-feature import %q from feature %q", relSlash, impPath, ownSub))
			}
		}
	}

	if !isGenerated {
		lineCount := strings.Count(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n") + 1
		if lineCount > maxHandwrittenUILines {
			violations = append(violations, fmt.Sprintf("%s: %d lines exceeds %d-line UI file limit", relSlash, lineCount, maxHandwrittenUILines))
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncDecl:
			if !isGenerated && node.Body != nil {
				start := fset.Position(node.Pos()).Line
				end := fset.Position(node.End()).Line
				if end-start+1 > maxUIFuncLines {
					violations = append(violations, fmt.Sprintf("%s:%d: func %s has %d lines (limit %d)", relSlash, start, node.Name.Name, end-start+1, maxUIFuncLines))
				}
			}
		case *ast.CallExpr:
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pos := fset.Position(sel.Pos())
			if pkgIdent, ok := sel.X.(*ast.Ident); ok && pkgIdent.Name == "ui" {
				if colorSelectorBan[sel.Sel.Name] && !isStylesPkg {
					violations = append(violations, fmt.Sprintf("%s:%d: raw ui.%s forbidden outside internal/ui/desktop/styles", relSlash, pos.Line, sel.Sel.Name))
				}
				if svgSelectorBan[sel.Sel.Name] && !isIconsPkg {
					violations = append(violations, fmt.Sprintf("%s:%d: raw ui.%s forbidden outside internal/ui/desktop/icons", relSlash, pos.Line, sel.Sel.Name))
				}
			}
			if inPageDir && pageMethodBan[sel.Sel.Name] {
				violations = append(violations, fmt.Sprintf("%s:%d: raw .%s(...) forbidden in ui_n4 pages; use styles/motion/kit", relSlash, pos.Line, sel.Sel.Name))
			}
		}
		return true
	})

	return violations, nil
}

func pageFeatureName(relSlash string) string {
	const prefix = "cmd/deskpeer/ui_n4/"
	if !strings.HasPrefix(relSlash, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(relSlash, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[0]
}

func TestDesktopUIArchitectureRules(t *testing.T) {
	root := repoPath()
	targets := []struct {
		rel    string
		isPage bool
	}{
		{"internal/uispec", false},
		{"tools/gen-ui-spec", false},
		{"internal/ui/desktop", false},
		{"cmd/deskpeer/uibridge", false},
		{"cmd/deskpeer/ui_n4", true},
	}

	var allViolations []string
	for _, tg := range targets {
		files, err := collectNonTestGoFiles(filepath.Join(root, filepath.FromSlash(tg.rel)))
		if err != nil {
			t.Fatalf("walk %s: %v", tg.rel, err)
		}
		for _, abs := range files {
			rel, err := filepath.Rel(root, abs)
			if err != nil {
				t.Fatal(err)
			}
			relSlash := filepath.ToSlash(rel)
			src, err := os.ReadFile(abs)
			if err != nil {
				t.Fatal(err)
			}
			vs, err := checkDesktopGoSource(relSlash, src, tg.isPage)
			if err != nil {
				t.Fatalf("parse %s: %v", relSlash, err)
			}
			allViolations = append(allViolations, vs...)
		}
	}

	if len(allViolations) > 0 {
		t.Fatalf("UI architecture violations:\n  - %s", strings.Join(allViolations, "\n  - "))
	}
}

func TestLegacyUIFilesDoNotBloat(t *testing.T) {
	caps := map[string]int{
		"cmd/deskpeer/session_controller.go": 3280,
		"cmd/deskpeer/devices_view.go":       1085,
		"cmd/deskpeer/components.go":         940,
		"cmd/deskpeer/quick_connect_view.go": 740,
		"cmd/deskpeer/home_view.go":          620,
	}
	for rel, maxLines := range caps {
		content := readRepoFile(t, strings.Split(rel, "/")...)
		lines := strings.Count(content, "\n") + 1
		if lines > maxLines {
			t.Fatalf("%s grew to %d lines (cap %d); place new N4 UI under internal/ui/desktop or cmd/deskpeer/ui_n4", rel, lines, maxLines)
		}
	}
}

func TestMobileN4DirectoriesCleanWhenPresent(t *testing.T) {
	dirs := []struct {
		root      string
		ext       string
		stylesSub string
	}{
		{repoPath("android", "app", "src", "main", "java", "top", "syngnat", "deskpeer", "ui", "n4"), ".kt", "/styles/"},
		{repoPath("ios", "DeskPeerApp", "UI", "N4"), ".swift", "/Styles/"},
	}

	for _, d := range dirs {
		if _, err := os.Stat(d.root); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(d.root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, d.ext) {
				return err
			}
			slash := filepath.ToSlash(path)
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			txt := strings.ReplaceAll(string(raw), "\r\n", "\n")
			if !strings.HasSuffix(slash, "Gen"+d.ext) {
				if n := strings.Count(txt, "\n") + 1; n > maxHandwrittenUILines {
					t.Errorf("%s has %d lines (limit %d)", slash, n, maxHandwrittenUILines)
				}
			}
			if !strings.Contains(slash, d.stylesSub) && mobileRawHexRe.MatchString(txt) {
				t.Errorf("%s contains raw hex color literal outside styles package", slash)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", d.root, err)
		}
	}
}

func TestUIArchitectureASTViolationDetectors(t *testing.T) {
	badPage := []byte(`package devices
import (
	"github.com/egoist/mygo/ui"
	"syngnat.top/deskpeer/cmd/deskpeer/ui_n4/settings"
)
var _ = settings.Name
func render(el ui.Element) {
	_ = ui.Hex("#ffffff")
	_ = ui.MustParseSVG(nil)
	el.LinearGradient(ui.LinearGradient{})
	el.Spring("x", 0, ui.SpringOptions{})
}
`)
	vs, err := checkDesktopGoSource("cmd/deskpeer/ui_n4/devices/page.go", badPage, true)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	wants := []string{"cross-feature import", "raw ui.Hex", "raw ui.MustParseSVG", "raw .LinearGradient", "raw .Spring"}
	joined := strings.Join(vs, "\n")
	for _, w := range wants {
		if !strings.Contains(joined, w) {
			t.Fatalf("expected detector to catch %q, got:\n%s", w, joined)
		}
	}
}
