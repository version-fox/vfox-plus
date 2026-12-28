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

// What the pointer does to the conveyor, shown through the picture that a page builds (picture.Activity) and the events that a
// window sends it: no state is set from the test, as picture.PointConveyorAt does. A pointer that comes over the picture makes the
// helper look at it, leans the signs that it is near, lifts the tiles of the shelf under it and lights the air around it; a press
// makes a ring where it pressed. On a phone, where a finger scrolls the page, the conveyor follows a finger that goes sideways and
// lets one that goes up or down scroll the page.

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// pointerWide is the width of the window that the pointer tests draw the conveyor in: where the room is spread out.
const pointerWide = 1280

// pointerShot is the picture of the stage with only the detail that is called only drawn ("none" draws none), after the pointer came
// to at over it (nowhere for nil) and, with press, pressed there. It is drawn through picture.Activity, in a window whose pointer
// the tester moves.
func pointerShot(t *testing.T, only string, stage int, at *mui.Point, press bool) *image.RGBA {
	t.Helper()
	picture.OnlyConveyorDetail(t, only)
	spec := conveyorSpec(stages[stage].pipeline)
	d := draw(t, pointerWide, 300, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
	defer d.close()
	d.elapse(6 * time.Second)
	if at != nil {
		d.tester.MoveTo(*at)
		d.elapse(900 * time.Millisecond)
		if press {
			d.tester.PressButton(*at, 0, 1)
			d.elapse(250 * time.Millisecond)
		}
	}
	return d.tester.Image()
}

// around is the rectangle of dp that is r dp from the point at on every side.
func around(at [2]float32, r int) image.Rectangle {
	x, y := int(at[0]), int(at[1])
	return image.Rect(x-r, y-r, x+r, y+r)
}

// The helper looks at the pointer: its eyes are another picture where the pointer is on one side of it than on the other.
func TestTheHelperLooksWhereThePointerIs(t *testing.T) {
	left, right := mui.Point{X: 120, Y: 150}, mui.Point{X: 1160, Y: 150}
	if got := pixelsApart(pointerShot(t, "mascot", stageDownload, &left, false), pointerShot(t, "mascot", stageDownload, &right, false), 0); got < 20 {
		t.Errorf("the helper looks the same at a pointer on its left as at one on its right: %d pixels apart, want 20 or more", got)
	}
}

// The signs of the stations lean towards the pointer that is near them: a sign is another picture with the pointer on its left than
// on its right. (The sign of the stage that runs turns as the clock does, so that no picture of it is compared with one that the
// pointer did not wake: the two here have the same time behind them.)
func TestTheSignsLeanTowardsThePointer(t *testing.T) {
	signs, _, _ := picture.ConveyorAnchors(pointerWide, 300)
	sign := signs[1]
	onLeft, onRight := mui.Point{X: sign[0] - 70, Y: sign[1] + 25}, mui.Point{X: sign[0] + 70, Y: sign[1] + 25}
	// The wall behind moves a little with the pointer, by the hair's breadth of the seams of its panels: only what is of the sign
	// is as far apart as the levels that count.
	box := around(sign, 30)
	a, b := pointerShot(t, "none", stageDownload, &onLeft, false), pointerShot(t, "none", stageDownload, &onRight, false)
	if got := pixelsApartIn(a, b, box, 20); got < 20 {
		t.Errorf("the sign at (%v, %v) is the same with the pointer on its left as on its right: %d pixels apart, want 20 or more", sign[0], sign[1], got)
	}
}

// The tiles of the shelf rise for the pointer that is on them.
func TestTheTilesOfTheShelfRiseUnderThePointerThatComes(t *testing.T) {
	_, tile, _ := picture.ConveyorAnchors(pointerWide, 300)
	on, far := mui.Point{X: tile[0], Y: tile[1]}, mui.Point{X: 40, Y: 40}
	a, b := pointerShot(t, "none", stageDone, &far, false), pointerShot(t, "none", stageDone, &on, false)
	if got := pixelsApartIn(a, b, around(tile, 90), 2); got < 60 {
		t.Errorf("the shelf is the same with the pointer on it as far away: %d pixels apart, want 60 or more", got)
	}
}

// The pointer lights the air around it, where it is: the light is in the picture where the pointer was, and not where it was not.
func TestThePointerLightsTheAirAroundIt(t *testing.T) {
	left, right := mui.Point{X: 220, Y: 120}, mui.Point{X: 1020, Y: 120}
	a, b := pointerShot(t, "touch", stageDownload, &left, false), pointerShot(t, "touch", stageDownload, &right, false)
	nowhere := pointerShot(t, "touch", stageDownload, nil, false)
	box := func(p mui.Point) image.Rectangle {
		return image.Rect(int(p.X)-50, int(p.Y)-40, int(p.X)+50, int(p.Y)+40)
	}
	if got := pixelsApartIn(a, nowhere, box(left), 1); got < 200 {
		t.Errorf("the light of the pointer at (%v, %v) is %d pixels where it is, want 200 or more", left.X, left.Y, got)
	}
	if got := pixelsApartIn(a, nowhere, box(right), 6); got != 0 {
		t.Errorf("the light of the pointer at (%v, %v) is %d pixels at (%v, %v), where the pointer is not", left.X, left.Y, got, right.X, right.Y)
	}
	if got := pixelsApartIn(b, nowhere, box(right), 1); got < 200 {
		t.Errorf("the light of the pointer at (%v, %v) is %d pixels where it is, want 200 or more", right.X, right.Y, got)
	}
}

// A press makes a ring where it pressed, which the picture without it has not.
func TestAPressMakesARingWhereItPressed(t *testing.T) {
	at := mui.Point{X: 170, Y: 245}
	pressed, hovered := pointerShot(t, "ripple", stageDownload, &at, true), pointerShot(t, "ripple", stageDownload, &at, false)
	region := image.Rect(int(at.X)-120, int(at.Y)-45, int(at.X)+120, int(at.Y)+45)
	if got := pixelsApartIn(pressed, hovered, region, 0); got < 40 {
		t.Errorf("a press at (%v, %v) makes a ring of %d pixels there, want 40 or more", at.X, at.Y, got)
	}
}

// The room around the belt is a different picture where it is wide and where it is not: the helper stands in a room that has the
// lamps of its ceiling between the stations, and the stations are as much further apart as the room is wider.
func TestAWideRoomSpreadsTheStationsApart(t *testing.T) {
	narrow, narrowBays := picture.ConveyorSpread(360, 260)
	wide, wideBays := picture.ConveyorSpread(pointerWide, 300)
	if narrow != 1 || narrowBays != 0 {
		t.Errorf("the room is spread %v times, with %d bays, at 360 dp, want 1 and none", narrow, narrowBays)
	}
	if wide <= 1.3 || wideBays < 2 {
		t.Errorf("the room is spread %v times, with %d bays, at %d dp, want more than 1.3 and 2 bays", wide, wideBays, pointerWide)
	}
	signs, _, _ := picture.ConveyorAnchors(pointerWide, 300)
	// At the distances of the composition, the signs of the first and of the last station are a quarter of the width apart.
	if span := signs[3][0] - signs[0][0]; span < 0.35*pointerWide {
		t.Errorf("the signs of the first and the last station are %v dp apart at %d dp, want %v or more", span, pointerWide, 0.35*pointerWide)
	}
}

// phoneConveyor is the conveyor at the top of a page that scrolls, as the phone app shows it, which turns sideways only, with a line
// of text under it.
func phoneConveyor(t *testing.T) *drawing {
	t.Helper()
	spec := conveyorSpec(stages[stageDone].pipeline)
	spec.Sideways = true
	d := draw(t, 400, 600, false, false, func(k kit.Ctx) {
		mui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			mui.Column().Children(func() {
				picture.Activity(k, spec)
				mui.Box().Style(s.Height(900)).Children(func() { mui.Text("under the conveyor") })
			})
		})
	})
	d.elapse(8 * time.Second)
	return d
}

