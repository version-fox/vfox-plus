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

// The machines of the conveyor: the four gantries of its stations, each with the mechanism of its stage (a magnifier that
// searches, a funnel that fills, a stamp that checks, a claw that opens), its lamp and its gears; the tray of the installations
// that wait; the shelf where a version lands; and the bin of what failed. Each mechanism has its own motion: what a station does
// while it runs is a cycle of the phase of the clock, which stops as the picture rests, and what it did when it finished is the
// spring that its state is on.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// stations draws the gantries of the stations and the shelf, from the back.
func (s *conveyorPainter) stations() {
	order := [5]int{4, 3, 2, 1, 0}
	if s.cam.sinY > 0 {
		order = [5]int{0, 1, 2, 3, 4}
	}
	for _, i := range order {
		if i == 4 {
			s.shelf()
			continue
		}
		s.gantry(i)
	}
}

// gantryShadows are the shadows that the feet of the gantries give the floor behind the belt. They fall under the belt on the screen,
// and the belt, which is nearer, hides what of them it lies over: they are drawn before it, as the floor is, and not with the
// gantries, which had them lie over the near rail of the belt as dark patches.
func (s *conveyorPainter) gantryShadows() {
	for k := range 4 {
		s.soft(s.cam.ground(s.lay.station(k)+0.72, floorY, 0.86, 0.32, 0.26), black.Alpha(0.26), 5, 2)
	}
}

// tone is the colour of the frame and of the lens of a station by what it does: grey while it waits, the colour of the theme
// while it runs, and the colours of what it did once it is over.
func (s *conveyorPainter) tone(k int) style.Color {
	cs, f := s.cs, s.f
	return mix(mix(mix(cs.OutlineVariant, cs.Primary, f.on[k]), cs.Tertiary, f.over[k]*0.55), cs.Error, f.bad[k])
}

// lampLevel is how bright the lamp of station k shines, from 0 to 1: that of a stage that runs blinks in a code of its own, one
// of a stage that is over shines steadily and one that failed pulses, and each has the little breath that the energy lets it have.
func (s *conveyorPainter) lampLevel(k int) float64 {
	f, n := s.f, &s.st.n
	on, over, bad := float64(f.on[k]), float64(f.over[k]), float64(f.bad[k])
	u := fract(n.ph*0.8 + 0.27*float64(k))
	level := 0.14 + on*(0.86*blink(u)*n.e)
	level = max(level, over*(0.84+0.16*swing(n.ph, 0.45, 0.13*float64(k))*n.e+0.3*n.flash))
	level = max(level, bad*(0.82+0.18*swing(n.ph, 2.4, 0.2*float64(k))*n.e))
	// The lamps go out with the lights of the room where an installation failed, the one that jammed least of all.
	level *= 1 - n.dip*(0.9-0.5*bad)
	// And they are lit one after the other as the room comes in, each flaring a little as it is.
	level *= entry(s.theme.Motion.FastSpatial, n.age, 0.14+0.1*float64(k))
	return min(max(level, 0), 1.2)
}

// gantry draws station k: its frame, its lamp and its gears, and its mechanism over the belt.
func (s *conveyorPainter) gantry(k int) {
	cs, cam, f := s.cs, s.cam, s.f
	n := &s.st.n
	x := s.lay.station(k)
	on := float64(f.on[k])
	tone := s.tone(k)
	frame := mix(mix(cs.Outline, cs.SurfaceContainerHighest, 0.5), tone, 0.35)
	post := gloss{0.2, 0.16}
	// Its feet on the frame of the belt (the shadow that they give the floor is drawn before the belt: gantryShadows).
	s.column(slab{solid: solid{x: x + 0.72, y: 0.05, z: 0.86, w: 0.17, h: headY + 0.12, d: 0.17, colour: frame, radius: 7}, front: post})
	s.slab(slab{solid: solid{x: x + 0.36, y: headY + 0.04, z: 0.86, w: 0.88, h: 0.13, d: 0.13, colour: frame, radius: 6}, front: post, top: gloss{0.2, 0}})
	s.slab(slab{solid: solid{x: x, y: headY + 0.04, z: 0.43, w: 0.13, h: 0.13, d: 0.99, colour: frame, radius: 6}, front: post, top: gloss{0.2, 0}})
	s.slab(slab{solid: solid{x: x + 0.72, y: 0.05, z: 0.86, w: 0.3, h: 0.1, d: 0.3, colour: mix(cs.SurfaceContainerHighest, tone, 0.5), radius: 8}, front: post, top: gloss{0.14, 0}})
	// The arm that carries the sign, at the front of the cross arm, to the left of the mechanism.
	s.slab(slab{solid: solid{x: x + badgeDX/2, y: headY + 0.04, z: -0.04, w: -badgeDX, h: 0.1, d: 0.1, colour: frame, radius: 5}, front: post, top: gloss{0.2, 0}})
	if on > 0.05 && detail("cone") {
		// The light over the station that works: a cone, with a pool where it falls.
		top := cam.at(x, headY-0.3, 0)
		l, r := cam.at(x-0.9, beltY, -0.55), cam.at(x+0.9, beltY, -0.55)
		br, bl := cam.at(x+0.9, beltY, 0.55), cam.at(x-0.9, beltY, 0.55)
		pts := [5]point{top, br, r, l, bl}
		light := cs.PrimaryFixedDim
		breath := float32(1 + 0.12*swing(n.ph, 0.7, 0.2*float64(k))*n.e)
		strength := light.Alpha(0.34 * min(float32(on), 1) * breath)
		if maskless(s.p) {
			// A cone from the lamp to the pool, in bands: the light of a large path would be a large mask.
			foot := (l.y + bl.y + r.y + br.y) / 4
			s.slices(top, top, point{max(r.x, br.x), foot}, point{min(l.x, bl.x), foot}, strength, light.Alpha(0), 7)
		} else {
			s.polyFade(strength, light.Alpha(0), 3, pts[:])
		}
		s.soft(cam.ground(x, beltY, 0, 0.8, 0.5), light.Alpha(0.2*min(float32(on), 1)*breath), 8, 4)
	}
	s.mechanism(k, x)
	s.cogs(x, frame)
	s.lamp(k, x)
}

