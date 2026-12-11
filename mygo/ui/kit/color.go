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
)

// The colours that the pages give the components are the roles of the colour scheme (Scheme), not colours: a page names
// OnSurfaceVariant, and the component draws it in the colour that the theme of its window has for it, now and after the
// theme changes, as mygo's own palette tokens (s.Palette) follow the theme. Material 3 has more roles than mygo's palette
// has tokens, so the roles are the toolkit's, and the components resolve them in bindings that read the theme of the window
// (Env.Theme): a page reads no theme, and nothing it made is made again when the person picks another colour.

// colorRole is a role of the colour scheme, or one of the layers of the theme.
type colorRole uint8

// The roles. roleNone is a colour that is not set, roleFixed a colour of its own.
const (
	roleNone colorRole = iota
	roleFixed
	roleBackground
	roleOnBackground
	roleSurface
	roleSurfaceDim
	roleSurfaceBright
	roleSurfaceContainerLowest
	roleSurfaceContainerLow
	roleSurfaceContainer
	roleSurfaceContainerHigh
	roleSurfaceContainerHighest
	roleOnSurface
	roleOnSurfaceVariant
	roleOutline
	roleOutlineVariant
	roleInverseSurface
	roleInverseOnSurface
	roleInversePrimary
	roleSurfaceVariant
	roleShadow
	roleScrim
	rolePrimary
	roleOnPrimary
	rolePrimaryContainer
	roleOnPrimaryContainer
	rolePrimaryFixed
	rolePrimaryFixedDim
	roleOnPrimaryFixed
	roleOnPrimaryFixedVariant
	roleSecondary
	roleOnSecondary
	roleSecondaryContainer
	roleOnSecondaryContainer
	roleTertiary
	roleOnTertiary
	roleTertiaryContainer
	roleOnTertiaryContainer
	roleError
	roleOnError
	roleErrorContainer
	roleOnErrorContainer
	roleWindow
	rolePane
	roleItem
)

// Color is a colour of the interface: a role of the colour scheme, which is drawn in the colour that the theme of the window
// has for it, or a colour of its own (Fixed), either at an opacity. The zero Color is no colour, which a spec leaves unset.
type Color struct {
	role  colorRole
	fixed s.Color
	// fade is how much less opaque than its colour the Color is: 0 is as opaque, 1 is transparent.
	fade float32
}

// Fixed is a colour of its own, which no theme changes: the sample of an accent colour, the colours of an avatar.
func Fixed(c s.Color) Color {
	if !c.IsSet() {
		return Color{}
	}
	return Color{role: roleFixed, fixed: c}
}

// IsSet reports whether the colour is set: the zero Color is not.
func (c Color) IsSet() bool { return c.role != roleNone }

// Alpha is the colour with its opacity multiplied by a, as s.Color.Alpha has it.
func (c Color) Alpha(a float32) Color {
	if c.role == roleNone {
		return c
	}
	c.fade = 1 - (1-c.fade)*a
	return c
}

// In is the colour in the theme: the colour that its scheme has for the role, at the opacity of c.
func (c Color) In(t *Theme) s.Color {
	var col s.Color
	switch c.role {
	case roleNone:
		return s.Color{}
	case roleFixed:
		col = c.fixed
	case roleWindow:
		col = t.Layers.Window
	case rolePane:
		col = t.Layers.Pane
	case roleItem:
		col = t.Layers.Item
	default:
		col = t.Colors.role(c.role)
	}
	if c.fade != 0 {
		col = col.Alpha(1 - c.fade)
	}
	return col
}

// role is the colour of a role of the scheme.
func (p *Palette) role(r colorRole) s.Color {
	switch r {
	case roleBackground:
		return p.Background
	case roleOnBackground:
		return p.OnBackground
	case roleSurface:
		return p.Surface
	case roleSurfaceDim:
		return p.SurfaceDim
	case roleSurfaceBright:
		return p.SurfaceBright
	case roleSurfaceContainerLowest:
		return p.SurfaceContainerLowest
	case roleSurfaceContainerLow:
		return p.SurfaceContainerLow
	case roleSurfaceContainer:
		return p.SurfaceContainer
	case roleSurfaceContainerHigh:
		return p.SurfaceContainerHigh
	case roleSurfaceContainerHighest:
		return p.SurfaceContainerHighest
	case roleOnSurface:
		return p.OnSurface
	case roleOnSurfaceVariant:
		return p.OnSurfaceVariant
	case roleOutline:
		return p.Outline
	case roleOutlineVariant:
		return p.OutlineVariant
	case roleInverseSurface:
		return p.InverseSurface
	case roleInverseOnSurface:
		return p.InverseOnSurface
	case roleInversePrimary:
		return p.InversePrimary
	case roleSurfaceVariant:
		return p.SurfaceVariant
	case roleShadow:
		return p.Shadow
	case roleScrim:
		return p.Scrim
	case rolePrimary:
		return p.Primary
	case roleOnPrimary:
		return p.OnPrimary
	case rolePrimaryContainer:
		return p.PrimaryContainer
	case roleOnPrimaryContainer:
		return p.OnPrimaryContainer
	case rolePrimaryFixed:
		return p.PrimaryFixed
	case rolePrimaryFixedDim:
		return p.PrimaryFixedDim
	case roleOnPrimaryFixed:
		return p.OnPrimaryFixed
	case roleOnPrimaryFixedVariant:
		return p.OnPrimaryFixedVariant
	case roleSecondary:
		return p.Secondary
	case roleOnSecondary:
		return p.OnSecondary
	case roleSecondaryContainer:
		return p.SecondaryContainer
	case roleOnSecondaryContainer:
		return p.OnSecondaryContainer
	case roleTertiary:
		return p.Tertiary
	case roleOnTertiary:
		return p.OnTertiary
	case roleTertiaryContainer:
		return p.TertiaryContainer
	case roleOnTertiaryContainer:
		return p.OnTertiaryContainer
	case roleError:
		return p.Error
	case roleOnError:
		return p.OnError
	case roleErrorContainer:
		return p.ErrorContainer
	case roleOnErrorContainer:
		return p.OnErrorContainer
	}
	return s.Color{}
}

