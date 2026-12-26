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
	"fmt"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// placeFrames is how many frames of 16 ms follow a swap in these tests, well after the room of a tab has grown in.
const placeFrames = 40

// placeHeights are the heights, in dp, of the windows that the tabs are swapped in: the page of a tab is taller than the window in
// the first, and a good part of it shows in the last.
var placeHeights = []int{360, 600, 800}

// placeVersionsOf is what vfox list says of nodejs where count versions of it are installed.
func placeVersionsOf(count int) string {
	var list strings.Builder
	list.WriteString("All installed sdk versions\n└─┬nodejs\n")
	for i := count; i >= 1; i-- {
		mark := "├"
		if i == 1 {
			mark = "└"
		}
		fmt.Fprintf(&list, "  %s──24.%d.0\n", mark, i)
	}
	return list.String()
}

// placeOpen is the application in a window of 800 by height dp with the details of nodejs open on the tab of its versions, at rest. The
// fixture installs two versions of it; where count is more, that many are, so that the tab of the versions is taller than the window.
// Where reduced is true the desktop asks for less motion, and the springs jump.
func placeOpen(t *testing.T, height int, reduced bool, count int) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner()
	if count > 0 {
		runner.On("list", core.ProcessOutput{Stdout: placeVersionsOf(count)})
	}
	ta := newTestApp(t, runner, 800, height, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	return ta
}

// placeAtTheTabs scrolls the list of the details to where the tab of name is at the top of it, and returns the place. A person presses a tab
// from a place where the tab shows whole, so that is the deepest place that a tab is left at, and any place the tabs leave it at is
// above it.
func placeAtTheTabs(t *testing.T, ta *testApp, name string) float32 {
	t.Helper()
	n, ok := ta.findIn(ta.nodes(), kit.RoleButton, name)
	if !ok {
		t.Fatalf("the details have no tab %q; they show %q", name, ta.texts())
	}
	n.El.ScrollIntoView(mui.ScrollIntoViewOptions{Align: s.Start})
	ta.tester.Advance(time.Second)
	return ta.app.pages.detail.scroll.Y()
}

// placeFrame is where the list of the details was in a frame, as the frame presented it: how far it was scrolled and how far it went.
type placeFrame struct{ y, room float32 }

// placeRead is where the list is, as the last frame presented it.
func placeRead(ta *testApp) placeFrame {
	scroll := ta.app.pages.detail.scroll
	return placeFrame{y: scroll.Y(), room: scroll.MaxY()}
}

// placeFollow reads the list in the frame that the press that is made before it drew, and in each of the frames of 16 ms that follow.
func placeFollow(ta *testApp, frames int) []placeFrame {
	path := []placeFrame{placeRead(ta)}
	for range frames {
		ta.tester.Frame()
		path = append(path, placeRead(ta))
	}
	return path
}

