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
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var epoch = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func at(ms int) time.Time { return epoch.Add(time.Duration(ms) * time.Millisecond) }

// quiet is a clock whose first frame starts no entrance, so that the tests of the touches see only those.
func quiet(tail time.Duration) *Awake { return NewAwake(AwakeSpec{Tail: tail, Entrance: -1}) }

// A region that nothing touches is at rest: no energy, no phase, no frame.
func TestARegionThatNothingTouchesIsAtRest(t *testing.T) {
	a := quiet(DesktopTail)
	for ms := 0; ms < 5000; ms += 16 {
		p := a.Advance(at(ms), false)
		if p.Energy != 0 || p.Phase != 0 || p.Awake || p.Touched {
			t.Fatalf("at %d ms: %+v", ms, p)
		}
	}
}

// A touch raises the energy to 1 on a spring that does not overshoot, holds it for the grace, and eases it to 0 across the
// tail: the clock is awake just before the tail ends and rests just after it, in a desktop (2 s), a phone (3 s) and a web page
// (8 s).
func TestATouchWakesTheRegionForTheTail(t *testing.T) {
	for _, tail := range []time.Duration{DesktopTail, PhoneTail, WebTail} {
		t.Run(tail.String(), func(t *testing.T) {
			a := quiet(tail)
			a.Advance(at(0), false)
			a.Poke(TouchState, at(0))
			var last float32
			for ms := 0; ms <= 130; ms += 16 {
				p := a.Advance(at(ms), false)
				if !p.Awake || !p.Touched || p.Energy < last || p.Energy > 1 {
					t.Fatalf("at %d ms the energy is %v after %v: %+v", ms, p.Energy, last, p)
				}
				last = p.Energy
			}
			if e := a.Energy(at(150)); e < 0.99 {
				t.Errorf("the energy is %v 150 ms after a touch", e)
			}
			if p := a.Advance(at(190), false); p.Energy < 0.995 || !p.Touched {
				t.Errorf("the grace does not hold the energy: %+v", p)
			}
			// Then it eases off, never up.
			last = 1
			end := int(tail.Milliseconds())
			for ms := 200; ms < end-50; ms += 16 {
				p := a.Advance(at(ms), false)
				if p.Energy > last || !p.Awake || p.Touched {
					t.Fatalf("at %d ms of %d: %+v after %v", ms, end, p, last)
				}
				last = p.Energy
			}
			if !a.Awake(at(end - 50)) {
				t.Errorf("at rest 50 ms before the end of the %v tail", tail)
			}
			if a.Awake(at(end + 50)) {
				t.Errorf("still awake 50 ms after the end of the %v tail", tail)
			}
			if p := a.Advance(at(end+60), false); p.Energy != 0 || p.Awake {
				t.Errorf("after the tail: %+v", p)
			}
		})
	}
}

// The energy eases off as a critically damped spring does, so that what moves decays as a spring settles: the curve is
// (1+u)·exp(-u) of the time of the release, which the tail is calibrated to end with a hundredth of the energy left.
func TestTheEnergyEasesOffOnASpring(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Poke(TouchKey, at(0))
	release := (DesktopTail - AwakeGrace).Seconds()
	for _, fraction := range []float64{0.1, 0.25, 0.5, 0.75, 0.9} {
		ms := int((AwakeGrace.Seconds() + fraction*release) * 1000)
		u := releaseSettle * fraction
		want := (1 + u) * math.Exp(-u)
		got := float64(a.Energy(at(ms)))
		// The release starts a hair under 1: the attack has not quite finished.
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%.0f %% of the way: the energy is %.4f, a spring has %.4f", fraction*100, got, want)
		}
	}
	// The last of it is a hundredth, which is not seen.
	if e := a.Energy(at(int(DesktopTail.Milliseconds()) - 30)); e > 2*AwakeRest || e == 0 {
		t.Errorf("the energy 30 ms before the end of the tail is %v", e)
	}
}

// A touch that lasts keeps the region awake for as long as it lasts, at full energy; the tail begins when it is let go. The
// kinds hold on their own.
func TestATouchThatLastsHoldsTheRegionAwake(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(0))
	a.Hold(TouchState, true, at(100))
	for _, ms := range []int{500, 5000, 60000} {
		if p := a.Advance(at(ms), false); !p.Awake || !p.Touched || p.Energy < 0.999 {
			t.Fatalf("at %d ms: %+v", ms, p)
		}
	}
	// One kind goes: the other holds.
	a.Hold(TouchPointer, false, at(61000))
	if p := a.Advance(at(65000), false); !p.Touched || p.Energy < 0.999 {
		t.Errorf("the state is still held: %+v", p)
	}
	if !a.Held(TouchState) || a.Held(TouchPointer) {
		t.Error("the kinds do not hold on their own")
	}
	a.Hold(TouchState, false, at(66000))
	if p := a.Advance(at(66000+int(DesktopTail.Milliseconds())-60), false); !p.Awake {
		t.Errorf("the tail of what was held ended early: %+v", p)
	}
	if p := a.Advance(at(66000+int(DesktopTail.Milliseconds())+60), false); p.Awake || p.Energy != 0 {
		t.Errorf("the tail of what was held did not end: %+v", p)
	}
	// Letting go of what is not held does nothing.
	a.Hold(TouchKey, false, at(70000))
	if a.Awake(at(70100)) {
		t.Error("letting go of what was not held woke the region")
	}
}

