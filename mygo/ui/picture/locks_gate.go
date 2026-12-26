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

// The towers that the gates stand in, the gates, the lamps on the towers and the barrier of a task that was cancelled. A tower is a
// pillar of stone against the wall at the end of a chamber, with a groove for its gate, and a sluice at its foot that lets the water
// of the chamber in and out; a gate is a leaf that is lowered into the bed to let a boat over it, with a cap and a wheel that
// turns as it moves; a lamp says whether its gate is open, warns where it jammed and tells that tasks wait.

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// tower draws the k-th tower: stone with a light edge and a dark one, courses, a groove for the gate, a cap, and at its foot a
// sluice from which the water of the chambers on its two sides streams as they fill and drain.
func (l *lockScene) tower(k int) {
	p, g, c := l.p, &l.g, &l.c
	x := g.pier[k]
	top := g.coping - 10
	h := g.floor - top
	left := x - lockPier/2
	p.Fill(ui.Rect{X: left, Y: top, W: lockPier, H: h}, c.stone, 2)
	p.Fill(ui.Rect{X: left, Y: top, W: 3, H: h}, c.stoneLit.Alpha(0.7), 1.5)
	p.Fill(ui.Rect{X: left + lockPier - 4, Y: top, W: 4, H: h}, c.stoneDark.Alpha(0.5), 1.5)
	for y := top + 16; y < g.floor-6; y += 16 {
		p.Fill(ui.Rect{X: left + 2, Y: y, W: lockPier - 4, H: 1}, c.mortar, 0)
		p.Fill(ui.Rect{X: left + 4 + float32(int(y/16)%2)*5, Y: y - 15, W: 1, H: 15}, c.mortar.Alpha(0.6), 0)
	}
	p.Fill(ui.Rect{X: x - lockLeaf/2 - 1.5, Y: top + 3, W: lockLeaf + 3, H: h - 3}, c.stoneDark, 2)
	p.Fill(ui.Rect{X: left - 3, Y: top - 4, W: lockPier + 6, H: 7}, c.stoneLit, 3)
	p.Fill(ui.Rect{X: left - 3, Y: top + 1.5, W: lockPier + 6, H: 2}, c.stoneDark.Alpha(0.45), 1)
}

// gate draws the gate j: a leaf of metal in two tones with planks, rivets and a light edge, which is lowered into the bed as it
// opens, with a cap on it and a wheel on the cap that turns as the gate moves. The gate is on the spring of its own, which takes
// it a little past where it stops, and a press knocks it sideways. A gate that jammed is half way down, and leans.
func (l *lockScene) gate(j int) {
	p, g, c, st := l.p, &l.g, &l.c, l.st
	open := l.open[j]
	closed := g.floor - (g.coping - 10)
	h := max(closed*(1-open)+12*open, 3)
	knock := st.ease(lkKnock+j, 0, l.motion.FastSpatial)
	lean := float32(0)
	if j == g.jam {
		lean = 6 * l.fail
	}
	x := g.pier[j] + knock
	top := g.floor - h
	metal := mix(l.cs.OnSurfaceVariant, c.stone, 0.5)
	body := mix(metal, l.cs.Tertiary, lockUnit(open)*(1-l.fail))
	if j == g.jam {
		body = mix(body, l.cs.Error, l.fail*0.7)
	}
	lit, dark := mix(body, c.light, 0.45), shade(body, 0.24)
	// The leaf, in slices that lean one over another where it jammed.
	const slices = 6
	for s := range slices {
		y0 := top + h*float32(s)/slices
		dx := lean * (0.5 - float32(s)/(slices-1))
		leaf := ui.Rect{X: x - lockLeaf/2 + dx, Y: y0, W: lockLeaf, H: h/slices + 0.8}
		if s == 0 {
			p.Fill(ui.Rect{X: leaf.X + 3, Y: leaf.Y + 3, W: lockLeaf, H: h}, black.Alpha(0.12), 3)
		}
		p.Fill(leaf, body, 1.5)
		p.Fill(ui.Rect{X: leaf.X + 0.6, Y: leaf.Y, W: 2.4, H: leaf.H}, lit.Alpha(0.6), 1.2)
		p.Fill(ui.Rect{X: leaf.X + 5.2, Y: leaf.Y, W: 2.4, H: leaf.H}, dark.Alpha(0.5), 1.2)
		p.Fill(ui.Rect{X: leaf.X, Y: y0, W: lockLeaf, H: 1.4}, dark.Alpha(0.55), 0.5)
		lockDot(p, leaf.X+1.8, y0+h/slices/2, 0.6, lit)
	}
	capY := top - 3
	capX := x + lean*0.5
	p.Fill(ui.Rect{X: capX - 8, Y: capY, W: 16, H: 7}, body, 3.5)
	p.Fill(ui.Rect{X: capX - 7, Y: capY + 0.6, W: 14, H: 1.8}, lit.Alpha(0.7), 0.9)
	// The wheel on the cap turns as the gate does: a disc with six teeth around it and a light hub.
	wx, wy := capX, capY-6
	angle := float64(open)*3*math.Pi*2 + float64(knock)*0.3
	for i := range 6 {
		a := angle + float64(i)*math.Pi/3
		lockDot(p, wx+float32(math.Cos(a))*4.2, wy+float32(math.Sin(a))*4.2, 1.2, dark)
	}
	lockDot(p, wx, wy, 3.7, dark)
	lockDot(p, wx, wy, 1.5, lit)
	lockDot(p, wx+float32(math.Cos(angle))*2.1, wy+float32(math.Sin(angle))*2.1, 0.7, lit)
	// Where the gate jammed, the water of the chamber before it leaks through the gap and falls: a thin stream and its drops.
	if j == g.jam && l.fail > 0.05 && lockDrawn(lockDrip) {
		l.leak(x, top+h*0.3)
	}
}

