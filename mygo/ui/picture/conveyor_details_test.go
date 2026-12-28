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

// The conveyor is awake on touch, rich in small details, each on a beat of its own, and at rest the composition with nothing moving.
// These tests take the details one at a time (picture.OnlyConveyorDetail), which is the only way to tell what each does: the picture
// that has one detail is held against the picture of the same moment that has none, and what lies between is what the detail adds.

import (
	"image"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The window of these tests, with the pointer over the picture, and the first stages of an installation by their index in stages.
const (
	detailWidth, detailHeight = 600, 300
	stageResolve              = 0
	stageDownload             = 1
	stageVerify               = 2
	stageUnpack               = 3
	stageDone                 = 4
	stageFailed               = 5
)

var detailAt = mui.Point{X: 300, Y: 110}

// detailStage says in which stage of an installation each detail of the scene is seen, and whether it moves of itself while the
// picture is awake: the turn of the rollers follows the parcel, and the floor is still, so that the layer that they add is not asked
// to change.
var detailStage = map[string]struct {
	stage  int
	moving bool
	// from is the stage that the picture shows first, where what the detail draws is made by the change of the stage; -1 where it
	// shows the stage from the start.
	from int
}{
	"beam": {stageDownload, true, -1}, "floor": {stageDownload, false, -1}, "sheen": {stageDownload, true, -1},
	"rollers": {stageDownload, false, -1}, "decals": {stageDownload, true, -1}, "cogs": {stageDownload, true, -1},
	"lamps": {stageDownload, true, -1}, "cone": {stageDownload, true, -1}, "magnifier": {stageResolve, true, -1},
	"funnel": {stageDownload, true, -1}, "stamp": {stageVerify, true, -1}, "scan": {stageVerify, true, -1},
	"claw": {stageUnpack, true, -1}, "dust": {stageUnpack, true, -1}, "queue": {stageResolve, true, -1},
	"sparkles": {stageDone, true, -1}, "confetti": {stageDone, true, stageUnpack}, "smoke": {stageFailed, true, -1},
	"strike": {stageVerify, true, -1}, "ring": {stageDownload, true, -1}, "mascot": {stageDownload, true, -1},
}

// detailShots draws count pictures of the stage, every apart, in a window whose pointer is over the picture, with only the detail
// that is called only drawn ("none" draws none). A picture that comes from a stage shows it first, and is shown the stage after
// 600 ms.
func detailShots(t *testing.T, only string, stage, from, count int, every time.Duration) []*image.RGBA {
	t.Helper()
	picture.OnlyConveyorDetail(t, only)
	first := stage
	if from >= 0 {
		first = from
	}
	pipeline := mui.NewSignalFunc(stages[first].pipeline, nil)
	d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec { return conveyorSpec(pipeline.Get()) })
	})
	d.tester.MoveTo(detailAt)
	d.elapse(600 * time.Millisecond)
	if from >= 0 {
		pipeline.Set(stages[stage].pipeline)
		d.tester.Frame()
	}
	shots := make([]*image.RGBA, 0, count)
	for range count {
		d.elapse(every)
		shots = append(shots, d.tester.Image())
	}
	d.close()
	return shots
}

// pixelsApart counts the pixels of a and b whose colours are apart by more than by levels.
func pixelsApart(a, b *image.RGBA, by int) int {
	count := 0
	for p := 0; p+3 < len(a.Pix); p += 4 {
		for c := range 3 {
			if d := int(a.Pix[p+c]) - int(b.Pix[p+c]); d > by || d < -by {
				count++
				break
			}
		}
	}
	return count
}

// pixelsApartIn counts the pixels of a and b in r whose colours are apart by more than by levels.
func pixelsApartIn(a, b *image.RGBA, r image.Rectangle, by int) int {
	count := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := a.PixOffset(x, y)
			for c := range 3 {
				if d := int(a.Pix[p+c]) - int(b.Pix[p+c]); d > by || d < -by {
					count++
					break
				}
			}
		}
	}
	return count
}

