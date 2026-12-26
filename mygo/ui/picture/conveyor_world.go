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

// The room of the conveyor: its walls and floor as one soft backdrop, the beam of light that falls through it with the dust that
// hangs in it, the floor with its tiles and the shadows of what stands on it, and the belt with its rollers. Everything that moves
// by itself here moves by the energy and the phase of the clock, and hangs where it was drawn at rest.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The floor of the world is at y = floorY, and the wall behind the belt at z = wallZ.
const (
	floorY = -0.62
	wallZ  = 2.5
)

// dustCount is how many motes hang in the beam of light.
const dustCount = 16

// The beam of light falls from the top of the picture to its right: where it starts, as a part of the width of the picture, how
// wide it is, and how far it leans, as a part of the height.
const (
	beamFrom  = 0.16
	beamWidth = 0.17
	beamLean  = 0.62
)

// backdrop paints the walls and the floor as one backdrop that is lit from above, with a soft horizon between them, and the
// light of the room: a pool on the floor where the belt runs and the window of light that falls on it.
func (s *conveyorPainter) backdrop() {
	cs, p, r := s.cs, s.p, s.r
	horizon := s.horizon()
	wall := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: horizon - r.Y}
	floor := ui.Rect{X: r.X, Y: horizon, W: r.W, H: r.Y + r.H - horizon}
	s.vband(wall, shade(cs.SurfaceContainerLow, 0.07), mix(cs.SurfaceContainerLow, cs.SurfaceContainerHigh, 0.35))
	s.vband(floor, mix(cs.SurfaceContainer, cs.SurfaceContainerHighest, 0.3), shade(cs.SurfaceContainerLow, 0.1))
	// The line where the wall meets the floor: a light edge over a soft shadow.
	p.Fill(ui.Rect{X: r.X, Y: horizon - 1, W: r.W, H: 1}, white.Alpha(0.06), 0)
	p.Fill(ui.Rect{X: r.X, Y: horizon, W: r.W, H: 6}, black.Alpha(0.1), 0)
	// The seams of the panels of the wall, which give the room its size and slide as the view turns.
	spacing := 120 * s.cam.scale / 60
	shift := s.parallax(1.2)
	seam := cs.OutlineVariant.Alpha(0.1)
	for x := r.X + float32(math.Mod(float64(shift), float64(spacing))) - spacing; x < r.X+r.W; x += spacing {
		p.Fill(ui.Rect{X: x, Y: r.Y, W: 1.5, H: horizon - r.Y}, seam, 0)
	}
	s.decals(horizon)
	s.rail(horizon)
	s.hatch()
	s.beam()
	// The pool of light on the floor, under the belt: layers of light, which fade to the floor.
	s.soft(s.cam.ground((s.lay.from+s.lay.to)/2+0.2, floorY, -0.1, (s.lay.to-s.lay.from)*0.645, 1.3), s.warm().Alpha(0.11), 44, 8)
	s.pendants()
}

// horizon is where the wall meets the floor, in dp, under the middle of the belt.
func (s *conveyorPainter) horizon() float32 {
	return s.cam.at(0.1, floorY, wallZ).y
}

// parallax is how far, in dp, what is k units behind the belt has moved as the view turned from where it rests, and as the
// pointer leaned the view towards itself.
func (s *conveyorPainter) parallax(k float64) float32 {
	n := &s.st.n
	turn := (s.cam.sinY - math.Sin(s.lay.yaw)) * k * float64(s.cam.scale)
	lean := -(float64(n.gaze.x) - float64(s.r.X+s.r.W/2)) / float64(s.r.W) * 14 * n.pres * k
	return float32(turn + lean)
}

// warm is the colour of the light of the room, which takes the mood of what happens in it: the green of a version that landed, the
// red of one that failed.
func (s *conveyorPainter) warm() style.Color {
	cs, f := s.cs, s.f
	c := mix(cs.PrimaryFixed, white, 0.25)
	c = mix(c, cs.Tertiary, f.tile*0.4)
	return mix(c, cs.Error, f.errored*0.4)
}

