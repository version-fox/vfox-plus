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

// The orbit of the use of the versions (docs/en/dev/design-system.md#the-orbit): what it costs, what it does when the pointer is over
// it, what it looks like in each state, and the kinds of detail that it has. What it says of the task (orbit_story_test.go) and the
// numbers that the web interface draws it with too (orbit_golden_test.go; mygo/web/src/orbit-sky.test.ts holds the two to the same
// ones) are in files of their own. What every picture does when it is awake (it stops, it rests the same, it stands still where
// motion is reduced) is held for each mode by awake_test.go.

import (
	"image"
	"math"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// What a frame of the orbit may cost the software renderer, and what the orbit before its rework cost, as the docs say: 2.1 ms at the
// median, with 2.5 times of it the most that a change that adds motion may end at where it writes no reason down (the paragraph "The
// orbit ends above 2.5 times" of the design system). The budgets are those of every picture (medianBudget and p95Budget), and the
// draw of the orbit's own code, which is where it computes, is a part of that.
const (
	orbitBefore         = 2100 * time.Microsecond
	orbitCallbackBudget = 2500 * time.Microsecond
)

// orbitState is the pipeline of the task that the sheets name.
func orbitState(t testing.TB, name string) scene.Pipeline {
	t.Helper()
	for _, state := range orbitStates() {
		if state.name == name {
			return state.pipeline
		}
	}
	t.Fatalf("no task is named %q", name)
	return scene.Pipeline{}
}

// orbitBuild is what builds the orbit of the pipeline.
func orbitBuild(pipeline scene.Pipeline) func(k kit.Ctx) {
	spec := orbitSpec(pipeline)
	return func(k kit.Ctx) { picture.Activity(k, spec) }
}

// orbitShow is the orbit of the task named, in a wide window (1280 by 300 dp) of the light theme or the dark.
func orbitShow(t *testing.T, name string, dark, reduced bool) *drawing {
	t.Helper()
	return draw(t, 1280, 300, dark, reduced, orbitBuild(orbitState(t, name)))
}

// orbitNear is where the pointer goes: to the right of the middle of the ring of the wide window, where its light and its pull show.
var orbitNear = mui.Point{X: 640 + 120, Y: 110}

// orbitDiff is how much two pictures differ within the rectangle: the sum of the differences of their channels, and how many pixels
// differ by more than level in some channel.
func orbitDiff(a, b *image.RGBA, within image.Rectangle, level int) (sum int64, pixels int) {
	within = within.Intersect(a.Bounds()).Intersect(b.Bounds())
	for y := within.Min.Y; y < within.Max.Y; y++ {
		for x := within.Min.X; x < within.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			worst := 0
			for _, pair := range [3][2]uint8{{p.R, q.R}, {p.G, q.G}, {p.B, q.B}} {
				d := int(pair[0]) - int(pair[1])
				if d < 0 {
					d = -d
				}
				sum += int64(d)
				worst = max(worst, d)
			}
			if worst > level {
				pixels++
			}
		}
	}
	return sum, pixels
}

// orbitAround is the rectangle of the picture that is within radius dp of the point.
func orbitAround(p mui.Point, radius float32) image.Rectangle {
	return image.Rect(int(p.X-radius), int(p.Y-radius), int(p.X+radius), int(p.Y+radius))
}

// orbitWhole is the whole picture of a wide window.
var orbitWhole = image.Rect(0, 0, 1280, 300)

// orbitKeep writes the pictures that a test compares as a sheet of its own to the directory of the contact sheets (the variable
// VFOX_PLUS_ORBIT_SHEETS names it), so that whoever looks at a failure sees what failed. It writes nothing without the variable.
func orbitKeep(t *testing.T, name string, cells ...orbitCell) {
	t.Helper()
	if dir := os.Getenv("VFOX_PLUS_ORBIT_SHEETS"); dir != "" {
		writeOrbitSheet(t, dir, "test-"+name, len(cells), cells)
	}
}

// orbitShoot takes a picture of the window at each of the moments, which are the times from the call, in the order that they are
// given in.
func orbitShoot(d *drawing, moments ...time.Duration) []*image.RGBA {
	var shots []*image.RGBA
	var last time.Duration
	for _, at := range moments {
		d.elapse(at - last)
		last = at
		shots = append(shots, d.tester.Image())
	}
	return shots
}

