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

// Awake on touch (docs/en/dev/design-system.md#awake-on-touch): a region of a window, such as a picture, a card or a list,
// moves with all its detail while it is touched, and asks for no frame at all once it has settled.
//
// Awake is the clock of one region. It knows when the region was last touched, and from that gives three numbers:
//
//   - Energy, from 0 to 1: 1 while the region is touched, and then, on a spring, across the tail, down to 0, so that the
//     amplitude of what moves decays and does not cut off;
//   - Phase, in seconds: the integral of the energy, a clock for ambient motion that advances only while the region is
//     awake, at full speed while it is touched and slower and slower as it settles, so that a wheel that turns slows down
//     and stops, and a wave that sways shrinks as it slows;
//   - Awake: whether a frame is still needed. At rest it is false, and the region asks for no frame, no timer and no tick.
//
// A region is touched when the page that holds it has just been shown (an entrance, TouchEntrance), while the
// pointer is over it or moves over it (TouchPointer), while the keyboard or the scroll touches it (TouchKey, TouchScroll)
// and when its state changes, or while something runs in it (TouchState). A momentary touch is a Poke; a touch that lasts,
// such as the pointer being over the region or a task that runs, is a Hold, which is let go when it ends.
//
// What a drawing does with it, in each frame:
//
//	pulse := wake.Tick(p, theme.Still(p.ReduceMotion()))
//	sway := amplitude * pulse.Energy * math.Sin(2*math.Pi*pulse.Phase*hertz+offset)
//
// Tick asks for the next frame, at the rate of the region, while the region is awake, and tells the application that a frame
// was painted (Env.PaintsAgain), which it takes for a frame that restAfterFrames and trimWhileDrawing already understand:
// the memory that the frames left is returned two seconds after the last one. The handlers of the events that touch the
// region call Poke or Hold, and then the Repaint of its element, which is what draws the first frame of the awake region.
//
// With less motion (the theme's Still) nothing moves, and the region is never awake. A region whose window is hidden or has
// lost the focus is paused (Pause), which stops it at once, and goes on from where it was when the window is back.
//
// The entrance is the page's, not a touch of a person, and it is shorter than the tail of one: it lasts EntranceDefault (EntranceBurst
// at the most, for a region that moves by its age), from the first frame of the region to the last that it asks for, which is a burst
// of full energy and, in its last EntranceRelease, the energy easing to zero on a quick spring. What touches the region while the
// burst goes on joins the entrance: the region is touched already, and a pointer that is where the window opened under it, which the
// toolkit reports as it comes, is not a touch of a person that has the tail follow. A region that settles by itself after a touch, as
// the pictures of the modes do (the light that a pointer cast, the ring that a press sent out), names a short AwakeSpec.Arrival
// (EntranceArrival), in which what touches it is the window arriving; what touches it after that has the tail follow as it does
// any touch. What touches a region after its burst, such as the pointer moving over it, has the tail follow as well; so does what
// changes in it after the entrance (a change of its state while the entrance goes on, even in its release, is the page arriving, as
// what it shows loads, and joins it too). The window of the desktop unmaps the pages of its files two seconds after its first
// frame, and every frame after that faults about 13 MB of them back until the window rests two seconds after the last
// (docs/en/dev/memory.md#ambient-motion-and-the-memory): the Home page that CI reads three seconds after it appears would show
// them, which an entrance that ends well before the two seconds does not.

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The tails of the awake regions: how long a region keeps moving after the last touch, with the energy easing to zero.
const (
	// DesktopTail is the tail of the desktop application, whose pointer is a point that does not cover what it touches.
	DesktopTail = 2 * time.Second
	// PhoneTail is the tail of the phone app: a finger covers the picture that it touches, so that the motion is seen as the
	// finger lifts, and the tail is what there is to see of it then.
	PhoneTail = 3 * time.Second
	// WebTail is the tail of the web interface, which people leave open in a tab beside other work and look at in glances: what
	// they touched settles in the time that a glance takes, rather than stops, and a tab that is hidden asks for no frame at all.
	WebTail = 8 * time.Second
	// EntranceBurst is the longest entrance that a region has as the page that holds it is shown: from its first frame to the last
	// that the entrance asks for, in which the energy is at full and eases to zero in the last EntranceRelease. It ends before
	// the application unmaps the pages of its files, two seconds after the first frame of the window.
	EntranceBurst = 1400 * time.Millisecond
	// EntranceDefault is the entrance of a region that says nothing of its own: as long as the avatars (AvatarEntrance) and the
	// parts of a page that come in one after another (StaggerMax of them, StaggerStep apart, on springs that settle in about half a
	// second) take to settle. Only a region that moves by its age, as the map has its water flow in over EntranceBurst, asks for
	// longer, and says so.
	EntranceDefault = 600 * time.Millisecond
	// AwakeGrace is how long a momentary touch (a Poke) holds the energy at 1 before the tail begins: as long as it takes
	// the energy to rise (see attackSpring), so that a touch always reaches full energy, and longer than two frames, so
	// that a pointer that moves does not make the energy sag between its events.
	AwakeGrace = 200 * time.Millisecond
	// AwakeRate is the number of frames a second that a region asks for while it is awake: the pictures look as smooth at
	// thirty as at the rate of the display, and cost the processor half as much.
	AwakeRate = 30
	// AwakeRest is the energy below which a region that is not touched is at rest: it is 0 from then on, and asks for no
	// more frames. A hundredth of the amplitude of a motion of 20 dp is 0.2 dp, which no eye sees go.
	AwakeRest = 0.01
	// EntranceRelease is how long the energy of a region takes to ease to zero at the end of its entrance, when nothing has touched
	// the region since it began: a quick spring, where what a person touched eases off across its tail.
	EntranceRelease = 250 * time.Millisecond
	// EntranceArrival is how long after the first frame of a region what touches it is still the window arriving, for a region that
	// names it (AwakeSpec.Arrival): the pointer that is where the window opened is reported in the first frames, which is as soon as
	// a person could have moved it, and it is not a touch that has the tail follow.
	EntranceArrival = 250 * time.Millisecond
)

