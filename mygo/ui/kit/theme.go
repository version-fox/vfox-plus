// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/mcu"
)

// Palette is the colour scheme as colours that mygo draws with.
type Palette struct {
	Background, OnBackground                                             s.Color
	Surface, SurfaceDim, SurfaceBright                                   s.Color
	SurfaceContainerLowest, SurfaceContainerLow, SurfaceContainer        s.Color
	SurfaceContainerHigh, SurfaceContainerHighest                        s.Color
	OnSurface, OnSurfaceVariant, Outline, OutlineVariant                 s.Color
	InverseSurface, InverseOnSurface, InversePrimary                     s.Color
	SurfaceVariant, Shadow, Scrim                                        s.Color
	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer             s.Color
	PrimaryFixed, PrimaryFixedDim, OnPrimaryFixed, OnPrimaryFixedVariant s.Color
	Secondary, OnSecondary, SecondaryContainer, OnSecondaryContainer     s.Color
	Tertiary, OnTertiary, TertiaryContainer, OnTertiaryContainer         s.Color
	Error, OnError, ErrorContainer, OnErrorContainer                     s.Color
}

// ARGB converts a colour of the colour utilities.
func ARGB(v uint32) s.Color {
	return s.RGBA(uint8(v>>16&0xFF), uint8(v>>8&0xFF), uint8(v&0xFF), float32(v>>24&0xFF)/255)
}

// PaletteFor generates the palette of the tonal spot scheme of seed.
func PaletteFor(seed uint32, dark bool) Palette {
	c := mcu.Generate(seed, dark)
	return Palette{
		Background: ARGB(c.Background), OnBackground: ARGB(c.OnBackground),
		Surface: ARGB(c.Surface), SurfaceDim: ARGB(c.SurfaceDim), SurfaceBright: ARGB(c.SurfaceBright),
		SurfaceContainerLowest:  ARGB(c.SurfaceContainerLowest),
		SurfaceContainerLow:     ARGB(c.SurfaceContainerLow),
		SurfaceContainer:        ARGB(c.SurfaceContainer),
		SurfaceContainerHigh:    ARGB(c.SurfaceContainerHigh),
		SurfaceContainerHighest: ARGB(c.SurfaceContainerHighest),
		OnSurface:               ARGB(c.OnSurface), OnSurfaceVariant: ARGB(c.OnSurfaceVariant),
		Outline: ARGB(c.Outline), OutlineVariant: ARGB(c.OutlineVariant),
		InverseSurface: ARGB(c.InverseSurface), InverseOnSurface: ARGB(c.InverseOnSurface),
		InversePrimary: ARGB(c.InversePrimary),
		SurfaceVariant: ARGB(c.SurfaceVariant), Shadow: ARGB(c.Shadow), Scrim: ARGB(c.Scrim),
		Primary: ARGB(c.Primary), OnPrimary: ARGB(c.OnPrimary),
		PrimaryContainer: ARGB(c.PrimaryContainer), OnPrimaryContainer: ARGB(c.OnPrimaryContainer),
		PrimaryFixed: ARGB(c.PrimaryFixed), PrimaryFixedDim: ARGB(c.PrimaryFixedDim),
		OnPrimaryFixed: ARGB(c.OnPrimaryFixed), OnPrimaryFixedVariant: ARGB(c.OnPrimaryFixedVariant),
		Secondary: ARGB(c.Secondary), OnSecondary: ARGB(c.OnSecondary),
		SecondaryContainer: ARGB(c.SecondaryContainer), OnSecondaryContainer: ARGB(c.OnSecondaryContainer),
		Tertiary: ARGB(c.Tertiary), OnTertiary: ARGB(c.OnTertiary),
		TertiaryContainer: ARGB(c.TertiaryContainer), OnTertiaryContainer: ARGB(c.OnTertiaryContainer),
		Error: ARGB(c.Error), OnError: ARGB(c.OnError),
		ErrorContainer: ARGB(c.ErrorContainer), OnErrorContainer: ARGB(c.OnErrorContainer),
	}
}

