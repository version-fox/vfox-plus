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

// What the orbit says of the task (docs/en/dev/design-system.md#the-orbit): the story of the bead and of the seat as the task runs and
// ends, what the picture draws of what the parcel says and nothing else, and how the arrival of a version that is in use is played and
// rests. The sky and the numbers it is drawn with are held by orbit_test.go and orbit_golden_test.go.

import (
	"image"
	"math"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// orbitRun steps the story of a task by 16 ms frames: first with the pipeline from for the number of frames given, then with the
// pipeline to, and says what each stage came to.
func orbitRun(from, to scene.Pipeline, before, after int) (first, atEnd, last picture.OrbitStoryReading, most float32) {
	rig := picture.NewOrbitStoryRig()
	first = rig.Frame(from, false)
	for range before {
		rig.Frame(from, false)
	}
	atEnd = rig.Frame(to, false)
	for range after {
		last = rig.Frame(to, false)
		most = max(most, last.Travel)
	}
	return first, atEnd, last, most
}

// The bead of a task and the seat trade places as it ends: a use that came through takes the seat, an unuse that came through gives it
// up, and one that failed or was cancelled leaves the bead and the seat where they were. Each is on a spring, so that it settles.
func TestTheBeadAndTheSeatTradePlacesAsTheTaskEnds(t *testing.T) {
	task := func(operation, status string) scene.Pipeline {
		return orbitPipelineOf(orbitUse(9, operation, "java", "21-tem", scene.ScopeGlobal, status))
	}
	for _, c := range []struct {
		name            string
		operation       string
		status          string
		start, end      float32
		scopeEnd        float32
		wantEndedSet    bool
		scopeFollowsEnd bool
	}{
		{"use that came through", "use", scene.StatusSucceeded, 0, 1, 1, true, true},
		{"use that failed", "use", scene.StatusFailed, 0, 0, 0, true, false},
		{"use that was cancelled", "use", scene.StatusCancelled, 0, 0, 0, true, false},
		{"unuse that came through", "unuse", scene.StatusSucceeded, 1, 0, 0, true, true},
		{"unuse that failed", "unuse", scene.StatusFailed, 1, 1, 1, true, false},
		{"unuse that was cancelled", "unuse", scene.StatusCancelled, 1, 1, 1, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			first, atEnd, last, _ := orbitRun(task(c.operation, scene.StatusRunning), task(c.operation, c.status), 30, 180)
			if first.Travel != c.start || first.Scope != c.start || !first.Has || first.Waiting {
				t.Errorf("a task that runs starts the trade at %g (scope %g), with the task shown: %+v", first.Travel, first.Scope, first)
			}
			if first.Unuse != (c.operation == "unuse") {
				t.Errorf("the story says unuse=%v of a %s", first.Unuse, c.operation)
			}
			if !atEnd.EndedSet {
				t.Errorf("the story did not note the end of the task that it saw end")
			}
			if math.Abs(float64(last.Travel-c.end)) > 0.002 || math.Abs(float64(last.Scope-c.scopeEnd)) > 0.002 {
				t.Errorf("three seconds after the end the trade is at %g and the scope at %g, not at %g and %g", last.Travel, last.Scope, c.end, c.scopeEnd)
			}
			if last.Moving {
				t.Errorf("the story still moves three seconds after the end")
			}
			if last.Gather > 0.002 || math.Abs(float64(last.Off)) > 0.01 {
				t.Errorf("the bead is still gathered (%g) or round the ring (%g) after the task ended", last.Gather, last.Off)
			}
		})
	}
}

