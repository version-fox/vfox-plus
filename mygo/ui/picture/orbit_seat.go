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

// The seat of the orbit and what happens in it: the occupant, which is what is in use before the task and after an unuse (it is
// anonymous: the picture does not know what it is), the bead of the task, which carries its plugin, the light and the rays of the sun
// that the bead is once it has the seat, the scope that it has in the sky, the flare of a version that comes in, the bloom of the
// whole sky that follows, and the shock of a press.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// orbitChangeLen is how long the bead takes to take the colours of the plugin of another task, and to swell as it does.
const orbitChangeLen = 0.45

// orbitLetter is the initial that the sky draws under a transform: on which painter, what, how large, and in which colour.
type orbitLetter struct {
	p    *ui.Painter
	text string
	size float32
	col  style.Color
}

// orbitSeat draws the seat: the occupant, the lights of the bead of the task, the bead, and the flare of a version that came in.
func (s *painting) orbitSeat(v *orbitView) {
	s.orbitOccupant(v)
	s.orbitGhost(v)
	s.orbitCorona(v)
	s.orbitFlare(v, true)
	s.orbitTraveller(v)
	s.orbitFlare(v, false)
}

// orbitPop is how much the seat has swelled at a press, as a factor, from 1: it swells and settles on the fast spatial spring.
func (s *painting) orbitPopOf(v *orbitView) float32 {
	if t := elapsed(s.now, v.sky.pressedAt); !s.f.still && t < orbitPopTime {
		return 1 + 0.1*float32(1-orbitPop.Position(t.Seconds()))
	}
	return 1
}

// orbitOccupant draws what is in the seat before the task and after an unuse: a calm shape with a halo of beads, the size of a seed,
// which the bead of the task trades places with. It steps out to the ring as the bead comes in, and leaves nothing of itself that the
// picture could say a name for.
func (s *painting) orbitOccupant(v *orbitView) {
	cs, p := s.cs, s.p
	occupant, _ := orbitSeatOf(v.travel)
	const base = 0.52
	size := v.aSize
	at := v.aAt
	at.x += v.shake * float32(occupant)
	// In a light sky the seed is the pastel of the primary colour, which has the body that its container has not on a light ground.
	colour := mix(cs.PrimaryContainer, cs.Primary, 0.2)
	if !v.dark {
		colour = mix(cs.PrimaryFixedDim, cs.Primary, 0.2)
	}
	swell := orbitSwell(v.ph) * v.e
	if orbitDrawn(orbitKindSeed) && occupant > 0.02 {
		// The light round it and a halo of beads, which shimmer as the picture is awake: it waits.
		v.sky.glow(p, at.x, at.y, size*(1.4+0.2*float32(swell)), float32((0.26+0.14*swell)*occupant), orbitPick(v, cs.Primary, cs.PrimaryFixedDim))
		const beads = 24
		for j := range beads {
			sin, cos := math.Sincos(float64(j) / beads * 2 * math.Pi)
			alpha := (0.34 + v.e*0.3*(0.5+0.5*math.Sin(2.2*v.ph+float64(j)*0.9))) * occupant
			col := cs.Primary
			if !v.dark {
				col = cs.PrimaryFixedDim
				alpha *= 1.4
			}
			orbitDisc(p, at.x+float32(cos)*size*0.78, at.y+float32(sin)*size*0.78, 1.8*v.u, col.Alpha(float32(min(alpha, 0.95))))
		}
	}
	p.Shadow(ui.Rect{X: at.x - size/2, Y: at.y - size/2, W: size, H: size}, size/2, 0, 0.07*size, 0.2*size, 0, cs.Shadow.Alpha(0.2))
	scale, turn := kit.Breath(v.e*occupant, v.ph+1.7)
	k := float32(scale) * s.orbitPopOf(v) * size / (base * v.radius)
	v.sky.shapeAt(p, shapes.ShapeCookie9.Cubics, at, base*v.radius, k, turn, colour)
	if orbitDrawn(orbitKindHalo) {
		// A highlight on the side of the light, which the body does not get on the other side.
		lx, ly := s.orbitLight(v, at)
		v.sky.glow(p, at.x+lx*size*0.2, at.y+ly*size*0.2, size*0.36*k, 0.3, white)
	}
}

