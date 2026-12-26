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
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// breathGolden are the numbers that Breath gives, which the web interface gives too: the same table is in mygo/web/src/motion.test.ts,
// and the two files are changed together or not at all (a shape that breathes on the desktop and on the web is the same shape).
var breathGolden = []struct{ energy, phase, scale, turn float64 }{
	{1, 0, 1.035881968576406, 0.026292473960408},
	{1, 0.5, 1.046282723468086, 0.051736567684772},
	{1, 1.37, 1.051840730201868, 0.011252619677173},
	{1, 2.9, 1.014384236767035, -0.021919874570766},
	{1, 5.3, 1.035852223054154, 0.023951323517941},
	{1, 6, 1.007513680856231, 0.024307033790339},
	{1, 12.345, 1.046147803739770, -0.000977151821180},
	{0.5, 0.5, 1.023141361734043, 0.025868283842386},
	{0.25, 2.9, 1.003596059191759, -0.005479968642691},
	{0.5, 100.25, 1.008082591356486, -0.003005369351467},
	{0.75, 3.14159, 1.010891879669054, -0.026708103683245},
	{1, 0.9, 1.047656884154908, 0.041871678743438},
	{1, 1.8, 1.030458317616376, -0.004723686910341},
}

// A shape that is not awake is exactly the shape that was drawn, whatever time it is, and whatever the number of its energy is, if it
// is no energy at all.
func TestBreathAtNoEnergyIsExactlyTheShapeThatWasDrawn(t *testing.T) {
	for _, energy := range []float64{0, -0, -1, -1e-300, math.NaN(), math.Inf(-1)} {
		for phase := -10.0; phase < 700; phase += 0.37 {
			if scale, turn := Breath(energy, phase); scale != 1 || turn != 0 || math.Signbit(turn) {
				t.Fatalf("Breath(%v, %v) = (%v, %v), want exactly (1, 0)", energy, phase, scale, turn)
			}
		}
	}
}

// It swells by 6 % at the most and never gets smaller, turns by 3° at the most to either side, and grows in step with its energy; an
// energy past 1 is 1.
func TestBreathStaysWithinItsBoundsAndGrowsWithItsEnergy(t *testing.T) {
	if BreathScale != 0.06 || BreathTurn != 3*math.Pi/180 {
		t.Errorf("the breath is %v of the size and %v rad of turn, the design system says 6 %% and 3°", BreathScale, BreathTurn)
	}
	var largest, smallest, left, right = 0.0, math.Inf(1), 0.0, 0.0
	for phase := 0.0; phase < 600; phase += 0.001 {
		scale, turn := Breath(1, phase)
		largest, smallest = max(largest, scale), min(smallest, scale)
		left, right = min(left, turn), max(right, turn)
		if scale < 1 || scale > 1+BreathScale+1e-12 || math.Abs(turn) > BreathTurn+1e-12 {
			t.Fatalf("Breath(1, %v) = (%v, %v), outside 1 to %v and ±%v", phase, scale, turn, 1+BreathScale, BreathTurn)
		}
	}
	// It reaches nearly all of its range, in the swell and in the turn, as it is a breath and not a tremble.
	if largest < 1+BreathScale*0.99 || smallest > 1.001 || left > -BreathTurn*0.95 || right < BreathTurn*0.95 {
		t.Errorf("the breath goes from %v to %v and from %v to %v: it does not use its range", smallest, largest, left, right)
	}
	for _, phase := range []float64{0.5, 2.9, 17.31, 250.7} {
		fullScale, fullTurn := Breath(1, phase)
		for _, energy := range []float64{0.1, 0.25, 0.5, 0.9} {
			scale, turn := Breath(energy, phase)
			if math.Abs(scale-1-(fullScale-1)*energy) > 1e-12 || math.Abs(turn-fullTurn*energy) > 1e-12 {
				t.Errorf("Breath(%v, %v) = (%v, %v), want %v of (%v, %v)", energy, phase, scale, turn, energy, fullScale, fullTurn)
			}
		}
		if scale, turn := Breath(7, phase); scale != fullScale || turn != fullTurn {
			t.Errorf("Breath(7, %v) = (%v, %v), an energy past 1 is 1: (%v, %v)", phase, scale, turn, fullScale, fullTurn)
		}
	}
}