// leak draws the water that falls through the gap of the gate that jammed, from y down to the water below: a thin stream, and drops
// that fall faster as the picture is awake, and a ring where they land.
func (l *lockScene) leak(x, y float32) {
	p, g, c := l.p, &l.g, &l.c
	below := l.surf[g.jam+1]
	if below-y < 6 {
		return
	}
	a := l.fail
	p.Fill(ui.Rect{X: x + 1.5, Y: y, W: 2, H: below - y}, c.light.Alpha(0.5*a), 1)
	if l.f.energy > 0 {
		for i := range 4 {
			fall := math.Mod(l.tau/(2*math.Pi)*1.3+float64(i)*0.25, 1)
			lockDot(p, x+2.5, y+float32(fall)*(below-y), 1.3, c.light.Alpha(0.85*a))
		}
	}
	reach := 7 + l.sway(2, 0.9, 0.4)
	p.Border(ui.Rect{X: x + 2.5 - reach, Y: below - 1.4, W: 2 * reach, H: 2.8}, c.light.Alpha(0.6*a), 1.1, 1.4)
}

// lamps draws the lamps on the towers, which say whether their gates are open: a post, a cage with the light in it and, as far as
// it shines, a halo that grows with it; and over the gate that jammed, the plate that warns.
func (l *lockScene) lamps() {
	p, g, c := l.p, &l.g, &l.c
	if !lockDrawn(lockLamp) {
		return
	}
	halo := float32(0.9)
	if l.night {
		halo = 1.3
	}
	for k := 0; k <= g.n; k++ {
		x, base := l.lampAt(k)
		a := min(l.lamp[k], 1.4)
		col := l.colour[k]
		p.Fill(ui.Rect{X: x - 1, Y: base - 11, W: 2, H: 11}, c.stoneDark, 1)
		cy := base - 15.5
		lockDot(p, x, cy, 20*(0.55+0.45*a), col.Alpha(min(0.05*a*halo, 0.3)))
		lockDot(p, x, cy, 12*(0.6+0.4*a), col.Alpha(min(0.1*a*halo, 0.4)))
		p.Fill(ui.Rect{X: x - 4.5, Y: cy - 4.5, W: 9, H: 9}, shade(col, 0.2), 3.5)
		p.Fill(ui.Rect{X: x - 3.3, Y: cy - 3.3, W: 6.6, H: 6.6}, mix(col, c.light, min(a*0.4, 0.55)), 2.7)
		p.Fill(ui.Rect{X: x - 5.5, Y: cy - 6.4, W: 11, H: 2.4}, shade(col, 0.35), 1.2)
		if k == g.jam && l.fail > 0.02 {
			// The plate that warns: a disc over the lamp, with the sign of the interface.
			beat := 1 + l.sway(0.1, 1.4, 0.5)
			size := 22 * l.f.text * l.fail * beat
			cx, cy := g.pier[k]+lockPier*0.9, g.coping-34
			lockDot(p, cx, cy, size*0.62, l.cs.Error.Alpha(0.16*l.fail))
			lockDot(p, cx, cy, size*0.5, l.cs.ErrorContainer)
			icon(p, "warning", cx, cy, size*0.7, l.cs.OnErrorContainer)
		}
	}
}