// swipe moves a finger from one point to another in steps, a frame for each, and waits for the picture to rest.
func swipe(d *drawing, from, to mui.Point) {
	d.tester.FingerDown(from)
	for step := float32(1); step <= 8; step++ {
		d.tester.Advance(16 * time.Millisecond)
		d.tester.FingerMove(mui.Point{X: from.X + (to.X-from.X)*step/8, Y: from.Y + (to.Y-from.Y)*step/8})
	}
	d.tester.Advance(16 * time.Millisecond)
	d.tester.FingerUp(to)
	d.elapse(8 * time.Second)
}

// textBelow is where the text under the conveyor is, which says whether the page scrolled.
func textBelow(t *testing.T, d *drawing) float32 {
	t.Helper()
	r, ok := d.tester.Find("under the conveyor")
	if !ok {
		t.Fatalf("the text under the conveyor is not there: %q", d.tester.Texts())
	}
	return r.Y
}

// A finger that swipes up over the conveyor scrolls the page and does not turn the picture, though it presses it and the picture
// wakes: once the page is scrolled back and the picture rests, it is the picture that it was.
func TestAFingerThatSwipesUpScrollsThePageAndDoesNotTurnTheConveyor(t *testing.T) {
	for _, drift := range []mui.Point{{X: 6, Y: -150}, {X: 40, Y: -150}} {
		d := phoneConveyor(t)
		before, shown := textBelow(t, d), d.tester.Image()
		from := mui.Point{X: 200, Y: 215}
		swipe(d, from, mui.Point{X: from.X + drift.X, Y: from.Y + drift.Y})
		if after := textBelow(t, d); after > before-100 {
			t.Errorf("a swipe by %v did not scroll the page: the text under the conveyor is at %v, from %v", drift, after, before)
		}
		d.tester.Scroll(mui.Point{X: 200, Y: 590}, 0, -10000)
		d.tester.MoveTo(mui.Point{X: 200, Y: 700})
		d.elapse(8 * time.Second)
		if got := pixelsApart(shown, d.tester.Image(), 0); got != 0 {
			t.Errorf("a swipe by %v turned the conveyor, or left a trace on it: %d pixels differ at rest", drift, got)
		}
		d.close()
	}
}

