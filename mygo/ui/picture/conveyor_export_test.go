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

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// ConveyorDetails are the names of the details of the scene of the conveyor (conveyor_motion.go: detail), each of which a test
// can draw alone.
var ConveyorDetails = []string{
	"beam", "floor", "sheen", "rollers", "decals", "cogs", "lamps", "cone", "magnifier", "funnel", "stamp", "scan", "claw", "dust",
	"queue", "sparkles", "confetti", "smoke", "ripple", "strike", "ring", "mascot", "touch", "pendants", "room", "walk", "flash", "alarm", "steam",
}

// OnlyConveyorDetail has the conveyor draw the detail that is called name and no other ("none" is the name of no detail: nothing
// of what the scene does by itself is drawn), until the test ends.
func OnlyConveyorDetail(t testing.TB, name string) {
	saved := detailOff
	detailOff = func(n string) bool { return n != name }
	t.Cleanup(func() { detailOff = saved })
}

// PointConveyorAt tells every conveyor that is alive that the pointer is at (x, y) in its picture, in dp from its top left corner,
// as the events of its element do (watchPointer); with press it pressed there as of the last frame of its window.
func PointConveyorAt(x, y float32, press bool) {
	conveyorStatesMu.Lock()
	defer conveyorStatesMu.Unlock()
	for _, st := range conveyorStates {
		st.look.x, st.look.y, st.look.set = x, y, true
		if press {
			st.look.pressedAt, st.look.pressX, st.look.pressY = st.last, x, y
		}
	}
}

// ConveyorStates is how many conveyors are alive.
func ConveyorStates() int {
	conveyorStatesMu.Lock()
	defer conveyorStatesMu.Unlock()
	return len(conveyorStates)
}

// HoldsAFrame says whether any conveyor that is alive holds the painter of its last frame, which would keep the window alive.
func HoldsAFrame() bool {
	conveyorStatesMu.Lock()
	defer conveyorStatesMu.Unlock()
	for _, st := range conveyorStates {
		if st.paint.painting != nil {
			return true
		}
	}
	return false
}

// WatchConveyorPointer is watchPointer.
func WatchConveyorPointer(el ui.Element, wake *kit.Awake, now func() time.Time) {
	watchPointer(el, wake, now)
}

// ConveyorLook is what the conveyor of the clock knows of the pointer: where it was last over the picture, whether it was, and when
// and where it pressed.
func ConveyorLook(wake *kit.Awake) (x, y float32, set bool, pressedAt time.Time, pressX, pressY float32) {
	look := conveyorStateOf(wake).look
	return look.x, look.y, look.set, look.pressedAt, look.pressX, look.pressY
}

// ConveyorAnchors are where what the pointer can be put on is in a conveyor of w by h dp, in dp from the top left corner of its
// picture: the signs of the four stations, the tile of the shelf where a version lands, and the tray of the queue. They are taken
// from the view that the conveyor draws with, so that a test that points at them follows the layout where it changes.
func ConveyorAnchors(w, h float32) (signs [4][2]float32, tile, tray [2]float32) {
	f := &frame{text: 1}
	cam, lay := f.view(ui.Rect{W: w, H: h})
	for i := range signs {
		at := cam.at(lay.station(i)+badgeDX, headY, -0.04)
		signs[i] = [2]float32{at.x, at.y}
	}
	at := cam.at(lay.shelf(), 1.2, -0.05)
	tile = [2]float32{at.x, at.y}
	at = cam.at(lay.queue(), 0.5, 0)
	tray = [2]float32{at.x, at.y}
	return signs, tile, tray
}

// ConveyorSpread is the stretch of the distances along the belt of a conveyor of w by h dp (1 where it is narrow), and the number of
// bays that its shelf has beyond the first.
func ConveyorSpread(w, h float32) (k float64, bays int) {
	l := spreadOf(w, h)
	return l.k, l.bays
}

// Glint is where the glint i of a badge at (x, y) of the size size is, as the conveyor draws it.
func Glint(i int, x, y, size float32) (float32, float32) {
	c := glint(i, point{x, y}, size)
	return c.x, c.y
}
