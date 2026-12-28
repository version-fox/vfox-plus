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

// The frame and the tools of the loom (loom.go): the beam, the light of the lamp and of the pointer and the lint in it, the loose
// warp tied to the weights, the beater, the shuttle, the washes of a success and of a failure, the celebration, and the line under
// the picture with the spools of those that wait.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// beam is the beam that the warp hangs from, in wood: lit from above, with its grain, the notches where the threads are tied, and the
// shadow that it casts on the cloth.
func (sc *loomScene) beam() {
	if !sc.has(detailWood) {
		return
	}
	p, ink := sc.p, &sc.ink
	x, w, y := sc.x0-10, sc.cw+20, sc.beamY
	p.Shadow(loomRect(x, y, w, beamHeight), 6, 0, 5, 9, 0, black.Alpha(0.2))
	p.Fill(loomRect(x, y, w, beamHeight), ink.wood, 6)
	p.Fill(loomRect(x+4, y+1.5, w-8, 2.5), ink.woodLight, 1.25)
	p.Fill(loomRect(x+4, y+beamHeight-3.5, w-8, 2), ink.woodDark, 1)
	grain := ink.woodDark.Alpha(0.32)
	for k := range 12 {
		gx := x + 12 + loomHash(k, 81)*(w-80)
		p.Fill(loomRect(gx, y+4.5+float32(k%3)*1.8, 22+40*loomHash(k, 82), 1), grain, 0.5)
	}
	notch := ink.woodDark.Alpha(0.7)
	for c := 0; c < sc.cols; c += 6 {
		p.Fill(loomRect(sc.x0+(float32(c)+0.5)*threadPitch-1, y+beamHeight-2.5, 2, 3), notch, 1)
	}
	// The ends of the beam, turned.
	p.Fill(loomRect(x-1, y-1, 7, beamHeight+2), ink.woodDark, 3.5)
	p.Fill(loomRect(x+w-6, y-1, 7, beamHeight+2), ink.woodDark, 3.5)
}

// shaftAt is where the shaft of light is at the height y: where it begins and how wide it is.
func (sc *loomScene) shaftAt(y float32) (x, w float32) {
	d := y - sc.hangY
	w = 40 + 0.22*d
	return sc.lampX - 0.34*d - w/2, w
}

// shaft is the shaft of light that falls over the cloth from the right of the beam: three layers, each narrower than the one before and
// a little brighter, which are steps in strips of a few dp, as the light of a window is soft at its edges.
func (sc *loomScene) shaft() {
	sc.lampX = sc.x0 + 0.72*sc.cw
	if !sc.has(detailShaft) {
		return
	}
	p, ink := sc.p, &sc.ink
	lamp := mix(ink.lamp, white, 0.5)
	alpha := float32(0.1)
	if ink.bright {
		alpha = 0.2
	}
	const step = 6
	for y := sc.hangY; y < sc.floorY; y += step {
		x, w := sc.shaftAt(y + step/2)
		// The light goes out as it falls.
		fade := 1 - 0.9*(y-sc.hangY)/(sc.floorY-sc.hangY)
		for k, share := range [3]float32{1, 0.7, 0.4} {
			mid := x + w/2
			p.Fill(loomRect(mid-w*share/2, y, w*share, step+0.4), lamp.Alpha(alpha*fade*(0.45+0.2*float32(k))), 0)
		}
	}
}

// motes are the lint that drifts in the shaft of light: each on paths of its own, by the clock of the picture, and where the clock
// has stopped, still in the shaft.
func (sc *loomScene) motes() {
	if !sc.has(detailMotes) {
		return
	}
	e, p := sc.e, sc.p
	col := sc.cs.OnSurfaceVariant
	top, span := sc.hangY+8, sc.floorY-sc.hangY-16
	for i := range 16 {
		u := float32(math.Mod(float64(i)*0.6180339, 1))
		v := float32(math.Mod(float64(i)*0.7548777+0.13, 1))
		y := top + v*span
		x0, w := sc.shaftAt(y)
		fi := float64(i)
		x := x0 + u*w + (9*loomSine(sc.phase, 0.11+0.03*float64(i%5), fi*1.7)+3*loomSine(sc.phase, 0.37, fi))*e
		y += 7 * loomSine(sc.phase, 0.09+0.025*float64(i%4), fi*2.3) * e
		a := 0.34 + e*0.3*(0.5+0.5*loomSine(sc.phase, 0.23+0.05*float64(i%3), fi*0.9))
		size := 1.6 + float32(i%3)*0.6
		p.Fill(loomRect(x, y, size, size), col.Alpha(a*0.55), size/2)
	}
}

