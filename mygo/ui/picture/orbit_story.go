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

// The story of the orbit: the version in use is switched (docs/en/dev/design-system.md#the-orbit). The middle of the sky is the seat
// of the version in use, and the ring round it is where the other versions go; the task is a bead, which carries the plugin that it
// acts on, and a use makes it take the seat while an unuse has it give the seat up. The seat is taken and given up by a trade: the
// bead crosses from the ring to the middle along one arc while what is in the middle steps out to the ring along the other. All of
// it is what the parcel says (its operation, plugin, version, scope and status) and nothing more: while the task runs the bead
// orbits and gathers itself, with nothing to say how far it has come, and when the task ends it crosses, or does not.

import (
	"math"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// orbitScope is where the version in use is switched: nowhere that is known, for the user, or for one folder.
type orbitScope uint8

const (
	orbitScopeNone orbitScope = iota
	orbitScopeGlobal
	orbitScopeProject
)

// orbitCast is who is in the picture: the task that it is about, which is the one that runs or ended last, or else the first that
// waits, and the tasks that wait besides it. A parcel of an operation that is no unuse is a use, which the picture is of.
type orbitCast struct {
	// has says that a task is what the picture shows; waiting that it has not begun (the first that waits is shown, which is no
	// parcel of Pipeline.Shown).
	has, waiting bool
	parcel       scene.Parcel
	// unuse says that the task gives the seat up, and else it takes it.
	unuse bool
	scope orbitScope
	// running, done, failed and cancelled say how the task stands (a task that waits is none of them).
	running, done, failed, cancelled bool
	// seated says that the bead is where the version in use is, in the middle, after the task as far as it has come: a use that
	// succeeded, and an unuse that has not.
	seated bool
	// others are the tasks of the family that wait besides the one that is shown, and echoes those that ended before it.
	others, echoes []scene.Parcel
}

// orbitCastOf is the cast of the picture of a frame.
func orbitCastOf(f *frame) orbitCast {
	pipeline := f.spec.Pipeline
	c := orbitCast{others: pipeline.Queue}
	switch {
	case f.has:
		c.has, c.parcel = true, f.parcel
		// The tasks that ended before the shown one: all that ended where one runs, and those after the first where that is the one
		// that ended last.
		c.echoes = pipeline.Ended
		if pipeline.Current == nil && len(c.echoes) > 0 {
			c.echoes = c.echoes[1:]
		}
	case len(pipeline.Queue) > 0:
		c.has, c.waiting, c.parcel, c.others = true, true, pipeline.Queue[0], pipeline.Queue[1:]
	default:
		return c
	}
	c.unuse = c.parcel.Operation == "unuse"
	switch c.parcel.Scope {
	case scene.ScopeGlobal:
		c.scope = orbitScopeGlobal
	case scene.ScopeProject:
		c.scope = orbitScopeProject
	}
	if !c.waiting {
		c.running = c.parcel.Status == scene.StatusRunning
		c.done = c.parcel.Status == scene.StatusSucceeded
		c.failed = c.parcel.Status == scene.StatusFailed
		c.cancelled = c.parcel.Status == scene.StatusCancelled
	}
	c.seated = c.done != c.unuse
	return c
}

// orbitStory is what the bead of the task and the seat have done: where the trade of places has come, how far the bead has gathered
// itself and how far round the ring it has gone, how far the scope has come in the sky, and the moons that the pointer and a version
// coming in set going. Every one is on a spring, so that a task that changes while the picture moves is followed from where it was.
type orbitStory struct {
	// seen says that the story has followed a frame; task, plugin and status are what it followed, and endedAt when it saw the task
	// end (zero for an end that it was not there to see, whose motion is over).
	seen    bool
	task    int
	sdk     string
	status  string
	endedAt time.Time
	// from is the plugin of the bead before the one of this task, and changed when another task took its place, which the colours
	// and the swell of the middle go over (zero before).
	from    string
	changed time.Time
	// travel is the trade of places, from 0, the bead on the ring and the seat in the middle, to 1, the bead in the middle and the
	// seat out on the ring, and scope how far the scope has come into the sky, which follows it a little late; gather is how far the
	// bead has gathered itself, and off how far round the ring it has gone from its port, in radians.
	travel, scope, gather, off orbitSpring
	// phase is the phase of the clock at the last frame, which the bead goes round the ring by while the task runs.
	phase float64
	// moons are how far each moon is from the place it rests at, in radians along its ring; kicked is the end that they were sent
	// off by.
	moons  [len(orbitMoons)]orbitSpring
	kicked time.Time
}

// The speed that the bead goes round the ring at while its task runs, in radians for each second of the phase of the clock.
const orbitSpeed = 1.1

// orbitWrap puts an angle into (-π, π].
func orbitWrap(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a <= 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

// step follows the frame at now: what the task says moves the springs of the story towards where it puts them, with the time of the
// frame that the sky took (k.dt), and the phase ph of the clock, still stopping all of it where motion is less. It says whether one
// of them has not come to rest.
func (s *orbitStory) step(k *orbitSky, c orbitCast, still bool, ph float64, now time.Time) (moving bool) {
	target := func(cast orbitCast) (travel float32) { return kit.Flag(cast.has && cast.seated) }
	// Where the story starts, which a task that is new to the picture goes to at once: the trade is the other way round before the
	// task ends (a use has not made the bead take the seat, an unuse has it).
	before := func(cast orbitCast) float32 { return kit.Flag(cast.has && cast.unuse) }
	arrive := func(cast orbitCast) {
		s.travel.jump(before(cast))
		s.scope.jump(before(cast))
		s.gather.jump(0)
		s.off.jump(0)
	}
	settle := func(cast orbitCast) {
		s.travel.jump(target(cast))
		s.scope.jump(target(cast))
		s.gather.jump(kit.Flag(cast.running))
		s.off.jump(0)
	}
	status := ""
	if c.has {
		status = c.parcel.Status
	}
	ended := c.has && !c.waiting && !c.running
	switch {
	case !s.seen:
		// The first frame is the picture as it is: nothing that already happened is played again.
		s.seen = true
		s.task, s.sdk, s.status, s.phase = c.parcel.Task, c.parcel.Sdk, status, ph
		settle(c)
		return false
	case c.has && c.parcel.Task != s.task:
		// Another task took the place of the one that the picture followed: it starts where its story starts, and a task that is
		// already over when it is first seen plays its end from there, as a task that ended in front of the picture does.
		s.from, s.sdk, s.task, s.changed = s.sdk, c.parcel.Sdk, c.parcel.Task, now
		s.status = status
		s.endedAt = time.Time{}
		if ended && !still {
			arrive(c)
			s.endedAt = now
		} else {
			settle(c)
		}
	case c.has && status != s.status:
		if ended && !still {
			s.endedAt = now
		}
		s.status = status
	}
	if still {
		settle(c)
		s.phase = ph
		return false
	}
	dt := k.dt
	rests := true
	rests = s.travel.step(orbitCross, target(c), dt) && rests
	rests = s.scope.step(orbitReach, target(c), dt) && rests
	rests = s.gather.step(orbitGather, kit.Flag(c.running), dt) && rests
	// The bead goes round the ring while the task runs, and goes home along it, on a spring, when it does not.
	if c.running {
		s.off.x = float32(orbitWrap(float64(s.off.x) + orbitSpeed*(ph-s.phase)))
		if dt > 0 {
			s.off.v = float32(orbitSpeed * (ph - s.phase) / dt)
		}
		rests = false
	} else {
		rests = s.off.step(orbitHome, 0, dt) && rests
	}
	s.phase = ph
	return !rests
}

// orbitMoonsHome is where moon i is drawn to by the pointer: along its ring towards the angle of the pointer's mass, as far as it is
// near and the picture awake (weight), at the most reach of a radian, and nowhere without it.
func orbitMoonTarget(angle, towards, weight float64) float32 {
	if weight <= 0 {
		return 0
	}
	return float32(min(max(orbitWrap(towards-angle), -0.7), 0.7) * 0.5 * min(weight, 1))
}

// orbitSince is how long ago the task ended, in seconds, and a long time where it did before the picture saw anything.
func orbitSince(now, at time.Time) float64 {
	if at.IsZero() {
		return 3600
	}
	return max(now.Sub(at).Seconds(), 0)
}
