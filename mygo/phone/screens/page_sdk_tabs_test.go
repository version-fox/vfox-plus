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

package screens

// The page of an SDK has two tabs, the versions that are installed and the options of the plugin, which swap as the person presses them. The
// rows of the tab that goes collapse out, drawn as they were and clipped to the room that is left of them, as the tab that comes rises into
// it from the end of the room, so that the one is not cut off before the other is there (kit.CollapseRoom: docs/en/dev/design-system.md#the-
// primitives-of-motion). The tests step the frames of the tester by the sixtieth of a second, and read where the title of the tab that comes is,
// where the tabs are, and what the room shows of the tab that goes.

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The lines that tell the tabs of the page of go apart: the title of the first rows of each, which only that tab draws.
const (
	sdkTabsVersionsMark = "1.21.0"
	sdkTabsOptionsMark  = "Plugin variables"
	// sdkTabsWindowHeight is the height in dp of the window of these tests, which is where the room of the tabs ends.
	sdkTabsWindowHeight = 780
)

// sdkTabsOpen is the page of the SDK go, whose plugin has options, on its tab of the versions at rest, in a window of 360 by 780 dp that moves
// what the theme moves or, where reduced says so, that asks for less motion.
func sdkTabsOpen(t *testing.T, reduced bool) (*Root, *ui.Tester) {
	t.Helper()
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := newTesterWith(t, root, 360, sdkTabsWindowHeight, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{TextScale: 1, ReduceMotion: reduced}})
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, i18n.Text("sdkTabVersions", "count", 2))
	sdkWaitText(t, tt, i18n.Text("sdkTabOptions"))
	sdkSettle(tt)
	return root, tt
}

// sdkTabsTop is where the line text is, in dp from the top of the window, or -1 where the window does not draw it.
func sdkTabsTop(tt *ui.Tester, text string) float32 {
	if box, ok := tt.Find(text); ok {
		return box.Y
	}
	return -1
}

// sdkTabsInk counts the pixels of the band of the window between top and bottom, in dp, that are not of the colour that the page has at its edge,
// as the rows of a list and their cards are not.
func sdkTabsInk(tt *ui.Tester, top, bottom int) int {
	img := tt.Image()
	ground := img.RGBAAt(2, top)
	ink := 0
	for y := top; y < bottom; y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y) != ground {
				ink++
			}
		}
	}
	return ink
}

// sdkTabFrame is what a frame of the swap shows: where the title of the tab that comes is, where the tabs are, and how much the band of the room
// just under the tabs, which the first rows of the tab that goes fill, has drawn in it.
type sdkTabFrame struct {
	top, tabs float32
	ink       int
}

// sdkTabsSwap presses the tab named tab and follows the page for 48 frames of 16 ms, as the title mark of the tab that comes is drawn in each.
// The band is of the first rows of a tab: 16 to 100 dp under the tabs.
func sdkTabsSwap(t *testing.T, tt *ui.Tester, tab, mark string) (path []sdkTabFrame, tabsBottom int) {
	t.Helper()
	box, ok := tt.Find(i18n.Text("sdkTabOptions"))
	if !ok {
		t.Fatalf("the page draws no tabs; it shows %q", tt.Texts())
	}
	tabsBottom = int(box.Y + box.H)
	if err := tt.Click(tab); err != nil {
		t.Fatalf("Click(%s): %v", tab, err)
	}
	for range 48 {
		top := sdkTabsTop(tt, mark)
		tabs := sdkTabsTop(tt, i18n.Text("sdkTabOptions"))
		path = append(path, sdkTabFrame{top: top, tabs: tabs, ink: sdkTabsInk(tt, tabsBottom+16, tabsBottom+100)})
		tt.Advance(16 * time.Millisecond)
	}
	return path, tabsBottom
}

// sdkTabsHolds fails where the nodes of the window have a control named control or a text text, as the tab that has gone must not.
func sdkTabsHolds(t *testing.T, root *Root, tt *ui.Tester, what, control, text string) {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleButton && n.Name == control {
			t.Errorf("%s: the window still has the control %q of the tab that went", what, control)
		}
		if n.Role == kit.RoleText && n.Text == text {
			t.Errorf("%s: the window still has the text %q of the tab that went", what, text)
		}
	}
}