// orbitPipelineOf is the pipeline of one task as the list of the tasks has it: the task that runs is the current one, one that waits
// is in the queue, and one that ended is the first of those that did.
func orbitPipelineOf(parcel scene.Parcel) scene.Pipeline {
	switch parcel.Status {
	case scene.StatusRunning:
		return scene.Pipeline{Current: &parcel}
	case scene.StatusQueued:
		return scene.Pipeline{Queue: []scene.Parcel{parcel}}
	}
	return scene.Pipeline{Ended: []scene.Parcel{parcel}}
}

// A frame of the orbit costs the software renderer what the docs say, at the median and at the 95th percentile, and the draw of its
// own code, which is where it computes, a part of that: the rest is the renderer's, which paints the light of it by its area. The
// task that runs is the one that the budgets of every picture measure, the moment of a task that comes in the one that costs most.
func TestTheOrbitFrameCostsWhatTheDocsSay(t *testing.T) {
	frametime.Skip(t)
	for _, dark := range []bool{false, true} {
		m := machineOf(t, dark)
		for _, name := range []string{"running", "project", "unuse", "done", "unuseDone", "failed", "idle"} {
			// The draw of the orbit is held to its budget as the machine stretches it, as the frame is: the frames are drawn again where it is over.
			var callback time.Duration
			got := held{m: m}
			for attempt := range attempts {
				if attempt > 0 {
					m = machineOf(t, dark)
				}
				found := measure(t, dark, orbitBuild(orbitState(t, name)), measured)
				total := found.frames(m.Empty)
				got = held{frametime.Percentile(total, 0.5), frametime.Percentile(total, 0.95), m.Budget(medianBudget), m.Budget(p95Budget), m}
				callback = frametime.Percentile(found.draw, 0.5)
				if got.within() && callback <= m.Budget(orbitCallbackBudget) {
					break
				}
			}
			callbackBudget := got.m.Budget(orbitCallbackBudget)
			t.Logf("dark=%v %s: a frame costs %v at the median and %v at the 95th percentile, %v of it in the draw of the orbit; %.1f times the %v that it cost before (%v, so that the budgets are %v, %v and %v)",
				dark, name, got.median, got.p95, callback, float64(got.median)/float64(orbitBefore), orbitBefore, got.m, got.medianBudget, got.p95Budget, callbackBudget)
			if !got.within() {
				t.Errorf("dark=%v %s: a frame costs %v at the median and %v at the 95th percentile, over the %v and %v of the docs", dark, name, got.median, got.p95, got.medianBudget, got.p95Budget)
			}
			if callback > callbackBudget {
				t.Errorf("dark=%v %s: the draw of the orbit costs %v at the median, over the %v of the docs", dark, name, callback, callbackBudget)
			}
		}
	}
}

// A frame of the orbit that is awake allocates as many objects as the docs say, most of which are the painter's (a gradient takes
// two): what the orbit adds to it is the sky that it keeps, which it allocates once, and the shapes and the letter that it writes under
// a transform write into room that it keeps. The pointer over the picture adds the light that it casts, and little else.
func TestAFrameOfTheOrbitAllocatesWhatTheDocsSay(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	// allocations are those of sixty frames of the task that runs, with the pointer over the picture or not: the most that a frame
	// allocated, and the median.
	allocations := func(name string, pointer bool) (most, median uint64) {
		counts := picture.AllocatedDrawings(t)
		d := draw(t, budgetWidth, budgetHeight, false, false, orbitBuild(orbitState(t, name)))
		defer d.close()
		if pointer {
			d.tester.MoveTo(mui.Point{X: budgetWidth / 2, Y: 150})
		}
		d.advance(time.Second)
		from := len(counts())
		for guard := 0; len(counts())-from < 60 && guard < 600; guard++ {
			d.advance(16 * time.Millisecond)
		}
		found := slices.Clone(counts()[from:])
		if len(found) < 60 {
			t.Fatalf("the picture drew %d frames", len(found))
		}
		most = slices.Max(found)
		slices.Sort(found)
		return most, found[len(found)/2]
	}
	for _, name := range []string{"running", "project", "unuse", "queued", "done"} {
		most, median := allocations(name, true)
		t.Logf("%s: at most %d allocations in a frame, %d at the median", name, most, median)
		if most > ceilings["orbit"] {
			t.Errorf("%s: a frame allocated %d objects, more than the %d of the docs", name, most, ceilings["orbit"])
		}
		// A task that runs holds the picture awake, with the pointer over it or not: what the pointer adds is its light and little else.
		if name == "running" || name == "project" || name == "unuse" {
			_, medianAway := allocations(name, false)
			if median > medianAway+10 {
				t.Errorf("%s: a frame allocated %d objects at the median with the pointer over the picture, and %d without it", name, median, medianAway)
			}
		}
	}
}

