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

// The rows of the list of the tasks glide to their places as tasks come and go (pages.RowGlide, docs/en/dev/design-system.md#the-tasks-and-the-dock), as those of the
// desktop do (mygo/ui/pages/taskrow_test.go): the rows below a row that comes give way to it while it rises into its place, those below a row that goes come up into the
// room that it leaves, a scroll is not glided, and where the phone asks for less motion the rows are in their places at once. The glide is a pose of the row, so that it
// makes no layer and no timer, and no frame follows it. The tests read the rows by their titles: where each shows, which is where the glide and the rise have it, and where
// the list lays it out, which they do not move.

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// tgSpot is where the title of the row of a task is in a frame: where it shows, with the poses of the glide and the rise, and where the list lays it out. A row that was
// made is not laid out in the frame that makes it, and is in the next one or the one after: placed says whether it is.
type tgSpot struct {
	shown, laid float32
	placed      bool
}

// tgSpots says where the titles of the rows of tasks are in nodes, by the number of the task.
func tgSpots(nodes []*kit.Node, tasks ...remote.Task) map[int]tgSpot {
	spots := map[int]tgSpot{}
	for _, task := range tasks {
		if n := tmTitle(nodes, task); n != nil {
			spots[task.ID] = tgSpot{shown: n.El.Bounds().Y, laid: n.Rect.Y, placed: n.Rect.H > 0}
		}
	}
	return spots
}

// tgFrames is how many frames the tests of a change step: a second, in which the glide is over by far and the rise of a row is over.
const tgFrames = 70

// tgChange is a change of the tasks that the list shows: the tasks before it and after it, the tasks whose rows change their places, which are the rows that glide, the
// task whose row it makes, if it makes one, and the task whose row it takes away, if it takes one.
type tgChange struct {
	name          string
	before, after []remote.Task
	moved         []remote.Task
	comes, goes   *remote.Task
}

// shows says whether nodes show the change: the row that comes is there, or the row that goes is not.
func (c tgChange) shows(nodes []*kit.Node) bool {
	if c.comes != nil {
		return tmTitle(nodes, *c.comes) != nil
	}
	return tmTitle(nodes, *c.goes) == nil
}

// watched are the tasks whose rows a test reads: those that glide and the one that comes.
func (c tgChange) watched() []remote.Task {
	if c.comes == nil {
		return c.moved
	}
	return append(slices.Clone(c.moved), *c.comes)
}

// tgChanges are the changes of the list of the tasks that move rows: a task that is queued comes above the ones that ended, which give way to it, and the first of the
// ones that ended goes, so that those below it come up. The list shows what waits above what ended, and the newest of what ended first.
func tgChanges() []tgChange {
	java, maven := tmTask(3, "java", remote.TaskSucceeded, -1), tmTask(2, "maven", remote.TaskSucceeded, -1)
	python := tmTask(5, "python", remote.TaskQueued, -1)
	first, second, third := tmTask(4, "ruby", remote.TaskSucceeded, -1), tmTask(3, "deno", remote.TaskSucceeded, -1), tmTask(2, "zig", remote.TaskSucceeded, -1)
	return []tgChange{
		{name: "a task is queued above the ones that ended", before: []remote.Task{java, maven}, after: []remote.Task{python, java, maven},
			moved: []remote.Task{java, maven}, comes: &python},
		{name: "the first of the tasks that ended goes", before: []remote.Task{first, second, third}, after: []remote.Task{second, third},
			moved: []remote.Task{second, third}, goes: &first},
	}
}

