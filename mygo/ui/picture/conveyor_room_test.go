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

// The room of the conveyor: what a wide picture has more of than a narrow one (the lamps on the ceiling, the hatch and the crates), what
// the end of an installation makes of the whole room (the light that swells where a version landed and goes out where one failed, the
// jolt of the failure, the confetti and the sparks), the tray of the queue that a narrow picture shows as a chip, and the entrance of
// the room as it is first drawn. Each is held to what it adds to the picture of the same moment with every other detail left out.

import (
	"image"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

const roomHeight = 300

// roomShot is the picture of a window of width dp that shows the stage `from` and, after it has rested for the time that rest says,
// the stage `stage` (the stage from the start where from is negative), as it is wait after that, with only the detail that is called
// only drawn ("none" draws none). The pointer is not over it.
func roomShot(t *testing.T, width float32, dark bool, only string, from, stage int, rest, wait time.Duration) *image.RGBA {
	t.Helper()
	picture.OnlyConveyorDetail(t, only)
	first := stage
	if from >= 0 {
		first = from
	}
	pipeline := mui.NewSignalFunc(stages[first].pipeline, nil)
	d := draw(t, width, roomHeight, dark, false, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec { return conveyorSpec(pipeline.Get()) })
	})
	defer d.close()
	d.elapse(rest)
	if from >= 0 {
		pipeline.Set(stages[stage].pipeline)
		d.tester.Frame()
	}
	d.elapse(wait)
	return d.tester.Image()
}

// meanLuma is the mean brightness of the picture, from 0 to 255.
func meanLuma(img *image.RGBA) float64 {
	sum := 0.0
	for p := 0; p+3 < len(img.Pix); p += 4 {
		sum += 0.2126*float64(img.Pix[p]) + 0.7152*float64(img.Pix[p+1]) + 0.0722*float64(img.Pix[p+2])
	}
	return sum / float64(len(img.Pix)/4)
}

// A wide picture has the lamps, the hatch and the crates of a room, drawn only where there is room for them: a narrow one has no
// lamps, and of the rest only what its view of the end of the belt takes in. What marks the walk on the floor and the height of the
// wall is in both.
func TestAWideRoomIsDressedAndANarrowOneIsNot(t *testing.T) {
	for _, name := range []string{"pendants", "room", "walk"} {
		t.Run(name, func(t *testing.T) {
			none := roomShot(t, pointerWide, false, "none", -1, stageDone, 7*time.Second, 0)
			with := roomShot(t, pointerWide, false, name, -1, stageDone, 7*time.Second, 0)
			if got := pixelsApart(none, with, 0); got < 400 {
				t.Errorf("the detail %q adds %d pixels to a room that is 1280 dp wide, want 400 or more", name, got)
			}
			narrowNone := roomShot(t, 360, false, "none", -1, stageDone, 7*time.Second, 0)
			narrowWith := roomShot(t, 360, false, name, -1, stageDone, 7*time.Second, 0)
			got := pixelsApart(narrowNone, narrowWith, 0)
			switch {
			case name == "walk" && got < 400:
				t.Errorf("the detail %q adds %d pixels to a room that is 360 dp wide, want 400 or more", name, got)
			case name == "pendants" && got != 0:
				t.Errorf("the detail %q adds %d pixels to a room that is 360 dp wide, want none", name, got)
			case name == "room" && got > 3000:
				// The crates by the shelf are in the part of the room that a narrow picture shows at its end, but the hatch is not.
				t.Errorf("the detail %q adds %d pixels to a room that is 360 dp wide, want 3000 or fewer", name, got)
			}
		})
	}
}

