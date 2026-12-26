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

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The breath of an expressive shape (docs/en/dev/design-system.md#the-primitives-of-motion): a shape that is awake swells by a few
// per cent and drifts by a few degrees, and one that rests is exactly the shape that was drawn. It is a function of two plain
// numbers, how awake the shape is (0 to 1) and a time in seconds, so that a picture, an avatar and the web interface (breath of
// mygo/web/src/motion.ts, which a test holds to the same numbers) draw the same.

const (
	// BreathScale is how much larger than itself a shape that breathes gets at the most: 6 %. It never gets smaller.
	BreathScale = 0.06
	// BreathTurn is how far, in radians, it drifts to either side of the way it was drawn: 3°.
	BreathTurn = 3 * math.Pi / 180
)

// The periods in seconds of the four movers of the breath. None is a multiple of another, so that the breath of a shape does not
// come back to the same pose for a long time: the swell is a slow wave with a quick one on it, the drift two others.
const (
	swellPeriod   = 3.6
	flutterPeriod = 1.37
	driftPeriod   = 5.3
	wobblePeriod  = 2.1
)

// Breath returns how large and how turned a shape that breathes is, as the ratio of its size, from 1 to 1+BreathScale, and the
// angle in radians that it is turned by, from -BreathTurn to BreathTurn, at a time of phase seconds, with energy from 0 to 1 of
// how awake it is: the awake clock gives the energy (it eases to 0 after the last touch), and the shape a phase of its own
// (BreathPhase), so that neighbours are not in step. At energy 0 it is exactly (1, 0), whatever the phase is: a shape at rest
// is the shape that was drawn. An energy outside 0 to 1 is taken as the nearest of them.
func Breath(energy, phase float64) (scale, turn float64) {
	e := min(max(energy, 0), 1)
	if !(e > 0) { // Also an energy that is not a number.
		return 1, 0
	}
	swell := 0.5 + 0.5*(0.78*math.Sin(2*math.Pi*phase/swellPeriod)+0.22*math.Sin(2*math.Pi*phase/flutterPeriod+1.1))
	drift := 0.7*math.Sin(2*math.Pi*phase/driftPeriod+0.8) + 0.3*math.Sin(2*math.Pi*phase/wobblePeriod)
	return 1 + BreathScale*e*swell, BreathTurn * e * drift
}

// BreathPhase is the time in seconds, from 0 to 6, that a shape is ahead of the clock by, from a number that is its own (a
// hash of its name: StableHash): shapes that breathe at once are not in step.
func BreathPhase(seed uint32) float64 { return float64(seed%6000) / 1000 }

// AppendShape adds the path of a shape of the shape library to dst, which it resets and returns, for a picture that draws a shape
// in each frame and keeps the path between them: ShapePath makes a new one. The shape fills the unit square of its polygon, which
// is put at the centre of r with scale times the length of its shorter side, and turned by rotation radians.
func AppendShape(dst *ui.Path, cubics []shapes.Cubic, r ui.Rect, rotation, scale float64) *ui.Path {
	dst.Reset()
	// The same arithmetic as ShapePath, so that a scale of 1 draws the very path that it does.
	side := float64(min(r.W, r.H)) * scale
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	sin, cos := math.Sincos(rotation)
	at := func(x, y float64) (float32, float32) {
		x, y = (x-0.5)*side, (y-0.5)*side
		return cx + float32(x*cos-y*sin), cy + float32(x*sin+y*cos)
	}
	for i, cubic := range cubics {
		if i == 0 {
			dst.MoveTo(at(cubic[0], cubic[1]))
		}
		x1, y1 := at(cubic[2], cubic[3])
		x2, y2 := at(cubic[4], cubic[5])
		x3, y3 := at(cubic[6], cubic[7])
		dst.CubeTo(x1, y1, x2, y2, x3, y3)
	}
	return dst.Close()
}

// BreathPath is ShapePath of a shape that breathes: AppendShape with the scale and the turn that Breath gives, added to the
// rotation that the shape has. At energy 0 it is the path of ShapePath. dst is reset and returned, as AppendShape does.
func BreathPath(dst *ui.Path, cubics []shapes.Cubic, r ui.Rect, rotation, energy, phase float64) *ui.Path {
	scale, turn := Breath(energy, phase)
	return AppendShape(dst, cubics, r, rotation+turn, scale)
}