// layerMoves counts, for each shot after the first, the pixels where what the detail adds to the picture has changed since the
// first: the difference of the picture that has it and the picture that has none, in this shot and in the first, by more than by
// levels. A detail that moves slowly has moved farther from the first shot than from the one before it.
func layerMoves(none, with []*image.RGBA, by int) []int {
	moves := make([]int, len(with)-1)
	for i := range moves {
		for p := 0; p+3 < len(with[0].Pix); p += 4 {
			for c := range 3 {
				before := int(with[0].Pix[p+c]) - int(none[0].Pix[p+c])
				after := int(with[i+1].Pix[p+c]) - int(none[i+1].Pix[p+c])
				if d := before - after; d > by || d < -by {
					moves[i]++
					break
				}
			}
		}
	}
	return moves
}

// What the details are, and that there are many: the scene does at least ten kinds of small things by itself or at a touch.
func TestTheConveyorHasManyKindsOfDetail(t *testing.T) {
	if got := len(picture.ConveyorDetails); got < 10 {
		t.Fatalf("the conveyor has %d kinds of detail, want 10 or more", got)
	}
	seen := map[string]bool{}
	for _, name := range picture.ConveyorDetails {
		if seen[name] {
			t.Errorf("the detail %q is listed twice", name)
		}
		seen[name] = true
	}
}

// Each kind of detail draws something that is its own, and the ones that move do so of themselves while the picture is awake, on a
// beat that the picture of the stage with no detail at all does not have.
func TestEachDetailOfTheConveyorDrawsAndMoves(t *testing.T) {
	const count = 20
	type group struct{ stage, from int }
	byStage := map[group][]string{}
	for name, where := range detailStage {
		byStage[group{where.stage, where.from}] = append(byStage[group{where.stage, where.from}], name)
	}
	for at, names := range byStage {
		none := detailShots(t, "none", at.stage, at.from, count, 130*time.Millisecond)
		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				with := detailShots(t, name, at.stage, at.from, count, 130*time.Millisecond)
				most := 0
				for i := range with {
					most = max(most, pixelsApart(none[i], with[i], 0))
				}
				moves := layerMoves(none, with, 2)
				moved := 0
				for _, changed := range moves {
					if changed >= 6 {
						moved++
					}
				}
				t.Logf("%s: adds %d pixels at most, and has moved from its first picture in %d of %d later ones (by %d pixels at most)",
					name, most, moved, count-1, slices.Max(moves))
				if most < 12 {
					t.Fatalf("the detail %q adds %d pixels to the picture of its stage, at most", name, most)
				}
				switch {
				case detailStage[name].moving && moved < 3:
					t.Errorf("the detail %q has moved in %d of %d pictures while the picture is awake, want 3 or more", name, moved, count-1)
				case !detailStage[name].moving && moved > 0:
					t.Errorf("the detail %q is a still one, and has moved in %d of %d pictures", name, moved, count-1)
				}
			})
		}
	}
}

// The pointer, which the events of the element tell the conveyor (watchPointer), lights what is near it, makes the helper look at
// it, leans the decals and the light: the picture of each detail is another where the pointer is elsewhere.
func TestThePointerLightsLooksAndLeansTheConveyor(t *testing.T) {
	for _, detail := range []string{"touch", "mascot", "decals", "beam"} {
		t.Run(detail, func(t *testing.T) {
			shot := func(x float32) *image.RGBA {
				picture.OnlyConveyorDetail(t, detail)
				spec := conveyorSpec(stages[stageDownload].pipeline)
				d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
				defer d.close()
				d.tester.MoveTo(detailAt)
				d.elapse(300 * time.Millisecond)
				picture.PointConveyorAt(x, 120, false)
				d.elapse(600 * time.Millisecond)
				return d.tester.Image()
			}
			if got := pixelsApart(shot(80), shot(520), 0); got == 0 {
				t.Errorf("the detail %q does not follow the pointer", detail)
			}
		})
	}
}

// The glints around the badge of the version that landed are on the side of it that is away from its tile: the badge is at the
// corner of the tile, and a glint below it on the side of the tile lies on the version that is written there, at rest as well.
func TestTheGlintsOfTheBadgeAreNotOnTheVersion(t *testing.T) {
	for _, size := range []float32{12, 16, 20, 26} {
		seen := map[[2]int]bool{}
		for i := range 4 {
			x, y := picture.Glint(i, 100, 100, size)
			if x < 100 && y > 100 {
				t.Errorf("glint %d of a badge of %g dp is at (%g, %g), below and to the left of the badge at (100, 100), on its tile", i, size, x, y)
			}
			if math.Hypot(float64(x-100), float64(y-100)) < float64(size)*0.6 {
				t.Errorf("glint %d of a badge of %g dp is at (%g, %g), on the badge at (100, 100)", i, size, x, y)
			}
			seen[[2]int{int(x / 4), int(y / 4)}] = true
		}
		if len(seen) < 4 {
			t.Errorf("the four glints of a badge of %g dp are at %d places, want 4", size, len(seen))
		}
	}
}