// sheen is the sheen that crosses the cloth: a soft band of light, in five steps, that wanders over it by the clock of the picture and
// rests, where the clock stops, a third of the way across.
func (sc *loomScene) sheen() {
	if !sc.has(detailSheen) {
		return
	}
	p := sc.p
	at := sc.x0 + sc.cw*(0.36+0.3*sc.e*loomSine(sc.phase, 0.05, 0))
	top, h := sc.hangY, sc.fellY-sc.hangY
	strength := float32(0.035)
	if sc.ink.bright {
		strength = 0.07
	}
	for _, band := range [5]float32{150, 100, 64, 36, 16} {
		left, right := max(at-band/2, sc.x0), min(at+band/2, sc.xEnd)
		if right > left {
			p.Fill(loomRect(left, top, right-left, h), white.Alpha(strength), 0)
		}
	}
}

// wave is the ripple that a press sends across the cloth: a band of light to each side of where it was, which runs outward and
// fades, over the stripes and the loose warp under them.
func (sc *loomScene) wave() {
	if sc.pressAge >= 1.4 || !sc.has(detailRipple) {
		return
	}
	age := float32(sc.pressAge)
	fade := float32(math.Exp(float64(-age * 2.4)))
	reach := 40 + age*460
	top, h := sc.hangY, sc.beaterY-sc.hangY
	for _, side := range [2]float32{-1, 1} {
		for k, band := range [3]float32{36, 22, 10} {
			x := sc.pressX + side*reach - band/2
			left, right := max(x, sc.x0), min(x+band, sc.xEnd)
			if right > left {
				sc.p.Fill(loomRect(left, top, right-left, h), white.Alpha(0.26*fade*float32(k+1)/3), 0)
			}
		}
	}
}

// washes are the changes of light that what a task became of brings: the cloth that a success lights, and the one that a failure
// darkens and reddens, each on a spring of its own that rises and falls in half a second. They cover the cloth, and fainter the
// loose warp under it.
func (sc *loomScene) washes() {
	p, cs := sc.p, sc.cs
	cloth := loomRect(sc.x0-4, sc.hangY, sc.cw+8, sc.beaterY+8-sc.hangY)
	loose := loomRect(sc.x0-4, sc.beaterY+8, sc.cw+8, sc.floorY-sc.beaterY-8)
	if sc.glow > 0.01 && sc.has(detailGlow) {
		light := mix(cs.PrimaryContainer, white, 0.6)
		p.Fill(cloth, light.Alpha(0.5*sc.glow), 0)
		p.Fill(loose, light.Alpha(0.16*sc.glow), 0)
		y := sc.rowY(sc.rowsN - 1)
		p.Fill(loomRect(sc.x0, y, sc.cw, rowHeight), white.Alpha(0.4*sc.glow), 0)
	}
	if sc.dim > 0.01 && sc.has(detailWash) {
		p.Fill(cloth, cs.Error.Alpha(0.3*sc.dim), 0)
		p.Fill(cloth, black.Alpha(0.14*sc.dim), 0)
		p.Fill(loose, cs.Error.Alpha(0.1*sc.dim), 0)
	}
}

