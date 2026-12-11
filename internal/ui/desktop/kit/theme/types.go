// Package theme holds the shared desktop kit components. Every component takes
// a styles.ThemeStyle and paints through semantic roles, so pages written once
// render with 12T/minimal flat material or N4 ceramic material without a preset
// branch inside the component.
package theme

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// ButtonVariant selects the semantic button surface.
type ButtonVariant uint8

const (
	ButtonPrimary ButtonVariant = iota
	ButtonSecondary
	ButtonDanger
	ButtonDangerSolid
	ButtonGhost
	// ButtonTool is the compact toolbar/session-panel button. Active and
	// Danger select the accent or destructive treatment respectively.
	ButtonTool
	// ButtonChip is the compact pill filter chip; Active selects the accent fill.
	ButtonChip
)

// ButtonOpts customizes height, icon, disabled, and full-width behavior.
type ButtonOpts struct {
	Key               string
	Tooltip           string
	Icon              icons.Name
	IconSVG           *ui.SVG
	TrailingIcon      icons.Name
	Height            float32
	Width             float32
	PadX              float32
	Radius            float32
	FontSize          float32
	FontWeight        int
	IconSize          float32
	Foreground        ui.Color
	HoverForeground   ui.Color
	PressedBackground ui.Color
	BorderColor       ui.Color
	BorderWidth       float32
	Active            bool
	Danger            bool
	IconOnly          bool
	NoPadding         bool
	Disabled          bool
	FullWidth         bool
	ReduceMotion      bool
	NoHoverPose       bool
	NoHoverSurface    bool
	NoPressedSurface  bool
	NoPressPose       bool
	NoDisabledOpacity bool
}

// SegmentItem describes a single option inside a Segmented control.
type SegmentItem struct {
	Label     string
	A11yLabel string
	Icon      icons.Name
	Badge     string
	Disabled  bool
	Tooltip   string
}

// SegmentedOpts controls track layout and selection behavior.
type SegmentedOpts struct {
	FullWidth         bool
	Pill              bool
	MinWidthZero      bool
	ReduceMotion      bool
	AutoHeight        bool
	Height            float32
	PadV              float32
	PadH              float32
	Gap               float32
	ItemHeight        float32
	ItemPadX          float32
	ItemRadius        float32
	TrackRadius       float32
	FontSize          float32
	FontWeight        int
	InactiveColor     ui.Color
	HoverBackground   ui.Color
	PressedBackground ui.Color
	NoTrackBorder     bool
	TrackBackground   ui.Color
	TrackBorderColor  ui.Color
	ThumbBorderColor  ui.Color
	OnSelect          func(int)
}

// TextFieldOpts configures a recessed text input.
type TextFieldOpts struct {
	Label       string
	Placeholder string
	Icon        icons.Name
	Height      float32
	Password    bool
	ShowSecret  *bool
	MaxLength   int
	Disabled    bool
	HasError    bool
	AutoFocus   bool
	OnChange    func(string)
	OnSubmit    func()
}

// CardVariant selects the surface depth used by a card.
type CardVariant uint8

const (
	CardBase CardVariant = iota
	CardHero
	CardInset
	// CardDanger is the destructive/error surface (soft danger fill + border).
	CardDanger
)

// CardOpts controls card padding, gaps, radius and direction.
type CardOpts struct {
	PadV       float32
	PadH       float32
	Gap        float32
	Radius     float32
	Row        bool
	AlignStart bool
}

// ToggleRowOpts configures a switch row with title and optional description.
type ToggleRowOpts struct {
	Title        string
	Subtitle     string
	On           bool
	Disabled     bool
	ReduceMotion bool
	OnToggle     func(bool)
}

// ListRowOpts controls list-row padding, radius and interaction state.
type ListRowOpts struct {
	Key          string
	PadV         float32
	PadH         float32
	Gap          float32
	Radius       float32
	Disabled     bool
	ReduceMotion bool
}

// BottomBarOpts controls the floating utility bar geometry.
type BottomBarOpts struct {
	MaxWidth float32
	Height   float32
	PadH     float32
	Gap      float32
	Radius   float32
}

// ModalOpts configures backdrop dismissal and the dialog label.
type ModalOpts struct {
	Label             string
	DismissOnBackdrop bool
	OnDismiss         func()
}

// ToastOpts configures the semantic tone of a toast pill.
type ToastOpts struct {
	Tone styles.Tone
}

// MenuRowOpts configures one navigation row with an optional sliding thumb.
type MenuRowOpts struct {
	Key          string
	ThumbKey     string
	GroupKey     string
	Icon         icons.Name
	Label        string
	Badge        string
	BadgeTone    styles.Tone
	Active       bool
	Disabled     bool
	ReduceMotion bool
	ShowThumb    bool
	OnClick      func()
}
