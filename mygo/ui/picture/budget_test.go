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

package picture_test

// The budgets of the pictures (docs/en/dev/design-system.md#awake-on-touch), each kept by a test:
//
//   - a frame of a picture, in a window of 1280 by 800 dp on the software renderer, costs 8 ms at the median and 16 ms at the
//     95th percentile, which is what a frame of a display of 60 Hz has (measureDraw);
//   - a picture draws no frame once the tail of its clock is over, and none with less motion (awake_test.go);
//   - the frames of a picture that is awake allocate no more than they did before the clock was added, which allocated none of
//     its own, and a picture at rest allocates nothing at all (allocations).

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The window that the budgets are kept in, which is as large as the windows that people have, and the budgets.
const (
	budgetWidth  = 1280
	budgetHeight = 800
	// medianBudget and p95Budget are what a frame of a picture may cost, at the median and at the 95th percentile.
	medianBudget = 8 * time.Millisecond
	p95Budget    = 16 * time.Millisecond
	// mapBudget is what a frame of the map may cost at the median: the map is the picture that costs most of those that draw at the rate of
	// the display, 6.2 to 6.9 ms in the light theme and 7.8 ms in the dark on the machine of the budgets, which is 97 % of the 8 ms of the
	// others, and a machine that is slower at what the map does than the work of the shapes (cpuWork) says, by as little as a thirtieth,
	// goes over it. The 95th percentile is the others' (16 ms: 8.1 to 11.4 ms there).
	mapBudget = 10 * time.Millisecond
	// crowdedBudget is what a frame of the map of every plugin of vfox may cost on the software renderer, whose water does not flow
	// there but as the map appears and while an installation fills a bed (see Atlas): the time between the frames that it asks for
	// (flowRate), as the budget is of the frames that a picture asks for at its rate.
	crowdedBudget = time.Second / 24
	// measured is how many frames a measure draws, and attempts how many times it tries again where the processor was busy
	// with something else: the tests of a repository run side by side, and a frame that waited for a core is no frame of the
	// picture.
	measured = 120
	attempts = 3
	// emptyReference is what the software renderer takes to paint a window of 1280 by 800 dp that holds nothing, on the machine that the
	// budgets were set on, a processor of 2023 with nothing else running on it (2.7 to 3.3 ms under a load of 2 to 4, which is a quiet
	// hour there). A machine that is slower at the empty window is slower at what a picture asks of the processor as well, and a frame
	// costs it as many times more, which is no cost of the picture: a runner of CI, whose cores are about 1.7 times slower, and a machine
	// that other work keeps busy are held to the budgets stretched by that (stretch), and the machine of the budgets to the budgets.
	emptyReference = 2200 * time.Microsecond
	// cpuReference is what cpuWork takes on that machine: 5.7 to 5.9 ms the least of its tries, whatever else the machine is doing (a
	// load of 12 to 15 on it moved the median, 5.9 to 7.7 ms, and not that). The budgets stretch by how many times a machine takes more.
	cpuReference = 5600 * time.Microsecond
	// stretchLimit is how many times the budgets are stretched at the most: a machine that paints the empty window more than three times
	// slower than the machine of the budgets says nothing of the picture, and a picture that costs three times its budget is over it.
	stretchLimit = 3
)

// cpuWork is what the processor takes for a fixed amount of what drawing a picture asks of it: it turns and scales the curves of a shape
// (kit.BreathPath, which the avatars and the map make their shapes with) 30000 times, the least of five tries, so that what else the machine
// does does not count. The empty window is the painting of the renderer, memory more than anything, and says nothing of how fast the code
// that a picture draws with runs: a runner of CI paints it 1.2 to 1.5 times slower than the machine of the budgets and draws the pictures
// 1.6 to 2 times slower, which is what this is for.
func cpuWork() time.Duration {
	cubics := kit.DecorativeShape("java").Cubics
	var path mui.Path
	box := mui.Rect{W: 100, H: 100}
	least := time.Duration(math.MaxInt64)
	for range 5 {
		start := time.Now()
		for i := range 30000 {
			kit.BreathPath(&path, cubics, box, float64(i)*0.01, 1, float64(i)*0.03)
		}
		least = min(least, time.Since(start))
	}
	return least
}

// machine is how slow the machine that the budgets are held on is: what it takes to paint an empty window (emptyWindow) and to do the
// work of a picture's code (cpuWork).
type machine struct{ empty, cpu time.Duration }

