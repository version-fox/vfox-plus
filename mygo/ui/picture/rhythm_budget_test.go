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

// The budgets of the rhythm (docs/en/dev/design-system.md#awake-on-touch) in every state that it shows, with the pointer over it
// and with a press on it, and as a removal ends, which is when it throws the most: the budgets of budget_test.go, which measure it
// while it runs, but not the last chord of a success, the stutter of a failure or the sparks of a press.
//
//   - a frame costs 8 ms at the median and 16 ms at the 95th percentile on the software renderer, in a window of 1280 by 800 dp;
//   - a frame allocates no more than the ceiling of the rhythm (ceilings, budget_test.go), whatever it throws;
//   - the picture asks for no frame at rest, and allocates nothing (awake_test.go and budget_test.go, which hold the rhythm to it
//     as they hold every picture).

import (
	"fmt"
	"slices"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// rhythmPicture is the height of the picture of the rhythm in the wide window of the budgets.
const rhythmPicture = 300

// rhythmScenario is something that the rhythm does that costs: a removal that is in a state, with the pointer over it, that may be
// pressed, or that ends as the measure begins.
type rhythmScenario struct {
	name  string
	start scene.Pipeline
	// end is where the removal goes as the measure begins: the picture does what an end does. None where it stays.
	end   *scene.Pipeline
	press bool
}

// removals is the pipeline of the removals that history() makes, with a removal that ended as status says in the place of the one that
// runs, and the removals that wait and ended before it.
func removals(status string) *scene.Pipeline {
	last := parcel(status, "", 0)
	last.Task = 9
	if status == scene.StatusFailed {
		last.Error = "java@21-tem is not installed"
	}
	return &scene.Pipeline{Queue: history().Queue, Ended: append([]scene.Parcel{last}, history().Ended...)}
}

// rhythmScenarios are the states and the events that the rhythm is measured in.
func rhythmScenarios() []rhythmScenario {
	waiting := scene.Pipeline{Queue: history().Queue}
	return []rhythmScenario{
		{name: "running", start: history()},
		{name: "running pressed", start: history(), press: true},
		{name: "success", start: history(), end: removals(scene.StatusSucceeded)},
		{name: "success pressed", start: history(), end: removals(scene.StatusSucceeded), press: true},
		{name: "failure", start: history(), end: removals(scene.StatusFailed)},
		{name: "failure pressed", start: history(), end: removals(scene.StatusFailed), press: true},
		{name: "cancel", start: history(), end: removals(scene.StatusCancelled)},
		{name: "done at rest", start: *removals(scene.StatusSucceeded)},
		{name: "done at rest pressed", start: *removals(scene.StatusSucceeded), press: true},
		{name: "failed at rest", start: *removals(scene.StatusFailed)},
		{name: "cancelled at rest", start: *removals(scene.StatusCancelled)},
		{name: "waiting", start: waiting},
	}
}

// shapingFrames is how many frames after an end shape its new words.
const shapingFrames = 3

// show is the picture of the rhythm of what the pipeline says, in a window, with the pointer over the middle of its main lane.
func (sc rhythmScenario) show(t *testing.T, dark bool) (*drawing, *mui.Signal[scene.Pipeline]) {
	t.Helper()
	pipeline := mui.NewSignalFunc(sc.start, nil)
	d := draw(t, budgetWidth, budgetHeight, dark, false, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec {
			spec := modeSpec(picture.ModeRhythm, pipeline.Get())
			spec.OnClick = func() {}
			return spec
		})
	})
	g := picture.RhythmStageOf(budgetWidth, rhythmPicture, 1)
	at := mui.Point{X: g.Pads[1].X + g.Pads[1].W/2, Y: g.Pads[1].Y + g.Pads[1].H/2}
	d.tester.MoveTo(at)
	picture.SeePointer(at.X, at.Y)
	// The burst of the entrance, which draws what is not cached yet: a window that people look at draws it once.
	d.advance(time.Second)
	return d, pipeline
}

// begin does what the scenario does as the measure begins: the removal ends, and a press goes down.
func (sc rhythmScenario) begin(d *drawing, pipeline *mui.Signal[scene.Pipeline]) {
	if sc.end != nil {
		pipeline.Set(*sc.end)
		d.tester.Frame()
	}
	if sc.press {
		g := picture.RhythmStageOf(budgetWidth, rhythmPicture, 1)
		d.tester.Press(mui.Point{X: g.Pads[1].X + g.Pads[1].W/2, Y: g.Pads[1].Y + g.Pads[1].H/2}, 0)
	}
}