// lamp is the lamp on top of the post of station k, with its halo.
func (s *conveyorPainter) lamp(k int, x float64) {
	if !detail("lamps") {
		return
	}
	cs, cam, p := s.cs, s.cam, s.p
	level := float32(s.lampLevel(k))
	f := s.f
	lens := mix(mix(mix(cs.PrimaryFixedDim, cs.Primary, f.on[k]), cs.Tertiary, f.over[k]), cs.Error, f.bad[k])
	if f.on[k] < 0.05 && f.over[k] < 0.05 && f.bad[k] < 0.05 {
		lens = cs.Outline
	}
	base := cam.at(x+0.72, headY+0.17, 0.86)
	w, h := cam.scale*0.2, cam.scale*0.3
	s.slab(slab{solid: solid{x: x + 0.72, y: headY + 0.17, z: 0.86, w: 0.24, h: 0.07, d: 0.24, colour: cs.OutlineVariant, radius: 4}, front: gloss{0.2, 0.2}})
	body := ui.Rect{X: base.x - w/2, Y: base.y - h - 2, W: w, H: h}
	off := mix(cs.SurfaceContainerHighest, cs.OutlineVariant, 0.5)
	on := mix(off, lens, min(level, 1))
	p.FillGradient(body, ui.LinearGradient{From: mix(on, white, 0.35*level), To: shade(on, 0.18), Angle: 180}, w/2)
	if level > 0.05 {
		centre := point{base.x, base.y - h/2 - 2}
		s.glow(centre, 15+18*level, lens.Alpha(0.5*min(level, 1)))
	}
	s.dot(point{base.x - w*0.18, base.y - h*0.75 - 2}, w*0.12, white.Alpha(0.35+0.4*level))
}

// cogs are the two gears on the post of the station at x, which mesh: they turn as far as the picture is awake, a tooth at a time
// (conveyorState.turnGears), and are at rest in their place.
func (s *conveyorPainter) cogs(x float64, frame style.Color) {
	if !detail("cogs") {
		return
	}
	cs, cam := s.cs, s.cam
	n := &s.st.n
	at := cam.at(x+0.72, 1.08, 0.74)
	big := cam.scale * 0.36
	small := big * 0.62
	// A gear looks the same turned by a whole tooth, so that only the part of a tooth that it has turned is an angle: the gears at
	// rest are at a tooth, at the angle 0, whichever tooth that is, and are drawn the same (awake_test.go).
	turn := n.drive - math.Round(n.drive)
	spin := turn * twoPi / 12
	metal := mix(mix(cs.Outline, cs.SurfaceContainerHighest, 0.3), frame, 0.3)
	hub := cs.OnSurfaceVariant.Alpha(0.75)
	// The gears turn in turn: the small one the other way, a tooth for a tooth.
	a := at
	b := point{at.x + big*0.5 + small*0.42, at.y + big*0.3}
	s.dot(point{a.x, a.y + 1.5}, big*0.52, black.Alpha(0.16))
	if maskless(s.p) {
		// Three squares, turned a third of a quarter turn from one another, are the twelve teeth, and take no mask.
		s.star(a, big, 3, spin, 0.3, metal)
	} else {
		s.shape(shapes.ShapeCookie12.Cubics, a, big, spin, metal)
	}
	s.dot(a, big*0.2, hub)
	s.dot(point{a.x - big*0.05, a.y - big*0.06}, big*0.06, white.Alpha(0.5))
	if maskless(s.p) {
		s.star(b, small, 2, -turn*twoPi/8+math.Pi/8, 0.2, shade(metal, 0.12))
	} else {
		s.shape(shapes.ShapeSunny.Cubics, b, small, -turn*twoPi/8+math.Pi/8, shade(metal, 0.12))
	}
	s.dot(b, small*0.2, hub)
}

// mechanism draws what station k does over the belt.
func (s *conveyorPainter) mechanism(k int, x float64) {
	switch k {
	case 0:
		s.magnifier(x)
	case 1:
		s.funnel(x)
		s.steam(x)
	case 2:
		s.stamp(x)
	default:
		s.claw(x)
	}
}