// beam is the window of light that falls through the room, and the dust in it.
func (s *conveyorPainter) beam() {
	if !detail("beam") {
		return
	}
	cs, r := s.cs, s.r
	n := &s.st.n
	light := s.warm()
	strength := float32(0.2)
	if !s.theme.Dark {
		// On a light wall the light is white, and it takes more of it to show.
		light, strength = mix(light, white, 0.7), 0.6
	}
	// The light of the window swells with the room where a version landed, and fails with its lamps where one failed.
	strength *= float32(max(1+0.3*n.attn+0.8*n.flash-0.7*n.dip, 0.2))
	shift := s.parallax(2.4)
	x0 := r.X + r.W*beamFrom + shift
	w := r.W * beamWidth
	// Narrow pictures keep the beam inside them.
	if r.W < narrowPicture {
		x0, w = r.X+r.W*0.08+shift, r.W*0.3
	}
	h := r.H * 0.95
	lean := h * beamLean
	// Two layers, a wide faint one and a core, each fading as it falls: in slices that are one colour each, which cost the processor
	// less than a gradient, and are a level of the colour apart.
	for i, k := range [2]float32{1.18, 0.62} {
		a := strength * (0.55 + 0.45*float32(i))
		half := w * k / 2
		mid := x0 + w/2
		slices := 18 - 6*i
		for j := range slices {
			t0, t1 := float32(j)/float32(slices), float32(j+1)/float32(slices)
			y0, y1 := float32(math.Round(float64(r.Y+h*t0))), float32(math.Round(float64(r.Y+h*t1)))
			fade := (1 - (t0+t1)/2)
			o := point{mid - half + lean*t0, y0}
			s.face(light.Alpha(a*fade*fade), 0, o, point{o.x + 2*half, y0}, point{mid - half + lean*t1, y1})
		}
	}
	// The window's light on the floor: panes of light that follow the beam.
	pane := cs.PrimaryFixedDim
	at := point{x0 + w/2 + lean*0.92, r.Y + h*0.9}
	pw, ph := w*0.62, r.H*0.075
	for i := range 2 {
		o := point{at.x - pw/2 + float32(i)*pw*0.56 - ph*0.5, at.y}
		s.face(pane.Alpha(strength*0.26), 3, o, point{o.x + pw*0.5, o.y}, point{o.x + ph*0.9, o.y + ph})
	}
	// The dust that hangs in the beam. Each mote has a track of its own, which it swims along as far as the picture is awake, and
	// that the pointer drives it off.
	for i := range dustCount {
		u, v := hash01(i, 11), hash01(i, 12)
		homeX := x0 + w*(0.1+0.8*float32(u)) + lean*float32(v)*0.95 + (float32(v)-0.5)*w*0.2
		homeY := r.Y + 4 + h*float32(v)*0.92
		amp := float32(3 + 7*hash01(i, 13))
		dx := float32(swing(n.ph, 0.11+0.09*hash01(i, 14), hash01(i, 15))) * amp * float32(n.e)
		dy := float32(swing(n.ph, 0.08+0.07*hash01(i, 16), hash01(i, 17))) * amp * 0.8 * float32(n.e)
		at := point{homeX + dx, homeY + dy}
		at = s.repel(at, 64, 26)
		size := float32(0.9 + 1.5*hash01(i, 18))
		twinkle := 0.7 + 0.3*float32(swing(n.ph, 0.35+0.2*hash01(i, 19), hash01(i, 20)))*float32(n.e)
		alpha := float32(0.28+0.42*hash01(i, 21)) * twinkle
		s.glow(at, size*4.5, light.Alpha(0.14*twinkle))
		s.dot(at, size, mix(white, light, 0.4).Alpha(alpha))
	}
}

// repel drives the point at away from the pointer, as far as the pointer is near and the picture is touched by it: by up to
// push dp where it is on the pointer, within reach dp of it.
func (s *conveyorPainter) repel(at point, reach, push float32) point {
	n := &s.st.n
	if n.pres < 0.001 {
		return at
	}
	dx, dy := at.x-n.gaze.x, at.y-n.gaze.y
	d := float32(math.Hypot(float64(dx), float64(dy)))
	if d >= reach || d < 0.001 {
		return at
	}
	k := (1 - d/reach)
	k *= k * push * float32(n.pres) / d
	return point{at.x + dx*k, at.y + dy*k}
}

