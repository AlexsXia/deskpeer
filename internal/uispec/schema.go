package uispec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var hexColorRe = regexp.MustCompile(`^#([0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})$`)

type Bundle struct {
	Styles StyleSpec
	Motion MotionSpec
}

type StyleSpec struct {
	SchemaVersion int                       `json:"schemaVersion"`
	PresetID      string                    `json:"presetId"`
	NameZH        string                    `json:"nameZh"`
	NameEN        string                    `json:"nameEn"`
	Colors        map[string]ThemedColor    `json:"colors"`
	Surfaces      map[string]SurfaceGrad    `json:"surfaces"`
	Chamfers      map[string]ChamferGrad    `json:"chamfers"`
	Shadows       map[string][]ShadowLayer  `json:"shadows"`
	Radii         map[string]float32        `json:"radii"`
	Spacing       map[string]float32        `json:"spacing"`
	Typography    TypographySpec            `json:"typography"`
	BrandGinkgo   BrandGinkgoSpec           `json:"brandGinkgo"`
}

type ThemedColor struct {
	Light             string `json:"light"`
	Dark              string `json:"dark"`
	HighContrastLight string `json:"highContrastLight,omitempty"`
	HighContrastDark  string `json:"highContrastDark,omitempty"`
}

type SurfaceGrad struct {
	Angle float32   `json:"angle"`
	Light [2]string `json:"light"`
	Dark  [2]string `json:"dark"`
}

type ChamferStop struct {
	Color string  `json:"color"`
	At    float32 `json:"at"`
}

type ChamferGrad struct {
	Width float32       `json:"width"`
	Angle float32       `json:"angle"`
	Light []ChamferStop `json:"light"`
	Dark  []ChamferStop `json:"dark"`
}

type ShadowLayer struct {
	Inset  bool    `json:"inset"`
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Blur   float32 `json:"blur"`
	Spread float32 `json:"spread"`
	Light  string  `json:"light"`
	Dark   string  `json:"dark"`
}

type TypographySpec struct {
	SansFamily string             `json:"sansFamily"`
	MonoFamily string             `json:"monoFamily"`
	Sizes      map[string]float32 `json:"sizes"`
}

type BrandGinkgoSpec struct {
	ViewBoxSize         int     `json:"viewBoxSize"`
	RightLobePath       string  `json:"rightLobePath"`
	LeftLobePath        string  `json:"leftLobePath"`
	StemX               float32 `json:"stemX"`
	StemY               float32 `json:"stemY"`
	StemWidth           float32 `json:"stemWidth"`
	StemHeight          float32 `json:"stemHeight"`
	StemRadius          float32 `json:"stemRadius"`
	LightKeycapRightFill string `json:"lightKeycapRightFill"`
	LightKeycapLeftFill  string `json:"lightKeycapLeftFill"`
	LightKeycapStemFill  string `json:"lightKeycapStemFill"`
	DarkKeycapRightFill  string `json:"darkKeycapRightFill"`
	DarkKeycapLeftFill   string `json:"darkKeycapLeftFill"`
	DarkKeycapStemFill   string `json:"darkKeycapStemFill"`
}

type MotionSpec struct {
	SchemaVersion int               `json:"schemaVersion"`
	Shared        SharedMotionSpec  `json:"shared"`
	Desktop       DesktopMotionSpec `json:"desktop"`
	Mobile        MobileMotionSpec  `json:"mobile"`
}

type SharedMotionSpec struct {
	DurationsMs DurationsSpec         `json:"durationsMs"`
	Springs     map[string]SpringSpec `json:"springs"`
	Interaction InteractionSpec       `json:"interaction"`
}

type DurationsSpec struct {
	Feedback    int `json:"feedback"`
	PopIn       int `json:"popIn"`
	PopOut      int `json:"popOut"`
	Dialog      int `json:"dialog"`
	Slide       int `json:"slide"`
	ReducedFade int `json:"reducedFade"`
}

type SpringSpec struct {
	DurationMs int     `json:"durationMs"`
	Bounce     float64 `json:"bounce"`
	Stiffness  float64 `json:"stiffness"`
	Damping    float64 `json:"damping"`
}

type InteractionSpec struct {
	PressScale      float32 `json:"pressScale"`
	DisabledOpacity float32 `json:"disabledOpacity"`
}

type DesktopMotionSpec struct {
	FocusedCarousel FocusedCarouselSpec `json:"focusedCarousel"`
	ToolbarPopover  ToolbarPopoverSpec  `json:"toolbarPopover"`
	SideDrawer      SideDrawerSpec      `json:"sideDrawer"`
}