// light is the light that the pointer carries over the loom: a glow around it, soft at its rim, which a press brightens. A blurred shadow
// is the glow, where rings of fills would show their steps. It is the state layer of the primary colour, as Material 3 shows the hover
// of a surface, and paler where the surface is dark: white on a light surface would be lost in it.
func (sc *loomScene) light() {
	if sc.presence <= 0.01 || !sc.has(detailLight) {
		return
	}
	glow, strength := sc.cs.Primary, float32(0.34)
	if !sc.ink.bright {
		glow, strength = mix(sc.cs.Primary, white, 0.55), 0.4
	}
	strength *= sc.presence * (1 + 0.6*sc.press)
	sc.p.Shadow(loomRect(sc.gazeX-1, sc.gazeY-1, 2, 2), 1, 0, 0, 90, 46, glow.Alpha(min(strength, 0.6)))
}

// sway is how far the loose warp that hangs at x, in the bundle g, is blown aside at its lower end: by the clock, a ripple that a press
// sends out from where it was, and the pointer, that the threads near it lean away from.
func (sc *loomScene) sway(g int, x float32) float32 {
	var a float32
	if e := sc.e; e > 0 {
		a = (1.7*loomSine(sc.phase, 0.31, float64(g)*0.9) + 0.8*loomSine(sc.phase, 0.77, float64(g)*1.7+1)) * e
	}
	if sc.presence > 0.01 {
		d := x - sc.gazeX
		mid := (sc.beaterY + sc.tieY) / 2
		a += float32(math.Copysign(1, float64(d))) * 15 * sc.presence * loomBell(float32(math.Abs(float64(d))), 100) * loomBell(float32(math.Abs(float64(mid-sc.gazeY))), 150)
	}
	if sc.pressAge < 1.8 && sc.has(detailRipple) {
		age := float32(sc.pressAge)
		d := float32(math.Abs(float64(x - sc.pressX)))
		a += 5 * float32(math.Exp(float64(-age*2.2))) * float32(math.Sin(float64(d/10-age*15))) * loomBell(d, 260)
	}
	return a
}

// looseWarp is the warp that is not woven yet, which hangs from the beater to the weights in bundles: each thread leans as its bundle
// does, a little more at its lower end than at its upper, with a ripple of its own that runs along the cloth.
func (sc *loomScene) looseWarp() {
	p, ink := sc.p, &sc.ink
	top, bottom := sc.beaterY+5, sc.tieY
	length := bottom - top
	if length < 6 {
		return
	}
	moves := sc.e > 0 || sc.presence > 0.01 || sc.pressAge < 1.8
	pieces := 1
	if moves && sc.has(detailSway) {
		pieces = 6
	}
	defer sc.leaseRod(top, length)
	m := sc.weights
	shake := sc.shake * 0.6
	for g := range m {
		c0, c1 := g*sc.cols/m, (g+1)*sc.cols/m
		bundle := sc.sway(g, sc.weightX(g))
		for c := c0; c < c1; c += 3 {
			x := sc.x0 + (float32(c)+0.5)*threadPitch + shake
			tone := ink.warp
			if c&3 == 3 {
				tone = ink.warpAlt
			}
			amp := sc.reach(bundle, c)
			if pieces == 1 {
				p.Fill(loomRect(x-0.6, top, 1.2, length), tone, 0)
				continue
			}
			for k := range pieces {
				u0, u1 := float32(k)/float32(pieces), float32(k+1)/float32(pieces)
				um := (u0 + u1) / 2
				p.Fill(loomRect(x+amp*um*um-0.6, top+u0*length, 1.2, (u1-u0)*length+1.2), tone, 0)
			}
		}
	}
}

// reach is how far the lower end of the thread c is blown aside, in a bundle that is blown by bundle: as far as the bundle, with a ripple
// of its own that runs along the cloth.
func (sc *loomScene) reach(bundle float32, c int) float32 {
	return bundle*0.9 + 0.8*sc.e*loomSine(sc.phase, 0.9, float64(c)*0.11)
}

