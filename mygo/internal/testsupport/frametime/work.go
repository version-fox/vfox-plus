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

package frametime

// The work of the processor that a machine is measured by (Measure, CPUReference): a shape of the avatars, turned and swelling as one
// that breathes does, drawn into a path CPURounds times. It is the arithmetic of kit.BreathPath at the most of its energy, written out
// here: the package imports no kit, whose own tests import it, and a yardstick is kept as it was when the machine of the budgets was
// measured with it, and does not move with the code that it is measured against.

import (
	"math"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// drawingWork returns one try of the work, with a path that it keeps: the shape is that of the avatar of "java" (kit.DecorativeShape),
// turned a little further at each step and breathing a little further on.
func drawingWork() func() {
	cubics := shapes.ShapeCookie4.Cubics
	box := ui.Rect{W: 100, H: 100}
	var path ui.Path
	return func() {
		for i := range CPURounds {
			turnAndSwell(&path, cubics, box, float64(i)*0.01, float64(i)*0.03)
		}
	}
}

// turnAndSwell draws into dst, which it resets, the shape of cubics that is turned by rotation radians and breathes as it does phase
// seconds after the start: it swells by up to 6 % and drifts by up to 3°, on the four movers of the breath.
func turnAndSwell(dst *ui.Path, cubics []shapes.Cubic, r ui.Rect, rotation, phase float64) {
	swell := 0.5 + 0.5*(0.78*math.Sin(2*math.Pi*phase/3.6)+0.22*math.Sin(2*math.Pi*phase/1.37+1.1))
	drift := 0.7*math.Sin(2*math.Pi*phase/5.3+0.8) + 0.3*math.Sin(2*math.Pi*phase/2.1)
	dst.Reset()
	side := float64(min(r.W, r.H)) * (1 + 0.06*swell)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	sin, cos := math.Sincos(rotation + 3*math.Pi/180*drift)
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
	dst.Close()
}
