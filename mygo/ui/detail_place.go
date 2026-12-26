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

package ui

import (
	"math"
	"time"

	mui "github.com/egoist/mygo/ui"
)

const (
	// placeTolerance is how far from a place, in dp, the list is at it.
	placeTolerance = 0.5
	// placeStalls is how many frames in a row the list may show the same place and the same room before the room is taken to have
	// stopped growing: the first frame of a spring moves little, and the last ones move nothing.
	placeStalls = 3
	// placeSpan is the longest that a place is asked for, which the room of a tab does not need: it grows in a fraction of it. It
	// is there so that a page that keeps changing cannot keep the window drawing.
	placeSpan = time.Second
)

// placeNear says whether two places of the list are the same, but for what a float32 makes of the sums of the layout.
func placeNear(a, b float32) bool { return math.Abs(float64(a-b)) <= placeTolerance }

// placeRestore brings the list of the details back to the place that the tab it swaps to was left at.
//
// The list is a virtual list, which keeps the place that it is asked to scroll to within the rows that it has laid out, and the
// room of the tab that comes grows in over some frames (kit.CollapseRoom): in the frame of the swap the rows of the tab that
// comes are not there, and the place is cut to what the page is as tall as then, at the end of the tab that goes, or of the
// header where that tab is short. A place asked for once is then lost, and the list stays where it was cut as the room grows
// under it. So the place is asked for in each frame, which the list lays out with the room that the frame has, until the list
// is at it, or the room has stopped growing short of it (the tab is not as tall as it was, and the list is at its end), or the
// person has taken the list in hand.
//
// The loop runs a frame at a time and only until then: a window with the tabs at rest draws no frame for it, and holds no timer.
type placeRestore struct {
	scroll *mui.ScrollState
	loop   *mui.FrameLoop
	// content is how tall the rows of the list are together, which is how much room the tab has grown to: not how far the list
	// scrolls, which is nothing while the rows are not as tall as the window.
	content func() float32
	// target is the place that is asked for, and active says that it is asked for still. A press on the list cuts it short without the
	// place being lost: owed says that the place is still the person's, as long as the list is where it was as they pressed (pressedAt),
	// which is as long as no frame has shown it anywhere else (moved).
	target    float32
	active    bool
	owed      bool
	pressedAt float32
	// y and room are where the list was, and how tall its rows were, as the last frame showed it, and still counts the frames in a row
	// that showed the same of both; frames counts the frames the place was asked for in and spent how long they took.
	y, room       float32
	still, frames int
	spent         time.Duration
}

// newPlaceRestore makes the restore of the place of scroll, in the view that is being made: the loop stops with the view.
func newPlaceRestore(scroll *mui.ScrollState) *placeRestore {
	r := &placeRestore{scroll: scroll}
	r.loop = mui.OnFrame(r.step)
	// A loop starts as it is made, and has nothing to ask for until a tab swaps.
	r.loop.Stop()
	// The debt of a press ends as a frame shows the list anywhere else, and not as the tabs swap: the bar of the list, which is dragged, is
	// not heard by the list's handlers, and a list that was taken away and brought back to the place that it was pressed at is the
	// person's there, which the swap would take for the place that the press found it at. The watch runs where the place changes and
	// asks for no frame.
	mui.Watch(scroll.Y, func(y, _ float32) { r.moved(y) })
	return r
}

// moved is told where a frame showed the list. It ends the debt of a press (owed) where the list is anywhere but where the press found it:
// the place that the person has the list at is the place that it is at from then on, and stays so where the list comes back to the place
// of the press.
func (r *placeRestore) moved(y float32) {
	if r.owed && !placeNear(y, r.pressedAt) {
		r.owed = false
	}
}