// releaseSettle is where a critically damped spring, which has (1+u)·exp(-u) of its way left after u/ω seconds, has the
// share of AwakeRest left: the tail is calibrated so that the energy is AwakeRest at its end.
const releaseSettle = 6.638352067993813

// attackSpring raises the energy when a region is touched: the fast effects spring, which never overshoots, takes about 120 ms.
var attackSpring = Expressive.FastEffects

// maxPhaseStep is the most that the phase advances in one frame: a frame that comes late, as after a pause, moves what turns
// on by a tenth of a second at most, however many touches ended in the time between.
const maxPhaseStep = 0.1

// Touch is what touches a region.
type Touch uint8

// The kinds of touch.
const (
	// TouchEntrance: the page that holds the region has just been shown. The first frame of a region starts it with a
	// burst of full energy that lasts AwakeSpec.Entrance.
	TouchEntrance Touch = iota + 1
	// TouchPointer: the pointer is over the region (Hold) or moves over it (Poke), or a finger is on it.
	TouchPointer
	// TouchKey: the keyboard touches the region: it has the focus, or a key moved something in it.
	TouchKey
	// TouchScroll: the scroll of the page moved under the region, or the region itself was scrolled.
	TouchScroll
	// TouchState: the state of the region changed, such as a task event, a notice or a version that is set (Poke), or
	// something runs in it (Hold).
	TouchState
)