// orbitGhost draws where the bead of an unuse is going to rest, as a dashed ring on the ring of the beads, while it is in the seat.
func (s *painting) orbitGhost(v *orbitView) {
	c := v.cast
	_, bead := orbitSeatOf(v.travel)
	if !c.unuse || !c.has || c.done || bead < 0.05 || !orbitDrawn(orbitKindTraveller) {
		return
	}
	size := 0.30 * v.radius
	col := s.cs.OnSurfaceVariant
	s.p.StrokeDashed(ui.Rect{X: v.bRing.x - size/2, Y: v.bRing.y - size/2, W: size, H: size}, col.Alpha(float32(0.5*bead)), size/2, 1.3*v.u)
}

// orbitSunLight is the colour of the light of the sun that the bead is in the seat, and how much of it there is: the colour of what
// became of the task, a little paler in a dark sky and as it is in a light one.
func (s *painting) orbitSunLight(v *orbitView) (col style.Color, amount float64) {
	_, bead := orbitSeatOf(v.travel)
	col = orbitAccent(v, s.cs)
	if v.dark {
		col = mix(col, white, 0.18)
	}
	if v.cast.cancelled {
		bead = 0
	}
	return col, bead * bead
}

// orbitCorona draws the light of the sun round the bead that has the seat: a ring of rays of dots that turns slowly while the
// picture is awake. Where the task failed it draws, round the middle, a broken ring of the colour of the error in their place, which
// shakes with what is in the middle.
func (s *painting) orbitCorona(v *orbitView) {
	c := v.cast
	if !c.has || !orbitDrawn(orbitKindCorona) {
		return
	}
	p, cs := s.p, s.cs
	if c.failed {
		// Five arcs of dots with gaps between them, round whatever is in the middle.
		occupant, bead := orbitSeatOf(v.travel)
		middle := float64(v.aSize)*occupant + float64(v.bSize)*bead
		at := point{v.c.x + v.shake, v.c.y}
		k := float32(clamp01(v.since / 0.25))
		const beads = 40
		r := middle*0.5 + 8*float64(v.u)
		for j := range beads {
			if j%8 >= 6 {
				continue
			}
			sin, cos := math.Sincos(float64(j) / beads * 2 * math.Pi)
			orbitDisc(p, at.x+float32(r*cos), at.y+float32(r*sin), 2.4*v.u, cs.Error.Alpha(0.75*k))
		}
		return
	}
	col, amount := s.orbitSunLight(v)
	if amount < 0.02 {
		return
	}
	size := v.bSize
	at := v.bAt
	at.x += v.shake * float32(amount)
	swell := orbitSwell(v.ph) * v.e
	// Twelve rays, each of dots that thin out, and every second shorter.
	const rays = 12
	turn := 0.2 * v.e * v.ph
	boost := 1.0
	if !v.dark {
		boost = 1.5
	}
	for j := range rays {
		sin, cos := math.Sincos(float64(j)/rays*2*math.Pi + turn)
		n := 3 - j%2
		for k := range n {
			r := float64(size)*0.5 + float64(v.u)*(6+5.5*float64(k)*(1+0.2*swell))
			alpha := []float64{0.5, 0.34, 0.2}[k] * amount * boost * (1 - v.e*0.2*(1-math.Sin(1.3*v.ph+float64(j)*0.9)))
			orbitDisc(p, at.x+float32(r*cos), at.y+float32(r*sin), float32(2.6-0.6*float64(k))*v.u, col.Alpha(float32(min(alpha, 0.9))))
		}
	}
}

