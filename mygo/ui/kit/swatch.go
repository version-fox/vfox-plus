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
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

var (
	swatchMorphOnce sync.Once
	swatchMorph     *shapes.Morph

	seedColors sync.Map // seedKey -> [2]s.Color
)

type seedKey struct {
	seed uint32
	dark bool
}

// primaryOf is the primary colour of the scheme of a seed colour, and the colour
// of what is on it. Generating a scheme is costly, and the same seeds come again, so they are kept.
func primaryOf(seed uint32, dark bool) (primary, onPrimary s.Color) {
	if cached, ok := seedColors.Load(seedKey{seed, dark}); ok {
		colours := cached.([2]s.Color)
		return colours[0], colours[1]
	}
	palette := PaletteFor(seed, dark)
	seedColors.Store(seedKey{seed, dark}, [2]s.Color{palette.Primary, palette.OnPrimary})
	return palette.Primary, palette.OnPrimary
}

// SwatchSpec describes a colour swatch.
type SwatchSpec struct {
	// ID names the swatch for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Seed is the accent colour as ARGB.
	Seed uint32
	// Label names the swatch.
	Label string
	// Selected says that the swatch shows the colour in use.
	Selected bool
	// OnClick runs when the user chooses the swatch.
	OnClick func()
}

// SwatchValue is what ColorSwatch takes: a SwatchSpec, which it reads once, or a function giving one, which it follows.
type SwatchValue interface {
	SwatchSpec | func() SwatchSpec
}

// ColorSwatch is a round sample of an accent colour; the one that is selected
// morphs into a flower while it turns, with a check mark in it.
func ColorSwatch[W SwatchValue](k Ctx, spec W) ui.Element {
	w := follow[SwatchSpec](spec)
	env := k.Env
	swatchMorphOnce.Do(func() { swatchMorph = shapes.NewMorph(shapes.ShapeCircle, shapes.ShapeFlower) })
	colours := func() (primary, onPrimary s.Color) { return primaryOf(w().Seed, env.theme.Get().Dark) }
	el, in, en := press(k, pressSpec{
		id: peek(w).ID, role: RoleButton,
		name:     func() string { return w().Label },
		tooltip:  func() string { return w().Label },
		selected: func() bool { return w().Selected },
		choice:   ui.RoleRadio,
		onClick:  func() func() { return peek(w).OnClick },
	})
	t := k.Animate(func() float32 { return Flag(w().Selected) }, FastSpatial)
	layer := k.Animate(in.layer, FastEffects)
	// The ring of the keyboard focus is 2 dp out of the swatch, 22 dp round, as the corners of the swatch are 20.
	el.Style(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20))
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		primary, _ := peek2(colours)
		tv := t.Peek()
		if l := layer.Peek(); l > 0 {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			p.Fill(ui.Rect{X: cx - 24, Y: cy - 24, W: 48, H: 48}, primary.Alpha(l), 24)
		}
		fillShape(p, swatchMorph.AsCubics(float64(clamp01(tv))), r, float64(tv)*0.6, primary)
	}, nil)
	ui.Effect(func() {
		colours()
		t.Get()
		layer.Get()
		el.Repaint()
	})
	return el.Children(func() {
		ui.Show(func() bool { return t.Get() > 0.01 }, func() {
			Icon(k, "check", 20, func() Color {
				_, onPrimary := colours()
				return Fixed(onPrimary.Alpha(clamp01(t.Get())))
			}, 0)
		})
	})
}