// While a task runs the bead goes round the ring and gathers itself, with nothing to say how far the task has come: the trade does
// not move, whatever the task has said (its line, its stage, its progress), and the story asks for frames for as long as it runs.
func TestWhileATaskRunsTheBeadGoesRoundAndSaysNoProgress(t *testing.T) {
	progress := 0.1
	quick := orbitUse(9, "use", "java", "21-tem", scene.ScopeGlobal, scene.StatusRunning)
	quick.Progress, quick.Stage, quick.Line = &progress, "download", "Downloading... 10%"
	slow := quick
	later := 0.9
	slow.Progress, slow.Stage, slow.Line = &later, "unpack", "Unpacking..."
	a, b := picture.NewOrbitStoryRig(), picture.NewOrbitStoryRig()
	var ra, rb picture.OrbitStoryReading
	for i := range 240 {
		ra, rb = a.Frame(orbitPipelineOf(quick), false), b.Frame(orbitPipelineOf(slow), false)
		if ra != rb {
			t.Fatalf("frame %d: the story of a task at 10%% is %+v and at 90%% %+v: it says more than the task did", i, ra, rb)
		}
	}
	if ra.Travel != 0 || ra.Scope != 0 {
		t.Errorf("the trade moved to %g while the task ran", ra.Travel)
	}
	if !ra.Moving {
		t.Errorf("the story of a task that runs does not ask for frames")
	}
	if math.Abs(float64(ra.Gather-1)) > 0.01 {
		t.Errorf("the bead has gathered itself to %g after four seconds of running", ra.Gather)
	}
	if ra.Off == 0 {
		t.Errorf("the bead has not gone round the ring after four seconds")
	}
}

// A task that is over when the picture first sees it plays nothing: the bead and the seat are where it left them, and a task that
// is over when it first appears in a picture that follows another is played from its start, as a task that ended in front of the
// picture is.
func TestATaskThatIsOverIsPlayedOnlyWhereTheEndWasSeen(t *testing.T) {
	done := orbitPipelineOf(orbitUse(9, "use", "java", "21-tem", scene.ScopeProject, scene.StatusSucceeded))
	rig := picture.NewOrbitStoryRig()
	first := rig.Frame(done, false)
	if first.Travel != 1 || first.Scope != 1 || first.EndedSet || first.Moving {
		t.Errorf("a task that was over at the first frame is %+v: it plays its end again", first)
	}
	// Another task, which is already over, takes the place of the one that the picture follows.
	rig = picture.NewOrbitStoryRig()
	rig.Frame(scene.Pipeline{}, false)
	idle := rig.Frame(scene.Pipeline{}, false)
	if idle.Has || idle.Travel != 0 || idle.Moving {
		t.Errorf("a picture of no task is %+v", idle)
	}
	arrived := rig.Frame(done, false)
	if !arrived.EndedSet || arrived.Travel > 0.1 || !arrived.Moving || arrived.Task != 9 {
		t.Errorf("a task over at its first frame in a picture that was seen is %+v: its end is played from the start", arrived)
	}
	var last picture.OrbitStoryReading
	for range 150 {
		last = rig.Frame(done, false)
	}
	if math.Abs(float64(last.Travel-1)) > 0.002 || last.Moving {
		t.Errorf("the arrival came to %+v", last)
	}
	// Where motion is reduced it jumps there.
	rig = picture.NewOrbitStoryRig()
	rig.Frame(scene.Pipeline{}, true)
	jumped := rig.Frame(done, true)
	if jumped.Travel != 1 || jumped.EndedSet || jumped.Moving {
		t.Errorf("with less motion an arrival is %+v: it is the picture at once", jumped)
	}
}

