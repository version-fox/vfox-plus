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

// The budgets of the projects tab while its tiles are awake (docs/en/dev/design-system.md#awake-on-touch), each kept by a test:
//
//   - a frame of the tab with ten projects, whose tiles breathe, lean and shake, in a window of the phone's size (360 by 800 dp) on the
//     software renderer, costs 8 ms at the median and 16 ms at the 95th percentile, which is what a frame of a display of 60 Hz has, on the
//     machine that the budgets were set on, and as many times more on a machine that draws a frame of the same tab with its tiles asleep as
//     many times slower (budgetStretch), and as many times more again where the process has fewer than four processors than it has fewer
//     (frametime.ProcessorsStretch: the frames in which the tiles move cost more on fewer, and those of the tab with its tiles asleep do not);
//   - and at the median at most 4.5, 6 and 3 times what a frame of the same tab with its tiles asleep costs, drawn one after the other
//     with it, so that whatever else the machine does falls on both (budgetPair), and as many times more again where the processors are
//     fewer than four;
//   - the frames of the tiles allocate no more than a frame that a finger on a row made the tab draw before them, and a window that
//     rests allocates nothing;
//   - once the entrance and the tail of a finger (3 s) are over the window draws no frame, whatever time passes, and what the tiles
//     made is freed: the heap is what it was, within a megabyte.
//

// The frame is what the window does to be seen: the frame of the toolkit (the layout, the springs, the recording of what is drawn)
// and the picture that the software renderer makes of it, which paints the whole of the window where the real one paints what changed.

import (
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The window that the budgets are kept in, which is as large as the phones that people have, and the budgets.
const (
	budgetWidth  = 360
	budgetHeight = 800
	// budgetMedian and budgetP95 are what a frame of the tab may cost, at the median and at the 95th percentile, on the machine that
	// they were set on.
	budgetMedian = 8 * time.Millisecond
	budgetP95    = 16 * time.Millisecond
	// budgetStill is what a frame of the tab with its tiles asleep costs on that machine, with a finger going over its rows (1.15 to
	// 1.2 ms with nothing else running on it, 1.5 to 2.4 ms where other work kept it busy). A machine that draws that frame slower is
	// slower at the frame of the tab with its tiles awake as well, which is no cost of the tiles: a runner of CI, whose cores are about
	// 1.7 times slower, and a machine that other work keeps busy are held to the budgets stretched by as much (budgetStretch), and the
	// machine of the budgets to the budgets. Up to budgetStretchLimit times: a machine that is slower than that says nothing of the tab.
	budgetStill        = 1200 * time.Microsecond
	budgetStretchLimit = 3
	// budgetFrames is how many frames a measure draws, and budgetAttempts how many times it tries again where the processor was busy
	// with something else: the tests of a repository run side by side, and a frame that waited for a core is no frame of the tab.
	budgetFrames   = 120
	budgetAttempts = 5
	// budgetAwakeRatio, budgetAllAwakeRatio and budgetEntranceRatio are how many times more than a frame of the same tab with its tiles
	// asleep (the motion of the window reduced), drawn one after the other with it, a frame may cost at the median: more than the 2.5
	// times that a part of the interface may cost, for a reason that is written here. A frame of the toolkit costs 0.1 ms with the tiles
	// awake, as it costs 0.01 ms at rest, and the rest of what a frame costs is the software renderer's. It puts a tile that is turned
	// and swelled, and the soft shadow under it, on the picture pixel by pixel (the distance to the rounded square, for each pixel under
	// it), where it puts one that is not on the picture as a span of colour: with the pose of the tiles taken away a frame of the 8 rows
	// costs 1.6 ms, with their shadows taken away 2.2 ms, and with both as it is 2.8 ms, over the 0.9 ms of a window at rest (measured
	// by the split of Frame and Image). The window of the real renderer paints what changed, on the graphics processor, and pays none
	// of it. Even so a frame costs half of the budget. The ratios are those of a machine that is busy as of one that is not, as the
	// frames of the two windows are drawn in turn: 2.6 to 3.3 times with a finger that goes over six rows in a second, 3.6 to 4.4 with
	// it on every row in turn, and 1.3 to 1.9 as the rows come in, under a load of 13 on 16 threads.
	budgetAwakeRatio    = 4.5
	budgetAllAwakeRatio = 6.0
	budgetEntranceRatio = 3.0
)

// projectsAwakeAllocations is how many times a frame allocates while a tile is awake and the finger rests on its row: the toolkit takes
// two to draw the light under the pointer (a gradient), and the tab as it was committed allocated about as many in a frame that a
// finger made it draw. The tile adds none of its own: it composes its pose from the springs and the clock that it made as it was made.
const projectsAwakeAllocations = 4

// tenProjectsFake is a computer with ten projects, four of which miss tools, so that their tiles shake as the tab is shown.
func tenProjectsFake(t *testing.T) *sdkFake {
	t.Helper()
	fake := projectFake(t)
	var projects []remote.Project
	for i, name := range []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa"} {
		project := remote.Project{Path: "/home/me/" + name, Name: name, Source: remote.ProjectAdded, File: true, Tools: []remote.ProjectTool{
			{Sdk: "nodejs", Required: "22", Current: "22.21.0", Plugin: true},
		}}
		if i%3 == 1 {
			project.Missing = 1 + i%2
			project.Tools = append(project.Tools, remote.ProjectTool{Sdk: "golang", Required: "1.28.1", Plugin: true})
		}
		if i%2 == 0 {
			// Half of the projects are in a group, whose tag is the row's (projectGroupTag).
			project.Group = "Frontend"
		}
		projects = append(projects, project)
	}
	fake.Projects = &remote.Projects{Projects: projects, Suggestions: []string{"/workspaces/docs"}}
	return fake
}

