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

package picture

// The boats of the locks: barges that carry crates, which are no version in particular. A boat bobs and tilts as the picture is
// awake, leans to the pointer and dips where a press lands near it, all on springs that go past where they rest and come back
// (lockState); a boat that goes leaves a wake and a wave at its bow, and every boat is mirrored in the water. A boat that lies at
// a mooring is held by a rope to a bollard on the quay; a boat that is stuck leans.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// vessels draws the boats that the story says, each with what it does to the water: its shadow, its reflection, and its wake.
func (l *lockScene) vessels() {
	for i := range l.boats {
		l.vessel(&l.poses[i])
	}
}

// vessel draws the boat of pose b: its hull in three pieces that lean as it does, its crates, the cabin on its stern and the light
// at its bow, with the water over its foot.
func (l *lockScene) vessel(b *lockPose) {
	p, g, c, cs := l.p, &l.g, &l.c, l.cs
	a := b.alpha
	width := g.boat
	if b.b == 1 {
		width *= 0.9
	}
	u := width / 52
	hull := l.boatColour(b.b)
	lit, dark := mix(hull, c.light, 0.35), shade(hull, 0.3)
	x, w := b.x, b.surface
	y := w - 8*u
	yA, yM, yF := y+b.tilt*0.5*u, y, y-b.tilt*0.5*u
	// What it does to the water: its shadow, its reflection and its wake.
	p.Fill(ui.Rect{X: x - 26*u, Y: w - 1, W: 52 * u, H: 5 * u}, black.Alpha(0.17*a), 2.5*u)
	if lockDrawn(lockMirror) && w+17*u < g.floor-4 {
		wob := l.sway(2.2, 0.6, 0.4)
		p.Fill(ui.Rect{X: x - 21*u + wob, Y: w + 4*u, W: 42 * u, H: 5 * u}, hull.Alpha(0.22*a), 2.5*u)
		p.Fill(ui.Rect{X: x - 15*u - wob*0.7, Y: w + 10*u, W: 30 * u, H: 3.5 * u}, hull.Alpha(0.14*a), 1.75*u)
		p.Fill(ui.Rect{X: x - 8*u + wob*0.5, Y: w + 15*u, W: 16 * u, H: 2.5 * u}, hull.Alpha(0.08*a), 1.25*u)
	}
	if lockDrawn(lockFoam) && b.wake > 0.02 {
		trail := 5 + int(3*b.wake)
		for n := range trail {
			fn := float32(n)
			width := (12 - 1.2*fn) * u
			alpha := (0.5 - 0.06*fn) * (0.4 + 0.6*b.wake) * a
			p.Fill(ui.Rect{X: x - 26*u - fn*9*u - width, Y: w - 1 + l.sway(0.8, 0.9, float64(n)), W: width, H: 2.2}, c.light.Alpha(alpha), 1.1)
		}
		p.Fill(ui.Rect{X: x + 23*u, Y: w - 2 + l.sway(0.6, 0.8, 1), W: (8 + 6*b.wake) * u, H: 3}, c.light.Alpha(0.5*a), 1.5)
	}
	// The hull, in three pieces that lean as it does, with a light edge and a stripe.
	p.Fill(ui.Rect{X: x - 21*u, Y: yM + 6*u, W: 42 * u, H: 9 * u}, dark.Alpha(a), 4.5*u)
	p.Fill(ui.Rect{X: x - 22*u, Y: yA, W: 17 * u, H: 12 * u}, hull.Alpha(a), 6*u)
	p.Fill(ui.Rect{X: x - 10*u, Y: yM, W: 22 * u, H: 12 * u}, hull.Alpha(a), 6*u)
	p.Fill(ui.Rect{X: x + 5*u, Y: yF, W: 17 * u, H: 12 * u}, hull.Alpha(a), 6*u)
	p.Fill(ui.Rect{X: x - 20*u, Y: yA + 0.8*u, W: 14 * u, H: 2.2 * u}, lit.Alpha(0.8*a), 1.1*u)
	p.Fill(ui.Rect{X: x - 8*u, Y: yM + 0.8*u, W: 18 * u, H: 2.2 * u}, lit.Alpha(0.8*a), 1.1*u)
	p.Fill(ui.Rect{X: x + 7*u, Y: yF + 0.8*u, W: 13 * u, H: 2.2 * u}, lit.Alpha(0.8*a), 1.1*u)
	p.Fill(ui.Rect{X: x - 18*u, Y: yM + 7*u, W: 36 * u, H: 1.8 * u}, cs.Tertiary.Alpha(a), 0.9*u)
	for n := range 3 {
		lockDot(p, x-9*u+float32(n)*9*u, yM+4.5*u, 0.9*u, dark.Alpha(0.8*a))
	}
	// The crates that it carries: three, one on another, in the colours of the containers of the theme.
	deck := yM - 1
	crate := func(cx, cy, cw, ch float32, colour, ink style.Color) {
		p.Fill(ui.Rect{X: cx - cw/2, Y: cy - ch, W: cw, H: ch}, colour.Alpha(a), 2*u)
		p.Fill(ui.Rect{X: cx - cw/2, Y: cy - ch + 0.7*u, W: cw, H: 2 * u}, ink.Alpha(0.3*a), 1*u)
		p.Fill(ui.Rect{X: cx - 0.7*u, Y: cy - ch, W: 1.4 * u, H: ch}, ink.Alpha(0.3*a), 0)
	}
	crate(x+1*u, deck-b.tilt*0.1*u, 13*u, 10*u, cs.TertiaryContainer, cs.OnTertiaryContainer)
	crate(x+14*u, deck-b.tilt*0.3*u, 12*u, 9*u, cs.PrimaryContainer, cs.OnPrimaryContainer)
	crate(x+7*u, deck-10*u-b.tilt*0.2*u, 11*u, 9*u, cs.SecondaryContainer, cs.OnSecondaryContainer)
	// The cabin on the stern, with its window and its chimney, and the light at the bow.
	cab := ui.Rect{X: x - 19*u, Y: yA - 8.5*u, W: 12 * u, H: 9.5 * u}
	p.Fill(cab, cs.SurfaceContainerHighest.Alpha(a), 2.6*u)
	p.Fill(ui.Rect{X: cab.X + 2.2*u, Y: cab.Y + 2.4*u, W: 7.6 * u, H: 3.4 * u}, c.sun.Alpha(a), 1.2*u)
	p.Fill(ui.Rect{X: cab.X + 7.5*u, Y: cab.Y - 4*u, W: 3 * u, H: 5 * u}, dark.Alpha(a), 1*u)
	lockDot(p, x+21*u, yF-2*u, 1.9*u, c.sun.Alpha(a))
	if lockDrawn(lockLamp) {
		lockDot(p, x+21*u, yF-2*u, 4.4*u, c.sun.Alpha(0.16*a))
	}
	// The water over its foot, which makes it sit in the water.
	p.Fill(ui.Rect{X: x - 24*u, Y: w - 1.2, W: 48 * u, H: 3.6}, l.water[b.body].Alpha(0.5*a), 1.8)
	p.Fill(ui.Rect{X: x - 24*u, Y: w - 1.2, W: 48 * u, H: 1.4}, c.light.Alpha(0.4*a), 0.7)
}