// A touch that comes while the region settles takes it up again from where it is, with no jump, and a touch that comes again
// before the grace is over does not shorten the tail.
func TestATouchWhileSettlingTakesTheEnergyUpFromWhereItIs(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Poke(TouchState, at(0))
	before := a.Energy(at(900))
	if before > 0.3 || before < 0.05 {
		t.Fatalf("the energy %v at 900 ms is not settling", before)
	}
	a.Poke(TouchScroll, at(900))
	if jump := a.Energy(at(900)); math.Abs(float64(jump-before)) > 1e-6 {
		t.Errorf("the energy jumped from %v to %v as it was touched", before, jump)
	}
	var last float32
	for ms := 900; ms <= 1100; ms += 16 {
		e := a.Energy(at(ms))
		if e+1e-6 < last {
			t.Errorf("at %d ms the energy fell from %v to %v while it was touched", ms, last, e)
		}
		last = e
	}
	if last < 0.99 {
		t.Errorf("the energy is %v 200 ms after the touch", last)
	}
	// The tail is that of the last touch.
	end := 900 + int(DesktopTail.Milliseconds())
	if !a.Awake(at(end-60)) || a.Awake(at(end+60)) {
		t.Error("the tail is not that of the last touch")
	}
}

// A pointer that moves for a long time keeps the energy at 1 between its events, which come every frame or every other one.
func TestAPointerThatMovesDoesNotMakeTheEnergySag(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	lowest := float32(1)
	for ms := 0; ms < 3000; ms += 16 {
		if ms%48 == 0 {
			a.Poke(TouchPointer, at(ms))
		}
		if p := a.Advance(at(ms), false); ms > 150 {
			lowest = min(lowest, p.Energy)
		}
	}
	if lowest < 0.999 {
		t.Errorf("the energy fell to %v while the pointer moved", lowest)
	}
}

// The phase is the clock of ambient motion: it advances in seconds while the energy is 1, more slowly as it eases off, and not
// at all at rest.
func TestThePhaseAdvancesOnlyWhileTheRegionIsAwake(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(0))
	// Frames of 20 ms, as a window draws them.
	frames := func(from, to int) {
		for ms := from; ms <= to; ms += 20 {
			a.Advance(at(ms), false)
		}
	}
	frames(20, 1000)
	start := a.Phase(at(1000))
	frames(1020, 2000)
	if got := a.Phase(at(2000)) - start; math.Abs(got-1) > 0.01 {
		t.Errorf("the phase advanced %v s in a second of full energy", got)
	}
	a.Hold(TouchPointer, false, at(2000))
	var rates []float64
	last := a.Phase(at(2000))
	for ms := 2000; ms < 5000; ms += 100 {
		frames(ms+20, ms+100)
		p := a.Phase(at(ms + 100))
		rates = append(rates, (p-last)/0.1)
		last = p
	}
	for i := 1; i < len(rates); i++ {
		if rates[i] > rates[i-1]+1e-9 {
			t.Fatalf("the phase speeds up while the region settles: %v", rates)
		}
	}
	if rates[len(rates)-1] != 0 || rates[0] < 0.9 {
		t.Errorf("the rates of the phase are %v", rates)
	}
	rest := a.Phase(at(5000))
	for _, ms := range []int{6000, 60000, 3600000} {
		if got := a.Phase(at(ms)); got != rest {
			t.Errorf("the phase moves at rest: %v, then %v", rest, got)
		}
	}
	// A frame that comes very late moves it on by a tenth of a second at the most.
	a.Poke(TouchState, at(3700000))
	before := a.Phase(at(3700000))
	if got := a.Phase(at(3700000+int(time.Hour.Milliseconds()))) - before; got > 0.4 {
		t.Errorf("a pause of an hour moves the phase by %v s", got)
	}
}