// budgetNames are the projects of tenProjectsFake, whose rows a finger goes over.
var budgetNames = []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa"}

// budgetWindow is the window of the budgets with the tab of the ten projects shown and at rest: the entrance of the tiles, their
// shakes and the tail of a finger are over.
func budgetWindow(t *testing.T) *ui.Tester {
	t.Helper()
	return budgetWindowWith(t, ui.Preferences{TextScale: 1})
}

// budgetRoot is the root of the windows of the budgets, on the tab of the ten projects, in a window that knows that the processor
// draws it (kit.Env.Software), as the software renderer that the budgets are held on does. A window of the application has painted
// by the time that its list comes from the computer, and what comes in is made for what paints it (kit.MoveBy); a tester paints
// nothing until it is asked for a picture, so the window is told.
func budgetRoot(t *testing.T) *Root {
	t.Helper()
	root := sdkRoot(t, tenProjectsFake(t))
	root.env.Software.Set(true)
	root.App().SelectTab(app.TabProjects)
	return root
}

// budgetWindowWith is budgetWindow for a person whose preferences are those.
func budgetWindowWith(t *testing.T, preferences ui.Preferences) *ui.Tester {
	t.Helper()
	root := budgetRoot(t)
	tt := newTesterWith(t, root, budgetWidth, budgetHeight, ui.TesterOptions{Preferences: preferences})
	untilShown(t, tt, "alpha")
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + 3*time.Second)
	return tt
}

// budgetRows are the points to put the finger on, one on each row that the window shows whole.
func budgetRows(t *testing.T, tt *ui.Tester) []ui.Point {
	t.Helper()
	var points []ui.Point
	for _, name := range budgetNames {
		box, ok := tt.Find(name)
		if !ok || box.Y < 0 || box.Y+box.H > budgetHeight {
			continue
		}
		points = append(points, ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	}
	if len(points) < 5 {
		t.Fatalf("the window shows %d rows of the projects, and the budgets need five at least: %q", len(points), tt.Texts())
	}
	return points
}

// budgetPercentile is the time that share of the frames took less than.
func budgetPercentile(times []time.Duration, share float64) time.Duration {
	if len(times) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(times))
	return sorted[min(int(float64(len(sorted))*share), len(sorted)-1)]
}

// budgetDraw draws a frame of the window, as the toolkit draws it and the software renderer puts it on a picture, and says what it took.
func budgetDraw(tt *ui.Tester) time.Duration {
	start := time.Now()
	tt.Frame()
	tt.Image()
	return time.Since(start)
}

