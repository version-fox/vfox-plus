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
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Material 3 Expressive motion system: springs instead of durations and
// curves (docs/en/dev/design-system.md#motion). Spatial springs move, resize and
// reshape and may overshoot; effects springs change colour and opacity and
// never do. All springs have unit mass.

// Spring is a damped spring of unit mass, described as the design system does:
// by its damping ratio and its stiffness.
type Spring struct {
	// Damping is the damping ratio: 1 is critically damped, less bounces.
	Damping float64
	// Stiffness is the stiffness; higher settles faster.
	Stiffness float64
}

// MotionScheme holds the six springs of a motion scheme.
type MotionScheme struct {
	FastSpatial, DefaultSpatial, SlowSpatial Spring
	FastEffects, DefaultEffects, SlowEffects Spring
}

// Expressive is the expressive scheme, which vfox-plus uses: bouncy spatial
// springs.
var Expressive = MotionScheme{
	FastSpatial:    Spring{Damping: 0.6, Stiffness: 800},
	DefaultSpatial: Spring{Damping: 0.8, Stiffness: 380},
	SlowSpatial:    Spring{Damping: 0.8, Stiffness: 200},
	FastEffects:    Spring{Damping: 1, Stiffness: 3800},
	DefaultEffects: Spring{Damping: 1, Stiffness: 1600},
	SlowEffects:    Spring{Damping: 1, Stiffness: 800},
}

// Anim is the spring as an animation of mygo's package ui. mygo's springs take
// the damping coefficient, which is twice the product of the damping ratio and
// the square root of the stiffness for a unit mass.
func (sp Spring) Anim() ui.Animation {
	return ui.Animation{Spring: ui.SpringOptions{
		Mass: 1, Stiffness: sp.Stiffness, Damping: 2 * sp.Damping * math.Sqrt(sp.Stiffness),
	}}
}

// RisePrecision is how close to its place, in dp, a part that rises rests there: a tenth of a dp is a tenth of a pixel at the scale
// of 1, which no eye sees, and where the toolkit's own precision (a thousandth) lets the spring go on for some 0.27 s more of frames
// that move a part by less than that, each drawn whole, and that keep the window awake that long (docs/en/dev/memory.md#motion-and-memory).
const RisePrecision = 0.1

// RiseAnim is the spring as the animation of what rises into its place, a part of an entrance, a row or a view that is chosen, whose
// value is a distance in dp: Anim, and at rest within RisePrecision of its place. Not for a value that is a scale or an opacity,
// which a tenth would be most of.
func (sp Spring) RiseAnim() ui.Animation {
	a := sp.Anim()
	a.Spring.Precision = RisePrecision
	return a
}

// Tolerance of a spring at rest, as in Flutter's physics.
const (
	restDistance = 0.001
	restVelocity = 0.01
)

// step returns the position and velocity of the spring after dt seconds,
// when it started dx away from its target, moving at v. It is the exact
// solution of the equation of the damped oscillator.
func (sp Spring) step(dx, v, dt float64) (float64, float64) {
	omega := math.Sqrt(sp.Stiffness)
	zeta := sp.Damping
	switch {
	case zeta < 1:
		omegaD := omega * math.Sqrt(1-zeta*zeta)
		decay := math.Exp(-zeta * omega * dt)
		cos, sin := math.Cos(omegaD*dt), math.Sin(omegaD*dt)
		b := (v + zeta*omega*dx) / omegaD
		x := decay * (dx*cos + b*sin)
		vel := decay * (v*cos - (dx*omegaD+zeta*omega*b)*sin)
		return x, vel
	case zeta == 1:
		decay := math.Exp(-omega * dt)
		b := v + omega*dx
		return decay * (dx + b*dt), decay * (v - omega*b*dt)
	default:
		root := math.Sqrt(zeta*zeta - 1)
		r1 := -omega * (zeta - root)
		r2 := -omega * (zeta + root)
		c2 := (v - r1*dx) / (r2 - r1)
		c1 := dx - c2
		e1, e2 := math.Exp(r1*dt), math.Exp(r2*dt)
		return c1*e1 + c2*e2, c1*r1*e1 + c2*r2*e2
	}
}