// magnifier is the glass of the first station, which sweeps over the parcel on its arm while the version is looked for.
func (s *conveyorPainter) magnifier(x float64) {
	if !detail("magnifier") {
		return
	}
	cs, cam, p, f := s.cs, s.cam, s.p, s.f
	n := &s.st.n
	on := float64(f.on[0])
	// The arm swings from its pivot under the cross arm, as far as the stage runs and the picture is awake.
	// It is set swinging as the room comes in, whether its stage runs or not, and settles.
	sweep := swing(n.ph, 0.55, 0)*on*n.e + 0.6*entryImpulse(s.theme.Motion.DefaultSpatial, n.age, 0.2)
	bob := swing(n.ph, 1.1, 0.25) * on * n.e
	pivot := cam.at(x, headY+0.02, 0.25)
	lens := cam.at(x+0.62*sweep, 1.5+0.07*bob-0.05*(1-on), 0.1)
	radius := cam.scale * 0.27
	s.line(pivot, lens, 2.6, mix(cs.Outline, cs.SurfaceContainerHighest, 0.3))
	s.dot(pivot, 3, cs.Outline)
	// The glass: faint, lit from its top left, with a rim of metal and a streak of light that crosses it.
	glass := ui.Rect{X: lens.x - radius, Y: lens.y - radius, W: 2 * radius, H: 2 * radius}
	s.glow(lens, radius*1.5, cs.PrimaryFixedDim.Alpha(0.26*float32(on)))
	p.FillGradient(glass, ui.LinearGradient{From: cs.PrimaryFixedDim.Alpha(0.34), To: cs.PrimaryFixedDim.Alpha(0.08), Angle: 150}, radius)
	p.Border(glass, mix(cs.Outline, white, 0.2), 2.4, radius)
	p.Border(ui.Rect{X: glass.X + 2.4, Y: glass.Y + 2.4, W: glass.W - 4.8, H: glass.H - 4.8}, white.Alpha(0.2), 1, radius)
	streak := float32(swing(n.ph, 0.55, 0.3))*float32(on*n.e)*radius*0.5 + radius*0.15
	s.line(point{lens.x - radius*0.55 + streak, lens.y - radius*0.1}, point{lens.x - radius*0.1 + streak, lens.y - radius*0.62}, 2.2, white.Alpha(0.55))
	s.dot(point{lens.x - radius*0.52, lens.y - radius*0.5}, 1.8, white.Alpha(0.85))
}

// The funnel of the second station.
const (
	funnelTop   = 1.98
	funnelSpout = 1.66
	funnelBits  = 9
)

// funnel is the second station: a funnel that the bits of the download fall out of, into the parcel, the pipe that lets the steam
// off and the gauge that tells how far it has come.
func (s *conveyorPainter) funnel(x float64) {
	if !detail("funnel") {
		return
	}
	cs, cam, f := s.cs, s.cam, s.f
	n := &s.st.n
	on := float64(f.on[1])
	metal := mix(cs.Outline, cs.SurfaceContainerHighest, 0.4)
	// The two rods that hang it from the arm, and the funnel.
	l, r := cam.at(x-0.3, funnelTop, 0.2), cam.at(x+0.3, funnelTop, 0.2)
	bl, br := cam.at(x-0.06, funnelSpout, 0.2), cam.at(x+0.06, funnelSpout, 0.2)
	s.line(cam.at(x-0.25, headY+0.04, 0.2), l, 2, metal)
	s.line(cam.at(x+0.25, headY+0.04, 0.2), r, 2, metal)
	pts := [4]point{l, r, br, bl}
	s.polyFade(mix(metal, white, 0.3), shade(metal, 0.2), 3, pts[:])
	s.line(l, r, 3, mix(metal, white, 0.45))
	s.face(shade(metal, 0.3), 2, cam.at(x-0.07, funnelSpout, 0.2), cam.at(x+0.07, funnelSpout, 0.2), cam.at(x-0.07, funnelSpout-0.12, 0.2))
	// The bits that fall out of it, each on its own beat, faster as they fall.
	if on > 0.02 {
		bit := cs.Primary
		for i := range funnelBits {
			u := fract(n.ph*1.2 + hash01(i, 31))
			sway := (hash01(i, 32) - 0.5) * 0.16
			y := funnelSpout - 0.1 - 0.5*u*u
			at := cam.at(x+sway*(0.4+u), y, 0.2)
			size := float32(2.2 + 2.4*hash01(i, 33))
			a := float32(on*n.e) * min(1, 5*float32(u)) * (1 - float32(u*u*u*u))
			s.face(mix(bit, white, 0.25).Alpha(a), 1.2, point{at.x - size/2, at.y}, point{at.x + size/2, at.y}, point{at.x - size/2, at.y + size})
		}
	}
	// The pipe on the post that the steam comes from.
	s.slab(slab{solid: solid{x: x + 0.92, y: 1.57, z: 0.78, w: 0.22, h: 0.1, d: 0.1, colour: metal, radius: 3}, front: gloss{0.25, 0.2}})
	s.gauge(x)
}

// steam is the steam from the pipe on the post of the second station: puffs that rise one after the other and spread as they go while
// the download runs, and, as the picture rests, two wisps of it that hang where the steam was rising, frozen: the pipe is warm. The
// wisps go as the steam really runs and are back as it stops, so that a picture at rest is never a room with nothing alive in it,
// and is the same whatever it did.
func (s *conveyorPainter) steam(x float64) {
	if !detail("steam") {
		return
	}
	cs, cam := s.cs, s.cam
	n := &s.st.n
	on := float64(s.f.on[1])
	vent := cam.at(x+0.72, 1.62, 0.775)
	puff := mix(white, cs.SurfaceContainerHighest, 0.15)
	if on > 0.02 {
		for i := range 4 {
			u := fract(n.ph*0.42 + float64(i)*0.25 + 0.1)
			rise := float32(u) * cam.scale * 0.7
			drift := float32(swing(n.ph, 0.3, hash01(i, 34))) * 4 * float32(u)
			size := cam.scale * float32(0.07+0.2*u)
			a := float32(on*n.e) * 0.5 * min(1, 6*float32(u)) * (1 - float32(u))
			s.dot(point{vent.x + 12 + drift, vent.y - 4 - rise}, size, puff.Alpha(a))
		}
	}
	if gone := min(float32(on*n.e), 1); gone < 0.999 {
		for i, u := range [2]float32{0.3, 0.62} {
			size := cam.scale * (0.07 + 0.2*u)
			a := 0.5 * min(1, 6*u) * (1 - u) * (1 - gone)
			s.dot(point{vent.x + 12 + float32(i)*1.5, vent.y - 4 - u*cam.scale*0.7}, size, puff.Alpha(a))
		}
	}
}

