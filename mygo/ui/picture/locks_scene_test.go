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

// The locks (locks.go and the files that follow it) as a person meets them: the picture of the migration of the installed versions to
// another folder, awake and at rest, with the pointer over it and with a press on it, in every state that a task of it has, and what
// a frame of it costs. What the awake clock asks of every picture (awake_test.go) is asked here of the locks in particular, and what
// only they have: the work that goes round while the task runs, the honesty of what they draw, and the kinds of detail that each
// show by themselves.
//
// The pointer is the pointer of the window: the events of the Tester reach the picture through picture.Activity, which has the locks
// watch their element, and nothing here tells the locks where it is.

import (
	"image"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The pictures that these tests look at: wide, as in a page of a window, and narrow, as on a phone.
const (
	lockWideWidth, lockWideHeight     = 1280, 300
	lockNarrowWidth, lockNarrowHeight = 360, 260
	// lockChips is how many dp from the top of the picture hold its chips: the words of the state, which a story does not need.
	lockChips = 40
)

// lockShown is a window with the locks, and what changes them.
type lockShown struct {
	*drawing
	pipeline *mui.Signal[scene.Pipeline]
	drawn    *atomic.Int64
}

// lockShow shows the locks of pipeline in a window of width by height dp, in the light theme or the dark, with the motion of the
// theme or less.
func lockShow(t *testing.T, width, height float32, dark, reduced bool, pipeline scene.Pipeline) *lockShown {
	t.Helper()
	s := &lockShown{pipeline: mui.NewSignalFunc(pipeline, nil), drawn: picture.Drawings(t)}
	s.drawing = draw(t, width, height, dark, reduced, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec { return lockSpec(s.pipeline.Get()) })
	})
	return s
}

// lockPoint puts the pointer at (x, y) of the picture.
func (s *lockShown) lockPoint(x, y float32) { s.tester.MoveTo(mui.Point{X: x, Y: y}) }

// lockPress presses the picture at (x, y), and lockRelease lets go of it.
func (s *lockShown) lockPress(x, y float32) {
	s.lockPoint(x, y)
	s.tester.Press(mui.Point{X: x, Y: y}, 0)
}

func (s *lockShown) lockRelease(x, y float32) { s.tester.Release(mui.Point{X: x, Y: y}) }

// lockPicture is the picture of the window now.
func (s *lockShown) lockPicture() *image.RGBA { return s.tester.Image() }

// lockPipelineOf is the pipeline of the state named: idle, queued, running, succeeded, failed or cancelled.
func lockPipelineOf(name string) scene.Pipeline {
	for _, state := range lockStates() {
		if state.name == name {
			return state.pipeline
		}
	}
	panic("no state of the locks is named " + name)
}

// lockDifference counts the pixels of the rectangle r in which a and b differ.
func lockDifference(a, b image.Image, r image.Rectangle) int {
	count := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}

// lockFar says that two levels of a colour are apart by more than a few: what a person sees, and not the edge of a shape that sits a
// hair's breadth elsewhere.
func lockFar(x, y uint32) bool {
	const levels = 8 << 8
	return x+levels < y || y+levels < x
}

// lockMarks counts the pixels of the rectangle r in which a and b differ by more than a few levels of a colour.
func lockMarks(a, b image.Image, r image.Rectangle) int {
	count := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if lockFar(r1, r2) || lockFar(g1, g2) || lockFar(b1, b2) {
				count++
			}
		}
	}
	return count
}

// lockMoved counts the pixels in which the picture a1, which became a2, moved and the picture b1, which became b2, did not: what
// the one has that the other has not, between two moments.
func lockMoved(a1, a2, b1, b2 image.Image) int {
	count := 0
	r := a1.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			ar1, ag1, ab1, _ := a1.At(x, y).RGBA()
			ar2, ag2, ab2, _ := a2.At(x, y).RGBA()
			br1, bg1, bb1, _ := b1.At(x, y).RGBA()
			br2, bg2, bb2, _ := b2.At(x, y).RGBA()
			if (lockFar(ar1, ar2) || lockFar(ag1, ag2) || lockFar(ab1, ab2)) && !lockFar(br1, br2) && !lockFar(bg1, bg2) && !lockFar(bb1, bb2) {
				count++
			}
		}
	}
	return count
}

// lockAround is the rectangle of radius r around (x, y).
func lockAround(x, y, r int) image.Rectangle { return image.Rect(x-r, y-r, x+r, y+r) }

// lockWhole is the whole picture but its chips, which the words of the state are in.
func lockWhole(width, height int) image.Rectangle { return image.Rect(0, lockChips, width, height) }

// lockRested is the time that a picture takes to come to rest after it was shown or touched.
const lockRested = 2 * (kit.EntranceBurst + kit.DesktopTail)

