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

// The work of the locks, which goes round for as long as the task runs, and claims nothing of how far it has come. A boat goes from
// the upper basin to the lower one in hops, one for each body of water that it enters: it waits at a gate while the chamber after
// it fills (the first fifth of a hop), the gate is lowered (to the middle), the boat glides over it, the gate rises, and the
// chamber, with the boat in it, drains to the level of the next (the last fifth). The lap is one hop for each chamber and one for
// the lower basin, and one before them in which the boat sails in; the two boats are half a lap apart, so that no chamber is asked
// for by both. All of it is a function of the phase of the clock, and the picture shows it by as much as the task runs
// (lockState, lkRun): the others show where the boats lie.

import (
	"math"

	"github.com/egoist/mygo/style"
)

// lockFlight is where a boat is in the cycle.
type lockFlight struct {
	// x is the middle of the boat, a and b the bodies of water that it is between and t how far it is from the first to the second,
	// alpha how opaque it is (it sails in, and out), and wake how fast it goes, from 0 to 1.
	x, t, alpha, wake float32
	a, b              int
}

// lockCycle is the cycle at a moment: how full each chamber is, how far each gate is lowered and where the boats are.
type lockCycle struct {
	fill [lockMaxN + 1]float32
	open [lockGates]float32
	boat [lockBoats]lockFlight
}

// lockStep eases from 0 to 1 as u goes from a to b.
func lockStep(u, a, b float64) float64 { return lockSmooth((u - a) / (b - a)) }

// cycle works out the cycle at the phase of the clock.
func (l *lockScene) cycle(phase float64) {
	g := &l.g
	c := &l.cyc
	*c = lockCycle{}
	laps := float64(g.n + 2)
	away := g.r.X + g.r.W - g.spot[g.n+1] + g.boat*0.4
	for b := range lockBoats {
		pos := math.Mod(phase/lockHop+lockStart+float64(b)*laps/2, laps)
		h := int(pos)
		u := pos - float64(h)
		fl := &c.boat[b]
		if h == 0 {
			// The boat sails in from the side and comes to the first gate.
			start := g.r.X + g.boat*0.1
			fl.x = start + (g.spot[0]-start)*float32(lockSmooth(u))
			fl.alpha = float32(lockStep(u, 0, 0.45))
			fl.wake = float32(math.Sin(math.Pi * lockSmooth(u)))
			continue
		}
		if h <= g.n {
			c.fill[h] = max(c.fill[h], float32(lockStep(u, 0, 0.22)*(1-lockStep(u, 0.8, 1))))
		}
		c.open[h-1] = max(c.open[h-1], float32(lockStep(u, 0.22, 0.36)*(1-lockStep(u, 0.7, 0.8))))
		glide := lockStep(u, 0.36, 0.7)
		fl.a, fl.b, fl.t = h-1, h, float32(glide)
		fl.x = g.spot[h-1] + (g.spot[h]-g.spot[h-1])*float32(glide)
		fl.alpha = 1
		fl.wake = float32(math.Sin(math.Pi * glide))
		if h == g.n+1 && u > 0.8 {
			// Out of the last gate the boat sails on, out of the picture.
			leave := lockStep(u, 0.8, 1)
			fl.x += away * float32(leave)
			fl.alpha = 1 - float32(lockStep(u, 0.82, 0.98))
			fl.wake = float32(math.Sin(math.Pi * leave))
		}
	}
}

// lockPoses is how many boats are drawn at most: the two at work, and the two that lie in each basin, and the one that is stuck.
const lockPoses = 2*lockBoats + 2 + 1

// lockPose is where a boat is, and how it lies.
type lockPose struct {
	// x is the middle of the boat and surface the water under it, in dp of the window; b is which of the boats it is and body the
	// body of water that it floats in.
	x, surface float32
	b, body    int
	// alpha is how opaque it is, tilt how far its bow is over its stern, in dp at its ends, and wake how fast it goes, from 0 to 1.
	alpha, tilt, wake float32
	// moored says that it lies at a mooring, which holds it by a rope, and stuck that the gate in front of it jammed.
	moored, stuck bool
}

// place adds a boat to those that are drawn, if it shows.
func (l *lockScene) place(p lockPose) {
	if p.alpha < 0.02 || l.boats >= lockPoses {
		return
	}
	l.poses[l.boats] = p
	l.boats++
}

// fleet works out the boats that are drawn: the two at work as far as the task runs, and where it does not, the boats at the
// place that the story says (the upper basin; stuck in the chamber before the gate that jammed; the lower basin). Where the story
// changes the boats are in both for a moment, one fading as the other comes.
func (l *lockScene) fleet() {
	g, st := &l.g, l.st
	l.boats = 0
	for b := range lockBoats {
		fl := &l.cyc.boat[b]
		surface := l.surf[fl.a] + (l.surf[fl.b]-l.surf[fl.a])*fl.t
		body := fl.a
		if fl.t > 0.5 {
			body = fl.b
		}
		l.place(lockPose{x: fl.x, surface: surface, b: b, body: body, alpha: l.run * fl.alpha, wake: fl.wake})
	}
	rest := 1 - l.run
	home := rest * (1 - l.done)
	l.place(lockPose{x: g.homeB, surface: l.surf[0], b: 1, body: 0, alpha: home, moored: true})
	l.place(lockPose{x: g.spot[0], surface: l.surf[0], b: 0, body: 0, alpha: home * (1 - l.fail), moored: true})
	l.place(lockPose{x: g.spot[g.jam], surface: l.surf[g.jam], b: 0, body: g.jam, alpha: rest * l.fail * (1 - l.done), stuck: true})
	l.place(lockPose{x: g.dockB, surface: l.surf[g.n+1], b: 1, body: g.n + 1, alpha: rest * l.done, moored: true})
	l.place(lockPose{x: g.spot[g.n+1], surface: l.surf[g.n+1], b: 0, body: g.n + 1, alpha: rest * l.done, moored: true})
	// Each boat leans to the pointer, dips where a press lands and swings its rope, on springs of its own, as the boat that shows
	// most of it does.
	for b := range lockBoats {
		x, most := float32(0), float32(0)
		for i := range l.boats {
			if p := &l.poses[i]; p.b == b && p.alpha > most {
				x, most = p.x, p.alpha
			}
		}
		heel := float32(0)
		if most > 0 && l.look.known && math.Abs(float64(l.look.x-x)) < 170 {
			heel = min(max((l.look.x-x)/170, -1), 1) * 3
		}
		heel = st.ease(lkHeel+b, heel, l.motion.DefaultSpatial)
		lift := st.ease(lkLift+b, 0, l.motion.FastSpatial)
		st.ease(lkSag+b, 0, l.motion.DefaultSpatial)
		for i := range l.boats {
			p := &l.poses[i]
			if p.b != b {
				continue
			}
			p.tilt = heel + l.sway(1.4, 0.31+0.06*float64(b), 2.1+float64(b))
			p.surface += lift
			if p.stuck {
				p.tilt = 5*l.fail + l.sway(0.8, 0.4, 0.3)
			}
		}
	}
}

// boatColour is the colour of the hull of boat b.
func (l *lockScene) boatColour(b int) style.Color {
	if b == 0 {
		return l.c.hullA
	}
	return l.c.hullB
}