// AwakeSpec says how an Awake keeps its region awake.
type AwakeSpec struct {
	// Tail is how long the region keeps moving after its last touch, with its energy easing to zero (DesktopTail by default;
	// the phone app has PhoneTail). It starts with the touch: the first AwakeGrace of it is at full energy.
	Tail time.Duration
	// Entrance is how long the entrance of the first frame lasts, EntranceBurst at the most (EntranceDefault by default; a
	// negative value has none): the energy is at full for the burst, which is all of it but the last EntranceRelease, and then
	// eases to zero. Where the entrance has the region move by its age, as the map has its water flow in, the age is the time
	// that has passed since the first frame, and the last frame of the entrance comes when it reaches Entrance: a region that
	// moves by its age names its entrance, which is then the time that its motion takes.
	Entrance time.Duration
	// EntranceRelease is how long the energy takes to ease to zero at the end of the entrance (EntranceRelease by default, and at
	// most half of Entrance); a negative value has the entrance hold its full energy for all of Entrance, and the tail of the region
	// follow it, as it follows a touch.
	EntranceRelease time.Duration
	// Arrival is how long from the first frame what touches the region joins its entrance, and does not have the tail of a touch
	// follow: all of the burst by default, which is for a region that only moves with the energy that the clock gives it, such as the
	// calm mark, the avatars and the map. A region that settles by itself after a touch, as the pictures of the modes do, names
	// EntranceArrival: a touch after that is a person's, and has the tail follow it, and so has a change of its state.
	Arrival time.Duration
	// Rate is how many frames a second the region asks for while it is awake (AwakeRate by default).
	Rate float32
	// Painting is told in each frame that the region asked for the next one, as the water of the map tells the application
	// that it still draws (Env.PaintsAgain); nil where nothing asks.
	Painting func()
}

// Pulse is what the clock of a region says in a frame.
type Pulse struct {
	// Energy is 1 while the region is touched and eases to 0 across the tail, from 0 to 1.
	Energy float32
	// Phase is the clock of ambient motion in seconds: the integral of the energy since the region was first drawn.
	Phase float64
	// Age is the seconds since the region was first drawn (the start of the entrance), which stops growing at an hour.
	Age float64
	// Awake says that the region asks for another frame. It is false at rest, with less motion and while the window is
	// paused.
	Awake bool
	// Touched says that the region is being touched: something holds it, or its last touch was a moment ago, and the tail
	// has not begun.
	Touched bool
}

// Awake is the clock of one region (see the top of this file). The zero value is not ready: make one with NewAwake. An
// Awake belongs to the thread of its window, as everything that the drawings of the window use.
type Awake struct {
	spec    AwakeSpec
	release Spring
	// quick is the release at the end of an entrance that nothing touched since (easy), and burst how long the energy is held at
	// full from the first frame, which is the entrance less its release.
	quick Spring
	burst time.Duration
	// holds are the touches that last, one bit for each kind.
	holds uint8
	// last is the time that the springs are stepped to, until the end of the touch of the last Poke or Hold that was let
	// go, and born when the entrance began.
	last, until, born time.Time
	// arrivalEnd is when the window has arrived: a touch before it joins the entrance (Poke and Hold), the whole of the burst of
	// full energy unless the spec has a shorter arrival. changeEnd is when what changes in the region has: a change of its state
	// (Poke) before it joins the entrance, the whole of it, release and all, unless the spec has a shorter arrival.
	arrivalEnd, changeEnd time.Time
	// energy and velocity are the spring of the energy, and phase the integral of the energy.
	energy, velocity float64
	phase            float64
	// entered says that the first frame has started the entrance, paused that the window is hidden or inactive, and
	// pausedAt when that began.
	entered, paused bool
	pausedAt        time.Time
	// easy says that the energy that the region has is that of its entrance, which nothing touched since: the energy eases off on
	// the quick spring. A touch after the burst of the entrance, which is not the page arriving, ends it for good.
	easy bool
}

// NewAwake makes the clock of a region that is at rest; its first frame wakes it with an entrance burst.
func NewAwake(spec AwakeSpec) *Awake {
	if spec.Tail <= 0 {
		spec.Tail = DesktopTail
	}
	spec.Tail = max(spec.Tail, 2*AwakeGrace)
	switch {
	case spec.Entrance < 0:
		spec.Entrance = 0
	case spec.Entrance == 0:
		spec.Entrance = EntranceDefault
	case spec.Entrance > EntranceBurst:
		spec.Entrance = EntranceBurst
	}
	if spec.Rate <= 0 {
		spec.Rate = AwakeRate
	}
	omega := releaseSettle / (spec.Tail - AwakeGrace).Seconds()
	a := &Awake{spec: spec, release: Spring{Damping: 1, Stiffness: omega * omega}}
	// The entrance holds its full energy until the release that ends it begins, which is quick where nothing touched the region.
	a.quick, a.burst = a.release, spec.Entrance
	if spec.Entrance > 0 && spec.EntranceRelease >= 0 {
		rel := spec.EntranceRelease
		if rel == 0 {
			rel = EntranceRelease
		}
		rel = min(rel, spec.Entrance/2)
		omega = releaseSettle / rel.Seconds()
		a.quick, a.burst = Spring{Damping: 1, Stiffness: omega * omega}, spec.Entrance-rel
	}
	return a
}