// lockSettled is the picture of the locks of pipeline after span of the time of the window, with the pointer as pointer says.
func lockSettled(t *testing.T, width, height float32, dark bool, pipeline scene.Pipeline, span time.Duration, pointer func(s *lockShown)) *image.RGBA {
	t.Helper()
	s := lockShow(t, width, height, dark, false, pipeline)
	defer s.close()
	s.elapse(span)
	if pointer != nil {
		pointer(s)
	}
	return s.lockPicture()
}

// The states of a task read differently, at rest and awake, light and dark, wide and narrow: a person tells them apart at a glance,
// by the story and not only by the words of the chips.
func TestTheLocksReadDifferentlyInEachState(t *testing.T) {
	sizes := []struct {
		name          string
		width, height float32
		// enough is how many pixels of the story (the picture but its chips) two states must differ in.
		enough int
	}{{"wide", lockWideWidth, lockWideHeight, 2000}, {"narrow", lockNarrowWidth, lockNarrowHeight, 1500}}
	for _, size := range sizes {
		for _, dark := range []bool{false, true} {
			for _, at := range []struct {
				name string
				span time.Duration
			}{{"awake", 2300 * time.Millisecond}, {"rest", lockRested}} {
				states := lockStates()
				var pictures []*image.RGBA
				for _, state := range states {
					span := at.span
					if state.name == "running" && at.name == "rest" {
						// A task that runs does not come to rest: it is looked at later, which is the same picture of its work.
						span = 3 * time.Second
					}
					pictures = append(pictures, lockSettled(t, size.width, size.height, dark, state.pipeline, span, nil))
				}
				least := 1 << 30
				for i := range states {
					for j := i + 1; j < len(states); j++ {
						story := lockDifference(pictures[i], pictures[j], lockWhole(int(size.width), int(size.height)))
						all := lockDifference(pictures[i], pictures[j], pictures[i].Bounds())
						least = min(least, story)
						if story < size.enough {
							t.Errorf("%s dark=%v %s: the locks of %s and %s differ in %d pixels of their story (%d of the whole), which a person does not tell apart", size.name, dark, at.name, states[i].name, states[j].name, story, all)
						}
					}
				}
				t.Logf("%s dark=%v %s: the two states that are most alike differ in %d pixels of their story", size.name, dark, at.name, least)
			}
		}
	}
}

// The cycle of the work is a function of the clock alone: it comes round each lap, each gate and each chamber has its turn in the lap,
// a gate is lowered only while a boat goes over it, a chamber fills only for the boat that is to enter it, the two boats are never
// in the one hop, and the boats go from the upper basin to the lower one and never back. It knows no progress, no percentage and no
// stage: nothing of the task but that it runs.
func TestTheCycleOfTheLocksIsOfTheClockAlone(t *testing.T) {
	for _, width := range []float32{lockWideWidth, lockNarrowWidth} {
		chambers, _, _, _, lap := picture.LockCycleAt(width, lockWideHeight, 0)
		if chambers < 2 {
			t.Fatalf("a flight of width %v has %d chambers, fewer than two", width, chambers)
		}
		var fills, opens []float32
		fills, opens = make([]float32, chambers), make([]float32, chambers+1)
		type sample struct {
			x     [2]float32
			alpha [2]float32
		}
		var last sample
		const step = 0.05
		for phase := 0.0; phase < 2*lap; phase += step {
			_, fill, open, boats, _ := picture.LockCycleAt(width, lockWideHeight, phase)
			_, again, reopen, rebooted, _ := picture.LockCycleAt(width, lockWideHeight, phase+lap)
			for i := range fill {
				if fill[i] < 0 || fill[i] > 1.0001 {
					t.Fatalf("width %v phase %v: chamber %d is %v full", width, phase, i+1, fill[i])
				}
				if d := fill[i] - again[i]; d > 1e-3 || d < -1e-3 {
					t.Errorf("width %v: the chamber %d is %v at %v and %v a lap later", width, i+1, fill[i], phase, again[i])
				}
				fills[i] = max(fills[i], fill[i])
			}
			for j := range open {
				if open[j] < 0 || open[j] > 1.0001 {
					t.Fatalf("width %v phase %v: gate %d is %v lowered", width, phase, j, open[j])
				}
				if d := open[j] - reopen[j]; d > 1e-3 || d < -1e-3 {
					t.Errorf("width %v: the gate %d is %v at %v and %v a lap later", width, j, open[j], phase, reopen[j])
				}
				opens[j] = max(opens[j], open[j])
				// A gate that is lowered is lowered for a boat that goes over it.
				if open[j] > 0.5 {
					over := false
					for _, b := range boats {
						over = over || (b.From == j && b.To == j+1 && b.Alpha > 0.9)
					}
					if !over {
						t.Errorf("width %v phase %v: gate %d is lowered with no boat to go over it", width, phase, j)
					}
				}
			}
			for i := range fill {
				if fill[i] > 0.02 {
					entered := false
					for _, b := range boats {
						entered = entered || b.To == i+1
					}
					if !entered {
						t.Errorf("width %v phase %v: chamber %d fills for no boat", width, phase, i+1)
					}
				}
			}
			if boats[0].To == boats[1].To && boats[0].To != 0 {
				t.Errorf("width %v phase %v: both boats are in the hop to the water %d", width, phase, boats[0].To)
			}
			if d := boats[0].X - rebooted[0].X; d > 1e-2 || d < -1e-2 {
				t.Errorf("width %v: the first boat is at %v at %v and at %v a lap later", width, boats[0].X, phase, rebooted[0].X)
			}
			for b := range boats {
				if last.alpha[b] > 0.5 && boats[b].Alpha > 0.5 && boats[b].X+0.01 < last.x[b] {
					t.Errorf("width %v phase %v: boat %d went back from %v to %v", width, phase, b, last.x[b], boats[b].X)
				}
				last.x[b], last.alpha[b] = boats[b].X, boats[b].Alpha
			}
		}
		for i, m := range fills {
			if m < 0.95 {
				t.Errorf("width %v: chamber %d never filled in a lap (%v)", width, i+1, m)
			}
		}
		for j, m := range opens {
			if m < 0.95 {
				t.Errorf("width %v: gate %d was never lowered in a lap (%v)", width, j, m)
			}
		}
	}
}