// The first frame of a region starts its entrance: full energy for the burst, then the energy eases to zero on the quick spring
// of an entrance, and the region is at rest as the entrance ends, and not for the tail of a touch after it. A region that has
// been shown does not start it again.
func TestTheFirstFrameStartsTheEntrance(t *testing.T) {
	a := NewAwake(AwakeSpec{})
	if a.Tail() != DesktopTail {
		t.Fatalf("the tail is %v", a.Tail())
	}
	// Nothing happens until it is drawn: the clock is made when the view is built.
	if a.Awake(at(0)) {
		t.Error("a region is awake before it is drawn")
	}
	p := a.Advance(at(500), false)
	if !p.Awake || p.Age != 0 {
		t.Fatalf("the first frame: %+v", p)
	}
	entrance := int(EntranceDefault.Milliseconds())
	burst := entrance - int(EntranceRelease.Milliseconds())
	for ms := 500 + 160; ms < 500+burst; ms += 50 {
		if p := a.Advance(at(ms), false); p.Energy < 0.99 || !p.Touched {
			t.Fatalf("the burst at %d ms: %+v", ms, p)
		}
	}
	if p := a.Advance(at(500+burst+30), false); p.Touched || p.Energy > 0.999 || p.Energy < 0.5 {
		t.Errorf("after the burst: %+v", p)
	}
	end := 500 + entrance
	if !a.Awake(at(end - 60)) {
		t.Errorf("the region rests before %d ms", end)
	}
	if a.Awake(at(end + 30)) {
		t.Errorf("the region does not rest at %d ms", end)
	}
	// 5 s after it rested.
	if got := a.Advance(at(end+5000), false); got.Awake || math.Abs(got.Age-float64(end+5000-500)/1000) > 0.001 {
		t.Errorf("long after: %+v", got)
	}
	// It is the entrance once.
	if a.Advance(at(end+6000), false).Awake {
		t.Error("the region starts its entrance again")
	}
}

// A region that says nothing of its entrance has EntranceDefault, one that does has what it says, EntranceBurst at the most, and
// one that has none (a negative entrance) is not awake as it is drawn. The entrance is all of what the region is awake for: its
// last frame comes as the entrance ends, whatever its length, in frames of any size.
func TestTheEntranceEndsWhenItsLengthIsOver(t *testing.T) {
	if got := NewAwake(AwakeSpec{}).spec.Entrance; got != EntranceDefault {
		t.Errorf("the entrance by default is %v", got)
	}
	if got := NewAwake(AwakeSpec{Entrance: time.Minute}).spec.Entrance; got != EntranceBurst {
		t.Errorf("an entrance of a minute is %v", got)
	}
	if got := NewAwake(AwakeSpec{Entrance: 300 * time.Millisecond}).spec.Entrance; got != 300*time.Millisecond {
		t.Errorf("an entrance of 300 ms is %v", got)
	}
	if NewAwake(AwakeSpec{Entrance: -1}).Awake(at(0)) || quiet(DesktopTail).Advance(at(10), false).Awake {
		t.Error("a region without an entrance is awake as it is drawn")
	}
	for _, length := range []time.Duration{EntranceDefault, AvatarEntrance, EntranceBurst} {
		for _, step := range []int{8, 16, 33, 50} {
			a := NewAwake(AwakeSpec{Entrance: length})
			last := -1
			for ms := 0; ms <= 3000; ms += step {
				if p := a.Advance(at(ms), false); p.Awake {
					last = ms
				}
			}
			if limit := int(length.Milliseconds()); last < limit-int(EntranceRelease.Milliseconds()) || last > limit+step {
				t.Errorf("an entrance of %v, in frames of %d ms, is awake until %d ms", length, step, last)
			}
		}
	}
}

// A touch while the burst of the entrance goes on joins it: the region is at full energy, and a pointer that is where the window
// opened, which the toolkit reports as it comes, is not a person whose touch has the tail follow. The region rests as the
// entrance ends, as one that nothing touched does, whatever the touch is.
func TestATouchInTheBurstJoinsTheEntrance(t *testing.T) {
	entrance := int(EntranceDefault.Milliseconds())
	for _, kind := range []Touch{TouchPointer, TouchKey, TouchScroll, TouchState} {
		a := NewAwake(AwakeSpec{})
		a.Advance(at(0), false)
		a.Poke(kind, at(1))
		a.Poke(kind, at(100))
		a.Hold(kind, true, at(120))
		a.Hold(kind, false, at(200))
		if p := a.Advance(at(entrance+40), false); p.Awake {
			t.Errorf("touch %d in the burst: awake at the end of the entrance: %+v", kind, p)
		}
	}
	// A pointer that is held from the start of the entrance to its end does not rest: the region is touched while it is.
	a := NewAwake(AwakeSpec{})
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(1))
	if p := a.Advance(at(entrance+2000), false); !p.Awake || p.Energy < 0.999 {
		t.Errorf("a pointer that is over the region: %+v", p)
	}
}

