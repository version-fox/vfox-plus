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

// What moves by itself on the stage of the rhythm (rhythm.go), each mover as a function of the phase and the energy of the clock of
// the picture (docs/en/dev/design-system.md#awake-on-touch) and of what it has of its own, which comes from a hash: its swing is
// amplitude · energy · sin(2π · phase · rate + offset), so that it lies at its middle at rest, whatever the phase was that the clock
// stopped at. What the end of a piece does is a function of the time since it ended and of springs of the toolkit that are solved
// exactly (rhythmStep), so that it is over at a time that is known and rests where it began to. The web interface has the same
// functions (mygo/web/src/rhythm-motion.ts), and a table of numbers in rhythm_internal_test.go and in rhythm-motion.test.ts holds the
// two to the same values.

import (
	"math"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The rates of what moves by itself, in turns for a second of the phase of the clock. No two of the movers that have a rate of their
// own here share one, but the baton, which beats with the body of the conductor that holds it, and the movers that come from a hash (a
// bar, a mote, a lamp) each have a rate that lies within its range: so that the stage does not sway as a whole, but each part of it
// by a beat of its own.
const (
	// The conductor sways at rateSway and swells at rateSwell, which is twice as fast; its baton beats at rateBaton.
	rateSway  = 0.8
	rateSwell = 1.6
	rateBaton = 0.8
	// ratePump is that of the woofers of the speakers and rateShiver that of their tweeters, which shiver.
	ratePump   = 1.15
	rateShiver = 7.3
	// rateTwinkle is that of the motes, which twinkle: their drift has rates of their own, from rateDriftX and rateDriftY upwards by
	// rateDriftRange at the most.
	rateTwinkle    = 0.6
	rateDriftX     = 0.18
	rateDriftY     = 0.14
	rateDriftRange = 0.3
	// rateCurtain is that of the folds of the curtains, and rateSweep that of the beams of the rig, from which each lamp has its own up
	// to rateSweepRange more.
	rateCurtain    = 0.31
	rateSweep      = 0.21
	rateSweepRange = 0.16
	// padRate is how many steps of the pattern of the pads there are in a second of the phase.
	padRate = 2.4
)

// waitingGroove is how much of its groove a stage keeps while the removal at its middle only waits, as far as the picture is awake:
// nothing is played yet, so the bars, the beams, the lamps and the baton murmur, and do not dance as they do for a removal that runs.
const waitingGroove = 0.4

// turns is the sine of a number of turns, as the numbers of the web interface do it.
func turns(t float64) float32 { return float32(math.Sin(2 * math.Pi * t)) }

// rhythmStep is where a spring that is set from 0 to 1 at t = 0 is t seconds after, 0 before: the exact solution that a value that
// kit.Spring moves goes by, and that the web interface solves alike. A spring that bounces (a spatial one) goes past 1 and back.
func rhythmStep(sp kit.Spring, t float32) float32 {
	if t <= 0 {
		return 0
	}
	x, omega := float64(t), math.Sqrt(sp.Stiffness)
	if sp.Damping < 1 {
		omegaD := omega * math.Sqrt(1-sp.Damping*sp.Damping)
		return float32(1 - math.Exp(-sp.Damping*omega*x)*(math.Cos(omegaD*x)+sp.Damping*omega/omegaD*math.Sin(omegaD*x)))
	}
	return float32(1 - math.Exp(-omega*x)*(1+omega*x))
}

// The springs that the end of a piece moves on, which are those of the design system: the bars sink on the default spatial spring,
// the curtains and the conductor settle on the slow one, the lights go out on a quick spring of effects and the afterglow comes up on
// a slow one.
var (
	sinkSpring    = kit.Expressive.DefaultSpatial
	settleSpring  = kit.Expressive.SlowSpatial
	hitSpring     = kit.Expressive.FastSpatial
	lampSpring    = kit.Expressive.FastEffects
	toneSpring    = kit.Expressive.DefaultEffects
	afterglowSpec = kit.Expressive.SlowEffects
)

// rhythmBar is what one bar of the skyline has of its own, in parts of the tallest bar: how tall it lies when nothing dances, how far it
// dances at the most, where it comes to rest once a piece ended well, once it failed and once it was cancelled, the two rates and the
// phases that it dances by, and when it sinks after a piece that ended well.
type rhythmBar struct {
	// u is where it stands across the stage (0 at the left, 1 at the right) and arch how high the stage is there (1 in the middle).
	u, arch float32
	// run is its height with no dance, amp how far it dances, calm where it comes to rest after a success, stuck after a failure and
	// paused after a cancel.
	run, amp, calm, stuck, paused float32
	// jam says that it is one of the bars that stick up once the piece failed.
	jam bool
	// a and b are the two rates of its dance, in turns a second, offA, offB and offGap the phases that they and its cap start from, and
	// delay when it sinks after a success, in seconds.
	a, b, offA, offB, offGap, delay float32
}

// newRhythmBar is bar i of n: a calm low arch at rest, a dance that is the larger the nearer to the middle, and a sink that sweeps from
// the left to the right with a little chance in it.
func newRhythmBar(i, n int) rhythmBar {
	h := rhythmHash(uint32(i), 0xBA5) //nolint:gosec // A bar is one of a few hundred at the most.
	u := float32(i) / float32(max(n-1, 1))
	arch := 1 - float32(math.Pow(math.Abs(float64(2*u-1)), 1.6))
	b := rhythmBar{
		u: u, arch: arch,
		run:    0.05 + 0.06*arch + 0.03*(rhythmUnit(h, 1)-0.5),
		amp:    (0.3 + 0.66*arch) * (0.55 + 0.45*rhythmUnit(h, 2)),
		calm:   0.05 + 0.11*arch + 0.035*(rhythmUnit(h, 1)-0.5),
		a:      0.9 + 1.3*rhythmUnit(h, 3),
		b:      1.7 + 1.8*rhythmUnit(h, 4),
		offA:   rhythmUnit(h, 5),
		offB:   rhythmUnit(h, 6),
		offGap: rhythmUnit(h, 7),
		delay:  0.16 + 0.62*(0.75*u+0.25*rhythmUnit(h, 8)),
		jam:    rhythmHash(h, 9)&3 == 0,
	}
	b.stuck = 0.035 + 0.04*rhythmUnit(h, 10)
	if b.jam {
		b.stuck = 0.3 + 0.36*rhythmUnit(h, 11)
	}
	b.paused = 0.1 + 0.06*arch
	return b
}

// wave is how far through its dance the bar is at a phase, from 0 to 1.
func (b rhythmBar) wave(phase float64) float32 {
	return 0.5 + 0.5*(0.62*turns(phase*float64(b.a)+float64(b.offA))+0.38*turns(phase*float64(b.b)+float64(b.offB)))
}

// live is how tall the bar stands, in parts of the tallest, as it dances: its height with no dance, and as much of the dance as the
// picture is awake (energy, from 0 to 1).
func (b rhythmBar) live(phase float64, energy float32) float32 {
	return b.run + b.amp*energy*b.wave(phase)
}

// gap is how far above the bar its cap floats, in dp: close at rest, and bobbing as far as the picture is awake.
func (b rhythmBar) gap(phase float64, energy float32) float32 {
	return 3 + 5*energy*(0.5+0.5*turns(phase*float64(b.b)*0.7+float64(b.offGap)))
}

// rhythmLevel is how far up the ladder of lights of a lane with the seed lights, from 0 to 1, as it dances at a phase and an energy:
// a low level with no dance, and the dance of the beat on it.
func rhythmLevel(seed uint32, phase float64, energy float32) float32 {
	h := rhythmHash(seed, 0x1ADD)
	wave := 0.5 + 0.5*(0.6*turns(phase*float64(1.1+1.6*rhythmUnit(h, 1))+float64(rhythmUnit(h, 2)))+0.4*turns(phase*float64(2.3+1.9*rhythmUnit(h, 3))+float64(rhythmUnit(h, 4))))
	return 0.16 + 0.12*rhythmUnit(h, 5) + (0.52+0.32*rhythmUnit(h, 6))*energy*wave
}

// rhythmCap is how many lights above the level of a ladder its cap floats, from 1 to 3, as the picture is awake.
func rhythmCap(seed uint32, phase float64, energy float32) float32 {
	h := rhythmHash(seed, 0xCA9)
	return 1 + 2*energy*(0.5+0.5*turns(phase*float64(1.3+1.1*rhythmUnit(h, 1))+float64(rhythmUnit(h, 2))))
}

// padMask is the pattern that the pads of the main lane light by: a step of it for each 1/padRate seconds of the phase, each pad
// three steps on from the one before, so that one or two of the four are lit at each step.
var padMask = [8]uint8{1, 0, 1, 0, 1, 0, 0, 0}

// rhythmPad is how brightly pad p lights at a phase and an energy, from 0 to 1: on each of its steps of the pattern a flash that
// settles into a glow that lasts to the end of the step, none at rest.
func rhythmPad(phase float64, energy float32, p int) float32 {
	s := phase * padRate
	k := math.Floor(s)
	if padMask[(int(k)+3*p)&7] == 0 {
		return 0
	}
	return energy * (0.3 + 0.7*float32(math.Exp(float64(-3.2*float32(s-k)))))
}

// rhythmAim is the angle of lamp i of n of the rig from the upright, in radians: the fan that they stand in, and the sweep of each, by
// as much as the picture is awake.
func rhythmAim(i, n int, phase float64, energy float32) float32 {
	h := rhythmHash(uint32(i), 0x1167) //nolint:gosec // A lamp is one of a few at the most.
	splay := (float32(i) - float32(n-1)/2) * 0.04
	return splay + 0.24*energy*turns(phase*float64(rateSweep+rateSweepRange*rhythmUnit(h, 1))+float64(rhythmUnit(h, 2)))
}

// rhythmLamp is how brightly lamp i burns when it is lit, from 0.75 to 1: a breath of its own, as far as the picture is awake.
func rhythmLamp(i int, phase float64, energy float32) float32 {
	h := rhythmHash(uint32(i), 0x1167) //nolint:gosec // A lamp is one of a few at the most.
	return 0.88 + 0.12*energy*turns(phase*0.5+float64(rhythmUnit(h, 3)))
}

// rhythmFlicker is how a light that fails burns t seconds after the failure: it goes on and off by chance, ever more of the time on, and
// burns steadily from 0.9 s on. It is 1 for a light that is on and 0.3 for one that is off.
func rhythmFlicker(t float32, seed uint32) float32 {
	if t >= 0.9 {
		return 1
	}
	if t < 0 {
		return 1
	}
	step := uint32(t * 14) //nolint:gosec // t is between 0 and 0.9.
	threshold := 2 + uint32(6*t/0.9)
	if rhythmHash(seed, step)&7 < threshold {
		return 1
	}
	return 0.3
}

// rhythmFold is how far the fold k of the curtain at side side (0 or 1) sways, from -1 to 1, as the picture is awake.
func rhythmFold(phase float64, energy float32, k, side int) float32 {
	return energy * turns(phase*rateCurtain+0.19*float64(k)+0.5*float64(side))
}

// rhythmMote is one speck that drifts in the light of the stage: where it stands at rest, how large it is, and by how much it has
// drifted and twinkled at a phase and an energy.
type rhythmMote struct {
	x, y, size float32
	// dx and dy are how far it has drifted from where it stands, and twinkle how bright it is, from 0 to 1.
	dx, dy, twinkle float32
}

// newRhythmMote is mote i, standing in the stage that begins at left, is wide, and whose lanes reach from head down by high, at a phase
// and an energy: it drifts around the place that it stands in by as much as the picture is awake, and stands there at rest.
func newRhythmMote(i int, phase float64, energy, left, wide, head, high float32) rhythmMote {
	h := rhythmHash(uint32(i), 0x0707) //nolint:gosec // A mote is one of a few dozen at the most.
	m := rhythmMote{
		x:    left + rhythmUnit(h, 1)*wide,
		y:    head + high*(0.08+0.7*rhythmUnit(h, 2)),
		size: 2 + 1.6*rhythmUnit(h, 3),
	}
	m.dx = 9 * energy * turns(phase*float64(rateDriftX+rateDriftRange*rhythmUnit(h, 4))+float64(rhythmUnit(h, 6)))
	m.dy = 7 * energy * turns(phase*float64(rateDriftY+rateDriftRange*rhythmUnit(h, 5))+float64(rhythmUnit(h, 7)))
	m.twinkle = 0.5 + 0.5*turns(phase*rateTwinkle+float64(rhythmUnit(h, 8)))
	return m
}

// rhythmPose is how the conductor stands: its turn in radians, how much it is grown (1 at its size) and how far it bobs (up is
// negative, in dp). It leans toward the lane that the pointer is nearest to (look, from -1 to 1), sways and swells by the clock, and
// swells as the beat lands.
func rhythmPose(phase float64, energy, look, beat float32) (turn, grow, bob float32) {
	turn = 0.08*look + 0.07*energy*turns(phase*rateSway)
	grow = 1 + 0.04*energy*(0.5+0.5*turns(phase*rateSwell)) + 0.1*beat
	bob = -2 * energy * float32(math.Abs(float64(turns(phase*rateSway))))
	return turn, grow, bob
}

// rhythmBaton is the angle of the baton from the upright, in radians, positive to the right: the baton is held at the right of the
// conductor, which it never crosses; it rests up and to the right, and beats as far as the picture is awake, with a second, smaller
// beat on the upstroke.
func rhythmBaton(phase float64, energy float32) float32 {
	return 0.55 + 0.42*energy*(turns(phase*rateBaton)+0.3*turns(phase*rateBaton*2+0.2))
}

// rhythmPump is how far the woofers of the speakers pump, from 0 to 1, as the picture is awake.
func rhythmPump(phase float64, energy float32) float32 {
	return energy * (0.35 + 0.65*(0.5+0.5*turns(phase*ratePump)))
}

// rhythmShiver is how far the tweeter of the speaker at side side (0 or 1) shivers, in dp: a wave of its own beside those of the pump.
func rhythmShiver(phase float64, energy float32, side int) float32 {
	return 0.9 * energy * turns(phase*rateShiver+float64(side)*0.37)
}

// rhythmSparks is how many sparks a hit of this strength (0 to 1) throws.
func rhythmSparks(strength float32) int { return 7 + int(6*strength) }

// rhythmSpark is where spark j of the hit that has the seed lies t seconds after the hit, from where it landed (dx, dy, in dp, down is
// positive), how large it is (dp) and how clearly it shows (0 to 1); none (ok false) once it is over. A spark flies up and to the side, and
// falls back as if it were heavy.
func rhythmSpark(seed uint32, j int, strength, t float32) (dx, dy, size, fade float32, ok bool) {
	sh := rhythmHash(seed, uint32(j)+17) //nolint:gosec // A hit throws a dozen sparks at the most.
	life := 0.5 + 0.3*rhythmUnit(sh, 3)
	if t < 0 || t >= life {
		return 0, 0, 0, 0, false
	}
	k := t / life
	angle := -math.Pi/2 + float64(rhythmUnit(sh, 1)-0.5)*2.5
	speed := (80 + 130*rhythmUnit(sh, 2)) * (0.6 + 0.4*strength)
	dx = speed * float32(math.Cos(angle)) * t
	dy = speed*float32(math.Sin(angle))*t + 220*t*t
	size = (3.2 + 2.6*rhythmUnit(sh, 4)) * (1 - 0.55*k)
	fade = float32(math.Pow(float64(1-k), 1.2))
	return dx, dy, size, fade, true
}

// rhythmRise is how far a note that was born t seconds ago has risen, from 0 to 1 over its life, and how clearly it shows (0 to 1): it
// comes in quickly, and goes out as it rises.
func rhythmRise(t, life float32) (rise, fade float32) {
	u := min(max(t/life, 0), 1)
	rise = 1 - (1-u)*(1-u)
	fade = min(u/0.12, 1) * min((1-u)/0.45, 1)
	return rise, min(max(fade, 0), 1)
}