// The lamps of a room are lit as it rests, and the picture at rest is the same whatever touched it: a pointer that was over it, and
// a picture that nothing touched, have the same lamps, the same steam and the same room.
func TestTheLampsOfAWideRoomAreLitAtRestWhateverTouchedIt(t *testing.T) {
	rest := func(touched bool) *image.RGBA {
		picture.OnlyConveyorDetail(t, "pendants")
		spec := conveyorSpec(stages[stageDone].pipeline)
		d := draw(t, pointerWide, roomHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
		defer d.close()
		if touched {
			d.tester.MoveTo(mui.Point{X: 300, Y: 60})
			d.elapse(3 * time.Second)
			d.tester.MoveTo(mui.Point{X: 900, Y: 200})
			d.elapse(2 * time.Second)
			d.tester.MoveTo(mui.Point{X: 5000, Y: 5000})
		}
		d.elapse(12 * time.Second)
		return d.tester.Image()
	}
	alone, touched := rest(false), rest(true)
	// The toolkit keeps the masks of the shapes that it has drawn, and a mask that was made for the same shape a hair's breadth
	// elsewhere gives an edge that is one level of a colour off: only what is more than two levels off is another picture.
	if got := pixelsApart(alone, touched, 2); got != 0 {
		t.Errorf("the lamps of a room that rests are %d pixels apart after a touch and after none, want none", got)
	}
	none := roomShot(t, pointerWide, false, "none", -1, stageDone, 12*time.Second, 0)
	if got := pixelsApart(alone, none, 0); got < 400 {
		t.Errorf("the lamps of a room that rests add %d pixels to it, want 400 or more: they are lit at rest", got)
	}
}

// The steam of the funnel hangs frozen where it was rising as the picture rests, and gives way to the steam that rises as the picture
// runs: a room at rest is not a room with nothing alive in it, and one that runs has the puffs that rise.
func TestTheSteamOfTheFunnelHangsAtRestAndRisesWhileTheDownloadRuns(t *testing.T) {
	restNone := roomShot(t, pointerWide, false, "none", -1, stageDone, 12*time.Second, 0)
	restWith := roomShot(t, pointerWide, false, "steam", -1, stageDone, 12*time.Second, 0)
	if got := pixelsApart(restNone, restWith, 0); got < 12 {
		t.Errorf("the steam that hangs at rest adds %d pixels, want 12 or more", got)
	}
	runNone := roomShot(t, pointerWide, false, "none", -1, stageDownload, 6*time.Second, 0)
	runWith := roomShot(t, pointerWide, false, "steam", -1, stageDownload, 6*time.Second, 0)
	if got := pixelsApart(runNone, runWith, 0); got < 12 {
		t.Errorf("the steam that rises while the download runs adds %d pixels, want 12 or more", got)
	}
}

// Where a version lands the light of the room swells, and where an installation fails the lights go out: the room is lighter than the
// picture without it for the moment of the landing, darker for the moment of the failure, and the same as the picture without it
// once the moment has passed.
func TestAVersionThatLandsLightsTheRoomAndAFailureDarkensIt(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			at := 180 * time.Millisecond
			noneDone := roomShot(t, pointerWide, dark, "none", stageVerify, stageDone, 6*time.Second, at)
			flashDone := roomShot(t, pointerWide, dark, "flash", stageVerify, stageDone, 6*time.Second, at)
			if dark && meanLuma(flashDone) <= meanLuma(noneDone)+0.5 {
				t.Errorf("the room is no lighter (%.2f against %.2f) %v after a version landed, in the dark theme", meanLuma(flashDone), meanLuma(noneDone), at)
			}
			if got := pixelsApart(noneDone, flashDone, 0); got < 3000 {
				t.Errorf("the light that swells for a version that landed changes %d pixels, want 3000 or more", got)
			}
			noneBad := roomShot(t, pointerWide, dark, "none", stageVerify, stageFailed, 6*time.Second, 90*time.Millisecond)
			flashBad := roomShot(t, pointerWide, dark, "flash", stageVerify, stageFailed, 6*time.Second, 90*time.Millisecond)
			if meanLuma(flashBad) >= meanLuma(noneBad)-1 {
				t.Errorf("the room is no darker (%.2f against %.2f) after an installation failed", meanLuma(flashBad), meanLuma(noneBad))
			}
			// It is over in a couple of seconds: the room is the picture without the light.
			lateNone := roomShot(t, pointerWide, dark, "none", stageVerify, stageDone, 6*time.Second, 2*time.Second)
			lateFlash := roomShot(t, pointerWide, dark, "flash", stageVerify, stageDone, 6*time.Second, 2*time.Second)
			if got := pixelsApart(lateNone, lateFlash, 0); got != 0 {
				t.Errorf("the light of a version that landed is still changing %d pixels two seconds after", got)
			}
		})
	}
}