// What touches the region after the burst of its entrance is a touch: the energy rises, and the tail follows it. A change of the
// state does not end the entrance in its release, which is the page arriving, but does after it. Held in the burst and let go after
// it, a touch has the tail follow as it is let go.
func TestATouchAfterTheBurstHasTheTailFollow(t *testing.T) {
	entrance := int(EntranceDefault.Milliseconds())
	burst := entrance - int(EntranceRelease.Milliseconds())
	tail := int(DesktopTail.Milliseconds())
	restsAt := func(a *Awake, from int) int {
		last := -1
		for ms := from; ms <= from+2*tail; ms += 10 {
			if a.Advance(at(ms), false).Awake {
				last = ms
			}
		}
		return last
	}
	for _, kind := range []Touch{TouchPointer, TouchKey, TouchScroll} {
		for _, when := range []int{burst + 10, entrance - 10, entrance + 10, entrance + 1000} {
			a := NewAwake(AwakeSpec{})
			a.Advance(at(0), false)
			a.Advance(at(when-5), false)
			a.Poke(kind, at(when))
			// The entrance is held to its end, and a touch after it for the grace: the tail follows the later.
			want := max(entrance, when+int(AwakeGrace.Milliseconds())) + tail - int(AwakeGrace.Milliseconds())
			if got := restsAt(a, when); got < want-100 || got > want+50 {
				t.Errorf("touch %d at %d ms: awake until %d ms, want about %d", kind, when, got, want)
			}
		}
	}
	// A change of the state joins the entrance in its release; a later one is a touch.
	a := NewAwake(AwakeSpec{})
	a.Advance(at(0), false)
	a.Advance(at(burst+10), false)
	a.Poke(TouchState, at(burst+20))
	if got := restsAt(a, burst+20); got > entrance+40 {
		t.Errorf("a change of the state in the release of the entrance: awake until %d ms", got)
	}
	a = NewAwake(AwakeSpec{})
	a.Advance(at(0), false)
	a.Advance(at(entrance+500), false)
	a.Poke(TouchState, at(entrance+510))
	if got := restsAt(a, entrance+510); got < entrance+510+tail-100 {
		t.Errorf("a change of the state after the entrance: awake until %d ms", got)
	}
	// Held in the burst and let go after it.
	a = NewAwake(AwakeSpec{})
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(50))
	a.Advance(at(entrance+300), false)
	a.Hold(TouchPointer, false, at(entrance+310))
	if got := restsAt(a, entrance+310); got < entrance+310+tail-100 {
		t.Errorf("a touch held through the entrance and let go: awake until %d ms", got)
	}
}

// awakeUntil is the last time in [from, to], in milliseconds, that the region is awake at, looked at every 10 ms.
func awakeUntil(a *Awake, from, to int) int {
	last := -1
	for ms := from; ms <= to; ms += 10 {
		if a.Advance(at(ms), false).Awake {
			last = ms
		}
	}
	return last
}

// A region that names its arrival, as the pictures of the modes do, which settle by themselves after a touch, has what touches it
// in its first frames join the entrance, and the tail of a touch follow what touches it after that, whether it comes in the burst or
// after it, and the change of its state too: it rests as the entrance ends only where nothing touched it but the window arriving. A
// touch in the entrance has the tail follow the end of the whole entrance, release included (as it did before the release was quick),
// and a touch after it has the tail follow the touch.
func TestARegionThatNamesItsArrivalHasTheTailFollowATouchAfterIt(t *testing.T) {
	arrival := int(EntranceArrival.Milliseconds())
	entrance := int(EntranceBurst.Milliseconds())
	burst := entrance - int(EntranceRelease.Milliseconds())
	grace := int(AwakeGrace.Milliseconds())
	tail := int(DesktopTail.Milliseconds())
	spec := AwakeSpec{Entrance: EntranceBurst, Arrival: EntranceArrival}
	for _, kind := range []Touch{TouchPointer, TouchKey, TouchScroll, TouchState} {
		a := NewAwake(spec)
		a.Advance(at(0), false)
		a.Poke(kind, at(1))
		a.Poke(kind, at(arrival-60))
		a.Hold(kind, true, at(arrival-50))
		a.Hold(kind, false, at(arrival-20))
		if got := awakeUntil(a, 0, entrance+3000); got > entrance+40 {
			t.Errorf("touch %d in the arrival: awake until %d ms, after the %d ms of the entrance", kind, got, entrance)
		}
		for _, when := range []int{arrival + 20, 700, burst - 10, burst + 50, entrance - 10, entrance + 10} {
			b := NewAwake(spec)
			b.Advance(at(0), false)
			b.Advance(at(when-5), false)
			b.Poke(kind, at(when))
			// A touch of a person holds the energy to the end of the whole entrance, and the touch does after it, for the grace: the
			// tail follows the later.
			want := max(entrance, when+grace) + tail - grace
			if got := awakeUntil(b, when, when+2*tail+burst); got < want-100 || got > want+50 {
				t.Errorf("touch %d at %d ms: awake until %d ms, want about %d", kind, when, got, want)
			}
		}
	}
	// A pointer that is held from the arrival to the end of it keeps the region awake, and the tail follows when it is let go, as it
	// does where the region has no arrival.
	a := NewAwake(spec)
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(10))
	a.Advance(at(arrival+500), false)
	a.Hold(TouchPointer, false, at(arrival+510))
	if got, want := awakeUntil(a, arrival+510, arrival+510+2*tail), max(entrance, arrival+510+grace)+tail-grace; got < want-100 || got > want+50 {
		t.Errorf("a touch held through the arrival and let go: awake until %d ms, want about %d", got, want)
	}
	// An arrival is in the burst at the most.
	b := NewAwake(AwakeSpec{Entrance: EntranceBurst, Arrival: time.Hour})
	b.Advance(at(0), false)
	b.Poke(TouchPointer, at(burst-10))
	if got := awakeUntil(b, burst-10, burst+3*tail); got > entrance+40 {
		t.Errorf("a touch in the burst of a region whose arrival is longer than it: awake until %d ms", got)
	}
}