// String says what the machine takes and how much it stretches the budgets: what the budgets that are logged were stretched by.
func (m machine) String() string {
	return fmt.Sprintf("the empty window takes %v and the work of the shapes %v, which stretches the budgets %.2f times",
		m.empty.Round(10*time.Microsecond), m.cpu.Round(10*time.Microsecond), stretch(m))
}

// machineOf measures the machine.
func machineOf(t *testing.T, dark bool) machine {
	t.Helper()
	return machine{empty: emptyWindow(t, dark), cpu: cpuWork()}
}

// stretch is how many times the budgets are stretched for the machine: once on the machine of the budgets or on a faster one, and up to
// stretchLimit times on a slower, by the slower of what it takes to paint the empty window and to do the work of the code.
func stretch(m machine) float64 {
	return min(stretchLimit, max(1, float64(m.empty)/float64(emptyReference), float64(m.cpu)/float64(cpuReference)))
}

// budgetOf is budget for the machine.
func budgetOf(budget time.Duration, m machine) time.Duration {
	return time.Duration(float64(budget) * stretch(m))
}

// held is what the frames of a picture cost in the attempt that was kept, the budgets that they were held to and the machine that
// gave them.
type held struct {
	median, p95, medianBudget, p95Budget time.Duration
	m                                    machine
}

// within says whether the frames are within the budgets.
func (h held) within() bool { return h.median <= h.medianBudget && h.p95 <= h.p95Budget }

// holdToBudgets draws the frames of a picture, at most attempts times, until they are within the budgets that the machine has (stretch):
// frames is given what the software renderer takes to paint an empty window, which it takes from the raster of each frame, and says what
// each cost. The attempts after the first measure the machine again, as the processor may have been busy with something else.
func holdToBudgets(t *testing.T, dark bool, median, p95 time.Duration, m machine, frames func(empty time.Duration) []time.Duration) held {
	t.Helper()
	var got held
	for attempt := range attempts {
		if attempt > 0 {
			m = machineOf(t, dark)
		}
		found := frames(m.empty)
		got = held{percentile(found, 0.5), percentile(found, 0.95), budgetOf(median, m), budgetOf(p95, m), m}
		if got.within() {
			break
		}
	}
	return got
}

// cost is what the frames of a picture took: the time of the draw of the callback of each frame, which is where a picture spends
// its time (the shapes that it records, the masks of the paths that it fills), and the time that the software renderer took to
// put the window on a picture, which is more than the part of it that the picture asks of the real window, which paints what
// changed.
type cost struct{ draw, raster []time.Duration }

// frames is what each frame cost the software renderer: its draw and the part of the raster of the window that is the picture's,
// which is what the raster took more than it takes with nothing in the window.
func (c cost) frames(empty time.Duration) []time.Duration {
	found := make([]time.Duration, 0, len(c.draw))
	for i, drawn := range c.draw {
		found = append(found, drawn+max(c.raster[i]-empty, 0))
	}
	return found
}

// percentile is the time that share of the frames took less than.
func percentile(times []time.Duration, share float64) time.Duration {
	if len(times) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(times))
	return sorted[min(int(float64(len(sorted))*share), len(sorted)-1)]
}

// timedFrames skips the test where a frame cannot be held to a time: with the race detector, which draws many times slower, and with
// the counters of the coverage, which the unit tests of CI count with, and which slow down the code of the pictures, that they count, and
// not the painting of the window around it nor the work that the machine is measured with (cpuWork, in kit), which they do not: the budgets
// stretch with those two, and cannot stretch for the counters. They are the budgets of frames that are not counted:
// shared/scripts/test-mygo.sh runs the tests that measure a frame again without the counters, and
// TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage (shared/tooling) keeps its list whole, and sees that each function that times
// the frames of a picture calls this first.
func timedFrames(t testing.TB) {
	t.Helper()
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	if testing.CoverMode() != "" {
		t.Skip("the counters of the coverage slow down the code of the pictures, which the budgets cannot stretch for: they are held without them")
	}
}

// measure draws frames frames of what build builds, in a window of 1280 by 800 dp of the light theme or of the dark, with the
// pointer over it so that a picture that rests is awake as well, and says what they cost. The software renderer is the processor
// of the Tester (the picture asks it nothing but what a window without a GPU asks).
func measure(t *testing.T, dark bool, build func(k kit.Ctx), frames int) cost {
	t.Helper()
	timedFrames(t)
	drawn := picture.TimedDrawings(t)
	d := draw(t, budgetWidth, budgetHeight, dark, false, build)
	d.tester.MoveTo(mui.Point{X: budgetWidth / 2, Y: 150})
	// The burst of the entrance, which draws what is not cached yet: a window that people look at draws it once.
	d.advance(time.Second)
	var found cost
	for guard := 0; len(found.draw) < frames; guard++ {
		if guard > 8*frames {
			t.Fatalf("the picture drew %d frames in %d, with the pointer over it", len(found.draw), guard)
		}
		before := len(drawn())
		d.tester.Frame()
		times := drawn()
		if len(times) == before {
			// A frame of the window that did not draw the picture, which the rate of the picture lets by.
			continue
		}
		found.draw = append(found.draw, times[len(times)-1])
		start := time.Now()
		d.tester.Image()
		found.raster = append(found.raster, time.Since(start))
	}
	return found
}

