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

// What the tests of the locks reach into: the pointer that watchLocks tells the memory of a picture, which the Tester cannot
// tell until activity.go has the picture watch its element (see locks_state.go), the kinds of detail that the locks can leave out,
// and the numbers that the web interface draws with too.

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// LockPointer tells every picture of the locks where the pointer is, in dp from its top left corner, as the move of the pointer
// over it does once the element is watched.
func LockPointer(x, y float32) {
	lockStatesMu.Lock()
	defer lockStatesMu.Unlock()
	for _, st := range lockStates {
		st.x, st.y, st.seen = x, y, true
	}
}

// LockPress tells every picture of the locks that the pointer pressed it at (x, y), as a press on it does once it is watched.
func LockPress(x, y float32) {
	lockStatesMu.Lock()
	defer lockStatesMu.Unlock()
	for _, st := range lockStates {
		st.x, st.y, st.seen = x, y, true
		st.pressX, st.pressY, st.pressed = x, y, true
	}
}

// LockMemories is how many pictures of the locks have a memory.
func LockMemories() int {
	lockStatesMu.Lock()
	defer lockStatesMu.Unlock()
	return len(lockStates)
}

// LockUnrest is how much of the locks is on its way, in all the pictures of the locks that have a memory: the springs that move, and
// the ripples that live. A picture whose touch is over, and whose springs have come to rest, has none.
func LockUnrest() (springs, drops int) {
	lockStatesMu.Lock()
	defer lockStatesMu.Unlock()
	for _, st := range lockStates {
		for i := range st.v {
			if st.v[i].v != 0 {
				springs++
			}
		}
		for i := range st.drops {
			if st.drops[i].live {
				drops++
			}
		}
	}
	return springs, drops
}

// LockKinds are the names of the kinds of detail that the locks have, which LockLeaveOut leaves out one at a time.
var LockKinds = lockKinds[:]

// LockKindBits are the bits of the kinds of detail, in the order of LockKinds.
func LockKindBits() []uint32 {
	bits := make([]uint32, len(lockKinds))
	for i := range lockKinds {
		bits[i] = 1 << i
	}
	return bits
}

// LockLeaveOut has the locks leave out the kind of detail named, until the test ends.
func LockLeaveOut(t testing.TB, name string) {
	t.Helper()
	for i, kind := range lockKinds {
		if kind == name {
			lockOff.Store(1 << i)
			t.Cleanup(func() { lockOff.Store(0) })
			return
		}
	}
	t.Fatalf("the locks have no kind of detail named %q", name)
}

// The numbers of the locks that the tests hold the web interface to.
const (
	LockPier   = lockPier
	LockLeaf   = lockLeaf
	LockMargin = lockMargin
	LockHop    = lockHop
	LockStart  = lockStart
	LockLife   = lockLife
	LockNarrow = lockNarrow
)

// LockSkyBands are the bands of the sky.
func LockSkyBands() []float32 { return lockSky[:] }

// LockFlight is a boat of the cycle of the locks: where its middle is in dp from the left of the picture, how opaque it is, and the
// body of water that it leaves and the one that it enters (the same where it sails in).
type LockFlight struct {
	X, Alpha float32
	From, To int
}

// LockPlace is a place in a picture of the locks, in dp from its top left corner.
type LockPlace struct{ X, Y float32 }

// lockSceneOf is the scene of the locks in a picture of width by height dp, without a painter: its geometry and nothing else.
func lockSceneOf(width, height float32) *lockScene {
	s := &painting{f: &frame{text: 1}, r: ui.Rect{W: width, H: height}}
	return &lockScene{painting: s, g: s.lockGeometry()}
}

// LockCycleAt is the cycle of the locks of a picture of width by height dp at phase seconds of its clock: how many chambers the
// flight has, how full each chamber is (from 1), how far each gate is lowered (from 0) and the boats at work, and how long a lap of
// it takes.
func LockCycleAt(width, height float32, phase float64) (chambers int, fill, open []float32, boats []LockFlight, lap float64) {
	l := lockSceneOf(width, height)
	l.cycle(phase)
	n := l.g.n
	fill = append(fill, l.cyc.fill[1:n+1]...)
	open = append(open, l.cyc.open[:n+1]...)
	for _, b := range l.cyc.boat {
		boats = append(boats, LockFlight{X: b.x, Alpha: b.alpha, From: b.a, To: b.b})
	}
	return n, fill, open, boats, float64(n+2) * lockHop
}

// LockPlaces are where the reeds, the birds and the lamps of the locks stand in a picture of width by height dp.
func LockPlaces(width, height float32) (reeds, birds, lamps []LockPlace) {
	l := lockSceneOf(width, height)
	for c := range lockClumps {
		x, h := l.reedAt(c)
		reeds = append(reeds, LockPlace{X: x, Y: l.g.floor - h/2})
	}
	for i := 0; i <= l.g.n; i++ {
		x, y := l.birdAt(i)
		birds = append(birds, LockPlace{X: x, Y: y})
	}
	for k := 0; k <= l.g.n; k++ {
		x, y := l.lampAt(k)
		lamps = append(lamps, LockPlace{X: x, Y: y})
	}
	return reeds, birds, lamps
}

// LockWaterline is where the water of the locks ends and the ground begins in a picture of width by height dp, and where the coping
// of the walls is: the rows between them are the water and the walls.
func LockWaterline(width, height float32) (coping, floor float32) {
	l := lockSceneOf(width, height)
	return l.g.coping, l.g.floor
}