// The tiles of the shelf rise for the pointer that comes near them, on springs of their own, and settle back where they were when it
// goes: with every detail left out, so that only the tiles can answer, the shelf is another where the pointer is on it than where it
// is far away, and the same again once the pointer has gone and the picture rests.
func TestTheTilesOfTheShelfRiseForThePointer(t *testing.T) {
	shelf := image.Rect(500, 90, 600, 200)
	// shot is the picture with the pointer at `at` (nowhere for nil), which stays or goes, and the picture rests where it went.
	shot := func(at *mui.Point, leave bool) *image.RGBA {
		picture.OnlyConveyorDetail(t, "none")
		spec := conveyorSpec(stages[stageDone].pipeline)
		d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
		defer d.close()
		d.elapse(6 * time.Second)
		if at != nil {
			d.tester.MoveTo(*at)
			d.elapse(200 * time.Millisecond)
			picture.PointConveyorAt(at.X, at.Y, false)
			d.elapse(900 * time.Millisecond)
		}
		if leave {
			d.tester.MoveTo(mui.Point{X: -10, Y: -10})
			d.elapse(14 * time.Second)
		}
		return d.tester.Image()
	}
	far := mui.Point{X: 40, Y: 40}
	on := mui.Point{X: 550, Y: 140}
	apart := pixelsApartIn(shot(&far, false), shot(&on, false), shelf, 2)
	t.Logf("the shelf has %d pixels that are not where they are with the pointer far away", apart)
	if apart < 60 {
		t.Errorf("the shelf is the same with the pointer on it as far away: %d pixels apart, want 60 or more", apart)
	}
	if got := pixelsApartIn(shot(nil, true), shot(&on, true), image.Rect(0, 0, detailWidth, detailHeight), 0); got != 0 {
		t.Errorf("%d pixels of the picture are not where they were once the pointer that was on the shelf has gone and the picture rests", got)
	}
}

// A press makes a ring on the floor where it pressed, which goes out and is gone in the time it takes (pressTime), and the picture at
// rest has none.
func TestAPressMakesARingThatIsGone(t *testing.T) {
	run := func(only string) (ring, gone, rest *image.RGBA) {
		picture.OnlyConveyorDetail(t, only)
		spec := conveyorSpec(stages[stageDone].pipeline)
		d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
		defer d.close()
		d.elapse(5 * time.Second)
		d.tester.MoveTo(detailAt)
		d.elapse(300 * time.Millisecond)
		picture.PointConveyorAt(300, 200, false)
		d.elapse(100 * time.Millisecond)
		d.tester.PressButton(detailAt, 0, 1)
		picture.PointConveyorAt(300, 200, true)
		d.elapse(250 * time.Millisecond)
		ring = d.tester.Image()
		d.tester.ReleaseButton(detailAt, 0)
		d.tester.MoveTo(mui.Point{X: -10, Y: -10})
		d.elapse(6 * time.Second)
		gone = d.tester.Image()
		d.elapse(10 * time.Second)
		return ring, gone, d.tester.Image()
	}
	noneRing, noneGone, noneRest := run("none")
	ring, gone, rest := run("ripple")
	if got := pixelsApart(noneRing, ring, 0); got < 40 {
		t.Errorf("a press makes a ring of %d pixels, want 40 or more", got)
	}
	if got := pixelsApart(noneGone, gone, 0); got != 0 {
		t.Errorf("%d pixels of the ring are left 6 s after the press", got)
	}
	if got := pixelsApart(noneRest, rest, 0); got != 0 {
		t.Errorf("%d pixels of the ring are there at rest", got)
	}
}