// What goes round while the task runs does not stop and does not claim: a frame of the work differs from the one before it as long
// as the task runs, and where the task ends the picture shows the end and comes to rest, the same picture as that of a task that ended
// before the window was shown.
func TestTheWorkOfTheLocksGoesRoundWhileTheTaskRunsAndEndsAtRest(t *testing.T) {
	s := lockShow(t, lockWideWidth, lockWideHeight, false, false, lockPipelineOf("running"))
	s.elapse(time.Second)
	previous := s.lockPicture()
	least := 1 << 30
	still := 0
	for range 60 {
		s.elapse(400 * time.Millisecond)
		now := s.lockPicture()
		n := lockDifference(previous, now, lockWhole(lockWideWidth, lockWideHeight))
		least = min(least, n)
		if n < 150 {
			still++
		}
		previous = now
	}
	t.Logf("while the task runs, two frames 0.4 s apart differ in at least %d pixels", least)
	if still != 0 {
		t.Errorf("the work of the locks stood still in %d of 60 steps of 0.4 s, though the task runs", still)
	}
	if got := frames(s.drawing, s.drawn, 2*time.Second); got < 60 {
		t.Errorf("the locks drew %d frames in 2 s while the task runs, which keeps no picture awake", got)
	}
	for _, name := range []string{"succeeded", "failed", "cancelled"} {
		s.pipeline.Set(lockPipelineOf(name))
		s.elapse(lockRested + 2*time.Second)
		after := s.lockPicture()
		fresh := lockSettled(t, lockWideWidth, lockWideHeight, false, lockPipelineOf(name), lockRested+2*time.Second, nil)
		if n := lockDifference(after, fresh, after.Bounds()); n != 0 {
			t.Errorf("a task that ran and %s rests in a picture that differs in %d pixels from that of a task that ended before the window was shown", name, n)
		}
		if got := frames(s.drawing, s.drawn, 5*time.Second); got != 0 {
			t.Errorf("the locks drew %d frames in 5 s after the task %s and the tail was over", got, name)
		}
		s.pipeline.Set(lockPipelineOf("running"))
		s.elapse(3 * time.Second)
	}
	s.close()
}

