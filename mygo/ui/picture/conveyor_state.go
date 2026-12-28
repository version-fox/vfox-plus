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

// What the conveyor remembers between its frames, beside the clock of its picture (kit.Awake): the springs of what leans, hops and
// follows, where the pointer is and what it did, the turn of its gears, and the scratch that its drawing reuses so that a frame
// makes no objects of its own (budget_test.go). The frame of the picture is made anew for each painting and belongs to activity.go,
// so the state is found by the clock, which is the picture's own and lives as long as it does.

import (
	"math"
	"runtime"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The springs of the conveyor, by number: a spring of its own for each part that moves, so that no two move as one.
const (
	// vPresence is how near the pointer is to the picture, 0 to 1, and vGazeX and vGazeY where it looks, in dp of the picture.
	vPresence = iota
	vGazeX
	vGazeY
	// vAttention is how much the picture is looked at, 0 to 1: the pointer is over it or presses it, where it is is not known.
	vAttention
	// vLag is where a mass that trails the parcel is, in units of the world: what the parcel leans, stretches and wobbles by as it
	// starts, goes and stops.
	vLag
	// vMateX is where the helper that watches the parcel stands, in units of the world, and vPupilX and vPupilY where its eyes look.
	vMateX
	vPupilX
	vPupilY
	// vLean0 to vLean3 are how far the signs of the four stations lean towards the pointer, in dp, along x.
	vLean0
	vLean1
	vLean2
	vLean3
	// vBob0 is how far the tile of the shelf where a version lands has risen for the pointer near it, in units (tileLift), and the
	// springs after it, as many as the shelf has tiles at most (maxTiles), those of the tiles of the versions that were installed
	// before.
	vBob0
	vCount = vBob0 + maxTiles
)

// maxTiles is how many tiles the shelf has at most: three boards in each of the bays that it has (maxBays beyond the first).
const maxTiles = 3 * (1 + maxBays)

// cvNums are the numbers of one frame of the conveyor that its parts share: they are made once, at the start of the frame, by
// conveyorPainter.prepare, and read by each part that draws.
type cvNums struct {
	// e and ph are the energy and the phase of the clock (frame.energy, frame.phase): what moves by itself moves by sin(ph) and
	// as far as e lets it.
	e, ph float64
	// pres is how near the pointer is, and gaze where it looks, in dp of the window: they need where the pointer is (watchPointer).
	// attn is how much the picture is looked at, which needs only that the pointer is over it or presses it.
	pres, attn float64
	gaze       point
	// since is the seconds since the parcel changed what it is doing, tPress since the pointer pressed the picture and tEnded
	// since it ended; each a long time for none.
	since, tPress, tEnded float64
	// The pose of the parcel: its centre x, its bottom y, its z, its size, its lean and how far it has gone into the bin.
	x, y, z       float64
	w, h, d, lean float64
	slide         float64
	// hop is how high a press has thrown the parcel, in units.
	hop float64
	// stamp is where the stamp of the third station is in its cycle, 0 to 1, and hit the seconds since it struck, a long time before
	// its first strike.
	stamp, hit float64
	// beam is where the beam that scans the parcel at the third station is, 0 to 1 along its way.
	beam float64
	// drive is how far the gears have turned, in teeth.
	drive float64
	// cheer is how glad the helper is, from 0 to 1; sad how sad.
	cheer, sad float64
	// age is the seconds since the picture was first drawn, a long time for one that has no clock or none that moves (entry).
	age float64
	// flash is how far the light of the room has swelled for a version that landed, and dip how far its lights are out for one that
	// failed, each from 0 to 1 and 0 at rest (roomSwell, roomFlicker); jolt is how far the room is shaken for it, in dp.
	flash, dip float64
	jolt       point
	// shown says that the parcel is there to be seen.
	shown bool
}

// conveyorState is what one conveyor remembers: see the top of the file.
type conveyorState struct {
	// look is where the pointer is and what it did, which the events of the element tell (watchPointer).
	look pointerLook
	// v are the springs, by number, and dt the seconds that this frame steps them by.
	v      [vCount]sprung
	dt     float64
	last   time.Time
	still  bool
	moving bool
	// born is the time of the first frame that the clock of the picture is awake in, which the entrance of the room is the age from.
	born time.Time
	// wasPressed is whether the painter saw the picture pressed in the frame before, for a press that no event told of.
	wasPressed bool
	// drive is how far the gears have turned, in teeth, and driveAt when it was stepped to.
	drive   float64
	driveAt time.Time
	// n are the numbers of the frame, and the rest is what the drawing reuses in each frame: the paths of a polygon and of a
	// shape, the points of a line, and the painter of the conveyor itself, which would be made anew in each frame.
	n     cvNums
	path  ui.Path
	scrap ui.Path
	line  [][2]float32
	// legs are where the legs of the belt stand (conveyorPainter.legs).
	legs  []float64
	paint conveyorPainter
}

// pointerLook is what the events of the pointer tell the conveyor.
type pointerLook struct {
	// x and y are where the pointer was last over the picture, in dp from its top left corner; set says that it was.
	x, y float32
	set  bool
	// pressedAt is when the pointer last pressed the picture, and pressX and pressY where; zero before the first press.
	pressedAt      time.Time
	pressX, pressY float32
}

var (
	conveyorStates   = map[weak.Pointer[kit.Awake]]*conveyorState{}
	conveyorStatesMu sync.Mutex
)

// conveyorStateOf is the state of the conveyor whose clock is wake: made at the first frame, and let go of with the clock. A
// conveyor that has no clock, as a frame that a test draws, has a state of its own for that frame.
func conveyorStateOf(wake *kit.Awake) *conveyorState {
	if wake == nil {
		return newConveyorState()
	}
	key := weak.Make(wake)
	conveyorStatesMu.Lock()
	defer conveyorStatesMu.Unlock()
	if st, ok := conveyorStates[key]; ok {
		return st
	}
	st := newConveyorState()
	conveyorStates[key] = st
	runtime.AddCleanup(wake, func(key weak.Pointer[kit.Awake]) {
		conveyorStatesMu.Lock()
		delete(conveyorStates, key)
		conveyorStatesMu.Unlock()
	}, key)
	return st
}

func newConveyorState() *conveyorState {
	st := &conveyorState{line: make([][2]float32, 0, 96), legs: make([]float64, 0, 12)}
	st.paint.st = st
	st.paint.faceRun = st.paint.parcelFace
	st.paint.shapeRun = st.paint.fillScrap
	st.paint.boxRun = st.paint.fillBox
	st.paint.iconRun = st.paint.fillIcon
	return st
}

// watchPointer has the pointer that moves over el, and that presses it, tell the conveyor of the picture whose clock is wake where
// it is and when it pressed (conveyorStateOf): the helper looks at it, what is near it leans, and a press makes a ring and has the
// parcel hop. It is called once, as the picture of a conveyor is built, and adds to what the element does with the pointer
// already (the turn of the view, the clock). now is the time of the window.
func watchPointer(el ui.Element, wake *kit.Awake, now func() time.Time) {
	st := conveyorStateOf(wake)
	el.OnPointerMove(func(x, y float32) {
		st.look.x, st.look.y, st.look.set = x, y, true
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		st.look.x, st.look.y, st.look.set = ev.X, ev.Y, true
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			st.look.pressedAt, st.look.pressX, st.look.pressY = now(), ev.X, ev.Y
			wake.Poke(kit.TouchPointer, now())
			el.Repaint()
		}
	})
}

