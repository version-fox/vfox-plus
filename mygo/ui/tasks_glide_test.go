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

// The rows of the list of the tasks give way as the tasks change (pages.RowGlide, docs/en/dev/design-system.md#the-tasks-and-the-dock): the rows below a task that is
// queued slide down to give way to its row while it rises and fades in, the rows of the tasks that change places as one ends and the next begins glide to their new places,
// and a scroll of the list is not glided. The glide is the list's own, a pose of each row that goes to nothing on the default spatial spring, so that these tests read it where
// it shows, in the places of the titles of the rows (taskPlace), and step the clock 16 ms at a time as the other tests of the tasks do (tasks_motion_test.go). pages has the
// same tests on a list of its own (taskrow_test.go); these are of the list that the page makes, whose rows are the rows of the tasks.

import (
	"math"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// endedTasks is the page of the tasks with the installations of sdks done, one after the other, so that the last of them is the newest and heads the list, and the window at
// rest. Its springs move, or the window asks for less motion where still is set.
func endedTasks(t *testing.T, still bool, sdks ...string) *taskScene {
	t.Helper()
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	for _, sdk := range sdks {
		c.run(sdk)
		c.end(sdk, 0, "")
	}
	if still {
		c.still()
	}
	c.openTasks()
	c.settle()
	return c
}

// inOrder fails the test unless the titles of the rows of sdks are in the list in that order, from the top, in their places.
func inOrder(t *testing.T, when string, places map[string]taskPlace, sdks ...string) {
	t.Helper()
	top := float32(-1)
	for _, sdk := range sdks {
		p, ok := places[sdk]
		if !ok {
			t.Fatalf("%s: the list has no row of %s", when, sdk)
		}
		if p.laid.Y <= top {
			t.Errorf("%s: the row of %s is at %.1f dp, which is not below the row before it, at %.1f: the rows are not in the order %v", when, sdk, p.laid.Y, top, sdks)
		}
		top = p.laid.Y
	}
}

// glide is how far the pose of the title of a row has it from its place, in dp, in each frame from the one that shows the rows change places: the first is how far the row
// has to go, which it shows itself at, and the others what the spring has left of it.
type glide []float64

// progress is how far the row has come in frame i, from 0 where it showed to 1 where it is at its place, and a little more where the spring goes past it.
func (g glide) progress(i int) float64 { return 1 - g[i]/g[0] }

// checkGlide holds the glide of a row to what the rows do on the default spatial spring of the rise: the row goes on over several frames, never back and never in a jump, goes
// a little past its place and settles. It says in how many frames the row is within a dp of its place for good, and how far it goes past it.
func checkGlide(t *testing.T, what string, g glide) (settledAt int, overshoot float64) {
	t.Helper()
	if math.Abs(g[0]) < 50 {
		t.Fatalf("%s: the row has %.1f dp to go in the frame that shows the change: the change does not move it", what, g[0])
	}
	previous, between, step := 0.0, 0, 0.0
	for i := range g {
		p := g.progress(i)
		if p < -0.01 {
			t.Errorf("%s, frame %d: the row is %.0f%% of its way, which is before where it began", what, i, 100*p)
		}
		if p < previous-0.03 {
			t.Errorf("%s, frame %d: the row went back from %.0f%% to %.0f%% of its way", what, i, 100*previous, 100*p)
		}
		step = max(step, p-previous)
		if p > 0.1 && p < 0.9 {
			between++
		}
		if math.Abs(g[i]) > 1 {
			settledAt = i + 1
		}
		overshoot = max(overshoot, (p-1)*math.Abs(g[0]))
		previous = p
	}
	// A row that jumps is in its place in the frame that shows the change, or in one more: a frame takes a fraction of the way, which is a third at the most, and several take it.
	if step > 0.3 {
		t.Errorf("%s: the row went %.0f%% of its way in a frame: it jumps", what, 100*step)
	}
	if between < 4 {
		t.Errorf("%s: the row was seen between a tenth and nine tenths of its way in %d frames only: it should take several", what, between)
	}
	if overshoot > 3 {
		t.Errorf("%s: the row goes %.1f dp past its place, which is more than the little that the spring has it go", what, overshoot)
	}
	if settledAt > 26 {
		t.Errorf("%s: the row is not within a dp of its place for good until frame %d, which is a second and a half", what, settledAt)
	}
	if got := math.Abs(g[len(g)-1]); got > 0.05 {
		t.Errorf("%s: the row is %.2f dp from its place after %d frames", what, got, len(g))
	}
	return settledAt, overshoot
}

// The rows below a task that is queued after the list was shown slide down to give way to its row, which rises into its place and fades in as it does without them
// (TestARowQueuedAfterTheListWasShownRisesIntoItsPlaceAndFadesIn): each shows where it showed in the frame that shows the row that comes, goes on to its place over several
// frames of a spring that goes a little past it, and settles, all of them as one, and they make no layer, as the glide of a row is a pose; and the window rests once the task ended.
func TestTheRowsBelowARowThatIsQueuedGlideDownToGiveWayToIt(t *testing.T) {
	c := endedTasks(t, false, "maven", "java", "python")
	below := []string{"python", "java", "maven"}
	rest := c.places()
	inOrder(t, "before the row comes", rest, below...)
	for _, sdk := range below {
		if off := rest[sdk].off(); math.Abs(off) > 0.01 {
			t.Fatalf("the row of %s is %.2f dp from its place before the row comes: the list is not at rest", sdk, off)
		}
	}
	layers := c.tester.Stats().Layers
	c.run("nodejs")
	c.runMain()
	const frames = 60
	var (
		first   map[string]taskPlace
		comes   glide
		made    []int
		offsets = map[string]glide{}
	)
	for i := range frames {
		places := c.places()
		if i == 0 {
			first = places
		}
		for _, sdk := range below {
			offsets[sdk] = append(offsets[sdk], places[sdk].off())
		}
		comes = append(comes, places["nodejs"].off())
		made = append(made, c.tester.Stats().Layers-layers)
	}
	for _, sdk := range below {
		// In the frame that shows the row that comes, a row that gives way shows where it showed.
		if got, was := first[sdk].shown.Y, rest[sdk].shown.Y; math.Abs(float64(got-was)) > 0.5 {
			t.Errorf("the row of %s is at %.1f dp in the first frame, where it was at %.1f: it should begin where it showed", sdk, got, was)
		}
		settledAt, overshoot := checkGlide(t, "the row of "+sdk, offsets[sdk])
		t.Logf("the row of %s has %.0f dp to go, and is within a dp of its place for good after %d frames, past it by %.1f dp at the most", sdk, -offsets[sdk][0], settledAt, overshoot)
	}
	// They go as one: each frame the rows are the same share of the way, the spring being one.
	for i := range frames {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, sdk := range below {
			p := offsets[sdk].progress(i)
			lo, hi = math.Min(lo, p), math.Max(hi, p)
		}
		if hi-lo > 0.02 {
			t.Errorf("frame %d: the rows that give way are %.0f%% of a way apart from one another: they should move as one", i, 100*(hi-lo))
		}
	}
	// The row that comes is given nothing of the glide of the rows beside it: it begins below its place, where its rise puts it, and does not show where a row showed.
	if comes[0] < 6 {
		t.Errorf("the row that comes is %.1f dp from its place in the first frame: it should begin at least 6 dp below it (%d)", comes[0], pages.RowRise)
	}
	if math.Abs(comes[frames-1]) > 0.05 {
		t.Errorf("the row that comes is %.2f dp from its place after %d frames", comes[frames-1], frames)
	}
	// Only the row that comes makes a layer, for its fade, in each frame that it fades in: those that give way are posed, which makes none.
	for i := 1; i < frames; i++ {
		if made[i]-made[i-1] > 1 {
			t.Errorf("frame %d: %d layers were made in a frame: the rows that give way are a pose, and only the row that fades in makes one", i, made[i]-made[i-1])
		}
	}
	if made[frames-1] > 24 {
		t.Errorf("%d layers were made in %d frames: the row should fade in a few", made[frames-1], frames)
	}
	inOrder(t, "after the glide", c.places(), "nodejs", "python", "java", "maven")
	c.end("nodejs", 0, "")
	c.tester.Advance(pages.Afterglow + taskAfter)
	c.rests("the rows are in their places, the task ended and the tail is over")
}

// The rows that change places as a task ends and the next one begins, as the one that runs ends: those that were below it come up, and it goes down below them, glide to their
// new places on the same spring and not in a jump, none of them makes a layer, and a row that keeps its place in the order is not moved by it.
func TestTheRowsThatChangePlacesAsATaskEndsAndTheNextOneRunsGlideToThem(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.run("maven")
	c.end("maven", 0, "")
	// java runs, nodejs and python wait in the order that they start in, and maven ended before them.
	c.run("java")
	c.run("nodejs")
	c.run("python")
	c.openTasks()
	c.settle()
	was := c.places()
	inOrder(t, "before java ends", was, "java", "nodejs", "python", "maven")
	layers := c.tester.Stats().Layers
	// As java ends nodejs begins, python is the next to wait and java is the newest of those that ended: nodejs and python are one place up, and java two down.
	c.end("java", 0, "")
	const frames = 40
	offsets := map[string]glide{}
	for range frames {
		for sdk, p := range c.places() {
			offsets[sdk] = append(offsets[sdk], p.off())
		}
	}
	// The places that the layout gives the rows move too in these frames, as the row of the task that begins takes the room of what it shows of it, so that where a row
	// shows in the first frame is not where it showed before by the spring alone: the glide is what is left of the pose of each row, whatever the layout does.
	for _, sdk := range []string{"java", "nodejs", "python"} {
		settledAt, overshoot := checkGlide(t, "the row of "+sdk, offsets[sdk])
		t.Logf("the row of %s has %.0f dp to go, and is within a dp of its place for good after %d frames, past it by %.1f dp at the most", sdk, -offsets[sdk][0], settledAt, overshoot)
	}
	// The three are one spring, so that each is the same share of its way as the others in each frame, however far each has to go.
	for i := range frames {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, sdk := range []string{"java", "nodejs", "python"} {
			p := offsets[sdk].progress(i)
			lo, hi = math.Min(lo, p), math.Max(hi, p)
		}
		if hi-lo > 0.02 {
			t.Errorf("frame %d: the rows that change places are %.0f%% of a way apart from one another: they should move as one", i, 100*(hi-lo))
		}
	}
	// maven is the last, as it was: its place moves as the row of the task that runs takes its room, and the pose has no part in it.
	for i, off := range offsets["maven"] {
		if math.Abs(off) > 0.01 {
			t.Errorf("frame %d: the row of maven is %.2f dp from its place: it keeps its place in the order, and the glide of the rows does not move it", i, off)
		}
	}
	if made := c.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("the rows that change places made %d layers: their glide is a pose, which makes none", made)
	}
	inOrder(t, "after the glide", c.places(), "nodejs", "python", "java", "maven")
}