// orbitTraveller draws the bead of the task: the shape, the colours and the initial of its plugin, with the light that it gives while
// it runs and, once it has the seat, the light of the sun. It is lit from above and the left, swells as another task takes its place
// and as the seat is pressed, and takes the colours of what became of it.
func (s *painting) orbitTraveller(v *orbitView) {
	c := v.cast
	if !c.has || !orbitDrawn(orbitKindTraveller) {
		return
	}
	cs, p, st := s.cs, s.p, v.story
	sdk := c.parcel.Sdk
	_, bead := orbitSeatOf(v.travel)
	at, size := v.bAt, v.bSize
	at.x += v.shake * float32(bead)
	background, foreground := kit.AvatarColorsIn(cs, sdk)
	// The colours cross from those of the plugin before it as another task takes its place, which swells as it does.
	age := elapsed(s.now, st.changed).Seconds()
	pop := float32(1)
	if !st.changed.IsZero() && age < orbitChangeLen && !s.f.still {
		if st.from != "" && st.from != sdk {
			before, _ := kit.AvatarColorsIn(cs, st.from)
			background = mix(before, background, float32(age/orbitChangeLen))
		}
		pop += 0.12 * float32(1-orbitPop.Position(age))
	}
	// What became of it.
	k := float32(clamp01(v.since / 0.3))
	switch {
	case c.failed:
		background, foreground = mix(background, cs.ErrorContainer, k), mix(foreground, cs.OnErrorContainer, k)
	case c.cancelled:
		background, foreground = mix(background, cs.SurfaceContainerHighest, k), mix(foreground, cs.OnSurfaceVariant, k)
	}
	gather := float64(st.gather.x)
	swell := orbitSwell(v.ph) * v.e
	if orbitDrawn(orbitKindHalo) && !c.cancelled {
		// The light that it gives while it runs, and the one of the sun that it is where it has the seat.
		amount := (0.1 + 0.3*gather + 0.2*bead) * (1 + 0.5*swell)
		light := orbitAccent(v, cs)
		if !v.dark && c.running {
			light = cs.PrimaryFixedDim
		}
		// As wide as the eye sees it, which is a part of the bead's size while the bead is large: a glow costs the software renderer
		// by its area.
		v.sky.glow(p, at.x, at.y, size*float32(1.1+0.5*(1-bead)+0.15*swell), float32(amount), light)
	}
	if c.waiting && v.e > 0 && orbitDrawn(orbitKindHalo) {
		// A task that waits sends a ring of light out of its bead, again and again.
		w := orbitFrac(0.55 * v.ph)
		v.sky.shock(p, at.x, at.y, size*float32(0.5+0.9*w), size*0.18, float32(0.34*(1-w)*v.e), orbitAccent(v, cs))
	}
	const base = 0.82
	p.Shadow(ui.Rect{X: at.x - size/2, Y: at.y - size/2, W: size, H: size}, size/2, 0, 0.1*size, 0.2*size, 0, cs.Shadow.Alpha(0.26))
	breath, turn := kit.Breath(v.e*(0.3+0.7*bead), v.ph+0.4)
	scale := float32(breath) * pop * s.orbitPopOf(v) * size / (base * v.radius)
	rot := turn + 0.35*gather*v.e*v.ph
	cubics := kit.DecorativeShape(sdk).Cubics
	lx, ly := s.orbitLight(v, at)
	// The rim is the edge that the light falls on: the bead is drawn a little away from the light, over a shape of its light colour.
	v.sky.shapeAt(p, cubics, at, base*v.radius, scale, rot, mix(background, white, 0.55))
	v.sky.shapeAt(p, cubics, point{at.x - lx*0.8*v.u, at.y - ly*0.8*v.u}, base*v.radius*0.965, scale, rot, background)
	if orbitDrawn(orbitKindHalo) {
		orbitDisc(p, at.x+lx*size*0.16, at.y+ly*size*0.16, size*0.26, white.Alpha(0.3))
	}
	s.orbitLetterAt(v, kit.Initial(sdk), at, base*v.radius*(kit.InitialScale(sdk)+0.03), scale, foreground)
}