type FocusedCarouselSpec struct {
	VisibleSlots     int     `json:"visibleSlots"`
	CenterScale      float32 `json:"centerScale"`
	WingScale        float32 `json:"wingScale"`
	RearScale        float32 `json:"rearScale"`
	CenterWidthPx    float32 `json:"centerWidthPx"`
	WingWidthPx      float32 `json:"wingWidthPx"`
	RearWidthPx      float32 `json:"rearWidthPx"`
	WingOverlapPx    float32 `json:"wingOverlapPx"`
	RearOverlapPx    float32 `json:"rearOverlapPx"`
	SpringDurationMs int     `json:"springDurationMs"`
	SpringBounce     float64 `json:"springBounce"`
	Stiffness        float64 `json:"stiffness"`
	Damping          float64 `json:"damping"`
}

type ToolbarPopoverSpec struct {
	EnterMs   int     `json:"enterMs"`
	ExitMs    int     `json:"exitMs"`
	OffsetYPx float32 `json:"offsetYPx"`
}

type SideDrawerSpec struct {
	DiagnosticsWidthPx float32 `json:"diagnosticsWidthPx"`
	UpdateWidthPx      float32 `json:"updateWidthPx"`
	DurationMs         int     `json:"durationMs"`
}

type MobileMotionSpec struct {
	FloatingDock FloatingDockSpec `json:"floatingDock"`
	VirtualMouse VirtualMouseSpec `json:"virtualMouse"`
	SessionHud   SessionHudSpec   `json:"sessionHud"`
}

type FloatingDockSpec struct {
	SnapStiffness float64 `json:"snapStiffness"`
	SnapDamping   float64 `json:"snapDamping"`
	IdleDelayMs   int     `json:"idleDelayMs"`
	IdleAlpha     float32 `json:"idleAlpha"`
	ActiveAlpha   float32 `json:"activeAlpha"`
	EdgeMarginDp  int     `json:"edgeMarginDp"`
}

type VirtualMouseSpec struct {
	ClickRippleMs    int     `json:"clickRippleMs"`
	ClickRippleScale float32 `json:"clickRippleScale"`
	PadDragSnapMs    int     `json:"padDragSnapMs"`
}

type SessionHudSpec struct {
	TopHudSlideMs       int     `json:"topHudSlideMs"`
	SideSheetStiffness  float64 `json:"sideSheetStiffness"`
	SideSheetDamping    float64 `json:"sideSheetDamping"`
	AutoHideHintDelayMs int     `json:"autoHideHintDelayMs"`
}

func LoadAndValidate(repoRoot string) (*Bundle, error) {
	stylePath := filepath.Join(repoRoot, "ui-spec", "styles", "n4-tokens.json")
	motionPath := filepath.Join(repoRoot, "ui-spec", "motion", "motion-tokens.json")

	var styles StyleSpec
	if err := decodeStrictJSON(stylePath, &styles); err != nil {
		return nil, err
	}
	if err := validateStyles(&styles); err != nil {
		return nil, fmt.Errorf("n4-tokens.json: %w", err)
	}

	var motion MotionSpec
	if err := decodeStrictJSON(motionPath, &motion); err != nil {
		return nil, err
	}
	if err := validateMotion(&motion); err != nil {
		return nil, fmt.Errorf("motion-tokens.json: %w", err)
	}

	return &Bundle{Styles: styles, Motion: motion}, nil
}

func decodeStrictJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	if dec.More() {
		return fmt.Errorf("decode %s: unexpected trailing JSON data", path)
	}
	return nil
}

func checkHex(ctx, val string) error {
	if !hexColorRe.MatchString(val) {
		return fmt.Errorf("%s invalid hex color %q", ctx, val)
	}
	return nil
}

