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

// The budgets of the page of the projects while its tiles are awake (docs/en/dev/design-system.md#awake-on-touch), each kept by a test:
//
//   - a frame of the page with ten projects, whose tiles breathe, lean and shake, in a window of 1280 by 800 dp on the software
//     renderer, costs 8 ms at the median and 16 ms at the 95th percentile, which is what a frame of a display of 60 Hz has, and at
//     most 2.5 times what a frame of the same page cost before the tiles were alive (projectsCostBefore);
//   - the frames of the tiles allocate no more than a frame of a page that the pointer is over allocated before them, and a window
//     that rests allocates nothing;
//   - once the entrance and the tail of the tiles are over the window draws no frame, whatever time passes, and what the tiles
//     made is freed: the heap is what it was, within a megabyte.
//
// The frame is what the window does to be seen: the frame of the toolkit (the layout, the springs, the recording of what is drawn)
// and the picture that the software renderer makes of it, which paints the whole of the window where the real one paints what changed.

import (
	"math"
	"runtime"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The window that the budgets are kept in, and the budgets.
const (
	// projectsMedianBudget and projectsP95Budget are what a frame of the page may cost, at the median and at the 95th percentile.
	projectsMedianBudget = 8 * time.Millisecond
	projectsP95Budget    = 16 * time.Millisecond
	// projectsMeasured is how many frames a measure draws, and projectsAttempts how many times it tries again where the processor was
	// busy with something else: the tests of a repository run side by side, and a frame that waited for a core is no frame of the page.
	projectsMeasured = 120
	projectsAttempts = 5
	// projectsFactor is how much more than a frame of the page cost before its tiles were alive a frame may cost now.
	projectsFactor = 2.5
)

// projectsAwakeBefore and projectsEntranceBefore are what a frame of the page cost on the software renderer before the tiles were alive,
// at the median, in the window of these tests, in milliseconds: measured with the page as it was committed, by the same measure
// (projectsMeasure), once with the pointer on another row in each frame and once for the frames of the page as it is shown.
const (
	projectsAwakeBefore    = 3.3
	projectsEntranceBefore = 4.4
)

// projectsAwakeAllocations is how many times a frame allocates while a tile is awake and the pointer rests on its row: the toolkit takes
// two to draw the light under the pointer (a gradient), and the page as it was committed allocated 3.2 a frame that the pointer made it
// draw. The tile adds none of its own: it composes its pose from the springs and the clock that it made as it was made.
const projectsAwakeAllocations = 4

// tenProjects are the projects of the budgets: four of them miss tools, so that their tiles shake as the page is shown.
var tenProjects = []livingProject{
	{"alpha", toolsReady}, {"beta", toolsMissingOne}, {"gamma", toolsMissingTwo}, {"delta", toolsReady}, {"epsilon", toolsReady},
	{"zeta", toolsMissingOne}, {"eta", toolsReady}, {"theta", toolsMissingTwo}, {"iota", toolsReady}, {"kappa", toolsReady},
}

// The window of the budgets: as large as the windows that people have.
const (
	projectsWidth  = 1280
	projectsHeight = 800
)

// projectsWindow is the window of the budgets with the page of the ten projects shown, the fold of the ready projects open, and at
// rest: the entrance of the tiles, their shakes and the tails are over.
func projectsWindow(t *testing.T) *testApp {
	t.Helper()
	ta := livingAppOn(t, projectsWidth, projectsHeight, false, tenProjects...)
	ta.showProjects()
	ta.tester.Advance(afterTheTails)
	ta.app.pages.readyOpen.Set(true)
	ta.runMain()
	ta.tester.Advance(afterTheTails)
	return ta
}

// rowsUnderThePointer are the points to move the pointer to, one on each row that the window shows whole: the first project is left
// out, whose name is the title of the pane beside the list as well.
func rowsUnderThePointer(t *testing.T, ta *testApp) []mui.Point {
	t.Helper()
	var points []mui.Point
	for _, project := range tenProjects[1:] {
		box, ok := ta.tester.Find(project.name)
		if !ok || box.Y < 0 || box.Y+box.H > projectsHeight {
			continue
		}
		points = append(points, mui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	}
	if len(points) < 6 {
		t.Fatalf("the window shows %d rows of the projects, and the budgets need six at least: %q", len(points), ta.tester.Texts())
	}
	return points
}

// projectsMeasure draws frames of the window, each as the toolkit draws it and the software renderer puts it on a picture, and gives
// what each took. The pointer is on another of the rows in each frame, which keeps the tile of every row awake at its full energy:
// the frames are those of the busiest page that a person makes, and the move of the pointer is not what is timed.
func projectsMeasure(ta *testApp, rows []mui.Point, frames int) []time.Duration {
	found := make([]time.Duration, 0, frames)
	for i := range frames {
		if rows != nil {
			ta.tester.MoveTo(rows[i%len(rows)])
		}
		start := time.Now()
		ta.tester.Frame()
		ta.tester.Image()
		found = append(found, time.Since(start))
	}
	return found
}

// restFrame is what a frame of the window costs while nothing asks for one and the pointer is on no row, which draws the whole of the
// page once more: the work that the page does for being drawn at all, and the time that the machine takes for it.
func restFrame(ta *testApp, frames int) time.Duration {
	ta.tester.MoveTo(mui.Point{X: 5, Y: 5})
	ta.tester.Advance(20 * time.Second)
	return frametime.Percentile(projectsMeasure(ta, nil, frames), 0.5)
}

// within says whether the frames are within the budgets of the machine that drew them (frametime.Machine.Budget, which stretch where it
// is slower than the one that they were set on), and by how much the median is more than 2.5 times what it was before the tiles were
// alive (projectsCostBefore), which only counts where the window at rest was not slower than it was then as well: a machine that is
// slower is slower at everything, and the share that the tiles take of a frame is what is kept.
func within(t *testing.T, what string, found []time.Duration, rest time.Duration, before float64, m frametime.Machine) bool {
	t.Helper()
	median, p95 := frametime.Percentile(found, 0.5), frametime.Percentile(found, 0.95)
	medianBudget, p95Budget := m.Budget(projectsMedianBudget), m.Budget(projectsP95Budget)
	t.Logf("%s: %.2f ms at the median, %.2f ms at the 95th percentile; the window at rest: %.2f ms (%v, so that the budgets are %v and %v)",
		what, float64(median)/1e6, float64(p95)/1e6, float64(rest)/1e6, m, medianBudget, p95Budget)
	ok := true
	if median > medianBudget {
		t.Logf("%s: a frame costs %v at the median, over the %v of the budget", what, median, medianBudget)
		ok = false
	}
	if p95 > p95Budget {
		t.Logf("%s: a frame costs %v at the 95th percentile, over the %v of the budget", what, p95, p95Budget)
		ok = false
	}
	if allowed := time.Duration(projectsFactor * before * float64(time.Millisecond)); median > allowed && median > 2*rest {
		t.Logf("%s: a frame costs %v at the median, over %v (2.5 times the %.1f ms that it cost before the tiles were alive) and over twice the %v of the window at rest", what, median, allowed, before, rest)
		ok = false
	}
	return ok
}

// Every row has the pointer in turn, one after the other in each frame, which wakes the tile of each at its full energy: the frames of
// the page are those of the breath, the lean and the springs of ten tiles at once, which is more than a person makes.
func TestTheFramesOfTheProjectsAreWithinTheBudgetsWhileTheirTilesAreAwake(t *testing.T) {
	frametime.Skip(t)
	ta := projectsWindow(t)
	rows := rowsUnderThePointer(t, ta)
	var found []time.Duration
	ok := false
	for attempt := 1; attempt <= projectsAttempts && !ok; attempt++ {
		// The machine is measured in each attempt, as the processor may have been busy at one moment and not at the next.
		m := frameMachine(t)
		before := ta.tester.Stats().Frames
		found = projectsMeasure(ta, rows, projectsMeasured)
		if drawn := ta.tester.Stats().Frames - before; drawn < projectsMeasured {
			t.Fatalf("the tiles are not awake: %d frames were drawn in %d", drawn, projectsMeasured)
		}
		ok = within(t, "the tiles awake", found, restFrame(ta, projectsMeasured), projectsAwakeBefore, m)
	}
	if !ok {
		t.Error("the frames of the page with its tiles awake are over the budgets in every attempt")
	}
}

// The page as it is shown is the busiest that it is: the page slides in, its rows rise one after the other, the tiles are at their
// entrance and those of the projects that miss tools shake.
func TestTheFramesOfTheProjectsAreWithinTheBudgetsAsThePageIsShown(t *testing.T) {
	frametime.Skip(t)
	var found []time.Duration
	ok := false
	for attempt := 1; attempt <= projectsAttempts && !ok; attempt++ {
		// The machine is measured in each attempt, as the processor may have been busy at one moment and not at the next.
		m := frameMachine(t)
		ta := livingAppOn(t, projectsWidth, projectsHeight, false, tenProjects...)
		ta.showProjects()
		// The frames are drawn from the click on: the entrance of the page, its rows, the tiles and the shakes, for 1.4 s.
		found = projectsMeasure(ta, nil, 90)
		ok = within(t, "the page as it is shown", found, restFrame(ta, projectsMeasured), projectsEntranceBefore, m)
	}
	if !ok {
		t.Error("the frames of the page as it is shown are over the budgets in every attempt")
	}
}

// heapOf is how much heap is live once it has been collected.
func heapOf() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// mallocsOf is how many times the window allocates in each of frames frames that it draws, with the pointer where it is, and how many
// of the frames were drawn.
func mallocsOf(ta *testApp, frames int) (perFrame float64, drawn int) {
	var before, after runtime.MemStats
	first := ta.tester.Stats().Frames
	runtime.ReadMemStats(&before)
	for range frames {
		ta.tester.Frame()
	}
	runtime.ReadMemStats(&after)
	drawn = ta.tester.Stats().Frames - first
	return float64(after.Mallocs-before.Mallocs) / float64(frames), drawn
}

// A window at rest allocates nothing in a frame, and the frames in which a tile is awake allocate what the toolkit allocates to draw the
// row that the pointer is on: the breath, the lean and the shake run on the springs and the clock that the tile made as it was made.
// The frames of the first moments are not counted: as the energy of the tile rises its breath goes through the sizes that it has, and
// the toolkit rasterizes the letters of the tile once for each of them (a glyph is kept for a size, in 1/256 of a pixel).
func TestAnAwakeTileOfAProjectAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	ta := projectsWindow(t)
	rows := rowsUnderThePointer(t, ta)
	ta.tester.MoveTo(rows[1])
	ta.tester.MoveTo(mui.Point{X: rows[1].X + 1, Y: rows[1].Y})
	ta.tester.Advance(800 * time.Millisecond)
	awake, drawn := mallocsOf(ta, 40)
	if drawn < 40 {
		t.Fatalf("the tile is not awake: %d frames were drawn in 40, a second after the pointer came onto its row", drawn)
	}
	// The pointer leaves, and the tail runs out: the window rests. Something else of the process may allocate meanwhile, so the least of
	// three counts is the window's.
	ta.tester.MoveTo(mui.Point{X: 5, Y: 5})
	ta.tester.Advance(afterTheTails)
	rest := math.MaxFloat64
	for range 3 {
		got, _ := mallocsOf(ta, 40)
		rest = min(rest, got)
	}
	t.Logf("allocations per frame: %.1f with the tile awake, %.1f at rest", awake, rest)
	if rest != 0 {
		t.Errorf("a frame of a window at rest allocates %.1f times", rest)
	}
	if awake > projectsAwakeAllocations {
		t.Errorf("a frame with a tile awake allocates %.1f times, over the %d that the toolkit takes to draw the pointer on a row", awake, projectsAwakeAllocations)
	}
}

// Once the entrance and the tail of the tiles are over the window asks for no frame, whatever time passes, and what the tiles made is
// freed: no picture is kept for them, and the heap is what it was before they woke, within a megabyte.
func TestTheTilesOfTheProjectsLeaveNothingAtRest(t *testing.T) {
	ta := projectsWindow(t)
	rows := rowsUnderThePointer(t, ta)
	rest := heapOf()
	for _, row := range rows {
		ta.tester.MoveTo(row)
		ta.tester.Advance(100 * time.Millisecond)
	}
	awake := heapOf()
	ta.tester.MoveTo(mui.Point{X: 5, Y: 5})
	ta.tester.Advance(afterTheTails)
	if ta.tester.Animating() || ta.tester.FrameRequested() {
		t.Fatalf("the window still asks for frames once the tail is over (animating %v, requested %v)", ta.tester.Animating(), ta.tester.FrameRequested())
	}
	frames := ta.tester.Stats().Frames
	ta.tester.Advance(time.Minute)
	if got := ta.tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn in a minute at rest", got)
	}
	after := heapOf()
	grown := int64(after) - int64(rest) //nolint:gosec // A heap fits.
	t.Logf("live heap: %d KB at rest, %d KB awake, %d KB at rest again", rest/1024, awake/1024, after/1024)
	if grown > 1<<20 {
		t.Errorf("the heap grew by %d KB over what it was at rest before the tiles woke, and the tiles keep no more than a megabyte", grown/1024)
	}
	runtime.KeepAlive(ta)
}