// The events of the element tell the conveyor where the pointer is and when it pressed.
func TestTheEventsOfTheElementTellTheConveyorWhereThePointerIs(t *testing.T) {
	wake := kit.NewAwake(kit.AwakeSpec{})
	d := draw(t, 400, 300, false, false, func(k kit.Ctx) {
		el := mui.Column().Style(s.Width(s.Fill), s.Height(200))
		picture.WatchConveyorPointer(el, wake, time.Now)
	})
	if _, _, set, _, _, _ := picture.ConveyorLook(wake); set {
		t.Error("the conveyor knows where the pointer is before it came")
	}
	d.tester.MoveTo(mui.Point{X: 120, Y: 80})
	x, y, set, _, _, _ := picture.ConveyorLook(wake)
	if !set || x != 120 || y != 80 {
		t.Errorf("the pointer is at (120, 80) and the conveyor knows (%v, %v, %v)", x, y, set)
	}
	d.tester.PressButton(mui.Point{X: 150, Y: 60}, 0, 1)
	x, y, _, pressedAt, px, py := picture.ConveyorLook(wake)
	if pressedAt.IsZero() || px != 150 || py != 60 || x != 150 || y != 60 {
		t.Errorf("the press at (150, 60) is told as (%v, %v) at %v, the pointer at (%v, %v)", px, py, pressedAt, x, y)
	}
	if !wake.Awake(time.Now()) {
		t.Error("a press does not wake the picture")
	}
}

// What the conveyor remembers between its frames lives as long as its clock and holds neither the clock nor the window.
func TestTheStateOfAConveyorLivesAndDiesWithItsClock(t *testing.T) {
	flush := func() int {
		for range 4 {
			runtime.GC()
			time.Sleep(10 * time.Millisecond)
		}
		return picture.ConveyorStates()
	}
	before := flush()
	spec := conveyorSpec(stages[stageDownload].pipeline)
	d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
	d.elapse(500 * time.Millisecond)
	if got := picture.ConveyorStates(); got < 1 {
		t.Fatalf("%d conveyors are alive with the window open", got)
	}
	if picture.HoldsAFrame() {
		t.Fatal("a conveyor holds the painter of its last frame, which keeps its window alive")
	}
	d.close()
	d = nil
	for range 100 {
		if flush() <= before {
			return
		}
	}
	t.Errorf("%d conveyors are alive after the window was closed, %d were before", picture.ConveyorStates(), before)
}

// The end of an installation, whichever way the picture came to it, is the same picture: the parcel of a picture that took the
// stages one after the other, in the time that it takes, rests where that of a picture that was shown the end rests, and in the
// same attitude, with the same lamps and gears.
func TestTheConveyorEndsInTheSamePictureWhateverItShowedBefore(t *testing.T) {
	failed := stages[stageFailed].pipeline
	cancelled := scene.Pipeline{Ended: []scene.Parcel{parcel("cancelled", vfox.StageUnpacking, 1)}}
	ends := []struct {
		name string
		end  scene.Pipeline
	}{{"done", stages[stageDone].pipeline}, {"failed", failed}, {"cancelled", cancelled}}
	for _, end := range ends {
		t.Run(end.name, func(t *testing.T) {
			rest := func(route []scene.Pipeline) *image.RGBA {
				pipeline := mui.NewSignalFunc(route[0], nil)
				d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) {
					picture.Activity(k, func() picture.ActivitySpec { return conveyorSpec(pipeline.Get()) })
				})
				defer d.close()
				d.elapse(time.Second)
				for _, next := range route[1:] {
					pipeline.Set(next)
					d.tester.Frame()
					d.elapse(1500 * time.Millisecond)
				}
				d.tester.MoveTo(detailAt)
				d.elapse(time.Second)
				d.tester.MoveTo(mui.Point{X: -10, Y: -10})
				d.elapse(12 * time.Second)
				return d.tester.Image()
			}
			direct := rest([]scene.Pipeline{end.end})
			for _, route := range [][]scene.Pipeline{
				{stages[stageResolve].pipeline, stages[stageDownload].pipeline, stages[stageVerify].pipeline, stages[stageUnpack].pipeline, end.end},
				{stages[stageDownload].pipeline, end.end},
			} {
				if got := pixelsApart(direct, rest(route), 0); got != 0 {
					t.Errorf("%d pixels of the end depend on the stages that the picture showed before it", got)
				}
			}
		})
	}
}

