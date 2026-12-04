package uispec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndEmitAllTargets(t *testing.T) {
	root := filepath.Join("..", "..")
	bundle, err := LoadAndValidate(root)
	if err != nil {
		t.Fatalf("LoadAndValidate failed: %v", err)
	}
	if bundle.Styles.PresetID != "n4" {
		t.Fatalf("PresetID = %q, want n4", bundle.Styles.PresetID)
	}

	arts, err := BuildArtifacts(bundle, TargetAll)
	if err != nil {
		t.Fatalf("BuildArtifacts(TargetAll) failed: %v", err)
	}
	if len(arts) != 6 {
		t.Fatalf("got %d artifacts, want 6 (Go + Android + iOS styles & motion)", len(arts))
	}

	var sawIdleField, sawKotlinStyles, sawKotlinDock, sawSwiftStyles, sawSwiftDock bool
	for _, a := range arts {
		txt := string(a.Content)
		if strings.HasSuffix(a.RelPath, "tokens_gen.go") && strings.Contains(txt, "SurfaceListRowIdle") {
			sawIdleField = true
		}
		if strings.HasSuffix(a.RelPath, "N4TokensGen.kt") {
			for _, sym := range []string{"HighContrastLightTextPrimary", "SurfaceHeroCardLightStart", "ChamferFocusRingWidth", "BrandGinkgoLightRight"} {
				if !strings.Contains(txt, sym) {
					t.Fatalf("N4TokensGen.kt missing %q", sym)
				}
			}
			sawKotlinStyles = true
		}
		if strings.HasSuffix(a.RelPath, "N4MotionTokensGen.kt") && strings.Contains(txt, "DOCK_SNAP_STIFFNESS") {
			for _, sym := range []string{"SOFT_STIFFNESS", "SIDE_SHEET_STIFFNESS", "VIRTUAL_MOUSE_PAD_DRAG_SNAP_MS"} {
				if !strings.Contains(txt, sym) {
					t.Fatalf("N4MotionTokensGen.kt missing %q", sym)
				}
			}
			sawKotlinDock = true
			if strings.Contains(txt, "CAROUSEL_") {
				t.Fatal("Android motion tokens must stay decoupled from desktop carousel constants")
			}
		}
		if strings.HasSuffix(a.RelPath, "N4TokensGen.swift") {
			for _, sym := range []string{"textBase", "highContrastLightTextPrimary", "surfaceHeroCardLightStart", "chamferFocusRingWidth", "brandGinkgoLightRight"} {
				if !strings.Contains(txt, sym) {
					t.Fatalf("N4TokensGen.swift missing %q", sym)
				}
			}
			sawSwiftStyles = true
		}
		if strings.HasSuffix(a.RelPath, "N4MotionTokensGen.swift") && strings.Contains(txt, "dockSnapStiffness") {
			for _, sym := range []string{"snappyStiffness", "softStiffness", "sideSheetStiffness", "virtualMousePadDragSnapSeconds"} {
				if !strings.Contains(txt, sym) {
					t.Fatalf("N4MotionTokensGen.swift missing %q", sym)
				}
			}
			sawSwiftDock = true
		}
	}
	if !sawIdleField || !sawKotlinStyles || !sawKotlinDock || !sawSwiftStyles || !sawSwiftDock {
		t.Fatalf("missing expected platform symbols: goIdle=%v ktStyles=%v ktDock=%v swiftStyles=%v swiftDock=%v", sawIdleField, sawKotlinStyles, sawKotlinDock, sawSwiftStyles, sawSwiftDock)
	}
}

func TestStrictRejectsUnknownFieldOrBadHex(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "ui-spec", "styles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "ui-spec", "motion"), 0o755); err != nil {
		t.Fatal(err)
	}
	badJSON := `{"schemaVersion":1,"presetId":"n4","unknownExtraKey":true}`
	if err := os.WriteFile(filepath.Join(tmp, "ui-spec", "styles", "n4-tokens.json"), []byte(badJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAndValidate(tmp); err == nil {
		t.Fatal("expected strict JSON decoder to reject unknownExtraKey")
	}
}