// What a picture at rest is does not depend on what touched it, in the pointer's place and in its press: the sky that the orbit keeps
// (where the pointer was, when it pressed) and the moons that it drew to it show in nothing once the picture has come to rest.
func TestTheOrbitAtRestIsTheSameWhateverTouchedItAndWhere(t *testing.T) {
	for _, name := range []string{"idle", "queued", "done", "doneProject", "unuseDone", "failed", "cancelled", "noScope"} {
		t.Run(name, func(t *testing.T) {
			untouched := orbitShow(t, name, false, false)
			untouched.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
			first := untouched.tester.Image()

			touched := orbitShow(t, name, false, false)
			touched.elapse(500 * time.Millisecond)
			touched.tester.MoveTo(orbitNear)
			picture.OrbitPointAll(orbitNear.X, orbitNear.Y)
			touched.elapse(300 * time.Millisecond)
			touched.tester.Press(orbitNear, 0)
			touched.elapse(100 * time.Millisecond)
			touched.tester.Release(orbitNear)
			// The pointer leaves the window (a picture that it is over is held awake), and the sky remembers where it was.
			touched.tester.MoveTo(mui.Point{X: -10, Y: -10})
			picture.OrbitPointAll(100, 250)
			touched.elapse(kit.EntranceBurst + 3*kit.DesktopTail)
			second := touched.tester.Image()
			if sum, pixels := orbitDiff(first, second, orbitWhole, 0); sum != 0 {
				t.Errorf("the orbit at rest differs by %d (%d pixels) after it was touched", sum, pixels)
				orbitKeep(t, "rest-"+name, orbitCell{"untouched", first}, orbitCell{"touched", second})
			}
		})
	}
}

// The orbit asks for no frame once its tail is over, whatever touched it: neither the pointer that was over it, nor a press, nor the
// light that the pointer cast, nor the moons that it drew, which settle within the tail; and a pointer that is over it keeps it
// awake, as it does every picture.
func TestTheOrbitAsksForNoFrameAfterItsTail(t *testing.T) {
	for _, name := range []string{"idle", "queued", "done", "doneProject", "unuseDone", "failed", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			drawn := picture.Drawings(t)
			d := orbitShow(t, name, false, false)
			d.tester.MoveTo(orbitNear)
			picture.OrbitPointAll(orbitNear.X, orbitNear.Y)
			d.elapse(500 * time.Millisecond)
			d.tester.Press(orbitNear, 0)
			d.elapse(100 * time.Millisecond)
			d.tester.Release(orbitNear)
			if got := frames(d, drawn, kit.DesktopTail); got < 20 {
				t.Errorf("the orbit drew %d frames in the 2 s that the pointer over it held it awake", got)
			}
			d.tester.MoveTo(outside)
			if got := frames(d, drawn, kit.DesktopTail-slack); got < 10 {
				t.Errorf("the orbit drew %d frames in its tail, where the light that the pointer cast and the moons settle", got)
			}
			d.elapse(kit.EntranceBurst + slack + slack)
			if got := frames(d, drawn, 10*time.Second); got != 0 {
				t.Errorf("the orbit drew %d frames in 10 s after its tail was over", got)
			}
		})
	}
}

// The orbit that a task ends in front of rests within the tail that the end began, for each way that it ends: what plays once (the
// trade of places, the bloom, the shake, the lunge) is over, and what it moved is home, so that no frame is drawn after it.
func TestWhatTheOrbitPlaysAtTheEndOfATaskIsOverWithinTheTail(t *testing.T) {
	ends := []struct{ name, from, to string }{
		{"use", "running", "done"}, {"project", "project", "doneProject"}, {"unuse", "unuse", "unuseDone"},
		{"failed", "running", "failed"}, {"cancelled", "running", "cancelled"},
	}
	for _, end := range ends {
		t.Run(end.name, func(t *testing.T) {
			pipeline := mui.NewSignalFunc(orbitState(t, end.from), nil)
			drawn := picture.Drawings(t)
			d := draw(t, 1280, 300, false, false, func(k kit.Ctx) {
				picture.Activity(k, func() picture.ActivitySpec { return orbitSpec(pipeline.Get()) })
			})
			d.elapse(3 * time.Second)
			pipeline.Set(orbitState(t, end.to))
			d.tester.Frame()
			if got := frames(d, drawn, kit.DesktopTail-time.Second); got < 20 {
				t.Errorf("the orbit drew %d frames in the first seconds of its tail", got)
			}
			d.elapse(time.Second + slack)
			if got := frames(d, drawn, 10*time.Second); got != 0 {
				t.Errorf("the orbit drew %d frames in 10 s once the task ended and its tail", got)
			}
		})
	}
}