// barrier draws the barrier that lies across the first gate where the task was cancelled: an arm of stripes, hinged on a post on
// the first tower, which is raised where the task is not cancelled and comes down on its spring, with a plate that has the sign
// of what happened.
func (l *lockScene) barrier() {
	p, g, cs := l.p, &l.g, l.cs
	halt := l.halt
	if halt < 0.02 {
		return
	}
	px, py := g.pier[0]+lockPier/2+7, g.coping-22
	p.Fill(ui.Rect{X: px - 3.5, Y: py - 2, W: 7, H: g.coping - py + 4}, l.c.stoneDark, 2)
	p.Fill(ui.Rect{X: px - 6.5, Y: g.coping - 4, W: 13, H: 5}, l.c.stone, 2)
	angle := float64(1-halt) * 1.25
	reach := min(g.chamber*0.55, 104)
	const stripes = 8
	span := reach / stripes
	for i := range stripes {
		t := (float32(i) + 0.5) / stripes
		x := px + float32(math.Cos(angle))*reach*t
		y := py - float32(math.Sin(angle))*reach*t
		colour := cs.Error
		if i%2 == 1 {
			colour = cs.SurfaceContainerHighest
		}
		p.Fill(ui.Rect{X: x - span*0.6, Y: y - 3.4, W: span * 1.2, H: 6.8}, mix(colour, l.c.page, 0.1).Alpha(min(halt*1.6, 1)), 2.4)
	}
	lockDot(p, px, py, 4, cs.OnSurfaceVariant)
	lockDot(p, px, py, 1.6, l.c.light)
	if halt > 0.4 {
		cx := px + float32(math.Cos(angle))*reach*0.5
		cy := py - float32(math.Sin(angle))*reach*0.5 + 18
		a := lockUnit((halt - 0.4) * 2)
		lockDot(p, cx, cy, 11*a, cs.SurfaceContainerHighest.Alpha(a))
		icon(p, "cancel", cx, cy, 15*a, cs.OnSurfaceVariant.Alpha(a))
	}
}

// culverts draws the openings at the foot of the towers, through which the water of the chambers comes and goes: arches that are
// dark under the water, with the streaks of the water that streams through them as the chambers fill and drain.
func (l *lockScene) culverts() {
	p, g, st := l.p, &l.g, l.st
	if !lockDrawn(lockIron) {
		return
	}
	for k := 0; k <= g.n; k++ {
		x := g.pier[k]
		for side := range 2 {
			i := k + side
			if g.floor-l.surf[i] < 30 {
				continue
			}
			sx := x + (float32(side)*2-1)*(lockPier/2+9)
			// The sluice: a rim of stone round a dark opening, under the water.
			p.Fill(ui.Rect{X: sx - 10.5, Y: g.floor - 23, W: 21, H: 21}, l.c.stoneDark.Alpha(0.6), 8)
			p.Fill(ui.Rect{X: sx - 8, Y: g.floor - 20.5, W: 16, H: 18}, black.Alpha(0.52), 6.5)
			p.Fill(ui.Rect{X: sx - 8, Y: g.floor - 20.5, W: 16, H: 4}, black.Alpha(0.24), 2)
			if i < 1 || i > g.n {
				continue
			}
			flow := st.v[lkFill+i-1].v
			if side == 0 {
				flow = -flow
			}
			if strength := lockUnit(flow / 2); strength > 0.05 {
				for n := range 3 {
					fn := float32(n)
					p.Fill(ui.Rect{X: sx - 6 + fn*0.5, Y: g.floor - 17 + fn*4.4, W: 12 - fn*2, H: 1.8}, l.c.light.Alpha(strength*(0.7-0.15*fn)), 0.9)
				}
			}
		}
	}
}

