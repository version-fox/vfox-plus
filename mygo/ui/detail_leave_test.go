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

// Where a plugin has more versions installed than the row of the tab holds (versionsInTheTab), they are rows of the list of the details.
// As the options come in their place, those in view collapse as the part of a short list does: the rows that the list has made are those
// that leave, so that no row is made for it, and no layer is drawn (detail_leave.go).

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// leaveCount is how many versions these tests install: more than the row of the tab holds, and more than the window shows.
const leaveCount = versionsInTheTab + 8

// leaveFirst is the version at the top of the list.
var leaveFirst = fmt.Sprintf("24.%d.0", leaveCount)

// leaveOptions is the application on the details of nodejs with leaveCount versions installed, and where the first row of the options is
// at rest, which the details are taken to and back from once; it is on the versions, at rest.
func leaveOptions(t *testing.T, reduced bool) (ta *testApp, options float32) {
	t.Helper()
	ta = placeOpen(t, 800, reduced, leaveCount)
	pressed(t, ta, kit.RoleButton, "Options")
	ta.tester.Advance(2 * time.Second)
	rest, ok := ta.tester.Find(tabsOptionsMark)
	if !ok {
		t.Fatalf("the options show no %q (%q)", tabsOptionsMark, ta.texts())
	}
	pressed(t, ta, kit.RoleButton, fmt.Sprintf("Versions (%d)", leaveCount))
	ta.tester.Advance(2 * time.Second)
	return ta, rest.Y
}

// leaveShown are the names and places of the rows of the versions that show.
func leaveShown(ta *testApp) (names []string, rects []mui.Rect) {
	_, shown := rowsMade(ta)
	for _, row := range shown {
		names, rects = append(names, row.Name), append(rects, row.Rect)
	}
	return names, rects
}

// leaveRead are the names of the rows of the versions that assistive technology reads.
func leaveRead(ta *testApp) (names []string) {
	for _, n := range ta.tester.AccessAll() {
		if n.Role == mui.RoleListItem && strings.HasPrefix(n.Name, "24.") {
			names = append(names, n.Name)
		}
	}
	return names
}

// The rows of the versions in view collapse as the options come in: the block that they make gets lower from its bottom frame by frame,
// its first row where it was while any of it is left, and the options move up under it to where they rest. No layer is drawn, the tree
// that assistive technology reads holds none of them from the first frame, and the window rests once it is over.
func TestTheRowsOfALongListOfVersionsInViewCollapseAsTheOptionsComeIn(t *testing.T) {
	ta, rest := leaveOptions(t, false)
	_, rects := leaveShown(ta)
	if len(rects) < 4 || len(rects) >= leaveCount {
		t.Fatalf("%d rows of versions show, want several and not all %d", len(rects), leaveCount)
	}
	first, ok := ta.tester.Find(leaveFirst)
	if !ok {
		t.Fatalf("no %q (%q)", leaveFirst, ta.texts())
	}
	block := rects[len(rects)-1].Y + rects[len(rects)-1].H - rects[0].Y
	if read := leaveRead(ta); len(read) < len(rects) {
		t.Fatalf("assistive technology reads %q of the %d rows that show: the test reads the wrong tree", read, len(rects))
	}
	layers := ta.tester.Stats().Layers
	pressed(t, ta, kit.RoleButton, "Options")
	var left []float32
	for frame := range 40 {
		options, ok := ta.tester.Find(tabsOptionsMark)
		if !ok {
			t.Fatalf("frame %d: the first row of the options is not drawn", frame)
		}
		left = append(left, options.Y-rest)
		if names := leaveRead(ta); len(names) != 0 {
			t.Errorf("frame %d: assistive technology reads the rows that leave: %q", frame, names)
		}
		if now, ok := ta.tester.Find(leaveFirst); left[frame] > 100 && (!ok || now.Y != first.Y) {
			t.Errorf("frame %d: the first version is at %v, %v, and was at %v: the block collapses from its bottom", frame, now.Y, ok, first.Y)
		}
		ta.tester.Advance(16 * time.Millisecond)
	}
	if left[0] < 0.7*block || left[0] > block+16 {
		t.Errorf("%.1f dp of the rows are left in the first frame, of the %.1f that they made: they did not collapse from their own room", left[0], block)
	}
	tabsOnlyGoes(t, "the block of the versions", left, true, 0.5)
	if between := tabsBetween(left, 0.05*block, 0.95*block); between < 3 {
		t.Errorf("the block was seen between its sizes in %d frames, three at the least: %.1f", between, left)
	}
	if last := left[len(left)-1]; last > 0.5 || last < -0.5 {
		t.Errorf("the options are %.1f dp from where they rest after the frames of the swap", last)
	}
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the rows left: they collapse by their size, which draws none", made)
	}
	if _, ok := ta.tester.Find(leaveFirst); ok {
		t.Errorf("%q is still drawn once the rows have left", leaveFirst)
	}
	quiet(t, ta, "the options, once the versions have left")
}

