// Package theme holds the shared desktop kit components. Every component takes
// a styles.ThemeStyle and paints through semantic roles, so pages written once
// render with 12T/minimal flat material or N4 ceramic material without a preset
// branch inside the component.
package theme

import (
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
)

// ButtonOpts customizes height, icon, disabled, and full-width behavior.
type ButtonOpts struct {
	Key          string
	Tooltip      string
	Icon         icons.Name
	TrailingIcon icons.Name
	Height       float32
	Radius       float32
	Disabled     bool
	FullWidth    bool
	ReduceMotion bool
}

// SegmentItem describes a single option inside a Segmented control.
type SegmentItem struct {
	Label    string
	Icon     icons.Name
	Badge    string
	Disabled bool
	Tooltip  string
}

// SegmentedOpts controls track layout and selection behavior.
type SegmentedOpts struct {
	FullWidth    bool
	Pill         bool
	ReduceMotion bool
	OnSelect     func(int)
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
)

// CardOpts controls card padding, gaps, radius and direction.
type CardOpts struct {
	PadV   float32
	PadH   float32
	Gap    float32
	Radius float32
	Row    bool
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