// crates draws the tasks that wait as a pile of crates on the quay at the first gate, one for each, up to five, which come up as the
// lamp of the gate lights, with the hoist that loads them: a mast and an arm over the pile, and a cable that swings with a crate on its
// hook.
func (l *lockScene) crates() {
	p, f, g, cs, c := l.p, l.f, &l.g, l.cs, &l.c
	n := min(len(f.spec.Pipeline.Queue), 5)
	if l.queue < 0.02 || n == 0 {
		return
	}
	k := min(l.queue, 1.15)
	w, h := 15*k, 12.5*k
	base := g.coping - 6
	left := g.pier[0] + lockPier/2 + 12
	spots := [5][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {0, 2}}
	for i := range n {
		col, tier := spots[i][0], spots[i][1]
		cx := left + w/2 + float32(col)*(w+2.5)
		y := base - float32(tier)*h
		colour, ink := mix(cs.Secondary, c.page, 0.15), cs.OnSecondary
		switch i % 3 {
		case 1:
			colour, ink = mix(cs.Tertiary, c.page, 0.15), cs.OnTertiary
		case 2:
			colour, ink = mix(cs.Primary, c.page, 0.15), cs.OnPrimary
		}
		p.Fill(ui.Rect{X: cx - w/2, Y: y - h, W: w, H: h}, colour, 2*k)
		p.Fill(ui.Rect{X: cx - w/2, Y: y - h + 0.6*k, W: w, H: 2 * k}, ink.Alpha(0.3), k)
		p.Fill(ui.Rect{X: cx - 0.7*k, Y: y - h, W: 1.4 * k, H: h}, ink.Alpha(0.3), 0)
		p.Fill(ui.Rect{X: cx - w/2 + 1.5*k, Y: y - h*0.45, W: w - 3*k, H: 1.2 * k}, ink.Alpha(0.24), 0)
	}
	if !lockDrawn(lockRope) {
		return
	}
	mx, top := left+2*w+9*k, base-3*h-9*k
	iron := mix(cs.OnSurfaceVariant, c.stoneDark, 0.4).Alpha(min(k, 1))
	reach := mx - left - w*0.3
	p.Fill(ui.Rect{X: mx - 1.5, Y: top, W: 3, H: base - top}, iron, 1)
	p.Fill(ui.Rect{X: mx - reach, Y: top - 1.2, W: reach + 3, H: 2.4}, iron, 1)
	p.Fill(ui.Rect{X: mx - 4, Y: top - 4.5, W: 8, H: 4}, iron, 1.5)
	p.Fill(ui.Rect{X: mx - 3, Y: top - 5.5, W: 6, H: 2}, c.sun.Alpha(min(k, 1)), 1)
	hang := l.sway(2.6, 0.31, 0.7)
	ax, drop := mx-reach+3, 16*k
	const beads = 6
	for i := 1; i <= beads; i++ {
		t := float32(i) / beads
		lockDot(p, ax+hang*t*t, top+1+drop*t, 0.8, c.reedHead.Alpha(min(k, 1)))
	}
	hx, hy := ax+hang, top+1+drop
	p.Fill(ui.Rect{X: hx - 4.5, Y: hy, W: 9, H: 7.5}, cs.TertiaryContainer.Alpha(min(k, 1)), 1.6)
	p.Fill(ui.Rect{X: hx - 4.5, Y: hy + 0.6, W: 9, H: 1.6}, cs.OnTertiaryContainer.Alpha(0.3), 0.8)
	p.Fill(ui.Rect{X: hx - 0.5, Y: hy, W: 1, H: 7.5}, cs.OnTertiaryContainer.Alpha(0.3), 0)
}