// A region that asks for no quick release (a negative EntranceRelease) holds its energy for the whole of the entrance and has the
// tail of a touch follow it, and a touch in it does not change that.
func TestAnEntranceWithoutAQuickReleaseHasTheTailFollow(t *testing.T) {
	a := NewAwake(AwakeSpec{Entrance: 500 * time.Millisecond, EntranceRelease: -1})
	a.Advance(at(0), false)
	if p := a.Advance(at(480), false); p.Energy < 0.999 || !p.Touched {
		t.Errorf("the entrance: %+v", p)
	}
	end := 500 + int(DesktopTail.Milliseconds()) - int(AwakeGrace.Milliseconds())
	if !a.Awake(at(end - 80)) {
		t.Errorf("rests before %d ms", end)
	}
	if a.Awake(at(end + 80)) {
		t.Errorf("does not rest at %d ms", end)
	}
	b := NewAwake(AwakeSpec{Entrance: 500 * time.Millisecond, EntranceRelease: -1})
	b.Advance(at(0), false)
	b.Poke(TouchPointer, at(100))
	if !b.Awake(at(end - 80)) {
		t.Error("a touch in the entrance rests the region sooner")
	}
}

// A pause moves the entrance with it: what comes in the burst after the pause joins it, and what comes after the burst does not.
func TestThePauseMovesTheEntranceWithIt(t *testing.T) {
	entrance := int(EntranceDefault.Milliseconds())
	burst := entrance - int(EntranceRelease.Milliseconds())
	a := NewAwake(AwakeSpec{})
	a.Advance(at(0), false)
	a.Pause(true, at(100))
	a.Pause(false, at(100+60000))
	a.Poke(TouchPointer, at(100+60000+100))
	if p := a.Advance(at(60000+entrance+40), false); p.Awake {
		t.Errorf("a touch in the burst after the pause: %+v", p)
	}
	b := NewAwake(AwakeSpec{})
	b.Advance(at(0), false)
	b.Pause(true, at(100))
	b.Pause(false, at(100+60000))
	b.Poke(TouchPointer, at(100+60000+(burst-100)+20))
	if p := b.Advance(at(60000+entrance+40), false); !p.Awake {
		t.Errorf("a touch after the burst after the pause: %+v", p)
	}
}