// budgetPair draws frames of two windows of the tab, one frame of each after the other: the window whose tiles are awake, and the window
// whose tiles sleep. A finger goes over the rows of each, perRow frames on each, which wakes the tile of every row in turn (where the
// rows are nil the fingers stay where they are); the move of a finger is not what is timed. It gives what the frames of each cost.
func budgetPair(awake, still *ui.Tester, awakeRows, stillRows []ui.Point, frames, perRow int) (found, base []time.Duration) {
	found, base = make([]time.Duration, 0, frames), make([]time.Duration, 0, frames)
	for i := range frames {
		if awakeRows != nil && i%perRow == 0 {
			row := i / perRow
			awake.MoveTo(awakeRows[row%len(awakeRows)])
			still.MoveTo(stillRows[row%len(stillRows)])
		}
		found = append(found, budgetDraw(awake))
		base = append(base, budgetDraw(still))
	}
	return found, base
}

// budgetStretch is how many times the budgets are stretched for a machine whose frame of the tab with its tiles asleep costs still at the
// median: once on the machine of the budgets or on a faster one, and up to budgetStretchLimit times on a slower.
func budgetStretch(still time.Duration) float64 {
	return min(budgetStretchLimit, max(1, float64(still)/float64(budgetStill)))
}

// budgetWithin says whether the frames are within the budgets of the machine that drew them (budgetStretch, by the frames of the tab with
// its tiles asleep that were drawn in turn with them) and of the processors that the process has (frametime.ProcessorsNow: the frames in
// which the tiles move cost more on fewer, and the frames of the tab with its tiles asleep, which they are drawn beside, do not), and cost
// no more than ratio times those at the median, and as many times more again where the processors are fewer than four.
func budgetWithin(t *testing.T, what string, found, base []time.Duration, ratio float64) bool {
	t.Helper()
	median, p95, still := budgetPercentile(found, 0.5), budgetPercentile(found, 0.95), budgetPercentile(base, 0.5)
	processors := frametime.ProcessorsNow()
	stretch := budgetStretch(still) * processors
	medianBudget, p95Budget := time.Duration(stretch*float64(budgetMedian)), time.Duration(stretch*float64(budgetP95))
	t.Logf("%s: %.2f ms at the median, %.2f ms at the 95th percentile; the tab with its tiles asleep, in turn: %.2f ms at the median, which stretches the budgets to %v and %v (%.2f for the speed of the machine x %.2f for its %d processors); %.1f times",
		what, float64(median)/1e6, float64(p95)/1e6, float64(still)/1e6, medianBudget, p95Budget, stretch/processors, processors, runtime.GOMAXPROCS(0), float64(median)/float64(still))
	ok := true
	if median > medianBudget {
		t.Logf("%s: a frame costs %v at the median, over the %v of the budget", what, median, medianBudget)
		ok = false
	}
	if p95 > p95Budget {
		t.Logf("%s: a frame costs %v at the 95th percentile, over the %v of the budget", what, p95, p95Budget)
		ok = false
	}
	if allowed := time.Duration(ratio * processors * float64(still)); median > allowed {
		t.Logf("%s: a frame costs %v at the median, over %v (%.1f times the %v that the tab costs with its tiles asleep)", what, median, allowed, ratio*processors, still)
		ok = false
	}
	return ok
}