// leaseRod is the rod that the threads of the loose warp cross, one in front of it and the next behind it, which keeps them in order:
// it stands still while the threads sway round it.
func (sc *loomScene) leaseRod(top, length float32) {
	if length < 40 || !sc.has(detailLease) {
		return
	}
	p, ink := sc.p, &sc.ink
	const share = 0.36
	y := top + length*share
	x, w := sc.x0-5, sc.cw+10
	p.Fill(loomRect(x, y, w, 3.6), ink.wood, 1.8)
	p.Fill(loomRect(x, y, w, 1.2), ink.woodLight, 0.6)
	p.Fill(loomRect(x, y+2.6, w, 1), ink.woodDark, 0.5)
	m := sc.weights
	for g := range m {
		c0, c1 := g*sc.cols/m, (g+1)*sc.cols/m
		bundle := sc.sway(g, sc.weightX(g))
		for c := c0; c < c1; c += 3 {
			if c&1 == 0 {
				continue
			}
			amp := sc.reach(bundle, c)
			p.Fill(loomRect(sc.x0+(float32(c)+0.5)*threadPitch+amp*share*share-0.6+sc.shake*0.6, y-0.8, 1.2, 5.2), ink.warpAlt, 0)
		}
	}
}

// hollows are the places of the tasks that wait, under the beater: faint, with the knot of the plugin at their start, where the weft
// will begin.
func (sc *loomScene) hollows() {
	if sc.ghosts == 0 {
		return
	}
	p, cs, ink := sc.p, sc.cs, &sc.ink
	queue := sc.f.spec.Pipeline.Queue
	h := clamp32((sc.tieY-sc.beaterY-18)/maxGhosts-2, 6, ghostHeight)
	for k := range sc.ghosts {
		top := sc.beaterY + 12 + float32(k)*(h+2)
		box := loomRect(sc.x0+0.5, top, sc.cw-1, h)
		accent := accentOf(cs, queue[k].Sdk)
		p.Fill(box, mix(ink.ground, accent, 0.16).Alpha(0.94), 4)
		p.Border(box, mix(ink.ground, accent, 0.6).Alpha(0.7), 1, 4)
		p.Fill(loomRect(sc.x0+3, top+2, 9, h-4), mix(ink.ground, accent, 0.7), 3)
	}
}

// beater is the beater across the warp under the cloth: it is struck up against the cloth each time that the shuttle has passed, on a
// spring of its own, so that it pulls back, strikes, overshoots and settles; it is also what a press strikes. It is in steps along its
// length, so that it tilts.
func (sc *loomScene) beater() {
	if !sc.has(detailBeater) {
		return
	}
	p, ink := sc.p, &sc.ink
	lift := sc.beat*3.5 + sc.press*5
	tilt := (sc.beat-0.4)*3 + sc.press*1.2
	x, w := sc.x0-8, sc.cw+16
	y := sc.beaterY - lift
	p.Shadow(loomRect(x, y, w, 6), 3, 0, 5, 9, 0, black.Alpha(0.16))
	const pieces = 8
	step := w / pieces
	for k := range pieces {
		yk := y + tilt*((float32(k)+0.5)/pieces-0.5)
		xk := x + float32(k)*step
		p.Fill(loomRect(xk, yk, step+0.6, 6), ink.wood, 0)
		p.Fill(loomRect(xk, yk, step+0.6, 1.6), ink.woodLight, 0)
		p.Fill(loomRect(xk, yk+4.6, step+0.6, 1.4), ink.woodDark, 0)
	}
	p.Fill(loomRect(x-2.5, y-tilt/2, 6, 6), ink.wood, 3)
	p.Fill(loomRect(x+w-3.5, y+tilt/2, 6, 6), ink.wood, 3)
}