// A task that waits is the bead on the ring, with the ones that wait after it in the track; the seat is in the middle, and
// nothing ended. A parcel that names an operation that no picture knows is a use.
func TestWhoIsInThePictureIsWhatThePipelineSays(t *testing.T) {
	queue := []scene.Parcel{
		orbitUse(10, "use", "nodejs", "24.11.1", scene.ScopeGlobal, scene.StatusQueued),
		orbitUse(11, "unuse", "python", "", scene.ScopeProject, scene.StatusQueued),
		orbitUse(12, "use", "golang", "1.25.4", "", scene.StatusQueued),
	}
	rig := picture.NewOrbitStoryRig()
	waiting := rig.Frame(scene.Pipeline{Queue: queue}, false)
	if !waiting.Has || !waiting.Waiting || waiting.Others != 2 || waiting.Echoes != 0 || waiting.Unuse || waiting.Seated || waiting.ScopeKind != 1 || waiting.Task != 10 {
		t.Errorf("a picture of three tasks that wait is %+v", waiting)
	}
	// The task that runs, with the earlier ones that ended: they are the echoes, and those that wait are the others.
	current := orbitUse(9, "unuse", "java", "", scene.ScopeProject, scene.StatusRunning)
	running := picture.NewOrbitStoryRig().Frame(scene.Pipeline{Current: &current, Queue: queue[:2], Ended: orbitEarlier}, false)
	if !running.Has || running.Waiting || running.Others != 2 || running.Echoes != 3 || !running.Unuse || !running.Seated || running.ScopeKind != 2 {
		t.Errorf("a picture of an unuse that runs is %+v", running)
	}
	// The task that ended last is the one that is shown, and the ones before it are the echoes.
	ended := picture.NewOrbitStoryRig().Frame(scene.Pipeline{Ended: append([]scene.Parcel{orbitUse(9, "use", "java", "21", scene.ScopeGlobal, scene.StatusSucceeded)}, orbitEarlier...)}, false)
	if !ended.Has || ended.Echoes != 3 || ended.Others != 0 || !ended.Seated {
		t.Errorf("a picture of a use that came through is %+v", ended)
	}
	for _, operation := range []string{"", "frobnicate", "installSdk"} {
		odd := orbitUse(9, operation, "java", "21", "", scene.StatusSucceeded)
		got := picture.NewOrbitStoryRig().Frame(orbitPipelineOf(odd), false)
		if got.Unuse || got.ScopeKind != 0 {
			t.Errorf("a task of the operation %q is %+v: it is a use of no scope", operation, got)
		}
	}
	if idle := picture.NewOrbitStoryRig().Frame(scene.Pipeline{}, false); idle.Has || idle.Others != 0 || idle.Echoes != 0 {
		t.Errorf("a picture of no task is %+v", idle)
	}
}

// The moons are sent off by a use that came in, one this way and one that, and come back on springs of their own; an unuse and a
// failure send none.
func TestTheMoonsAreSentOffByAUseThatCameInAndComeHome(t *testing.T) {
	for _, c := range []struct {
		name, operation, status string
		sent                    bool
	}{{"use", "use", scene.StatusSucceeded, true}, {"unuse", "unuse", scene.StatusSucceeded, false}, {"failure", "use", scene.StatusFailed, false}} {
		t.Run(c.name, func(t *testing.T) {
			rig := picture.NewOrbitStoryRig()
			running := orbitPipelineOf(orbitUse(9, c.operation, "java", "21-tem", scene.ScopeGlobal, scene.StatusRunning))
			ended := orbitPipelineOf(orbitUse(9, c.operation, "java", "21-tem", scene.ScopeGlobal, c.status))
			for range 20 {
				rig.Frame(running, false)
			}
			var most [3]float32
			var last picture.OrbitStoryReading
			for range 200 {
				last = rig.Frame(ended, false)
				for i, moon := range last.Moons {
					most[i] = max(most[i], float32(math.Abs(float64(moon))))
				}
			}
			for i, kick := range []float64{picture.OrbitKickOf(0), picture.OrbitKickOf(1), picture.OrbitKickOf(2)} {
				if c.sent && most[i] < 0.05 {
					t.Errorf("moon %d, kicked at %g rad/s, went only %g rad from its place", i, kick, most[i])
				}
				if !c.sent && most[i] != 0 {
					t.Errorf("moon %d went %g rad where nothing sent it", i, most[i])
				}
				if math.Abs(float64(last.Moons[i])) > 0.002 {
					t.Errorf("moon %d is %g rad from its place three seconds after", i, last.Moons[i])
				}
			}
			if c.sent && (picture.OrbitKickOf(0)*picture.OrbitKickOf(1) >= 0 || picture.OrbitKickOf(1)*picture.OrbitKickOf(2) >= 0) {
				t.Errorf("the moons are sent the same way: %g, %g, %g", picture.OrbitKickOf(0), picture.OrbitKickOf(1), picture.OrbitKickOf(2))
			}
		})
	}
}

// orbitNarrate is the picture of a task, at rest, after as long as it takes: its frame.
func orbitNarrate(t *testing.T, pipeline scene.Pipeline) *image.RGBA {
	t.Helper()
	d := draw(t, 1280, 300, false, false, orbitBuild(pipeline))
	d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
	return d.tester.Image()
}