// Where motion is reduced nothing of the orbit moves, whatever the pointer does over it and wherever the sky knows that it is: not
// the light that it casts, nor what leans to it, nor the shock of a press.
func TestTheOrbitStandsStillWhereMotionIsReduced(t *testing.T) {
	for _, name := range []string{"idle", "queued", "running", "project", "unuse", "done", "failed"} {
		t.Run(name, func(t *testing.T) {
			d := orbitShow(t, name, false, true)
			d.elapse(2 * time.Second)
			still := d.tester.Image()
			d.tester.MoveTo(orbitNear)
			picture.OrbitPointAll(orbitNear.X, orbitNear.Y)
			d.elapse(600 * time.Millisecond)
			d.tester.Press(orbitNear, 0)
			d.elapse(200 * time.Millisecond)
			if sum, pixels := orbitDiff(still, d.tester.Image(), orbitWhole, 0); sum != 0 {
				t.Errorf("the orbit moved by %d (%d pixels) as the pointer pressed it, where motion is reduced", sum, pixels)
				orbitKeep(t, "reduced-"+name, orbitCell{"before", still}, orbitCell{"pressed", d.tester.Image()})
			}
			d.tester.Release(orbitNear)
			d.elapse(1500 * time.Millisecond)
			if sum, pixels := orbitDiff(still, d.tester.Image(), orbitWhole, 0); sum != 0 {
				t.Errorf("the orbit moved by %d (%d pixels) as the pointer let go, where motion is reduced", sum, pixels)
			}
		})
	}
}

// A task that ends where motion is reduced is the final picture at once, with nothing played: the bead in the middle for a use that
// came in, the seed there for an unuse, and the scope in the sky as it rests.
func TestAnEndWhereMotionIsReducedIsTheFinalPictureAtOnce(t *testing.T) {
	for _, end := range []struct{ name, from, to string }{{"use", "running", "done"}, {"project", "project", "doneProject"}, {"unuse", "unuse", "unuseDone"}, {"failed", "running", "failed"}} {
		t.Run(end.name, func(t *testing.T) {
			pipeline := mui.NewSignalFunc(orbitState(t, end.from), nil)
			d := draw(t, 1280, 300, false, true, func(k kit.Ctx) {
				picture.Activity(k, func() picture.ActivitySpec { return orbitSpec(pipeline.Get()) })
			})
			d.elapse(time.Second)
			pipeline.Set(orbitState(t, end.to))
			d.tester.Frame()
			d.elapse(100 * time.Millisecond)
			after := d.tester.Image()
			final := orbitShow(t, end.to, false, true)
			final.elapse(time.Second)
			if sum, pixels := orbitDiff(after, final.tester.Image(), orbitWhole, 0); sum != 0 {
				t.Errorf("the end differs by %d (%d pixels) from the picture of a task that was over where motion is reduced", sum, pixels)
				orbitKeep(t, "reduced-end-"+end.name, orbitCell{"after", after}, orbitCell{"final", final.tester.Image()})
			}
		})
	}
}

// Where the pointer is the orbit shows: the light of it on the ground, the stars and the dust that it draws, the beads that lean to it
// and the light that turns to it differ with its place.
func TestThePointerShapesWhatIsNearTheOrbit(t *testing.T) {
	var shown [2]*image.RGBA
	far := mui.Point{X: 60, Y: 250}
	for i, at := range []mui.Point{orbitNear, far} {
		d := orbitShow(t, "running", false, false)
		d.elapse(time.Second)
		d.tester.MoveTo(orbitNear)
		picture.OrbitPointAll(at.X, at.Y)
		d.elapse(600 * time.Millisecond)
		shown[i] = d.tester.Image()
	}
	nearSum, nearPixels := orbitDiff(shown[0], shown[1], orbitAround(orbitNear, 110), 8)
	farSum, farPixels := orbitDiff(shown[0], shown[1], orbitAround(far, 110), 8)
	t.Logf("near the middle: %d (%d pixels), near the far corner: %d (%d pixels)", nearSum, nearPixels, farSum, farPixels)
	if nearPixels < 1500 {
		t.Errorf("only %d pixels near the pointer differ with its place, where its light and its pull show", nearPixels)
	}
	if farPixels < 500 {
		t.Errorf("only %d pixels near the place that the pointer was not at differ with it", farPixels)
	}
}