// begin starts a frame of the conveyor at now: its springs move as far as the time since the last frame takes them (as
// springs.begin does for those of the picture), or go to their targets at once where nothing moves.
func (st *conveyorState) begin(now time.Time, still bool) {
	st.dt = 0
	if !st.last.IsZero() {
		step := longestStep
		if !st.moving {
			step = firstStep
		}
		st.dt = min(max(now.Sub(st.last), 0), step).Seconds()
	}
	st.last, st.still, st.moving = now, still, false
}

// ease moves spring i towards target on sp, and says where it is.
func (st *conveyorState) ease(i int, target float32, sp kit.Spring) float32 {
	v := &st.v[i]
	if st.still {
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

// put sets spring i to x, at rest.
func (st *conveyorState) put(i int, x float32) { st.v[i] = sprung{x: x} }

// velocity is how fast spring i goes, in units a second.
func (st *conveyorState) velocity(i int) float32 { return st.v[i].v }

// toothSpeed is how fast the gears turn at full energy, in teeth a second, and gearPull how hard the next tooth draws them as the
// energy goes, in teeth a second for each tooth that is left.
const (
	toothSpeed = 5.5
	gearPull   = 14
)

// turnGears moves the gears on by the energy, and, as the energy eases away, on to the next tooth: the gears of a picture at
// rest are the gears that were drawn, whatever they went through (the pictures at rest are the same whatever touched them,
// awake_test.go), and they come to their place without going back. It returns how far the gears have turned, in teeth.
func (st *conveyorState) turnGears(now time.Time, energy float64) float64 {
	if st.driveAt.IsZero() || st.still {
		st.driveAt = now
		if st.still {
			st.drive = math.Round(st.drive)
		}
		return st.drive
	}
	dt := min(max(now.Sub(st.driveAt).Seconds(), 0), 0.1)
	st.driveAt = now
	if dt == 0 {
		return st.drive
	}
	next := math.Ceil(st.drive - 1e-9)
	if energy <= 0 {
		// At rest: the tooth that it was going to.
		st.drive = next
		return st.drive
	}
	// The gears run by the energy, and the less awake it is, the more they are drawn to the next tooth, which they reach as they
	// stop.
	pull := (1 - energy) * (1 - energy) * gearPull * (next - st.drive)
	st.drive += (energy*toothSpeed + pull) * dt
	if energy < 0.02 && next-st.drive < 0.08 {
		st.drive = next
	}
	return st.drive
}