// A person who leaves a tab for the other and comes back finds the tab where it was left, at every height of the window and where the tab
// that they left it for is not as tall as the one that they come back to: the list holds the page of that tab, which the room of the tab
// that comes grows into over several frames, and the place is cut to what the list holds in the frame of the swap. It is asked for again
// in each frame that the room grows in, so the list is at the place in the first frame that it can be, and it is exactly there once
// the tab has come. Where the desktop asks for less motion, the tab is in place at once, and so is the list.
func TestTheTabIsWhereItWasLeftOnceItsRoomHasGrownBackIn(t *testing.T) {
	trips := []struct {
		what string
		// count is how many versions are installed; start is the tab that the details are first put on (none: the versions); away and
		// back are the buttons of the tabs that are pressed to leave the tab and to come back to it. cut says that the other tab is not
		// as tall as this one, which cuts the place in the frame that the tab comes back in. deep says that the tab is left from a place
		// where no button of the tabs shows, as the keys of the application do, which swap the tabs where they are (showTab).
		count       int
		start       string
		away, back  string
		cut, deep   bool
		awayTab, to string
	}{
		{what: "the options", start: "Options", away: "Versions (2)", back: "Options", cut: true},
		{what: "the options, from deep", start: "Options", away: "Versions (2)", back: "Options", cut: true, deep: true, awayTab: tabInstalled, to: tabOptions},
		// As many as the tab holds as one row; a list of more comes back to the version that was at its top, not to a number of dp, which a
		// list that estimates the rows that it has not laid out does not keep (TestTheVersionsAreWhereTheyWereLeftWhenTheirPageIsShownAgain).
		{what: "the versions", count: versionsInTheTab, away: "Options", back: fmt.Sprintf("Versions (%d)", versionsInTheTab)},
		{what: "the versions, from deep", count: versionsInTheTab, away: "Options", back: fmt.Sprintf("Versions (%d)", versionsInTheTab), deep: true, awayTab: tabOptions, to: tabInstalled},
	}
	for _, trip := range trips {
		for _, height := range placeHeights {
			for _, reduced := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %d dp, reduced %v", trip.what, height, reduced), func(t *testing.T) {
					ta := placeOpen(t, height, reduced, trip.count)
					d := ta.app.pages.detail
					if trip.start != "" {
						pressed(t, ta, kit.RoleButton, trip.start)
						ta.tester.Advance(2 * time.Second)
					}
					// swap swaps the tabs as a person does, by pressing the button of the tab, or, where the person is deep in the page,
					// as the keys do.
					swap := func(button, tab string) {
						if trip.deep {
							ta.app.showTab(d, tab)
							ta.tester.Frame()
							return
						}
						pressed(t, ta, kit.RoleButton, button)
					}
					var left float32
					if trip.deep {
						d.scroll.ScrollTo(0, 400)
						ta.tester.Advance(time.Second)
						left = placeRead(ta).y
					} else {
						left = placeAtTheTabs(t, ta, trip.away)
					}
					if left < 100 {
						t.Fatalf("the list is scrolled to %.1f dp to leave %s, which is not far enough to be cut", left, trip.what)
					}
					swap(trip.away, trip.awayTab)
					ta.tester.Advance(2 * time.Second)
					layers, timers := ta.tester.Stats().Layers, ta.tester.Timers()
					swap(trip.back, trip.to)
					path := placeFollow(ta, placeFrames)
					cut := false
					for i, frame := range path {
						if frame.y < left-placeTolerance {
							cut = true
						}
						switch {
						case reduced && !placeNear(frame.y, left):
							// Nothing grows: the page is whole in the first frame, and so is the place.
							t.Errorf("frame %d: the list is at %.1f dp, and not at %.1f where the tab was left: the tab is in its place at once", i, frame.y, left)
						case i > 0 && path[i-1].room >= left && !placeNear(frame.y, left):
							// The frame before it could show the place, so the list is there in this one, and stays.
							t.Errorf("frame %d: the list is at %.1f dp, and not at %.1f where the tab was left, though the frame before went as far as %.1f", i, frame.y, left, path[i-1].room)
						}
					}
					if trip.cut && !reduced && !cut {
						t.Errorf("the list was at %.1f dp or deeper in every frame: the place was not cut, and the test shows nothing of the room growing", left)
					}
					ta.tester.Advance(time.Second)
					if got := placeRead(ta).y; !placeNear(got, left) {
						t.Errorf("the list is at %.1f dp once the tab has come back, and not at %.1f where the tab was left", got, left)
					}
					if d.restore.loop.Running() {
						t.Error("the place is still asked for once the tab has come back")
					}
					if made := ta.tester.Stats().Layers - layers; made != 0 {
						t.Errorf("%d layers were made as the tab came back", made)
					}
					quiet(t, ta, "the tab that is back where it was left")
					if got := ta.tester.Timers(); got != timers || got != 0 {
						t.Errorf("the window holds %d timers at rest, and held %d before the tab came back", got, timers)
					}
				})
			}
		}
	}
}