// A failure is as loud as a landing, and in another way that is not a colour: the room is jolted as a whole, which a version that
// landed does not do. With no detail drawn, the shelf is where it was for the moment of the landing and moves for that of the failure.
func TestAFailureJoltsTheRoomAndAVersionThatLandsDoesNot(t *testing.T) {
	// The shelf, which nothing else of the picture moves for either end: the boards and the tiles that are on it already.
	shelf := image.Rect(1010, 80, 1250, 230)
	moved := func(stage int) int {
		soon := roomShot(t, pointerWide, false, "none", stageVerify, stage, 6*time.Second, 70*time.Millisecond)
		late := roomShot(t, pointerWide, false, "none", stageVerify, stage, 6*time.Second, 1600*time.Millisecond)
		return pixelsApartIn(soon, late, shelf, 6)
	}
	bad := moved(stageFailed)
	good := moved(stageDone)
	t.Logf("pixels of the shelf that moved: %d for a failure, %d for a landing", bad, good)
	if bad < 150 {
		t.Errorf("the shelf moved %d pixels in the jolt of a failure, want 150 or more", bad)
	}
	if bad < 2*good {
		t.Errorf("the shelf moved %d pixels for a failure and %d for a landing: the failure is not the one that jolts the room", bad, good)
	}
}

// The confetti of a wide room is more, larger, and falls over all of it, from the ceiling, where a narrow one has a burst over its
// shelf: a landing adds more pixels to the wide picture, and some of them are at the top, far from the shelf.
func TestAWideRoomHasMoreConfettiThanANarrowOne(t *testing.T) {
	added := func(width float32) (all, top int) {
		none := roomShot(t, width, false, "none", stageUnpack, stageDone, 6*time.Second, 600*time.Millisecond)
		with := roomShot(t, width, false, "confetti", stageUnpack, stageDone, 6*time.Second, 600*time.Millisecond)
		bounds := none.Bounds()
		return pixelsApart(none, with, 0), pixelsApartIn(none, with, image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Min.Y+30), 0)
	}
	wide, wideTop := added(pointerWide)
	narrow, narrowTop := added(360)
	t.Logf("confetti adds %d pixels to a wide room (%d in its top 30) and %d to a narrow one (%d)", wide, wideTop, narrow, narrowTop)
	if wide < 2*narrow {
		t.Errorf("the confetti adds %d pixels to a room of 1280 dp and %d to one of 360, want at least twice as many", wide, narrow)
	}
	if wideTop < 40 {
		t.Errorf("the confetti of a wide room adds %d pixels in its top 30 dp, want 40 or more: it falls from the ceiling", wideTop)
	}
}

// A failure throws sparks from the station that jammed and flashes its lamp, which a landing does not.
func TestAFailureThrowsSparksFromTheStationThatJammed(t *testing.T) {
	bad := func(stage int) int {
		none := roomShot(t, pointerWide, false, "none", stageVerify, stage, 6*time.Second, 200*time.Millisecond)
		with := roomShot(t, pointerWide, false, "alarm", stageVerify, stage, 6*time.Second, 200*time.Millisecond)
		return pixelsApart(none, with, 0)
	}
	failed, landed := bad(stageFailed), bad(stageDone)
	if failed < 150 {
		t.Errorf("the alarm of a failure adds %d pixels, want 150 or more", failed)
	}
	if landed != 0 {
		t.Errorf("the alarm adds %d pixels where a version landed, want none", landed)
	}
}