// floorDetails are the tiles of the floor and the shadows of the belt and of what stands under it.
func (s *conveyorPainter) floorDetails() {
	if !detail("floor") {
		return
	}
	cs, cam, p := s.cs, s.cam, s.p
	from, to := s.lay.from, s.lay.to
	// The tiles: a point of light at each corner of the floor, as far as the picture reaches to its sides.
	colour := cs.Outline.Alpha(0.15)
	first, last := math.Floor(cam.worldX(s.r.X-8, 0)/0.8)*0.8, cam.worldX(s.r.X+s.r.W+8, 0)
	for x := first; x <= last; x += 0.8 {
		for z := -2.2; z <= 1.6; z += 0.8 {
			at := cam.at(x, floorY, z)
			p.Fill(ui.Rect{X: at.x - 1.3, Y: at.y - 0.8, W: 2.6, H: 1.6}, colour, 0.8)
		}
	}
	// The shadow of the belt on the floor, long and soft, and darker under it than at its edges: a few layers of the same
	// ellipse, each smaller than the one before, which add up to at most beltShadow where they all lie and fade with the distance
	// from the belt, so that no edge of it shows (a blurred slab with an edge of its own reads as a plate on the floor, and covers
	// the shadows of what stands on it).
	s.soft(cam.ground((from+to)/2+0.02, floorY, 0.1, (to-from)/2-0.05, 0.55), black.Alpha(beltShadow), 34, 7)
	// The shadows of its legs.
	for _, x := range s.legs() {
		s.soft(cam.ground(x, floorY, 0, 0.16, 0.42), black.Alpha(0.16), 3, 2)
	}
}

// legPitch is about how far apart the legs of the belt stand, in units.
const legPitch = 2.14

// legs are where the legs of the belt stand, along it: as far apart as legPitch comes to over the length of the belt, the first and
// the last in from its ends. They are the scratch of the state, which a frame fills as often as it asks.
func (s *conveyorPainter) legs() []float64 {
	from, to := s.lay.from+0.35, s.lay.to-0.4
	n := int(math.Round((to-from)/legPitch)) + 1
	legs := s.st.legs[:0]
	for i := range n {
		legs = append(legs, from+(to-from)*float64(i)/float64(n-1))
	}
	s.st.legs = legs[:0]
	return legs
}

// beltShadow is how dark the shadow of the belt is under it, at the most, as a share of black: soft makes it a half as dark again on
// a light room, so that it shows on one, and it adds up to 8 % there.
const beltShadow = 0.05

// The belt: its pitch is that of its slats, in units of the world.
const beltPitch = 0.33

// belt draws the belt with its legs, its metal side, its slats that move as far as the parcel does, its rails and the rollers at
// its ends.
func (s *conveyorPainter) belt() {
	cs, cam := s.cs, s.cam
	n := &s.st.n
	from, to := s.lay.from, s.lay.to
	mid := (from+to)/2 + 0.02
	for _, x := range s.legs() {
		for _, z := range [2]float64{0.45, -0.45} {
			s.column(slab{solid: solid{x: x, y: floorY, z: z, w: 0.16, h: 0.72, d: 0.14, colour: cs.OutlineVariant, radius: 5}, front: gloss{0.12, 0.1}})
		}
	}
	metal := mix(cs.SurfaceContainerHighest, white, 0.1)
	s.slab(slab{solid: solid{x: mid, y: 0.02, z: 0, w: to - from + 0.1, h: 0.17, d: 1.3, colour: metal, radius: 10}, front: gloss{0.2, 0.2}, top: gloss{0.05, 0.05}})
	// The rivets along its side, each with a spot of light.
	for x := from + 0.2; x < to-0.05; x += 0.6 {
		at := cam.at(x, 0.105, -0.652)
		s.dot(at, 1.5, cs.Outline.Alpha(0.5))
		s.dot(point{at.x - 0.4, at.y - 0.5}, 0.7, white.Alpha(0.5))
	}
	// The slats move as far as the parcel does.
	offset := math.Mod(n.x, beltPitch)
	if offset < 0 {
		offset += beltPitch
	}
	// The dark of the gaps between the slats, which the slats lie on.
	s.face(shade(mix(cs.SurfaceContainerHigh, cs.Outline, 0.3), 0.1), 4, cam.at(from, 0.195, 0.54), cam.at(to, 0.195, 0.54), cam.at(from, 0.195, -0.54))
	slat := mix(cs.SurfaceContainerHigh, cs.Surface, 0.3)
	for x := from + offset; x < to-0.05; x += beltPitch {
		s.face(slat, 3, cam.at(x, 0.2, 0.54), cam.at(math.Min(x+0.25, to), 0.2, 0.54), cam.at(x, 0.2, -0.54))
	}
	rail := mix(cs.OutlineVariant, cs.Outline, 0.35)
	for _, z := range [2]float64{-0.65, 0.65} {
		s.slab(slab{solid: solid{x: mid, y: 0.12, z: z, w: to - from + 0.25, h: 0.1, d: 0.08, colour: rail, radius: 5}, front: gloss{0.25, 0.15}, top: gloss{0.3, 0}})
	}
	s.rollers()
	s.sheen()
}