// emptyWindow is what the software renderer takes to paint a window of 1280 by 800 dp that holds nothing.
func emptyWindow(t *testing.T, dark bool) time.Duration {
	t.Helper()
	d := draw(t, budgetWidth, budgetHeight, dark, false, func(kit.Ctx) {})
	var times []time.Duration
	for range measured {
		d.tester.Frame()
		start := time.Now()
		d.tester.Image()
		times = append(times, time.Since(start))
	}
	return percentile(times, 0.5)
}

// measureDraw is what a frame of what build builds costs the software renderer, at the median and at the 95th percentile, over
// frames frames of a window of 1280 by 800 dp in the light theme, and the machine that it was measured on.
func measureDraw(t *testing.T, build func(k kit.Ctx), frames int) (median, p95 time.Duration, m machine) {
	t.Helper()
	m = machineOf(t, false)
	found := measure(t, false, build, frames).frames(m.empty)
	return percentile(found, 0.5), percentile(found, 0.95), m
}

// A measure tells a frame that costs more from one that costs less, and a frame of a picture from the window around it: the budgets
// that the scenes that come keep themselves to are only as good as what they are measured with.
func TestMeasureDrawTellsWhatAFrameCosts(t *testing.T) {
	cheap, _, m := measureDraw(t, func(k kit.Ctx) { picture.Activity(k, conveyorSpec(history())) }, 40)
	dear, p95, _ := measureDraw(t, func(k kit.Ctx) {
		picture.Atlas(k, picture.AtlasSpec{ID: "atlas", Map: officialMap(), Bands: [3]string{"Projects", "Versions", "Plugins"},
			Global: "Global", Description: "Map of this computer"})
	}, 40)
	if cheap <= 0 || cheap > budgetOf(medianBudget, m) {
		t.Errorf("a frame of the conveyor costs %v at the median", cheap)
	}
	if dear < 3*cheap {
		t.Errorf("the map of every plugin costs %v at the median, the conveyor %v: the measure does not tell them apart", dear, cheap)
	}
	if p95 < dear {
		t.Errorf("the 95th percentile of the frames, %v, is under their median, %v", p95, dear)
	}
}

// pictureOf is a picture that a budget keeps, which is awake while it is measured (the installation runs).
type pictureOf struct {
	name  string
	build func(k kit.Ctx)
	// budget and spread are what a frame may cost at the median and at the 95th percentile.
	median, p95 time.Duration
}

// pictures are the pictures that the budgets are kept for: each mode of the installations, with an installation that runs or
// with what ended, and the map, with an installation that fills a bed or at rest, and with the crowd of the plugins of vfox.
func pictures(running bool) []pictureOf {
	pipeline := history()
	if !running {
		pipeline = scene.Pipeline{Ended: []scene.Parcel{parcel("succeeded", vfox.StageInstalled, 1), {Task: 1, Sdk: "java", Version: "17.0.16", Status: "succeeded"}}}
	}
	var all []pictureOf
	for _, mode := range picture.Modes {
		spec := modeSpec(mode, pipeline)
		all = append(all, pictureOf{string(mode), func(k kit.Ctx) { picture.Activity(k, spec) }, medianBudget, p95Budget})
	}
	example, crowded := exampleMap(), officialMap()
	if !running {
		example, crowded = resting(), rested(crowded)
	}
	atlas := picture.AtlasSpec{ID: "atlas", Map: example, Bands: [3]string{"Projects", "Versions", "Plugins"},
		Global: "Global", Description: "Map of this computer"}
	crowd := atlas
	crowd.Map = crowded
	return append(all,
		pictureOf{"map", func(k kit.Ctx) { picture.Atlas(k, atlas) }, mapBudget, p95Budget},
		pictureOf{"crowded map", func(k kit.Ctx) { picture.Atlas(k, crowd) }, crowdedBudget, crowdedBudget})
}