// It is a breath: a smooth wave of the time, whose steps of a millisecond are small, with no jump where a period begins.
func TestBreathIsSmoothInTime(t *testing.T) {
	// The fastest that it goes: the swell and its flutter at their fastest, 6 % of half of their rates.
	fastest := BreathScale * 0.5 * (0.78*2*math.Pi/swellPeriod + 0.22*2*math.Pi/flutterPeriod)
	fastestTurn := BreathTurn * (0.7*2*math.Pi/driftPeriod + 0.3*2*math.Pi/wobblePeriod)
	prevScale, prevTurn := Breath(1, 0)
	for phase := 0.001; phase < 120; phase += 0.001 {
		scale, turn := Breath(1, phase)
		if math.Abs(scale-prevScale) > fastest*0.001*1.01 || math.Abs(turn-prevTurn) > fastestTurn*0.001*1.01 {
			t.Fatalf("at %v s the breath jumps by (%v, %v) in a millisecond", phase, scale-prevScale, turn-prevTurn)
		}
		prevScale, prevTurn = scale, turn
	}
}

// Both numbers are the same on the desktop and on the web.
func TestBreathGivesTheNumbersThatTheWebInterfaceGives(t *testing.T) {
	for _, g := range breathGolden {
		scale, turn := Breath(g.energy, g.phase)
		if math.Abs(scale-g.scale) > 1e-12 || math.Abs(turn-g.turn) > 1e-12 {
			t.Errorf("Breath(%v, %v) = (%.15f, %.15f), want (%.15f, %.15f)", g.energy, g.phase, scale, turn, g.scale, g.turn)
		}
	}
}

// The phase of a shape is from its own number, within the period that matters (6 s is a common multiple of the two slowest waves), and
// the phases of different numbers differ.
func TestBreathPhasesPutNeighboursOutOfStep(t *testing.T) {
	seen := map[float64]bool{}
	for seed := uint32(0); seed < 1000; seed++ {
		phase := BreathPhase(seed * 2654435761)
		if phase < 0 || phase >= 6 {
			t.Fatalf("the phase of seed %d is %v, outside 0 to 6", seed, phase)
		}
		seen[phase] = true
	}
	if len(seen) < 500 {
		t.Errorf("1000 seeds make only %d phases", len(seen))
	}
	if BreathPhase(0) != 0 || BreathPhase(5999) != 5.999 || BreathPhase(6000) != 0 {
		t.Errorf("the phases of 0, 5999 and 6000 are %v, %v and %v", BreathPhase(0), BreathPhase(5999), BreathPhase(6000))
	}
}

// A path that breathes at no energy is the path that ShapePath draws; at full energy it is larger than it by the scale of the breath, turned
// by its turn, and it is drawn into the path that it was given, which it empties, without making another.
func TestBreathPathIsTheShapePathAtRestAndGrowsAsItBreathes(t *testing.T) {
	cubics := shapes.ShapeCookie9.Cubics
	box := ui.Rect{X: 10, Y: 20, W: 96, H: 80}
	want := ShapePath(cubics, box, 0.3)
	var got ui.Path
	BreathPath(&got, cubics, box, 0.3, 0, 1.7)
	if got.Bounds() != want.Bounds() {
		t.Fatalf("at rest the bounds are %v, want those of ShapePath, %v", got.Bounds(), want.Bounds())
	}
	for y := float32(0); y < 120; y += 1.5 {
		for x := float32(0); x < 120; x += 1.5 {
			if got.Contains(x, y) != want.Contains(x, y) {
				t.Fatalf("at rest the path differs from that of ShapePath at (%v, %v)", x, y)
			}
		}
	}
	// With a turn of 0 the bounds scale about the centre of the box: a breath at its largest is 6 % larger, and one at its smallest is the shape.
	swell, _ := Breath(1, 0.5)
	var swelled ui.Path
	AppendShape(&swelled, cubics, box, 0.3, swell)
	bigger, bounds := swelled.Bounds(), want.Bounds()
	if bigger.W <= bounds.W || bigger.H <= bounds.H {
		t.Errorf("the shape does not swell: %v after %v", bigger, bounds)
	}
	if got, want := float64(bigger.W/bounds.W), swell; math.Abs(got-want) > 0.002 {
		t.Errorf("the shape is %v times as wide at a scale of %v", got, want)
	}
	cx, cy := bounds.X+bounds.W/2, bounds.Y+bounds.H/2
	if math.Abs(float64(bigger.X+bigger.W/2-cx)) > 0.5 || math.Abs(float64(bigger.Y+bigger.H/2-cy)) > 0.5 {
		t.Errorf("the shape swells about %v, %v, not about the centre of the box, %v, %v", bigger.X+bigger.W/2, bigger.Y+bigger.H/2, cx, cy)
	}
	// What a picture does in every frame costs nothing in memory: the path keeps its storage.
	if allocs := testing.AllocsPerRun(50, func() { BreathPath(&got, cubics, box, 0.3, 1, 2.2) }); allocs != 0 {
		t.Errorf("a shape that breathes allocates %v times per frame, none is allowed", allocs)
	}
}