// Two tasks that differ in a field that the locks draw are drawn differently, and two that differ in what they do not draw are drawn
// the same, exactly: the picture says what the task says (its target, its status and its error) and nothing that it does not.
func TestTheLocksDrawWhatTheTaskSaysAndNothingElse(t *testing.T) {
	// The picture of a task that ended, some time after: what it says in the end.
	ended := func(edit func(p *scene.Parcel), status string) *image.RGBA {
		p := lockMigration(9, status)
		edit(&p)
		return lockSettled(t, lockNarrowWidth, lockNarrowHeight, false, scene.Pipeline{Ended: []scene.Parcel{p}}, lockRested, nil)
	}
	same := func(edit func(p *scene.Parcel)) *image.RGBA { return ended(edit, scene.StatusFailed) }
	base := same(func(*scene.Parcel) {})
	drawn := []struct {
		name string
		edit func(p *scene.Parcel)
	}{
		{"the target", func(p *scene.Parcel) { p.Target = "/mnt/disk/sdks" }},
		{"the error", func(p *scene.Parcel) { p.Error = "vfox: no space left on device" }},
		{"no target", func(p *scene.Parcel) { p.Target = "" }},
		{"no error", func(p *scene.Parcel) { p.Error = "" }},
	}
	for _, field := range drawn {
		if n := lockDifference(base, same(field.edit), base.Bounds()); n < 30 {
			t.Errorf("the locks of a task that differs in %s differ in %d pixels: it is not drawn", field.name, n)
		}
	}
	// A task of another status is of another picture, and a status that the locks have no story of does not take one over.
	if n := lockDifference(ended(func(*scene.Parcel) {}, scene.StatusSucceeded), base, base.Bounds()); n < 2000 {
		t.Errorf("a task that succeeded and one that failed differ in %d pixels", n)
	}
	undrawn := []struct {
		name string
		edit func(p *scene.Parcel)
	}{
		{"the line", func(p *scene.Parcel) { p.Line = "Moved 3 of 7 versions" }},
		{"the environment", func(p *scene.Parcel) { p.Environment = "remote" }},
		{"the operation", func(p *scene.Parcel) { p.Operation = "move" }},
		{"the sdk", func(p *scene.Parcel) { p.Sdk = "nodejs" }},
		{"the version", func(p *scene.Parcel) { p.Version = "22.1.0" }},
		{"the stage", func(p *scene.Parcel) { p.Stage = "unpack" }},
		{"the progress", func(p *scene.Parcel) { half := 0.5; p.Progress = &half }},
		{"the number of the task", func(p *scene.Parcel) { p.Task = 77 }},
	}
	for _, field := range undrawn {
		for _, status := range []string{scene.StatusFailed, scene.StatusSucceeded} {
			want := ended(func(*scene.Parcel) {}, status)
			if n := lockDifference(want, ended(field.edit, status), want.Bounds()); n != 0 {
				t.Errorf("%s: a task that differs in %s is drawn in %d other pixels: the locks draw what the task does not say", status, field.name, n)
			}
		}
	}
	// A task that runs says nothing of how far it is: whatever Progress and Stage it gives, the work is that of the clock.
	run := func(edit func(p *scene.Parcel)) *image.RGBA {
		p := lockMigration(9, scene.StatusRunning)
		edit(&p)
		return lockSettled(t, lockNarrowWidth, lockNarrowHeight, false, scene.Pipeline{Current: &p}, 2500*time.Millisecond, nil)
	}
	reference := run(func(*scene.Parcel) {})
	for _, progress := range []float64{0, 0.3, 0.9} {
		got := run(func(p *scene.Parcel) { p.Progress = &progress; p.Stage = "move"; p.Line = "Moving golang 1.23.0" })
		if n := lockDifference(reference, got, reference.Bounds()); n != 0 {
			t.Errorf("a task that gives %v of progress is drawn in %d other pixels: the locks claim how far it is", progress, n)
		}
	}
	// What the task says is shortened and never wrapped: a target as long as a path can be does not leave the picture at its edge.
	long := lockMigration(9, scene.StatusFailed)
	long.Target = "/srv/storage/volumes/projects/toolchains/versions-of-the-development-kits/shared"
	fits := lockSettled(t, lockNarrowWidth, lockNarrowHeight, false, scene.Pipeline{Ended: []scene.Parcel{long}}, lockRested, nil)
	long.Target = ""
	none := lockSettled(t, lockNarrowWidth, lockNarrowHeight, false, scene.Pipeline{Ended: []scene.Parcel{long}}, lockRested, nil)
	if n := lockDifference(fits, none, image.Rect(lockNarrowWidth-6, 0, lockNarrowWidth, lockNarrowHeight)); n != 0 {
		t.Errorf("a target as long as a path is drawn in %d pixels of the 6 dp at the edge of the picture", n)
	}
	if n := lockDifference(fits, none, fits.Bounds()); n < 100 {
		t.Errorf("a target as long as a path is drawn in %d pixels, which is none", n)
	}
}

// lockHome is the scene in which a kind of detail is looked for: the state of the task, the theme, how wide the picture is and
// where the pointer is (the sky over the picture where it is not near anything).
type lockHome struct {
	state  string
	dark   bool
	narrow bool
	point  *mui.Point
}

var lockSky = &mui.Point{X: 640, Y: 55}

// lockHomes are the scenes of the kinds of detail: day, with the work that goes round, but for those that need the night, an end, a
// boat that lies, or the pointer.
var lockHomes = map[string]lockHome{
	"star":   {state: "running", dark: true, point: lockSky},
	"flag":   {state: "succeeded", point: lockSky},
	"rope":   {state: "idle", point: lockSky},
	"lamp":   {state: "queued", dark: true, point: lockSky},
	"wisp":   {state: "running", point: &mui.Point{X: 700, Y: 190}},
	"mote":   {state: "running", dark: true, point: lockSky},
	"duck":   {state: "running", point: lockSky},
	"drip":   {state: "running", point: lockSky},
	"lily":   {state: "running", point: lockSky},
	"iron":   {state: "running", point: lockSky},
	"mirror": {state: "running", point: lockSky},
}

// lockShoot shoots the home of a kind at two moments of its clock, 0.5 s apart.
func lockShoot(t *testing.T, home lockHome) [2]*image.RGBA {
	t.Helper()
	width, height := float32(lockWideWidth), float32(lockWideHeight)
	if home.narrow {
		width, height = lockNarrowWidth, lockNarrowHeight
	}
	s := lockShow(t, width, height, home.dark, false, lockPipelineOf(home.state))
	defer s.close()
	pointer := lockSky
	if home.point != nil {
		pointer = home.point
	}
	s.lockPoint(pointer.X, pointer.Y)
	s.elapse(2600 * time.Millisecond)
	first := s.lockPicture()
	s.elapse(500 * time.Millisecond)
	return [2]*image.RGBA{first, s.lockPicture()}
}

