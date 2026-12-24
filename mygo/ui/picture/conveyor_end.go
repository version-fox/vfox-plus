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

// What the end of an installation makes of the whole room, which is as loud where it failed as where it landed, in a way that
// reads without a colour: where a version landed the light of the room swells and a burst of confetti goes up from the shelf, with
// a shower from the ceiling where the picture is wide; where one failed the room is jolted, its lamps go out three times, and the
// station that jammed throws sparks and flashes red. Each is a function of the time since the end (conveyorState prepares the
// numbers), which asks for nothing and is nothing a second and a half later, as the picture at rest has no trace of it.

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// conveyorConfettiTime is how long the confetti of a version that landed is in the air.
const conveyorConfettiTime = 1800 * time.Millisecond

// roomLight is the light of the whole room as it changes with the end of an installation: over the room, which it lights or
// darkens as far as the swell or the flicker goes. It lies over the room and under what the end throws, so that the confetti and
// the sparks stay as bright as they are, and under the signs and the names, which are drawn after it.
func (s *conveyorPainter) roomLight() {
	if !detail("flash") {
		return
	}
	cs, p, r := s.cs, s.p, s.r
	n := &s.st.n
	switch {
	case n.flash > 0.001:
		// A swell of light: white and warm in a dark room, which it shows on, and the green of what landed in a light one.
		light, strength := mix(s.warm(), white, 0.5), float32(0.22)
		if !s.theme.Dark {
			light, strength = mix(cs.TertiaryContainer, white, 0.35), 0.3
		}
		p.Fill(r, light.Alpha(strength*float32(n.flash)), 0)
	case n.dip > 0.001:
		// The lamps go out: the room darkens, and the red of the alarm is in what is left.
		p.Fill(r, black.Alpha(0.34*float32(n.dip)), 0)
		p.Fill(r, cs.ErrorContainer.Alpha(0.2*float32(n.dip)), 0)
	}
}

// confetti bursts over the shelf when a version lands: pieces of a few shapes, each thrown at its own speed, spinning and falling,
// and, where the picture is wide, more of them and larger, with a shower from the ceiling over the whole room.
func (s *conveyorPainter) confetti() {
	if !detail("confetti") {
		return
	}
	f, cs, cam := s.f, s.cs, s.cam
	since := elapsed(s.now, f.ended)
	if f.still || !f.done || since >= conveyorConfettiTime {
		return
	}
	t := float64(since) / float64(time.Second)
	wide := s.wide()
	colours := [5]style.Color{cs.Primary, cs.PrimaryFixedDim, cs.Tertiary, cs.Secondary, cs.TertiaryContainer}
	outlines := [3][]shapes.Cubic{shapes.ShapeCookie9.Cubics, shapes.ShapeClover4.Cubics, shapes.ShapeSunny.Cubics}
	random := seeded(f.parcel.Task)
	// The first 22 pieces are the same wherever the picture is, and the pieces that a wide picture has more are thrown after them.
	count, grow, reach := 22+int(34*wide), float32(1+0.45*wide), 1+0.4*wide
	for i := range count {
		angle, speed := random()*math.Pi*2, 0.8+random()*1.8
		vy := 1.2 + random()*1.9
		x := s.lay.shelf() + math.Cos(angle)*speed*0.7*t*reach
		y := 1.35 + vy*t - 2.1*t*t
		z := -0.1 + math.Sin(angle)*speed*0.5*t
		size := float32(0.12+random()*0.1) * cam.scale * grow
		at := cam.at(x, y, z)
		colour := colours[i%len(colours)].Alpha(float32(clamp01((1.7 - t) * 1.6)))
		s.shape(outlines[i%len(outlines)], at, size, t*5+angle, colour)
	}
	s.shower(t, wide, colours)
}

// shower is the confetti that falls from the ceiling of a wide room, across the whole of it, each piece a little turning board of a
// colour that falls on its own beat after the burst has begun.
func (s *conveyorPainter) shower(t, wide float64, colours [5]style.Color) {
	if wide < 0.25 {
		return
	}
	r := s.r
	for i := range int(30 * wide) {
		u := (t - 0.05 - 0.55*hash01(i, 101)) / 1.15
		if u <= 0 || u >= 1 {
			continue
		}
		x := r.X + r.W*float32(0.04+0.92*hash01(i, 102)) + float32(math.Sin(t*3+hash01(i, 103)*6)*10)
		y := r.Y - 8 + float32(0.5*u*u+0.5*u)*r.H*0.95
		size := float32(3+3*hash01(i, 104)) * float32(1+0.3*wide)
		angle := t*(3+4*hash01(i, 105)) + hash01(i, 106)*6
		a := float32(min(u*8, 1) * (1 - u*u))
		s.rotFill(ui.Rect{X: x - size, Y: y - size*0.6, W: 2 * size, H: 1.2 * size}, angle, size*0.3, colours[i%len(colours)].Alpha(a))
	}
}

// alarm is what the station that jammed makes as the installation fails: sparks thrown from the parcel, which the weight draws
// back, and the red of its lamp, which swells and goes out as it pulses.
func (s *conveyorPainter) alarm() {
	if !detail("alarm") {
		return
	}
	f, cs, cam := s.f, s.cs, s.cam
	n := &s.st.n
	if f.still || !f.failed || n.tEnded >= 1.3 {
		return
	}
	t := n.tEnded
	x := s.lay.station(min(f.station, 3))
	// The lamp of the station: a red halo that pulses on its own beat as it fades.
	lamp := cam.at(x+0.72, headY+0.3, 0.86)
	beat := 0.5 + 0.5*math.Sin(t*16)
	fade := math.Exp(-t * 2.4)
	s.glow(lamp, float32(44+34*beat*fade), cs.Error.Alpha(float32(0.75*fade*(0.45+0.55*beat))))
	// The sparks: each thrown up at its own angle and speed, and drawn down by its weight.
	random := seeded(f.parcel.Task + 7)
	for range 16 {
		angle := math.Pi * (0.12 + 0.76*random())
		speed, life := 1.3+random()*2.4, 0.45+random()*0.5
		if t > life {
			continue
		}
		at := cam.at(x+math.Cos(angle)*speed*t, 1.0+math.Sin(angle)*speed*t-2.6*t*t, 0.1)
		left := float32(1 - t/life)
		s.dot(at, 1.5+1.7*left, mix(cs.Error, white, 0.55).Alpha(left))
		s.glow(at, 10, cs.Error.Alpha(0.5*left))
	}
}