// A frame of a picture costs the software renderer what the budgets say, in the light theme and in the dark, at the median and at
// the 95th percentile. What each picture costs is logged, for the notes of the clock that name the numbers before and after.
func TestTheFramesOfThePicturesAreWithinTheBudgets(t *testing.T) {
	for _, dark := range []bool{false, true} {
		m := machineOf(t, dark)
		for _, shown := range pictures(true) {
			name := shown.name + " light"
			if dark {
				name = shown.name + " dark"
			}
			t.Run(name, func(t *testing.T) {
				got := holdToBudgets(t, dark, shown.median, shown.p95, m, func(empty time.Duration) []time.Duration {
					return measure(t, dark, shown.build, measured).frames(empty)
				})
				t.Logf("%s: a frame costs %v at the median and %v at the 95th percentile (%v, so that the budgets are %v and %v)",
					name, got.median, got.p95, got.m, got.medianBudget, got.p95Budget)
				if got.median > got.medianBudget {
					t.Errorf("%s: the median frame costs %v, over the %v of the budget", name, got.median, got.medianBudget)
				}
				if got.p95 > got.p95Budget {
					t.Errorf("%s: the 95th percentile of the frames costs %v, over the %v of the budget", name, got.p95, got.p95Budget)
				}
			})
		}
	}
}

// ceilings are how many objects a frame of each picture may allocate while it is awake: the scenes allocate the spans of their text,
// the paths of their shapes and, for the map, the tables of what it draws, and the clock allocates nothing. They were measured on the
// pictures of the budgets, in a window of 1280 by 800 dp, and are those of the most frames of each with room for what the toolkit adds
// at times (an icon drawn for the first time, twenty-three objects; a collection that emptied the pool of its renderer, seventeen). A
// frame of the conveyor allocates 425 at the most (429 in a state of its own), the orbit 103 (106), the loom 61 (78), the locks 35 (42),
// the rhythm 27 (28), the map 270 and the crowded map 464: the map keeps its hashes, seeds, springs and paths between frames, and its
// clouds are soft discs that the toolkit allocates a gradient for (two objects each), which the calm crowded map on the processor has not.
var ceilings = map[string]uint64{
	"conveyor": 490, "orbit": 140, "loom": 90, "locks": 60, "rhythm": 40, "map": 340, "crowded map": 540,
}

// The frames of a picture that is awake allocate no more than they did before the clock was added: the clock is a few numbers,
// which it allocates nothing to move.
func TestTheFramesOfAnAwakePictureAllocateNoMoreThanTheyDid(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	for _, shown := range pictures(true) {
		t.Run(shown.name, func(t *testing.T) {
			counts := picture.AllocatedDrawings(t)
			d := draw(t, budgetWidth, budgetHeight, false, false, shown.build)
			d.tester.MoveTo(mui.Point{X: budgetWidth / 2, Y: 150})
			d.advance(time.Second)
			from := len(counts())
			for guard := 0; len(counts())-from < 60 && guard < 600; guard++ {
				d.tester.Frame()
			}
			found := counts()[from:]
			if len(found) < 60 {
				t.Fatalf("the picture drew %d frames", len(found))
			}
			most := slices.Max(found)
			t.Logf("%s: at most %d allocations in a frame, the ceiling is %d", shown.name, most, ceilings[shown.name])
			if most > ceilings[shown.name] {
				t.Errorf("%s: a frame allocated %d objects, more than the %d that it did before the clock", shown.name, most, ceilings[shown.name])
			}
		})
	}
}

// A picture at rest allocates nothing: it draws no frame, and no timer or tick of it runs. The allocations that remain are those of
// the window, which takes a frame for each 16 ms that the Tester advances, and nothing of the picture is painted in them.
func TestAPictureAtRestAllocatesNothing(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	for _, shown := range pictures(false) {
		t.Run(shown.name, func(t *testing.T) {
			counts := picture.AllocatedDrawings(t)
			d := draw(t, budgetWidth, budgetHeight, false, false, shown.build)
			// The pointer is not over the picture, and the entrance and its tail are over: all that the clock has to do is not run.
			d.advance(kit.EntranceBurst + 2*kit.DesktopTail)
			if len(counts()) == 0 {
				t.Fatal("the picture never drew")
			}
			drawn := len(counts())
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			d.advance(10 * time.Second)
			runtime.ReadMemStats(&after)
			if frames := len(counts()) - drawn; frames != 0 {
				t.Errorf("%s: the picture drew %d frames in 10 s at rest, which allocated %v objects", shown.name, frames, counts()[drawn:])
			}
			t.Logf("%s: %d allocations of the window in 10 s at rest, none of the picture", shown.name, after.Mallocs-before.Mallocs)
		})
	}
}