// The age of a region is the time that the window has shown it, and a pause is not that time: a window that loses the focus in the
// middle of the entrance of the map comes back to the water where it was (Pulse.Age is what the reveal of the water is a function
// of), and not to the water at the end of its reveal, which an age that counted the pause would give it. It holds while the region is
// paused, goes on from where it stopped, and ends the entrance as late as the pause was long.
func TestThePauseIsNotCountedInTheAgeOfTheEntrance(t *testing.T) {
	for _, pause := range []int{2_000, 5_000, 600_000} {
		a := NewAwake(AwakeSpec{Entrance: EntranceBurst})
		a.Advance(at(1000), false)
		stopped := a.Advance(at(1400), false)
		if math.Abs(stopped.Age-0.4) > 1e-9 || !stopped.Awake {
			t.Fatalf("400 ms into the entrance: %+v", stopped)
		}
		a.Pause(true, at(1400))
		for _, ms := range []int{pause / 4, pause / 2, pause - 1} {
			if p := a.Advance(at(1400+ms), false); p.Age != stopped.Age || p.Awake {
				t.Fatalf("a pause of %d ms, %d ms into it: %+v, the age was %v when it stopped", pause, ms, p, stopped.Age)
			}
		}
		a.Pause(false, at(1400+pause))
		if p := a.Advance(at(1400+pause), false); math.Abs(p.Age-stopped.Age) > 1e-9 || !p.Awake {
			t.Fatalf("a pause of %d ms: the age is %+v as the window is back, it was %v when it stopped", pause, p, stopped.Age)
		}
		if p := a.Advance(at(1400+pause+300), false); math.Abs(p.Age-0.7) > 1e-9 {
			t.Errorf("a pause of %d ms: the age is %v 300 ms after it, want 0.7", pause, p.Age)
		}
		// The entrance has the time that it has left, and the region rests as it ends, not before and not a pause later.
		left := int(EntranceBurst.Milliseconds()) - 400
		if !a.Awake(at(1400 + pause + left - 120)) {
			t.Errorf("a pause of %d ms: the entrance ended before its time", pause)
		}
		if a.Advance(at(1400+pause+left+60), false).Awake {
			t.Errorf("a pause of %d ms: the region is awake after its entrance", pause)
		}
		// The age goes on growing at rest, from where the pause left it.
		if p := a.Advance(at(1400+pause+10_000), false); math.Abs(p.Age-(0.4+10)) > 1e-9 {
			t.Errorf("a pause of %d ms: the age is %v 10 s after it, want 10.4", pause, p.Age)
		}
	}
	// Pausing twice and going on twice change nothing: the pause that counts is the first and its end.
	a := NewAwake(AwakeSpec{Entrance: EntranceBurst})
	a.Advance(at(0), false)
	a.Pause(true, at(300))
	a.Pause(true, at(900))
	a.Pause(false, at(3300))
	a.Pause(false, at(5000))
	if p := a.Advance(at(3300), false); math.Abs(p.Age-0.3) > 1e-9 {
		t.Errorf("paused twice, and gone on twice: the age is %v, want 0.3", p.Age)
	}
}

// With less motion nothing moves and the region is never awake, however it is touched; its energy and its tail are gone
// when the motion comes back, and a touch is held through.
func TestARegionThatMovesLessIsNeverAwake(t *testing.T) {
	a := NewAwake(AwakeSpec{})
	if p := a.Advance(at(0), true); p != (Pulse{}) {
		t.Fatalf("%+v", p)
	}
	a.Hold(TouchPointer, true, at(100))
	a.Poke(TouchState, at(200))
	if p := a.Advance(at(300), true); p != (Pulse{}) {
		t.Fatalf("%+v", p)
	}
	// It begins when the motion is back: the entrance, with the pointer held.
	if p := a.Advance(at(400), false); !p.Awake || !p.Touched {
		t.Fatalf("%+v", p)
	}
	if p := a.Advance(at(20000), false); !p.Awake || p.Energy < 0.999 {
		t.Errorf("the pointer is held, and the region is not awake: %+v", p)
	}
	if p := a.Advance(at(20100), true); p != (Pulse{}) {
		t.Errorf("%+v", p)
	}
}

// A paused region, whose window is hidden or has lost the focus, stops at once: no energy moves, no phase, no frame. It goes
// on from where it was, with its tail whole, when the window is back.
func TestAPausedRegionStopsAtOnceAndGoesOnFromWhereItWas(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Poke(TouchState, at(0))
	frozen := a.Advance(at(700), false)
	a.Pause(true, at(700))
	if !a.Paused() {
		t.Fatal("not paused")
	}
	for _, ms := range []int{800, 5000, 600000} {
		p := a.Advance(at(ms), false)
		if p.Awake || p.Energy != frozen.Energy || p.Phase != frozen.Phase {
			t.Fatalf("at %d ms: %+v, it was %+v when it stopped", ms, p, frozen)
		}
	}
	if a.Awake(at(700000)) || a.Energy(at(700000)) != frozen.Energy {
		t.Error("a paused region moves")
	}
	a.Pause(false, at(700000))
	if p := a.Advance(at(700000), false); !p.Awake || p.Energy != frozen.Energy {
		t.Fatalf("back: %+v, it was %+v", p, frozen)
	}
	// The tail goes on: what remained of it is still there, and no more.
	end := 700000 + int(DesktopTail.Milliseconds()) - 700
	if !a.Awake(at(end - 60)) {
		t.Error("the tail was lost with the pause")
	}
	if a.Awake(at(end + 60)) {
		t.Error("the tail was longer for the pause")
	}
	// Pausing twice, or going on twice, changes nothing.
	a.Pause(false, at(end+100))
	a.Pause(true, at(end+200))
	a.Pause(true, at(end+300))
	if !a.Paused() {
		t.Error("pausing twice went on")
	}
}

