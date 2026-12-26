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

// The details of a plugin have two tabs, its versions and its options, which swap as they are pressed: the room that the tab that goes
// takes collapses, its rows still drawn and clipped to what is left of it, as the room of the tab that comes grows, and the rows after
// them, and the scroll of the page, follow, so that the page does not jump (kit.CollapseRoom, docs/en/dev/design-system.md). The
// list of the details is a virtual list, which drops a row that goes at once, so the tab that is shown is one row, with a part of its own
// for each tab. These tests step the clock of the window 16 ms at a time and read the frames, not the end: where the first row of the
// tab that comes is, which is as far under the tabs as the room of the tab that goes is tall, and how far the list scrolls, which is as
// far as what it holds is taller than its window. The window is short for that: either tab holds more than it shows, as the details of
// a plugin with a few versions would not.

import (
	"math"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The rows that tell the tabs of nodejs apart, which only that tab draws, the height of the window of these tests, in dp, and how many
// frames of 16 ms follow a swap.
const (
	tabsVersionsMark  = "24.11.1"
	tabsVersionsLast  = "22.21.0"
	tabsOptionsMark   = "Plugin 0.5.6"
	tabsWindowHeight  = 360
	tabsFramesOfASwap = 40
)

// tabsStart is the application in a window of 800 by tabsWindowHeight dp, which shows the details beside the list, on the list of the
// plugins, at rest. The springs of the window move; where reduced says so, they jump, as they do where the desktop asks for less motion.
func tabsStart(t *testing.T, reduced bool) *testApp {
	t.Helper()
	ta := newTestApp(t, testsupport.FixtureRunner(), 800, tabsWindowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	return ta
}

// tabsOpen is tabsStart with the details of nodejs open on the tab of its versions, at rest.
func tabsOpen(t *testing.T, reduced bool) *testApp {
	t.Helper()
	ta := tabsStart(t, reduced)
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	return ta
}

// tabsPlace is what a frame shows of the tab: where its first row is, in dp from the top of the window (-1 where the frame draws none),
// and how far the list scrolls, which is how much taller what it holds is than its window, as the last frame presented left it.
type tabsPlace struct{ top, height float32 }

// tabsRead is where the first row, the text probe, is, and how far the list of the details scrolls.
func tabsRead(ta *testApp, probe string) tabsPlace {
	place := tabsPlace{top: -1, height: ta.app.pages.detail.scroll.MaxY()}
	if box, ok := ta.tester.Find(probe); ok {
		place.top = box.Y
	}
	return place
}

// near says whether two places are the same, but for what a float32 makes of the sums of the layout.
func (p tabsPlace) near(q tabsPlace) bool {
	return math.Abs(float64(p.top-q.top)) < 0.5 && math.Abs(float64(p.height-q.height)) < 0.5
}

// tabsSwap presses the tab and follows the page for tabsFramesOfASwap frames of 16 ms, reading in each where the first row of the tab that
// comes is (probe) and how far the list scrolls; it does not let the window settle, so that what moves is seen as it moves.
func tabsSwap(t *testing.T, ta *testApp, tab, probe string) []tabsPlace {
	t.Helper()
	pressed(t, ta, kit.RoleButton, tab)
	path := make([]tabsPlace, 0, tabsFramesOfASwap)
	for range tabsFramesOfASwap {
		path = append(path, tabsRead(ta, probe))
		ta.tester.Advance(16 * time.Millisecond)
	}
	return path
}

// tabsRests is where the two tabs are at rest, read as they are shown in turn, and how much room the two rows of the versions take together;
// the details are left on the tab of the versions.
func tabsRests(t *testing.T, ta *testApp) (versions, options tabsPlace, span float32) {
	t.Helper()
	first, ok := ta.tester.Find(tabsVersionsMark)
	if !ok {
		t.Fatalf("the details show no %q; they show %q", tabsVersionsMark, ta.texts())
	}
	last, ok := ta.tester.Find(tabsVersionsLast)
	if !ok {
		t.Fatalf("the details show no %q; they show %q", tabsVersionsLast, ta.texts())
	}
	// Each row takes the room of its own height and of the hairline under it, which is as far as the text of one is from the text of the next.
	span = 2 * (last.Y - first.Y)
	versions = tabsRead(ta, tabsVersionsMark)
	pressed(t, ta, kit.RoleButton, "Options")
	ta.tester.Advance(2 * time.Second)
	options = tabsRead(ta, tabsOptionsMark)
	pressed(t, ta, kit.RoleButton, "Versions (2)")
	ta.tester.Advance(2 * time.Second)
	if again := tabsRead(ta, tabsVersionsMark); !again.near(versions) {
		t.Fatalf("the versions are at %+v after the options, and were at %+v: the tabs do not go back to where they were", again, versions)
	}
	return versions, options, span
}

// tabsBetween counts the values of path that are strictly between lo and hi.
func tabsBetween(path []float32, lo, hi float32) int {
	n := 0
	for _, value := range path {
		if value > lo && value < hi {
			n++
		}
	}
	return n
}

// tabsOnlyGoes fails where the path goes back, by more than slack, from one frame to the next: a room that collapses (down) only gets
// smaller, and one that grows only gets larger.
func tabsOnlyGoes(t *testing.T, what string, path []float32, down bool, slack float32) {
	t.Helper()
	for i := 1; i < len(path); i++ {
		if (down && path[i] > path[i-1]+slack) || (!down && path[i] < path[i-1]-slack) {
			t.Errorf("%s, frame %d: went back, from %.1f to %.1f", what, i, path[i-1], path[i])
		}
	}
}

// tabsSteady fails where the height of what the list holds changes, from one frame to the next, by more than the share of the whole way that
// it goes: a swap at once changes it by all of it in one frame.
func tabsSteady(t *testing.T, path []tabsPlace, from, to, share float32) {
	t.Helper()
	whole := float32(math.Abs(float64(to - from)))
	for i := 1; i < len(path); i++ {
		if step := float32(math.Abs(float64(path[i].height - path[i-1].height))); step > share*whole {
			t.Errorf("frame %d: the list holds %.1f dp more or less than in the frame before, of the %.1f that the tabs differ by: the page jumps", i, step, whole)
		}
	}
}

// The tab that goes collapses out, its rows still drawn, as the tab that comes grows in: the room that the one takes shrinks over several
// frames as the room of the other grows, the page never jumps by more than half of the way that it goes, the rows come to their places
// and none of it makes a layer; and the window rests once it is over.
func TestTheTabThatGoesCollapsesOutAsTheTabThatComesGrowsIn(t *testing.T) {
	ta := tabsOpen(t, false)
	versions, options, span := tabsRests(t, ta)
	layers := ta.tester.Stats().Layers
	t.Run("to the options", func(t *testing.T) {
		path := tabsSwap(t, ta, "Options", tabsOptionsMark)
		// The options are under the versions: their first row is as far under the tabs as the room of the versions that is left, and what
		// the list holds is that room and the room of the options that have come.
		old, grown := make([]float32, len(path)), make([]float32, len(path))
		newFull := options.height - (versions.height - span)
		for i, frame := range path {
			if frame.top < 0 {
				t.Fatalf("frame %d: the first row of the options is not drawn", i)
			}
			old[i] = frame.top - options.top
			grown[i] = frame.height - (versions.height - span) - old[i]
		}
		if old[0] < 0.7*span || old[0] > span+4 {
			t.Errorf("the room of the versions is %.1f dp in the first frame of the swap, of the %.1f that it was: it did not collapse from its own room", old[0], span)
		}
		if grown[0] > 0.5*newFull {
			t.Errorf("the room of the options is %.1f dp in the first frame, of the %.1f that it comes to: it came at once", grown[0], newFull)
		}
		tabsOnlyGoes(t, "the room of the versions", old, true, 0.5)
		tabsOnlyGoes(t, "the room of the options", grown, false, 3)
		if last := old[len(old)-1]; math.Abs(float64(last)) > 0.5 {
			t.Errorf("the room of the versions is %.1f dp after the frames of the swap, and has not collapsed", last)
		}
		if between := tabsBetween(old, 0.05*span, 0.95*span); between < 3 {
			t.Errorf("the room of the versions was seen between its sizes in %d frames, three at the least: %.1f", between, old)
		}
		if between := tabsBetween(grown, 0.05*newFull, 0.95*newFull); between < 3 {
			t.Errorf("the room of the options was seen between its sizes in %d frames, three at the least: %.1f", between, grown)
		}
		tabsSteady(t, path, versions.height, options.height, 0.5)
		if end := path[len(path)-1]; !end.near(options) {
			t.Errorf("the options are at %+v after the swap, and at %+v where they rest", end, options)
		}
		quiet(t, ta, "the options, once they have come")
	})
	t.Run("back to the versions", func(t *testing.T) {
		path := tabsSwap(t, ta, "Versions (2)", tabsVersionsMark)
		heights := make([]float32, len(path))
		for i, frame := range path {
			heights[i] = frame.height
			// The versions are above the options: they come where they rest, and the options go under them.
			if math.Abs(float64(frame.top-versions.top)) > 0.5 {
				t.Errorf("frame %d: the first row of the versions is at %.1f, and not where they rest, %.1f", i, frame.top, versions.top)
			}
		}
		// What the list holds goes from what the options held to what the versions hold, over several frames.
		if path[0].height < versions.height+0.5*(options.height-versions.height) {
			t.Errorf("the list holds %.1f dp in the first frame of the swap, of the %.1f that the options made it and the %.1f that the versions do: the options did not collapse from their own room", path[0].height, options.height, versions.height)
		}
		tabsOnlyGoes(t, "what the list holds", heights, true, 0.5)
		lo, hi := versions.height+0.05*(options.height-versions.height), versions.height+0.95*(options.height-versions.height)
		if between := tabsBetween(heights, lo, hi); between < 3 {
			t.Errorf("what the list holds was seen between its sizes in %d frames, three at the least: %.1f", between, heights)
		}
		tabsSteady(t, path, options.height, versions.height, 0.5)
		if end := path[len(path)-1]; !end.near(versions) {
			t.Errorf("the versions are at %+v after the swap, and at %+v where they rest", end, versions)
		}
		quiet(t, ta, "the versions, once they have come")
	})
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the tabs swapped: the rooms move by their size, which draws none", made)
	}
}

// Where the desktop asks for less motion the tab that goes is gone, and the tab that comes is in its place, in the frame that the tab is
// pressed in; nothing moves after it and the window asks for no frame.
func TestTheTabsOfAPluginSwapAtOnceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := tabsOpen(t, true)
	versions, options, _ := tabsRests(t, ta)
	for _, swap := range []struct {
		tab, probe string
		rest       tabsPlace
	}{
		{"Options", tabsOptionsMark, options},
		{"Versions (2)", tabsVersionsMark, versions},
	} {
		layers := ta.tester.Stats().Layers
		pressed(t, ta, kit.RoleButton, swap.tab)
		for i := range 10 {
			if got := tabsRead(ta, swap.probe); !got.near(swap.rest) {
				t.Errorf("%s, frame %d: the page is at %+v, and not where it rests, %+v", swap.tab, i, got, swap.rest)
			}
			ta.tester.Advance(16 * time.Millisecond)
		}
		if made := ta.tester.Stats().Layers - layers; made != 0 {
			t.Errorf("%s: %d layers were made", swap.tab, made)
		}
		quiet(t, ta, "the tabs of the plugin, where nothing moves")
	}
}