// The locks have at least ten kinds of detail, and each of them is in the picture (leaving it out alone changes what is drawn, in the
// scene that shows it) and moves on a phase of its own while the picture is awake (between two moments it changes pixels that the
// picture without it leaves as they were), but for the stones that the walls are made of and the ladders that are set in them,
// which stand.
func TestTheLocksHaveManyKindsOfDetailThatEachShowOnTheirOwn(t *testing.T) {
	if len(picture.LockKinds) < 10 {
		t.Fatalf("the locks have %d kinds of detail, fewer than ten", len(picture.LockKinds))
	}
	bits := picture.LockKindBits()
	if len(bits) != len(picture.LockKinds) {
		t.Fatalf("%d names of kinds of detail and %d kinds", len(picture.LockKinds), len(bits))
	}
	for i, bit := range bits {
		if bit != 1<<i {
			t.Errorf("the kind %q is the bit %#x, not %#x", picture.LockKinds[i], bit, 1<<i)
		}
	}
	standing := []string{"moss", "iron"}
	const enough = 40
	for _, kind := range picture.LockKinds {
		t.Run(kind, func(t *testing.T) {
			home, ok := lockHomes[kind]
			if !ok {
				home = lockHome{state: "running"}
			}
			with := lockShoot(t, home)
			picture.LockLeaveOut(t, kind)
			without := lockShoot(t, home)
			added := (lockMarks(with[0], without[0], with[0].Bounds()) + lockMarks(with[1], without[1], with[1].Bounds())) / 2
			caused := lockMoved(with[0], with[1], without[0], without[1])
			t.Logf("it adds %d to the picture of its scene, and moves %d of them between the moments of it", added, caused)
			if added < enough {
				t.Errorf("%s adds only %d pixels to the picture", kind, added)
			}
			if !slices.Contains(standing, kind) && caused < enough/2 {
				t.Errorf("%s moves only %d pixels between two moments of the awake clock", kind, caused)
			}
		})
	}
}

// What moves by itself moves in each part of the picture, with a phase of its own: the sky, the water of each body, the boat, the
// reeds and the birds each change as the clock goes on.
func TestEveryPartOfTheLocksMovesWhileTheTaskRuns(t *testing.T) {
	coping, floor := picture.LockWaterline(lockWideWidth, lockWideHeight)
	for _, dark := range []bool{false, true} {
		s := lockShow(t, lockWideWidth, lockWideHeight, dark, false, lockPipelineOf("running"))
		s.elapse(3 * time.Second)
		s.lockPoint(640, 55)
		s.elapse(100 * time.Millisecond)
		first := s.lockPicture()
		s.elapse(1300 * time.Millisecond)
		second := s.lockPicture()
		s.close()
		parts := []struct {
			name string
			area image.Rectangle
		}{
			{"the sky", image.Rect(300, 30, 1200, int(coping)-50)},
			{"the water of the upper basin", image.Rect(5, int(coping)+20, 200, int(floor)-5)},
			{"the water of the first chamber", image.Rect(260, int(coping)+20, 440, int(floor)-5)},
			{"the water of the last chamber", image.Rect(780, int(coping)+20, 960, int(floor)-5)},
			{"the water of the lower basin", image.Rect(1090, int(coping)+20, 1275, int(floor)-5)},
			{"the wall", image.Rect(300, int(coping)+4, 440, int(coping)+30)},
			{"the bank", image.Rect(300, int(coping)-30, 1200, int(coping))},
		}
		for _, part := range parts {
			if n := lockDifference(first, second, part.area); n == 0 {
				t.Errorf("dark=%v: %s did not move in 1.3 s while the task ran", dark, part.name)
			}
		}
	}
}