// Scheme is the colour scheme as roles (Color), which the components draw in the colours of the theme of their window: what
// Ctx.Colors gives. It has the roles of Palette, and Window, Pane and Item, the layers of the theme (Layers).
type Scheme struct {
	Background, OnBackground                                             Color
	Surface, SurfaceDim, SurfaceBright                                   Color
	SurfaceContainerLowest, SurfaceContainerLow, SurfaceContainer        Color
	SurfaceContainerHigh, SurfaceContainerHighest                        Color
	OnSurface, OnSurfaceVariant, Outline, OutlineVariant                 Color
	InverseSurface, InverseOnSurface, InversePrimary                     Color
	SurfaceVariant, Shadow, Scrim                                        Color
	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer             Color
	PrimaryFixed, PrimaryFixedDim, OnPrimaryFixed, OnPrimaryFixedVariant Color
	Secondary, OnSecondary, SecondaryContainer, OnSecondaryContainer     Color
	Tertiary, OnTertiary, TertiaryContainer, OnTertiaryContainer         Color
	Error, OnError, ErrorContainer, OnErrorContainer                     Color
	// Window, Pane and Item are the layers of the theme: the window, the panes of the pages on it, and the items of the lists
	// in them (Theme.Layers).
	Window, Pane, Item Color
}

func roleColor(r colorRole) Color { return Color{role: r} }

// scheme is the colour scheme as roles; nothing writes it.
var scheme = Scheme{
	Background: roleColor(roleBackground), OnBackground: roleColor(roleOnBackground),
	Surface: roleColor(roleSurface), SurfaceDim: roleColor(roleSurfaceDim), SurfaceBright: roleColor(roleSurfaceBright),
	SurfaceContainerLowest: roleColor(roleSurfaceContainerLowest), SurfaceContainerLow: roleColor(roleSurfaceContainerLow),
	SurfaceContainer: roleColor(roleSurfaceContainer), SurfaceContainerHigh: roleColor(roleSurfaceContainerHigh),
	SurfaceContainerHighest: roleColor(roleSurfaceContainerHighest),
	OnSurface:               roleColor(roleOnSurface), OnSurfaceVariant: roleColor(roleOnSurfaceVariant),
	Outline: roleColor(roleOutline), OutlineVariant: roleColor(roleOutlineVariant),
	InverseSurface: roleColor(roleInverseSurface), InverseOnSurface: roleColor(roleInverseOnSurface),
	InversePrimary: roleColor(roleInversePrimary), SurfaceVariant: roleColor(roleSurfaceVariant),
	Shadow: roleColor(roleShadow), Scrim: roleColor(roleScrim),
	Primary: roleColor(rolePrimary), OnPrimary: roleColor(roleOnPrimary),
	PrimaryContainer: roleColor(rolePrimaryContainer), OnPrimaryContainer: roleColor(roleOnPrimaryContainer),
	PrimaryFixed: roleColor(rolePrimaryFixed), PrimaryFixedDim: roleColor(rolePrimaryFixedDim),
	OnPrimaryFixed: roleColor(roleOnPrimaryFixed), OnPrimaryFixedVariant: roleColor(roleOnPrimaryFixedVariant),
	Secondary: roleColor(roleSecondary), OnSecondary: roleColor(roleOnSecondary),
	SecondaryContainer: roleColor(roleSecondaryContainer), OnSecondaryContainer: roleColor(roleOnSecondaryContainer),
	Tertiary: roleColor(roleTertiary), OnTertiary: roleColor(roleOnTertiary),
	TertiaryContainer: roleColor(roleTertiaryContainer), OnTertiaryContainer: roleColor(roleOnTertiaryContainer),
	Error: roleColor(roleError), OnError: roleColor(roleOnError),
	ErrorContainer: roleColor(roleErrorContainer), OnErrorContainer: roleColor(roleOnErrorContainer),
	Window: roleColor(roleWindow), Pane: roleColor(rolePane), Item: roleColor(roleItem),
}

// Ink is what a component takes as a colour that it follows: a Color, or a function giving one, which it calls in a
// binding, so that the colour follows what the function reads, as a property of mygo follows a function.
type Ink interface {
	Color | func() Color
}

// inkOf is the colour that ink gives, as a function that a binding calls.
func inkOf[C Ink](ink C) func() Color {
	switch v := any(ink).(type) {
	case Color:
		return func() Color { return v }
	case func() Color:
		return v
	}
	return func() Color { return Color{} }
}