// The orbit draws what the parcel says and nothing else. Two parcels that differ only in a field that it draws (the plugin, the
// version, the operation, the status or the scope) are two pictures; two that differ only in one that it does not (the environment,
// the folder, the stage, the progress, the line, the error, the number of the task) are the one picture, pixel for pixel.
func TestTheOrbitDrawsWhatTheTaskSaysAndNothingElse(t *testing.T) {
	progress, other := 0.2, 0.9
	base := orbitUse(9, "use", "java", "21-tem", scene.ScopeGlobal, scene.StatusSucceeded)
	for _, c := range []struct {
		field  string
		change func(p *scene.Parcel)
	}{
		{"Sdk", func(p *scene.Parcel) { p.Sdk = "golang" }},
		{"Version", func(p *scene.Parcel) { p.Version = "17.0.16" }},
		{"Operation", func(p *scene.Parcel) { p.Operation = "unuse" }},
		{"Status", func(p *scene.Parcel) { p.Status = scene.StatusFailed }},
		{"Scope", func(p *scene.Parcel) { p.Scope = scene.ScopeProject }},
	} {
		t.Run("draws "+c.field, func(t *testing.T) {
			changed := base
			c.change(&changed)
			a := orbitNarrate(t, orbitPipelineOf(base))
			b := orbitNarrate(t, orbitPipelineOf(changed))
			if _, pixels := orbitDiff(a, b, orbitWhole, 4); pixels < 150 {
				t.Errorf("two tasks that differ only in %s differ in %d pixels: the picture does not say it", c.field, pixels)
			}
		})
	}
	for _, c := range []struct {
		field  string
		change func(p *scene.Parcel)
	}{
		{"Environment", func(p *scene.Parcel) { p.Environment = "ssh-remote" }},
		{"Target", func(p *scene.Parcel) { p.Target = "/data/sdks" }},
		{"Stage", func(p *scene.Parcel) { p.Stage = "verify" }},
		{"Progress", func(p *scene.Parcel) { p.Progress = &progress }},
		{"Line", func(p *scene.Parcel) { p.Line = "Now using java@21-tem." }},
		{"Error", func(p *scene.Parcel) { p.Error = "no such version" }},
		{"Task", func(p *scene.Parcel) { p.Task = 41 }},
	} {
		for _, status := range []string{scene.StatusRunning, scene.StatusSucceeded, scene.StatusFailed} {
			t.Run("does not draw "+c.field+" of a task that is "+status, func(t *testing.T) {
				plain := base
				plain.Status = status
				changed := plain
				c.change(&changed)
				if c.field == "Progress" {
					// A second value of the same field.
					plain.Progress = &other
				}
				a := orbitNarrate(t, orbitPipelineOf(plain))
				b := orbitNarrate(t, orbitPipelineOf(changed))
				if sum, pixels := orbitDiff(a, b, orbitWhole, 0); sum != 0 {
					t.Errorf("two tasks that differ only in %s differ by %d (%d pixels): the picture says what the task did not", c.field, sum, pixels)
					orbitKeep(t, "honest-"+c.field+"-"+status, orbitCell{"a", a}, orbitCell{"b", b})
				}
			})
		}
	}
}

// orbitSpecWith is the spec of the orbit for the pipeline with the words of the tasks that the host gives it replaced: title and status
// say what is written under the ring, which is all that the picture writes of the task.
func orbitSpecWith(pipeline scene.Pipeline, title func(scene.Parcel) string, status picture.StatusWords) picture.ActivitySpec {
	spec := orbitSpec(pipeline)
	spec.Title, spec.Status = title, status
	return spec
}

// orbitCaptionBand is where the name is written under the ring of a wide picture: the middle of it, in the last 34 dp.
var orbitCaptionBand = image.Rect(640-170, 300-34, 640+170, 300-4)

