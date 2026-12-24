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

// The room around the belt of a wide picture: what hangs and stands in the space that the width gives it between the stations and
// at its two ends, which a narrow picture has no room for. Lamps hang from the ceiling on cords, lit as the picture rests; a hatch
// with a curtain of strips is in the wall behind the tray, with crates by it, and crates stand by the shelf; a rail runs along the
// wall and tape along the floor. None of it says anything of the installation: it is the room, still at rest, and what hangs in it
// sways as far as the picture is awake and the pointer lets it. Each piece is drawn where its whole width is in the picture.

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// pendantGap is how far apart two landmarks of the belt are, in units, at the least, for a lamp to hang between them: closer, it
// would hang over the signs and the names of the stations.
const pendantGap = 3.0

// landmarks are what the lamps of the ceiling hang between: the tray, the four stations and the middle of the shelf.
func (s *conveyorPainter) landmarks() [6]float64 {
	l := s.lay
	return [6]float64{l.queue(), l.station(0), l.station(1), l.station(2), l.station(3), l.shelf() + float64(l.bays)*bayPitch/2}
}

// lampLight is how bright a lamp of the ceiling shines, from 0 to 1.4: it shines as the picture rests, breathes a little as it is
// awake, surges as a version lands and goes out as an installation fails.
func (s *conveyorPainter) lampLight(i int) float64 {
	n := &s.st.n
	light := max(0.9+0.1*swing(n.ph, 0.5+0.1*hash01(i, 94), hash01(i, 95))*n.e+0.5*n.flash-0.95*n.dip, 0.02)
	// They are lit one after the other, from the left, as the room comes in.
	return light * entry(s.theme.Motion.FastSpatial, n.age, 0.1+0.09*float64(i))
}

// pendants are the lamps that hang from the ceiling on cords between the stations, where there is room for them.
func (s *conveyorPainter) pendants() {
	if !detail("pendants") {
		return
	}
	marks := s.landmarks()
	for i := range marks[:5] {
		if marks[i+1]-marks[i] >= pendantGap {
			s.pendant(i, (marks[i]+marks[i+1])/2)
		}
	}
}

// pendant is lamp i, hung at x along the belt: its cord, which sways as the picture is awake and which the pointer pushes aside, its
// shade, and the light that it gives the wall.
func (s *conveyorPainter) pendant(i int, x float64) {
	cs, cam, r, p := s.cs, s.cam, s.r, s.p
	n := &s.st.n
	top := point{cam.at(x, 0, wallZ-0.9).x, r.Y - 2}
	length := r.H * float32(0.1+0.07*hash01(i, 91))
	sway := float32(swing(n.ph, 0.21+0.03*hash01(i, 92), hash01(i, 93))) * length * 0.1 * float32(n.e)
	// A lamp is set swinging as it is lit, and settles on its cord.
	sway += float32(entryImpulse(s.theme.Motion.SlowSpatial, n.age, 0.1+0.09*float64(i))) * length * 0.14
	at := s.repel(point{top.x + sway, r.Y + length}, 80, 16)
	if at.x < r.X+20 || at.x > r.X+r.W-20 {
		return
	}
	level := float32(s.lampLight(i))
	light := mix(s.warm(), cs.PrimaryFixedDim, 0.45)
	// The light that it gives the wall: a halo, and a column of light under it that fades out to its sides and down.
	s.glow(point{at.x, at.y + 8}, 54, light.Alpha(0.66*level))
	column := r.H * 0.3
	s.soft(ui.Rect{X: at.x - 9, Y: at.y + 8, W: 18, H: column}, light.Alpha(0.12*level), 26, 7)
	// The cord, the shade that is lit from under it, and the bulb.
	body := mix(cs.OutlineVariant, cs.SurfaceContainerHighest, 0.3)
	s.line(top, point{at.x, at.y - 1}, 1.3, cs.Outline.Alpha(0.6))
	shadeBox := ui.Rect{X: at.x - 13, Y: at.y - 3, W: 26, H: 14}
	p.FillGradient(shadeBox, ui.LinearGradient{From: mix(body, white, 0.35), To: shade(body, 0.12), Angle: 180}, 7)
	s.dot(point{at.x, at.y + 11}, 4.6, mix(light, white, 0.7).Alpha(min(level, 1)))
	s.dot(point{at.x - 6.5, at.y + 1}, 1.4, white.Alpha(0.55))
}

// hatchRoom is how wide the hatch in the wall behind the tray is, in units, and hatchHeight how high.
const (
	hatchRoom   = 1.5
	hatchHeight = 1.9
	hatchStrips = 8
)