// The pointer moves what is near it, and the whole picture answers it by a share that a person sees: the reeds lean away from it, the
// lamps near it shine, the birds hop, the hills lean with it, and the water rings. Where it is the picture is not the picture that it
// is without it, at the same moment, in many more than a few pixels.
func TestThePointerShapesWhatIsNearIt(t *testing.T) {
	reeds, birds, lamps := picture.LockPlaces(lockWideWidth, lockWideHeight)
	at := func(x, y float32) func(s *lockShown) {
		return func(s *lockShown) {
			s.lockPoint(x, y)
			s.elapse(900 * time.Millisecond)
		}
	}
	state := lockPipelineOf("idle")
	settle := func(point func(s *lockShown)) *image.RGBA {
		return lockSettled(t, lockWideWidth, lockWideHeight, false, state, 1200*time.Millisecond, point)
	}
	// The reeds: the pointer on one side of them and on the other lean them one way and the other.
	reed := reeds[3]
	left, right := settle(at(reed.X-26, reed.Y)), settle(at(reed.X+26, reed.Y))
	if n := lockMarks(left, right, lockAround(int(reed.X), int(reed.Y), 36)); n < 40 {
		t.Errorf("the pointer on the left and on the right of a clump of reeds changed %d pixels around it: the reeds do not lean away", n)
	}
	// The lamps: the pointer at a lamp and far from it.
	lamp := lamps[1]
	near, far := settle(at(lamp.X, lamp.Y-2)), settle(at(lamp.X+330, 30))
	if n := lockMarks(near, far, lockAround(int(lamp.X), int(lamp.Y), 24)); n < 30 {
		t.Errorf("the lamp that the pointer is at differs from the lamp that it is far from in %d pixels: it does not shine", n)
	}
	// The birds: the pointer at one hops it, and it comes down again.
	bird := birds[2]
	by, away := settle(at(bird.X+10, bird.Y-6)), settle(at(bird.X+330, 30))
	if n := lockMarks(by, away, lockAround(int(bird.X), int(bird.Y), 22)); n < 15 {
		t.Errorf("the pointer next to a bird changed %d pixels around it: the bird does not hop", n)
	}
	// The hills lean with the pointer: it at the left and at the right of the picture shifts the far hills and the clouds.
	coping, _ := picture.LockWaterline(lockWideWidth, lockWideHeight)
	west, east := settle(at(100, 70)), settle(at(1180, 70))
	if n := lockMarks(west, east, image.Rect(0, 46, lockWideWidth, int(coping)-30)); n < 400 {
		t.Errorf("the pointer at the left and at the right of the sky shifted %d pixels of it: the hills do not lean with it", n)
	}
}

// The pointer changes a share of the picture that a person sees, and a press more: a ripple, a splash, the shock that goes through the
// chambers and the lean of everything near. The pictures are those of one moment, with the pointer where it says and in no other
// way.
func TestTheTouchOfThePointerIsSeenAndAPressMore(t *testing.T) {
	whole := image.Rect(0, 0, lockWideWidth, lockWideHeight).Size()
	area := whole.X * whole.Y
	coping, floor := picture.LockWaterline(lockWideWidth, lockWideHeight)
	water := float32(coping+floor) / 2
	for _, dark := range []bool{false, true} {
		for _, state := range []string{"idle", "running", "succeeded"} {
			quiet := lockShow(t, lockWideWidth, lockWideHeight, dark, false, lockPipelineOf(state))
			quiet.elapse(2500 * time.Millisecond)
			quiet.lockPoint(-10, -10)
			quiet.elapse(900 * time.Millisecond)
			base := quiet.lockPicture()
			quiet.close()

			hover := lockShow(t, lockWideWidth, lockWideHeight, dark, false, lockPipelineOf(state))
			hover.elapse(2500 * time.Millisecond)
			hover.lockPoint(300, water)
			hover.elapse(300 * time.Millisecond)
			hover.lockPoint(520, water)
			hover.elapse(300 * time.Millisecond)
			hover.lockPoint(700, water)
			hover.elapse(300 * time.Millisecond)
			touched := hover.lockPicture()
			hover.close()

			press := lockShow(t, lockWideWidth, lockWideHeight, dark, false, lockPipelineOf(state))
			press.elapse(2500 * time.Millisecond)
			press.lockPoint(700, water)
			press.elapse(300 * time.Millisecond)
			press.lockPress(700, water)
			press.elapse(130 * time.Millisecond)
			pressed := press.lockPicture()
			press.lockRelease(700, water)
			press.close()

			hovered := lockMarks(base, touched, image.Rect(0, 0, lockWideWidth, lockWideHeight))
			knocked := lockMarks(touched, pressed, image.Rect(0, 0, lockWideWidth, lockWideHeight))
			t.Logf("dark=%v %s: the pointer changes %.2f%% of the picture, and a press on it %.2f%% more", dark, state, 100*float64(hovered)/float64(area), 100*float64(knocked)/float64(area))
			if share := 100 * float64(hovered) / float64(area); share < 2.5 {
				t.Errorf("dark=%v %s: the pointer that crossed the picture changes %.2f%% of it, which a person hardly sees", dark, state, share)
			}
			if share := 100 * float64(knocked) / float64(area); share < 1.5 {
				t.Errorf("dark=%v %s: a press changes %.2f%% of the picture that the pointer over it did not, which is no splash", dark, state, share)
			}
		}
	}
}