// The budgets of the tab grow with the processors that the process has as those of the other pages do, the ratio to the frames of the tab
// with its tiles asleep as well: the frames in which the tiles move are drawn by as many processors as there are, and the frames of the
// tab with its tiles asleep, which they are drawn beside, are not. So frames that are over the budgets and the ratio with four processors
// are within them with one, which draws what four do one after the other, and are over them where they cost more than four times that.
func TestTheBudgetsOfTheProjectsTabGrowWithTheProcessors(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	drawn := func(each time.Duration) []time.Duration {
		times := make([]time.Duration, 100)
		for i := range times {
			times[i] = each
		}
		return times
	}
	// The tab with its tiles asleep costs what it does on the machine of the budgets, so that the speed stretches nothing, and frames
	// that cost all the same have their median and their 95th percentile at that, of which the median's budget, 8 ms, is the nearer.
	still := drawn(budgetStill)
	check := func(name string, ratio float64, cases []struct {
		processors int
		each       time.Duration
		want       bool
	}) {
		for _, c := range cases {
			runtime.GOMAXPROCS(c.processors)
			if got := budgetWithin(t, name, drawn(c.each), still, ratio); got != c.want {
				t.Errorf("%s: with %d processors, frames of %v are within the budgets: %v, want %v", name, c.processors, c.each, got, c.want)
			}
		}
	}
	// The budgets alone, the ratio being too great to bind: 8 ms with four processors or more, 8 and 4/3 with three, 16 with two, 32 with one.
	check("the budgets", 1000, []struct {
		processors int
		each       time.Duration
		want       bool
	}{
		{16, 7 * time.Millisecond, true}, {16, 9 * time.Millisecond, false},
		{4, 7 * time.Millisecond, true}, {4, 9 * time.Millisecond, false},
		{3, 10 * time.Millisecond, true}, {3, 11 * time.Millisecond, false},
		{2, 15 * time.Millisecond, true}, {2, 17 * time.Millisecond, false},
		{1, 31 * time.Millisecond, true}, {1, 33 * time.Millisecond, false},
	})
	// The budget of the 95th percentile alone, the median being within its own: one frame in ten costs as much as the case says and the
	// others the 1.2 ms of the tab with its tiles asleep, so that the 95th percentile is the dear frame and the median is not. Its budget is
	// 16 ms with four processors or more, 21 and 1/3 with three, 32 with two and 64 with one.
	for _, c := range []struct {
		processors int
		spike      time.Duration
		want       bool
	}{
		{16, 15 * time.Millisecond, true}, {16, 17 * time.Millisecond, false},
		{4, 15 * time.Millisecond, true}, {4, 17 * time.Millisecond, false},
		{3, 21 * time.Millisecond, true}, {3, 22 * time.Millisecond, false},
		{2, 31 * time.Millisecond, true}, {2, 33 * time.Millisecond, false},
		{1, 63 * time.Millisecond, true}, {1, 65 * time.Millisecond, false},
	} {
		runtime.GOMAXPROCS(c.processors)
		times := drawn(budgetStill)
		for i := len(times) - len(times)/10; i < len(times); i++ {
			times[i] = c.spike
		}
		if got := budgetWithin(t, "the 95th percentile", times, still, 1000); got != c.want {
			t.Errorf("the 95th percentile: with %d processors, one frame in ten of %v is within the budgets: %v, want %v", c.processors, c.spike, got, c.want)
		}
	}
	// The ratio alone, the frames being within the budgets: 3 times the 1.2 ms of the tab with its tiles asleep, which is 3.6 ms with four
	// processors or more, 4.8 with three, 7.2 with two and 14.4 with one.
	check("the ratio", 3, []struct {
		processors int
		each       time.Duration
		want       bool
	}{
		{16, 3 * time.Millisecond, true}, {16, 4 * time.Millisecond, false},
		{4, 3 * time.Millisecond, true}, {4, 4 * time.Millisecond, false},
		{3, 4500 * time.Microsecond, true}, {3, 5200 * time.Microsecond, false},
		{2, 7 * time.Millisecond, true}, {2, 7600 * time.Microsecond, false},
		{1, 14 * time.Millisecond, true}, {1, 15 * time.Millisecond, false},
	})
}

// awakeDrawn puts the finger on the row at the point, and says how many of the next 40 frames the window draws once the finger rests
// there: it draws one while the tile of the row asks for it, to breathe, and none where the tile sleeps. The frames that are drawn as the
// finger moves are no evidence of that, as each move draws one for the light under the finger.
func awakeDrawn(tt *ui.Tester, row ui.Point) int {
	tt.MoveTo(row)
	tt.MoveTo(ui.Point{X: row.X + 1, Y: row.Y})
	tt.Advance(800 * time.Millisecond)
	_, drawn := mallocsOf(tt, 40)
	return drawn
}

// awakeFrames draws the frames of the tab with the finger perRow frames on each row in turn, which wakes the tile of every row, beside
// those of the same tab with its tiles asleep, and says whether they are within the budgets and the ratio.
func awakeFrames(t *testing.T, what string, perRow int, ratio float64) {
	t.Helper()
	awake, still := budgetWindow(t), budgetWindowWith(t, ui.Preferences{TextScale: 1, ReduceMotion: true})
	awakeRows, stillRows := budgetRows(t, awake), budgetRows(t, still)
	// The frames that are timed are drawn as the finger moves, and they would be drawn if the tiles slept: the guard that they are awake
	// is a finger at rest, whose window draws frames only for the tile that it is on.
	if drawn := awakeDrawn(awake, awakeRows[1]); drawn < 40 {
		t.Fatalf("the tiles are not awake: %d frames were drawn in 40, a second after the finger came onto a row", drawn)
	}
	ok := false
	for attempt := 1; attempt <= budgetAttempts && !ok; attempt++ {
		found, base := budgetPair(awake, still, awakeRows, stillRows, budgetFrames, perRow)
		ok = budgetWithin(t, what, found, base, ratio)
	}
	if !ok {
		t.Errorf("the frames of the tab with its tiles awake (%s) are over the budgets in every attempt", what)
	}
}