// hatch is the opening in the wall behind the tray, where the installations come from: a curtain of strips hangs in it, and sways
// as the picture is awake.
func (s *conveyorPainter) hatch() {
	if !detail("room") {
		return
	}
	cs, cam, r := s.cs, s.cam, s.r
	n := &s.st.n
	x := s.lay.queue() - 2.1
	left, right := cam.at(x-hatchRoom/2, floorY, wallZ-0.02), cam.at(x+hatchRoom/2, floorY, wallZ-0.02)
	if left.x < r.X+6 || right.x > r.X+r.W-6 {
		return
	}
	topL, topR := cam.at(x-hatchRoom/2, floorY+hatchHeight, wallZ-0.02), cam.at(x+hatchRoom/2, floorY+hatchHeight, wallZ-0.02)
	// The opening, with a frame of the colour of the posts, and the light of the room beyond it, which the curtain lets through.
	frame := mix(cs.OutlineVariant, cs.SurfaceContainerHighest, 0.45)
	s.face(frame, 4, point{topL.x - 5, topL.y - 5}, point{topR.x + 5, topR.y - 5}, point{left.x - 5, left.y})
	beyond := mix(s.warm(), cs.SurfaceContainerHigh, 0.5)
	s.faceFade(mix(beyond, white, 0.3), shade(beyond, 0.1), 3, topL, topR, left)
	// The strips: each on its own beat, hung from the top and swinging at the bottom.
	pitch := hatchRoom / hatchStrips
	strip := mix(cs.PrimaryContainer, cs.SurfaceContainerHighest, 0.4)
	for i := range hatchStrips {
		sway := swing(n.ph, 0.25+0.03*float64(i%3), 0.13*float64(i)) * 0.06 * n.e
		x0 := x - hatchRoom/2 + pitch*float64(i) + 0.03
		a, b := cam.at(x0, floorY+hatchHeight-0.05, wallZ-0.05), cam.at(x0+pitch*0.8, floorY+hatchHeight-0.05, wallZ-0.05)
		d := cam.at(x0+sway, floorY+0.1, wallZ-0.05)
		s.faceFade(strip.Alpha(0.62), strip.Alpha(0.34), 2, a, b, d)
	}
	// The bar that the curtain hangs from.
	s.line(point{topL.x - 1, topL.y + 2}, point{topR.x + 1, topR.y + 2}, 3, shade(frame, 0.12))
}

// crate draws a crate of the floor of the room: a box with two boards across its face.
func (s *conveyorPainter) crate(x, z, w, h, d float64, y float64) {
	cs, cam := s.cs, s.cam
	colour := mix(cs.SecondaryContainer, cs.SurfaceContainerHighest, 0.45)
	if y <= floorY+1e-6 {
		s.soft(cam.ground(x, floorY, z, w*0.62, d*0.5), black.Alpha(0.2), 8, 5)
	}
	s.slab(slab{solid: solid{x: x, y: y, z: z, w: w, h: h, d: d, colour: colour, radius: 7}, front: gloss{0.12, 0.14}, top: gloss{0.1, 0}})
	front := z - d/2
	board := shade(colour, 0.12).Alpha(0.6)
	for _, k := range [2]float64{0.3, 0.7} {
		s.line(cam.at(x-w/2+0.05, y+h*k, front), cam.at(x+w/2-0.05, y+h*k, front), 1.4, board)
	}
}

// crates are the crates by the hatch and by the shelf: three at the one, two at the other, where the picture is wide enough to show
// them.
func (s *conveyorPainter) crates() {
	if !detail("room") {
		return
	}
	cam, r := s.cam, s.r
	left := s.lay.queue() - 0.95
	end := s.lay.shelf() + float64(s.lay.bays)*bayPitch + 1.4
	if left-1.1 > cam.worldX(r.X+6, 0.3) {
		s.crate(left, 0.55, 0.9, 0.6, 0.8, floorY)
		s.crate(left-0.62, 0.15, 0.8, 0.52, 0.75, floorY)
		s.crate(left-0.3, 0.4, 0.74, 0.5, 0.7, floorY+0.6)
	}
	if end+0.7 < cam.worldX(r.X+r.W-6, 0.3) {
		s.crate(end, 0.3, 0.85, 0.56, 0.8, floorY)
		s.crate(end+0.1, 0.3, 0.7, 0.48, 0.7, floorY+0.56)
	}
}

// tape is the tape that marks the walk on the floor in front of the belt: dashes of the colour of the theme, as far as the picture
// reaches to its sides.
func (s *conveyorPainter) tape() {
	if !detail("walk") {
		return
	}
	cs, cam, r := s.cs, s.cam, s.r
	colour := cs.Tertiary.Alpha(0.3)
	first := math.Floor(cam.worldX(r.X-4, -1.85)/1.1) * 1.1
	for x := first; x < cam.worldX(r.X+r.W+4, -1.85); x += 1.1 {
		s.face(colour, 1.5, cam.at(x, floorY, -1.79), cam.at(x+0.6, floorY, -1.79), cam.at(x, floorY, -1.91))
	}
}

// rail is the rail that runs along the wall at the height of a hand: a band that is a little darker than the wall under it, with a
// line of light on its top edge, which gives the wall its height.
func (s *conveyorPainter) rail(horizon float32) {
	if !detail("walk") {
		return
	}
	cs, p, r := s.cs, s.p, s.r
	height := (horizon - r.Y) * 0.2
	p.Fill(ui.Rect{X: r.X, Y: horizon - height, W: r.W, H: height}, cs.OutlineVariant.Alpha(0.09), 0)
	p.Fill(ui.Rect{X: r.X, Y: horizon - height, W: r.W, H: 1.5}, white.Alpha(0.1), 0)
	p.Fill(ui.Rect{X: r.X, Y: horizon - height + 1.5, W: r.W, H: 2}, black.Alpha(0.05), 0)
}
