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

// The tile at the head of the details of a project is the tile of a row outside its row (pages.Tile, which projectHeader makes): it
// is awake as the pointer comes onto it, for the grace of the touch and the tail of the desktop, 2 s, and then the window asks for
// nothing; with less motion it is still; and a window that is hidden stops it at once. The mechanics of the tile are held by
// mygo/ui/pages (living_head_test.go there); these hold that the page makes it so, and that the tiles of the rows beside it are not
// touched by it.

import (
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// tilesOf are where the letters of two tiles of the page of the projects are drawn, as they show: that of the project alpha at the head
// of the details, which the page shows beside the list, and that of the row of the project beta in the list. The window draws a frame to
// find them, so that it is not asked while a count of frames is kept.
func (ta *testApp) tilesOf(t *testing.T) (headBox, rowBox mui.Rect) {
	t.Helper()
	const head, row = "alpha", "beta"
	found := map[string]mui.Rect{}
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.El.Valid() && (n.Text == projectMonogram(head) || n.Text == projectMonogram(row)) {
			found[n.Text] = n.El.Bounds()
		}
	}
	headBox, ok := found[projectMonogram(head)]
	rowBox, other := found[projectMonogram(row)]
	if !ok || !other {
		t.Fatalf("the page shows no tile of %q at the head of its details and of %q in its list: %q", head, row, ta.texts())
	}
	return headBox, rowBox
}

// The tile at the head of the details of a project is awake while the pointer is on it, for the grace of the touch and the tail of the
// desktop, 2 s, and no longer: it leans out of the page (it rises and swells) and breathes, rests leaning with the pointer still on it,
// the window asking for nothing and making no layer, and settles back as the pointer leaves. The tile of a row of the list is not
// touched by the pointer on the tile of the head.
func TestTheTileAtTheHeadOfTheDetailsOfAProjectIsAwakeWhileThePointerIsOnItForTheTailOfTheDesktopAndNoLonger(t *testing.T) {
	ta := livingApp(t, false, livingProjects...)
	ta.showProjects()
	ta.tester.Advance(afterTheTails)
	layers := ta.tester.Stats().Layers
	projectsRest(t, ta, "the details are shown and their entrance is over", layers)
	rest, row := ta.tilesOf(t)
	ta.tester.MoveTo(rest.Center())
	const came = 300 * time.Millisecond
	ta.tester.Advance(came)
	if moving, _ := ta.tilesOf(t); moving.H < rest.H*(1+pages.TileLeanScale/2) || moving.Center().Y > rest.Center().Y-0.5*kit.LiftRise {
		t.Errorf("the tile at the head did not lean out as the pointer came onto it: its letters are %.2f dp high at %.2f, from %.2f at %.2f",
			moving.H, moving.Center().Y, rest.H, rest.Center().Y)
	}
	// The window asks for frames for the grace of the touch and the tail after it, and not longer.
	var asked time.Duration
	for f := 1; f <= int(10*time.Second/(16*time.Millisecond)); f++ {
		ta.tester.Frame()
		if !ta.tester.FrameRequested() && !ta.tester.Animating() {
			asked = came + time.Duration(f)*16*time.Millisecond
			break
		}
	}
	if over := kit.AwakeGrace + kit.DesktopTail; asked < over-500*time.Millisecond || asked > over+time.Second {
		t.Errorf("the window asked for frames for %v after the pointer came onto the tile at the head: the grace and the tail are %v", asked, over)
	}
	end, other := ta.tilesOf(t)
	if end.H < rest.H*(1+pages.TileLeanScale-0.01) || end.H > rest.H*(1+pages.TileLeanScale+0.01) || end.Center().Y > rest.Center().Y-0.9*kit.LiftRise {
		t.Errorf("the tile at the head that rests leaning has letters %.2f dp high at %.2f, from %.2f at %.2f", end.H, end.Center().Y, rest.H, rest.Center().Y)
	}
	if other.H != row.H || other.Y != row.Y || other.X != row.X {
		t.Errorf("the pointer on the tile at the head moved the tile of a row of the list: %+v, from %+v", other, row)
	}
	projectsRest(t, ta, "the pointer is on the tile at the head and the tail is over", layers)
	if err := ta.tester.Hover("Add project"); err != nil {
		t.Fatal(err)
	}
	ta.tester.Advance(afterTheTails)
	if back, _ := ta.tilesOf(t); back.H < rest.H-0.05 || back.H > rest.H+0.05 || back.Center().Y < rest.Center().Y-0.05 || back.Center().Y > rest.Center().Y+0.05 {
		t.Errorf("the tile at the head did not settle back as the pointer left: its letters are %+v, from %+v", back, rest)
	}
	projectsRest(t, ta, "the pointer left", layers)
}

// Where the desktop asks for less motion the tile at the head of the details of a project is still: the pointer on it moves nothing and
// the window asks for nothing.
func TestTheTileAtTheHeadOfTheDetailsOfAProjectIsStillWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := livingApp(t, true, livingProjects...)
	ta.showProjects()
	layers := ta.tester.Stats().Layers
	rest, _ := ta.tilesOf(t)
	ta.tester.MoveTo(rest.Center())
	ta.tester.Advance(afterTheTails)
	if box, _ := ta.tilesOf(t); box.H != rest.H || box.Y != rest.Y {
		t.Errorf("the pointer moved the tile at the head where nothing moves: its letters are %+v, from %+v", box, rest)
	}
	projectsRest(t, ta, "the pointer is on the tile at the head", layers)
}

// A window that is hidden stops the tile at the head of the details of a project at once, and asks for no frame once the springs of the
// tile have settled; the tile goes on from where it was when the window is back, and rests after its tail.
func TestTheTileAtTheHeadOfTheDetailsOfAProjectStopsAtOnceWhereTheWindowIsHiddenAndGoesOnWhenItIsBack(t *testing.T) {
	ta := livingApp(t, false, livingProjects...)
	ta.showProjects()
	ta.tester.Advance(afterTheTails)
	rest, _ := ta.tilesOf(t)
	ta.tester.MoveTo(rest.Center())
	for range 10 {
		ta.tester.Frame()
	}
	ta.tester.SetWindowHidden(true)
	for range 2 {
		ta.tester.Frame()
	}
	// What was settling settles, in a second and a half; nothing is drawn after. The wait is in the steps of a display: a hidden window
	// that waits in one step is drawn once or twice as it ends.
	wait := int(3 * time.Second / (16 * time.Millisecond))
	for range wait {
		ta.tester.Advance(16 * time.Millisecond)
	}
	stopped, _ := ta.tilesOf(t)
	frames := ta.tester.Stats().Frames
	for range wait {
		ta.tester.Advance(16 * time.Millisecond)
	}
	if got := ta.tester.Stats().Frames - frames; got != 0 || ta.tester.FrameRequested() || ta.tester.Animating() {
		t.Errorf("%d frames were drawn in the three seconds that the window was hidden (frame requested %v, animating %v)",
			got, ta.tester.FrameRequested(), ta.tester.Animating())
	}
	ta.tester.SetWindowHidden(false)
	moved := false
	for range 20 {
		ta.tester.Frame()
		if box, _ := ta.tilesOf(t); box.H != stopped.H || box.Y != stopped.Y {
			moved = true
		}
	}
	if !moved {
		t.Errorf("the tile at the head did not go on once the window was back: its letters are still %+v", stopped)
	}
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the window is back and the tail is over", ta.tester.Stats().Layers)
}