// weightRow is the weights that the bundles of the loose warp are tied to: a bar for each bundle, a cord and a shape of the library
// of Material 3 in a tone of the theme, each a pendulum with a spring of its own that the pointer leans and a press throws, and the
// swing of the clock besides. A failure lets one of them go: it drops on its cord, swinging.
func (sc *loomScene) weightRow() {
	p, ink, st, cs := sc.p, &sc.ink, sc.st, sc.cs
	motion := &sc.s.theme.Motion
	m := sc.weights
	pivotY := sc.tieY + 3
	shake := sc.shake * 0.6
	for g := range m {
		c0, c1 := g*sc.cols/m, (g+1)*sc.cols/m
		gx := sc.x0 + float32(c0)*threadPitch + shake
		gw := float32(c1-c0) * threadPitch
		bundle := sc.sway(g, sc.weightX(g)) * 0.88
		px := gx + gw/2 + bundle
		kind := g % len(loomShapes)
		tone := g % 4
		weightFill, weightShade := ink.weightFill[tone], ink.weightShade[tone]
		drop := float32(0)
		if g == sc.fallen() && sc.f.failed {
			// The weight that a failure let go of is the colour of the error.
			weightFill, weightShade = mix(cs.Error, ink.ground, 0.08), shade(cs.Error, 0.28)
		}
		if g == sc.fallen() {
			drop = sc.fall
		}
		if sc.has(detailTie) {
			// The tie: a bar under the threads, lit from above, with the wrap of the weight's colour round its middle.
			p.Fill(loomRect(gx+4+bundle, sc.tieY-1, gw-8, 4), ink.wood, 2)
			p.Fill(loomRect(gx+7+bundle, sc.tieY-0.3, gw-14, 1.2), ink.woodLight, 0.6)
			p.Fill(loomRect(px-10, sc.tieY-2.4, 20, 7.4), weightShade, 3)
			p.Fill(loomRect(px-9, sc.tieY-1.8, 18, 3.4), weightFill, 1.7)
		}
		// The pendulum: the lean that the pointer asks for on its spring, a swing of the clock, and the throw of a press.
		lean := float32(0)
		if sc.presence > 0.01 {
			lean = clamp32((sc.gazeX-px)/260, -1, 1) * 0.32 * sc.presence * loomBell(float32(math.Abs(float64(sc.gazeY-sc.tieY))), 170)
		}
		angle := st.ease(lWeight0+g, lean, motion.SlowSpatial)
		if !sc.has(detailWeights) {
			continue
		}
		if e := sc.e; e > 0 {
			angle += 0.1 * loomSine(sc.phase, 0.38+0.04*float64(g%4), float64(g)*1.3) * e
		}
		sin, cos := math.Sincos(float64(angle))
		length := float32(cordLength+weightSize/2-2) + drop
		cx := px + length*float32(sin)
		cy := pivotY + length*float32(cos) - sc.cheer*(0.8+0.2*float32(g%3))
		// The cord, in steps.
		const steps = 3
		for k := range steps {
			u := (float32(k) + 0.5) / steps
			p.Fill(loomRect(px+(cx-px)*u*0.82-0.6, pivotY+(cy-pivotY)*u*0.82-1.2, 1.2, 3.4+drop/steps), ink.warp, 0)
		}
		fill := weightFill
		if lit := sc.litAt(cx, cy); lit > 0.02 {
			fill = shade(fill, -lit*0.25)
		}
		p.Transform(ui.Rotation(float32(-angle*180/math.Pi)).Then(ui.Translation(cx, cy)), func() {
			p.FillPath(&st.shapePaths[kind], fill)
		})
		// Light and shade on it, which stay where the light is as it swings.
		p.Fill(loomRect(cx-7.5, cy-7.5, 6.5, 6.5), ink.weightLight[tone], 3.25)
		p.Fill(loomRect(cx+3, cy+4, 6, 4.5), weightShade.Alpha(0.55), 2.25)
	}
}

// litAt is how much of the light of the pointer reaches (x, y), from 0 to 1.
func (sc *loomScene) litAt(x, y float32) float32 {
	if sc.presence <= 0.01 {
		return 0
	}
	return sc.presence * loomBell(float32(math.Hypot(float64(x-sc.gazeX), float64(y-sc.gazeY))), 120)
}

// headX is where the shuttle is across the cloth while it weaves: kept clear of the ends by its own length.
func (sc *loomScene) headX() float32 { return sc.x0 + 22 + sc.pos*(sc.cw-44) + sc.shake }