// The tab that goes collapses out, still drawn, as the tab that comes rises into the room from its end: the title of the tab that comes starts at
// the end of the room, comes up in at least four frames that go back on none, and takes none of the jumps that a swap at once takes; the tabs do not
// move; the first rows of the tab that goes are drawn in the room until it has collapsed to their size; and the window rests once it is over.
func TestTheTabThatGoesCollapsesOutAsTheTabThatComesRisesIn(t *testing.T) {
	root, tt := sdkTabsOpen(t, false)
	versions, options := i18n.Text("sdkTabVersions", "count", 2), i18n.Text("sdkTabOptions")
	rests := map[string]float32{sdkTabsVersionsMark: sdkTabsTop(tt, sdkTabsVersionsMark)}
	for _, swap := range []struct {
		name, tab, mark string
	}{
		{"to the options", options, sdkTabsOptionsMark},
		{"back to the versions", versions, sdkTabsVersionsMark},
	} {
		t.Run(swap.name, func(t *testing.T) {
			layers := tt.Stats().Layers
			path, tabsBottom := sdkTabsSwap(t, tt, swap.tab, swap.mark)
			if swap.mark == sdkTabsOptionsMark {
				// The title of the options is where it ends in the last frame, which is the one that rests.
				rests[swap.mark] = path[len(path)-1].top
			}
			rest := rests[swap.mark]
			if rest < 0 {
				t.Fatalf("the title %q is not drawn once the swap is over", swap.mark)
			}
			start := path[0].top
			distance := float32(sdkTabsWindowHeight) - rest
			if start < rest+0.9*distance {
				t.Errorf("the title of the tab that comes is at %.0f in the first frame, and not at the end of the room, %d, whence it comes to %.0f", start, sdkTabsWindowHeight, rest)
			}
			between, biggest := 0, float32(0)
			for i, frame := range path {
				if frame.top < 0 {
					t.Fatalf("frame %d: the title of the tab that comes is not drawn", i)
				}
				if i > 0 {
					if frame.top > path[i-1].top+0.5 {
						t.Errorf("frame %d: the title went back, from %.0f to %.0f", i, path[i-1].top, frame.top)
					}
					biggest = max(biggest, path[i-1].top-frame.top)
				}
				if frame.top > rest+4 && frame.top < start-4 {
					between++
				}
				if frame.tabs < path[0].tabs-0.5 || frame.tabs > path[0].tabs+0.5 {
					t.Errorf("frame %d: the tabs are at %.1f, from %.1f: they moved", i, frame.tabs, path[0].tabs)
				}
				// The room that is left of the tab that goes is as tall as the title of the tab that comes is low: its first rows are
				// drawn in it while it holds them.
				if room := int(frame.top) - tabsBottom; room >= 110 && frame.ink < 1000 {
					t.Errorf("frame %d: the room of the tab that goes is %d dp and draws %d pixels of its rows in the band at its start", i, room, frame.ink)
				}
			}
			if between < 4 {
				t.Errorf("the title was seen between its places in %d frames, four at the least: %v", between, path)
			}
			if biggest > 0.4*distance {
				t.Errorf("the title came up %.0f dp in one frame, of the %.0f that it comes: the swap jumps", biggest, distance)
			}
			if end := path[len(path)-1].top; end < rest-0.5 || end > rest+0.5 {
				t.Errorf("the title is at %.1f once the swap is over, and not at %.1f", end, rest)
			}
			countedRests(t, tt, "once the tab has swapped", layers)
			if swap.mark == sdkTabsOptionsMark {
				sdkTabsHolds(t, root, tt, "once the options have come", "Use globally", sdkTabsVersionsMark)
			} else {
				sdkTabsHolds(t, root, tt, "once the versions have come", "Name alias…", sdkTabsOptionsMark)
			}
		})
	}
}

// Where the system asks for less motion the tab that comes is in its place in the frame that the tab is pressed in, the tab that goes is gone in
// it, and nothing moves.
func TestTheTabsOfAnSDKPageSwapAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	_, tt := sdkTabsOpen(t, true)
	versions, options := i18n.Text("sdkTabVersions", "count", 2), i18n.Text("sdkTabOptions")
	versionsRest := sdkTabsTop(tt, sdkTabsVersionsMark)
	for _, swap := range []struct {
		tab, mark, gone string
	}{
		{options, sdkTabsOptionsMark, sdkTabsVersionsMark},
		{versions, sdkTabsVersionsMark, sdkTabsOptionsMark},
	} {
		layers := tt.Stats().Layers
		if err := tt.Click(swap.tab); err != nil {
			t.Fatalf("Click(%s): %v", swap.tab, err)
		}
		top, tabs := sdkTabsTop(tt, swap.mark), sdkTabsTop(tt, options)
		if top < 0 || top >= float32(sdkTabsWindowHeight)-100 {
			t.Errorf("the title %q is at %.0f in the frame that the tab is pressed in, and not in its place", swap.mark, top)
		}
		if swap.mark == sdkTabsVersionsMark && top != versionsRest {
			t.Errorf("the versions are at %.1f, and not where they were at first, %.1f", top, versionsRest)
		}
		if gone := sdkTabsTop(tt, swap.gone); gone >= 0 {
			t.Errorf("the title %q of the tab that went is drawn at %.0f in the frame that the tab is pressed in", swap.gone, gone)
		}
		if tt.Animating() {
			t.Errorf("a spring is on its way where the system asks for less motion")
		}
		for i := range 10 {
			tt.Advance(16 * time.Millisecond)
			if now := sdkTabsTop(tt, swap.mark); now != top {
				t.Errorf("frame %d: the title moved, from %.1f to %.1f", i, top, now)
			}
			if now := sdkTabsTop(tt, options); now != tabs {
				t.Errorf("frame %d: the tabs moved, from %.1f to %.1f", i, tabs, now)
			}
		}
		countedRests(t, tt, "where the system asks for less motion", layers)
	}
}