// Where the desktop asks for less motion the rows of the versions are gone, and the options in their place, in the frame that the tab is
// pressed in.
func TestTheRowsOfALongListOfVersionsGoAtOnceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta, rest := leaveOptions(t, true)
	pressed(t, ta, kit.RoleButton, "Options")
	options, ok := ta.tester.Find(tabsOptionsMark)
	if !ok || options.Y != rest {
		t.Errorf("the options are at %v (found %v) in the first frame, and rest at %v", options.Y, ok, rest)
	}
	if _, ok := ta.tester.Find(leaveFirst); ok {
		t.Errorf("%q is drawn in the first frame of the options", leaveFirst)
	}
	quiet(t, ta, "the options, where nothing moves")
}

// A person who goes back to the versions, or to the versions to download, while the rows leave finds them whole, read and taking input.
func TestTheRowsOfTheVersionsThatLeaveComeBackWholeWhereAPersonGoesBack(t *testing.T) {
	// The rows have left and come back once, as leaveOptions takes the details to the options and back: they are whole, and read.
	ta, _ := leaveOptions(t, false)
	names, rects := leaveShown(ta)
	read := leaveRead(ta)
	if len(names) < 4 || len(read) < len(names) {
		t.Fatalf("%q show and assistive technology reads %q once the rows have left and come back, want the rows that show read", names, read)
	}
	for _, back := range []struct {
		what string
		to   func()
	}{
		{"the versions", func() { pressed(t, ta, kit.RoleButton, fmt.Sprintf("Versions (%d)", leaveCount)) }},
		{"the versions to download and back", func() {
			pressed(t, ta, kit.RoleButton, "Add version")
			ta.tester.Advance(2 * time.Second)
			pressed(t, ta, kit.RoleButton, "Versions")
		}},
	} {
		pressed(t, ta, kit.RoleButton, "Options")
		ta.tester.Advance(48 * time.Millisecond)
		back.to()
		ta.tester.Advance(2 * time.Second)
		now, at := leaveShown(ta)
		if !slices.Equal(now, names) || !slices.Equal(at, rects) {
			t.Errorf("after %s: the rows are %q at %v, and were %q at %v", back.what, now, at, names, rects)
		}
		if again := leaveRead(ta); !slices.Equal(again, read) {
			t.Errorf("after %s: assistive technology reads %q, and read %q", back.what, again, read)
		}
		pressed(t, ta, kit.RoleButton, "More actions for "+leaveFirst)
		if _, ok := ta.find(kit.RoleMenuItem, "Copy installation path"); !ok {
			t.Errorf("after %s: the menu of %s does not open (%q)", back.what, leaveFirst, ta.texts())
		}
		ta.tester.Key(0, mui.KeyEscape)
		ta.tester.Advance(time.Second)
		quiet(t, ta, "the versions, "+back.what)
	}
}

// leaveTurn presses the button of the name in the frame that the rows are read in, so that nothing moves between what is read and
// the press, and returns the rows that show in it, with where the titles of the versions are.
func leaveTurn(t *testing.T, ta *testApp, name string) (showing []*kit.Node, titles map[string]float32) {
	t.Helper()
	nodes := ta.nodes()
	button, ok := ta.findIn(nodes, kit.RoleButton, name)
	if !ok {
		t.Fatalf("no button %q (%q)", name, ta.texts())
	}
	titles = map[string]float32{}
	for _, n := range nodes {
		if n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, "24.") && n.Visible() {
			title, ok := ta.tester.Find(n.Name)
			if !ok {
				t.Fatalf("the row of %q has no title", n.Name)
			}
			showing, titles[n.Name] = append(showing, n), title.Y
		}
	}
	ta.tester.ClickAt(pressPoint(button))
	return showing, titles
}