func validateStyles(s *StyleSpec) error {
	if s.SchemaVersion != 1 || s.PresetID == "" {
		return fmt.Errorf("invalid schemaVersion=%d or empty presetId", s.SchemaVersion)
	}
	if len(s.Colors) == 0 || len(s.Surfaces) == 0 || len(s.Chamfers) == 0 {
		return fmt.Errorf("colors, surfaces, and chamfers must be non-empty")
	}
	for k, c := range s.Colors {
		if err := checkHex("colors."+k+".light", c.Light); err != nil {
			return err
		}
		if err := checkHex("colors."+k+".dark", c.Dark); err != nil {
			return err
		}
		if c.HighContrastLight != "" {
			if err := checkHex("colors."+k+".highContrastLight", c.HighContrastLight); err != nil {
				return err
			}
		}
		if c.HighContrastDark != "" {
			if err := checkHex("colors."+k+".highContrastDark", c.HighContrastDark); err != nil {
				return err
			}
		}
	}
	for k, sf := range s.Surfaces {
		for i := range 2 {
			if err := checkHex(fmt.Sprintf("surfaces.%s.light[%d]", k, i), sf.Light[i]); err != nil {
				return err
			}
			if err := checkHex(fmt.Sprintf("surfaces.%s.dark[%d]", k, i), sf.Dark[i]); err != nil {
				return err
			}
		}
	}
	for k, ch := range s.Chamfers {
		if ch.Width <= 0 || len(ch.Light) < 2 || len(ch.Light) != len(ch.Dark) {
			return fmt.Errorf("chamfers.%s invalid width or stop count", k)
		}
		for side, stops := range map[string][]ChamferStop{"light": ch.Light, "dark": ch.Dark} {
			prev := float32(-1)
			for i, st := range stops {
				if err := checkHex(fmt.Sprintf("chamfers.%s.%s[%d]", k, side, i), st.Color); err != nil {
					return err
				}
				if st.At < 0 || st.At > 1 || st.At <= prev {
					return fmt.Errorf("chamfers.%s.%s[%d] non-increasing stop %v", k, side, i, st.At)
				}
				prev = st.At
			}
		}
	}
	for k, layers := range s.Shadows {
		if len(layers) == 0 {
			return fmt.Errorf("shadows.%s must have at least one layer", k)
		}
		for i, l := range layers {
			if err := checkHex(fmt.Sprintf("shadows.%s[%d].light", k, i), l.Light); err != nil {
				return err
			}
			if err := checkHex(fmt.Sprintf("shadows.%s[%d].dark", k, i), l.Dark); err != nil {
				return err
			}
		}
	}
	for _, pair := range [][2]string{
		{"brandGinkgo.lightRight", s.BrandGinkgo.LightKeycapRightFill},
		{"brandGinkgo.lightLeft", s.BrandGinkgo.LightKeycapLeftFill},
		{"brandGinkgo.lightStem", s.BrandGinkgo.LightKeycapStemFill},
		{"brandGinkgo.darkRight", s.BrandGinkgo.DarkKeycapRightFill},
		{"brandGinkgo.darkLeft", s.BrandGinkgo.DarkKeycapLeftFill},
		{"brandGinkgo.darkStem", s.BrandGinkgo.DarkKeycapStemFill},
	} {
		if err := checkHex(pair[0], pair[1]); err != nil {
			return err
		}
	}
	if s.BrandGinkgo.RightLobePath == "" || s.BrandGinkgo.LeftLobePath == "" {
		return fmt.Errorf("brandGinkgo vector paths must not be empty")
	}
	return nil
}

func validateMotion(m *MotionSpec) error {
	if m.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schemaVersion=%d", m.SchemaVersion)
	}
	d := m.Shared.DurationsMs
	if d.Feedback <= 0 || d.PopIn <= 0 || d.PopOut <= 0 || d.Dialog <= 0 || d.Slide <= 0 || d.ReducedFade <= 0 {
		return fmt.Errorf("shared durations must all be positive")
	}
	for _, req := range []string{"snappy", "soft"} {
		sp, ok := m.Shared.Springs[req]
		if !ok || sp.DurationMs <= 0 || sp.Stiffness <= 0 || sp.Damping <= 0 {
			return fmt.Errorf("shared.springs.%s missing or non-positive", req)
		}
	}
	if m.Shared.Interaction.PressScale <= 0 || m.Shared.Interaction.PressScale >= 1 {
		return fmt.Errorf("pressScale must be in (0, 1)")
	}
	fc := m.Desktop.FocusedCarousel
	if fc.VisibleSlots != 5 || fc.SpringDurationMs <= 0 || fc.CenterScale <= fc.WingScale || fc.WingScale <= fc.RearScale {
		return fmt.Errorf("desktop.focusedCarousel invalid scale hierarchy or slot count")
	}
	if m.Mobile.FloatingDock.SnapStiffness <= 0 || m.Mobile.FloatingDock.IdleDelayMs <= 0 {
		return fmt.Errorf("mobile.floatingDock invalid parameters")
	}
	return nil
}
