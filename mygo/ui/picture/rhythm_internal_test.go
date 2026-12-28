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

// The parts of the rhythm (rhythm.go, rhythm_motion.go, rhythm_stage.go) that need no window: the numbers that it moves by, which the
// web interface has as well (a table of both is held to the same values in mygo/web/src/rhythm-motion.test.ts), the springs that answer
// its blows and that end a piece, the hits and waves, the memory of a picture, the notes that rise by themselves, and where the parts of
// the stage stand.

import (
	"math"
	"runtime"
	"slices"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// rhythmNear says that got is want, within tol of it (and of its size, for the large).
func rhythmNear(got, want, tol float64) bool {
	return math.Abs(got-want) <= tol*math.Max(1, math.Abs(want))
}

// The hash is made of integer arithmetic, which Go and TypeScript do alike: what each bar, mote and spark has of its own is the same in
// every frame and on every client. These are the numbers that the table of rhythm-motion.test.ts holds the web interface to.
func TestTheHashOfTheStageIsTheSameOnEveryClient(t *testing.T) {
	for _, c := range []struct{ a, b, want uint32 }{
		{0, 0, 3006001144}, {1, 0, 2284793157}, {0, 1, 2657694426}, {7, 0x0707, 758014906}, {3, 0xBA5, 1354761323},
		{0xFFFFFFFF, 0xFFFFFFFF, 3321448075}, {123456789, 987654321, 1354314542}, {9, 17, 2077074499},
	} {
		if got := rhythmHash(c.a, c.b); got != c.want {
			t.Errorf("rhythmHash(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	h := rhythmHash(5, 0xBA5)
	for k, want := range map[uint32]float64{1: 0.834976, 2: 0.219894, 3: 0.112457, 4: 0.077362} {
		if got := rhythmUnit(h, k); !rhythmNear(float64(got), want, 1e-5) {
			t.Errorf("rhythmUnit(%d, %d) = %v, want %v", h, k, got, want)
		}
	}
	// A unit is a number from 0 up to 1, whatever it is made of, and the units of one seed are not one number.
	seen := map[float32]bool{}
	for i := range uint32(500) {
		for k := range uint32(8) {
			u := rhythmUnit(rhythmHash(i, 0xBA5), k+1)
			if u < 0 || u >= 1 {
				t.Fatalf("rhythmUnit(%d, %d) = %v", i, k+1, u)
			}
			seen[u] = true
		}
	}
	if len(seen) < 3500 {
		t.Errorf("4000 units are %d numbers: the hash repeats itself", len(seen))
	}
}

// What the stage is made of, pinned to the numbers that rhythm-motion.test.ts has for the web interface.
func TestTheNumbersOfTheStageAreTheSameOnEveryClient(t *testing.T) {
	check := func(name string, got, want float64) {
		t.Helper()
		if !rhythmNear(got, want, 1e-4) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	for _, c := range [][3]float32{{0, 10, 1}, {10, 10, 0.367879}, {25, 40, 0.676634}, {-25, 40, 0.676634}, {64, 64, 0.367879}} {
		check("rhythmBump", float64(rhythmBump(c[0], c[1])), float64(c[2]))
	}
	for _, c := range [][2]float32{{0, 0}, {0.25, 0.578125}, {0.5, 0.875}, {1, 1}, {1.5, 1}} {
		check("rhythmOut", float64(rhythmOut(c[0])), float64(c[1]))
	}
	// What each spring of the stage answers to a blow, and where each moves a value that is set from 0 to 1.
	blows := []struct {
		name string
		blow rhythmBlow
		want [3]float64
	}{
		{"pad", padBlow, [3]float64{0.47443, 0.35353, 0.00103}},
		{"bar", barBlow, [3]float64{0.39246, 0.76080, -0.00768}},
		{"beat", beatBlow, [3]float64{0.29750, 0.95141, -0.01064}},
		{"flash", flashBlow, [3]float64{0.57943, 0.45443, 0.00038}},
	}
	for _, b := range blows {
		for i, at := range []float32{0.01, 0.1, 0.4} {
			check(b.name+" blow", float64(b.blow.at(at)), b.want[i])
		}
	}
	steps := []struct {
		name   string
		spring kit.Spring
		want   [4]float64
	}{
		{"sink", sinkSpring, [4]float64{0.28018, 0.89123, 1.00267, 1}},
		{"settle", settleSpring, [4]float64{0.17064, 0.71268, 1.01409, 0.99999}},
		{"hit", hitSpring, [4]float64{0.52737, 1.09064, 1.00074, 1}},
		{"lamp", lampSpring, [4]float64{0.81280, 0.99901, 1, 1}},
		{"tone", toneSpring, [4]float64{0.59399, 0.98265, 1, 1}},
		{"afterglow", afterglowSpec, [4]float64{0.41306, 0.92467, 0.99985, 1}},
	}
	for _, s := range steps {
		for i, at := range []float32{0.05, 0.15, 0.4, 1} {
			check("step of the "+s.name, float64(rhythmStep(s.spring, at)), s.want[i])
		}
	}
	bar := newRhythmBar(10, 106)
	for name, c := range map[string][2]float32{"u": {bar.u, 0.09524}, "arch": {bar.arch, 0.28687}, "run": {bar.run, 0.07915}, "amp": {bar.amp, 0.27592},
		"calm": {bar.calm, 0.09548}, "stuck": {bar.stuck, 0.04368}, "paused": {bar.paused, 0.11721}, "a": {bar.a, 1.93211}, "b": {bar.b, 2.67366},
		"offA": {bar.offA, 0.18713}, "offB": {bar.offB, 0.03966}, "offGap": {bar.offGap, 0.45929}, "delay": {bar.delay, 0.28675}} {
		check("bar "+name, float64(c[0]), float64(c[1]))
	}
	if bar.jam {
		t.Error("bar 10 of 106 sticks up after a failure, where the table of the web interface says that it does not")
	}
	for _, i := range []int{0, 2, 8, 17, 19, 26, 37, 42, 43, 45, 46, 47, 53, 57, 63, 72, 80, 82, 84, 98, 104} {
		if !newRhythmBar(i, 106).jam {
			t.Errorf("bar %d of 106 does not stick up after a failure, where the table of the web interface says that it does", i)
		}
	}
	check("the groove of a removal that waits", float64(waitingGroove), 0.4)
	check("bar wave", float64(bar.wave(3.7)), 0.68740)
	check("bar live", float64(bar.live(3.7, 0.8)), 0.23088)
	check("bar gap", float64(bar.gap(3.7, 0.8)), 6.33130)
	check("bar live", float64(bar.live(12.25, 1)), 0.09907)
	check("bar gap", float64(bar.gap(12.25, 1)), 7.14202)
	check("level", float64(rhythmLevel(0xA0, 3.7, 0.8)), 0.49538)
	check("level", float64(rhythmLevel(0xA1, 1.25, 1)), 0.56145)
	check("level at rest", float64(rhythmLevel(0xA1, 1.25, 0)), 0.23576)
	check("cap", float64(rhythmCap(0xA0, 3.7, 0.8)), 1.66859)
	check("cap", float64(rhythmCap(0xA1, 1.25, 1)), 2.42186)
	for _, c := range []struct {
		phase float64
		e     float32
		pad   int
		want  float64
	}{{0.1, 1, 0, 0.62476}, {0.1, 1, 1, 0}, {0.1, 1, 2, 0}, {0.1, 1, 3, 0}, {0.5, 0.5, 0, 0}, {0.5, 0.5, 1, 0.33455}, {0.5, 0.5, 2, 0}, {0.5, 0.5, 3, 0.33455},
		{1.7, 1, 0, 0.84190}, {1.7, 1, 2, 0.84190}, {3.3, 0.8, 1, 0.26949}, {3.3, 0.8, 3, 0.26949}} {
		check("pad", float64(rhythmPad(c.phase, c.e, c.pad)), c.want)
	}
	check("aim", float64(rhythmAim(3, 9, 5.5, 0.7)), -0.19141)
	check("aim", float64(rhythmAim(0, 9, 2.2, 1)), -0.04012)
	check("aim at rest", float64(rhythmAim(7, 9, 2.2, 0)), 0.12)
	check("lamp", float64(rhythmLamp(3, 5.5, 0.7)), 0.95352)
	for _, c := range []struct {
		at         float32
		seed       uint32
		want, wish float64
	}{{0, 0x51C, 1, 0}, {0.05, 0x51C, 1, 0}, {0.1, 0x51C, 0.3, 0}, {0.2, 0x51C, 0.3, 0}, {0.33, 0x51C, 0.3, 0}, {0.5, 0x51C, 0.3, 0}, {0.7, 0x51C, 0.3, 0},
		{0.89, 0x51C, 1, 0}, {0.9, 0x51C, 1, 0}, {1.4, 0x51C, 1, 0}, {0, 0x51F, 0.3, 0}, {0.33, 0x51F, 1, 0}, {0.7, 0x51F, 1, 0}} {
		check("flicker", float64(rhythmFlicker(c.at, c.seed)), c.want)
	}
	check("fold", float64(rhythmFold(4.4, 0.6, 2, 1)), 0.59957)
	check("fold", float64(rhythmFold(0.7, 1, 0, 0)), 0.97858)
	mote := newRhythmMote(5, 4.5, 0.7, 226, 112, 40, 212)
	for name, c := range map[string][2]float32{"x": {mote.x, 324.91089}, "y": {mote.y, 133.86371}, "size": {mote.size, 2.18022}, "dx": {mote.dx, -4.75318}, "dy": {mote.dy, 4.20168}, "twinkle": {mote.twinkle, 0.45678}} {
		check("mote "+name, float64(c[0]), float64(c[1]))
	}
	turn, grow, bob := rhythmPose(2.2, 0.9, 0.3, 0.2)
	check("pose turn", float64(turn), -0.03888)
	check("pose grow", float64(grow), 1.03574)
	check("pose bob", float64(bob), -1.79645)
	check("baton", float64(rhythmBaton(3.1, 0.8)), 0.67722)
	check("baton", float64(rhythmBaton(0.4, 1)), 0.82364)
	check("baton at rest", float64(rhythmBaton(0.4, 0)), 0.55)
	check("pump", float64(rhythmPump(3.1, 0.8)), 0.43674)
	check("shiver", float64(rhythmShiver(3.13, 0.8, 1)), 0.70639)
	dx, dy, size, fade, ok := rhythmSpark(0xDEADBEEF, 3, 0.7, 0.31)
	if !ok {
		t.Fatal("the spark is over at 0.31 s")
	}
	check("spark dx", float64(dx), 38.37691)
	check("spark dy", float64(dy), -1.59979)
	check("spark size", float64(size), 4.21777)
	check("spark fade", float64(fade), 0.44491)
	if _, _, _, _, ok := rhythmSpark(0xDEADBEEF, 3, 0.7, 0.9); ok {
		t.Error("the spark lives on at 0.9 s, which is longer than any of them")
	}
	if n := rhythmSparks(0.7); n != 11 {
		t.Errorf("a hit of 0.7 throws %d sparks, want 11", n)
	}
	for _, c := range []struct{ t, rise, fade float32 }{{0.5, 0.65972, 1}, {0.05, 0.08160, 0.34722}, {1.1, 0.99306, 0.18519}} {
		rise, fade := rhythmRise(c.t, 1.2)
		check("rise", float64(rise), float64(c.rise))
		check("rise fade", float64(fade), float64(c.fade))
	}
	check("turns", float64(turns(0.125)), 0.707107)
	check("turns", float64(turns(3.7)), -0.95106)
	hit := newRhythmHit(2, 0.1, 0.8, 5, true)
	check("hit dip", float64(hit.dip), 0.28282)
	check("hit bar", float64(hit.bar), 0.60864)
	check("hit beat", float64(hit.beat), 0.76112)
	check("hit flash", float64(hit.flash), 0.36355)
}

// rhythmStep is the step response of the springs of the toolkit, in closed form: the end of a piece goes by it, and so is over at a time
// that is known. It is where the spring of the toolkit puts a value that is set from 0 to 1, at any moment.
func TestTheStepOfTheEndIsWhereTheSpringOfTheToolkitPutsAValue(t *testing.T) {
	for name, spring := range map[string]kit.Spring{"sink": sinkSpring, "settle": settleSpring, "hit": hitSpring, "lamp": lampSpring, "tone": toneSpring, "afterglow": afterglowSpec} {
		for _, at := range []float64{0.01, 0.03, 0.08, 0.15, 0.3, 0.5, 0.8, 1.2, 2} {
			if want, got := spring.Position(at), float64(rhythmStep(spring, float32(at))); math.Abs(want-got) > 2e-4 {
				t.Errorf("%s: the value is %v at %v s where the spring of the toolkit puts it at %v", name, got, at, want)
			}
		}
		if got := rhythmStep(spring, 0); got != 0 {
			t.Errorf("%s: the value is %v where the spring is set", name, got)
		}
		if got := rhythmStep(spring, -1); got != 0 {
			t.Errorf("%s: the value is %v before the spring is set", name, got)
		}
		// Whatever the end moves is within a hundredth of where it goes 1.1 s after it was set, so that the longest delay of the finale
		// (0.94 s) leaves it over within the tail.
		if got := rhythmStep(spring, 1.1); math.Abs(float64(got)-1) > 0.01 {
			t.Errorf("%s: the value is %v 1.1 s after the spring is set, not within a hundredth of 1", name, got)
		}
	}
}

// The blows are the answers of the springs that move each part of the stage, in closed form: each is the impulse response of the
// spring of its part, which is what the derivative of the step response of the spring of the toolkit is, so that the pads, the bars
// and the conductor each have a spring of their own, and what a hit does to them is what their springs do.
func TestTheBlowsOfTheStageAreTheAnswersOfTheirSprings(t *testing.T) {
	parts := []struct {
		name    string
		spring  kit.Spring
		blow    rhythmBlow
		bounces bool
	}{
		{"pad", kit.Expressive.FastSpatial, padBlow, true},
		{"bar", kit.Expressive.DefaultSpatial, barBlow, true},
		{"beat", kit.Expressive.SlowSpatial, beatBlow, true},
		{"flash", kit.Expressive.SlowEffects, flashBlow, false},
	}
	for _, part := range parts {
		t.Run(part.name, func(t *testing.T) {
			impulse := func(at float64) float64 {
				const h = 1e-5
				return (part.spring.Position(at+h) - part.spring.Position(at-h)) / (2 * h)
			}
			peak, peakAt := 0.0, 0.0
			for at := 0.0005; at < 1; at += 0.0005 {
				if v := impulse(at); v > peak {
					peak, peakAt = v, at
				}
			}
			for _, at := range []float64{0.01, 0.03, 0.05, 0.1, 0.2, 0.3, 0.45} {
				if want, got := impulse(at)/peak, float64(part.blow.at(float32(at))); math.Abs(want-got) > 2e-3 {
					t.Errorf("%s answers %v at %v s, the spring of the toolkit %v", part.name, got, at, want)
				}
			}
			if got := part.blow.at(0); got != 0 {
				t.Errorf("the blow is %v as it lands, not 0", got)
			}
			if got := part.blow.at(-1); got != 0 {
				t.Errorf("the blow is %v before it lands", got)
			}
			if got := float64(part.blow.at(float32(peakAt))); math.Abs(got-1) > 5e-3 {
				t.Errorf("the blow is %v at its peak, not 1", got)
			}
			lowest := float32(0)
			for at := float32(0); at < 1; at += 0.005 {
				lowest = min(lowest, part.blow.at(at))
			}
			switch {
			case part.bounces && lowest > -0.005:
				t.Errorf("a spring that bounces goes back to only %v past where it stood", lowest)
			case !part.bounces && lowest < -1e-4:
				t.Errorf("a spring of effects, which does not bounce, goes back to %v", lowest)
			}
			// What a hit does is over within the time that a hit lasts.
			if got := part.blow.at(float32(hitTime.Seconds())); math.Abs(float64(got)) > 0.02 {
				t.Errorf("the blow is still %v as the hit ends", got)
			}
		})
	}
	// Each part has a spring of its own: the answers differ.
	for i, a := range parts {
		for _, b := range parts[i+1:] {
			if a.blow == b.blow {
				t.Errorf("%s and %s answer a blow alike", a.name, b.name)
			}
		}
	}
}

// A hit is what the parts of the stage answer to a blow, each by its spring, scaled by how hard it fell.
func TestAHitIsAnsweredByEachPartByItsOwnSpring(t *testing.T) {
	hit := newRhythmHit(3, 0.07, 0.5, 9, true)
	if hit.pad != 3 || hit.seed != 9 || !hit.sparks || hit.since != 0.07 || hit.strength != 0.5 {
		t.Errorf("hit = %+v", hit)
	}
	for name, c := range map[string][2]float32{"pad": {hit.dip, 0.5 * padBlow.at(0.07)}, "bar": {hit.bar, 0.5 * barBlow.at(0.07)},
		"beat": {hit.beat, 0.5 * beatBlow.at(0.07)}, "flash": {hit.flash, 0.5 * flashBlow.at(0.07)}} {
		if c[0] != c[1] {
			t.Errorf("the %s answers %v, not half of what its spring does", name, c[0])
		}
	}
	if newRhythmHit(0, 0.07, 0, 0, false).dip != 0 {
		t.Error("a hit of no strength moves the pad")
	}
}

// A wave goes out from its pad, a pad feeling it step for each pad that it is away, and lasts for as long as a hit does.
func TestAWaveGoesOutFromItsPad(t *testing.T) {
	at := time.Unix(1000, 0)
	const step = 70 * time.Millisecond
	pads := func(after time.Duration, origin int) []int {
		var found []int
		for _, hit := range rhythmWave(nil, at.Add(after), at, origin, step, 0.5, false, 1) {
			found = append(found, hit.pad)
		}
		slices.Sort(found)
		return found
	}
	for _, c := range []struct {
		after  time.Duration
		origin int
		want   []int
	}{
		{-time.Millisecond, 2, nil},
		{0, 2, []int{2}},
		{step + 5*time.Millisecond, 2, []int{1, 2, 3}},
		{2*step + 5*time.Millisecond, 2, []int{0, 1, 2, 3}},
		{300 * time.Millisecond, 2, []int{0, 1, 2, 3}},
		{step + 5*time.Millisecond, 0, []int{0, 1}},
		{3*step + 5*time.Millisecond, 0, []int{0, 1, 2, 3}},
		{hitTime + step, 2, []int{0}},
		{hitTime + 4*step, 2, nil},
	} {
		if got := pads(c.after, c.origin); !slices.Equal(got, c.want) {
			t.Errorf("%v after the wave begins at pad %d, the pads that feel it are %v, want %v", c.after, c.origin, got, c.want)
		}
	}
	if got := rhythmWave(nil, at, time.Time{}, 2, step, 0.5, false, 1); len(got) != 0 {
		t.Errorf("a wave that never began has hits: %v", got)
	}
	// A hit of the wave stands since it reached its pad.
	hits := rhythmWave(nil, at.Add(100*time.Millisecond), at, 2, step, 0.5, true, 1)
	for _, hit := range hits {
		away := time.Duration(max(hit.pad-2, 2-hit.pad)) * step
		if want := float32((100*time.Millisecond - away).Seconds()); math.Abs(float64(hit.since-want)) > 1e-6 || !hit.sparks {
			t.Errorf("hit of pad %d = %+v, want since %v with sparks", hit.pad, hit, want)
		}
	}
	// The waves are told apart by their seeds, and what they hold to the cap.
	if a, b := rhythmWave(nil, at, at, 0, step, 1, true, 1)[0].seed, rhythmWave(nil, at, at, 0, step, 1, true, 2)[0].seed; a == b {
		t.Error("two waves throw the same sparks")
	}
	full := make([]rhythmHit, rhythmMaxHits)
	if got := rhythmWave(full, at, at, 0, step, 1, true, 1); len(got) != rhythmMaxHits {
		t.Errorf("a frame holds %d hits, more than the cap of %d", len(got), rhythmMaxHits)
	}
}

// The most that a frame can follow at once, the lines that vfox said that are held, the entrance, the pointer, a press and the end of a
// removal, fits within the hits that it keeps, and what a hit lasts is within the tail of the clock of a picture.
func TestAllThatCanHitAtOnceFitsWithinTheHitsAFrameKeeps(t *testing.T) {
	now := time.Unix(5000, 0)
	s := &painting{f: &frame{}, now: now}
	var hits []rhythmHit
	for range 60 {
		hits = s.landed(hits, note{lane: 1, born: now.Add(-100 * time.Millisecond)}, 1)
	}
	if len(hits) != rhythmMaxHits {
		t.Errorf("60 notes that landed together make %d hits, not the cap of %d", len(hits), rhythmMaxHits)
	}
	// The held notes of what vfox said, landing at once, three waves over the four pads, the bloom of an end that succeeded, and the stutter
	// of one that failed.
	if worst := heldNotes + 3*padCount + padCount + 3; worst > rhythmMaxHits {
		t.Errorf("a frame can have %d hits at once, more than the %d that it follows", worst, rhythmMaxHits)
	}
	if hitTime+time.Duration(padCount)*pressStep > kit.DesktopTail {
		t.Errorf("a hit and the wave that sends it last %v, longer than the tail of %v", hitTime+time.Duration(padCount)*pressStep, kit.DesktopTail)
	}
	if noteLife > kit.DesktopTail {
		t.Errorf("a note lives %v, longer than the tail of %v", noteLife, kit.DesktopTail)
	}
	if noteBurst >= hitTime {
		t.Errorf("a line that vfox said bursts for %v, which is not within the %v that a hit lasts", noteBurst, hitTime)
	}
}

// A line that vfox said that lands hits a pad of its own: the pad that its moment picks.
func TestANoteThatLandsHitsItsPad(t *testing.T) {
	now := time.Unix(3000, 0)
	s := &painting{f: &frame{}, now: now}
	lands := func(born time.Time, strength float32) []rhythmHit {
		return s.landed(nil, note{lane: 1, born: born}, strength)
	}
	if got := lands(now.Add(10*time.Millisecond), 1); len(got) != 0 {
		t.Error("a note that has not been born hits")
	}
	got := lands(now.Add(-100*time.Millisecond), 1)
	if len(got) != 1 || got[0].pad < 0 || got[0].pad >= padCount || !got[0].sparks || math.Abs(float64(got[0].since-0.1)) > 1e-6 {
		t.Errorf("hits = %+v", got)
	}
	if got := lands(now.Add(-hitTime), 1); len(got) != 0 {
		t.Error("a note whose hit is over hits")
	}
	if got := lands(now.Add(-100*time.Millisecond), 0.6); got[0].strength != 0.6 {
		t.Error("the strength of a note is not told")
	}
	// Two notes that were born at different moments throw their own sparks, and the pads that they pick are all of them.
	a := lands(now.Add(-100*time.Millisecond), 1)[0].seed
	if b := lands(now.Add(-150*time.Millisecond), 1)[0].seed; a == b {
		t.Error("two notes throw the same sparks")
	}
	picked := map[int]bool{}
	for i := range 80 {
		picked[lands(now.Add(-time.Duration(10+i)*time.Millisecond), 1)[0].pad] = true
	}
	if len(picked) != padCount {
		t.Errorf("the notes of 80 moments hit %d of the %d pads", len(picked), padCount)
	}
}

// The notes of the groove rise in pairs while a removal runs, go on rising as it ends for as long as they were born before the end,
// are none where the removal waits, and are a few where they are with less motion.
func TestTheNotesOfTheGrooveRiseWhileItRunsAndThinAsItEnds(t *testing.T) {
	since := time.Unix(2000, 0)
	notes := func(f frame, story rhythmStory, after time.Duration) []note {
		s := &painting{f: &f, now: since.Add(after)}
		return s.ambient(make([]note, 0, 24), story)
	}
	run := notes(frame{since: since}, storyRun, 5*time.Second)
	if len(run) < 2 {
		t.Fatalf("%d notes rise after 5 s of a removal", len(run))
	}
	for i, n := range run {
		age := 5*time.Second - n.born.Sub(since)
		if age < 0 || age > noteLife+noteEvery {
			t.Errorf("note %d is %+v, %v old", i, n, age)
		}
		if n.lane != 0 && n.lane != 1 {
			t.Errorf("note %d is in lane %d, of the two of the pair", i, n.lane)
		}
	}
	// They come in pairs: the second of a pair a third of a beat after the first.
	pairs := map[time.Time]int{}
	for _, n := range run {
		pairs[n.born.Truncate(noteEvery)]++
	}
	// The removal ended at 3 s: the notes that were born before it go on, and none is born after it.
	ended := since.Add(3 * time.Second)
	done := notes(frame{since: since, ended: ended}, storyDone, 3500*time.Millisecond)
	if len(done) == 0 {
		t.Error("no note rises after a removal that ended well")
	}
	for _, n := range done {
		if n.born.After(ended) {
			t.Errorf("a note was born at %v, after the end at %v", n.born.Sub(since), ended.Sub(since))
		}
	}
	// Where the removal waits or is not there, and where it ended before the picture was drawn, none rises.
	for _, c := range []struct {
		name  string
		f     frame
		story rhythmStory
	}{{"waits", frame{}, storyQueued}, {"idle", frame{}, storyIdle}, {"ended before", frame{}, storyDone}, {"cancelled before", frame{}, storyCancel}} {
		if got := notes(c.f, c.story, 5*time.Second); len(got) != 0 {
			t.Errorf("%d notes rise where the removal %s", len(got), c.name)
		}
	}
	// With less motion a few stand where they are.
	still := notes(frame{since: since, still: true}, storyRun, 5*time.Second)
	if len(still) != 3 {
		t.Errorf("%d notes stand with less motion, want 3", len(still))
	}
	if again := notes(frame{since: since, still: true}, storyRun, 9*time.Second); len(again) != 3 {
		t.Errorf("%d notes stand a while later", len(again))
	} else {
		for i := range still {
			if got, want := since.Add(5*time.Second).Sub(still[i].born), since.Add(9*time.Second).Sub(again[i].born); got != want {
				t.Errorf("note %d of less motion is %v old, and %v old a while later", i, got, want)
			}
		}
	}
}

// Notes of the groove are kept, at most heldNotes of them, without those that are over, and a line and its progress in one go are one note.
func TestNotesAreKeptWithoutThoseThatAreOver(t *testing.T) {
	at := time.Unix(100, 0)
	var notes []note
	for i := range 12 {
		notes = append(notes, note{lane: i % 2, born: at.Add(time.Duration(i) * 100 * time.Millisecond)})
	}
	notes = addNote(notes, note{born: at.Add(1300 * time.Millisecond)})
	if len(notes) != heldNotes {
		t.Errorf("%d notes are kept of the ten that are within the time that a note lives, and the one that comes, want %d", len(notes), heldNotes)
	}
	if last := notes[len(notes)-1]; !last.born.Equal(at.Add(1300 * time.Millisecond)) {
		t.Errorf("the last note is the one born at %v", last.born.Sub(at))
	}
	notes = addNote(notes, note{born: at.Add(time.Hour)})
	if len(notes) != 1 {
		t.Errorf("%d notes are kept an hour later, want the one", len(notes))
	}
	notes = addNote(notes, note{born: at.Add(time.Hour + noteQuickly/4)})
	if len(notes) != 1 {
		t.Error("two lines of vfox at once are two notes")
	}
	notes = addNote(notes, note{born: at.Add(time.Hour + noteQuickly)})
	if len(notes) != 2 {
		t.Errorf("two lines of vfox a moment apart are %d notes", len(notes))
	}
}

// The memory of a picture sees a touch begin once, a press hold the pads down on a spring, a pointer that left be forgotten, and with
// less motion nothing be touched.
func TestTheMemoryOfAPictureSeesTheTouchesBegin(t *testing.T) {
	var m rhythmMemory
	now := time.Unix(7000, 0)
	frame := func(over, pressed, still bool) (bool, bool) {
		now = now.Add(16 * time.Millisecond)
		return m.step(now, over, pressed, still)
	}
	if entered, pressed := frame(false, false, false); entered || pressed || m.born.IsZero() {
		t.Errorf("the first frame touched the picture: %v %v, born %v", entered, pressed, m.born)
	}
	born := m.born
	entered, _ := frame(true, false, false)
	if !entered || !m.overAt.Equal(now) {
		t.Errorf("the pointer came over the picture, and it is not noticed: %v, at %v", entered, m.overAt)
	}
	if entered, _ := frame(true, false, false); entered {
		t.Error("the pointer is over the picture, and enters again")
	}
	rhythmTouchAt(&m, 120, 60)
	// A press has the pads down, on the spring of the fast spatial: more than half of the way within 100 ms, and past it.
	_, pressed := frame(true, true, false)
	if !pressed || !m.pressedAt.Equal(now) {
		t.Errorf("the press is not noticed: %v at %v", pressed, m.pressedAt)
	}
	for range 6 {
		if _, again := frame(true, true, false); again {
			t.Error("a press that is held presses again")
		}
	}
	if m.down < 0.5 {
		t.Errorf("the pads are down by %v after 100 ms of a press", m.down)
	}
	most := m.down
	for range 20 {
		frame(true, true, false)
		most = max(most, m.down)
	}
	if most <= 1 {
		t.Errorf("the pads of a press never go past where they are held (%v), as the spring of the fast spatial does", most)
	}
	if math.Abs(float64(m.down-1)) > 0.01 {
		t.Errorf("a press that is held has the pads down by %v", m.down)
	}
	// It is over: the pads come back to where they stood, and stay there.
	for range 130 {
		frame(true, false, false)
	}
	if m.down != 0 || m.downVelocity != 0 {
		t.Errorf("the pads are %v down 2 s after the press", m.down)
	}
	if !m.seen {
		t.Error("the pointer is forgotten while it is over the picture")
	}
	// The pointer leaves: it is forgotten, and what it began is not begun again as it comes back.
	frame(false, false, false)
	if m.seen {
		t.Error("the pointer is remembered after it left")
	}
	if entered, _ := frame(true, false, false); !entered {
		t.Error("the pointer came back, and it is not noticed")
	}
	if !m.born.Equal(born) {
		t.Error("the picture was born again")
	}
	// With less motion nothing is touched, and nothing is down.
	rhythmTouchAt(&m, 10, 10)
	frame(true, true, false)
	if entered, pressed := frame(true, true, true); entered || pressed || m.seen || m.over || m.pressed || m.down != 0 {
		t.Errorf("a picture of less motion is touched: %+v", m)
	}
	// A frame that comes late moves the spring by a step at the most, as that of the toolkit's clock does.
	m.down, m.downVelocity = 0, 0
	m.last = now
	now = now.Add(10 * time.Hour)
	m.step(now, true, true, false)
	if math.IsNaN(float64(m.down)) || m.down > 1.5 {
		t.Errorf("a late frame throws the pads to %v", m.down)
	}
}

// rhythmTouchAt is notePointer for a memory that has no clock.
func rhythmTouchAt(m *rhythmMemory, x, y float32) { m.px, m.py, m.seen = x, y, true }

// The share of the groove that the stage plays moves on a spring as the removal at its middle begins to play or goes back to waiting:
// from where it was and never past where it goes, so that the bars do not jump as a removal that waited starts.
func TestTheGrooveOfTheStageMovesOnASpringAsTheRemovalBeginsToPlay(t *testing.T) {
	start := time.Unix(1_000, 0)
	var m rhythmMemory
	if got := m.groove(waitingGroove, start, false); got != waitingGroove {
		t.Fatalf("the first frame of a stage that waits has the share %v, not %v", got, waitingGroove)
	}
	if got := m.groove(waitingGroove, start.Add(5*time.Second), false); got != waitingGroove {
		t.Errorf("a stage that goes on waiting has the share %v", got)
	}
	// The removal begins to play at 5 s: the frame that sees it is where the share was, and then it comes up on the slow spatial
	// spring (the numbers are the table of rhythm-memory.test.ts), and not past 1.
	begin := start.Add(5 * time.Second)
	if got := m.groove(1, begin, false); got != waitingGroove {
		t.Errorf("the frame that sees the removal begin has the share %v, which is a jump from %v", got, waitingGroove)
	}
	for _, c := range []struct {
		after time.Duration
		want  float64
	}{{50 * time.Millisecond, 0.50238}, {150 * time.Millisecond, 0.82761}, {400 * time.Millisecond, 1}, {2 * time.Second, 1}} {
		if got := m.groove(1, begin.Add(c.after), false); !rhythmNear(float64(got), c.want, 2e-4) {
			t.Errorf("%v after the removal began the share is %v, not %v", c.after, got, c.want)
		}
	}
	for after := time.Duration(0); after < 2*time.Second; after += 10 * time.Millisecond {
		if got := m.groove(1, begin.Add(after), false); got > 1 || got < waitingGroove {
			t.Errorf("%v after the removal began the share is %v, outside of %v to 1", after, got, waitingGroove)
		}
	}
	// A removal that goes back to waiting half-way moves from where the share is, and does not jump.
	var n rhythmMemory
	n.groove(waitingGroove, start, false)
	n.groove(1, begin, false)
	at := begin.Add(100 * time.Millisecond)
	was := n.groove(1, at, false)
	if want := float64(waitingGroove) + (1-waitingGroove)*float64(rhythmStep(settleSpring, 0.1)); !rhythmNear(float64(was), want, 1e-5) {
		t.Fatalf("the share 100 ms into the move is %v, not %v", was, want)
	}
	if got := n.groove(waitingGroove, at, false); !rhythmNear(float64(got), float64(was), 1e-6) {
		t.Errorf("the frame that sees the removal go back to waiting has the share %v, a jump from %v", got, was)
	}
	if got := n.groove(waitingGroove, at.Add(100*time.Millisecond), false); got >= was || got <= waitingGroove {
		t.Errorf("the share 100 ms after the removal went back to waiting is %v, between %v and %v is expected", got, waitingGroove, was)
	}
	// With less motion the share is where the target says, at once, and the picture remembers nothing of it.
	var still rhythmMemory
	if got := still.groove(1, start, true); got != 1 {
		t.Errorf("the share with less motion is %v for a removal that plays", got)
	}
	if got := still.groove(waitingGroove, start, true); got != waitingGroove {
		t.Errorf("the share with less motion is %v for a removal that waits", got)
	}
	if still.grooveSet {
		t.Error("a picture with less motion remembers the share of its groove")
	}
}

// The memory of a picture is that of its clock: each clock has one, a frame without a clock has none of its own, and a picture that
// goes takes its memory with it.
func TestTheMemoryOfAPictureIsThatOfItsClockAndGoesWithIt(t *testing.T) {
	b := kit.NewAwake(kit.AwakeSpec{})
	has := func(key weak.Pointer[kit.Awake]) bool {
		rhythms.Lock()
		defer rhythms.Unlock()
		_, ok := rhythms.byClock[key]
		return ok
	}
	// The first clock lives within this call alone, so that nothing of the test holds it once the call is over.
	key := func() weak.Pointer[kit.Awake] {
		a := kit.NewAwake(kit.AwakeSpec{})
		first, again := memoryOf(a), memoryOf(a)
		if first != again || first == memoryOf(b) {
			t.Error("each clock has its memory, and only one")
		}
		notePointer(a, 30, 40)
		if m := memoryOf(a); !m.seen || m.px != 30 || m.py != 40 {
			t.Errorf("the pointer is not told: %+v", m)
		}
		if m := memoryOf(b); m.seen {
			t.Error("the pointer of one picture is told to another")
		}
		if !has(weak.Make(a)) {
			t.Fatal("the memory of the clock is not kept")
		}
		return weak.Make(a)
	}()
	if one, other := memoryOf(nil), memoryOf(nil); one == other {
		t.Error("frames without a clock share a memory")
	}
	for range 100 {
		if runtime.GC(); !has(key) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if has(key) {
		t.Error("the memory outlived its clock")
	}
	runtime.KeepAlive(b)
}

// A pointer that moves over an element, and presses it, tells the rhythm of the picture where it is, in dp from the top left
// corner of the element: what the picture needs to have the bars near it lift, the conductor look at it and a press go out from the pad
// nearest to it.
func TestThePointerOverAnElementTellsTheRhythmWhereItIs(t *testing.T) {
	wake := kit.NewAwake(kit.AwakeSpec{})
	tester := mui.NewTester(func() {
		el := mui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
		watchRhythm(el, wake)
		el.Children(func() {})
	}, 300, 200)
	t.Cleanup(tester.Close)
	tester.Frame()
	tester.MoveTo(mui.Point{X: 120, Y: 60})
	if m := memoryOf(wake); !m.seen || m.px != 120 || m.py != 60 {
		t.Errorf("after a move: %+v", memoryOf(wake))
	}
	tester.MoveTo(mui.Point{X: 250, Y: 150})
	tester.Press(mui.Point{X: 250, Y: 150}, 0)
	tester.Release(mui.Point{X: 250, Y: 150})
	if m := memoryOf(wake); !m.seen || m.px != 250 || m.py != 150 {
		t.Errorf("after a press: %+v", memoryOf(wake))
	}
}

// A spark flies up and to the side and falls back, is gone within its life, throws more of itself the harder the hit, and is its own.
func TestASparkFliesUpAndFallsBack(t *testing.T) {
	const seed = 0xC0FFEE
	for j := range rhythmSparks(1) {
		var rose, fell bool
		last := float32(0)
		for tt := float32(0); tt < 1; tt += 0.01 {
			dx, dy, size, fade, ok := rhythmSpark(seed, j, 1, tt)
			if !ok {
				if tt < 0.5 {
					t.Errorf("spark %d is over at %v s", j, tt)
				}
				break
			}
			if tt == 0 && (dx != 0 || dy != 0 || fade != 1) {
				t.Errorf("spark %d starts at (%v, %v) with %v", j, dx, dy, fade)
			}
			if size <= 0 || size > 6 || fade < 0 || fade > 1 {
				t.Errorf("spark %d at %v s: size %v, fade %v", j, tt, size, fade)
			}
			rose, fell = rose || dy < last-1e-6, fell || dy > last+1e-6
			if dy > last+1e-6 && !rose {
				t.Errorf("spark %d falls before it rises", j)
			}
			last = dy
		}
		if !rose || !fell {
			t.Errorf("spark %d rose %v and fell back %v", j, rose, fell)
		}
	}
	if _, _, _, _, ok := rhythmSpark(seed, 0, 1, -0.1); ok {
		t.Error("a spark exists before its hit")
	}
	if rhythmSparks(1) <= rhythmSparks(0.2) || rhythmSparks(0) < 7 {
		t.Errorf("sparks for a hard hit: %d, for a soft one: %d", rhythmSparks(1), rhythmSparks(0.2))
	}
	// Each spark is its own: the first of the hits of two seeds do not fly alike.
	a1, a2, _, _, _ := rhythmSpark(1, 0, 1, 0.2)
	b1, b2, _, _, _ := rhythmSpark(2, 0, 1, 0.2)
	if a1 == b1 && a2 == b2 {
		t.Error("two hits throw the same spark")
	}
	// The harder it falls, the faster the sparks go.
	hard, _, _, _, _ := rhythmSpark(seed, 1, 1, 0.2)
	soft, _, _, _, _ := rhythmSpark(seed, 1, 0, 0.2)
	if math.Abs(float64(hard)) <= math.Abs(float64(soft)) {
		t.Errorf("a hard hit throws a spark %v to the side, a soft one %v", hard, soft)
	}
}

// The piece that plays is the removal that runs or ended last, or else the first that waits, and each status is a story of its own.
func TestTheStoryIsThatOfTheParcelThatPlays(t *testing.T) {
	for status, want := range map[string]rhythmStory{
		scene.StatusRunning: storyRun, scene.StatusSucceeded: storyDone, scene.StatusFailed: storyFail, scene.StatusCancelled: storyCancel,
		scene.StatusQueued: storyQueued, "": storyQueued, "unheard of": storyQueued,
	} {
		if got := storyOf(status); got != want {
			t.Errorf("the story of %q is %d, want %d", status, got, want)
		}
	}
	icons := map[string]rhythmStory{}
	for _, story := range []rhythmStory{storyRun, storyDone, storyFail, storyCancel, storyQueued} {
		name := storyIcon(story)
		if other, ok := icons[name]; ok {
			t.Errorf("the stories %d and %d have the icon %q", other, story, name)
		}
		icons[name] = story
	}
	running := scene.Parcel{Task: 3, Sdk: "java", Version: "21", Status: scene.StatusRunning}
	waiting := scene.Parcel{Task: 4, Sdk: "node", Version: "24", Status: scene.StatusQueued}
	ended := scene.Parcel{Task: 2, Sdk: "go", Version: "1.25", Status: scene.StatusFailed}
	for _, c := range []struct {
		name  string
		f     frame
		story rhythmStory
		has   bool
		sdk   string
	}{
		{"running", frame{has: true, parcel: running, spec: ActivitySpec{Pipeline: scene.Pipeline{Current: &running, Queue: []scene.Parcel{waiting}}}}, storyRun, true, "java"},
		{"ended", frame{has: true, parcel: ended, spec: ActivitySpec{Pipeline: scene.Pipeline{Ended: []scene.Parcel{ended}}}}, storyFail, true, "go"},
		{"only a queue", frame{spec: ActivitySpec{Pipeline: scene.Pipeline{Queue: []scene.Parcel{waiting}}}}, storyQueued, true, "node"},
		{"nothing", frame{}, storyIdle, false, ""},
	} {
		s := &painting{f: &c.f}
		parcel, story, has := s.mainOf()
		if story != c.story || has != c.has || parcel.Sdk != c.sdk {
			t.Errorf("%s: the piece is %q in story %d (%v), want %q in %d (%v)", c.name, parcel.Sdk, story, has, c.sdk, c.story, c.has)
		}
	}
}

// The stage stands within the picture at every size that it is shown in, from the phone to a wide window: the lane that plays in the
// middle, the short lanes between it and the speakers and curtains, the pads and the ladder inside the lane, and the conductor inside
// it as well.
func TestTheStageStandsWithinThePictureAtEverySize(t *testing.T) {
	for _, w := range []float32{300, 360, 480, 640, 800, 1000, 1280, 1600, 1920} {
		for _, h := range []float32{240, 260, 300, 340} {
			for _, text := range []float32{1, 1.3} {
				s := &painting{f: &frame{text: text}, r: mui.Rect{W: w, H: h}}
				hl := hall{painting: s}
				hl.g = s.stageGeometry()
				hl.lane = hl.laneParts()
				g, l := hl.g, hl.lane
				name := func(what string) string { return what + " at " + time.Duration(w).String() }
				inside := func(what string, box, room mui.Rect) {
					t.Helper()
					if box.X < room.X-0.01 || box.Y < room.Y-0.01 || box.X+box.W > room.X+room.W+0.01 || box.Y+box.H > room.Y+room.H+0.01 {
						t.Errorf("%dx%d at text %v: %s %+v is not inside %+v", int(w), int(h), text, what, box, room)
					}
				}
				picture := mui.Rect{W: w, H: h}
				if math.Abs(float64(g.main.X+g.main.W/2-g.cx)) > 0.01 {
					t.Errorf("%dx%d: the lane that plays is not in the middle: %+v of %v", int(w), int(h), g.main, g.cx)
				}
				inside("the lane that plays", g.main, mui.Rect{X: g.curtain, Y: g.head, W: w - 2*g.curtain, H: g.foot - g.head})
				if g.sides < 1 || g.sides > 3 {
					t.Errorf("%dx%d: %d short lanes at each side", int(w), int(h), g.sides)
				}
				for side := range 2 {
					for j := range g.sides {
						card := g.cardAt(side, j)
						inside("a short lane", card, picture)
						if card.X < g.main.X+g.main.W && card.X+card.W > g.main.X {
							t.Errorf("%dx%d: the short lane %d of side %d is over the lane that plays", int(w), int(h), j, side)
						}
						if w >= 600 {
							// Where there is room for more than one lane at each side, they keep to the room between the curtains and the speakers.
							inside("a short lane", card, mui.Rect{X: g.curtain + g.speaker, Y: g.head, W: w - 2*(g.curtain+g.speaker), H: g.foot - g.head})
						}
					}
				}
				if (w >= 1000) != (g.speaker > 0) {
					t.Errorf("%dx%d: the speakers are %v wide", int(w), int(h), g.speaker)
				}
				if g.lamps < 3 || g.lamps > 9 || g.lamps%2 == 0 {
					t.Errorf("%dx%d: %d lamps, which are not an odd number from 3 to 9", int(w), int(h), g.lamps)
				}
				if g.bars < 8 {
					t.Errorf("%dx%d: %d bars", int(w), int(h), g.bars)
				}
				for i, pad := range l.pads {
					inside("a pad", pad, g.main)
					if i > 0 && pad.X < l.pads[i-1].X+l.pads[i-1].W {
						t.Errorf("%dx%d: pad %d is over the one before", int(w), int(h), i)
					}
				}
				inside("the ladder of lights", l.ladder, g.main)
				if l.ladder.Y+l.ladder.H > l.pads[0].Y {
					t.Errorf("%dx%d: the ladder of lights reaches the pads", int(w), int(h))
				}
				if l.segments < 3 {
					t.Errorf("%dx%d: the ladder has %d lights", int(w), int(h), l.segments)
				}
				inside("the conductor", mui.Rect{X: l.conductor.x - l.size/2, Y: l.conductor.y - l.size/2, W: l.size, H: l.size}, g.main)
				if l.conductor.y+l.size/2 > l.ladder.Y {
					t.Errorf("%dx%d: the conductor stands over the ladder of lights", int(w), int(h))
				}
				_ = name
			}
		}
	}
}

// What each bar of the skyline has of its own stays within what it says: it lies still at rest, whatever the phase, dances between where
// it lies and as far as it can, arches over the stage, sticks up after a failure for about a quarter of them, and sinks after a success
// from the left to the right.
func TestTheBarsAtRestArchAndTheirDanceFollowsTheEnergy(t *testing.T) {
	const n = 106
	var jam int
	var early, late, earlyN, lateN float32
	for i := range n {
		b := newRhythmBar(i, n)
		for _, phase := range []float64{0, 1.7, 9.3, 40.25} {
			if got := b.live(phase, 0); got != b.run {
				t.Errorf("bar %d lies at %v at rest at phase %v, not at %v", i, got, phase, b.run)
			}
			if got := b.gap(phase, 0); got != 3 {
				t.Errorf("the cap of bar %d is %v dp above it at rest", i, got)
			}
			live := b.live(phase, 1)
			if live < b.run-1e-6 || live > b.run+b.amp+1e-6 {
				t.Errorf("bar %d dances to %v, outside of %v to %v", i, live, b.run, b.run+b.amp)
			}
			if gap := b.gap(phase, 1); gap < 3 || gap > 8+1e-4 {
				t.Errorf("the cap of bar %d is %v dp above it", i, gap)
			}
		}
		if b.run+b.amp > 1.05 || b.calm < 0.03 || b.calm > 0.18 || b.paused < 0.09 || b.paused > 0.17 || b.stuck < 0.03 || b.stuck > 0.7 {
			t.Errorf("bar %d: run %v, amp %v, calm %v, paused %v, stuck %v", i, b.run, b.amp, b.calm, b.paused, b.stuck)
		}
		if b.jam {
			jam++
			if b.stuck < 0.3 {
				t.Errorf("the bar %d that sticks up after a failure rests at %v", i, b.stuck)
			}
		} else if b.stuck > 0.08 {
			t.Errorf("the bar %d that does not stick up rests at %v after a failure", i, b.stuck)
		}
		if b.delay < 0.16-1e-6 || b.delay > 0.78+1e-6 {
			t.Errorf("bar %d sinks %v s after the last chord", i, b.delay)
		}
		switch {
		case b.u < 1.0/3:
			early, earlyN = early+b.delay, earlyN+1
		case b.u > 2.0/3:
			late, lateN = late+b.delay, lateN+1
		}
	}
	if jam < n/8 || jam > n/2 {
		t.Errorf("%d of %d bars stick up after a failure", jam, n)
	}
	if late/lateN < early/earlyN+0.15 {
		t.Errorf("the bars at the right sink after %v s on the average, those at the left after %v s: the sink does not sweep across", late/lateN, early/earlyN)
	}
	if mid, end := newRhythmBar(n/2, n), newRhythmBar(0, n); mid.arch < 0.95 || end.arch > 0.05 || mid.amp < 3*end.amp/2 && mid.amp < 0.3 {
		t.Errorf("the middle bar arches %v and dances %v, the first %v and %v", mid.arch, mid.amp, end.arch, end.amp)
	}
}

// Every mover lies at its middle at rest, whatever the phase that the clock stopped at, and moves by a beat of its own while the picture
// is awake: the baton, the conductor, the speakers, the pads, the lamps and their beams, the curtains, the ladders and the motes.
func TestTheMoversOfTheStageLieStillAtRestAndMoveByABeatOfTheirOwn(t *testing.T) {
	phases := []float64{0, 0.37, 1.9, 6.2, 17.77, 90.1}
	still := func(name string, f func(phase float64, energy float32) float32) {
		t.Helper()
		var lo, hi float32 = math.MaxFloat32, -math.MaxFloat32
		for _, phase := range phases {
			rest := f(phase, 0)
			if rest != f(0, 0) {
				t.Errorf("%s lies at %v at rest at phase %v, and at %v at phase 0", name, rest, phase, f(0, 0))
			}
			live := f(phase, 1)
			lo, hi = min(lo, live), max(hi, live)
		}
		if hi-lo < 1e-3 {
			t.Errorf("%s does not move while the picture is awake: %v to %v", name, lo, hi)
		}
	}
	still("the baton", func(phase float64, e float32) float32 { return rhythmBaton(phase, e) })
	still("the sway of the conductor", func(phase float64, e float32) float32 { turn, _, _ := rhythmPose(phase, e, 0, 0); return turn })
	still("the swell of the conductor", func(phase float64, e float32) float32 { _, grow, _ := rhythmPose(phase, e, 0, 0); return grow })
	still("the bob of the conductor", func(phase float64, e float32) float32 { _, _, bob := rhythmPose(phase, e, 0, 0); return bob })
	still("the pump of the woofers", rhythmPump)
	still("the shiver of the tweeters", func(phase float64, e float32) float32 { return rhythmShiver(phase, e, 0) })
	still("a lamp", func(phase float64, e float32) float32 { return rhythmLamp(2, phase, e) })
	still("the aim of a beam", func(phase float64, e float32) float32 { return rhythmAim(2, 9, phase, e) })
	still("a fold of a curtain", func(phase float64, e float32) float32 { return rhythmFold(phase, e, 2, 0) })
	still("a ladder", func(phase float64, e float32) float32 { return rhythmLevel(0xA0, phase, e) })
	still("the cap of a ladder", func(phase float64, e float32) float32 { return rhythmCap(0xA0, phase, e) })
	still("a mote", func(phase float64, e float32) float32 { return newRhythmMote(3, phase, e, 0, 100, 0, 100).dx })
	still("a bar", func(phase float64, e float32) float32 { return newRhythmBar(40, 106).live(phase, e) })
	// The pads light in a pattern, and none at rest; at each step of the pattern one or two of them are lit.
	for step := range 16 {
		phase := (float64(step) + 0.2) / padRate
		lit := 0
		for pad := range padCount {
			if rhythmPad(phase, 0, pad) != 0 {
				t.Errorf("pad %d is lit at rest", pad)
			}
			if rhythmPad(phase, 1, pad) > 0 {
				lit++
			}
		}
		if lit < 1 || lit > 2 {
			t.Errorf("%d pads are lit at step %d of the pattern", lit, step)
		}
	}
	// The beams of the rig fan out at rest: the lamps stand in a splay that is the same on every client, symmetric about the middle.
	for i := range 9 {
		if a, b := rhythmAim(i, 9, 3.3, 0), rhythmAim(8-i, 9, 3.3, 0); math.Abs(float64(a+b)) > 1e-6 {
			t.Errorf("the lamps %d and %d of nine stand at %v and %v", i, 8-i, a, b)
		}
	}
	// The baton is held at the right of the conductor, which it never crosses, however far it beats.
	for _, phase := range phases {
		for _, e := range []float32{0, 0.5, 1} {
			if a := rhythmBaton(phase, e); a < -0.05 || a > 1.15 {
				t.Errorf("the baton is %v from the upright at phase %v and energy %v", a, phase, e)
			}
		}
	}
}

// The conductor leans toward the pointer, swells as the beat lands and is not turned or grown at rest.
func TestTheConductorLeansAndSwells(t *testing.T) {
	left, _, _ := rhythmPose(0, 0, -1, 0)
	right, _, _ := rhythmPose(0, 0, 1, 0)
	if left >= 0 || right <= 0 || math.Abs(float64(left+right)) > 1e-6 {
		t.Errorf("the conductor turns %v to look at the left and %v to look at the right", left, right)
	}
	if turn, grow, bob := rhythmPose(3.3, 0, 0, 0); turn != 0 || grow != 1 || bob != 0 {
		t.Errorf("the conductor at rest is turned %v, grown %v and bobbing %v", turn, grow, bob)
	}
	if _, grow, _ := rhythmPose(3.3, 0, 0, 1); grow < 1.09 {
		t.Errorf("the conductor swells to %v as the beat lands", grow)
	}
	if _, grow, _ := rhythmPose(3.3, 1, 0, 0); grow < 1 || grow > 1.05 {
		t.Errorf("the conductor swells to %v while it conducts", grow)
	}
	if _, _, bob := rhythmPose(3.3, 1, 0, 0); bob > 0 || bob < -2.001 {
		t.Errorf("the conductor bobs by %v", bob)
	}
}

// The motes drift around the place that each stands in, by as much as the picture is awake, and stand there at rest, inside the stage.
func TestTheMotesDriftAroundWhereTheyStandAndStandStillAtRest(t *testing.T) {
	const left, wide, head, high = 60, 900, 40, 212
	xs := map[float32]bool{}
	for i := range moteCount {
		rest := newRhythmMote(i, 12.3, 0, left, wide, head, high)
		if rest.dx != 0 || rest.dy != 0 {
			t.Errorf("mote %d drifts by (%v, %v) at rest", i, rest.dx, rest.dy)
		}
		if rest.x < left || rest.x > left+wide || rest.y < head || rest.y > head+high {
			t.Errorf("mote %d stands at (%v, %v), outside of the stage", i, rest.x, rest.y)
		}
		if rest.size < 2 || rest.size > 3.6 || rest.twinkle < 0 || rest.twinkle > 1 {
			t.Errorf("mote %d: size %v, twinkle %v", i, rest.size, rest.twinkle)
		}
		xs[rest.x] = true
		moved := newRhythmMote(i, 12.3, 1, left, wide, head, high)
		if moved.x != rest.x || moved.y != rest.y {
			t.Errorf("mote %d moves its place with the clock", i)
		}
		if math.Abs(float64(moved.dx)) > 9+1e-4 || math.Abs(float64(moved.dy)) > 7+1e-4 {
			t.Errorf("mote %d drifts by (%v, %v), farther than it may", i, moved.dx, moved.dy)
		}
	}
	if len(xs) < moteCount {
		t.Errorf("%d motes stand in %d places", moteCount, len(xs))
	}
}

// A light that fails goes on and off by chance, ever more of the time on, and burns steadily from 0.9 s on.
func TestALightThatFailsFlickersAndThenBurnsSteadily(t *testing.T) {
	var early, late, total float32
	for seed := range uint32(60) {
		for step := range 12 {
			at := float32(step) / 14
			got := rhythmFlicker(at, 0x51C+seed)
			if got != 1 && got != 0.3 {
				t.Fatalf("a light burns at %v", got)
			}
			total++
			if at < 0.4 {
				early += got
			} else {
				late += got
			}
		}
		for _, at := range []float32{0.9, 1, 2.5, 3600} {
			if rhythmFlicker(at, 0x51C+seed) != 1 {
				t.Errorf("a light still flickers %v s after the failure", at)
			}
		}
	}
	// Each light is on more of the time later on.
	earlySteps, lateSteps := float32(60*6), float32(60*6)
	if early/earlySteps >= late/lateSteps {
		t.Errorf("the lights burn %v of the time in the first 0.4 s, and %v after it: they do not settle", early/earlySteps, late/lateSteps)
	}
	if got := rhythmFlicker(-1, 1); got != 1 {
		t.Errorf("a light burns at %v before the failure", got)
	}
	_ = total
}

// The phase at which a piece ended is the one that the first frame that saw its end had, and the frames after it find it again; a piece
// that ended before the picture was drawn has none.
func TestTheFrozenPhaseIsTheOneOfTheEnd(t *testing.T) {
	var m rhythmMemory
	end := time.Unix(900, 0)
	if got := m.frozenPhase(time.Time{}, 12.5); got != 12.5 {
		t.Errorf("a piece that ended before the picture was drawn freezes at %v, not at the phase that it is at", got)
	}
	if got := m.frozenPhase(end, 20.25); got != 20.25 {
		t.Errorf("the first frame of an end freezes at %v, not at 20.25", got)
	}
	for _, phase := range []float64{20.4, 21, 44} {
		if got := m.frozenPhase(end, phase); got != 20.25 {
			t.Errorf("a later frame of the same end finds the phase %v, not 20.25", got)
		}
	}
	if got := m.frozenPhase(end.Add(time.Minute), 77); got != 77 {
		t.Errorf("another end freezes at %v, not at 77", got)
	}
}
