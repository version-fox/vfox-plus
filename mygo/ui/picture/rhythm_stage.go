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

// What the stage of the rhythm (rhythm.go) moves by: the numbers that the web interface has as well (mygo/web/src/rhythm-motion.ts,
// which a table of both in rhythm_internal_test.go holds to the same values), the hits that each part of the stage answers to, and what
// the rhythm of one picture remembers between its frames.

import (
	"math"
	"runtime"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// rhythmHash mixes two numbers into a third, by integer arithmetic that Go and TypeScript do alike: what each bar, mote and
// spark of the stage has of its own (its phase, its speed, where it stands) comes from it, so that it is the same in every frame
// and on every client.
func rhythmHash(a, b uint32) uint32 {
	h := a*0x9E3779B1 ^ (b+0x7F4A7C15)*0x85EBCA6B
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h *= 0x297A2D39
	h ^= h >> 15
	return h
}

// rhythmUnit is the k-th number from 0 to 1 that the seed h has, so that the several things that a bar has of its own (its
// speeds, its phases) come from one hash and do not go together.
func rhythmUnit(h, k uint32) float32 { return float32(rhythmHash(h, k)&0xFFFF) / 65536 }

// rhythmBump is a smooth hill of width w around 0: 1 at 0 and 0.37 at w.
func rhythmBump(dx, w float32) float32 {
	u := dx / max(w, 0.001)
	return float32(math.Exp(float64(-u * u)))
}

// rhythmOut eases from 0 to 1 and stays: fast first, then slow.
func rhythmOut(u float32) float32 {
	u = min(max(u, 0), 1)
	return 1 - (1-u)*(1-u)*(1-u)
}

// rhythmBlow is how a spring answers a blow that lands at t = 0: from 0 at the blow up to 1 at its peak and, on a spring that
// bounces, a little past 0 on the way back, for t seconds after it. What a hit does to a part of the stage is this on the spring
// of that part, so that the pads, the bars and the conductor each have a spring of their own, and a part whose spring does not
// bounce (those of effects) does not.
type rhythmBlow struct {
	omega, zeta, omegaD, peak float64
}

// newRhythmBlow is the answer of sp to a blow: e^(-ζωt)·sin(ω_d t) for a spring that bounces, and t·e^(-ωt) for one that is
// critically damped, scaled so that its peak is 1.
func newRhythmBlow(sp kit.Spring) rhythmBlow {
	b := rhythmBlow{omega: math.Sqrt(sp.Stiffness), zeta: sp.Damping}
	if b.zeta < 1 {
		b.omegaD = b.omega * math.Sqrt(1-b.zeta*b.zeta)
		peakAt := math.Atan2(b.omegaD, b.zeta*b.omega) / b.omegaD
		b.peak = math.Exp(-b.zeta*b.omega*peakAt) * math.Sin(b.omegaD*peakAt)
		return b
	}
	b.peak = math.Exp(-1) / b.omega
	return b
}

// at is where the part is t seconds after the blow: 0 before it, 1 at the peak and a little under 0 where the spring bounces back.
func (b rhythmBlow) at(t float32) float32 {
	if t <= 0 {
		return 0
	}
	x := float64(t)
	if b.zeta < 1 {
		return float32(math.Exp(-b.zeta*b.omega*x) * math.Sin(b.omegaD*x) / b.peak)
	}
	return float32(x * math.Exp(-b.omega*x) / b.peak)
}

// The springs of the parts of the stage, each answering a blow of its own: a pad goes down quickly and bounces back past where it
// was (fast spatial), the bars jump and settle (default spatial), the conductor, heavier, swells and settles slowly (slow spatial),
// and a flash of light fades without a bounce, as colours do (slow effects).
var (
	padBlow   = newRhythmBlow(kit.Expressive.FastSpatial)
	barBlow   = newRhythmBlow(kit.Expressive.DefaultSpatial)
	beatBlow  = newRhythmBlow(kit.Expressive.SlowSpatial)
	flashBlow = newRhythmBlow(kit.Expressive.SlowEffects)
)

// rhythmHit is a blow that landed on a pad of the main lane a moment ago: a line that vfox said, or a wave that the entrance of the
// picture, the pointer, a press or the end of the piece sent along the pads. Each part answers it by its own spring.
type rhythmHit struct {
	// pad is the pad that it landed on, from 0 to padCount - 1.
	pad int
	// since is how long ago it landed, in seconds.
	since float32
	// strength is how hard it fell, from 0 to 1.
	strength float32
	// seed makes the sparks that it throws its own.
	seed uint32
	// sparks says that it throws sparks and a ring, as a line that vfox said and a press do, and a wave of the entrance does not.
	sparks bool
	// dip, bar, beat and flash are the answers of the pad, the bars near it, the conductor and the light of the pad, at since.
	dip, bar, beat, flash float32
}

// newRhythmHit is the hit that landed since seconds ago on pad, with what each part of the stage answers.
func newRhythmHit(pad int, since, strength float32, seed uint32, sparks bool) rhythmHit {
	return rhythmHit{
		pad: pad, since: since, strength: strength, seed: seed, sparks: sparks,
		dip: strength * padBlow.at(since), bar: strength * barBlow.at(since), beat: strength * beatBlow.at(since),
		flash: strength * flashBlow.at(since),
	}
}

// rhythmMaxHits is how many hits a frame follows: more than the notes that are held and the waves that can be in flight at once.
const rhythmMaxHits = 40

// padCount is how many pads the main lane has, in a row.
const padCount = 4

// hitTime is how long a hit lasts: as long as the sparks that it throws fly.
const hitTime = 700 * time.Millisecond

// The waves that touch the stage: how long apart in time the pads feel one, and how hard it falls.
const (
	entranceStep     = 70 * time.Millisecond
	entranceStrength = 0.55
	hoverStep        = 55 * time.Millisecond
	hoverStrength    = 0.4
	pressStep        = 38 * time.Millisecond
	pressStrength    = 0.9
	// successStep is how long apart the pads bloom as a piece ends well.
	successStep     = 80 * time.Millisecond
	successStrength = 0.8
)

// rhythmWave adds to dst the hits of a wave that began at at, from the pad origin outwards: a pad feels it step for each pad that it is
// away, and a hit stays for as long as hitTime.
func rhythmWave(dst []rhythmHit, now, at time.Time, origin int, step time.Duration, strength float32, sparks bool, seed uint32) []rhythmHit {
	if at.IsZero() {
		return dst
	}
	for pad := range padCount {
		away := max(pad-origin, origin-pad)
		since := now.Sub(at.Add(time.Duration(away) * step))
		if since >= 0 && since < hitTime && len(dst) < rhythmMaxHits {
			dst = append(dst, newRhythmHit(pad, float32(since.Seconds()), strength, rhythmHash(seed, uint32(pad)), sparks)) //nolint:gosec // A pad is one of four.
		}
	}
	return dst
}

// rhythmSeedOf is a number that a note has of its own, from the moment that it was born and its lane.
func rhythmSeedOf(n note) uint32 {
	// The milliseconds of a moment wrap round, which is all that a seed asks of them.
	return rhythmHash(uint32(n.born.UnixMilli()), uint32(n.lane)) //nolint:gosec // A seed wraps.
}

// rhythmMemory is what the rhythm of one picture remembers between its frames, which are built anew: when it first appeared, how
// it was touched when it last drew and when that began, how far a press that is held has the pads down, where the pointer is, and
// the phase of the clock at which the piece that it shows ended. It is kept by the clock of the picture (memoryOf), which is the one
// thing that a picture keeps.
type rhythmMemory struct {
	born, last time.Time
	// over and pressed are what the picture was touched by when it last drew, and overAt and pressedAt when that began.
	over, pressed     bool
	overAt, pressedAt time.Time
	// overPad and pressPad are the pads that the pointer was nearest as that began, from which the wave goes out.
	overPad, pressPad int
	// frozenFor is the end that frozen is the phase of: the bars that stick, the baton that stops and the beams that hold lie where
	// they were as the piece failed or was cancelled.
	frozenFor time.Time
	frozen    float64
	// grooveFrom, grooveTo and grooveAt are the move of the share of the groove that the stage plays (see groove): from where it was as
	// the removal at the middle began to play or went back to waiting, to where it is going, on a spring since that moment. grooveSet
	// says that the first frame has seen what the share is.
	grooveFrom, grooveTo float32
	grooveAt             time.Time
	grooveSet            bool
	// down is how far a press that is held has the pads down, on a spring, and downVelocity how fast it goes.
	down, downVelocity float32
	// px and py are where the pointer was last seen over the picture, from its top left corner, and seen says that it was.
	px, py float32
	seen   bool
	// scratch is what the frames of the picture reuse.
	scratch rhythmScratch
}

// rhythms are the memories of the rhythms of the pictures, by the clock of the picture: the key is weak, so that a picture that
// goes takes its memory with it.
var rhythms = struct {
	sync.Mutex
	byClock map[weak.Pointer[kit.Awake]]*rhythmMemory
}{byClock: map[weak.Pointer[kit.Awake]]*rhythmMemory{}}

// memoryOf is the memory of the rhythm of the picture whose clock is wake: made at its first frame, and let go of with the clock.
// A picture that has no clock, as a frame that a test draws, remembers nothing.
func memoryOf(wake *kit.Awake) *rhythmMemory {
	if wake == nil {
		return &rhythmMemory{}
	}
	key := weak.Make(wake)
	rhythms.Lock()
	defer rhythms.Unlock()
	if m := rhythms.byClock[key]; m != nil {
		return m
	}
	m := &rhythmMemory{}
	rhythms.byClock[key] = m
	runtime.AddCleanup(wake, func(gone weak.Pointer[kit.Awake]) {
		rhythms.Lock()
		delete(rhythms.byClock, gone)
		rhythms.Unlock()
	}, key)
	return m
}

// groove is the share of the groove that the stage plays at now, which is 1 where the removal at its middle plays and waitingGroove
// where it waits: target says which. A removal that begins to play, or goes back to waiting, moves the share to its new value on the
// slow spatial spring from where it was as that began, and never past it, so that the bars do not jump as a removal that waited
// starts. The first frame, and a picture with less motion, have the share where the target says.
func (m *rhythmMemory) groove(target float32, now time.Time, still bool) float32 {
	if still || !m.grooveSet {
		m.grooveFrom, m.grooveTo, m.grooveAt, m.grooveSet = target, target, now, !still
		return target
	}
	if target != m.grooveTo {
		m.grooveFrom, m.grooveTo, m.grooveAt = m.grooveValue(now), target, now
	}
	return m.grooveValue(now)
}

// grooveValue is where the share of the groove is at now, on its way from grooveFrom to grooveTo.
func (m *rhythmMemory) grooveValue(now time.Time) float32 {
	return m.grooveFrom + (m.grooveTo-m.grooveFrom)*unitOf(rhythmStep(settleSpring, float32(now.Sub(m.grooveAt).Seconds())))
}

// frozenPhase is the phase of the clock as the piece that ended at ended ended: the first frame that saw that end keeps it, so that what
// stops at it stops where it was, and the later frames of the same end find it again. A piece that ended before the picture was drawn
// (ended is zero) has no moment to stop at, and the phase is the one that is given.
func (m *rhythmMemory) frozenPhase(ended time.Time, phase float64) float64 {
	if ended.IsZero() {
		return phase
	}
	if !m.frozenFor.Equal(ended) {
		m.frozenFor, m.frozen = ended, phase
	}
	return m.frozen
}

// notePointer tells the rhythm of the picture whose clock is wake where the pointer is over it, in dp from its top left corner:
// the bars near it lift, the lane that it is over lights, the conductor looks at it and a press goes out from the pad nearest to
// it. The picture forgets it as the pointer leaves (it paints Hovered false).
func notePointer(wake *kit.Awake, x, y float32) {
	m := memoryOf(wake)
	m.px, m.py, m.seen = x, y, true
}

// watchRhythm has the pointer that moves over el, and that presses it, tell the rhythm of the picture whose clock is wake where it
// is (notePointer). It adds to what the element does with the pointer already, and is called once, as the picture of a rhythm is
// built.
func watchRhythm(el ui.Element, wake *kit.Awake) {
	el.OnPointerMove(func(x, y float32) { notePointer(wake, x, y) })
	el.OnPointer(func(ev ui.PointerEvent) { notePointer(wake, ev.X, ev.Y) })
}

// step moves the memory on to the frame at now: a picture that is touched by the pointer or a press where it was not starts a wave
// of its own (it says that it did, so that the frame can say from which lane the wave goes out), a pointer that left is
// forgotten, and a press that is held has the pads down on the spring of the fast spatial. With less motion nothing is touched
// and nothing is down.
func (m *rhythmMemory) step(now time.Time, over, pressed, still bool) (entered, pressedNow bool) {
	if m.born.IsZero() {
		m.born, m.last = now, now
	}
	dt := min(max(now.Sub(m.last), 0), longestStep).Seconds()
	m.last = now
	if still {
		m.over, m.pressed, m.seen = false, false, false
		m.down, m.downVelocity = 0, 0
		return false, false
	}
	if over && !m.over {
		m.overAt, entered = now, true
	}
	if pressed && !m.pressed {
		m.pressedAt, pressedNow = now, true
	}
	m.over, m.pressed = over, pressed
	if !over && !pressed {
		m.seen = false
	}
	target := float32(0)
	if pressed {
		target = 1
	}
	m.down, m.downVelocity, _ = kit.Expressive.FastSpatial.Step(m.down, m.downVelocity, target, dt)
	return entered, pressedNow
}

// transformed paints what draw paints through m around (x, y), as turned does, but where turned is a variable, which a test may
// replace and to which the closure of draw is therefore handed on the heap, this is a call that leaves it on the stack: a frame of
// the rhythm throws dozens of shapes through a transform, and the allocation of each would be most of what it allocates.
func transformed(p *ui.Painter, m ui.Matrix, x, y float32, draw func()) {
	p.Transform(m.Around(x, y), draw)
}

// rhythmScratch is what a frame of the rhythm reuses, so that it allocates nothing for it: the hits, the notes that rise by
// themselves, the path of the shape of the conductor. A picture keeps one with its memory (a pool would be emptied by each run of the
// collector, and the frame after it would grow the path again).
type rhythmScratch struct {
	hits  [rhythmMaxHits]rhythmHit
	notes [24]note
	path  ui.Path
	// styles are the styles of the words (rhythm_text.go), styled how many are made and evict how many were made again; icons are the
	// drawings of the icons of the stories.
	styles [keptStyles]rhythmStyle
	styled int
	evict  int
	icons  [6]*ui.SVG
}
