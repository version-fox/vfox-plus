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

// What the locks remember between their frames, beside the clock of their picture (kit.Awake): the springs of what the story of
// the task moves (the cycle, the end, the queue), of the water that fills and drains, of the gates, and of what a touch leans,
// hops and flees (the reeds, the birds, the fish, the ducks, the boats), the ripples that the pointer made, and where the pointer
// is. The frame of the picture is made anew for each painting and belongs to activity.go, so the memory is found by the clock,
// which is the picture's own and lives as long as it does. Everything here is fixed in size: a frame of the locks makes no object
// of its own.
//
// What moves by itself is not here: it is a function of the phase of the clock and of its energy (locks_world.go, sway), or of
// the phase and of how far the task runs (locks_cycle.go), and rests where the energy is 0 and the task does not run. What is here
// answers the story or a touch, and goes back to where it rests as that ends: its springs are put there at once where the picture
// rests, so that the picture at rest is the same whatever touched it (awake_test.go).

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// What the locks have of each kind, which a test counts.
const (
	// lockClumps are the clumps of reeds, lockBirds the birds on the towers of the gates, lockFishes the fish and lockDucks the
	// ducks that swim; lockLamps are the lamps of the gates, and the lamp of the keeper's window after them.
	lockClumps = 7
	lockBirds  = 3
	lockFishes = 3
	lockDucks  = 4
	lockLamps  = lockGates + 1
	// lockDrops are the ripples that the pointer makes on the water at most: a pointer that crosses the water at a walk has a trail
	// of them as long as they last.
	lockDrops = 14
)

// The springs of the locks, by number: a spring of its own for each part, so that no two move as one.
const (
	// lkRun, lkDone, lkFail and lkHalt say how far the task that is shown runs, succeeded, failed and was cancelled, and lkQueue
	// that tasks wait: from 0 to 1, on springs of the effects, which the boats and the lights of the story change by.
	lkRun   = 0
	lkDone  = 1
	lkFail  = 2
	lkHalt  = 3
	lkQueue = 4
	// lkFlag is how high the flag stands, from 0 to 1, which goes a little over its top as it is raised.
	lkFlag = 5
	// lkFill is how full each chamber is, from 0 to 1, as the water in it moves; lkOpen how far each gate is lowered; lkSwell how
	// far the water of the upper and of the lower basin was lifted, in dp.
	lkFill  = 6
	lkOpen  = lkFill + lockMaxN
	lkSwell = lkOpen + lockGates
	// lkReed is how far each clump of reeds leans, in dp at its tip; lkBird how high each bird is off its perch, in dp, and below
	// it as it lands; lkFish how far each fish fled and lkDuck each duck, in dp; lkKnock how far each gate was knocked sideways, in
	// dp; lkLamp how much each lamp shines above its own light.
	lkReed  = lkSwell + 2
	lkBird  = lkReed + lockClumps
	lkFish  = lkBird + lockBirds
	lkDuck  = lkFish + lockFishes
	lkKnock = lkDuck + lockDucks
	lkLamp  = lkKnock + lockGates
	// lkLift is how far each boat dipped and lkHeel how far it heeled, in dp at its ends; lkSag how much its rope sagged more than
	// it does; lkSign how far the plaque swung; lkHouse how much smoke the chimney puffed.
	lkLift  = lkLamp + lockLamps
	lkHeel  = lkLift + lockBoats
	lkSag   = lkHeel + lockBoats
	lkSign  = lkSag + lockBoats
	lkHouse = lkSign + 1
	// lkParX and lkParY are where the pointer leans the far layers of the landscape, from -1 to 1, and lkWispX and lkWispY where
	// the insect that follows it is, in dp from its perch.
	lkParX  = lkHouse + 1
	lkParY  = lkParX + 1
	lkWispX = lkParY + 1
	lkWispY = lkWispX + 1
	// lkGlow is how brightly the light that the pointer carries shines, from 0 to 1, and lkGlowX and lkGlowY where it is, in dp from
	// the corner of the picture.
	lkGlow  = lkWispY + 1
	lkGlowX = lkGlow + 1
	lkGlowY = lkGlowX + 1
	lkCount = lkGlowY + 1
)

// lockKind is a kind of small detail of the locks, which a test can leave out one at a time (lockOff) to see that it is in the
// picture. Each is a kind of its own: the water has crests, glints and shafts of light, the sky clouds and stars, and so on.
type lockKind uint32

const (
	lockCrest lockKind = 1 << iota
	lockGlint
	lockShaft
	lockFish
	lockDuck
	lockLily
	lockReed
	lockBird
	lockSmoke
	lockDrip
	lockMoss
	lockRope
	lockLamp
	lockMote
	lockCloud
	lockStar
	lockFlag
	lockFoam
	lockTree
	lockMirror
	lockWisp
	lockTuft
	lockFlower
	lockIron
	lockHalo
)

// lockKinds are the names of the kinds, in the order of their bits.
var lockKinds = [...]string{
	"crest", "glint", "shaft", "fish", "duck", "lily", "reed", "bird", "smoke", "drip", "moss", "rope", "lamp", "mote", "cloud",
	"star", "flag", "foam", "tree", "mirror", "wisp", "tuft", "flower", "iron", "halo",
}

// lockOff is the kinds of detail that the locks leave out: none, but in a test.
var lockOff atomic.Uint32

// lockDrawn says that the locks draw the kind of detail k.
func lockDrawn(k lockKind) bool { return lockOff.Load()&uint32(k) == 0 }

// lockDrop is a ripple that the pointer made: where it fell, when (the phase of the clock), how far it reaches and how it was
// made.
type lockDrop struct {
	x, y, reach float32
	born        float64
	// splash says that a press made it: it throws drops of water as well.
	splash, live bool
}