var settleTimes sync.Map

// SettleTime is how long the spring needs to travel from 0 to 1 and come to
// rest. What waits for a spring to finish, as a dialog that goes once it has
// faded out, waits that long.
func (sp Spring) SettleTime() time.Duration {
	if cached, ok := settleTimes.Load(sp); ok {
		return cached.(time.Duration)
	}
	settled := sp.computeSettleTime()
	settleTimes.Store(sp, settled)
	return settled
}

func (sp Spring) computeSettleTime() time.Duration {
	const stepSize = 1.0 / 240
	for t := 0.0; t < 5; t += stepSize {
		x, v := sp.step(-1, 0, t)
		if math.Abs(x) < restDistance && math.Abs(v) < restVelocity {
			return time.Duration(t * float64(time.Second))
		}
	}
	return 5 * time.Second
}

// Step moves a value at x, at the velocity v, towards target on the spring for dt seconds, and returns where it is then
// and how fast it goes: a drawing that moves values with the time, frame by frame, as the pictures do, steps them so. It
// reports whether the value came to rest, where it stays.
func (sp Spring) Step(x, v, target float32, dt float64) (float32, float32, bool) {
	dx, vel := sp.step(float64(x-target), float64(v), dt)
	if math.Abs(dx) < restDistance && math.Abs(vel) < restVelocity {
		return target, 0, true
	}
	return target + float32(dx), float32(vel), false
}

// Position is the position of the spring t seconds after it started at 0,
// at rest, with 1 as its target.
func (sp Spring) Position(t float64) float64 {
	x, _ := sp.step(-1, 0, t)
	return 1 + x
}

// Flag is 1 for true and 0 for false, the target of the springs that switch
// something on and off.
func Flag(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

// Animate returns a value that follows target, a function of signals, on the spring of the motion of the theme of the
// window that pick chooses: it starts at target's value and heads for each new one, as ui.AnimateTo does. Where the theme
// moves nothing (Theme.ReducedMotion) or the window moves less (Theme.Setting), it is at each new value at once. Draw it in a binding (Get), or in a Draw, with Peek, that an Effect
// repaints.
func (k Ctx) Animate(target func() float32, pick func(*MotionScheme) Spring) *ui.Animated {
	env := k.Env
	x := ui.NewAnimated(ui.Untrack(target), ui.Smooth)
	// The value follows the motion of the theme too: a target that does not change is one of the theme's.
	ui.Watch(func() float32 {
		env.theme.Get()
		return target()
	}, func(v, _ float32) {
		theme := env.theme.Peek()
		if theme.ReducedMotion {
			x.Jump(v)
			return
		}
		x.Animate(v, pick(&theme.Motion).Anim())
	})
	return x
}

// transition is the transition of the properties that tr names on the spring that pick chooses, in the theme t: none where
// the theme moves nothing, which takes what changes to its target at once.
func transition(t *Theme, pick func(*MotionScheme) Spring, tr ui.Transition) s.Attr {
	if t.ReducedMotion {
		return ui.Animate(nil)
	}
	tr.Animation = pick(&t.Motion).Anim()
	return ui.Animate(&tr)
}

// FastSpatial and the others pick a spring of a motion scheme, for Ctx.Animate.
func FastSpatial(m *MotionScheme) Spring { return m.FastSpatial }

// DefaultSpatial picks the default spatial spring.
func DefaultSpatial(m *MotionScheme) Spring { return m.DefaultSpatial }

// SlowSpatial picks the slow spatial spring.
func SlowSpatial(m *MotionScheme) Spring { return m.SlowSpatial }

// FastEffects picks the fast effects spring.
func FastEffects(m *MotionScheme) Spring { return m.FastEffects }

// DefaultEffects picks the default effects spring.
func DefaultEffects(m *MotionScheme) Spring { return m.DefaultEffects }

// SlowEffects picks the slow effects spring.
func SlowEffects(m *MotionScheme) Spring { return m.SlowEffects }