// A place that the tab is not as tall as to show, because versions were uninstalled and options went while the other tab was on, is its end:
// the place is asked for until the room has grown and not after, and the window rests then.
func TestAPlaceThatTheTabIsNotTallEnoughToShowIsItsEndAndAskedForNoMoreOnceItHasGrown(t *testing.T) {
	for _, height := range placeHeights {
		t.Run(fmt.Sprintf("%d dp", height), func(t *testing.T) {
			ta := placeOpen(t, height, false, 0)
			d := ta.app.pages.detail
			d.places[tabOptions] = 100000
			pressed(t, ta, kit.RoleButton, "Options")
			path := placeFollow(ta, placeFrames)
			end := path[len(path)-1]
			if end.room <= 0 || !placeNear(end.y, end.room) {
				t.Errorf("the list is at %.1f dp, and the page goes as far as %.1f: it is not at the end of the tab", end.y, end.room)
			}
			if d.restore.loop.Running() || d.restore.active {
				t.Errorf("the place is still asked for %d frames after the tab came: it is not within the room that the tab has grown to", placeFrames)
			}
			quiet(t, ta, "the tab that is scrolled to its end")
		})
	}
}

// placeShort puts the details on the options at the tabs, goes to the versions and back, and draws frames until the list shows part of the
// place, short of it, with the place still asked for: it returns the application, the place that was left and where the list is.
func placeShort(t *testing.T, height int) (ta *testApp, left float32, short placeFrame) {
	t.Helper()
	ta = placeOpen(t, height, false, 0)
	pressed(t, ta, kit.RoleButton, "Options")
	ta.tester.Advance(2 * time.Second)
	left = placeAtTheTabs(t, ta, "Versions (2)")
	pressed(t, ta, kit.RoleButton, "Versions (2)")
	ta.tester.Advance(2 * time.Second)
	pressed(t, ta, kit.RoleButton, "Options")
	for range placeFrames {
		short = placeRead(ta)
		if short.y > 60 && short.y < left-20 {
			if !ta.app.pages.detail.restore.active {
				t.Fatalf("the place is not asked for, with the list at %.1f dp and the tab left at %.1f", short.y, left)
			}
			return ta, left, short
		}
		ta.tester.Frame()
	}
	t.Fatalf("the list was never short of %.1f dp and past 60 while the room grew", left)
	return ta, left, short
}

// placeOver is a point over the rows of the page in a window of height dp, where the wheel and the presses of a person are.
func placeOver(height int) mui.Point { return mui.Point{X: 600, Y: float32(height) / 2} }

// The wheel, the keys and a press that the person makes while the room grows are theirs: the place that they bring the list to is the place
// of the tab, and the place that was asked for is not asked for again.
func TestThePlaceThatThePersonScrollsToAsTheTabGrowsInIsTheirs(t *testing.T) {
	leave, over := placeShort, placeOver
	for _, height := range placeHeights {
		t.Run(fmt.Sprintf("the wheel, %d dp", height), func(t *testing.T) {
			ta, left, short := leave(t, height)
			ta.tester.Scroll(over(height), 0, -24)
			scrolled := placeRead(ta).y
			if !placeNear(scrolled, short.y-24) {
				t.Fatalf("the wheel moved the list from %.1f dp to %.1f, and not by 24 dp", short.y, scrolled)
			}
			ta.tester.Advance(2 * time.Second)
			if got := placeRead(ta).y; !placeNear(got, scrolled) {
				t.Errorf("the list went from %.1f dp, where the person scrolled it, to %.1f, which is %.1f where the tab was left", scrolled, got, left)
			}
			quiet(t, ta, "the tab that the person scrolled")
		})
	}
	// The arrows scroll the list. Tab brings the control that it focuses into view, which moves the list only where the control is out of
	// it: either way the list is where the key left it, and not where the tab was left.
	for _, key := range []struct {
		name  string
		key   mui.Key
		moves bool
	}{{"up", mui.KeyUp, true}, {"tab", mui.KeyTab, false}} {
		t.Run("the key "+key.name, func(t *testing.T) {
			ta, left, short := leave(t, 600)
			ta.tester.Key(0, key.key)
			moved := placeRead(ta).y
			if key.moves && placeNear(moved, short.y) {
				t.Fatalf("the key left the list at %.1f dp, where it was: it moved nothing", moved)
			}
			if placeNear(moved, left) {
				t.Fatalf("the list is at %.1f dp in the frame of the key, which is where the tab was left: the place was asked for in it", moved)
			}
			ta.tester.Advance(2 * time.Second)
			if got := placeRead(ta).y; !placeNear(got, moved) {
				t.Errorf("the list went from %.1f dp, where the key put it, to %.1f, which is %.1f where the tab was left", moved, got, left)
			}
			quiet(t, ta, "the tab that the key moved")
		})
	}
	t.Run("a press on the page", func(t *testing.T) {
		// A press takes the list for the person, as the bar of the list that is dragged: it starts with one.
		ta, left, short := leave(t, 600)
		ta.tester.Press(over(600), 0)
		ta.tester.Release(over(600))
		ta.tester.Advance(2 * time.Second)
		if got := placeRead(ta).y; got >= left-placeTolerance {
			t.Errorf("the list went from %.1f dp, where it was as the person pressed, to %.1f, which is where the tab was left", short.y, got)
		}
		quiet(t, ta, "the tab that the person pressed on")
	})
}