// lockAlone waits until the pictures of the locks that earlier tests left have been let go of, so that what the memories of the locks
// say (LockUnrest) is said of the picture that the test shows alone.
func lockAlone(t *testing.T) {
	t.Helper()
	for range 100 {
		runtime.GC()
		if picture.LockMemories() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Skip("the pictures of the locks of the tests before this one are still held by something, which a test of what one picture remembers cannot do without")
}

// The pointer makes the water ring where it passes and the fish and the ducks flee, and a press splashes: the rings, the splash and the
// springs that were moved all die away within the life of a ripple, and leave nothing.
func TestWhatTheTouchMovedComesBackAndLeavesNoMark(t *testing.T) {
	_, floor := picture.LockWaterline(lockWideWidth, lockWideHeight)
	run := func(press bool) (rings, springs int) {
		lockAlone(t)
		s := lockShow(t, lockWideWidth, lockWideHeight, false, false, lockPipelineOf("idle"))
		defer s.close()
		s.elapse(3 * time.Second)
		s.lockPoint(60, 40)
		s.elapse(200 * time.Millisecond)
		s.lockPoint(350, floor-40)
		s.elapse(300 * time.Millisecond)
		s.lockPoint(440, floor-40)
		s.elapse(150 * time.Millisecond)
		if press {
			s.lockPress(440, floor-40)
			s.elapse(100 * time.Millisecond)
		}
		springs, rings = picture.LockUnrest()
		if press {
			s.lockRelease(440, floor-40)
		}
		s.lockPoint(-10, -10)
		// It goes on its way, and the rings spread, fade and are gone within the life of a ripple, with the fish that fled back.
		s.elapse(4 * time.Second)
		if springs, drops := picture.LockUnrest(); springs != 0 || drops != 0 {
			t.Errorf("press=%v: %d springs and %d ripples of the locks were still on their way 4 s after the pointer left", press, springs, drops)
		}
		return rings, springs
	}
	rings, springs := run(false)
	if rings < 1 || springs < 1 {
		t.Errorf("the pointer in the water made %d ripples and moved %d springs, which are 1 or more of each", rings, springs)
	}
	ringsPressed, springsPressed := run(true)
	if ringsPressed <= rings || springsPressed <= springs {
		t.Errorf("a press made %d ripples and moved %d springs, no more than the pointer without it (%d, %d)", ringsPressed, springsPressed, rings, springs)
	}
}

// The locks that were touched are, once they rest, those that nothing touched, whatever the pointer did to them and wherever it was:
// in each state that rests.
func TestTheLocksAtRestAreTheSameWhateverTheyWereDone(t *testing.T) {
	for _, state := range []string{"idle", "queued", "succeeded", "failed", "cancelled"} {
		for _, dark := range []bool{false, true} {
			quiet := lockSettled(t, lockWideWidth, lockWideHeight, dark, lockPipelineOf(state), lockRested, nil)
			played := lockSettled(t, lockWideWidth, lockWideHeight, dark, lockPipelineOf(state), 0, func(s *lockShown) {
				s.elapse(time.Second)
				for i := range 12 {
					s.lockPoint(float32(60+i*100), float32(60+(i%4)*60))
					s.elapse(150 * time.Millisecond)
				}
				s.lockPress(600, 200)
				s.elapse(200 * time.Millisecond)
				s.lockRelease(600, 200)
				s.lockPress(100, 230)
				s.elapse(200 * time.Millisecond)
				s.lockRelease(100, 230)
				s.tester.MoveTo(outside)
				s.elapse(lockRested)
			})
			if n := lockDifference(quiet, played, quiet.Bounds()); n != 0 {
				t.Errorf("%s dark=%v: %d pixels of the locks at rest depend on what was done to them", state, dark, n)
			}
		}
	}
}

// The locks ask for no frame once the tail of what touched them is over, however they were touched, in every state that rests; and
// with less motion they ask for none and do not move, in every state.
func TestTheLocksDrawNothingAfterTheTail(t *testing.T) {
	for _, state := range []string{"idle", "queued", "succeeded", "failed", "cancelled"} {
		s := lockShow(t, lockWideWidth, lockWideHeight, false, false, lockPipelineOf(state))
		s.elapse(kit.EntranceBurst + kit.DesktopTail + slack)
		for i := range 6 {
			s.lockPoint(float32(100+i*200), 200)
			s.elapse(300 * time.Millisecond)
		}
		s.lockPress(700, 210)
		s.elapse(300 * time.Millisecond)
		s.lockRelease(700, 210)
		s.tester.MoveTo(outside)
		s.elapse(kit.DesktopTail + slack)
		if got := frames(s.drawing, s.drawn, 10*time.Second); got != 0 {
			t.Errorf("%s: the locks drew %d frames in 10 s after the tail of a pointer that played with them", state, got)
		}
		s.close()
	}
	for _, state := range []string{"idle", "running", "succeeded", "failed", "cancelled"} {
		still := lockShow(t, lockWideWidth, lockWideHeight, false, true, lockPipelineOf(state))
		still.elapse(time.Second)
		still.lockPoint(300, 200)
		first := still.lockPicture()
		still.elapse(2 * time.Second)
		if n := lockDifference(first, still.lockPicture(), first.Bounds()); n != 0 {
			t.Errorf("%s: the locks moved %d pixels with less motion", state, n)
		}
		still.close()
	}
}

// What the locks remember is made for the picture and let go of with it: a picture that is closed leaves nothing behind, and a
// window of many pictures keeps one memory for each.
func TestTheMemoryOfTheLocksIsLetGoOfWithThePicture(t *testing.T) {
	collected := func(want int) int {
		for range 50 {
			runtime.GC()
			if picture.LockMemories() <= want {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return picture.LockMemories()
	}
	base := collected(0)
	for range 4 {
		func() {
			s := lockShow(t, lockNarrowWidth, lockNarrowHeight, false, false, lockPipelineOf("running"))
			s.elapse(300 * time.Millisecond)
			if got := picture.LockMemories(); got < base+1 {
				t.Errorf("a picture of the locks that draws has %d memories of the locks, which is none of its own", got)
			}
			s.close()
		}()
	}
	if got := collected(base); got > base+1 {
		t.Errorf("4 pictures of the locks that were closed left %d memories behind", got-base)
	}
}

// A frame of the locks costs what the budgets say while the task runs and the pointer plays with them, at 1280 by 800 on the
// software renderer.
func TestTheLocksPlayedWithStayWithinTheBudgets(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			var got held
			for attempt := range attempts {
				median, p95, empty := lockPlayedCost(t, dark)
				got = held{median, p95, budgetOf(medianBudget, empty), budgetOf(p95Budget, empty), empty}
				if got.within() {
					break
				}
				t.Logf("attempt %d: median %v, 95th percentile %v: a busy processor, tried again", attempt+1, median, p95)
			}
			t.Logf("%s: a frame of the locks that the pointer plays with costs %v at the median and %v at the 95th percentile (the empty window takes %v, so that the budgets are %v and %v)",
				name, got.median, got.p95, got.empty, got.medianBudget, got.p95Budget)
			if got.median > got.medianBudget {
				t.Errorf("a frame costs %v at the median, more than the %v of the budget", got.median, got.medianBudget)
			}
			if got.p95 > got.p95Budget {
				t.Errorf("a frame costs %v at the 95th percentile, more than the %v of the budget", got.p95, got.p95Budget)
			}
		})
	}
}