// orbitLetterAt writes the initial of a plugin, size dp high at a scale of one, centred at at and scaled by scale about it: at its
// size and scaled as a transform, so that the initial of a bead that grows is no font of every size (see atlas.node).
func (s *painting) orbitLetterAt(v *orbitView, text string, at point, size, scale float32, col style.Color) {
	if scale <= 0 {
		return
	}
	if scale == 1 {
		label(s.p, text, at.x, at.y, size, 800, col)
		return
	}
	k := v.sky
	if k.letterFn == nil {
		k.letterFn = k.writeLetter
	}
	k.letter = orbitLetter{p: s.p, text: text, size: size, col: col}
	turned(s.p, ui.Scaling(scale, scale).Then(ui.Translation(at.x, at.y)), 0, 0, k.letterFn)
	k.letter = orbitLetter{}
}

// writeLetter writes the initial that the sky holds in letter, at the origin.
func (k *orbitSky) writeLetter() {
	label(k.letter.p, k.letter.text, 0, 0, k.letter.size, 800, k.letter.col)
}

// orbitFlare draws the flare of a version that comes in: a sudden light on the seat as the bead locks into it, which falls away on the
// slow effects spring, and a cross of rays on it. The light is drawn behind the bead (glow), and the rays over it.
func (s *painting) orbitFlare(v *orbitView, glow bool) {
	c := v.cast
	if s.f.still || !c.done || c.unuse || !orbitDrawn(orbitKindFlare) {
		return
	}
	fl := orbitFlareAt(v.since)
	if fl < 0.01 {
		return
	}
	p := s.p
	col := mix(orbitAccent(v, s.cs), white, 0.6)
	if !v.dark {
		col = mix(s.cs.PrimaryFixedDim, white, 0.3)
	}
	f := float32(fl)
	if glow {
		v.sky.glow(p, v.c.x, v.c.y, v.radius*(0.9+0.6*f), 0.8*f, col)
		return
	}
	l := v.radius * (0.55 + 1.15*f)
	w := (1.2 + 2.2*f) * v.u
	ray := white.Alpha(0.9 * f)
	if !v.dark {
		ray = mix(s.cs.Primary, white, 0.35).Alpha(0.8 * f)
	}
	p.Fill(ui.Rect{X: v.c.x - l, Y: v.c.y - w/2, W: 2 * l, H: w}, ray, w/2)
	p.Fill(ui.Rect{X: v.c.x - w/2, Y: v.c.y - l, W: w, H: 2 * l}, ray, w/2)
	d := l * 0.62
	bar(p, point{v.c.x - d, v.c.y - d}, point{v.c.x + d, v.c.y + d}, w*0.6, ray.Alpha(0.6*f))
	bar(p, point{v.c.x - d, v.c.y + d}, point{v.c.x + d, v.c.y - d}, w*0.6, ray.Alpha(0.6*f))
}

// orbitSpreadOf is how far the scope has spread, from the seat (0) to where it rests (1), on the slow spatial spring, so that it
// goes a little past and comes back. A task that ended before the picture saw it, and a task that is no use that came in, has it
// spread.
func (s *painting) orbitSpreadOf(v *orbitView) float64 {
	if s.f.still || !v.cast.done || v.cast.unuse {
		return 1
	}
	return orbitSpreadAt(v.since)
}

// orbitScope draws the scope of the task, where it acts, in the sky: for the user a wide ring round the whole picture, for one
// folder a frame with a tab round the seat. It is solid where the bead has the seat (a use that came in, an unuse that has not
// yet) and else a ghost, dashed, of where the task will act. It draws nothing of a task that says no scope.
func (s *painting) orbitScope(v *orbitView) {
	c := v.cast
	if !c.has || c.scope == orbitScopeNone || !orbitDrawn(orbitKindScope) {
		return
	}
	solid := min(max(float64(v.story.scope.x), 0), 1.1)
	spread := s.orbitSpreadOf(v)
	// A scope that a task that is cancelled or failed did not make is a ghost, and a ghost of it is what waits and runs.
	if c.cancelled || c.failed {
		solid = 0
	}
	col := orbitAccent(v, s.cs)
	if !v.dark {
		col = mix(col, s.cs.Tertiary, 0.55)
	}
	switch c.scope {
	case orbitScopeGlobal:
		s.orbitScopeGlobal(v, col, solid, spread)
	case orbitScopeProject:
		s.orbitScopeProject(v, col, solid, spread)
	}
}