// rollers are the drums at the ends of the belt, which turn as far as the belt goes.
func (s *conveyorPainter) rollers() {
	if !detail("rollers") {
		return
	}
	cs, cam := s.cs, s.cam
	n := &s.st.n
	for i, x := range [2]float64{s.lay.from - 0.01, s.lay.to + 0.07} {
		at := cam.at(x, 0.11, -0.7)
		r := cam.scale * 0.2
		s.dot(point{at.x, at.y + 2}, r*1.05, black.Alpha(0.22))
		s.p.FillGradient(ui.Rect{X: at.x - r, Y: at.y - r, W: 2 * r, H: 2 * r}, ui.LinearGradient{From: mix(cs.SurfaceContainerHighest, white, 0.25), To: mix(cs.SurfaceContainerHigh, black, 0.2), Angle: 160}, r)
		angle := n.x * 3.4 * (1 - 2*float64(i%2)*0)
		for k := range 6 {
			a := angle + float64(k)*math.Pi/3
			sn, cn := math.Sincos(a)
			s.dot(point{at.x + float32(cn)*r*0.62, at.y + float32(sn)*r*0.62}, r*0.13, cs.Outline.Alpha(0.6))
		}
		s.dot(at, r*0.22, cs.Outline.Alpha(0.9))
		s.dot(point{at.x - r*0.08, at.y - r*0.1}, r*0.08, white.Alpha(0.7))
	}
}

// The edge of the side of the belt, where it catches the light, is edgeWidth dp thick and is drawn in pieces of edgePiece dp: a bar
// that is turned is painted over every pixel of the box that holds it, so that one that slants across the belt (900 by 150 px at the
// width of a desktop) was a fifth of a frame, and a piece of 56 dp holds little more than it covers.
const (
	edgeWidth = 1.3
	edgePiece = 56
)

// sheen is the light that slides along the belt as it is awake: a pane of light on its slats, which is not there where the picture
// rests, and the edge of its side, which catches the light always.
func (s *conveyorPainter) sheen() {
	if !detail("sheen") {
		return
	}
	cam, from, to := s.cam, s.lay.from, s.lay.to
	n := &s.st.n
	left, right := cam.at(from+0.05, 0.19, -0.645), cam.at(to, 0.19, -0.645)
	dx, dy := right.x-left.x, right.y-left.y
	span := float32(math.Hypot(float64(dx), float64(dy)))
	pieces := max(int(math.Ceil(float64(span/edgePiece))), 1)
	angle, step := math.Atan2(float64(dy), float64(dx)), span/float32(pieces)
	for i := range pieces {
		// The pieces meet end to end, which shows no joint in a colour that is not opaque, as a bar has square ends for.
		t := (float32(i) + 0.5) / float32(pieces)
		s.rotFill(ui.Rect{X: left.x + dx*t - step/2, Y: left.y + dy*t - edgeWidth/2, W: step, H: edgeWidth}, angle, 0, white.Alpha(0.34))
	}
	if n.e <= 0.01 {
		return
	}
	// The pane crosses the belt at a pace that does not depend on how long it is: a cycle is as long as the belt takes to cross at
	// 0.16 of 8.8 units a phase.
	length := to - from - 0.5
	u := fract(n.ph * 0.16 * 8.8 / length)
	x := from + 0.35 + u*length
	a := float32(n.e * 0.2 * hump(u, 0, 1))
	w := 0.5
	s.face(s.warm().Alpha(a), 6, cam.at(x, 0.205, 0.54), cam.at(x+w, 0.205, 0.54), cam.at(x-0.3, 0.205, -0.54))
}