// Layers are the surfaces that a page is made of, from the window down to what stands on it: the window, the panes of the
// pages on it, and the items of the lists in them. They are steps of the surface containers of the scheme. The default has
// small ones, about 1.05 in the contrast ratio of WCAG from each to the next, which the phone app keeps; a desktop that wants
// its panes to stand out of the window and its items out of the panes takes larger ones (Theme.StandApart).
type Layers struct {
	Window, Pane, Item s.Color
}

// Theme is the look of the interface: colours, type, motion. A theme is a value that nothing changes once a window shows it:
// the application makes another, and gives it to the window (Env.SetTheme).
type Theme struct {
	// Colors is the colour scheme.
	Colors Palette
	// Layers are the window, the panes and the items of the lists.
	Layers Layers
	// Dark says that the scheme is the dark one.
	Dark bool
	// Motion holds the springs.
	Motion MotionScheme
	// ReducedMotion says that nothing moves: the springs of the components and the motion of their transitions take what
	// they move to its target at once, and indeterminate indicators stop.
	ReducedMotion bool
	// Setting is how much the window of the environment moves besides what the
	// desktop asks, which Env.Window tells mygo (ui.Context.SetMotion): as the
	// desktop asks, fully (MoveFully), or less, where nothing moves
	// (ReducedMotion).
	Setting ui.MotionSetting
	// Transitions says that a view gives way to another one, that a section opens
	// and that a check mark grows with a transition. The toolkit draws the children
	// of a transition in a layer of its own and composites it as a full-window image
	// in every frame (docs/en/dev/memory.md). So the desktop has none, and NewTheme
	// sets this to false; the springs of what moves are not transitions and stay.
	Transitions bool
	// TextScale is how many times larger than usual the desktop wants text.
	TextScale float32
}

// NewTheme creates the theme for a seed colour, with the expressive springs.
func NewTheme(seed uint32, dark, reducedMotion bool, textScale float32) *Theme {
	if textScale <= 0 {
		textScale = 1
	}
	colors := PaletteFor(seed, dark)
	theme := &Theme{
		Colors: colors, Dark: dark, Motion: Expressive,
		Layers:        Layers{Window: colors.Surface, Pane: colors.SurfaceContainerLow, Item: colors.SurfaceContainer},
		ReducedMotion: reducedMotion, TextScale: textScale,
		// No transitions: their layers cost memory (see Theme.Transitions).
		Transitions: false,
	}
	if reducedMotion {
		theme.Setting = ui.MotionReduced
	}
	return theme
}

// StandApart gives the panes more contrast against the window, and the items of the lists against the panes. In the light theme
// the window is a surface container high, the panes the lowest and the items the one between, steps of 1.23 and 1.16 in the
// contrast ratio; in the dark theme the window is the lowest, the panes the one above it and the items the high one, steps
// of 1.18 and 1.14. The default has about 1.05.
func (t *Theme) StandApart() {
	cs := t.Colors
	if t.Dark {
		t.Layers = Layers{Window: cs.SurfaceContainerLowest, Pane: cs.SurfaceContainer, Item: cs.SurfaceContainerHigh}
		return
	}
	t.Layers = Layers{Window: cs.SurfaceContainerHigh, Pane: cs.SurfaceContainerLowest, Item: cs.SurfaceContainer}
}

// MoveFully makes the interface move fully even while the desktop asks for less
// motion, as the setting of the person says.
func (t *Theme) MoveFully() { t.Setting = ui.MotionFull }

// Still reports that nothing moves, given whether the window moves less, which is
// what the desktop asks unless the theme says otherwise (Setting).
func (t *Theme) Still(less bool) bool { return t.ReducedMotion || less }