// orbitScopeGlobal draws the wide ring of the user's scope: a ring of beads round everything, of which every second one is the ghost
// of it, and a light that goes round it while the picture is awake.
func (s *painting) orbitScopeGlobal(v *orbitView, col style.Color, solid, spread float64) {
	r, p := s.r, s.p
	rx := float64(r.W)/2 - 14
	ry := math.Max(0.86*float64(r.H-v.bottom)/2, 1.12*float64(v.radius))
	rx, ry = rx*min(max(spread, 0), 1.08), ry*(0.35+0.65*min(max(spread, 0), 1.08))
	circumference := math.Pi * (3*(rx+ry) - math.Sqrt((3*rx+ry)*(rx+3*ry)))
	n := min(max(int(circumference/13), 64), 180)
	sway := v.e * 0.01 * math.Sin(0.5*v.ph)
	for j := range n {
		angle := float64(j)/float64(n)*2*math.Pi + sway
		sin, cos := math.Sincos(angle)
		x, y := v.c.x+float32(rx*cos), v.c.y+float32(ry*sin)
		if x < r.X-4 || x > r.X+r.W+4 {
			continue
		}
		near := 0.5 + 0.5*sin
		// The ghost is every second bead, and a lighter one.
		alpha := solid * (0.45 + 0.2*near)
		ghost := j%2 == 0
		if ghost {
			alpha += (1 - min(solid, 1)) * 0.7
		}
		if v.e > 0 {
			alpha += v.e * 0.4 * solid * math.Pow(0.5+0.5*math.Sin(3*angle-1.4*v.ph), 4)
		}
		if alpha < 0.02 {
			continue
		}
		size := float32(1.9+1.0*near) * v.u
		if ghost {
			size *= float32(1 + 0.4*(1-min(solid, 1)))
		}
		if solid > 0.3 {
			orbitDisc(p, x, y, size*2.8, col.Alpha(float32(min(alpha*0.2, 0.3))))
		}
		orbitDisc(p, x, y, size, col.Alpha(float32(min(alpha, 0.95))))
	}
}

// orbitScopeProject draws the frame of the scope of one folder, which hugs the seat: four corners, and a tab on the top left, that
// snap in as the bead comes in, and are the ghost of it, shorter and fainter, before.
func (s *painting) orbitScopeProject(v *orbitView, col style.Color, solid, spread float64) {
	p, u := s.p, v.u
	half := v.radius * float32(0.66+0.9*(1-min(max(spread, 0), 1.2)))
	arm := 0.27 * v.radius
	thick := 2.8 * u
	alpha := float32(min(0.45+0.4*solid, 0.85))
	if solid < 0.5 {
		arm *= float32(0.7 + 0.6*solid)
	}
	pulse := float32(1 + 0.1*v.e*math.Sin(1.6*v.ph))
	half *= pulse
	for _, sx := range []float32{-1, 1} {
		for _, sy := range []float32{-1, 1} {
			corner := point{v.c.x + sx*half, v.c.y + sy*half}
			x := corner.x
			if sx > 0 {
				x -= arm
			}
			p.Fill(ui.Rect{X: x, Y: corner.y - thick/2, W: arm, H: thick}, col.Alpha(alpha), thick/2)
			y := corner.y
			if sy > 0 {
				y -= arm
			}
			p.Fill(ui.Rect{X: corner.x - thick/2, Y: y, W: thick, H: arm}, col.Alpha(alpha), thick/2)
		}
	}
	// The tab of a folder, on the top left of the frame.
	tabW, tabH := 0.42*v.radius, 0.1*v.radius
	left, top := v.c.x-half, v.c.y-half
	p.Fill(ui.Rect{X: left + thick, Y: top - tabH, W: tabW, H: tabH}, col.Alpha(alpha*0.34), tabH/3)
	p.Fill(ui.Rect{X: left + thick, Y: top - tabH - thick/2, W: tabW, H: thick}, col.Alpha(alpha), thick/2)
}