// lockPlayedCost is what the frames of the locks cost the software renderer while a task runs and the pointer crosses the picture
// and presses it, and what the renderer takes to paint a window that holds nothing.
func lockPlayedCost(t *testing.T, dark bool) (median, p95, empty time.Duration) {
	t.Helper()
	timedFrames(t)
	drawn := picture.TimedDrawings(t)
	d := lockShow(t, budgetWidth, budgetHeight, dark, false, lockPipelineOf("running"))
	d.elapse(time.Second)
	empty = emptyWindow(t, dark)
	var found []time.Duration
	for i := 0; len(found) < measured; i++ {
		if i > 8*measured {
			t.Fatalf("the locks drew %d frames in %d", len(found), i)
		}
		phase := float32(i) / 40
		d.lockPoint(100+float32(i%90)*12, 40+float32((i/3)%7)*40+phase)
		if i%45 == 20 {
			d.lockPress(300+float32(i%30)*20, 180)
			d.lockRelease(300+float32(i%30)*20, 180)
		}
		before := len(drawn())
		d.tester.Frame()
		times := drawn()
		if len(times) == before {
			continue
		}
		start := time.Now()
		d.tester.Image()
		found = append(found, times[len(times)-1]+max(time.Since(start)-empty, 0))
	}
	return percentile(found, 0.5), percentile(found, 0.95), empty
}

// A frame of the locks allocates the same objects whatever the pointer does: its springs, its ripples and its birds are fixed in
// size, and a press makes no object of its own.
func TestWhatAnswersTheTouchInTheLocksAllocatesNothing(t *testing.T) {
	counts := func(play bool) uint64 {
		allocated := picture.AllocatedDrawings(t)
		s := lockShow(t, lockWideWidth, lockWideHeight, false, false, lockPipelineOf("running"))
		defer s.close()
		s.elapse(2 * time.Second)
		var most uint64
		before := len(allocated())
		for i := range 60 {
			if play {
				s.lockPoint(float32(100+(i*37)%1000), float32(80+(i*11)%160))
				if i%15 == 7 {
					s.lockPress(float32(100+(i*37)%1000), 200)
					s.lockRelease(float32(100+(i*37)%1000), 200)
				}
			}
			s.tester.Advance(33 * time.Millisecond)
		}
		for _, n := range allocated()[before:] {
			most = max(most, n)
		}
		return most
	}
	idle, playing := counts(false), counts(true)
	t.Logf("a frame of the locks allocates at most %d objects with the pointer at rest, and %d while it plays", idle, playing)
	// A press raises the pointer's own events (the window's), which the frame of the picture is not charged with, and a ripple or a
	// spring makes none: a few objects of slack are the text of the percentage that changes with the download.
	if playing > idle+4 {
		t.Errorf("a frame allocates %d objects while the pointer plays, and %d while it rests: what answers the touch allocates", playing, idle)
	}
}