// NewAwake makes the clock of a region of this window: where the spec names no function that is told of the frames that
// the region asks for, the window is (Env.PaintsAgain).
func (k Ctx) NewAwake(spec AwakeSpec) *Awake {
	if spec.Painting == nil {
		spec.Painting = k.Env.PaintsAgain
	}
	return NewAwake(spec)
}

// Tail is how long the region keeps moving after its last touch.
func (a *Awake) Tail() time.Duration { return a.spec.Tail }

// Poke touches the region at now, as a momentary touch: of the kind that the event is (a pointer that moves, a key, a
// scroll, a change of state), or the entrance (TouchEntrance, which holds the full energy for the burst of the spec, and lets it
// go on the quick release of an entrance). The energy rises on a spring, and the tail begins AwakeGrace after the last poke.
//
// A touch while the burst of the entrance goes on (the arrival of the spec, where it names one) joins it, whatever it is: the
// region is at full energy already, and what touches it then is the page arriving (a pointer that is where the window opened,
// which the toolkit reports as the pointer comes, a change of state as what the page shows loads), not a person, whose touch has
// the tail follow. A change of state joins the entrance for its release as well, unless the spec names an arrival. Any other touch
// after that ends the entrance for good: the energy rises, the whole entrance is held (endEntrance), and the tail of a touch follows it,
// or the touch, if that is later. It draws nothing: the handler of the event repaints the element of the region, whose frame asks for
// the next ones.
func (a *Awake) Poke(kind Touch, now time.Time) {
	at := a.touchTime(now)
	a.advance(at)
	hold := AwakeGrace
	switch {
	case kind == TouchEntrance:
		if !a.entered {
			a.entered, a.born = true, at
		}
		hold = a.burst
		arrival, change := a.burst, a.spec.Entrance
		if a.spec.Arrival > 0 {
			arrival = min(a.spec.Arrival, a.burst)
			change = arrival
		}
		a.arrivalEnd, a.changeEnd, a.easy = at.Add(arrival), at.Add(change), a.quick != a.release
	case a.easy:
		end := a.arrivalEnd
		if kind == TouchState {
			end = a.changeEnd
		}
		if at.Before(end) {
			return
		}
		a.endEntrance()
	}
	a.touch(at, hold)
}

// endEntrance is what a touch of a person does to an entrance that nothing touched since: its quick release is gone, and the whole
// entrance is held at full energy, so that the tail follows the end of the entrance (and not the touch alone, which may be as early
// as the end of the arrival), as it did before the release was quick. A region that settles by itself after a touch, as the pictures
// of the modes do, has the time to do it that a touch later in the entrance gives it.
func (a *Awake) endEntrance() {
	a.easy = false
	a.touch(a.born, a.spec.Entrance)
}

// Hold begins a touch that lasts, or ends it: the pointer is over the region, the keyboard is on it, something runs in it.
// Each kind holds on its own; the region is touched while any of them is held, and its tail begins when the last one is
// let go. A touch that lasts to the end of the arrival (the burst of the entrance, unless the spec names a shorter one) has the
// tail of a touch follow when it ends; one that ends before joins the entrance (Poke).
func (a *Awake) Hold(kind Touch, on bool, now time.Time) {
	at := a.touchTime(now)
	a.advance(at)
	bit := uint8(1) << kind
	switch {
	case on:
		a.holds |= bit
	case a.holds&bit != 0:
		a.holds &^= bit
		if a.easy {
			if at.Before(a.arrivalEnd) {
				// It ends as the window arrives, in the entrance that it joined.
				return
			}
			a.endEntrance()
		}
		a.touch(at, AwakeGrace)
	}
}