// decals are the large soft shapes on the wall, the shapes of Material 3 Expressive as the decoration of the room, in the colours of
// the theme: each is at a depth of its own, so that the view turns past them at a speed of its own and the pointer leans them away,
// and each sways a little as the picture is awake.
var decals = [5]struct {
	fx, fy, size, turn, depth float64
	cubics                    func() []shapes.Cubic
}{
	{0.05, 0.38, 124, 0.3, 0.9, func() []shapes.Cubic { return shapes.ShapeCookie12.Cubics }},
	{0.93, 0.3, 104, 0.1, 1.25, func() []shapes.Cubic { return shapes.ShapeSunny.Cubics }},
	{0.23, 0.78, 66, 0.5, 0.7, func() []shapes.Cubic { return shapes.ShapeClover4.Cubics }},
	{0.82, 0.76, 78, 0.2, 0.6, func() []shapes.Cubic { return shapes.ShapeSoftBurst.Cubics }},
	{0.6, 0.16, 54, 0, 1.5, func() []shapes.Cubic { return shapes.ShapeCircle.Cubics }},
}

func (s *conveyorPainter) decals(horizon float32) {
	if !detail("decals") {
		return
	}
	cs, r := s.cs, s.r
	n := &s.st.n
	size := float32(min(max(float64(r.W)/900, 0.5), 1))
	colour := mix(cs.PrimaryContainer, cs.SurfaceContainerHigh, 0.55).Alpha(0.3)
	for i, d := range decals {
		at := point{r.X + r.W*float32(d.fx) + s.parallax(d.depth), r.Y + (horizon-r.Y)*float32(d.fy)}
		at.y += float32(-(float64(n.gaze.y)-float64(horizon)/2)*0.03*d.depth*n.pres) + float32(swing(n.ph, 0.07+0.02*float64(i), float64(i)/5)*3*n.e)
		box := ui.Rect{X: at.x - float32(d.size)*size/2, Y: at.y - float32(d.size)*size/2, W: float32(d.size) * size, H: float32(d.size) * size}
		// The shapes on the wall swell a little with the light of the room where a version landed: on a transform, which takes no
		// new mask of the glyph atlas for each size on the way.
		swell := float32(1 + 0.07*n.flash)
		if !maskless(s.p) {
			kit.AppendShape(&s.st.scrap, d.cubics(), box, d.turn, 1)
			s.top, s.bot = colour, colour
			if swell > 1.001 {
				s.p.Transform(ui.Scaling(swell, swell).Around(at.x, at.y), s.shapeRun)
			} else {
				s.shapeRun()
			}
			continue
		}
		box = ui.Rect{X: at.x - box.W*swell/2, Y: at.y - box.H*swell/2, W: box.W * swell, H: box.H * swell}
		// Where the large things take no masks, the shape is rounded squares that are turned into it, in the colour that the
		// decal has over the wall, which is opaque so that where two meet they are one.
		s.decalOf(i, box, wallAt(s, at.y, horizon), colour)
	}
}

// wallAt is the colour of the wall at height y, as backdrop paints it, with a decal of the colour over it.
func wallAt(s *conveyorPainter, y, horizon float32) style.Color {
	cs, r := s.cs, s.r
	t := min(max((y-r.Y)/max(horizon-r.Y, 1), 0), 1)
	return mix(shade(cs.SurfaceContainerLow, 0.07), mix(cs.SurfaceContainerLow, cs.SurfaceContainerHigh, 0.35), t)
}

// decalOf draws decal i in box with what takes no mask: the cookie and the burst are squares turned about their middle, the sun two
// of them, the clover four discs and the last a disc, in a colour that is the wall's with colour over it.
func (s *conveyorPainter) decalOf(i int, box ui.Rect, wall, colour style.Color) {
	d := decals[i]
	fill := mix(wall, colour.Alpha(1), float32(colour.A)/255)
	side := box.W
	square := func(k float32, angle float64, round float32) {
		w := side * k
		s.rotFill(ui.Rect{X: box.X + (side-w)/2, Y: box.Y + (side-w)/2, W: w, H: w}, angle, w*round, fill)
	}
	switch i {
	case 0:
		for k := range 3 {
			square(0.74, d.turn+float64(k)*math.Pi/6, 0.3)
		}
	case 1:
		square(0.72, d.turn, 0.22)
		square(0.72, d.turn+math.Pi/4, 0.22)
	case 2:
		for _, at := range [4][2]float32{{0.3, 0}, {-0.3, 0}, {0, 0.3}, {0, -0.3}} {
			r := side * 0.27
			s.dot(point{box.X + side/2 + at[0]*side, box.Y + side/2 + at[1]*side}, r, fill)
		}
	case 3:
		for k := range 3 {
			square(0.7, d.turn+float64(k)*math.Pi/6, 0.4)
		}
	default:
		s.dot(point{box.X + side/2, box.Y + side/2}, side*0.46, fill)
	}
}