// A touch inside a pause (a task that ends while the window is hidden, a pointer that moves over a window that has lost the focus)
// lasts from the time that the window is back, as long as a touch lasts, whatever the length of the pause or the time into it
// that the touch was made: the time that it is paused is not counted, and the touch is not counted twice for being made in it.
func TestATouchInAPauseLastsFromTheTimeThatTheWindowIsBack(t *testing.T) {
	for _, pause := range []int{10_000, 60_000, 3_600_000} {
		for _, into := range []int{0, pause / 2, pause - 1000} {
			a := quiet(DesktopTail)
			a.Advance(at(0), false)
			a.Pause(true, at(100))
			a.Poke(TouchState, at(100+into))
			a.Hold(TouchPointer, true, at(100+into))
			a.Hold(TouchPointer, false, at(100+into))
			back := 100 + pause
			a.Pause(false, at(back))
			if !a.Awake(at(back)) {
				t.Errorf("a pause of %d ms, a touch %d ms into it: not awake as the window is back", pause, into)
			}
			if !a.Awake(at(back + int(AwakeGrace.Milliseconds()) - 100)) {
				t.Errorf("a pause of %d ms, a touch %d ms into it: its tail was cut", pause, into)
			}
			// It lasts as long as a touch does, and no longer for the pause or for the time into it.
			if a.Advance(at(back+int(AwakeGrace.Milliseconds())+int(DesktopTail.Milliseconds())+2000), false).Awake {
				t.Errorf("a pause of %d ms, a touch %d ms into it: awake long after a touch ends", pause, into)
			}
		}
	}
}

// A pause that keeps a touch: the pointer was over the region and the window loses the focus, and then the window is back
// with the pointer still over it.
func TestAPauseHoldsTheTouchesThatWereHeld(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(0))
	a.Advance(at(300), false)
	a.Pause(true, at(300))
	a.Pause(false, at(9000))
	if p := a.Advance(at(9100), false); !p.Awake || !p.Touched {
		t.Errorf("%+v", p)
	}
}

// An event that is dated before the last frame, as the clock of an event and that of a frame may differ by a hair, is taken at
// the time of the clock: the springs never run backwards.
func TestEventsNeverRunTheClockBackwards(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(1000), false)
	a.Poke(TouchState, at(900))
	a.Hold(TouchKey, true, at(800))
	if p := a.Advance(at(1100), false); !p.Awake || p.Energy <= 0 {
		t.Errorf("%+v", p)
	}
	if got := a.Phase(at(500)); got < 0 || got > 1 {
		t.Errorf("the phase of an earlier time is %v", got)
	}
}

// The tails of the interfaces are held to what the policy says.
func TestTheTailsAreThoseOfThePolicy(t *testing.T) {
	if DesktopTail != 2*time.Second || PhoneTail != 3*time.Second || WebTail != 8*time.Second || EntranceBurst > 1400*time.Millisecond {
		t.Errorf("the tails are %v, %v and %v, and the entrance %v", DesktopTail, PhoneTail, WebTail, EntranceBurst)
	}
	// A tail shorter than two graces is lengthened to them, so that there is time to ease off.
	if got := NewAwake(AwakeSpec{Tail: time.Millisecond}).Tail(); got != 2*AwakeGrace {
		t.Errorf("a tail of a millisecond is %v", got)
	}
}