// shuttle is the shuttle of the loom, which rests on the beater and flies to the stripe that is woven while its task runs, to cross
// it to and fro, with the shape of its plugin in it, and flies back as it ends. The bead that a line of vfox sends runs to it along
// the thread.
func (sc *loomScene) shuttle() {
	p, f, cs, st := sc.p, sc.f, sc.cs, sc.st
	const w, h = 38, 17
	park := point{sc.xEnd - 30, sc.beaterY - sc.beat*3.5 - sc.press*5 - h/2 + 1.5}
	at := park
	rock := float32(0)
	if sc.fly != 0 {
		yc := sc.rowY(sc.rowsN-1) + rowHeight/2
		reach := point{sc.headX(), yc + 1.6*loomSine(sc.phase, 1.4, 0)*sc.e}
		at = point{park.x + (reach.x-park.x)*sc.fly, park.y + (reach.y-park.y)*sc.fly}
		rock = 0.2 * loomSine(sc.phase, 0.9, 0) * sc.e
		if f.running && sc.e > 0 {
			sc.shed(reach, yc)
			sc.bead(reach, yc)
		}
	}
	box := loomRect(at.x-w/2, at.y-h/2, w, h)
	p.Shadow(box, h/2, 0, 2.5, 6, 0, black.Alpha(0.24))
	p.Fill(box, cs.OnPrimaryContainer, h/2)
	p.Fill(loomRect(box.X+7, box.Y+1.6, w-14, 2), mix(cs.OnPrimaryContainer, white, 0.3), 1)
	sdk := f.parcel.Sdk
	if !f.has || sdk == "" {
		sdk = "vfox"
	}
	path := st.sdkPath(sdk)
	p.Transform(ui.Rotation(rock*180/math.Pi).Then(ui.Translation(at.x, at.y+0.4)), func() {
		p.FillPath(path, cs.PrimaryContainer)
	})
}

// shed is the heddle of the loom, which opens the warp ahead of the shuttle: alternate threads of it are lifted over the stripe that is
// woven, as far as the shuttle is from the turn of its way.
func (sc *loomScene) shed(reach point, yc float32) {
	if !sc.has(detailShed) || sc.rows[sc.rowsN-1].op == opRemove {
		return
	}
	p := sc.p
	bh := (rowHeight - 2) * sc.heightOf(sc.rowsN-1)
	open := 1.7 * sc.e * (0.55 + 0.45*loomSine(sc.phase, passRate/2, 0))
	for c := range 9 {
		dir := float32(c&1)*2 - 1
		fall := 1 - float32(c)/9
		tx := reach.x + sc.dir*(24+float32(c)*threadPitch) + dir*open*fall
		if tx < sc.x0 || tx > sc.xEnd {
			continue
		}
		p.Fill(loomRect(tx-0.9, yc-bh/2, 1.8, bh), white.Alpha(0.5), 0.9)
	}
}

// bead is the bead that a line of vfox sends along the thread from the edge of the cloth to the shuttle: it says that vfox said
// something, and never what.
func (sc *loomScene) bead(reach point, yc float32) {
	if sc.pulse < 0.01 || !sc.has(detailPulse) {
		return
	}
	p, cs := sc.p, sc.cs
	from := sc.x0 - 3
	at := from + (reach.x-from)*(1-sc.pulse)
	y := yc - rowHeight/2 - 3
	p.Fill(loomRect(from, y-0.6, reach.x-from, 1.2), cs.OnPrimaryContainer.Alpha(0.5*sc.pulse), 0.6)
	p.Fill(loomRect(at-6, y-6, 12, 12), mix(cs.PrimaryContainer, white, 0.4).Alpha(0.4*sc.pulse), 6)
	p.Fill(loomRect(at-3, y-3, 6, 6), cs.PrimaryContainer, 3)
}