// gauge is the dial on the post of the second station: its needle follows how far the download has come, and trembles with the
// work.
func (s *conveyorPainter) gauge(x float64) {
	cs, cam, p, f := s.cs, s.cam, s.p, s.f
	n := &s.st.n
	at := cam.at(x+0.72, 1.55, 0.7)
	r := cam.scale * 0.2
	s.dot(point{at.x, at.y + 1.5}, r*1.1, black.Alpha(0.2))
	face := ui.Rect{X: at.x - r, Y: at.y - r, W: 2 * r, H: 2 * r}
	p.FillGradient(face, ui.LinearGradient{From: mix(cs.Surface, white, 0.2), To: mix(cs.SurfaceContainerHigh, black, 0.05), Angle: 150}, r)
	p.Border(face, cs.Outline, 2, r)
	// Five ticks round the dial, and the needle between them.
	for i := range 5 {
		a := (-225 + 270*float64(i)/4) * math.Pi / 180
		sn, cn := math.Sincos(a)
		s.dot(point{at.x + float32(cn)*r*0.76, at.y + float32(sn)*r*0.76}, 1, cs.OnSurfaceVariant.Alpha(0.8))
	}
	fill := float64(min(max(f.fill, 0), 1))
	shake := swing(n.ph, 7.5, 0.1) * 0.04 * float64(f.on[1]) * n.e
	a := (-225+270*fill)*math.Pi/180 + shake
	sn, cn := math.Sincos(a)
	needle := mix(cs.Primary, cs.Error, f.errored)
	s.line(at, point{at.x + float32(cn)*r*0.78, at.y + float32(sn)*r*0.78}, 1.8, needle)
	s.dot(at, r*0.16, cs.OnSurface)
	s.dot(point{at.x - r*0.45, at.y - r*0.5}, r*0.12, white.Alpha(0.6))
}

// The stamp of the third station.
const (
	stampPeriod = 1.1
	stampRaise  = 0.30
	stampHit    = 0.38
	stampUp     = 0.62
	// stampRest is how high the stamp is parked over the parcel where its station does not work.
	stampRest = 0.5
)

// stampLift is how high the stamp is over the parcel at u of its cycle, in units: it rises slowly, which the parcel waits under
// (anticipation), falls fast, strikes and bounces on the spring of the theme.
func stampLift(u float64, sp kit.Spring) float64 {
	switch {
	case u < stampRaise:
		return stampUp * smooth(u/stampRaise)
	case u < stampHit:
		k := (u - stampRaise) / (stampHit - stampRaise)
		return stampUp * (1 - k*k)
	}
	return max(0.17*impulse(sp, (u-stampHit)*stampPeriod), -0.04)
}

// stamp is the third station: the head of a press that comes down on the parcel, with the beam that scans it first.
func (s *conveyorPainter) stamp(x float64) {
	s.press(x)
	// The beam that scans the parcel, over the first of the cycle, and the check as the head strikes.
	if on := float64(s.f.on[2]); on > 0.02 && s.st.n.e > 0 && s.f.running && s.f.station == 2 {
		s.scan(x, on)
	}
}

// press is the head of the stamp, on its rod, over the parcel.
func (s *conveyorPainter) press(x float64) {
	if !detail("stamp") {
		return
	}
	cs, f := s.cs, s.f
	n := &s.st.n
	on := float64(f.on[2])
	top := n.y + n.h
	lift := lerpf(stampRest, stampLift(n.stamp, s.theme.Motion.FastSpatial), on*n.e)
	if !f.has || f.station != 2 || f.done || f.failed {
		lift = stampRest
	}
	// The head settles on its rod as the room comes in.
	lift += 0.2 * max(entryImpulse(s.theme.Motion.FastSpatial, n.age, 0.35), -0.4)
	headBottom := top + lift
	metal := mix(cs.Outline, cs.SurfaceContainerHighest, 0.4)
	tone := mix(mix(metal, cs.PrimaryContainer, 0.45), cs.Primary, float32(on)*0.5)
	// The housing under the arm, and the rod that goes down from it into the head.
	s.slab(slab{solid: solid{x: x, y: headY - 0.2, z: 0.1, w: 0.46, h: 0.24, d: 0.4, colour: metal, radius: 6}, front: gloss{0.22, 0.18}, top: gloss{0.2, 0}})
	rodTop := headY - 0.2
	s.column(slab{solid: solid{x: x, y: headBottom + 0.2, z: 0.1, w: 0.1, h: rodTop - headBottom - 0.2, d: 0.1, colour: mix(metal, white, 0.25), radius: 3}, front: gloss{0.4, 0.2}})
	// The head, with a pad under it.
	s.slab(slab{solid: solid{x: x, y: headBottom, z: 0, w: 0.98, h: 0.2, d: 0.74, colour: tone, radius: 8}, front: gloss{0.2, 0.2}, top: gloss{0.2, 0}})
	s.slab(slab{solid: solid{x: x, y: headBottom - 0.04, z: 0, w: 0.84, h: 0.05, d: 0.62, colour: shade(cs.Outline, 0.6), radius: 3}})
}