// The page comes with the tab that it shows: the room of the tab does not grow from nothing as the page enters, which is the entrance of the page
// as a whole.
func TestTheTabThatAnSDKPageIsMadeWithIsInPlaceFromTheFirstFrame(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := newTester(t, root, 360, sdkTabsWindowHeight)
	// The rows are made of the inventory, which the computer answers in its own time on a goroutine of its own: the page is pushed once it
	// has answered, so that it is made with its tab, and its rows are not left to come in the few frames of the tester's time that follow.
	sdkWait(t, tt, "the computer has not answered the inventory", func() bool {
		_, loaded := root.Service().Inventory().Value()
		return loaded
	})
	tt.Frame()
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	var first float32 = -1
	for i := range 40 {
		tt.Advance(16 * time.Millisecond)
		top := sdkTabsTop(tt, sdkTabsVersionsMark)
		if top < 0 {
			continue
		}
		if first < 0 {
			first = top
		}
		if top != first {
			t.Errorf("frame %d: the first row of the versions is at %.1f, and was at %.1f in the first frame that drew it", i, top, first)
		}
	}
	if first < 0 {
		t.Fatalf("the page drew no row of the versions; it shows %q", tt.Texts())
	}
}

// A tab with more rows than the room has, as a plugin with many versions installed, collapses from the room and not from the height of its rows:
// the title of the tab that comes starts at the end of the room, and never lower, however many rows the tab that goes has.
func TestTheTabThatGoesCollapsesFromTheRoomWhateverItsRowsAre(t *testing.T) {
	fake := sdkDetailFake(t)
	var versions []string
	for i := range 40 {
		versions = append(versions, fmt.Sprintf("1.%d.0", i))
	}
	fake.Inventory.Installed.Value[0].Versions = versions
	root := sdkRoot(t, fake)
	tt := newTester(t, root, 360, sdkTabsWindowHeight)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, i18n.Text("sdkTabVersions", "count", 40))
	sdkWaitText(t, tt, i18n.Text("sdkTabOptions"))
	sdkSettle(tt)
	path, _ := sdkTabsSwap(t, tt, i18n.Text("sdkTabOptions"), sdkTabsOptionsMark)
	if start := path[0].top; start > float32(sdkTabsWindowHeight)+8 {
		t.Errorf("the title of the options is at %.0f in the first frame, below the end of the room, %d: the tab that goes took the height of its rows", start, sdkTabsWindowHeight)
	}
	for i, frame := range path {
		if i > 0 && frame.top > path[i-1].top+0.5 {
			t.Errorf("frame %d: the title went back, from %.0f to %.0f", i, path[i-1].top, frame.top)
		}
	}
}

// The tab that comes is as tall as the room that the tabs share and starts under the end of it, where the dock of the tasks is: none of it is
// drawn in the margin under the card of the dock, which is blank in each frame of a swap, as it is at rest.
func TestTheTabThatComesIsNotDrawnBelowTheRoomOfTheTabsUnderTheDockOfTheTasks(t *testing.T) {
	fake := sdkDetailFake(t)
	percent := 0.42
	fake.Tasks = []remote.Task{
		{ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1.23.0", Status: remote.TaskRunning, Progress: &percent, CreatedAt: "2026-12-01T10:00:00Z", Log: []string{}},
	}
	root := sdkRoot(t, fake)
	tt := newTester(t, root, 360, sdkTabsWindowHeight)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, i18n.Text("sdkTabVersions", "count", 2))
	sdkWaitText(t, tt, i18n.Text("taskDownloading", "percent", 42))
	sdkSettle(tt)
	// The margin under the card of the dock: the card ends 16 dp above the end of the window, and its corners are inside the strip's sides.
	strip := func() int { return sdkTabsInk(tt, sdkTabsWindowHeight-14, sdkTabsWindowHeight-2) }
	for _, tab := range []struct{ name, mark string }{
		{i18n.Text("sdkTabOptions"), sdkTabsOptionsMark},
		{i18n.Text("sdkTabVersions", "count", 2), sdkTabsVersionsMark},
	} {
		if err := tt.Click(tab.name); err != nil {
			t.Fatalf("Click(%s): %v", tab.name, err)
		}
		for i := range 40 {
			if ink := strip(); ink != 0 {
				t.Errorf("%s, frame %d: %d pixels are drawn in the margin under the dock, which is blank at rest", tab.name, i, ink)
			}
			tt.Advance(16 * time.Millisecond)
		}
	}
}