// What the orbit writes is what it was given and nothing it made up: the title of the task and how it stands in the words of the
// tasks, in the band under the ring, and nothing else but the number of the tasks that wait. The picture of a task whose title and
// words are others differs only within that band; and one whose words are empty has nothing written in it.
func TestTheOrbitWritesOnlyWhatItWasGiven(t *testing.T) {
	words := picture.StatusWords{Queued: "Queued", Running: "Running", Done: "Done", Failed: "Failed", Cancelled: "Cancelled"}
	for _, name := range []string{"idle", "queued", "running", "project", "unuse", "done", "unuseDone", "noScope", "failed", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			pipeline := orbitState(t, name)
			shoot := func(title func(scene.Parcel) string, status picture.StatusWords) *image.RGBA {
				d := draw(t, 1280, 300, false, false, func(k kit.Ctx) {
					picture.Activity(k, orbitSpecWith(pipeline, title, status))
				})
				d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
				return d.tester.Image()
			}
			one := shoot(func(scene.Parcel) string { return "first words" }, words)
			two := shoot(func(scene.Parcel) string { return "another title" }, picture.StatusWords{Queued: "A", Running: "B", Done: "C", Failed: "D", Cancelled: "E"})
			bare := shoot(func(scene.Parcel) string { return "" }, picture.StatusWords{})
			if _, shown := pipeline.Shown(); shown || len(pipeline.Queue) > 0 {
				if _, pixels := orbitDiff(one, two, orbitCaptionBand, 20); pixels < 200 {
					t.Errorf("another title and other words change only %d pixels of the band under the ring", pixels)
				}
			}
			// Outside the band the pictures are one: the title and the words are written there and nowhere else.
			for _, other := range []*image.RGBA{two, bare} {
				for _, part := range []image.Rectangle{image.Rect(0, 0, 1280, 300-34), image.Rect(0, 300-34, 640-170, 300), image.Rect(640+170, 300-34, 1280, 300)} {
					if sum, pixels := orbitDiff(one, other, part, 0); sum != 0 {
						t.Errorf("another title and other words change %d (%d pixels) of the picture outside the band under the ring: the orbit wrote what it was not given", sum, pixels)
						orbitKeep(t, "writes-"+name, orbitCell{"one", one}, orbitCell{"other", other})
						break
					}
				}
			}
			// Words that are empty write nothing: the band is the ground and the sky, and no ink is in it.
			if _, pixels := orbitDiff(bare, one, orbitCaptionBand, 40); pixels < 100 && (len(pipeline.Queue) > 0 || pipeline.Current != nil || len(pipeline.Ended) > 0) {
				t.Errorf("a task of no title and no words differs in only %d pixels of the band under the ring from one of both", pixels)
			}
		})
	}
}

// A task that has no version is drawn with none: the picture draws the version only through the title that it is given, so that a
// task of another version whose title is the same is the same picture, pixel for pixel.
func TestATaskWithNoVersionIsNotGivenOne(t *testing.T) {
	title := func(p scene.Parcel) string { return p.Operation + " " + p.Sdk }
	for _, operation := range []string{"use", "unuse"} {
		for _, status := range []string{scene.StatusRunning, scene.StatusSucceeded} {
			t.Run(operation+" "+status, func(t *testing.T) {
				shoot := func(version string) *image.RGBA {
					parcel := orbitUse(9, operation, "java", version, scene.ScopeGlobal, status)
					d := draw(t, 1280, 300, false, false, func(k kit.Ctx) {
						picture.Activity(k, orbitSpecWith(orbitPipelineOf(parcel), title, picture.StatusWords{Running: "Running", Done: "Done"}))
					})
					d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
					return d.tester.Image()
				}
				none, some := shoot(""), shoot("21-tem")
				if sum, pixels := orbitDiff(none, some, orbitWhole, 0); sum != 0 {
					t.Errorf("a task of the version 21-tem and one of none differ by %d (%d pixels), where the title is the same: the picture draws a version", sum, pixels)
				}
			})
		}
	}
}

// orbitFrameAt is the picture of a task that ends from running, at the moments given after its end, and the picture at rest of the
// task that ended: a task that ended in front of the picture ends where a task that was over when the picture was first drawn is.
func orbitEnding(t *testing.T, from, to string, size mui.Point, moments ...time.Duration) (shots []*image.RGBA, rest *image.RGBA, final *image.RGBA) {
	t.Helper()
	pipeline := mui.NewSignalFunc(orbitState(t, from), nil)
	d := draw(t, size.X, size.Y, false, false, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec { return orbitSpec(pipeline.Get()) })
	})
	d.elapse(2 * time.Second)
	pipeline.Set(orbitState(t, to))
	d.tester.Frame()
	var last time.Duration
	for _, at := range moments {
		d.elapse(at - last)
		last = at
		shots = append(shots, d.tester.Image())
	}
	d.elapse(kit.EntranceBurst + 3*kit.DesktopTail)
	rest = d.tester.Image()
	then := draw(t, size.X, size.Y, false, false, orbitBuild(orbitState(t, to)))
	then.elapse(kit.EntranceBurst + 3*kit.DesktopTail)
	return shots, rest, then.tester.Image()
}