// UI is the theme of mygo's own widgets, the text fields, scroll bars and
// tooltips, in the colours of the scheme, and the theme that mygo's palette
// tokens (s.Palette) resolve in. The interface is built from the components of
// this package, which colour themselves; this only keeps what mygo draws on its
// own in step with them. Each call makes a new theme, which the window takes
// as a change of its theme: it paints everything again, the drawings of the
// components with the colours of the new scheme.
func (t *Theme) UI() *ui.Theme {
	cs := t.Colors
	return &ui.Theme{
		Dark:       t.Dark,
		Background: t.Layers.Window, Surface: cs.SurfaceContainer,
		SurfaceHover: cs.SurfaceContainerHigh, SurfacePressed: cs.SurfaceContainerHighest,
		Border: cs.OutlineVariant,
		Text:   cs.OnSurface, TextMuted: cs.OnSurfaceVariant,
		Accent: cs.Primary, AccentHover: cs.Primary, AccentPressed: cs.Primary, AccentText: cs.OnPrimary,
		Danger: cs.Error, Warning: cs.Tertiary, Success: cs.Primary,
		Selection: cs.Primary.Alpha(0.3), Focus: cs.Secondary, FocusRingWidth: focusRingWidth, FocusRingOffset: focusRingOffset,
		Inverse: cs.InverseSurface, InverseText: cs.InverseOnSurface,
		Scrollbar: cs.OnSurfaceVariant.Alpha(0.38), ScrollbarWidth: 8,
		Radius: 12, Spacing: 4,
		FontSize: 14 * t.TextScale, Font: UIFamilies,
	}
}

// TextRole is one of the roles of the Material 3 type scale.
type TextRole int

// The roles of the type scale.
const (
	DisplayLarge TextRole = iota
	DisplayMedium
	DisplaySmall
	HeadlineLarge
	HeadlineMedium
	HeadlineSmall
	TitleLarge
	TitleMedium
	TitleSmall
	BodyLarge
	BodyMedium
	BodySmall
	LabelLarge
	LabelMedium
	LabelSmall
)

// TextStyle is a size, a line height and a weight.
type TextStyle struct {
	// Size is the font size in dp.
	Size float32
	// Line is the line height in dp.
	Line float32
	// Weight is the weight, from 100 to 900.
	Weight int
}

// The Material 3 type scale, with the baseline weights of Flutter's
// Typography.material2021.
var scale = [...]TextStyle{
	DisplayLarge:   {57, 64, 400},
	DisplayMedium:  {45, 52, 400},
	DisplaySmall:   {36, 44, 400},
	HeadlineLarge:  {32, 40, 400},
	HeadlineMedium: {28, 36, 400},
	HeadlineSmall:  {24, 32, 400},
	TitleLarge:     {22, 28, 400},
	TitleMedium:    {16, 24, 500},
	TitleSmall:     {14, 20, 500},
	BodyLarge:      {16, 24, 400},
	BodyMedium:     {14, 20, 400},
	BodySmall:      {12, 16, 400},
	LabelLarge:     {14, 20, 500},
	LabelMedium:    {12, 16, 500},
	LabelSmall:     {11, 16, 500},
}

// The weights of the emphasized variants of the roles of the type scale.
var emphasizedWeight = [...]int{
	DisplayLarge: 500, DisplayMedium: 500, DisplaySmall: 500,
	HeadlineLarge: 500, HeadlineMedium: 500, HeadlineSmall: 500,
	TitleLarge: 500, TitleMedium: 700, TitleSmall: 700,
	BodyLarge: 500, BodyMedium: 500, BodySmall: 500,
	LabelLarge: 700, LabelMedium: 700, LabelSmall: 700,
}

// ScaleSize is the largest size of the type scale that is not above size, or the smallest of them for a size below all
// of them: a text whose size follows the size of what it is in, like the initial in an avatar, keeps to the steps of the
// scale.
func ScaleSize(size float32) float32 {
	best, smallest := float32(0), scale[0].Size
	for _, style := range scale {
		if style.Size <= size && style.Size > best {
			best = style.Size
		}
		smallest = min(smallest, style.Size)
	}
	if best == 0 {
		return smallest
	}
	return best
}

// Type is the style of a role of the type scale.
func Type(role TextRole) TextStyle { return scale[role] }

// Emph is the emphasized style of a role of the type scale, which Material 3
// Expressive uses for the text that matters most on a screen.
func Emph(role TextRole) TextStyle {
	style := scale[role]
	style.Weight = emphasizedWeight[role]
	return style
}

// WithWeight is the style with another weight.
func (t TextStyle) WithWeight(weight int) TextStyle {
	t.Weight = weight
	return t
}

// WithSize is the style with another size, which keeps the proportion of the
// line height.
func (t TextStyle) WithSize(size float32) TextStyle {
	t.Line = t.Line * size / t.Size
	t.Size = size
	return t
}

// Lerp interpolates between a and b.
func Lerp(a, b, t float32) float32 { return a + (b-a)*t }

func clamp01(v float32) float32 {
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}