// queued is the pipeline of a download that has two installations waiting behind it.
func queued() scene.Pipeline {
	return scene.Pipeline{
		Current: ptr(parcel("running", vfox.StageDownloading, 0.42)),
		Queue: []scene.Parcel{
			{Task: 3, Sdk: "nodejs", Version: "24.11.1", Status: "queued"},
			{Task: 4, Sdk: "python", Version: "3.13", Status: "queued"},
		},
	}
}

// The tray of the installations that wait is in a narrow picture only while the parcel is near it: where it is out of the picture the
// picture shows how many wait as a chip in its corner, with the shapes of the first of them, and where it is in the picture it shows
// no chip, nor does a picture that is wide, which has the whole of the belt.
func TestTheQueueIsAChipInTheCornerWhereItsTrayIsOutOfANarrowPicture(t *testing.T) {
	corner := image.Rect(6, 6, 160, 42)
	shot := func(width float32, only string, pipeline scene.Pipeline) *image.RGBA {
		picture.OnlyConveyorDetail(t, only)
		spec := conveyorSpec(pipeline)
		d := draw(t, width, roomHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
		defer d.close()
		d.elapse(5 * time.Second)
		return d.tester.Image()
	}
	pinned := pixelsApartIn(shot(360, "none", queued()), shot(360, "queue", queued()), corner, 0)
	if pinned < 150 {
		t.Errorf("a narrow picture of a download with two waiting shows %d pixels of chip in its corner, want 150 or more", pinned)
	}
	atTray := pipelineAtTray()
	if got := pixelsApartIn(shot(360, "none", atTray), shot(360, "queue", atTray), corner, 0); got > 20 {
		t.Errorf("a narrow picture that has the tray in it shows %d pixels in its corner, want none: the tray says how many wait", got)
	}
	if got := pixelsApartIn(shot(pointerWide, "none", queued()), shot(pointerWide, "queue", queued()), corner, 0); got > 20 {
		t.Errorf("a wide picture shows %d pixels in its corner, want none: it has the whole of the belt", got)
	}
}

// pipelineAtTray is the pipeline of an installation that has just begun, which a narrow picture shows at the tray of the queue.
func pipelineAtTray() scene.Pipeline {
	return stages[stageResolve].pipeline
}

// The room comes in as it is first drawn: its signs pop one after the other and are in place by the time the entrance is over, and
// what is not in place at the start is, at 1.5 s, the picture that the room rests as. The sign of the last station is the last to come.
func TestTheRoomComesInAsItIsFirstDrawn(t *testing.T) {
	signs, _, _ := picture.ConveyorAnchors(pointerWide, roomHeight)
	last := around(signs[3], 26)
	pipeline := stages[stageDone].pipeline
	picture.OnlyConveyorDetail(t, "none")
	spec := conveyorSpec(pipeline)
	d := draw(t, pointerWide, roomHeight, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
	defer d.close()
	d.elapse(250 * time.Millisecond)
	early := d.tester.Image()
	d.elapse(1250 * time.Millisecond)
	entered := d.tester.Image()
	d.elapse(9 * time.Second)
	rest := d.tester.Image()
	if got := pixelsApartIn(early, rest, last, 6); got < 150 {
		t.Errorf("the last sign is %d pixels from its place 0.25 s into the entrance, want 150 or more: it has not come in yet", got)
	}
	if got := pixelsApartIn(entered, rest, last, 2); got != 0 {
		t.Errorf("the last sign is %d pixels from its place 1.5 s in, want none: the entrance is over", got)
	}
	if got := pixelsApart(early, rest, 8); got < 3000 {
		t.Errorf("the room 0.25 s in is %d pixels from the room at rest, want 3000 or more: it is coming in", got)
	}
	if got := pixelsApart(entered, rest, 8); got > 600 {
		t.Errorf("the room 1.5 s in is %d pixels from the room at rest, want 600 or fewer: the entrance is over", got)
	}
}