// orbitBloomReach is how far across and up the bloom of the sky reaches, in dp: for the user's scope across most of the picture, for a
// folder's about the seat.
func (s *painting) orbitBloomReach(v *orbitView) (rx, ry float64) {
	if v.cast.scope == orbitScopeProject {
		return 1.9 * float64(v.radius), 1.9 * float64(v.radius)
	}
	rx = 0.4 * math.Min(float64(s.r.W), 1100)
	ry = math.Max(1.25*float64(v.radius), math.Min(0.3*rx, 0.9*float64(s.r.H-v.bottom)/2))
	return rx, math.Min(ry, 0.95*float64(s.r.H-v.bottom)/2)
}

// orbitPieces are the pieces that the bloom throws: where each goes (an angle of the ellipse and how far, from 0 to 1), how large it
// is, and its colour of the five.
var orbitPieces = [18]struct{ angle, far, size, spin float64 }{
	{0.2, 0.95, 5.5, 3}, {0.55, 0.62, 4, -4}, {0.95, 0.85, 3.2, 5}, {1.35, 0.5, 4.6, -3}, {1.8, 0.92, 3.6, 4}, {2.2, 0.7, 5, -5},
	{2.55, 0.97, 3.4, 3}, {2.9, 0.55, 4.2, -4}, {3.3, 0.9, 5.2, 5}, {3.65, 0.66, 3.8, -3}, {4.0, 0.99, 4.4, 4}, {4.3, 0.52, 3.2, -5},
	{4.65, 0.88, 5.4, 3}, {5.0, 0.72, 3.6, -4}, {5.35, 0.94, 4.8, 5}, {5.7, 0.58, 4, -3}, {6.05, 0.82, 3.4, 4}, {0.05, 0.4, 3, -5},
}

// orbitBloomColours are the colours of the bloom: the five of its pieces, and the warm and the cool light of its sky. In a dark sky
// they are the lights of the scheme, in a light one its pastels, where the colours themselves are dark and would be dirt on the light.
func (s *painting) orbitBloomColours(v *orbitView) (palette [5]style.Color, warm, cool style.Color) {
	cs := s.cs
	if v.dark {
		palette = [5]style.Color{cs.Primary, cs.Tertiary, cs.Secondary, cs.PrimaryFixedDim, white}
		warm, cool = mix(cs.PrimaryFixedDim, white, 0.2), mix(cs.Tertiary, white, 0.25)
	} else {
		palette = [5]style.Color{cs.PrimaryFixedDim, cs.Tertiary, cs.SecondaryContainer, mix(cs.Primary, cs.PrimaryFixedDim, 0.5), cs.TertiaryContainer}
		warm, cool = cs.PrimaryFixedDim, cs.TertiaryContainer
	}
	if v.cast.unuse {
		palette[0], palette[1] = palette[2], palette[3]
		cool = palette[2]
	}
	return palette, warm, cool
}

// orbitBloomOf is how much the sky has bloomed, from 0 to 1, how far its ring has spread, and how strong the bloom is for this task:
// less for an unuse, which lets go; and none where the picture is still or the task did not come in.
func (s *painting) orbitBloomOf(v *orbitView) (b, grow, strength float64, ok bool) {
	c := v.cast
	if s.f.still || !c.done || !orbitDrawn(orbitKindBloom) {
		return 0, 0, 0, false
	}
	b = orbitBloomAt(v.since)
	if b < 0.01 {
		return 0, 0, 0, false
	}
	strength = 1
	if c.unuse {
		strength = 0.55
	}
	grow = min(max(float64(kit.Expressive.DefaultSpatial.Position(v.since-orbitLock)), 0), 1.12)
	return b, grow, strength, true
}