// A press makes a visible shock where the pointer is, which spreads and is gone before the picture rests.
func TestAPressOnTheOrbitMakesAShockThatEnds(t *testing.T) {
	at := mui.Point{X: 480, Y: 150}
	var shown [2]*image.RGBA
	var later [2]*image.RGBA
	for i, press := range []bool{false, true} {
		d := orbitShow(t, "idle", false, false)
		d.elapse(time.Second)
		d.tester.MoveTo(at)
		picture.OrbitPointAll(at.X, at.Y)
		d.elapse(400 * time.Millisecond)
		if press {
			d.tester.Press(at, 0)
			d.tester.Release(at)
		}
		d.elapse(300 * time.Millisecond)
		shown[i] = d.tester.Image()
		d.tester.MoveTo(mui.Point{X: -10, Y: -10})
		picture.OrbitPointAll(100, 260)
		d.elapse(kit.EntranceBurst + 3*kit.DesktopTail)
		later[i] = d.tester.Image()
	}
	_, pixels := orbitDiff(shown[0], shown[1], orbitAround(at, 90), 6)
	if pixels < 400 {
		t.Errorf("a press changed %d pixels round the pointer after 300 ms, where a shock of light spreads", pixels)
	}
	if sum, _ := orbitDiff(later[0], later[1], orbitWhole, 0); sum != 0 {
		t.Errorf("the pictures that were pressed and that were not differ by %d after they rested", sum)
	}
}

// orbitBodySpan is where the body of the seat is on the row y of the picture: the colour of the body is that of the pixel at body, and
// the span is from the first pixel from the left to the last from the right whose colour is within level of it, between x0 and x1.
func orbitBodySpan(img *image.RGBA, body image.Point, y, x0, x1, level int) (left, right int) {
	want := img.RGBAAt(body.X, body.Y)
	near := func(x int) bool {
		c := img.RGBAAt(x, y)
		return int(max(c.R, want.R)-min(c.R, want.R)) <= level && int(max(c.G, want.G)-min(c.G, want.G)) <= level &&
			int(max(c.B, want.B)-min(c.B, want.B)) <= level
	}
	left, right = -1, -1
	for x := x0; x < x1; x++ {
		if near(x) {
			left = x
			break
		}
	}
	for x := x1 - 1; x >= x0; x-- {
		if near(x) {
			right = x
			break
		}
	}
	return left, right
}

// The seat leans to the pointer: with the pointer on one side of it the body of the seed is nearer that side than with the pointer on
// the other, by as far as the pull of the mass of the pointer goes (a few dp).
func TestTheSeatLeansToThePointer(t *testing.T) {
	shoot := func(at mui.Point) *image.RGBA {
		d := orbitShow(t, "idle", false, false)
		d.elapse(time.Second)
		d.tester.MoveTo(at)
		picture.OrbitPointAll(at.X, at.Y)
		d.elapse(1200 * time.Millisecond)
		return d.tester.Image()
	}
	left, right := mui.Point{X: 640 - 120, Y: 140}, mui.Point{X: 640 + 120, Y: 140}
	a, b := shoot(left), shoot(right)
	spanOf := func(img *image.RGBA) (float64, int) {
		// The pixel of the body is below and right of its middle, away from the highlight that the light puts above and left of it.
		l, r := orbitBodySpan(img, image.Pt(640+8, 140+10), 140+10, 640-50, 640+50, 22)
		return float64(l+r) / 2, r - l
	}
	ac, aw := spanOf(a)
	bc, bw := spanOf(b)
	t.Logf("the body is %d dp across at %.1f with the pointer to its left and %d at %.1f with it to its right", aw, ac, bw, bc)
	if aw < 20 || bw < 20 {
		t.Fatalf("the body of the seat is %d and %d dp across", aw, bw)
	}
	if bc-ac < 1.5 {
		t.Errorf("the body is %.2f dp nearer the pointer on its right than on its left, where it leans to it", bc-ac)
	}
}