// What is at rest is the same whatever touched it, in each of the ends of an installation and in each look: the pointer that came,
// pressed and went, the key and the wheel that touched it, and the time that passed.
func TestTheConveyorAtRestIsTheSameWhateverTouchedItInEveryEnd(t *testing.T) {
	cancelled := scene.Pipeline{Ended: []scene.Parcel{parcel("cancelled", vfox.StageUnpacking, 1)}}
	cases := []struct {
		name string
		end  scene.Pipeline
		dark bool
	}{
		{"done light", stages[stageDone].pipeline, false}, {"done dark", stages[stageDone].pipeline, true},
		{"failed light", stages[stageFailed].pipeline, false}, {"failed dark", stages[stageFailed].pipeline, true},
		{"cancelled light", cancelled, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rest := func(touch func(d *drawing)) *image.RGBA {
				spec := conveyorSpec(tc.end)
				d := draw(t, detailWidth, detailHeight, tc.dark, false, func(k kit.Ctx) { picture.Activity(k, spec) })
				defer d.close()
				touch(d)
				d.elapse(2 * (kit.EntranceBurst + kit.DesktopTail))
				return d.tester.Image()
			}
			quiet := rest(func(*drawing) {})
			touched := rest(func(d *drawing) {
				d.elapse(time.Second)
				d.tester.MoveTo(detailAt)
				picture.PointConveyorAt(140, 90, false)
				d.elapse(700 * time.Millisecond)
				picture.PointConveyorAt(380, 160, false)
				d.tester.PressButton(mui.Point{X: 380, Y: 160}, 0, 1)
				picture.PointConveyorAt(380, 160, true)
				d.elapse(500 * time.Millisecond)
				d.tester.ReleaseButton(mui.Point{X: 380, Y: 160}, 0)
				d.elapse(400 * time.Millisecond)
				d.tester.MoveTo(mui.Point{X: -10, Y: -10})
			})
			if got := pixelsApart(quiet, touched, 0); got != 0 {
				t.Errorf("%d pixels of the picture at rest depend on what touched it", got)
			}
		})
	}
}

// Each state of an installation reads at a glance: no two of them are one picture, nor nearly one.
func TestEachStateOfTheConveyorLooksOtherThanTheRest(t *testing.T) {
	queued := scene.Pipeline{Queue: []scene.Parcel{{Task: 3, Sdk: "nodejs", Version: "24.11.1", Status: "queued"}, {Task: 4, Sdk: "go", Version: "1.25.0", Status: "queued"}}}
	cancelled := scene.Pipeline{Ended: []scene.Parcel{parcel("cancelled", vfox.StageUnpacking, 1)}}
	states := []struct {
		name     string
		pipeline scene.Pipeline
	}{{"queued", queued}, {"cancelled", cancelled}}
	for _, stage := range stages {
		states = append(states, struct {
			name     string
			pipeline scene.Pipeline
		}{stage.name, stage.pipeline})
	}
	shots := make([]*image.RGBA, len(states))
	for i, state := range states {
		spec := conveyorSpec(state.pipeline)
		d := draw(t, detailWidth, detailHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
		d.elapse(2500 * time.Millisecond)
		shots[i] = d.tester.Image()
		d.close()
	}
	for i := range shots {
		for j := i + 1; j < len(shots); j++ {
			if got := pixelsApart(shots[i], shots[j], 12); got < 1500 {
				t.Errorf("%s and %s differ in %d pixels, want 1500 or more", states[i].name, states[j].name, got)
			}
		}
	}
}

// With less motion nothing moves: the picture is that of the stage, with no frame asked for.
func TestTheConveyorWithLessMotionAsksForNoFramesAndStandsStill(t *testing.T) {
	for _, stage := range []int{stageDownload, stageVerify, stageUnpack} {
		spec := conveyorSpec(stages[stage].pipeline)
		drawn := picture.Drawings(t)
		d := draw(t, detailWidth, detailHeight, false, true, func(k kit.Ctx) { picture.Activity(k, spec) })
		d.elapse(600 * time.Millisecond)
		first := d.tester.Image()
		before := drawn.Load()
		d.tester.MoveTo(detailAt)
		picture.PointConveyorAt(200, 100, false)
		d.elapse(5 * time.Second)
		if got := pixelsApart(first, d.tester.Image(), 0); got != 0 {
			t.Errorf("%s: %d pixels move with less motion", stages[stage].name, got)
		}
		if got := drawn.Load() - before; got > 2 {
			t.Errorf("%s: %d frames asked for in 5 s with less motion", stages[stage].name, got)
		}
		d.close()
	}
}