// A touchpad sends events over the page that scroll nothing, as the fingers touch it, as they drift sideways, as they lift and as the gesture is
// cancelled, and the momentum that follows a flick ends with one: they are not the person taking the list in hand, and the place that the tab
// was left at is still asked for, so that the list is at it once the tab has come back. An event that scrolls the list, the fingers' or the
// momentum's, is the person's, and ends it.
func TestAScrollThatMovesTheListNowhereLeavesThePlaceToTheRestore(t *testing.T) {
	events := []struct {
		name  string
		event mui.ScrollEvent
		// theirs says that the event scrolls the list, which the person has in hand from it.
		theirs bool
	}{
		{"the fingers touch the touchpad", mui.ScrollEvent{Precise: true, Phase: mui.ScrollBegan}, false},
		{"the fingers drift sideways", mui.ScrollEvent{DX: 12, Precise: true, Phase: mui.ScrollMoved}, false},
		{"the fingers lift", mui.ScrollEvent{Precise: true, Phase: mui.ScrollEnded}, false},
		{"the gesture is cancelled", mui.ScrollEvent{Precise: true, Phase: mui.ScrollCanceled}, false},
		{"the momentum ends", mui.ScrollEvent{Precise: true, Momentum: true}, false},
		{"the fingers scroll", mui.ScrollEvent{DY: -24, Precise: true, Phase: mui.ScrollMoved}, true},
		{"the momentum scrolls", mui.ScrollEvent{DY: -6, Precise: true, Momentum: true}, true},
	}
	for _, height := range placeHeights {
		for _, c := range events {
			t.Run(fmt.Sprintf("%s, %d dp", c.name, height), func(t *testing.T) {
				ta, left, short := placeShort(t, height)
				ta.tester.SendScroll(placeOver(height), c.event)
				ta.tester.Advance(2 * time.Second)
				got := placeRead(ta).y
				switch {
				case c.theirs && placeNear(got, left):
					t.Errorf("the list is at %.1f dp, where the tab was left, though the person scrolled it from %.1f: the place was asked for after the scroll", got, short.y)
				case !c.theirs && !placeNear(got, left):
					t.Errorf("the list is at %.1f dp, and not at %.1f where the tab was left: an event that scrolls nothing took the list from the restore, which had it at %.1f", got, left, short.y)
				}
				quiet(t, ta, "the tab that the event came to")
			})
		}
	}
}