// The states of a task, and rest and being awake, look different at a glance: a few thousand pixels differ between any two of them.
func TestTheStatesOfTheOrbitDifferAtAGlance(t *testing.T) {
	type shot struct {
		name string
		img  *image.RGBA
	}
	names := []string{"idle", "queued", "running", "project", "unuse", "done", "doneProject", "unuseDone", "noScope", "failed", "cancelled"}
	for _, dark := range []bool{false, true} {
		var shots []shot
		for _, name := range names {
			d := orbitShow(t, name, dark, false)
			d.tester.MoveTo(orbitNear)
			picture.OrbitPointAll(orbitNear.X, orbitNear.Y)
			d.elapse(1700 * time.Millisecond)
			shots = append(shots, shot{name + " awake", d.tester.Image()})
		}
		// The same idle picture at rest, which the awake one shows more of.
		rest := orbitShow(t, "idle", dark, false)
		rest.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
		shots = append(shots, shot{"idle at rest", rest.tester.Image()})
		restQueued := orbitShow(t, "queued", dark, false)
		restQueued.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
		shots = append(shots, shot{"queued at rest", restQueued.tester.Image()})
		// Two tasks that differ only in the scope that they act in differ by a ring or by a frame, which are thin: fewer pixels, and the
		// ring is as large as the picture.
		scopeOnly := func(a, b string) bool {
			pair := a + "|" + b
			return slices.Contains([]string{"running awake|project awake", "done awake|noScope awake", "doneProject awake|noScope awake", "done awake|doneProject awake"}, pair)
		}
		for i := range shots {
			for j := i + 1; j < len(shots); j++ {
				_, pixels := orbitDiff(shots[i].img, shots[j].img, orbitWhole, 24)
				t.Logf("dark=%v: %s and %s differ in %d pixels", dark, shots[i].name, shots[j].name, pixels)
				least := 1200
				if scopeOnly(shots[i].name, shots[j].name) {
					least = 700
				}
				if pixels < least {
					t.Errorf("dark=%v: %s and %s differ in %d pixels, too few to tell at a glance", dark, shots[i].name, shots[j].name, pixels)
				}
			}
		}
	}
}

// orbitCaused is how much of what moves between the pictures of the moments that with holds is the doing of a kind of detail that
// they have and the pictures of without do not: the sum, over each two pictures that follow one another, of what the pixels change
// by where the two of without do not change.
func orbitCaused(with, without []*image.RGBA) int64 {
	var sum int64
	for i := 0; i+1 < len(with); i++ {
		a, b, x, y := with[i], with[i+1], without[i], without[i+1]
		for row := orbitWhole.Min.Y; row < orbitWhole.Max.Y; row++ {
			for col := orbitWhole.Min.X; col < orbitWhole.Max.X; col++ {
				if x.RGBAAt(col, row) != y.RGBAAt(col, row) {
					continue
				}
				p, q := a.RGBAAt(col, row), b.RGBAAt(col, row)
				sum += int64(max(p.R, q.R)-min(p.R, q.R)) + int64(max(p.G, q.G)-min(p.G, q.G)) + int64(max(p.B, q.B)-min(p.B, q.B))
			}
		}
	}
	return sum
}

// orbitAdded is how much the pictures of with have that those of without do not: the sum of what their pixels differ by.
func orbitAdded(with, without []*image.RGBA) int64 {
	var sum int64
	for i := range with {
		added, _ := orbitDiff(with[i], without[i], orbitWhole, 0)
		sum += added
	}
	return sum
}