// spools draws the spools of the first of those that wait, in the colours of their plugins, from x at the height y: a flange at each
// end, the thread wound between them, turning as the picture is awake. It returns where they end.
func (sc *loomScene) spools(x, y float32) float32 {
	queue := sc.f.spec.Pipeline.Queue
	n := min(len(queue), 3)
	if n == 0 || !sc.has(detailSpools) {
		return x
	}
	p, cs := sc.p, sc.cs
	h := 18 * sc.t
	for i := range n {
		cx := x + 9 + float32(i)*22
		accent := accentOf(cs, queue[i].Sdk)
		wound, flange, light := mix(sc.ink.ground, accent, 0.95), shade(accent, 0.32), mix(accent, white, 0.4)
		top := y - h/2
		p.Shadow(loomRect(cx-8, top, 16, h), 3, 0, 1.5, 4, 0, black.Alpha(0.18))
		p.Fill(loomRect(cx-5, top+2, 10, h-4), wound, 2)
		// The thread wound on it: turns that move along as it is awake.
		for k := range 4 {
			ty := top + 3.6 + float32(k)*(h-8)/4 + 0.9*loomSine(sc.phase, 0.5, float64(k)*1.3+float64(i))*sc.e
			p.Fill(loomRect(cx-5, ty, 10, 1.3), light, 0.65)
		}
		p.Fill(loomRect(cx-8, top, 16, 3.2), flange, 1.6)
		p.Fill(loomRect(cx-8, top+h-3.2, 16, 3.2), flange, 1.6)
		// The end of the thread, that hangs from it.
		p.Fill(loomRect(cx+3.5, top+h-1, 1.1, 4), wound, 0.55)
	}
	return x + float32(n)*22 + 4
}

// chipOf is what the chip of those that wait says, kept.
func (sc *loomScene) chipOf() (string, bool) {
	n := len(sc.f.spec.Pipeline.Queue)
	if n == 0 || sc.f.spec.Queued == nil {
		return "", false
	}
	c, lang := &sc.st.chip, sc.f.spec.Status.Queued
	if c.text == "" || c.count != n || c.lang != lang {
		c.count, c.lang, c.text = n, lang, sc.f.spec.Queued(n)
	}
	return c.text, true
}

// footText is what the line under the picture says of the task: its title and how it stands, in the words of the tasks, which are
// built again only where the task, its standing or the words change.
func (sc *loomScene) footText() string {
	f, st := sc.f, sc.st
	word := f.spec.Status.Of(f.parcel.Status)
	foot := &st.foot
	parcel := &f.parcel
	if foot.ok && foot.task == parcel.Task && foot.operation == parcel.Operation && foot.sdk == parcel.Sdk && foot.status == parcel.Status && foot.word == word {
		return foot.text
	}
	text := word
	if f.spec.Title != nil {
		if title := f.spec.Title(*parcel); title != "" {
			text = title
			if word != "" {
				text += " · " + word
			}
		}
	}
	*foot = loomFoot{task: parcel.Task, operation: parcel.Operation, sdk: parcel.Sdk, status: parcel.Status, word: word, text: text, ok: true}
	return text
}

// footer writes what is under the picture: the spools of those that wait at its left, the task in its middle and, at its right, the
// chip that says how many wait.
func (sc *loomScene) footer() {
	f, r, t, cs, p, st := sc.f, sc.r, sc.t, sc.cs, sc.p, sc.st
	y := r.Y + r.H - (labelRoom+20)*t/2 + 1
	end := r.X + r.W - 12
	spoolsEnd := sc.spools(r.X+12, y)
	right := end
	if text, ok := sc.chipOf(); ok {
		face := loomFace{11 * t, 600}
		w, h := st.texts.measure(p, text, face)
		box := loomRect(end-(w+18*t), y-max(h, 23*t)/2, w+18*t, max(h, 23*t))
		p.Fill(box, cs.SurfaceContainerHigh, box.H/2)
		st.texts.write(p, text, face, box.X+(box.W-w)/2, y-h/2, cs.OnSurfaceVariant)
		right = box.X - 8
	}
	if f.has {
		sc.write(sc.footText(), loomFace{12 * t, 600}, r.X+r.W/2, y, 0.5, cs.OnSurface, max(r.X+8, spoolsEnd), right)
	}
}

// loomPiece is told where each piece of the celebration is, before it is held inside the picture, how large it is and how opaque: a
// test reads them.
var loomPiece func(x, y, size, alpha float32)

// The shapes that the celebration throws, by what the task did: the confetti of an add, the sparks of an update, the dust of a
// removal, each by its place in loomShapes.
var (
	confettiShapes = [...]int{shapeCookie9, shapeClover4, shapeSunny}
	sparkShapes    = [...]int{shapeSunny, shapeCookie6}
	dustShape      = shapeCookie9
)