// Held says whether a touch of this kind is held.
func (a *Awake) Held(kind Touch) bool { return a.holds&(uint8(1)<<kind) != 0 }

// touch has the touch last until at+hold, if that is later than it lasts already.
func (a *Awake) touch(at time.Time, hold time.Duration) {
	if end := at.Add(hold); end.After(a.until) {
		a.until = end
	}
}

// at is the time of an event, which is not before what the clock has stepped to.
func (a *Awake) at(now time.Time) time.Time {
	if now.Before(a.last) {
		return a.last
	}
	return now
}

// touchTime is the time that a touch is made at: that of the event, and, where the region is paused, the time that it stopped at,
// since the time that it is paused is not counted (Pause) and a touch inside it lasts from the time that the window is back, and
// not from the time that the window was away: it would last as long as the pause is long, as well, if it were made at the time of
// the event, which Pause shifts by the whole of the pause.
func (a *Awake) touchTime(now time.Time) time.Time {
	if a.paused {
		return a.pausedAt
	}
	return a.at(now)
}

// Pause stops the region at once while the window is hidden or has lost the focus (on), and lets it go on from where it
// stopped when the window is back: the time that it was paused is not counted, so that what was settling goes on settling,
// and the age of the region (Pulse.Age) goes on from where it was, which a reveal that is a function of the age, as the water of
// the map is, needs not to jump to its end as the window comes back. A paused region is never awake, and its pulse stays what it
// was. The caller repaints the element of the region when the window comes back, which draws the next frame.
func (a *Awake) Pause(on bool, now time.Time) {
	if on == a.paused {
		return
	}
	at := a.at(now)
	if on {
		a.advance(at)
		a.paused, a.pausedAt = true, at
		return
	}
	a.paused = false
	// Every time that the region counts from moves on by the time that it was paused: the end of the touch, the end of the
	// arrival and of the change, and the start of the entrance, which the age and the held entrance of a touch count from.
	away := at.Sub(a.pausedAt)
	if !a.until.IsZero() {
		a.until = a.until.Add(away)
	}
	if !a.changeEnd.IsZero() {
		a.arrivalEnd = a.arrivalEnd.Add(away)
		a.changeEnd = a.changeEnd.Add(away)
	}
	if !a.born.IsZero() {
		a.born = a.born.Add(away)
	}
	a.last = at
}

// Paused says whether the region is paused.
func (a *Awake) Paused() bool { return a.paused }

// Rest ends the tail of the region at once: its energy is 0 from now, and it asks for no frame until the next touch. A region
// that is touched does not rest. It is for a region whose frames cost more than a tail is worth, such as the map of every plugin of
// vfox on the processor of a computer, which rests as soon as nothing touches it.
func (a *Awake) Rest(now time.Time) {
	at := a.at(now)
	a.advance(at)
	if !a.touchedAt(at) {
		a.energy, a.velocity = 0, 0
	}
}

// Energy is the energy of the region at now, from 0 to 1.
func (a *Awake) Energy(now time.Time) float32 {
	a.advance(a.at(now))
	return a.energyNow()
}

// Phase is the phase of the region at now, in seconds.
func (a *Awake) Phase(now time.Time) float64 {
	a.advance(a.at(now))
	return a.phase
}

// Awake says whether the region needs a frame at now: it is touched, or its energy has not yet settled to 0. A region
// that is paused is not awake.
func (a *Awake) Awake(now time.Time) bool {
	a.advance(a.at(now))
	return a.awakeNow()
}