// moored draws the rings on the walls and the ropes that hold the boats that lie at a mooring: beads along a hanging line, which
// sags as the boat is slack and swings where a press knocks the boat.
func (l *lockScene) moored() {
	p, g, c, st := l.p, &l.g, &l.c, l.st
	if !lockDrawn(lockRope) {
		return
	}
	iron := mix(l.cs.OnSurfaceVariant, c.stoneDark, 0.4)
	for i := range l.boats {
		b := &l.poses[i]
		if !b.moored {
			continue
		}
		// The ring is set in the wall over the water, as the rings of a lock are, and the rope is made fast to the stern.
		rx, ry := b.x-g.boat*0.8, b.surface-12
		p.Fill(ui.Rect{X: rx - 1.2, Y: ry - 7, W: 2.4, H: 8}, c.stoneDark.Alpha(b.alpha), 1.2)
		p.Border(ui.Rect{X: rx - 4.6, Y: ry - 3, W: 9.2, H: 9.2}, iron.Alpha(b.alpha), 1.7, 4.6)
		ax, ay := b.x-g.boat*0.4, b.surface-9
		slack := 4 + st.v[lkSag+b.b].x*0.4
		const beads = 9
		for k := 1; k < beads; k++ {
			t := float32(k) / beads
			x := rx + (ax-rx)*t
			y := ry + (ay-ry)*t + 4*t*(1-t)*(slack+l.sway(1.4, 0.4, float64(k)*0.2))
			lockDot(p, x, y, 0.9, c.reedHead.Alpha(b.alpha))
		}
	}
}