// measureRhythm is measure (budget_test.go) of a scenario: what the frames that begin at it cost.
func measureRhythm(t *testing.T, dark bool, sc rhythmScenario, frames int) cost {
	t.Helper()
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	drawn := picture.TimedDrawings(t)
	d, pipeline := sc.show(t, dark)
	sc.begin(d, pipeline)
	var found cost
	for guard := 0; len(found.draw) < frames; guard++ {
		if guard > 8*frames {
			t.Fatalf("the picture drew %d frames in %d", len(found.draw), guard)
		}
		before := len(drawn())
		d.tester.Frame()
		times := drawn()
		if len(times) == before {
			continue
		}
		found.draw = append(found.draw, times[len(times)-1])
		start := time.Now()
		d.tester.Image()
		found.raster = append(found.raster, time.Since(start))
	}
	return found
}

// A frame of the rhythm costs what the budgets say in each state that it shows and at each event that it throws something at, light
// and dark. The first 40 frames of an end are measured, which hold the last chord, the stutter and the sparks.
func TestTheFramesOfTheRhythmAreWithinTheBudgetsInEveryStateAndAtEveryEvent(t *testing.T) {
	for _, dark := range []bool{false, true} {
		empty := emptyWindow(t, dark)
		for _, sc := range rhythmScenarios() {
			name := sc.name + " light"
			if dark {
				name = sc.name + " dark"
			}
			t.Run(name, func(t *testing.T) {
				got := holdToBudgets(t, dark, medianBudget, p95Budget, empty, func(empty time.Duration) []time.Duration {
					return measureRhythm(t, dark, sc, 40).frames(empty)
				})
				t.Logf("%s: a frame costs %v at the median and %v at the 95th percentile (the empty window takes %v, so that the budgets are %v and %v)",
					name, got.median, got.p95, got.empty, got.medianBudget, got.p95Budget)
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

// A frame of the rhythm allocates no more than the ceiling of the pictures that are awake, whatever it throws: the sparks, the rings and
// the flashes of a hit, the bars of a last chord and the lamps of a failure are drawn from numbers and from paths that the picture keeps.
func TestTheFramesOfTheRhythmAllocateNoMoreThanTheCeilingInEveryStateAndAtEveryEvent(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	for _, sc := range rhythmScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			// The allocations that the memory statistics count are those of the whole process, which a goroutine of the runtime or of
			// the toolkit adds to now and then (once, in a few frames, as the first window of a process is first shown): a measure that
			// is over the ceiling is tried again.
			var most uint64
			for attempt := range attempts {
				// Each try is a test of its own, which ends with the window and the count that it made.
				t.Run(fmt.Sprintf("try %d", attempt+1), func(t *testing.T) { most = sc.mostAllocated(t) })
				if most <= ceilings["rhythm"] {
					break
				}
			}
			t.Logf("%s: at most %d allocations in a frame, the ceiling is %d", sc.name, most, ceilings["rhythm"])
			if most > ceilings["rhythm"] {
				t.Errorf("%s: a frame allocated %d objects, more than the ceiling of %d", sc.name, most, ceilings["rhythm"])
			}
		})
	}
}

// mostAllocated is the most that a frame of the scenario allocated.
func (sc rhythmScenario) mostAllocated(t *testing.T) uint64 {
	t.Helper()
	counts := picture.AllocatedDrawings(t)
	d, pipeline := sc.show(t, false)
	from := len(counts())
	sc.begin(d, pipeline)
	for guard := 0; len(counts())-from < 45+shapingFrames && guard < 600; guard++ {
		d.tester.Frame()
	}
	found := counts()[from:]
	if sc.end != nil {
		// The first frames of an end shape the words that are new in them (the status, the error, the parcel that took the place of
		// another): the text system of the toolkit allocates for each, in every picture, and the rest of its frames do not.
		found = found[min(shapingFrames, len(found)):]
	}
	if len(found) < 40 {
		t.Fatalf("the picture drew %d frames", len(found))
	}
	return slices.Max(found)
}