// A press that cuts the place short leaves the place to the tab, which the swap that follows takes for the person's as long as the list is where
// the press found it. It is theirs no longer once the list has been anywhere else, whatever took it there: the bar of the list, which is dragged
// and heard by no handler of the list, or a scroll that brings it back to the place of the press. The tab is then left at the place that the list
// is at, which is where the person left it, and not at the place that it was asked to come back to.
func TestAListThatWasTakenAwayFromThePlaceOfAPressAndBroughtBackIsLeftWhereItIs(t *testing.T) {
	for _, height := range placeHeights {
		t.Run(fmt.Sprintf("%d dp", height), func(t *testing.T) {
			ta, left, short := placeShort(t, height)
			d := ta.app.pages.detail
			ta.tester.Press(placeOver(height), 0)
			ta.tester.Release(placeOver(height))
			if d.restore.active || !d.restore.owed {
				t.Fatalf("the press did not cut the place short and leave it owed (active %v, owed %v): the test shows nothing", d.restore.active, d.restore.owed)
			}
			pressedAt := d.restore.pressedAt
			if left-pressedAt < 20 {
				t.Fatalf("the press found the list at %.1f dp (it was at %.1f), which is not short of %.1f where the tab was left: the place that it asks for cannot be told from the list's", pressedAt, short.y, left)
			}
			ta.tester.Advance(2 * time.Second)
			// Away, to a place that is far from the one of the press, and back to it.
			for _, to := range []float32{left, pressedAt} {
				d.scroll.ScrollTo(0, to)
				ta.tester.Advance(time.Second)
				if got := placeRead(ta).y; !placeNear(got, to) {
					t.Fatalf("the list is at %.1f dp, and not at %.1f where it was taken: the test shows nothing", got, to)
				}
			}
			ta.app.showTab(d, tabInstalled)
			ta.tester.Advance(2 * time.Second)
			if got := d.places[tabOptions]; !placeNear(got, pressedAt) {
				t.Errorf("the options were left at %.1f dp, and not at %.1f where the person left them, after the list was taken away from the place of the press and brought back (%.1f is where they were asked to come back to)", got, pressedAt, left)
			}
		})
	}
}

// A tab that is left again while its room grows is left at the place that was asked for, which the list is on its way to, and not at the
// place that the list had got to: the place is not lost to the swaps that follow.
func TestATabThatIsLeftAgainAsItGrowsInIsLeftAtTheTabsPlace(t *testing.T) {
	ta := placeOpen(t, 360, false, 0)
	d := ta.app.pages.detail
	pressed(t, ta, kit.RoleButton, "Options")
	ta.tester.Advance(2 * time.Second)
	left := placeAtTheTabs(t, ta, "Versions (2)")
	pressed(t, ta, kit.RoleButton, "Versions (2)")
	ta.tester.Advance(2 * time.Second)
	// The options come back and are left again at once, in the frames in which the list shows what is cut of the place.
	ta.app.showTab(d, tabOptions)
	ta.tester.Frame()
	if got := placeRead(ta).y; got > left-20 {
		t.Fatalf("the list is at %.1f dp in the first frame of the swap, which is not cut from %.1f", got, left)
	}
	ta.app.showTab(d, tabInstalled)
	ta.tester.Advance(2 * time.Second)
	if got := d.places[tabOptions]; !placeNear(got, left) {
		t.Errorf("the options were left at %.1f dp, and not at %.1f where they were left before", got, left)
	}
	ta.app.showTab(d, tabOptions)
	ta.tester.Advance(2 * time.Second)
	if got := placeRead(ta).y; !placeNear(got, left) {
		t.Errorf("the options are at %.1f dp, and not at %.1f where they were left", got, left)
	}
	quiet(t, ta, "the options that came back")
}

// A tab that is pressed away while its room grows is left at its place all the same. The press is on the list, and takes the list from
// the restore, as the press that drags the bar of the list does; but the list has not moved, so the place that the person left the tab
// at is still theirs, and the tab comes back to it.
func TestATabThatIsPressedAwayAsItGrowsInIsLeftAtTheTabsPlace(t *testing.T) {
	for _, height := range placeHeights {
		t.Run(fmt.Sprintf("%d dp", height), func(t *testing.T) {
			ta := placeOpen(t, height, false, 0)
			d := ta.app.pages.detail
			pressed(t, ta, kit.RoleButton, "Options")
			ta.tester.Advance(2 * time.Second)
			left := placeAtTheTabs(t, ta, "Versions (2)")
			pressed(t, ta, kit.RoleButton, "Versions (2)")
			ta.tester.Advance(2 * time.Second)
			// The options come back, and the list is short of the place as the versions are pressed again.
			pressed(t, ta, kit.RoleButton, "Options")
			if got := placeRead(ta).y; got > left-20 {
				t.Fatalf("the list is at %.1f dp as the versions are pressed, which is not cut from %.1f", got, left)
			}
			pressed(t, ta, kit.RoleButton, "Versions (2)")
			ta.tester.Advance(2 * time.Second)
			if got := d.places[tabOptions]; !placeNear(got, left) {
				t.Errorf("the options were left at %.1f dp, and not at %.1f where they were left before", got, left)
			}
			pressed(t, ta, kit.RoleButton, "Options")
			ta.tester.Advance(2 * time.Second)
			if got := placeRead(ta).y; !placeNear(got, left) {
				t.Errorf("the options are at %.1f dp, and not at %.1f where they were left", got, left)
			}
			quiet(t, ta, "the options that came back")
		})
	}
}

