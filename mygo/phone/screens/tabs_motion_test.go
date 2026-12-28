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

// The tabs of the bar are destinations along one axis: the page of the tab that the person chooses slides in from the side of the bar
// that the tab is on, 30 dp on the default spatial spring (kit.SharedAxisX, docs/en/dev/design-system.md#motion), and the page of the
// tab that they leave goes at once. Another environment is another set of tabs, which rise into their place instead (kit.FadeThrough).
// The phone draws no transition (Theme.Transitions), so a page that arrives only moves, which draws no layer. The tests step the clock
// 16 ms at a time and read where the page is.

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// tabRise is how far below its place the page of a tab of another environment starts, in dp (kit's riseFrom).
const tabRise = 24

// tabAnchors are texts that the page of each tab shows, which move with the page and not with the bar: where the page is, they are.
var tabAnchors = map[app.Tab]string{
	app.TabOverview:  "Needs attention",
	app.TabProjects:  "Search",
	app.TabToolchain: "Add plugin",
	app.TabSettings:  "This phone",
}

// tabSlide is how far the page of a tab comes in from, in dp (kit's slideFrom).
const tabSlide = 30

// tabLeft is where the text starts from the left edge of the window, in dp, as it shows: moved by the pose that its page arrives with.
func tabLeft(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
	}
	return box.X
}

// tabArrival steps the clock 16 ms at a time while the page moves into its place, and says where the text of the page was in each frame:
// `side` * tabSlide dp off its place in the first frame that shows it, on its way between that and its place in the frames after, and in
// its place once the spring has settled, where the frames ask for nothing more and none is drawn.
func tabArrival(t *testing.T, tt *ui.Tester, text string, side float32) {
	t.Helper()
	start := tabLeft(t, tt, text)
	var path []float32
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		path = append(path, tabLeft(t, tt, text))
	}
	tt.Advance(2 * time.Second)
	rest := tabLeft(t, tt, text)
	if got := start - rest; math.Abs(float64(got-side*tabSlide)) > 0.5 {
		t.Errorf("the page starts %.1f dp from its place, want %.1f", got, side*tabSlide)
	}
	// In every frame it is between where it starts and where it ends, bar the little that a spatial spring goes past its place, and it
	// comes nearer to its place from one frame to the next until it is there.
	between, nearest := 0, float32(math.Inf(1))
	for i, x := range path {
		off := (x - rest) * side
		if off > tabSlide+0.5 || off < -1.5 {
			t.Errorf("frame %d: the page is %.1f dp from its place, outside its way from %.1f", i, off, side*tabSlide)
		}
		if off > 0.5 && off < tabSlide-0.5 {
			between++
		}
		if off > 0.5 && float32(math.Abs(float64(off))) > nearest+0.01 {
			t.Errorf("frame %d: the page went back, to %.1f dp from its place, from %.1f", i, off, nearest)
		}
		if off > 0.5 {
			nearest = float32(math.Abs(float64(off)))
		}
	}
	if between < 4 {
		t.Errorf("the page was seen between its places in %d frames only: %.1f", between, path)
	}
	if math.Abs(float64(path[len(path)-1]-rest)) > 0.01 {
		t.Errorf("the page ends at %.2f after 60 frames, and at %.2f once settled", path[len(path)-1], rest)
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the page is in its place and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the page was in its place", got)
	}
}

// tabGoes clicks the tab in the bar, which the window shows at once.
func tabGoes(t *testing.T, root *Root, tt *ui.Tester, to app.Tab) {
	t.Helper()
	if err := tt.Click(tabTitle(to)); err != nil {
		t.Fatalf("Click(%s): %v", tabTitle(to), err)
	}
	if root.App().Tab() != to {
		t.Fatalf("the tab is %v after a click on %s, want %v", root.App().Tab(), tabTitle(to), to)
	}
}

func TestThePageOfATabSlidesInFromTheSideOfTheBarThatTheTabIsOn(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 360, 800)
	settle(tt)
	// Each step goes to a tab that lies after the one it leaves along the bar, or before it, one tab away or more.
	steps := []struct {
		to   app.Tab
		side float32
	}{
		{app.TabSettings, 1},
		{app.TabOverview, -1},
		{app.TabProjects, 1},
		{app.TabToolchain, 1},
		{app.TabProjects, -1},
		{app.TabSettings, 1},
		{app.TabToolchain, -1},
	}
	for _, step := range steps {
		from := root.App().Tab()
		tabGoes(t, root, tt, step.to)
		anchor := tabAnchors[step.to]
		start := tabLeft(t, tt, anchor)
		tt.Advance(2 * time.Second)
		rest := tabLeft(t, tt, anchor)
		if got := start - rest; math.Abs(float64(got-step.side*tabSlide)) > 0.5 {
			t.Errorf("%v after %v starts %.1f dp from its place, want %.1f", step.to, from, got, step.side*tabSlide)
		}
	}
}