// A scroll of the list is not glided: the rows are at the places that it brings them to in the frame that shows it, and in each frame after it, as in a list that does not
// glide, and not where they were a few frames before. The glide of the list follows a change of its items alone; a Position transition of each row, which comes to mind first,
// glides every placement of a row, a scroll as well, so that the rows trail the wheel for some eight frames.
func TestTheRowsOfThePageOfTheTasksDoNotTrailAScroll(t *testing.T) {
	c := endedTasks(t, false, "maven", "java", "nodejs", "python", "golang")
	// The window is short, so that the list holds more than it shows.
	const height = 300
	c.tester.Resize(1280, height)
	c.settle()
	point := mui.Point{X: 640, Y: 220}
	inView := func() map[string]taskPlace {
		shown := map[string]taskPlace{}
		for sdk, p := range c.places() {
			if p.inView(height) {
				shown[sdk] = p
			}
		}
		return shown
	}
	seen := inView()
	if len(seen) < 3 || len(seen) == len(sceneTasks) {
		t.Fatalf("the window shows %d of the %d rows: the list should hold more than the window shows, and show several", len(seen), len(sceneTasks))
	}
	for _, by := range []float32{50, 50, -120} {
		c.tester.Scroll(point, 0, by)
		// The frame that the scroll drew: the rows that were in view are read where they are in it, which is the frame that the wheel is seen in.
		moved := 0.0
		for sdk, was := range seen {
			now := was.now()
			if math.Abs(now.off()) > 0.01 {
				t.Errorf("scroll by %v: the row of %s is %.2f dp from its place in the frame that shows the scroll: the rows trail the wheel", by, sdk, now.off())
			}
			moved = max(moved, math.Abs(float64(now.laid.Y-was.laid.Y)))
		}
		if moved < 20 {
			t.Fatalf("scroll by %v: no row moved by more than %.1f dp: the list did not scroll", by, moved)
		}
		for i := range 8 {
			for sdk, now := range inView() {
				if math.Abs(now.off()) > 0.01 {
					t.Errorf("scroll by %v, frame %d after it: the row of %s is %.2f dp from its place: the rows trail the wheel", by, i+1, sdk, now.off())
				}
			}
		}
		seen = inView()
	}
}