// A drawing that ticks the clock asks for frames while the region is awake, and for none at rest: the Tester counts the frames
// that it draws.
func TestAnAwakeRegionDrawsFramesAndARestingOneDrawsNone(t *testing.T) {
	var wake *Awake
	var drawn int
	var last Pulse
	painted := 0
	still := false
	env := testEnv(t, false)
	build := func(k Ctx) {
		c := ui.Current()
		wake = NewAwake(AwakeSpec{Painting: func() { painted++ }})
		box := ui.Box().Style(s.Width(200), s.Height(100))
		box.Draw(func(p *ui.Painter, _ ui.Rect) {
			drawn++
			last = wake.Tick(p, still)
		})
		box.OnHover(func(in bool) {
			wake.Hold(TouchPointer, in, c.Now())
			box.Repaint()
		})
		box.OnPointerMove(func(_, _ float32) {
			wake.Poke(TouchPointer, c.Now())
			box.Repaint()
		})
	}
	tester := newTester(t, env, build, 400, 300, motionOptions(false))
	tester.Frame()
	// The entrance: frames for as long as it lasts, about thirty a second, and none after it.
	before := drawn
	tester.Advance(time.Second)
	if want := EntranceDefault.Seconds() * AwakeRate; float64(drawn-before) < want*0.8 || float64(drawn-before) > want*1.35 {
		t.Errorf("%d frames in the entrance of %v, want about %.0f", drawn-before, EntranceDefault, want)
	}
	tester.Advance(4 * time.Second)
	if last.Awake {
		t.Fatalf("awake after the entrance and its tail: %+v", last)
	}
	rest := drawn
	paintedAtRest := painted
	tester.Advance(10 * time.Second)
	if drawn-rest > 1 {
		t.Errorf("%d frames drawn at rest in 10 s", drawn-rest)
	}
	if painted != paintedAtRest {
		t.Errorf("the window was told of %d frames at rest", painted-paintedAtRest)
	}
	// The pointer comes: frames while it is over, and then the tail, and then none.
	tester.MoveTo(ui.Point{X: 50, Y: 50})
	before = drawn
	tester.Advance(5 * time.Second)
	if frames := drawn - before; frames < 140 {
		t.Errorf("%d frames in 5 s under the pointer, want about 150", frames)
	}
	if !last.Awake || last.Energy < 0.999 {
		t.Errorf("the pointer is over, and the region is not at full energy: %+v", last)
	}
	tester.MoveTo(ui.Point{X: 350, Y: 250})
	tester.Advance(time.Second)
	if !last.Awake || last.Energy >= 1 {
		t.Errorf("the tail after the pointer left: %+v", last)
	}
	tester.Advance(3 * time.Second)
	if last.Awake {
		t.Errorf("awake 4 s after the pointer left: %+v", last)
	}
	rest = drawn
	tester.Advance(10 * time.Second)
	if drawn-rest > 1 {
		t.Errorf("%d frames drawn at rest after the pointer left", drawn-rest)
	}
}

// With less motion no frame is asked for at all, however the pointer touches the region.
func TestARegionThatMovesLessAsksForNoFrames(t *testing.T) {
	var wake *Awake
	var drawn int
	env := testEnv(t, true)
	build := func(k Ctx) {
		c := ui.Current()
		wake = k.NewAwake(AwakeSpec{})
		box := ui.Box().Style(s.Width(200), s.Height(100))
		box.Draw(func(p *ui.Painter, _ ui.Rect) {
			drawn++
			wake.Tick(p, env.Theme().Still(p.ReduceMotion()))
		})
		box.OnHover(func(in bool) {
			wake.Hold(TouchPointer, in, c.Now())
			box.Repaint()
		})
	}
	tester := newTester(t, env, build, 400, 300, motionOptions(true))
	tester.Frame()
	tester.MoveTo(ui.Point{X: 50, Y: 50})
	before := drawn
	tester.Advance(5 * time.Second)
	if drawn-before > 2 {
		t.Errorf("%d frames drawn with less motion", drawn-before)
	}
}

// The clock allocates nothing in a frame: it is a few numbers.
func TestTheClockAllocatesNothing(t *testing.T) {
	a := NewAwake(AwakeSpec{})
	now := at(0)
	allocations := testing.AllocsPerRun(1000, func() {
		now = now.Add(16 * time.Millisecond)
		a.Poke(TouchPointer, now)
		a.Hold(TouchState, true, now)
		a.Advance(now, false)
		a.Hold(TouchState, false, now)
		a.Energy(now)
		a.Phase(now)
		a.Awake(now)
	})
	if allocations != 0 {
		t.Errorf("%v allocations in a step of the clock", allocations)
	}
}

// A region that rests at once, as one whose frames are dear does, stops with the touch and not after the tail; one that is
// touched does not rest, and the next touch wakes it as ever.
func TestARegionThatRestsAtOnceStopsWithTheTouch(t *testing.T) {
	a := quiet(DesktopTail)
	a.Advance(at(0), false)
	a.Hold(TouchPointer, true, at(0))
	a.Advance(at(500), false)
	a.Rest(at(500))
	if p := a.Advance(at(520), false); !p.Awake || p.Energy < 0.999 {
		t.Fatalf("a region that is touched rests: %+v", p)
	}
	a.Hold(TouchPointer, false, at(600))
	// The grace of the touch that ended goes by, and then it rests at once, with 1.8 s of the tail still to go.
	a.Advance(at(700), false)
	if p := a.Advance(at(850), false); !p.Awake || p.Touched {
		t.Fatalf("the grace of the touch: %+v", p)
	}
	a.Rest(at(850))
	if p := a.Advance(at(870), false); p.Awake || p.Energy != 0 {
		t.Errorf("the region does not rest: %+v", p)
	}
	phase := a.Phase(at(870))
	if got := a.Phase(at(5000)); got != phase {
		t.Errorf("the phase goes on at rest: %v, then %v", phase, got)
	}
	a.Poke(TouchKey, at(6000))
	if p := a.Advance(at(6100), false); !p.Awake || p.Energy <= 0 {
		t.Errorf("a touch does not wake the region that rested: %+v", p)
	}
}