// The rows below a row that comes give way to it and those below a row that goes come up into its room: each begins where it showed, so that nothing jumps, goes to
// the place that the list gives it over several frames on a spring that goes a little past the place and settles, and does not go back; the rows that give way move as
// one thing, and move as the row that comes rises. The row that comes rises from below its place, as it does where nothing glides: it is not given the glide of the rows
// beside it, which have a row that is made above those that glide come down from above them. The glide is a pose and makes no layer; the window comes to rest, with
// no frame asked for and no timer set.
func TestTheRowsOfTheListOfTheTasksGlideToTheirPlacesAsTasksComeAndGo(t *testing.T) {
	for _, c := range tgChanges() {
		t.Run(c.name, func(t *testing.T) {
			f, root, tt := tmWindow(t, false, c.before...)
			watched := c.watched()
			start := tgSpots(tmNodes(root, tt), c.moved...)
			timers, layers := tt.Timers(), tt.Stats().Layers
			f.tsSetTasks(c.after...)
			root.Service().Refresh()
			nodes := tmUntil(t, root, tt, "the change of the tasks", c.shows)
			var frames []map[int]tgSpot
			var layersAt30 int
			for i := range tgFrames {
				frames = append(frames, tgSpots(nodes, watched...))
				nodes = tmNodes(root, tt)
				if i == 29 {
					layersAt30 = tt.Stats().Layers
				}
			}
			end := frames[tgFrames-1]
			var inBetween, settledAt int
			var overshoot float64
			for _, task := range c.moved {
				was, now := start[task.ID], end[task.ID]
				way := float64(now.laid - was.laid)
				if math.Abs(way) < 20 {
					t.Fatalf("the row of %s is at %.1f dp before the change and at %.1f dp after it: the change does not move it", task.Sdk, was.laid, now.laid)
				}
				if got := frames[0][task.ID]; math.Abs(float64(got.shown-was.shown)) > 0.5 {
					t.Errorf("the row of %s shows at %.1f dp in the first frame that shows the change, where it showed at %.1f dp: it should begin where it showed", task.Sdk, got.shown, was.shown)
				}
				if got := frames[0][task.ID]; math.Abs(float64(got.laid-now.laid)) > 0.5 {
					t.Errorf("the list lays the row of %s out at %.1f dp in the first frame that shows the change, and at %.1f dp at rest: the glide is a pose, and the layout is not moved by it", task.Sdk, got.laid, now.laid)
				}
				prev, between, peak := 0.0, 0, 0.0
				for i, spots := range frames {
					p := float64(spots[task.ID].shown-was.shown) / way
					if p < -0.01 {
						t.Errorf("the row of %s, frame %d: it is %.0f%% of its way, which is before where it began", task.Sdk, i, 100*p)
					}
					if p < prev-0.03 {
						t.Errorf("the row of %s, frame %d: it went back from %.0f%% to %.0f%% of its way", task.Sdk, i, 100*prev, 100*p)
					}
					if p > 0.1 && p < 0.9 {
						between++
					}
					if math.Abs(float64(spots[task.ID].shown-now.laid)) > 1 {
						settledAt = max(settledAt, i+1)
					}
					peak, prev = max(peak, p), p
				}
				if between < 4 {
					t.Errorf("the row of %s was seen between a tenth and nine tenths of its way in %d frames only: it should take several", task.Sdk, between)
				}
				if peak > 1.05 {
					t.Errorf("the row of %s goes %.0f%% of its way, past its place by more than the little that the spring has it go", task.Sdk, 100*peak)
				}
				if math.Abs(float64(now.shown-now.laid)) > 0.2 {
					t.Errorf("the row of %s comes to %.1f dp after %d frames, and the list lays it out at %.1f dp", task.Sdk, now.shown, tgFrames, now.laid)
				}
				inBetween = max(inBetween, between)
				overshoot = max(overshoot, (peak-1)*math.Abs(way))
			}
			for i, spots := range frames {
				lo, hi := math.Inf(1), math.Inf(-1)
				for _, task := range c.moved {
					off := float64(spots[task.ID].shown - spots[task.ID].laid)
					lo, hi = math.Min(lo, off), math.Max(hi, off)
				}
				if hi-lo > 0.6 {
					t.Errorf("frame %d: the rows that give way are %.1f dp apart from one another's way: they should move as one", i, hi-lo)
				}
			}
			if c.comes != nil {
				begun := false
				for i, spots := range frames {
					spot := spots[c.comes.ID]
					if !spot.placed {
						continue
					}
					below := spot.shown - spot.laid
					if !begun && below < 6 {
						t.Errorf("the row that comes begins %+.1f dp from its place, below it being positive: it rises from at least 6 dp below it, and does not come down with the rows that give way to it", below)
					}
					if below < -2 {
						t.Errorf("frame %d: the row that comes shows %.1f dp above its place: it is given the glide of the rows beside it, which comes from above", i, -below)
					}
					begun = true
				}
				if !begun {
					t.Error("the list never laid the row that comes out")
				}
			}
			if made := layersAt30 - layers; c.comes == nil && made != 0 || made > 24 {
				t.Errorf("the change made %d layers in its first 30 frames: the glide is a pose, which makes none, and the row that comes fades in a few", made)
			}
			if got := tt.Stats().Layers - layersAt30; got != 0 {
				t.Errorf("the change made %d layers after the first 30 frames: the rows are in their places, and none may be made", got)
			}
			t.Logf("%s: the rows are in their places after %d frames, %d of them in between, past them by at most %.1f dp", c.name, settledAt, inBetween, overshoot)
			tt.Advance(tmAfter)
			tt.Frame()
			tmRests(t, tt, "the rows are in their places")
			if got := tt.Timers(); got > timers {
				t.Errorf("%d timers are set once the rows are in their places, and %d were set before the change", got, timers)
			}
		})
	}
}