// scan is the plane of light that goes over the parcel before the stamp strikes, and flashes as it does.
func (s *conveyorPainter) scan(x, on float64) {
	if !detail("scan") {
		return
	}
	cs, cam, p := s.cs, s.cam, s.p
	n := &s.st.n
	u := n.beam
	if u < 0 || u > 1 {
		return
	}
	bx := x - 0.85 + smooth(u)*1.7
	fade := float32(hump(u, 0, 1)) * float32(on)
	pts := [4]point{cam.at(bx, 1.5, -0.62), cam.at(bx, 1.5, 0.62), cam.at(bx, beltY, 0.62), cam.at(bx, beltY, -0.62)}
	s.face(cs.PrimaryFixedDim.Alpha(0.3*fade), 5, pts[0], pts[1], pts[3])
	s.line(pts[0], pts[3], 2.5, cs.Primary.Alpha(fade))
	s.line(pts[3], pts[2], 2.5, cs.Primary.Alpha(0.5*fade))
	s.glow(pts[3], 14, cs.Primary.Alpha(0.4*fade))
	_ = p
}

// claw is the fourth station: the hook on its rope that takes the back flap of the parcel and lifts it open while it unpacks, and
// the light that comes out of the box, with what rises in it.
func (s *conveyorPainter) claw(x float64) {
	s.hook(x)
	s.dust(x)
}

// hook is the rope and the hook of the fourth station, and the light that comes from the box.
func (s *conveyorPainter) hook(x float64) {
	if !detail("claw") {
		return
	}
	cs, cam, f := s.cs, s.cam, s.f
	n := &s.st.n
	on := float64(f.on[3])
	lid := float64(min(max(f.lid, 0), 1.1))
	metal := mix(cs.Outline, cs.SurfaceContainerHighest, 0.4)
	// Where the hook is: over the box where it is closed, and at the free edge of the back flap as it opens.
	reach := smooth(lid * 2.5)
	flap := 1.95 * lid * 0.97
	edge := cam.at(n.x+n.lean, n.y+n.h+math.Sin(flap)*n.d/2, n.z+n.d/2-math.Cos(flap)*n.d/2)
	rest := cam.at(x, n.y+n.h+0.5, 0.2)
	hook := point{mixf(rest.x, edge.x, float32(reach)), mixf(rest.y, edge.y, float32(reach))}
	sway := float32(swing(n.ph, 0.8, 0.3))*3*float32(on*n.e) + 5*float32(entryImpulse(s.theme.Motion.FastSpatial, n.age, 0.45))
	hook.x += sway
	top := cam.at(x, headY+0.02, 0.2)
	s.line(top, hook, 1.8, mix(metal, white, 0.2))
	s.dot(top, 3.2, metal)
	// The hook itself: a ring with a bright edge and a spot of light.
	s.dot(hook, 4.6, metal)
	s.dot(hook, 2.4, cs.SurfaceContainerHigh)
	s.dot(point{hook.x - 1.4, hook.y - 1.6}, 1.2, white.Alpha(0.8))
	// The light that comes out of the open box.
	if lid > 0.3 {
		beam := cs.PrimaryFixedDim
		a := float32(min((lid-0.3)/0.7, 1)) * (0.3 + 0.1*float32(swing(n.ph, 0.6, 0.2)*n.e))
		left, right := cam.at(x-0.6, n.y+n.h, -0.1), cam.at(x+0.6, n.y+n.h, -0.1)
		topL, topR := cam.at(x-0.85, 2.0, -0.1), cam.at(x+0.85, 2.0, -0.1)
		if maskless(s.p) {
			s.slices(topL, topR, right, left, beam.Alpha(0), beam.Alpha(a), 6)
		} else {
			pts := [4]point{left, right, topR, topL}
			s.polyFade(beam.Alpha(0), beam.Alpha(a), 2, pts[:])
		}
	}
}

// dust is what rises out of the box as it opens: motes that float up from it, each on its own beat.
func (s *conveyorPainter) dust(x float64) {
	if !detail("dust") {
		return
	}
	cs, cam := s.cs, s.cam
	n := &s.st.n
	lid := float64(min(max(s.f.lid, 0), 1))
	if lid < 0.2 || n.e <= 0.01 {
		return
	}
	for i := range 7 {
		u := fract(n.ph*0.35 + hash01(i, 41))
		sway := swing(n.ph, 0.4+0.2*hash01(i, 42), hash01(i, 43)) * 0.16 * u
		at := cam.at(x+(hash01(i, 44)-0.5)*0.9+sway, n.y+n.h+0.05+0.9*u, -0.05)
		size := float32(1.4 + 2.2*hash01(i, 45))
		a := float32(lid*n.e) * 0.5 * min(1, 5*float32(u)) * (1 - float32(u))
		s.dot(at, size, mix(cs.PrimaryFixedDim, white, 0.45).Alpha(a))
	}
}