// Advance steps the clock to now and says what it is then; where still is set (the theme moves nothing, or the desktop asks
// for less motion) it says that nothing moves, and the region is not awake. It is Tick without the painter, for what has
// none, and for tests. The first Advance of a region that moves starts the entrance burst.
func (a *Awake) Advance(now time.Time, still bool) Pulse {
	if still {
		// Nothing moves: the energy and the tail are gone, what is held stays.
		a.energy, a.velocity, a.until = 0, 0, time.Time{}
		a.last = a.at(now)
		return Pulse{}
	}
	if a.paused {
		return a.pulseAt(a.at(a.pausedAt))
	}
	at := a.at(now)
	if !a.entered && a.spec.Entrance > 0 {
		a.Poke(TouchEntrance, at)
	}
	a.advance(at)
	return a.pulseAt(at)
}

// Tick is what a drawing calls in each frame: it steps the clock to the time of the frame, and, while the region is awake,
// asks for the next frame at the rate of the region and tells the window that it draws (AwakeSpec.Painting). A region that
// rests asks for nothing.
func (a *Awake) Tick(p *ui.Painter, still bool) Pulse {
	pulse := a.Advance(p.Now(), still)
	if pulse.Awake {
		a.Ask(p)
	}
	return pulse
}

// Ask asks for the next frame of the region at its rate, and tells the window that the region draws (AwakeSpec.Painting). A
// drawing that has more to move than the clock knows of, such as a burst of confetti that ends by itself, calls it for the
// frames of that too, and with less motion calls it for none.
func (a *Awake) Ask(p *ui.Painter) {
	p.AnimationFrameRate(a.spec.Rate)
	if a.spec.Painting != nil {
		a.spec.Painting()
	}
}

// pulseAt is what the clock says at now, which it is stepped to.
func (a *Awake) pulseAt(now time.Time) Pulse {
	age := 0.0
	if !a.born.IsZero() {
		age = min(now.Sub(a.born).Seconds(), 3600)
	}
	return Pulse{Energy: a.energyNow(), Phase: a.phase, Age: max(age, 0), Awake: a.awakeNow(), Touched: a.touchedAt(a.last)}
}

// touchedAt says whether a touch holds the energy at 1 at now.
func (a *Awake) touchedAt(now time.Time) bool {
	return a.holds != 0 || now.Before(a.until)
}

// awakeNow says whether the region needs a frame, as the clock is stepped.
func (a *Awake) awakeNow() bool {
	return !a.paused && (a.energy > 0 || a.touchedAt(a.last))
}

// energyNow is the energy as the clock is stepped: from 0 to 1, whatever the spring does at its ends.
func (a *Awake) energyNow() float32 {
	return float32(min(max(a.energy, 0), 1))
}

// advance steps the clock from the time that it was stepped to, to now: the energy rises on the attack spring while the
// region is touched and eases to 0 on the release spring afterwards, each step exact, and the end of a touch inside the
// interval splits it. It does nothing for an interval of a region at rest.
func (a *Awake) advance(now time.Time) {
	if a.paused {
		return
	}
	if a.last.IsZero() {
		a.last = now
		return
	}
	phase := a.phase
	for a.last.Before(now) {
		end := now
		touched := a.touchedAt(a.last)
		if touched && a.holds == 0 && a.until.Before(end) {
			end = a.until
		}
		if a.energy == 0 && !touched {
			// At rest, and nothing touches it for the whole interval: nothing to step.
			a.last = now
			break
		}
		a.step(end.Sub(a.last).Seconds(), touched)
		a.last = end
	}
	a.phase = phase + min(a.phase-phase, maxPhaseStep)
}

// step moves the energy and the phase on by dt seconds towards what the touch says.
func (a *Awake) step(dt float64, touched bool) {
	spring, target := a.release, 0.0
	if a.easy {
		spring = a.quick
	}
	if touched {
		spring, target = attackSpring, 1.0
	}
	dx, v := spring.step(a.energy-target, a.velocity, dt)
	energy := target + dx
	if !touched && math.Abs(energy) < AwakeRest {
		// The tail is over: the energy is 0, which nothing will move again until the next touch. The phase has it so too, so
		// that a frame that comes long after the tail leaves the phase where one that comes sooner does.
		energy, v = 0, 0
	}
	a.phase += (a.energy + energy) / 2 * dt
	a.energy, a.velocity = energy, v
}
