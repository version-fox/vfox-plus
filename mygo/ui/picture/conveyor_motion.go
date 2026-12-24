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

// The numbers that the conveyor moves by. What it does by itself is a function of the energy and the phase of its clock
// (kit.Awake), the same functions in the web interface (mygo/web/src/conveyor-motion.ts, which a test holds to the numbers of
// conveyor_golden_test.go): sin(2π·phase·hertz)·amplitude·energy, so that the picture at rest is exactly the composition with
// nothing moving; what a blow starts (a stamp, a press, a part that arrives) is the answer of a spring of the theme to it, a
// function of the time since, which asks for nothing and cannot drift.

import (
	"math"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

const twoPi = 2 * math.Pi

// fract is the part of x after its point: 0 to 1.
func fract(x float64) float64 { return x - math.Floor(x) }

// hash01 is a number from 0 to 1 that i and salt make, the same in every frame and in the web interface: what each of the many
// small movers has of its own (its lane, its phase, its size).
func hash01(i int, salt uint32) float64 {
	x := uint32(i)*2654435761 ^ salt*2246822519 //nolint:gosec // i is a small index, and a hash wraps whatever it is.
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return float64(x>>8) / (1 << 24)
}

// impulse is how a spring answers a blow: it swings away, to 1 at the most, and back, and settles, as t seconds pass since the
// blow. It is the speed that the spring is given, in the unit that makes its first swing 1: a hop of 12 % of a parcel is
// 0.12·impulse(...). Before the blow it is 0, and long after it is 0 again.
func impulse(sp kit.Spring, t float64) float64 {
	if t <= 0 {
		return 0
	}
	w, z := math.Sqrt(sp.Stiffness), sp.Damping
	if z >= 1 {
		// Critically damped, or over it: t·e^(-ωt), which is at its peak at 1/ω, as it is where the damping is a little higher.
		return t * w * math.E * math.Exp(-w*t)
	}
	wd := w * math.Sqrt(1-z*z)
	peak := math.Atan(wd/(z*w)) / wd
	return math.Exp(-z*w*t) * math.Sin(wd*t) / (math.Exp(-z*w*peak) * math.Sin(wd*peak))
}

// springStep is how a spring that is driven from 0 to 1 answers, t seconds on: 0 before, 1 once it rests, and, where it bounces, a
// little over 1 on the way.
func springStep(sp kit.Spring, t float64) float64 {
	if t <= 0 {
		return 0
	}
	w, z := math.Sqrt(sp.Stiffness), sp.Damping
	if z >= 1 {
		return 1 - math.Exp(-w*t)*(1+w*t)
	}
	wd := w * math.Sqrt(1-z*z)
	return 1 - math.Exp(-z*w*t)*(math.Cos(wd*t)+z*w/wd*math.Sin(wd*t))
}

// entranceSpan is how long the room takes to come into place when its picture is first drawn, in seconds: what is not in its place
// by then is, and nothing of the entrance moves after it, so that a picture at rest is the composition whatever came before.
const entranceSpan = 1.3

// entry is how far a part that comes in delay seconds into the entrance has come into place, age seconds after the picture was
// first drawn: 0 before its turn, 1 once it has settled, and on a spring that bounces, a little over 1 on the way, as a lamp that
// flares as it is lit and a sign that overshoots its size.
func entry(sp kit.Spring, age, delay float64) float64 {
	if age >= entranceSpan {
		return 1
	}
	return springStep(sp, age-delay)
}

// entryImpulse is the answer of a spring to the blow that sets a part of the room moving as it comes in, delay seconds into the
// entrance: the swing of an arm that settles, a lamp that sways on its cord. It is 0 before its turn and once the entrance is over.
func entryImpulse(sp kit.Spring, age, delay float64) float64 {
	if age >= entranceSpan {
		return 0
	}
	return impulse(sp, age-delay)
}

// roomPulseEnd is the time after which the light of the room is back, whatever it did: what a blow made of it at the end of an
// installation is nothing then, not a small thing that is hard to see.
const roomPulseEnd = 1.6

// roomPulse is how far the light of the room has changed t seconds after a blow, from 0 to 1 and a little over: it takes a spring of
// its own (attack) to the change, holds it for hold seconds and lets it go on another (release): a swell of about half a second on
// the springs of the theme (roomSwell), or the dip of a lamp that flickers. Before the blow and after roomPulseEnd it is 0, as the
// picture at rest has no trace of it.
func roomPulse(attack, release kit.Spring, hold, t float64) float64 {
	if t <= 0 || t >= roomPulseEnd {
		return 0
	}
	return springStep(attack, t) - springStep(release, t-hold)
}

// roomSwell is the swell of the light of the room where a version lands, t seconds after it: up on the fast spring, held for 0.12 s
// and down on the slow one.
func roomSwell(motion *kit.MotionScheme, t float64) float64 {
	return roomPulse(motion.FastSpatial, motion.SlowSpatial, 0.12, t)
}

// roomFlicker is how far the lights of the room are out, from 0 to 1, t seconds after an installation failed: they go out three
// times, 0.3 s apart, each time on the fast spring both ways.
func roomFlicker(motion *kit.MotionScheme, t float64) float64 {
	dip := func(at float64) float64 { return roomPulse(motion.FastSpatial, motion.FastSpatial, 0.07, t-at) }
	return min(max(dip(0), dip(0.3), 0.8*dip(0.6)), 1)
}

// roomJolt is how far the room is shaken, in the units of a pixel at the most of 1, t seconds after an installation failed: a
// damped swing of 10 Hz that is gone in a second, a spring's answer to the blow of the machine that jams.
func roomJolt(t float64) (x, y float64) {
	if t <= 0 || t >= 1.2 {
		return 0, 0
	}
	decay := math.Exp(-5.5 * t)
	return decay * math.Sin(62*t), 0.55 * decay * math.Sin(71*t+1.3)
}

// hump rises from 0 at a to 1 at the middle of a and b and falls back to 0 at b: a pulse with soft ends.
func hump(u, a, b float64) float64 {
	if u <= a || u >= b {
		return 0
	}
	return math.Sin(math.Pi * smooth((u-a)/(b-a)))
}

// ramp goes from 0 at a to 1 at b, smoothly.
func ramp(u, a, b float64) float64 { return smooth((u - a) / (b - a)) }

// blink is how bright a lamp that blinks in a code is, from 0 to 1, at phase u of its cycle: short, short, long.
func blink(u float64) float64 {
	return max(hump(u, 0.02, 0.12), hump(u, 0.17, 0.27), hump(u, 0.34, 0.66))
}

// swing is a mover of its own: sin(2π·(phase·hertz + offset)), which is the amplitude by the energy where it is scaled.
func swing(phase, hertz, offset float64) float64 { return math.Sin(twoPi * (phase*hertz + offset)) }

// lerpf is the value between a and b, with t from 0 (a) to 1 (b).
func lerpf(a, b, t float64) float64 { return a + (b-a)*t }

// mixf is mix for the numbers of a motion.
func mixf(a, b float32, t float32) float32 { return a + (b-a)*t }

// detailOff is set by the tests that take the details of the scene one at a time: it says which are not drawn. It is nil where the
// picture is shown.
var detailOff func(name string) bool

// detail says whether the detail of the scene that is called name is drawn. The details are the things that the scene does by
// itself or at a touch, each on a beat of its own: the motes in the light, the sway of the decals on the wall, the glint that
// slides along the belt, the turn of the rollers and of the gears, the blink of the lamps, the breath of the light over a station,
// the glass that sweeps, the bits that fall into the funnel and the steam over it, the stamp with its scan and its sparks, the hook
// that unpacks and the dust over the box, the parcels that wait in their tray, the glints on the shelf, the helper, the smoke of the
// bin, the confetti, the ripple of a press and the light of the pointer.
func detail(name string) bool { return detailOff == nil || !detailOff(name) }