// The orbit has at least ten kinds of detail, and each of them is in the picture (leaving it out changes what is drawn) and moves
// on a phase of its own while the picture is awake (between the moments of a scene, which are not evenly apart, it changes pixels
// that the picture without it leaves as they were), in the scene that shows it. The light of the pointer on the ground moves with
// the pointer, which TestThePointerShapesWhatIsNearIt holds.
func TestTheOrbitHasTenKindsOfDetailThatMoveOnTheirOwn(t *testing.T) {
	if len(picture.OrbitKinds) < 10 {
		t.Fatalf("the orbit has %d kinds of detail, fewer than ten", len(picture.OrbitKinds))
	}
	bits := picture.OrbitKindBits()
	if len(bits) != len(picture.OrbitKinds) {
		t.Fatalf("%d names of kinds of detail and %d kinds", len(picture.OrbitKinds), len(bits))
	}
	for i, bit := range bits {
		if bit != 1<<i {
			t.Errorf("the kind %q is the bit %#x, not %#x", picture.OrbitKinds[i], bit, 1<<i)
		}
	}
	// The pointer is over the middle of the sky, and stays there.
	touch := func(name string) func(t *testing.T) []*image.RGBA {
		return func(t *testing.T) []*image.RGBA {
			d := orbitShow(t, name, false, false)
			d.tester.MoveTo(orbitNear)
			picture.OrbitPointAll(orbitNear.X, orbitNear.Y)
			d.elapse(1500 * time.Millisecond)
			ms := time.Millisecond
			return orbitShoot(d, 0, 230*ms, 610*ms, 970*ms, 1530*ms, 1790*ms)
		}
	}
	// A task that ends from the moment that it does: the trade of places, the flare, the bloom and the scope that spreads.
	event := func(from, to string) func(t *testing.T) []*image.RGBA {
		return func(t *testing.T) []*image.RGBA {
			pipeline := mui.NewSignalFunc(orbitState(t, from), nil)
			d := draw(t, 1280, 300, false, false, func(k kit.Ctx) {
				picture.Activity(k, func() picture.ActivitySpec { return orbitSpec(pipeline.Get()) })
			})
			d.elapse(2 * time.Second)
			pipeline.Set(orbitState(t, to))
			d.tester.Frame()
			ms := time.Millisecond
			return orbitShoot(d, 350*ms, 450*ms, 560*ms, 700*ms, 900*ms)
		}
	}
	scenes := map[string]func(t *testing.T) []*image.RGBA{
		"running":       touch("running"),
		"project":       touch("project"),
		"idle":          touch("idle"),
		"done":          touch("done"),
		"failed":        touch("failed"),
		"use":           event("running", "done"),
		"project event": event("project", "doneProject"),
	}
	home := map[string]string{
		"nebula": "running", "pointer": "running", "clouds": "running", "stars": "running", "glints": "running", "dust": "running", "rings": "running",
		"moons": "running", "beads": "running", "track": "running", "satellites": "running", "echoes": "running", "traveller": "running",
		"scope": "project event", "flare": "use", "bloom": "use", "halo": "running", "corona": "done", "seed": "idle",
	}
	const enough = 100
	moving := 0
	for _, kind := range picture.OrbitKinds {
		t.Run(kind, func(t *testing.T) {
			shoot := scenes[home[kind]]
			if shoot == nil {
				t.Fatalf("no scene shows %s", kind)
			}
			with := shoot(t)
			picture.OrbitLeaveOut(t, kind)
			without := shoot(t)
			added, caused := orbitAdded(with, without), orbitCaused(with, without)
			t.Logf("it adds %d to the pictures of its scene, and moves %d of them between the moments of it", added, caused)
			if added < enough {
				t.Errorf("%s adds only %d to the picture", kind, added)
			}
			if kind == "pointer" {
				return
			}
			if caused < enough {
				t.Errorf("%s moves only %d between the moments of its scene", kind, caused)
				return
			}
			moving++
		})
	}
	if moving < 10 {
		t.Errorf("%d kinds of detail move on a phase of their own, fewer than ten", moving)
	}
}

// The springs of the orbit are those of the toolkit's motion scheme, and nothing eases in a straight line.
func TestTheSpringsOfTheOrbitAreThoseOfTheMotionScheme(t *testing.T) {
	springs := picture.OrbitSprings()
	want := map[string]kit.Spring{
		"follow": kit.Expressive.SlowSpatial, "near": kit.Expressive.DefaultSpatial, "shock": kit.Expressive.SlowSpatial,
		"pop": kit.Expressive.FastSpatial, "cross": kit.Expressive.SlowSpatial, "reach": kit.Expressive.SlowSpatial,
		"gather": kit.Expressive.DefaultSpatial, "moon": kit.Expressive.SlowSpatial, "home": kit.Expressive.DefaultSpatial,
	}
	if len(springs) != len(want) {
		t.Errorf("the orbit has %d springs, and the test knows %d", len(springs), len(want))
	}
	for name, spring := range want {
		if springs[name] != spring {
			t.Errorf("the spring that moves %s is %+v, not %+v", name, springs[name], spring)
		}
	}
}

