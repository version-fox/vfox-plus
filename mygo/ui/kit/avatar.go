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
	"math"
	"unicode/utf16"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// StableHash is a hash of a text that is the same on every run and in every
// implementation of vfox-plus (FNV-1a over the UTF-16 code units), which picks
// the shape and the colours of an avatar.
//
// It allocates nothing, as an avatar asks for it at every frame that draws it: the code units are those of the runes of the text
// (a rune that is not in the Basic Multilingual Plane is two), which are read in place.
func StableHash(text string) uint32 {
	hash := uint32(0x811C9DC5)
	for _, r := range text {
		if r >= 0x10000 {
			high, low := utf16.EncodeRune(r)
			hash = (hash ^ uint32(high)) * 0x01000193 //nolint:gosec // A surrogate is never negative.
			hash = (hash ^ uint32(low)) * 0x01000193  //nolint:gosec // A surrogate is never negative.
			continue
		}
		hash = (hash ^ uint32(r)) * 0x01000193 //nolint:gosec // A rune of a string is never negative.
	}
	return hash
}

// DecorativeShape is the shape that a name gets.
func DecorativeShape(name string) *shapes.Polygon {
	return shapes.AvatarShapes[int(StableHash(name))%len(shapes.AvatarShapes)]
}

// AvatarColors are the colours of the avatar of name, one of three pairs of roles of the scheme picked
// by a hash of it. They avoid the secondary container, which marks selected list
// items, and the primary container, which some seeds make just as light.
func AvatarColors(name string) (background, foreground Color) {
	cs := &scheme
	switch StableHash(name) % 3 {
	case 1:
		return cs.Secondary, cs.OnSecondary
	case 2:
		return cs.TertiaryContainer, cs.OnTertiaryContainer
	}
	return cs.PrimaryFixedDim, cs.OnPrimaryFixed
}

// AvatarColorsIn are the colours of AvatarColors in the scheme cs, for a painter that draws an avatar itself, as the
// pictures do.
func AvatarColorsIn(cs *Palette, name string) (background, foreground s.Color) {
	b, f := AvatarColors(name)
	return cs.role(b.role), cs.role(f.role)
}

// Initial is what the avatar of name shows (core.Monogram).
func Initial(name string) string { return core.Monogram(name) }

// InitialScale is how large the letters of the avatar of name are, as a share of
// its side: two letters are smaller than one.
func InitialScale(name string) float32 {
	if utf8.RuneCountInString(core.Monogram(name)) > 1 {
		return 0.36
	}
	return 0.42
}

// Severity is how bad what an item is about is, which the badge of an avatar says by the colour role and the icon:
// the error role and a circle for what is wrong, the tertiary role and a triangle for what is to be looked at.
type Severity int

// The severities.
const (
	// SeverityNone has no badge.
	SeverityNone Severity = iota
	// SeverityNotice is what is only worth a word: the icon of information, in the colour of the text.
	SeverityNotice
	// SeverityWarning is what is to be looked at: the warning triangle, in the tertiary role.
	SeverityWarning
	// SeverityError is what is wrong: the error role.
	SeverityError
	// SeverityResolved is what was wrong and is not any more: the check mark, in the primary role. It is no severity of
	// what is wrong, and the item that has it is the quietest of a list; it is last so that the others keep their values.
	SeverityResolved
)

// badge is the icon of a severity and the colour that it is drawn in.
func (sv Severity) badge() (icon string, colour Color) {
	cs := &scheme
	switch sv {
	case SeverityNotice:
		return "info", cs.OnSurfaceVariant
	case SeverityWarning:
		return "warning", cs.Tertiary
	case SeverityError:
		return "error", cs.Error
	case SeverityResolved:
		return "succeeded", cs.Primary
	}
	return "", Color{}
}

// badgeSize is the diameter of the badge of an avatar of the size, in dp, and badgeRing the width of the ring that sets it
// apart from the avatar.
func badgeSize(size float32) float32 { return max(16, size*0.45) }

const badgeRing = 2

// Badge puts the badge of a severity at the end of el, which is size across: the icon of the severity, in the colour role
// of it, in a ring of the colour that the element stands on (ground), which sticks out of el at its corner. The icon is
// what the eye finds first, before the colour of what the badge is on. It draws over el (Element.DrawOver).
func Badge(k Ctx, el ui.Element, sv Severity, size float32, ground Color) {
	if icon, _ := sv.badge(); icon == "" {
		return
	}
	el.DrawOver(func(p *ui.Painter, r ui.Rect) { drawBadge(k, p, r, sv, size, ground) })
}