// queue draws the tray of the installations that wait, with a parcel for each of the first two, which wait with their own bit of
// impatience.
func (s *conveyorPainter) queue() {
	if !detail("queue") {
		return
	}
	cs, cam, p, f := s.cs, s.cam, s.p, s.f
	n := &s.st.n
	waiting := f.spec.Pipeline.Queue
	qx := s.lay.queue()
	s.soft(cam.ground(qx, floorY, 0, 0.95, 0.75), black.Alpha(0.2), 12, 6)
	s.slab(slab{solid: solid{x: qx, y: floorY, z: 0, w: 1.35, h: 0.8, d: 1.1, colour: cs.SurfaceContainer, radius: 12}, front: gloss{0.1, 0.16}, top: gloss{0.1, 0}})
	// A line of light on the edge of the tray, and the shadow that it gives what stands on it.
	s.line(cam.at(qx-0.62, 0.17, -0.55), cam.at(qx+0.62, 0.17, -0.55), 1.2, white.Alpha(0.3))
	for i, parcel := range waiting {
		if i == 2 {
			break
		}
		y := 0.19 + float64(i)*0.62
		bob := swing(n.ph, 0.5+0.11*float64(i), 0.37*float64(i)) * 0.022 * n.e
		wobble := swing(n.ph, 0.38, 0.5*float64(i)) * 0.02 * n.e
		background, foreground := kit.AvatarColorsIn(cs, parcel.Sdk)
		colour := mix(background, cs.SurfaceContainerHighest, 0.45)
		box := solid{x: qx, y: y + bob, z: 0, w: parcelW * 0.58, h: parcelH * 0.58, d: parcelD * 0.58, colour: colour, radius: 9, lean: wobble}
		s.slab(slab{solid: box, front: gloss{0.12, 0.12}, top: gloss{0.1, 0}})
		// The tape over the top of the box.
		s.face(mix(colour, white, 0.35).Alpha(0.8), 2, cam.at(qx-0.07+wobble, y+bob+box.h, -box.d/2), cam.at(qx+0.07+wobble, y+bob+box.h, -box.d/2), cam.at(qx-0.07+wobble, y+bob+box.h, box.d/2))
		at := cam.at(qx+wobble/2, y+bob+box.h/2, -box.d/2)
		size := cam.scale * 0.36
		s.shape(kit.DecorativeShape(parcel.Sdk).Cubics, at, size, 0, background)
		label(p, kit.Initial(parcel.Sdk), at.x, at.y, size*(kit.InitialScale(parcel.Sdk)+0.03), 800, foreground)
	}
	// Where the tray is in the picture, it says how many wait over itself; where it is out of it, the chip that does is the one that
	// is pinned to the corner (pinnedQueue), and the two cross as the tray goes.
	if w := float32(ramp(s.trayVisible(), 0.62, 0.78)); len(waiting) > 0 && f.spec.Queued != nil && w > 0.01 {
		at := cam.at(qx, 0.6+0.62*float64(min(len(waiting), 2)), 0)
		chip(p, f.spec.Queued(len(waiting)), at.x, at.y, 11*f.text, cs.SurfaceContainer.Alpha(w), cs.OnSurfaceVariant.Alpha(w), s.r.X, s.r.X+s.r.W)
	}
}

// trayVisible is how much of the tray of the installations that wait is in the picture, from 0 to 1: a picture that is narrow shows
// the part of the belt where the parcel is, and the tray is out of it for most of an installation.
func (s *conveyorPainter) trayVisible() float64 {
	cam, r := s.cam, s.r
	qx := s.lay.queue()
	a, b := cam.at(qx-0.7, 0.4, 0).x, cam.at(qx+0.7, 0.4, 0).x
	if b-a < 1 {
		return 1
	}
	return clamp01(float64(min(b, r.X+r.W)-max(a, r.X)) / float64(b-a))
}

// pinnedQueue is the tray of the installations that wait where it is out of the picture: a chip in its top left corner, with the
// shapes of the plugins of the first of them, which says how many wait as the chip of the tray does. It comes as the tray goes, and
// the words are those of the chip of the tray: none of its own.
func (s *conveyorPainter) pinnedQueue() {
	f, cs, p, r := s.f, s.cs, s.p, s.r
	waiting := f.spec.Pipeline.Queue
	if !detail("queue") || len(waiting) == 0 || f.spec.Queued == nil {
		return
	}
	a := float32(1 - ramp(s.trayVisible(), 0.62, 0.78))
	if a < 0.02 {
		return
	}
	const avatar, overlap, pad = 18, 15, 5
	shown := min(len(waiting), 3)
	size := 11 * f.text
	span := ui.Span{Text: f.spec.Queued(len(waiting)), Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size), style.FontWeight(600))}
	w, h := measure(p, span)
	avatars := float32(avatar + overlap*(shown-1))
	height := max(h, size*2.1) + 4
	box := ui.Rect{X: r.X + 8, Y: r.Y + 8, W: pad + avatars + 7 + w + size*0.9, H: height}
	p.Shadow(box, height/2, 0, 2, 7, 0, black.Alpha(0.16*a))
	p.Fill(box, cs.SurfaceContainer.Alpha(a), height/2)
	// The shapes of the plugins overlap, the first of them on top, each with a ring of the chip's colour round it.
	for i := shown - 1; i >= 0; i-- {
		c := point{box.X + pad + avatar/2 + float32(i*overlap), box.Y + height/2}
		background, foreground := kit.AvatarColorsIn(cs, waiting[i].Sdk)
		s.dot(c, avatar/2+1.6, cs.SurfaceContainer.Alpha(a))
		s.shape(kit.DecorativeShape(waiting[i].Sdk).Cubics, c, avatar, 0, background.Alpha(a))
		label(p, kit.Initial(waiting[i].Sdk), c.x, c.y, avatar*(kit.InitialScale(waiting[i].Sdk)+0.03), 800, foreground.Alpha(a))
	}
	write(p, span, box.X+pad+avatars+7, box.Y+height/2-h/2, cs.OnSurfaceVariant.Alpha(a))
}

// binSlide is how far the parcel of a failure has gone into the bin, from 0 to 1.
func (s *conveyorPainter) binSlide() float64 {
	if !s.f.failed {
		return 0
	}
	if s.f.still {
		return 1
	}
	return smooth(float64(elapsed(s.now, s.f.ended)-binDelay) / float64(binTime))
}