// The guard of the budgets, that the frames that they time are those of tiles that are awake, is one that tells the two apart: with the
// motion reduced the tiles do not breathe, and a finger at rest on a row makes the window draw nothing, where a window of the other
// preference draws a frame for each that it is asked for.
func TestTheGuardOfTheBudgetsTellsTilesThatAreAwakeFromTilesThatSleep(t *testing.T) {
	still := budgetWindowWith(t, ui.Preferences{TextScale: 1, ReduceMotion: true})
	if drawn := awakeDrawn(still, budgetRows(t, still)[1]); drawn >= 40 {
		t.Errorf("the tiles of a window of reduced motion are awake: %d frames were drawn in 40 with the finger at rest", drawn)
	}
	alive := budgetWindow(t)
	if drawn := awakeDrawn(alive, budgetRows(t, alive)[1]); drawn < 40 {
		t.Errorf("the tiles of a window are asleep: %d frames were drawn in 40 with the finger at rest", drawn)
	}
}

// The finger goes over the rows at six rows in a second, which is quick: every tile is awake, and the one that it is on, and the one that
// it left a moment ago, lean on their shadows. The frames are those of the breath, the lean and the springs of the tiles at once.
func TestTheFramesOfTheProjectsTabAreWithinTheBudgetsWhileTheirTilesAreAwake(t *testing.T) {
	frametime.Skip(t)
	awakeFrames(t, "the tiles awake, a finger that goes over six rows in a second", 10, budgetAwakeRatio)
}

// The finger is on every row in turn, one after the other in each frame, which no finger does: every tile leans on its shadow at once,
// and the frames are the most that the tab can cost.
func TestTheFramesOfTheProjectsTabAreWithinTheBudgetsWhileEveryTileLeans(t *testing.T) {
	frametime.Skip(t)
	awakeFrames(t, "every tile awake and leaning", 1, budgetAllAwakeRatio)
}

// budgetEntrance is the window of the budgets with the tab of the ten projects just shown, whose rows come in, whose tiles are at their
// entrance and whose tiles of the projects that miss tools shake; or, where still is true, the window of the same tab in which nothing
// moves.
func budgetEntrance(t *testing.T, still bool) *ui.Tester {
	t.Helper()
	root := budgetRoot(t)
	tt := newTesterWith(t, root, budgetWidth, budgetHeight, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 1, ReduceMotion: still}})
	untilShown(t, tt, "alpha")
	return tt
}

// The tab as its rows come in is the busiest that it is: they rise one after the other, the tiles are at their entrance and those of
// the projects that miss tools shake. The frames are drawn from the one that shows the rows on, for 1.4 s, beside those of the same tab in
// which nothing moves.
func TestTheFramesOfTheProjectsTabAreWithinTheBudgetsAsItsRowsComeIn(t *testing.T) {
	frametime.Skip(t)
	ok := false
	for attempt := 1; attempt <= budgetAttempts && !ok; attempt++ {
		found, base := budgetPair(budgetEntrance(t, false), budgetEntrance(t, true), nil, nil, 90, 1)
		ok = budgetWithin(t, "the rows as they come in", found, base, budgetEntranceRatio)
	}
	if !ok {
		t.Error("the frames of the tab as its rows come in are over the budgets in every attempt")
	}
}

// mallocsOf is how many times the window allocates in each of frames frames that it draws, with the finger where it is, and how many
// of the frames were drawn.
func mallocsOf(tt *ui.Tester, frames int) (perFrame float64, drawn int) {
	var before, after runtime.MemStats
	first := tt.Stats().Frames
	runtime.ReadMemStats(&before)
	for range frames {
		tt.Frame()
	}
	runtime.ReadMemStats(&after)
	drawn = tt.Stats().Frames - first
	return float64(after.Mallocs-before.Mallocs) / float64(frames), drawn
}