func TestThePageOfATabArrivesOnASpringAndLeavesNothingMoving(t *testing.T) {
	for _, step := range []struct {
		name string
		from app.Tab
		to   app.Tab
		side float32
		// layers says whether the page makes no layer of its own as it arrives: the overview comes in by an entrance of its parts, which
		// is theirs to test, and makes some while it moves.
		layers bool
	}{
		{"the settings after the overview", app.TabOverview, app.TabSettings, 1, true},
		{"the overview after the settings", app.TabSettings, app.TabOverview, -1, false},
	} {
		t.Run(step.name, func(t *testing.T) {
			root := newRoot(t)
			root.App().SetSession(app.Paired)
			root.App().SelectTab(step.from)
			tt := newTester(t, root, 360, 800)
			settle(tt)
			layers := tt.Stats().Layers
			tabGoes(t, root, tt, step.to)
			// The page that the person leaves goes at once: the two are not seen together.
			if gone := tabAnchors[step.from]; hasText(tt, gone) {
				t.Errorf("%q of the page that was left is still shown as the page comes in; the frame shows %q", gone, tt.Texts())
			}
			tabArrival(t, tt, tabAnchors[step.to], step.side)
			if got := tt.Stats().Layers - layers; got != 0 && step.layers {
				t.Errorf("the tab made %d layers, and none may be made: the phone draws no transition", got)
			}
		})
	}
}

func TestThePageOfATabIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	settle(tt)
	for _, to := range []app.Tab{app.TabSettings, app.TabOverview, app.TabToolchain, app.TabProjects} {
		tabGoes(t, root, tt, to)
		anchor := tabAnchors[to]
		start := tabLeft(t, tt, anchor)
		// The pages of the projects and of the toolchain wait for their data with a spinner, which moves; the other two do not.
		if still := to == app.TabSettings || to == app.TabOverview; still && (tt.Animating() || tt.FrameRequested()) {
			t.Errorf("the window asks for frames as %v shows where nothing moves (animating %v, frame requested %v)", to, tt.Animating(), tt.FrameRequested())
		}
		tt.Advance(2 * time.Second)
		if rest := tabLeft(t, tt, anchor); math.Abs(float64(start-rest)) > 0.01 {
			t.Errorf("%v is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", to, start, rest)
		}
	}
}

func TestTheFirstPageOfTheTabsDoesNotMove(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 360, 800)
	anchor := tabAnchors[app.TabOverview]
	start := tabLeft(t, tt, anchor)
	tt.Advance(2 * time.Second)
	if rest := tabLeft(t, tt, anchor); math.Abs(float64(start-rest)) > 0.01 {
		t.Errorf("the overview is at %.1f as the window opens, and at %.1f at rest: the first page came from a side", start, rest)
	}
}

func TestTheSideOfATabIsTheOneThatTheBarMovesTo(t *testing.T) {
	tabs := app.Tabs()
	for i, from := range tabs {
		for j, to := range tabs {
			now := from
			side := tabSide(from, func() app.Tab { return now })
			// The first view is made for the tab that is shown: it comes from no side.
			if got := side(); got != 0 {
				t.Errorf("the first page of %v comes from side %v, want 0", from, got)
			}
			now = to
			want := float32(0)
			switch {
			case j > i:
				want = 1
			case j < i:
				want = -1
			}
			if got := side(); got != want {
				t.Errorf("%v after %v comes from side %v, want %v", to, from, got, want)
			}
			// The side is told once for a tab; the next is told from the one that was shown.
			now = from
			if got := side(); got != -want {
				t.Errorf("%v after %v and then %v comes from side %v, want %v", from, from, to, got, -want)
			}
		}
	}
}

// Another environment is another set of tabs: it is not a step along the bar, and rises into its place as it did.
func TestTheTabsOfAnotherEnvironmentRiseAndDoNotSlide(t *testing.T) {
	fd := newPairDesktop(t).withEnvironments()
	// The distribution is not heard from until the tabs have been looked at: as it is read they say so, and once it is read they are
	// another page (a vfox that is too old has no section of what needs attention, and the status of the others is taller), and the
	// rise is the place of the page as it comes less its place at rest, which has to be that of one page.
	release := fd.holdsInventoryOf(t, envUbuntu)
	tt := overviewPaired(t, fd)
	pairWaitFor(t, tt, "This computer")
	pairWaitFor(t, tt, "go")
	envClick(t, tt, i18n.TextIn(i18n.English, "environmentSwitch"))
	pairWaitFor(t, tt, "Ubuntu")
	if err := tt.Click("Ubuntu"); err != nil {
		t.Fatalf("Click(Ubuntu): %v", err)
	}
	// The tabs of the environment that was chosen show as the click ends: the group of the overview is in the frame that shows it.
	anchor := tabAnchors[app.TabOverview]
	box, ok := tt.Find(anchor)
	if !ok {
		t.Fatalf("the tabs of the other environment do not show %q; the frame shows %q", anchor, tt.Texts())
	}
	startX, startY := box.X, box.Y
	tt.Advance(3 * time.Second)
	rest, ok := tt.Find(anchor)
	if !ok {
		t.Fatalf("the tabs of the other environment do not show %q at rest; the frame shows %q", anchor, tt.Texts())
	}
	release()
	// The tabs rise by tabRise, and the part of the page that the anchor is rises by its own entrance (kit.StaggerRise) besides.
	if got := startY - rest.Y; got < tabRise-0.5 || got > tabRise+kit.StaggerRise+0.5 {
		t.Errorf("the tabs of the other environment start %.1f dp below their place, want from %d to %d", got, tabRise, tabRise+kit.StaggerRise)
	}
	if got := startX - rest.X; math.Abs(float64(got)) > 0.01 {
		t.Errorf("the tabs of the other environment start %.1f dp to the side of their place: they slide, and they rise", got)
	}
}