// A person who goes back to the versions in the middle of the collapse finds the rows that show where they are: none of them goes and
// comes back, frame after frame they stay at their tops and only show more, the ones that were cut off growing back under them, and
// at the end they are as they were.
func TestGoingBackToTheVersionsWhileTheRowsCollapseKeepsTheRowsThatShowWhereTheyAre(t *testing.T) {
	for _, wait := range []time.Duration{16 * time.Millisecond, 64 * time.Millisecond, 128 * time.Millisecond} {
		t.Run(wait.String(), func(t *testing.T) {
			ta, _ := leaveOptions(t, false)
			names, rects := leaveShown(ta)
			pressed(t, ta, kit.RoleButton, "Options")
			ta.tester.Advance(wait)
			showing, titles := leaveTurn(t, ta, fmt.Sprintf("Versions (%d)", leaveCount))
			if len(showing) == 0 || len(showing) >= len(names) {
				t.Fatalf("%v into the collapse %d rows of %d show: it is not in the middle of it", wait, len(showing), len(names))
			}
			for _, row := range showing {
				if title, ok := ta.tester.Find(row.Name); !ok || title.Y != titles[row.Name] {
					t.Errorf("the first frame after the press: %q is at %v (found %v), and was at %v", row.Name, title.Y, ok, titles[row.Name])
				}
			}
			seen := map[string]float32{}
			for _, row := range showing {
				seen[row.Name] = row.Seen.H
			}
			for frame := range 40 {
				_, now := rowsMade(ta)
				at := map[string]*kit.Node{}
				for _, row := range now {
					at[row.Name] = row
				}
				for _, row := range showing {
					switch again, ok := at[row.Name]; {
					case !ok:
						t.Errorf("frame %d: %q is gone, which showed as the person went back", frame, row.Name)
					case again.Rect.Y != row.Rect.Y:
						t.Errorf("frame %d: %q is at %v, and was at %v as the person went back", frame, row.Name, again.Rect.Y, row.Rect.Y)
					case again.Seen.H < seen[row.Name]-0.5:
						t.Errorf("frame %d: less of %q shows, from %v to %v", frame, row.Name, seen[row.Name], again.Seen.H)
					default:
						seen[row.Name] = again.Seen.H
					}
				}
				if t.Failed() {
					return
				}
			}
			ta.tester.Advance(2 * time.Second)
			if now, place := leaveShown(ta); !slices.Equal(now, names) || !slices.Equal(place, rects) {
				t.Errorf("the rows are %q at %v, and were %q at %v", now, place, names, rects)
			}
			quiet(t, ta, "the versions, once the person is back")
			// The options collapse the rows again from there.
			pressed(t, ta, kit.RoleButton, "Options")
			ta.tester.Advance(2 * time.Second)
			if _, ok := ta.tester.Find(leaveFirst); ok {
				t.Errorf("%q is still drawn on the options", leaveFirst)
			}
			quiet(t, ta, "the options, after the person went back and forth")
		})
	}
}

// Options left scrolled down are back where they were left, whichever way the person comes back to them: the rows of the versions that
// collapse as the options come do so only where the place of the options shows them.
func TestTheOptionsScrolledDownAreBackWhereTheyWereLeftAfterTheRowsOfTheVersionsWentBy(t *testing.T) {
	for _, place := range []float32{100, 300} {
		t.Run(fmt.Sprintf("%.0f", place), func(t *testing.T) {
			ta, _ := leaveOptions(t, false)
			pressed(t, ta, kit.RoleButton, "Options")
			ta.tester.Advance(2 * time.Second)
			scroll := ta.app.pages.detail.scroll
			scroll.ScrollTo(0, place)
			ta.tester.Advance(2 * time.Second)
			left, ok := ta.tester.Find(tabsOptionsMark)
			if !ok {
				t.Fatalf("the options show no %q (%q)", tabsOptionsMark, ta.texts())
			}
			ta.app.showVersions("nodejs", "")
			ta.tester.Advance(3 * time.Second)
			pressed(t, ta, kit.RoleButton, "Versions")
			ta.tester.Advance(3 * time.Second)
			pressed(t, ta, kit.RoleButton, "Options")
			ta.tester.Advance(3 * time.Second)
			now, ok := ta.tester.Find(tabsOptionsMark)
			if !ok || now.Y < left.Y-0.5 || now.Y > left.Y+0.5 || scroll.Y() < place-0.5 || scroll.Y() > place+0.5 {
				t.Errorf("the options are at %.1f (scrolled %.1f), and were left at %.1f (scrolled %.1f)", now.Y, scroll.Y(), left.Y, place)
			}
			quiet(t, ta, "the options, back where they were left")
		})
	}
}