// What a task that ends plays is over, and what it leaves is the picture of the task that ended: the picture at rest after the end is
// the very picture of a task that was over when the window was opened, pixel for pixel, whichever way it ended.
func TestTheEndOfATaskRestsAsATaskThatWasAlreadyOver(t *testing.T) {
	for _, end := range []struct{ name, from, to string }{
		{"use", "running", "done"}, {"project", "project", "doneProject"}, {"unuse", "unuse", "unuseDone"},
		{"failed", "running", "failed"}, {"cancelled", "running", "cancelled"},
	} {
		t.Run(end.name, func(t *testing.T) {
			_, rest, final := orbitEnding(t, end.from, end.to, mui.Point{X: 1280, Y: 300})
			if sum, pixels := orbitDiff(rest, final, orbitWhole, 0); sum != 0 {
				t.Errorf("the picture at rest after the end differs by %d (%d pixels) from that of a task that was over from the start", sum, pixels)
				orbitKeep(t, "end-"+end.name, orbitCell{"after the end", rest}, orbitCell{"over from the start", final})
			}
		})
	}
}

// The arrival of a version is an event of the whole sky: the light of the sky blooms for about half a second on a spring of its own,
// and its pieces are scaled to the picture and to where the task acted: across the width of a wide picture for the user, round the seat
// for one folder, and weaker for an unuse, which lets go.
func TestTheArrivalIsABloomOfTheWholeSkyScaledToTheScope(t *testing.T) {
	size := mui.Point{X: 1280, Y: 300}
	moments := []time.Duration{450 * time.Millisecond}
	left, right := image.Rect(0, 0, 330, 300), image.Rect(950, 0, 1280, 300)
	type measured struct{ sides, near int }
	of := func(from, to string) measured {
		shots, rest, _ := orbitEnding(t, from, to, size, moments...)
		_, l := orbitDiff(shots[0], rest, left, 14)
		_, r := orbitDiff(shots[0], rest, right, 14)
		_, n := orbitDiff(shots[0], rest, image.Rect(440, 0, 840, 300), 14)
		return measured{l + r, n}
	}
	global, project, unuse := of("running", "done"), of("project", "doneProject"), of("unuse", "unuseDone")
	t.Logf("pixels that the bloom changes 450 ms after the end, at the sides and near the seat: the user %+v, one folder %+v, an unuse %+v", global, project, unuse)
	if global.sides < 3000 {
		t.Errorf("the arrival for the user changes %d pixels at the sides of a wide picture: it does not reach across it", global.sides)
	}
	if project.sides > global.sides/3 {
		t.Errorf("the arrival for one folder changes %d pixels at the sides, the user's %d: it is not scaled to its scope", project.sides, global.sides)
	}
	if project.near < 1500 {
		t.Errorf("the arrival for one folder changes %d pixels round the seat", project.near)
	}
	if unuse.near*3 > global.near*2 && unuse.sides*3 > global.sides*2 {
		t.Errorf("the unuse blooms as much as a use that came in (%+v and %+v): it lets go, which is the weaker event", unuse, global)
	}
}