// A scroll is not glided: the rows are at the places that it brings them to in the frame that shows it, and stay there. A Position transition of the rows, which comes to
// mind first, glides every placement of a row, a scroll as well, so that the rows trail the wheel for some eight frames; the glide of the list follows a change of its tasks
// alone.
func TestTheListOfTheTasksDoesNotTrailAScroll(t *testing.T) {
	var tasks []remote.Task
	for id := 14; id >= 1; id-- {
		tasks = append(tasks, tmTask(id, fmt.Sprintf("sdk%d", id), remote.TaskSucceeded, -1))
	}
	_, root, tt := tmWindow(t, false, tasks...)
	was := tgSpots(tmNodes(root, tt), tasks...)
	for _, by := range []float32{150, 150, -200} {
		tt.Scroll(ui.Point{X: 180, Y: 400}, 0, by)
		var first map[int]tgSpot
		for i := range 8 {
			spots := tgSpots(tmNodes(root, tt), tasks...)
			seen := 0
			for id, spot := range spots {
				if !spot.placed {
					continue
				}
				seen++
				if math.Abs(float64(spot.shown-spot.laid)) > 0.01 {
					t.Errorf("scroll by %v, frame %d: the row of task %d shows at %.2f dp, and the list lays it out at %.2f dp: the rows trail the wheel", by, i, id, spot.shown, spot.laid)
				}
				if i > 0 && first[id].placed && spot.laid != first[id].laid {
					t.Errorf("scroll by %v, frame %d: the row of task %d is at %.2f dp, and it was at %.2f dp in the first frame of the scroll", by, i, id, spot.laid, first[id].laid)
				}
			}
			if seen < 5 {
				t.Fatalf("scroll by %v, frame %d: the list shows %d rows", by, i, seen)
			}
			if i == 0 {
				first = spots
			}
		}
		moved := 0
		for id, spot := range first {
			if before := was[id]; before.placed && spot.placed && math.Abs(float64(spot.laid-before.laid)) > 100 {
				moved++
			}
		}
		if moved == 0 {
			t.Errorf("scroll by %v: no row that was in view is 100 dp from where it was: the wheel did not move the list", by)
		}
		was = first
	}
}

// Where the phone asks for less motion the rows are in their places in the frame that shows the change, the row that comes in the first frame that the list lays it out in,
// and no frame follows: the engine puts the rows of a list in their places at once where the window asks for less motion (kit.Env.Window), which the setting of the app does.
func TestWithLessMotionTheRowsOfTheListOfTheTasksAreInTheirPlacesAtOnce(t *testing.T) {
	for _, c := range tgChanges() {
		t.Run(c.name, func(t *testing.T) {
			f, root, tt := tmWindow(t, true, c.before...)
			watched := c.watched()
			layers, timers := tt.Stats().Layers, tt.Timers()
			f.tsSetTasks(c.after...)
			root.Service().Refresh()
			nodes := tmUntil(t, root, tt, "the change of the tasks", c.shows)
			placed := map[int]bool{}
			for i := range 8 {
				spots := tgSpots(nodes, watched...)
				for _, task := range c.moved {
					if !spots[task.ID].placed {
						t.Errorf("frame %d: the row of %s is not in the window", i, task.Sdk)
					}
				}
				for id, spot := range spots {
					if !spot.placed {
						continue
					}
					placed[id] = true
					if math.Abs(float64(spot.shown-spot.laid)) > 0.01 {
						t.Errorf("frame %d: the row of task %d shows at %.2f dp, and the list lays it out at %.2f dp: with less motion the rows are in their places at once", i, id, spot.shown, spot.laid)
					}
				}
				nodes = tmNodes(root, tt)
			}
			if c.comes != nil && !placed[c.comes.ID] {
				t.Error("the list never laid the row that comes out")
			}
			tt.Advance(tmAfter)
			tt.Frame()
			tmRests(t, tt, "the rows are in their places")
			if got := tt.Stats().Layers - layers; got != 0 {
				t.Errorf("the change made %d layers with less motion, and none may be made", got)
			}
			if got := tt.Timers(); got > timers {
				t.Errorf("%d timers are set once the rows are in their places, and %d were set before the change", got, timers)
			}
		})
	}
}

// The first row of the list is empty and has no height, so that a row that comes at the top of the list has a row above it to come in with, as the header of the list
// of the desktop is for it, and rises into its place instead of coming down from above with the rows that give way. It is not in the accessibility tree, which would
// read a list item that has no name and no size: every item that the tree has is a task's, and each task has its own.
func TestTheEmptyFirstRowOfTheListOfTheTasksIsNotInTheAccessibilityTree(t *testing.T) {
	java, maven := tmTask(3, "java", remote.TaskSucceeded, -1), tmTask(2, "maven", remote.TaskSucceeded, -1)
	python := tmTask(5, "python", remote.TaskQueued, -1)
	f, root, tt := tmWindow(t, false, java, maven)
	check := func(what string, tasks int) {
		t.Helper()
		names := map[string]bool{}
		for _, a := range tt.AccessAll() {
			if a.Role != ui.RoleListItem {
				continue
			}
			names[a.Name] = true
			if !strings.HasPrefix(a.Name, "Install ") || a.Bounds.H == 0 {
				t.Errorf("%s: the accessibility tree has a list item named %q at %v, which is not a task's", what, a.Name, a.Bounds)
			}
		}
		if len(names) != tasks {
			t.Errorf("%s: the accessibility tree has list items for %d tasks, %q, want %d", what, len(names), slices.Sorted(maps.Keys(names)), tasks)
		}
	}
	tmNodes(root, tt)
	check("two tasks", 2)
	f.tsSetTasks(python, java, maven)
	root.Service().Refresh()
	tmUntil(t, root, tt, "the row of the task that was queued", func(nodes []*kit.Node) bool { return tmTitle(nodes, python) != nil })
	tt.Advance(tmAfter)
	tmNodes(root, tt)
	check("three tasks", 3)
}