// bin draws the bin of what failed, in two halves: the back, behind the parcel that goes in, and the front.
func (s *conveyorPainter) bin(front bool) {
	if s.binSlide() <= 0 {
		return
	}
	cs, cam := s.cs, s.cam
	x := s.lay.station(min(s.f.station, 3))
	z := binZ
	wall := mix(cs.ErrorContainer, cs.Error, 0.18)
	if !front {
		s.soft(cam.ground(x, floorY, z, 1.1, 0.75), black.Alpha(0.2), 12, 6)
		s.slab(slab{solid: solid{x: x, y: -0.66, z: z, w: 1.95, h: 0.08, d: 1.25, colour: mix(cs.ErrorContainer, cs.SurfaceContainer, 0.35), radius: 10}})
		s.slab(slab{solid: solid{x: x, y: -0.62, z: z + 0.62, w: 1.95, h: 0.5, d: 0.1, colour: wall, radius: 7}, front: gloss{0.14, 0.18}})
		s.slab(slab{solid: solid{x: x - 0.97, y: -0.62, z: z, w: 0.1, h: 0.5, d: 1.25, colour: wall, radius: 7}, front: gloss{0.14, 0.18}})
		return
	}
	s.slab(slab{solid: solid{x: x + 0.97, y: -0.62, z: z, w: 0.1, h: 0.4, d: 1.25, colour: wall, radius: 7}, front: gloss{0.14, 0.18}})
	s.slab(slab{solid: solid{x: x, y: -0.62, z: z - 0.62, w: 1.95, h: 0.4, d: 0.1, colour: wall, radius: 7}, front: gloss{0.14, 0.18}, top: gloss{0.1, 0}})
	s.line(cam.at(x-0.95, -0.22, z-0.67), cam.at(x+0.95, -0.22, z-0.67), 1.2, white.Alpha(0.3))
}

// The shelf where the versions land is one bay wide, and wider as the picture is (spread.bays): each bay has three boards and a tile
// for each, the newest of what is installed on the top board of the first, and the older ones after it, down the first bay, and
// down the next. bayPitch is the distance between two bays, in units.
const bayPitch = 1.24

// shelfBoards are the heights of the boards of a bay, from the top.
var shelfBoards = [3]float64{1.0, 0.57, 0.12}

// shelfSlot is where the tile i of the shelf stands: in which bay, and on which board. The tile 0 is that of the version that lands;
// 1 and 2 are the two boards under it, and the next three are the boards of the next bay, from the top.
func shelfSlot(i int) (bay int, board float64) {
	if i < len(shelfBoards) {
		return 0, shelfBoards[i]
	}
	return 1 + (i-len(shelfBoards))/len(shelfBoards), shelfBoards[(i-len(shelfBoards))%len(shelfBoards)]
}

// shelf draws the shelf where a version lands, with the versions installed before it and the tile of the one that lands now.
func (s *conveyorPainter) shelf() {
	cs, cam, p, f := s.cs, s.cam, s.p, s.f
	sx := s.lay.shelf()
	bays := 1 + s.lay.bays
	end := float64(bays-1) * bayPitch
	s.soft(cam.ground(sx+end/2, floorY, 0.4, 1.05+end/2, 0.6), black.Alpha(0.2), 12, 6)
	for i := range bays + 1 {
		s.column(slab{solid: solid{x: sx - 0.62 + float64(i)*bayPitch, y: floorY, z: 0.42, w: 0.13, h: 2.0, d: 0.13, colour: cs.OutlineVariant, radius: 5}, front: gloss{0.16, 0.12}})
	}
	// The versions installed before, the newest first, below the one that lands and then on the boards of the next bays.
	var before [maxTiles - 1]int
	count := 0
	for i, parcel := range f.spec.Pipeline.Ended {
		if parcel.Status == scene.StatusSucceeded && (!f.done || parcel.Task != f.parcel.Task) && count < 3*bays-1 {
			before[count] = i
			count++
		}
	}
	// The boards, and what stands on each, from the lowest: a board hides the top of what stands under it, and what stands on it is
	// drawn over it.
	for level := len(shelfBoards) - 1; level >= 0; level-- {
		for b := range bays {
			s.slab(slab{solid: solid{x: sx + float64(b)*bayPitch, y: shelfBoards[level] - 0.07, z: 0, w: 1.38, h: 0.07, d: 0.95, colour: cs.SurfaceContainerHighest, radius: 5}, front: gloss{0.2, 0.2}, top: gloss{0.22, 0}})
			s.shelfTile(3*b+level, before[:count])
		}
	}
	at := cam.at(sx, 2.0, 0)
	chip(p, f.spec.Shelf, at.x, at.y-8, 11*f.text, cs.SurfaceContainer, cs.OnSurfaceVariant, s.r.X, s.r.X+s.r.W)
}