// Once the tabs have swapped the window holds the rows of the tab that is shown and none of the tab that went: the tree that assistive
// technology reads is the one that a person sees.
func TestOnlyTheRowsOfTheTabThatIsShownAreInTheTreeOnceTheTabsHaveSwapped(t *testing.T) {
	ta := tabsOpen(t, false)
	tabsRests(t, ta)
	holds := func(name string) bool {
		for _, n := range ta.nodes() {
			if n.Text == name || strings.HasPrefix(n.Name, name) {
				return true
			}
		}
		return false
	}
	for _, swap := range []struct {
		tab, shown string
		gone       []string
	}{
		// The versions are rows of a list, named by their number, and the options a plugin variables, named by their key.
		{"Options", tabsOptionsMark, []string{tabsVersionsMark, tabsVersionsLast}},
		{"Versions (2)", tabsVersionsMark, []string{tabsOptionsMark, "Plugin variables", "Documentation"}},
	} {
		pressed(t, ta, kit.RoleButton, swap.tab)
		ta.tester.Advance(2 * time.Second)
		if !holds(swap.shown) {
			t.Errorf("%s: the tree has no %q, which the tab shows", swap.tab, swap.shown)
		}
		for _, gone := range swap.gone {
			if holds(gone) {
				t.Errorf("%s: the tree still holds %q, of the tab that went", swap.tab, gone)
			}
		}
	}
}