// A window at rest allocates nothing in a frame, and the frames in which a tile is awake allocate what the toolkit allocates to draw the
// row that the finger is on: the breath, the lean and the shake run on the springs and the clock that the tile made as it was made.
// The frames of the first moments are not counted: as the energy of the tile rises its breath goes through the sizes that it has, and
// the toolkit rasterizes the letters of the tile once for each of them (a glyph is kept for a size, in 1/256 of a pixel).
func TestAnAwakeTileOnTheProjectsTabAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	tt := budgetWindow(t)
	rows := budgetRows(t, tt)
	tt.MoveTo(rows[1])
	tt.MoveTo(ui.Point{X: rows[1].X + 1, Y: rows[1].Y})
	tt.Advance(800 * time.Millisecond)
	awake, drawn := mallocsOf(tt, 40)
	if drawn < 40 {
		t.Fatalf("the tile is not awake: %d frames were drawn in 40, a second after the finger came onto its row", drawn)
	}
	// The finger leaves, and the tail runs out: the window rests. Something else of the process may allocate meanwhile, so the least of
	// three counts is the window's.
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + 3*time.Second)
	rest := math.MaxFloat64
	for range 3 {
		got, _ := mallocsOf(tt, 40)
		rest = min(rest, got)
	}
	t.Logf("allocations per frame: %.1f with the tile awake, %.1f at rest", awake, rest)
	if rest != 0 {
		t.Errorf("a frame of a window at rest allocates %.1f times", rest)
	}
	if awake > projectsAwakeAllocations {
		t.Errorf("a frame with a tile awake allocates %.1f times, over the %d that the toolkit takes to draw the finger on a row", awake, projectsAwakeAllocations)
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

// Once the entrance and the tail of the tiles are over the window asks for no frame, whatever time passes, and what the tiles made is
// freed: no picture is kept for them, and the heap is what it was before they woke, within a megabyte.
func TestTheTilesOnTheProjectsTabLeaveNothingAtRest(t *testing.T) {
	tt := budgetWindow(t)
	rows := budgetRows(t, tt)
	rest := heapOf()
	for _, row := range rows {
		tt.MoveTo(row)
		tt.Advance(100 * time.Millisecond)
	}
	awake := heapOf()
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + 3*time.Second)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("the window still asks for frames once the tail is over (animating %v, requested %v)", tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(time.Minute)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn in a minute at rest", got)
	}
	after := heapOf()
	t.Logf("live heap: %d KB at rest, %d KB awake, %d KB at rest again", rest/1024, awake/1024, after/1024)
	if after > rest && after-rest > 1<<20 {
		t.Errorf("the heap grew by %d KB over what it was at rest before the tiles woke, and the tiles keep no more than a megabyte", (after-rest)/1024)
	}
	runtime.KeepAlive(tt)
}

// The entrance of the tiles is 0.6 s and has no tail after it (the tail, 3 s for a finger, is for a touch), and the window asks for frames
// until then and no longer: frames of 16 ms, as Frame draws them (Advance of 16 ms draws two).
func TestTheTilesOnTheProjectsTabAskForFramesForTheEntranceAndTheTailOnly(t *testing.T) {
	root := sdkRoot(t, tenProjectsFake(t))
	root.App().SelectTab(app.TabProjects)
	tt := newTesterWith(t, root, budgetWidth, budgetHeight, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 1}})
	untilShown(t, tt, "alpha")
	var asked time.Duration
	for asked < time.Minute {
		tt.Frame()
		asked += 16 * time.Millisecond
		if !tt.Animating() && !tt.FrameRequested() {
			break
		}
	}
	// The rows come in and the tiles shake as they do, which takes about a second; the tiles are awake for their entrance, which has no
	// tail after it: the window rests once the longest of them is over.
	if asked < kit.AvatarEntrance || asked > 2*time.Second {
		t.Errorf("the window asked for frames for %v, where the entrance is %v and has no tail", asked, kit.AvatarEntrance)
	}
	t.Logf("the window asked for frames for %v after the rows were shown (the entrance: %v)", asked, kit.AvatarEntrance)
}