// place is where the person has the list: where it is, or, while a place is asked for, that place, which a list on its way to it is
// not at yet. A tab that is left again in the frames of its room growing is left at the place that it was swapped to, and so is one that
// is left by a press, which cut the place short: the press that swaps the tabs comes first, and the list has not moved since.
func (r *placeRestore) place() float32 {
	y := r.scroll.Y()
	r.moved(y)
	if r.active || r.owed {
		return r.target
	}
	return y
}

// pending says whether the list is on its way to a place that was asked for, or was cut short by a press on its way to it: the person's
// place is then that one, and not where the list is (place).
func (r *placeRestore) pending() bool { return r.active || r.owed }

// once asks for place in the next layout alone, for a swap whose rows are all in place in the first frame: the versions to download are,
// and the tab that comes back from them is, as the page that is made with it is. There is no room to wait for, and the list, whose
// rows are not all measured, is left to place them as it measures them. The versions that are rows of the list are asked for by
// version instead (versionAnchor).
func (r *placeRestore) once(place float32) {
	r.stop()
	r.scroll.ScrollTo(0, place)
}

// begin asks for place, from the frame that the swap is drawn in, until the list is at it.
func (r *placeRestore) begin(place float32) {
	r.target, r.active, r.owed = place, true, false
	r.y, r.room, r.still, r.frames, r.spent = 0, 0, 0, 0, 0
	r.loop.Start()
}

// stop leaves the list to the person, who scrolled it: the place is theirs, and not the one that was asked for.
func (r *placeRestore) stop() {
	r.owed = false
	if !r.active {
		return
	}
	r.active = false
	r.loop.Stop()
}

// pressed is a press on the list. It may start the drag of the bar of the list, which is the person's to scroll with, so the place is not
// asked for again; but it may as well press a tab, or a button, and then the list has not moved, so the place is not lost either: it
// is that of the tab that is left until the list has moved (place).
func (r *placeRestore) pressed() {
	if !r.active {
		return
	}
	r.active, r.owed, r.pressedAt = false, true, r.scroll.Y()
	r.loop.Stop()
}

// scrolled is the wheel, a touchpad or a finger scrolling the rows. It leaves the scroll to the list. An event that scrolls the list
// nowhere is not the person taking it in hand: a touchpad sends them as the fingers touch it, as they drift sideways and as they lift
// (mui.ScrollBegan, mui.ScrollEnded and mui.ScrollCanceled move nothing), and none of them is a reason to drop the place that the tab
// is to come back to. They go on to the list as any event does.
func (r *placeRestore) scrolled(e mui.ScrollEvent) bool {
	if e.DY != 0 {
		r.stop()
	}
	return false
}

// keyed is a key that moves the list: the arrows, the pages and the ends scroll it, and Tab brings the control that it focuses into view.
// It leaves the key to the list, and to the control that has the focus.
func (r *placeRestore) keyed(k mui.KeyEvent) bool {
	switch k.Key {
	case mui.KeyUp, mui.KeyDown, mui.KeyPageUp, mui.KeyPageDown, mui.KeyHome, mui.KeyEnd, mui.KeySpace, mui.KeyTab:
		r.stop()
	}
	return false
}

// step asks for the place once more, in a frame, and ends the loop where the list is at it, or will not get there. What it reads of the
// list is as the last frame showed it: of the frame that the swap is drawn in it reads the page as it was before the swap, so that it
// asks for the place in that frame and judges from the next.
func (r *placeRestore) step(f mui.Frame) bool {
	if !r.active {
		return false
	}
	y, room := r.scroll.Y(), r.content()
	if r.frames > 0 {
		switch {
		case placeNear(y, r.target):
			r.active = false
			return false
		case y == r.y && room == r.room:
			r.still++
		default:
			r.still = 0
		}
		if r.still >= placeStalls || r.spent > placeSpan {
			r.active = false
			return false
		}
	}
	r.y, r.room = y, room
	r.frames++
	r.spent += f.Delta
	r.scroll.ScrollTo(0, r.target)
	return true
}