// The entrance of the tiles is 0.6 s and has no tail after it, so that the window draws its last frame before it unmaps the pages of its
// files, two seconds after its first (docs/en/dev/memory.md#the-home-page-at-the-reading-point), and asks for frames until then and no
// longer: frames of 16 ms, as Frame draws them (Advance of 16 ms draws two).
func TestTheTilesOfTheProjectsAskForFramesForTheEntranceAndTheTailOnly(t *testing.T) {
	ta := livingApp(t, false, tenProjects...)
	ta.showProjects()
	var asked time.Duration
	for asked < time.Minute {
		ta.tester.Frame()
		asked += 16 * time.Millisecond
		if !ta.tester.Animating() && !ta.tester.FrameRequested() {
			break
		}
	}
	// The page slides in, its rows come in and the tiles shake as it does, which takes about a second; the tiles are awake for their
	// entrance, which has no tail after it: the window rests once the longest of them is over, and not after the two seconds that it
	// has before the pages of its files are unmapped.
	if asked < kit.AvatarEntrance || asked > 2*time.Second {
		t.Errorf("the window asked for frames for %v, where the entrance is %v and the pages of the files are unmapped after 2 s", asked, kit.AvatarEntrance)
	}
	t.Logf("the window asked for frames for %v after the page was shown (the entrance: %v)", asked, kit.AvatarEntrance)
}