// The versions to download come and go with all their rows in place, so the place of the tab is asked for once, as it was before the room
// of the tabs grew: the tab that comes back from them is where it was left, from the top of the page and from deep in it, where it is left by
// the key that adds a version and found again by the key that goes back.
func TestTheTabThatComesBackFromTheVersionsToDownloadIsWhereItWasLeft(t *testing.T) {
	for _, height := range placeHeights {
		for _, deep := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d dp, deep %v", height, deep), func(t *testing.T) {
				ta := placeOpen(t, height, false, 30)
				d := ta.app.pages.detail
				var left float32
				// Deep in a list of more versions than the tab holds, what is kept is the version at the top and how far into it, and
				// not a number of dp, which a list that estimates the rows that it has not laid out does not keep.
				var top *kit.Node
				if deep {
					d.scroll.ScrollTo(0, 1000)
					ta.tester.Advance(time.Second)
					left, top = placeRead(ta).y, topVersion(t, ta)
				} else {
					left = placeAtTheTabs(t, ta, "Options")
				}
				if deep && left < 900 {
					t.Fatalf("the versions are scrolled to %.1f dp, which is not deep", left)
				}
				ta.app.browse(d)
				ta.tester.Frame()
				if d.restore.loop.Running() {
					t.Error("the place of the versions to download is asked for in each frame: it is asked for once")
				}
				ta.tester.Advance(2 * time.Second)
				if deep {
					ta.app.showTab(d, tabInstalled)
					ta.tester.Frame()
				} else {
					pressed(t, ta, kit.RoleButton, "Versions")
				}
				if d.restore.loop.Running() {
					t.Error("the place of the versions is asked for in each frame as they come back: it is asked for once")
				}
				ta.tester.Advance(2 * time.Second)
				switch {
				case deep:
					if got := topVersion(t, ta); got.Name != top.Name || got.Rect.Y < top.Rect.Y-1 || got.Rect.Y > top.Rect.Y+1 {
						t.Errorf("the top of the window shows %q at %g, and showed %q at %g where the versions were left", got.Name, got.Rect.Y, top.Name, top.Rect.Y)
					}
				default:
					if got := placeRead(ta).y; !placeNear(got, left) {
						t.Errorf("the versions are at %.1f dp, and not at %.1f where they were left", got, left)
					}
				}
				quiet(t, ta, "the versions that came back")
			})
		}
	}
}

// The details of a plugin stay as their page is left, and let go of what the view that showed them brought the place back with, which holds
// on to its list; the view that shows them again has its own.
func TestTheRestoreOfAViewThatIsGoneIsLetGo(t *testing.T) {
	ta := placeOpen(t, 800, false, 200)
	d := ta.app.pages.detail
	first := d.restore
	if first == nil {
		t.Fatal("the view of the details has no restore: the test shows nothing")
	}
	d.scroll.ScrollTo(0, 7000)
	ta.tester.Advance(time.Second)
	ta.button("Settings")
	ta.tester.Advance(2 * time.Second)
	if d.restore != nil {
		t.Error("the restore of the view that is gone is kept")
	}
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	if ta.app.pages.detail != d {
		t.Fatalf("the page shows other details (%q)", ta.texts())
	}
	if d.restore == nil || d.restore == first {
		t.Errorf("the view that shows the details again brings the place back with %p, and the one before with %p", d.restore, first)
	}
	if _, ok := ta.find(kit.RoleListItem, "24.101.0"); !ok {
		t.Errorf("the versions are not where they were left (%q)", ta.texts())
	}
}