// orbitBloomSky draws the light of the bloom of the whole sky as a version comes in, behind everything else: a veil over all of it,
// a glow on the seat and, for the user, two more across the picture, which rise and fall on the effects springs of the scheme.
func (s *painting) orbitBloomSky(v *orbitView) {
	b, grow, strength, ok := s.orbitBloomOf(v)
	if !ok {
		return
	}
	p := s.p
	rx, _ := s.orbitBloomReach(v)
	_, warm, cool := s.orbitBloomColours(v)
	f := float32(b * strength)
	if v.cast.scope == orbitScopeProject {
		// For one folder the sky blooms round the seat, which is where the folder is: no veil over the rest.
		v.sky.glow(p, v.c.x, v.c.y, float32(2.1*float64(v.radius)*(0.7+0.5*grow)), 0.65*f, warm)
		return
	}
	// For the user it blooms across all of the sky: a veil over it, and the glow of the seat, and two more of the sides.
	p.Fill(s.r, warm.Alpha(0.16*f), 0)
	v.sky.glow(p, v.c.x, v.c.y, float32(1.6*float64(v.radius)*(0.7+0.5*grow)), 0.6*f, warm)
	for i, side := range []float64{-1, 1} {
		col := warm
		if i == 1 {
			col = cool
		}
		v.sky.glow(p, v.c.x+float32(side*0.55*rx*grow), v.c.y, float32(0.36*rx*(0.6+0.4*grow)), 0.55*f, col)
	}
}

// orbitBloom draws what the bloom of the whole sky throws as a version comes in: a ring of beads that spreads over the picture to the
// sides, and pieces of light thrown across it, which turn as they go, all scaled to the picture and to the scope: across the width
// for the user, round the seat for a folder.
func (s *painting) orbitBloom(v *orbitView) {
	b, grow, strength, ok := s.orbitBloomOf(v)
	if !ok {
		return
	}
	p := s.p
	rx, ry := s.orbitBloomReach(v)
	palette, _, _ := s.orbitBloomColours(v)
	const beads = 96
	for j := range beads {
		sin, cos := math.Sincos(float64(j) / beads * 2 * math.Pi)
		x := v.c.x + float32(rx*grow*cos)
		y := v.c.y + float32(ry*grow*sin)
		if x < s.r.X-4 || x > s.r.X+s.r.W+4 || y > s.r.Y+s.r.H-v.bottom {
			continue
		}
		orbitDisc(p, x, y, float32(3+3.2*b)*v.u, palette[j%2].Alpha(float32(0.9*b*strength*(1-0.45*math.Min(grow, 1)))))
	}
	for i, piece := range orbitPieces {
		g := grow * piece.far
		sin, cos := math.Sincos(piece.angle)
		x := v.c.x + float32(rx*g*cos)
		y := v.c.y + float32(ry*g*sin) + float32(float64(v.radius)*0.25*v.since*v.since)
		size := float32(piece.size*1.8) * v.u * float32(0.7+0.5*b)
		tint := palette[i%len(palette)].Alpha(float32(min(1.4*b, 1) * strength))
		orbitDisc(p, x, y, size*2.6, tint.Alpha(float32(0.22*b*strength)))
		if i%2 == 0 {
			orbitDisc(p, x, y, size, tint)
			continue
		}
		sin, cos = math.Sincos(piece.spin * v.since)
		d := size * 0.9
		bar(p, point{x - d*float32(cos), y - d*float32(sin)}, point{x + d*float32(cos), y + d*float32(sin)}, size*0.5, tint)
	}
}

// orbitPressShock draws the shock that a press sends from the pointer: a ring of light that spreads and settles, with six sparks that fly
// out ahead of it.
func (s *painting) orbitPressShock(v *orbitView) {
	if s.f.still || !orbitDrawn(orbitKindBloom) {
		return
	}
	t := elapsed(s.now, v.sky.pressedAt)
	if t >= orbitShockTime {
		return
	}
	sec := t.Seconds()
	life := float64(t) / float64(orbitShockTime)
	spread := float32(orbitShock.Position(sec * orbitShockPace))
	fade := float32((1 - life) * (1 - life))
	radius := 40 * v.u * spread
	col := orbitAccent(v, s.cs)
	v.sky.shock(s.p, v.sky.pressX, v.sky.pressY, radius, (3+5*float32(life))*v.u, 0.55*fade, col)
	for j := range 6 {
		sin, cos := math.Sincos(float64(j)*math.Pi/3 + 0.5)
		out := radius * 1.15
		orbitDisc(s.p, v.sky.pressX+float32(cos)*out, v.sky.pressY+float32(sin)*out, 3.4*v.u*(1-float32(life)), col.Alpha(fade*0.9))
	}
}