// tabsEntrance has the page come in by enter, and follows it for 30 frames of 16 ms: the rows of the versions are where they rest in each
// frame that draws them, so the room of the tab does not grow from nothing as the page arrives, which the page does as a whole.
func tabsEntrance(t *testing.T, ta *testApp, what string, enter func()) {
	t.Helper()
	type rows struct{ first, last mui.Rect }
	read := func() (rows, bool) {
		first, found := ta.tester.Find(tabsVersionsMark)
		last, again := ta.tester.Find(tabsVersionsLast)
		return rows{first, last}, found && again
	}
	enter()
	var drawn []rows
	for range 30 {
		if now, ok := read(); ok {
			drawn = append(drawn, now)
		}
		ta.tester.Advance(16 * time.Millisecond)
	}
	ta.tester.Advance(2 * time.Second)
	rest, ok := read()
	if !ok {
		t.Fatalf("%s: the versions are not drawn once the page rests; the window shows %q", what, ta.texts())
	}
	if len(drawn) == 0 {
		t.Fatalf("%s: the versions were not drawn in any frame of the entrance; the window shows %q", what, ta.texts())
	}
	for i, now := range drawn {
		if now.first.Y != rest.first.Y || now.last.Y != rest.last.Y {
			t.Errorf("%s, frame %d: the versions are at %.1f and %.1f, and rest at %.1f and %.1f: the room of the tab grew", what, i, now.first.Y, now.last.Y, rest.first.Y, rest.last.Y)
		}
	}
	quiet(t, ta, what)
}

// A page that is made with its tab, or that comes back from the versions to download, has the tab in its place from the first frame: the room
// of the tab does not grow from nothing as the page arrives.
func TestTheTabThatAPageOfAPluginIsMadeWithIsInItsPlaceFromTheFirstFrame(t *testing.T) {
	ta := tabsStart(t, false)
	tabsEntrance(t, ta, "opening the plugin", func() { pressed(t, ta, kit.RoleListItem, "nodejs, 24.11.1") })
	pressed(t, ta, kit.RoleButton, "Add version")
	ta.tester.Advance(time.Second)
	tabsEntrance(t, ta, "coming back from the versions to download", func() { pressed(t, ta, kit.RoleButton, "Versions") })
}