// The sky follows the pointer a little late and past it, how near the pointer is rises and falls with its coming and going, and a
// press that begins is noted with where it was: nothing of it moves where the picture is still.
func TestTheSkyFollowsThePointerAndLetsGo(t *testing.T) {
	rig := picture.NewOrbitSkyRig()
	rest := rig.Frame(false, false, false)
	if rest.FX != 200 || rest.FY != 150 || rest.Near != 0 {
		t.Fatalf("a sky that knows no pointer is at (%g, %g), %g near; the middle is (200, 150)", rest.FX, rest.FY, rest.Near)
	}
	rig.Point(350, 80)
	first := rig.Frame(false, true, false)
	if first.FX <= 200 || first.FX >= 350 || first.Near <= 0 || first.Near >= 1 {
		t.Errorf("after a frame the mass is at (%g, %g), %g near: it follows late", first.FX, first.FY, first.Near)
	}
	past := float32(0)
	var last picture.OrbitSkyReading
	for range 90 {
		last = rig.Frame(false, true, false)
		past = max(past, last.FX-350)
	}
	if past <= 0 || past > 0.12*150 {
		t.Errorf("the mass went %g past the pointer: it goes past it a little, which a spring that bounces does", past)
	}
	if math.Abs(float64(last.FX-350)) > 0.5 || math.Abs(float64(last.FY-80)) > 0.5 || last.Near < 0.99 {
		t.Errorf("a second and a half on the mass is at (%g, %g), %g near", last.FX, last.FY, last.Near)
	}
	// The pointer leaves.
	for range 90 {
		last = rig.Frame(false, false, false)
	}
	if last.Near > 0.01 {
		t.Errorf("a second and a half after the pointer left it is still %g near", last.Near)
	}
	// A press is noted once, with where it was, and a press that goes on is not a new one.
	rig.Frame(false, true, false)
	began := rig.Frame(false, true, true)
	if began.PressedAt.IsZero() || began.PressedAt != rig.Now() || began.PressX != last.FX && began.PressX == 0 {
		t.Errorf("a press that began is noted as %v at (%g, %g)", began.PressedAt, began.PressX, began.PressY)
	}
	again := rig.Frame(false, true, true)
	if again.PressedAt != began.PressedAt {
		t.Errorf("a press that goes on began again: %v, and it began at %v", again.PressedAt, began.PressedAt)
	}
	rig.Frame(false, true, false)
	third := rig.Frame(false, true, true)
	if !third.PressedAt.After(began.PressedAt) {
		t.Errorf("a second press is noted as at %v, and the first was at %v", third.PressedAt, began.PressedAt)
	}
	// Where the picture is still nothing is near, and the mass is at the pointer, at once; a press is not noted.
	stilled := rig.Frame(true, true, true)
	if stilled.Near != 0 || stilled.FX != 350 || stilled.FY != 80 {
		t.Errorf("a still picture has its mass at (%g, %g), %g near; the pointer is at (350, 80)", stilled.FX, stilled.FY, stilled.Near)
	}
	pressed := stilled.PressedAt
	rig.Frame(true, true, false)
	if after := rig.Frame(true, true, true); after.PressedAt != pressed {
		t.Errorf("a still picture noted a press at %v", after.PressedAt)
	}
}

// A sky lives as long as the clock of its picture, and no longer: the registry that finds it holds it weakly.
func TestTheSkiesAreLetGoOfWithTheirClocks(t *testing.T) {
	before := picture.OrbitSkies()
	for range 40 {
		picture.OrbitSkyFor(kit.NewAwake(kit.AwakeSpec{Tail: kit.DesktopTail}))
	}
	if picture.OrbitSkies() < before+1 {
		t.Fatalf("the skies are %d, and were %d before 40 more were made", picture.OrbitSkies(), before)
	}
	deadline := time.Now().Add(5 * time.Second)
	for picture.OrbitSkies() > before && time.Now().Before(deadline) {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	if picture.OrbitSkies() > before {
		t.Errorf("the skies are %d five seconds after their clocks went, and were %d before them", picture.OrbitSkies(), before)
	}
}

// trackOrbit takes only where the pointer moves of the element: it hears it, and the element is hovered as it was.
func TestTrackingTheOrbitTakesNothingFromTheElement(t *testing.T) {
	wake := kit.NewAwake(kit.AwakeSpec{Tail: kit.DesktopTail})
	hovered, pressed := false, false
	tester := newTester(t, func() {
		el := mui.Column().Style(s.Width(200), s.Height(100))
		el.OnHover(func(in bool) { hovered = in }).OnPress(func(down bool) { pressed = down })
		picture.TrackOrbit(el, wake)
		// An element of a clock that is not known tracks nothing, and does not fail.
		picture.TrackOrbit(mui.Column().Style(s.Width(10), s.Height(10)), nil)
	}, 400, 300)
	tester.Frame()
	tester.MoveTo(mui.Point{X: 50, Y: 40})
	tester.Frame()
	x, y, set := picture.OrbitPointerOf(wake)
	if !set || x != 50 || y != 40 {
		t.Errorf("the sky heard the pointer at (%g, %g), %v; it was at (50, 40)", x, y, set)
	}
	if !hovered {
		t.Errorf("the element was not hovered once the orbit tracked it")
	}
	tester.Press(mui.Point{X: 50, Y: 40}, 0)
	if !pressed {
		t.Errorf("the element was not pressed once the orbit tracked it")
	}
	tester.Release(mui.Point{X: 50, Y: 40})
}