// shelfTile draws what stands in the slot i of the shelf: the tile of the version that lands, with its badge (the slot 0), one of
// the versions installed before (before says which of the parcels that ended, newest first), and, where there is none yet, a
// footprint of the one that will stand there.
func (s *conveyorPainter) shelfTile(i int, before []int) {
	cs, cam, p, f := s.cs, s.cam, s.p, s.f
	n := &s.st.n
	bay, y := shelfSlot(i)
	x := s.lay.shelf() + float64(bay)*bayPitch
	switch {
	case i == 0 && f.tile > 0.001 && f.done:
		t := float64(f.tile)
		w, h := 0.9+0.14*t, 0.44*min(max(t*1.4, 0.4), 1.15)
		lift := s.tileLift(vBob0, x, 1.0+h/2)
		tile := cs.PrimaryFixedDim
		s.slab(slab{solid: solid{x: x, y: 1.0 + lift, z: -0.05, w: w, h: h, d: 0.68, colour: tile, radius: 10}, front: gloss{0.18, 0.14}, top: gloss{0.16, 0}})
		// The sheen on its face that crosses it once, and the glints that come and go on its corners.
		at := cam.at(x, 1.0+lift+h/2, -0.39)
		letters := min(max(cam.scale*0.19, 9), 12) * f.text
		room := cam.at(x+w/2, 1.0+h/2, -0.39).x - cam.at(x-w/2, 1.0+h/2, -0.39).x
		label(p, fitted(p, f.parcel.Version, letters, 800, room), at.x, at.y, letters, 800, cs.OnPrimaryFixed)
		badge := cam.at(x+0.55, 1.0+lift+h+0.06, -0.4)
		size := min(max(cam.scale*0.4, 16), 26) * float32(t)
		s.shape(shapes.ShapeSunny.Cubics, badge, size, 0, cs.Tertiary)
		icon(p, "check", badge.x, badge.y, size*0.7, cs.OnTertiary)
		s.sparkles(badge, size, lift)
	case i == 0:
		// Where the version that lands will stand, a footprint of it on the top board.
		s.face(cs.OutlineVariant.Alpha(0.22), 6, cam.at(x-0.45, y, -0.38), cam.at(x+0.45, y, -0.38), cam.at(x-0.45, y, 0.28))
	case i-1 < len(before):
		parcel := &f.spec.Pipeline.Ended[before[i-1]]
		// A tile rises into its place, and shows, as the room comes in, each a little after the one before.
		pop := entry(s.theme.Motion.FastSpatial, n.age, 0.45+0.08*float64(i-1))
		appear := float32(min(pop, 1))
		lift := s.tileLift(vBob0+i, x, y+0.14) + (pop-1)*0.14
		colour := mix(cs.SurfaceContainerHighest, cs.OutlineVariant, 0.35).Alpha(appear)
		s.slab(slab{solid: solid{x: x, y: y + lift, z: -0.05, w: 1.0, h: 0.28, d: 0.66, colour: colour, radius: 7}, front: gloss{0.16, 0.16}, top: gloss{0.14, 0}})
		// A little below the middle, and the shape of the plugin before it.
		at := cam.at(x+0.1, y+lift+0.11, -0.38)
		size := min(max(cam.scale*0.17, 8), 11) * f.text
		room := cam.at(x+0.5, y+0.11, -0.38).x - cam.at(x-0.3, y+0.11, -0.38).x
		label(p, fitted(p, parcel.Version, size, 700, room), at.x, at.y, size, 700, cs.OnSurfaceVariant.Alpha(appear))
		background, _ := kit.AvatarColorsIn(cs, parcel.Sdk)
		mark := cam.at(x-0.34, y+lift+0.12, -0.38)
		s.shape(kit.DecorativeShape(parcel.Sdk).Cubics, mark, min(cam.scale*0.2, 10.5), 0, background.Alpha(appear))
	default:
		// Where the next versions will stand, a footprint of each on its board.
		s.face(cs.OutlineVariant.Alpha(0.2), 6, cam.at(x-0.45, y, -0.32), cam.at(x+0.45, y, -0.32), cam.at(x-0.45, y, 0.26))
	}
}

// tileLift is how far a tile of the shelf, whose middle is at x along the belt and at height y, has risen for the pointer that is
// near it, in units: it rises on a spring of its own (key) as the pointer comes within reach of it, a little under the space that it
// has below the shelf above, and settles where it was when the pointer goes, or the picture rests.
func (s *conveyorPainter) tileLift(key int, x, y float64) float64 {
	n, cam := &s.st.n, s.cam
	target := float32(0)
	if n.pres > 0 {
		at := cam.at(x, y, -0.05)
		reach := cam.scale * 1.6
		target = float32(n.pres) * min(max(1-float32(math.Hypot(float64(n.gaze.x-at.x), float64(n.gaze.y-at.y)))/reach, 0), 1) * tileRise
	}
	return float64(s.st.ease(key, target, s.theme.Motion.FastSpatial))
}

// tileRise is how high a tile of the shelf rises at the most, in units: the shelf above leaves 0.1 over a tile.
const tileRise = 0.09

// sparkles are the four glints around the badge of the version that landed, on the side of it that is away from its tile (above it
// and to its right: the badge is at the corner of the tile, and a glint on the other side would lie on the version): each swells
// and shrinks on its own beat, and at rest they are small and still.
func (s *conveyorPainter) sparkles(at point, size float32, lift float64) {
	if !detail("sparkles") {
		return
	}
	n := &s.st.n
	for i := range 4 {
		c := glint(i, at, size)
		k := float32(0.55 + 0.45*swing(n.ph, 0.6+0.25*hash01(i, 52), hash01(i, 53))*n.e)
		arm := (2 + 3*k) * float32(0.8+0.4*hash01(i, 54))
		col := white.Alpha(0.55 + 0.4*k)
		s.line(point{c.x - arm, c.y}, point{c.x + arm, c.y}, 1.2, col)
		s.line(point{c.x, c.y - arm}, point{c.x, c.y + arm}, 1.2, col)
	}
	_ = lift
}

// glint is where the glint i of the badge at at, of the size size, is: on an arc from above it to its right, and none below it on
// the side of the tile.
func glint(i int, at point, size float32) point {
	sn, cn := math.Sincos(float64(i)*0.75 - 2.3)
	d := size * (0.85 + 0.25*float32(hash01(i, 51)))
	return point{at.x + float32(cn)*d, at.y + float32(sn)*d*0.8}
}