// With less motion the rows that give way to a row that is queued are in their places in the frame that shows it, the row that comes too, and no frame follows it: the engine
// puts the rows in their places at once where the window asks for less motion, which the setting of the application does as well as the desktop does.
func TestWithLessMotionTheRowsBelowARowThatIsQueuedAreInTheirPlacesAtOnce(t *testing.T) {
	c := endedTasks(t, true, "maven", "java", "python")
	rest := c.places()
	c.run("nodejs")
	c.runMain()
	first := c.places()
	c.settle()
	places := c.places()
	inOrder(t, "once the row came", places, "nodejs", "python", "java", "maven")
	for _, sdk := range []string{"nodejs", "python", "java", "maven"} {
		if off := first[sdk].off(); math.Abs(off) > 0.01 {
			t.Errorf("the row of %s is %.2f dp from its place in the frame that shows the row that comes: with less motion it is in its place at once", sdk, off)
		}
		if got, want := first[sdk].shown.Y, places[sdk].shown.Y; math.Abs(float64(got-want)) > 0.01 {
			t.Errorf("the row of %s is at %.1f dp in the first frame, where it is at %.1f at rest", sdk, got, want)
		}
	}
	if got, was := first["python"].shown.Y, rest["python"].shown.Y; got <= was {
		t.Errorf("the row of python is at %.1f dp, where it was at %.1f: the row that comes did not give it way", got, was)
	}
	c.rests("the rows are in their places")
}