// drawBadge draws the badge of a severity at the end of r, which is size across, in a ring of ground.
func drawBadge(k Ctx, p *ui.Painter, r ui.Rect, sv Severity, size float32, ground Color) {
	icon, colour := sv.badge()
	if icon == "" {
		return
	}
	d := badgeSize(size)
	// The middle of the badge is a little inside the corner, so that it does not cover the letters.
	at := ui.Rect{X: r.X + r.W - d/2 - 1, Y: r.Y + r.H - d/2 - 1, W: d, H: d}
	ring := ui.Rect{X: at.X - badgeRing, Y: at.Y - badgeRing, W: d + 2*badgeRing, H: d + 2*badgeRing}
	p.Fill(ring, k.Now(ground), ring.W/2)
	if svg := IconSVG(icon, true); svg != nil {
		p.Icon(svg, ui.Rect{X: at.X - 1, Y: at.Y - 1, W: d + 2, H: d + 2}, k.Now(colour))
	}
}

// AvatarSpec describes the avatar of a plugin.
type AvatarSpec struct {
	// Name is the name that decides the shape and the colours.
	Name string
	// Size is the side of the avatar in dp; 40 by default, as it is made.
	Size float32
	// Icon replaces the initial with an icon.
	Icon string
	// Status puts the badge of a severity on the avatar, at its end, in a ring of the colour that the avatar stands on, Ground.
	Status Severity
	Ground Color
}

// AvatarValue is what Avatar takes: an AvatarSpec, which it reads once, or a function giving one, which it follows.
type AvatarValue interface {
	AvatarSpec | func() AvatarSpec
}

// Avatar is the avatar of a plugin: its initial, or its two letters
// (core.Monogram), on a shape picked by a hash of its name, in one of three colour
// pairs. Hovering spins the shape by 30°. The shape breathes while it is awake (Awake): as it comes (AvatarEntrance), while the
// pointer moves over it and for the tail after, and rests as the shape that was drawn, asking for no frame.
func Avatar[A AvatarValue](k Ctx, spec A) ui.Element {
	a := follow[AvatarSpec](spec)
	env := k.Env
	c := ui.Current()
	size := peek(a).Size
	if size == 0 {
		size = 40
	}
	hovered := ui.NewSignal(false)
	wake := k.NewAwake(AwakeSpec{Entrance: AvatarEntrance})
	// Its breath is ahead of the clock by what its name makes it, so that avatars side by side are not in step.
	offset := BreathPhase(StableHash(peek(a).Name))
	var shape ui.Path
	box := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	// The pointer touches the clock as it comes and as it moves over the avatar, and paints it again where it rested. One that only
	// is there, where the window opened under it, comes while the avatar comes in, and the clock takes it for part of the entrance.
	poke := func() {
		rested := !wake.Awake(c.Now())
		wake.Poke(TouchPointer, c.Now())
		if rested {
			box.Repaint()
		}
	}
	box.OnHover(func(in bool) {
		hovered.Set(in)
		if in {
			poke()
		}
	}).OnPointerMove(func(float32, float32) { poke() })
	// A window that is hidden or has lost the focus stops it at once, and it goes on from where it was when the window is back.
	active, hidden := c.WindowActive(), c.WindowHidden()
	ui.Effect(func() {
		wake.Pause(!active.Get() || hidden.Get(), c.Now())
		box.Repaint()
	})
	rotation := k.Animate(func() float32 { return Flag(hovered.Get()) * math.Pi / 6 }, FastSpatial)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		spec := ui.Untrack(a)
		background, _ := AvatarColors(spec.Name)
		col := k.Now(background)
		if col.A == 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		pulse := wake.Tick(p, env.theme.Peek().Still(p.ReduceMotion()))
		p.FillPath(BreathPath(&shape, DecorativeShape(spec.Name).Cubics, r, float64(rotation.Peek()), float64(pulse.Energy), pulse.Phase+offset), col)
	})
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		spec := ui.Untrack(a)
		drawBadge(k, p, r, spec.Status, size, spec.Ground)
	})
	ui.Effect(func() {
		a()
		rotation.Get()
		box.Repaint()
	})
	foreground := func() Color {
		_, f := AvatarColors(a().Name)
		return f
	}
	return box.Children(func() {
		ui.DynamicOn(func() bool { return a().Icon != "" }, func(icon bool) {
			if icon {
				Icon(k, func() string { return a().Icon }, size/2, foreground, 0)
				return
			}
			ui.DynamicOn(func() string { return a().Name }, func(name string) {
				style := Emph(TitleMedium).WithSize(ScaleSize(size * InitialScale(name))).WithWeight(700)
				Line(k, Initial(name), style, foreground, InitialText())
			})
		})
	})
}