// lockState is what one picture of the locks remembers: see the top of the file.
type lockState struct {
	// x and y are where the pointer was last over the picture, in dp from its top left corner, which the events of the element tell
	// (watchLocks); seen says that they did. pressed says that a press came by them, at pressX and pressY.
	x, y           float32
	seen           bool
	pressX, pressY float32
	pressed        bool
	// last is when the frame before this one began, dt the seconds since, and t the seconds that the picture has been stepped for,
	// by which what answers a touch is timed. rest says that the picture is at rest (its energy is 0, or it moves nothing), fresh
	// that this is its first frame, and moving that a spring moved in this one.
	last                       time.Time
	dt, t                      float64
	rest, fresh, moving, begun bool
	// v are the springs, by number.
	v [lkCount]sprung
	// held and down are what the frame before saw of the pointer, by which the frame tells that it came, went or pressed.
	held, down bool
	// near says, for each bird, that the pointer was near it in the frame before; from and until are when it hops: the seconds of
	// t.
	near        [lockBirds]bool
	from, until [lockBirds]float64
	// failed and done are what the frame before saw of the story, by which the frame tells that the water sloshed.
	failed, done bool
	// drops are the ripples, next the one that the next takes and (dropX, dropY) where the pointer was as the last of them was made
	// by its passing, from which it must have gone some way for another to be.
	drops        [lockDrops]lockDrop
	next         int
	dropX, dropY float32
	dropSet      bool
}

var (
	lockStates   = map[weak.Pointer[kit.Awake]]*lockState{}
	lockStatesMu sync.Mutex
)

// lockStateOf is the memory of the locks whose clock is wake: made at the first frame, and let go of with the clock. Locks that
// have no clock, as a frame that a test draws, have a memory of their own for that frame.
func lockStateOf(wake *kit.Awake) *lockState {
	if wake == nil {
		return &lockState{}
	}
	key := weak.Make(wake)
	lockStatesMu.Lock()
	defer lockStatesMu.Unlock()
	if st, ok := lockStates[key]; ok {
		return st
	}
	st := &lockState{}
	lockStates[key] = st
	runtime.AddCleanup(wake, func(key weak.Pointer[kit.Awake]) {
		lockStatesMu.Lock()
		delete(lockStates, key)
		lockStatesMu.Unlock()
	}, key)
	return st
}

// watchLocks has the pointer that moves over el, and that presses it, tell the locks of the picture whose clock is wake where it is
// and that it pressed (lockStateOf): the reeds lean away from it, the far hills lean with it, the birds hop, the fish and the ducks
// flee, an insect follows it, the lamps near it shine, the water rings where it passes, and a press makes a splash and a swell. It
// is called once, as the picture of the locks is built, and adds to what the element does with the pointer already (the clock).
// now is the time of the window. Without it, the locks know that the pointer is over the picture (kit.TouchPointer) and that it
// presses it, and not where.
func watchLocks(el ui.Element, wake *kit.Awake, now func() time.Time) {
	st := lockStateOf(wake)
	el.OnPointerMove(func(x, y float32) {
		st.x, st.y, st.seen = x, y, true
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		st.x, st.y, st.seen = ev.X, ev.Y, true
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			st.pressX, st.pressY, st.pressed = ev.X, ev.Y, true
			wake.Poke(kit.TouchPointer, now())
			el.Repaint()
		}
	})
}

// begin starts a frame of the locks at now: its springs move as far as the time since the last frame takes them (as springs.begin
// does for those of the picture), or are put where they rest where the picture rests. energy is how awake the picture is, and
// still that it moves nothing.
func (st *lockState) begin(now time.Time, still bool, energy float32) {
	st.dt = 0
	if !st.last.IsZero() {
		step := longestStep
		if !st.moving {
			step = firstStep
		}
		st.dt = min(max(now.Sub(st.last), 0), step).Seconds()
	}
	st.fresh = !st.begun
	st.begun = true
	st.last, st.moving = now, false
	st.rest = still || energy <= 0
	st.t += st.dt
	if st.rest {
		// What answers a touch has nothing to answer at rest: it is where it rests, and what it remembered is forgotten.
		st.near = [lockBirds]bool{}
		st.from, st.until = [lockBirds]float64{}, [lockBirds]float64{}
		st.drops = [lockDrops]lockDrop{}
		st.dropSet, st.held, st.down, st.pressed = false, false, false, false
		st.t = 0
		// What was pushed and is not eased by this frame stands still, as what is eased does.
		for i := range st.v {
			st.v[i].v = 0
		}
	}
}

// ease moves spring i towards target on sp, and says where it is: at its target at once where the picture rests, and at the
// first frame.
func (st *lockState) ease(i int, target float32, sp kit.Spring) float32 {
	v := &st.v[i]
	if st.rest || st.fresh {
		v.x, v.v = target, 0
		return target
	}
	if v.x == target && v.v == 0 {
		return target
	}
	var rests bool
	v.x, v.v, rests = sp.Step(v.x, v.v, target, st.dt)
	if !rests {
		st.moving = true
	}
	return v.x
}

// kick gives spring i a push of dv, in its units a second, which it answers as the spring does: it overshoots and comes back.
func (st *lockState) kick(i int, dv float32) {
	if st.rest {
		return
	}
	st.v[i].v += dv
	st.moving = true
}

// drop makes a ripple at (x, y) that reaches as far as reach, at phase, in the place of the oldest.
func (st *lockState) drop(x, y, reach float32, phase float64, splash bool) {
	st.drops[st.next] = lockDrop{x: x, y: y, reach: reach, born: phase, splash: splash, live: true}
	st.next = (st.next + 1) % lockDrops
}