// A finger that swipes sideways turns the conveyor, and does not scroll the page.
func TestAFingerThatSwipesSidewaysTurnsTheConveyor(t *testing.T) {
	d := phoneConveyor(t)
	defer d.close()
	before, shown := textBelow(t, d), d.tester.Image()
	from := mui.Point{X: 120, Y: 215}
	swipe(d, from, mui.Point{X: from.X + 150, Y: from.Y + 8})
	if after := textBelow(t, d); after != before {
		t.Errorf("the swipe sideways scrolled the page from %v to %v", before, after)
	}
	if pixelsApart(shown, d.tester.Image(), 0) == 0 {
		t.Error("the conveyor did not turn")
	}
}

// A tap of a finger makes the ring of a press where it tapped, as a press of the mouse does.
func TestATapOfAFingerMakesARing(t *testing.T) {
	ring := func(tap bool) *image.RGBA {
		picture.OnlyConveyorDetail(t, "ripple")
		d := phoneConveyor(t)
		defer d.close()
		if tap {
			at := mui.Point{X: 90, Y: 235}
			d.tester.FingerDown(at)
			d.tester.Advance(40 * time.Millisecond)
			d.tester.FingerUp(at)
			d.elapse(250 * time.Millisecond)
		}
		return d.tester.Image()
	}
	region := image.Rect(0, 190, 200, 260)
	if got := pixelsApartIn(ring(true), ring(false), region, 0); got < 40 {
		t.Errorf("a tap makes a ring of %d pixels where it tapped, want 40 or more", got)
	}
}