// The bloom is an event of its own, not a burst of the toolkit's: it rises and falls within its half second, with a time that is
// none of the toolkit's presets, and its curves are the web's.
func TestTheBloomAndTheFlareRiseAndFall(t *testing.T) {
	times := picture.OrbitTimes()
	if times["bloom"] < 0.4 || times["bloom"] > 0.6 {
		t.Errorf("the bloom lasts %g s, not between 0.4 and 0.6", times["bloom"])
	}
	lock := times["lock"]
	if picture.OrbitBloomAtOf(lock-0.01) != 0 || picture.OrbitBloomAtOf(lock+times["bloom"]+0.01) != 0 {
		t.Errorf("the bloom is not 0 before the lock and after its time")
	}
	peak, at := 0.0, 0.0
	for i := 0; i <= 200; i++ {
		x := lock + times["bloom"]*float64(i)/200
		if v := picture.OrbitBloomAtOf(x); v > peak {
			peak, at = v, x
		}
	}
	if peak < 0.5 || peak > 1.001 || at <= lock+0.02 || at >= lock+times["bloom"]-0.05 {
		t.Errorf("the bloom peaks at %g at %g s: it rises, and it falls", peak, at-lock)
	}
	// It is a bloom of about four tenths of a second, a half second at the most: above a twentieth of its light for that long.
	visible := 0.0
	for i := 0; i < 1200; i++ {
		if picture.OrbitBloomAtOf(lock+float64(i)*0.001) > 0.05 {
			visible += 0.001
		}
	}
	if visible < 0.36 || visible > 0.52 {
		t.Errorf("the bloom is above a twentieth of its light for %.3f s, not for between 0.36 and 0.52 s", visible)
	}
	if picture.OrbitFlareAtOf(lock-0.01) != 0 || picture.OrbitFlareAtOf(lock+times["flare"]+0.01) != 0 || picture.OrbitFlareAtOf(lock+0.05) <= 0.2 {
		t.Errorf("the flare is %g at the lock and %g after it", picture.OrbitFlareAtOf(lock+0.05), picture.OrbitFlareAtOf(lock+times["flare"]+0.01))
	}
	if picture.OrbitSpreadAtOf(lock-0.01) != 0 || math.Abs(picture.OrbitSpreadAtOf(lock+3)-1) > 0.002 || picture.OrbitSpreadAtOf(lock+0.3) < 0.5 {
		t.Errorf("the scope spreads to %g at 3 s and to %g at 0.3 s", picture.OrbitSpreadAtOf(lock+3), picture.OrbitSpreadAtOf(lock+0.3))
	}
	if lunge := picture.OrbitLungeOf(0.3); math.Abs(lunge-0.42) > 1e-9 || picture.OrbitLungeOf(0) != 0 || picture.OrbitLungeOf(-1) != 0 || math.Abs(picture.OrbitLungeOf(5)) > 0.002 {
		t.Errorf("the lunge is %g at its height, %g at 5 s", lunge, picture.OrbitLungeOf(5))
	}
}

// The failure of a use is the bead thrown at the seat and back, a shake of the middle and a broken ring of the error's colour round
// it; a cancellation only dims. Neither is a trade of places.
func TestAFailureThrowsTheBeadBackAndACancellationDimsIt(t *testing.T) {
	size := mui.Point{X: 1280, Y: 300}
	moments := []time.Duration{60 * time.Millisecond, 160 * time.Millisecond, 260 * time.Millisecond, 700 * time.Millisecond}
	failed, restFailed, _ := orbitEnding(t, "running", "failed", size, moments...)
	cancelled, restCancelled, _ := orbitEnding(t, "running", "cancelled", size, moments...)
	// The lunge: the bead of the failed task is nearer the middle than at rest at the height of it, and back at rest after.
	seat := image.Rect(640-60, 0, 640+60, 300)
	_, lunged := orbitDiff(failed[2], restFailed, seat, 20)
	if lunged < 400 {
		t.Errorf("only %d pixels at the middle differ from rest at the height of the lunge", lunged)
	}
	// The shake: the middle is not where it rests while it shakes.
	_, shaken := orbitDiff(failed[0], restFailed, image.Rect(640-40, 100, 640+40, 180), 20)
	_, still := orbitDiff(cancelled[0], restCancelled, image.Rect(640-40, 100, 640+40, 180), 20)
	t.Logf("pixels at the middle that differ from rest: %d while a failure shakes, %d for a cancellation", shaken, still)
	if shaken < 80 {
		t.Errorf("the middle of a task that failed shakes %d pixels", shaken)
	}
	if shaken <= still {
		t.Errorf("the middle shakes by %d where a cancellation moves %d: a failure should", shaken, still)
	}
	// What it came to differs: the red of the error is in the picture of a failure and not in that of a cancellation.
	red := func(img *image.RGBA) int {
		n := 0
		for y := 0; y < 300; y++ {
			for x := 400; x < 880; x++ {
				if c := img.RGBAAt(x, y); c.R > 150 && int(c.R) > 2*int(c.G) && int(c.R) > 2*int(c.B) {
					n++
				}
			}
		}
		return n
	}
	if red(restFailed) < 60 || red(restFailed) <= 3*red(restCancelled) {
		t.Errorf("the picture of a failure has %d red pixels and that of a cancellation %d", red(restFailed), red(restCancelled))
	}
}