// piece draws a piece of the celebration at x, y: the path of its shape, which the loom keeps, scaled to size and turned. (The path
// that shapeAt makes of the cubics of a shape takes some thirteen objects a piece in every frame, and sixty-four pieces a thousand.)
func (sc *loomScene) piece(kind int, x, y, size float32, turn float64, col style.Color) {
	if col.A == 0 || size <= 0 {
		return
	}
	p, st := sc.p, sc.st
	k := size / weightSize
	p.Transform(ui.Scaling(k, k).Then(ui.Rotation(float32(math.Mod(turn, 2*math.Pi)*180/math.Pi))).Then(ui.Translation(x, y)), func() {
		p.FillPath(&st.shapePaths[kind], col)
	})
}

// celebrate throws the pieces of a success from the cloth: they leave the stripe that was woven, across its whole width, and the
// more of them and the larger the wider the picture is, and none ends outside it. A task that removed lets dust fall instead.
func (sc *loomScene) celebrate() {
	f := sc.f
	if f.still || !f.done || !f.has {
		return
	}
	since := elapsed(sc.s.now, f.ended).Seconds()
	if since >= 1.5 {
		return
	}
	cs, r := sc.cs, sc.r
	n := min(16+int(sc.cw/18), 64)
	scale := 1 + 0.9*float32(clamp01(float64(r.W-360)/700))
	yc := sc.rowY(sc.rowsN-1) + rowHeight/2
	const gravity = 540
	dust := sc.op == opRemove
	if dust {
		n /= 2
	}
	for i := range n {
		hx, hv, hd, hs := loomHash(i, 71), loomHash(i, 72), loomHash(i, 73), loomHash(i, 74)
		x := sc.x0 + sc.cw*(0.05+0.9*hx)
		vx := (hd-0.5)*200 - (hx-0.5)*220
		vy := -(140 + 190*hv)
		size := (6 + 7*hs) * scale
		var kind int
		var col style.Color
		switch {
		case dust:
			vy, size = -(30 + 60*hv), size*0.7
			kind, col = dustShape, mix(cs.OnSurfaceVariant, cs.SurfaceContainerHigh, 0.35)
		case sc.op == opUpdate:
			kind = sparkShapes[i%len(sparkShapes)]
			col = [3]style.Color{cs.Primary, cs.Tertiary, cs.PrimaryFixedDim}[i%3]
		default:
			kind = confettiShapes[i%len(confettiShapes)]
			col = [5]style.Color{cs.Primary, cs.PrimaryFixedDim, cs.Tertiary, cs.Secondary, cs.TertiaryContainer}[i%5]
		}
		px := x + vx*float32(since)
		py := yc + vy*float32(since) + 0.5*gravity*float32(since*since)
		// A piece fades before it reaches the lower edge of the picture, where it would be cut off.
		alpha := min(float32(clamp01((1.5-since)*1.6)), clamp32((r.Y+r.H-py-size/2)/24, 0, 1))
		if loomPiece != nil {
			loomPiece(px, py, size, alpha)
		}
		px = clamp32(px, r.X+size/2, r.X+r.W-size/2)
		py = max(py, r.Y+size/2)
		sc.piece(kind, px, py, size, since*5+float64(hx)*6, col.Alpha(alpha))
	}
}

// rowColour is the colour of the threads of a parcel: that of its plugin, or of what became of it.
func rowColour(cs *kit.Palette, parcel scene.Parcel) style.Color {
	switch parcel.Status {
	case scene.StatusFailed:
		return cs.Error
	case scene.StatusCancelled:
		return cs.Outline
	}
	return accentOf(cs, parcel.Sdk)
}

// accentOf is the colour of a plugin over a ground, from the colours of its avatar.
func accentOf(cs *kit.Palette, sdk string) style.Color {
	switch background, _ := kit.AvatarColorsIn(cs, sdk); background {
	case cs.Secondary:
		return cs.Secondary
	case cs.TertiaryContainer:
		return cs.Tertiary
	}
	return cs.Primary
}
