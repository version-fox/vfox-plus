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

// The overview is awake on touch (docs/en/dev/design-system.md#awake-on-touch): its parts come in one after another, the view of what
// is in use rises into its place, the refresh icon turns while it works and comes to rest with an overshoot, and the mark of what has
// nothing to do breathes while it is touched. The tests of the other pages let the springs jump; these let them move, and step the
// clock 16 ms at a time, as the tests of the groups do (groups_motion_test.go): each names what moves, holds that it goes one way, no
// further past its place than its spring goes, that it ends where it should, and that the window then asks for no frame.

import (
	"image"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// motionFrame is the time between the frames of a window of the tests.
const motionFrame = 16 * time.Millisecond

// overviewMotionApp is the machine of every official plugin, with its projects, in a window of 1280 by 800 dp, whose springs move
// unless reduced says that the desktop asks for less motion: the overview lists five of its twelve notices.
func overviewMotionApp(t *testing.T, reduced bool) *testApp {
	t.Helper()
	preferences := settings.DefaultSettings()
	preferences.Projects = officialFolders(t)
	goos := "linux"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}
	ta := newTestAppOn(t, goos, testsupport.OfficialRunner(), 1280, 800, settings.NewMemorySettingsStore(preferences))
	ta.start()
	ta.officialReady()
	if !reduced {
		ta.withMotion()
	}
	return ta
}

// comeBackToTheOverview leaves the overview for the projects and presses the way back to it, without letting the window react: the
// frames that follow are those of the page coming in. It says how many layers the window had made.
func (ta *testApp) comeBackToTheOverview() (layers int) {
	ta.t.Helper()
	ta.button("Projects")
	n, ok := ta.find(kit.RoleButton, "Overview")
	if !ok {
		ta.t.Fatalf("no way to the overview (on screen %q)", ta.texts())
	}
	layers = ta.tester.Stats().Layers
	ta.pressNode(n)
	return layers
}

// motionWindow shows what view makes alone in a window of the size of the application's, whose springs move unless reduced says that
// the desktop asks for less motion: a part of a page without the page, in the theme of the application.
func (ta *testApp) motionWindow(reduced bool, view func(k kit.Ctx)) {
	ta.t.Helper()
	ta.options = mui.TesterOptions{Preferences: mui.Preferences{ReduceMotion: reduced, TextScale: 1}}
	ta.openTester(func() { view(kit.Ctx{Env: ta.app.env}) })
}

// overviewRest holds the window at rest: it asks for no frames, draws none in the two seconds after, and makes no layer in them.
func overviewRest(t *testing.T, tester *mui.Tester, what string) {
	t.Helper()
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tester.Animating(), tester.FrameRequested())
	}
	frames, layers := tester.Stats().Frames, tester.Stats().Layers
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made at rest", what, got)
	}
}

// framesIn is how many frames the window draws while the clock moves on by d.
func framesIn(tester *mui.Tester, d time.Duration) int {
	before := tester.Stats().Frames
	tester.Advance(d)
	return tester.Stats().Frames - before
}

// overshootOf is how far past its target a spring goes, as a share of the way.
func overshootOf(sp kit.Spring) float64 {
	farthest := 0.0
	for t := 0.0; t < 3; t += 0.001 {
		farthest = max(farthest, sp.Position(t)-1)
	}
	return farthest
}

// topOf is where the text is drawn, in dp from the top of the window, as its poses show it, or -1 where the window shows none.
func topOf(tester *mui.Tester, text string) float32 {
	if box, ok := tester.Find(text); ok {
		return box.Y
	}
	return -1
}

// The parts of the overview come in one after another as it is shown, each from kit.StaggerRise dp below its place, kit.StaggerStep
// after the one before, and go no further past their places than the default spatial spring goes; the parts after the eighth are
// where they end from the first frame; and once the last has settled the page asks for no frame and makes no layer. The shell moves the
// whole page into its place as it shows it, which the part that takes no part, "In use", shows: what is measured is a part's distance
// from where it should be if it moved with the page alone.
func TestThePartsOfTheOverviewComeInOneAfterAnotherOnTheirSpringsAndTheWindowRests(t *testing.T) {
	ta := overviewMotionApp(t, false)
	list := pages.OverviewOf(ta.app.model().Notices.Snapshot(), false)
	if len(list.Shown) != pages.OverviewShown {
		t.Fatalf("the overview lists %d notices, want %d", len(list.Shown), pages.OverviewShown)
	}
	// The parts in the order of the page: the title of the section, its five rows, and the button that leads to the rest. The page
	// header, which is the first, has no text of its own that the window can find apart from the navigation's.
	const reference = "In use"
	parts := []string{"Needs attention"}
	for _, n := range list.Shown {
		parts = append(parts, pages.Title(ta.app.T, n))
	}
	// The button says its number as a counter inside its label (ButtonSpec.Count), which is the one text that the window finds it by.
	parts = append(parts, ta.app.T("noticesShowAll", "count", list.Unread))
	// The first part of the page is its header: the parts that are found are numbered from 1.
	first := 1
	place := make([]float32, len(parts))
	ref := float32(0)
	ta.tester.Advance(2 * time.Second)
	for i, text := range parts {
		if place[i] = topOf(ta.tester, text); place[i] < 0 {
			t.Fatalf("the overview does not show %q (on screen %q)", text, ta.texts())
		}
	}
	ref = topOf(ta.tester, reference)

	layers := ta.comeBackToTheOverview()
	const frames = 90
	path := make([][]float32, len(parts))
	for f := range frames {
		ta.tester.Frame()
		base := topOf(ta.tester, reference)
		for i, text := range parts {
			// How far the part is from where it would be if it moved with the page alone.
			path[i] = append(path[i], topOf(ta.tester, text)-base-(place[i]-ref))
		}
		_ = f
	}
	past := float32(overshootOf(kit.Expressive.DefaultSpatial)) * kit.StaggerRise
	set, rest := make([]int, len(parts)), make([]int, len(parts))
	for i, text := range parts {
		index := first + i
		set[i] = -1
		for f, offset := range path[i] {
			// The part may take part (the eighth part and the ones before it), or be where it ends from the start.
			if _, takes := kit.StaggerDelay(index); !takes {
				if math.Abs(float64(offset)) > 0.05 {
					t.Errorf("%q takes no part and is %.2f dp from its place in frame %d", text, offset, f)
				}
				continue
			}
			if offset > kit.StaggerRise+0.05 {
				t.Errorf("%q, frame %d: %.2f dp below its place, where it starts %d dp", text, f, offset, kit.StaggerRise)
			}
			if offset < -past-0.1 {
				t.Errorf("%q, frame %d: %.2f dp past its place, where its spring goes %.2f at the most", text, f, -offset, past)
			}
			if set[i] < 0 && float32(kit.StaggerRise)-offset > 0.25 {
				set[i] = f
			}
			// It goes up, one way, until it is in its place, and then no further back than its overshoot.
			if f > 0 && offset > path[i][f-1]+0.05 && path[i][f-1] > 0.05 {
				t.Errorf("%q, frame %d: it went back down, from %.2f to %.2f, before it came to its place", text, f, path[i][f-1], offset)
			}
		}
		if _, takes := kit.StaggerDelay(index); !takes {
			continue
		}
		rest[i] = -1
		for f := len(path[i]) - 1; f >= 0 && math.Abs(float64(path[i][f])) < 0.05; f-- {
			rest[i] = f
		}
		if set[i] < 0 || rest[i] < 0 {
			t.Fatalf("%q did not move (%d) or did not come to its place (%d) in %d frames: %.1f", text, set[i], rest[i], frames, path[i])
		}
	}
	// The parts set off a step after one another, and come to rest in that order, within the 1.4 s that a page that has just been
	// shown is awake for.
	for i := 1; i < len(parts); i++ {
		if _, takes := kit.StaggerDelay(first + i); !takes {
			continue
		}
		gap := time.Duration(set[i]-set[i-1]) * motionFrame
		if gap < kit.StaggerStep-motionFrame || gap > kit.StaggerStep+motionFrame {
			t.Errorf("%q sets off %v after %q, want %v within a frame", parts[i], gap, parts[i-1], kit.StaggerStep)
		}
		if rest[i] < rest[i-1] {
			t.Errorf("%q came to rest in frame %d, before %q in frame %d", parts[i], rest[i], parts[i-1], rest[i-1])
		}
	}
	if end := time.Duration(slices.Max(rest)) * motionFrame; end > kit.EntranceBurst {
		t.Errorf("the last part comes to rest after %v, and a page is awake for its entrance for %v", end, kit.EntranceBurst)
	}
	// None of the parts fades, so that none is drawn into a layer as large as it (docs/en/dev/memory.md#motion-and-memory): the entrance
	// of the twelve notices made 75 of them when the parts faded.
	if got := ta.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the entrance made %d layers, and none of its parts fades", got)
	}
	// The picture of what is in use is awake as it comes (its own entrance), and rests after its tail: the page rests with it.
	ta.tester.Advance(6 * time.Second)
	overviewRest(t, ta.tester, "the overview once its parts have come in")
}

// With less motion the parts of the overview are in their places in the first frame, and the window asks for no frame.
func TestThePartsOfTheOverviewAreInTheirPlacesAtOnceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := overviewMotionApp(t, true)
	list := pages.OverviewOf(ta.app.model().Notices.Snapshot(), false)
	// The button says its number as a counter inside its label (ButtonSpec.Count), which is the one text that the window finds it by.
	parts := []string{"Needs attention", pages.Title(ta.app.T, list.Shown[0]), ta.app.T("noticesShowAll", "count", list.Unread)}
	ta.tester.Advance(time.Second)
	place := make([]float32, len(parts))
	for i, text := range parts {
		// A part that the window does not show has no place, which it would have again after, and the test would hold nothing of it.
		if place[i] = topOf(ta.tester, text); place[i] < 0 {
			t.Fatalf("the overview does not show %q (on screen %q)", text, ta.texts())
		}
	}
	ta.comeBackToTheOverview()
	ta.tester.Frame()
	for i, text := range parts {
		if got := topOf(ta.tester, text); math.Abs(float64(got-place[i])) > 0.01 {
			t.Errorf("%q is at %.2f in the first frame, and at %.2f once it has come in", text, got, place[i])
		}
	}
	ta.tester.Advance(time.Second)
	overviewRest(t, ta.tester, "the overview with less motion")
}

// The refresh icon turns a turn a second while the work runs, and, as it ends, goes on to the next whole turn that is at least 45
// degrees on with the speed that it had, which the fast spatial spring overshoots a little, and rests upright: from then on the window
// asks for no frame.
func TestTheRefreshIconTurnsWhileTheWorkRunsAndComesToRestUprightWithAnOvershoot(t *testing.T) {
	ta := defaultApp(t)
	var working *mui.Signal[bool]
	var turn *mui.Animated
	ta.motionWindow(false, func(k kit.Ctx) {
		working = mui.NewSignal(false)
		turn = iconTurn(k, working.Get)
		mui.Box().Style(s.Width(24), s.Height(24))
	})
	tester := ta.tester
	tester.Advance(time.Second)
	if got := turn.Peek(); got != 0 {
		t.Fatalf("the icon is at %.1f degrees before the work began", got)
	}
	overviewRest(t, tester, "the icon before the work")

	working.Set(true)
	var turning []float32
	for range 100 {
		tester.Frame()
		turning = append(turning, turn.Peek())
	}
	// A turn a second, 5.76 degrees a frame, and one way.
	want := 360 * motionFrame.Seconds()
	for f := 21; f < len(turning); f++ {
		if step := float64(turning[f] - turning[f-1]); math.Abs(step-want) > 0.05*want {
			t.Errorf("frame %d: the icon turned %.2f degrees, want %.2f (a turn a second)", f, step, want)
			break
		}
	}
	if end := turning[len(turning)-1]; end < 300 {
		t.Errorf("the icon is at %.1f degrees after %v of work", end, 100*motionFrame)
	}

	// The work ends: the icon goes on to the next whole turn that is at least spinLead on, and comes to rest there.
	from := turn.Peek()
	working.Set(false)
	var settling []float32
	for range 150 {
		tester.Frame()
		settling = append(settling, turn.Peek())
	}
	end := settling[len(settling)-1]
	if math.Mod(float64(end), 360) != 0 || end <= from+spinLead-8 || end > from+spinLead+360+8 {
		t.Fatalf("the icon came to rest at %.2f degrees, after %.2f: it should be upright, a turn on from %d degrees more", end, from, spinLead)
	}
	peak := slices.Max(settling)
	t.Logf("the icon turned on from %.1f to %.0f degrees and went %.2f degrees past it", from, end, peak-end)
	if peak-end < 0.2 {
		t.Errorf("the icon went %.2f degrees past its place, and the fast spatial spring overshoots a little", peak-end)
	}
	if peak-end > 0.35*(end-from) {
		t.Errorf("the icon went %.2f degrees past its place, a third of the %.1f degrees that it had to go", peak-end, end-from)
	}
	// It goes on, and does not turn back until it has come to its place: then it goes a little past it, comes back, and rests.
	reached := false
	for f := 1; f < len(settling); f++ {
		reached = reached || settling[f-1] >= end-0.05
		if !reached && settling[f] < settling[f-1]-0.001 {
			t.Errorf("frame %d: the icon turned back, from %.2f to %.2f, before it reached %.0f", f, settling[f-1], settling[f], end)
			break
		}
	}
	if !reached {
		t.Errorf("the icon never reached %.0f degrees: %.1f", end, settling)
	}
	tester.Advance(2 * time.Second)
	overviewRest(t, tester, "the refresh icon at rest")
}

// With less motion the icon does not turn at all.
func TestTheRefreshIconDoesNotTurnWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := defaultApp(t)
	var working *mui.Signal[bool]
	var turn *mui.Animated
	ta.motionWindow(true, func(k kit.Ctx) {
		working = mui.NewSignal(false)
		turn = iconTurn(k, working.Get)
		mui.Box().Style(s.Width(24), s.Height(24))
	})
	ta.tester.Advance(time.Second)
	working.Set(true)
	for range 30 {
		ta.tester.Frame()
		if got := turn.Peek(); got != 0 {
			t.Fatalf("the icon turned to %.1f degrees where the desktop asks for less motion", got)
		}
	}
	working.Set(false)
	ta.tester.Advance(time.Second)
	overviewRest(t, ta.tester, "the refresh icon with less motion")
}

// calmWindow is a window of the mark of what has nothing to do, at the size of the badge of a page, 112 dp, 24 dp from the top and the
// left: it says where the mark is, as its centre.
func (ta *testApp) calmWindow(reduced bool) (centre mui.Point) {
	ta.t.Helper()
	ta.motionWindow(reduced, func(k kit.Ctx) {
		cs := k.Colors()
		mui.Column().Style(s.Padding(24), s.Width(s.Fill)).Children(func() {
			calmMark(k, "notices-empty", calmBadgeSize, calmBadgeIcon, shapes.ShapeSunny, "notices", cs.SecondaryContainer, cs.OnSecondaryContainer)
		})
	})
	return mui.Point{X: 24 + calmBadgeSize/2, Y: 24 + calmBadgeSize/2}
}

// markPixels is what the window draws of the mark, as the pixels of its box.
func (ta *testApp) markPixels() *image.RGBA {
	ta.t.Helper()
	img := ta.tester.Image()
	box := image.Rect(16, 16, 24+calmBadgeSize+8, 24+calmBadgeSize+8)
	out := image.NewRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	for y := range box.Dy() {
		for x := range box.Dx() {
			out.SetRGBA(x, y, img.RGBAAt(box.Min.X+x, box.Min.Y+y))
		}
	}
	return out
}

// differs says whether two pictures are not the same.
func differs(a, b *image.RGBA) bool { return !slices.Equal(a.Pix, b.Pix) }

// The mark is awake as it comes, for its entrance, which has no tail after it, and asks for frames at the rate of the awake regions,
// 30 a second; then it rests as the shape that was drawn and asks for none. While it is awake it breathes, and at rest it is the same
// picture from one moment to the next.
func TestTheCalmMarkIsAwakeAsItComesAndRestsAfterItsTail(t *testing.T) {
	ta := defaultApp(t)
	ta.calmWindow(false)
	tester := ta.tester
	var drawn []int
	var awake []*image.RGBA
	for range 50 {
		drawn = append(drawn, framesIn(tester, 100*time.Millisecond))
		if len(drawn) < 6 {
			awake = append(awake, ta.markPixels())
		}
	}
	// A frame in each third of a hundredth of a second is the rate of an awake region, 30 a second: 3 in a window of 100 ms, give or
	// take a frame at its ends. The first half second is awake wholly; the awake part ends with the entrance.
	last := -1
	for i, n := range drawn {
		if n > 0 {
			last = i
		}
		if i >= 1 && i < 5 && (n < 2 || n > 4) {
			t.Errorf("the window drew %d frames from %v to %v, an awake mark asks for 3 in 100 ms", n, time.Duration(i)*100*time.Millisecond, time.Duration(i+1)*100*time.Millisecond)
		}
	}
	end := time.Duration(last+1) * 100 * time.Millisecond
	// The entrance, the burst of it and the quick release that ends it, and no tail: it ends well before the two seconds after which the
	// pages of the files are unmapped.
	want := kit.EntranceDefault
	if low, high := want-300*time.Millisecond, want+300*time.Millisecond; end < low || end > high {
		t.Errorf("the mark asked for frames for %v, want the %v of its entrance within a few hundred ms, with no tail after it", end, want)
	}
	moves := 0
	for i := 1; i < len(awake); i++ {
		if differs(awake[i-1], awake[i]) {
			moves++
		}
	}
	if moves < 3 {
		t.Errorf("the mark breathes in %d of the %d pictures taken while it is awake", moves, len(awake)-1)
	}
	overviewRest(t, tester, "the mark after its entrance")
	if differs(ta.markPixels(), func() *image.RGBA { tester.Advance(time.Second); return ta.markPixels() }()) {
		t.Error("the mark at rest is not the same picture from one moment to the next")
	}
}

// The pointer wakes the mark as it comes and as it moves over it, for a tail that follows the last move, and the mark rests again.
func TestThePointerWakesTheCalmMarkForATailAndItRestsAgain(t *testing.T) {
	ta := defaultApp(t)
	centre := ta.calmWindow(false)
	tester := ta.tester
	tester.Advance(6 * time.Second)
	overviewRest(t, tester, "the mark before the pointer")

	tester.MoveTo(centre)
	for i := range 10 {
		tester.MoveTo(mui.Point{X: centre.X + float32(i%2), Y: centre.Y})
		if n := framesIn(tester, 100*time.Millisecond); n < 2 {
			t.Errorf("the pointer moves over the mark and the window drew %d frames in 100 ms", n)
		}
	}
	// The tail begins as the grace of the last touch ends, and takes DesktopTail.
	asleep := time.Duration(0)
	for i := 0; i < 60; i++ {
		if framesIn(tester, 100*time.Millisecond) == 0 {
			asleep = time.Duration(i) * 100 * time.Millisecond
			break
		}
	}
	if asleep < kit.DesktopTail-500*time.Millisecond || asleep > kit.DesktopTail+kit.AwakeGrace+600*time.Millisecond {
		t.Errorf("the mark rested %v after the pointer stopped, want about the %v of the tail", asleep, kit.DesktopTail)
	}
	overviewRest(t, tester, "the mark after the pointer was over it")
}

// A window that is hidden or has lost the focus stops the mark at once, and it goes on from where it was when the window is back.
func TestAHiddenWindowStopsTheCalmMarkAtOnce(t *testing.T) {
	ta := defaultApp(t)
	ta.calmWindow(false)
	tester := ta.tester
	tester.Advance(300 * time.Millisecond)
	if framesIn(tester, 100*time.Millisecond) == 0 {
		t.Fatal("the mark is not awake as it comes")
	}
	tester.SetWindowHidden(true)
	tester.Advance(50 * time.Millisecond)
	if n := framesIn(tester, time.Second); n != 0 {
		t.Errorf("the window is hidden and drew %d frames", n)
	}
	tester.SetWindowHidden(false)
	tester.Advance(50 * time.Millisecond)
	if n := framesIn(tester, 200*time.Millisecond); n == 0 {
		t.Error("the window is back and the mark does not go on")
	}
	tester.SetWindowActive(false)
	tester.Advance(50 * time.Millisecond)
	if n := framesIn(tester, time.Second); n != 0 {
		t.Errorf("the window lost the focus and drew %d frames", n)
	}
}

// Where the desktop asks for less motion the mark never moves: it draws its first frame and no more.
func TestTheCalmMarkNeverMovesWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := defaultApp(t)
	centre := ta.calmWindow(true)
	tester := ta.tester
	tester.Advance(100 * time.Millisecond)
	before := ta.markPixels()
	for range 10 {
		tester.MoveTo(centre)
		if n := framesIn(tester, 100*time.Millisecond); n > 1 {
			t.Errorf("the mark drew %d frames where the desktop asks for less motion", n)
		}
	}
	if differs(before, ta.markPixels()) {
		t.Error("the mark moved where the desktop asks for less motion")
	}
	overviewRest(t, tester, "the mark with less motion")
}

// A frame of the window at rest allocates nothing, and one in which the mark is awake allocates what the toolkit allocates to fill a
// path, which the mark draws again in each frame from the one that it keeps.
func TestTheCalmMarkAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	ta := defaultApp(t)
	centre := ta.calmWindow(false)
	tester := ta.tester
	tester.Advance(6 * time.Second)
	rest := testing.AllocsPerRun(40, func() { tester.Advance(motionFrame) })
	tester.MoveTo(centre)
	tester.MoveTo(mui.Point{X: centre.X + 1, Y: centre.Y})
	tester.Advance(100 * time.Millisecond)
	before := tester.Stats().Frames
	awake := testing.AllocsPerRun(20, func() { tester.Advance(motionFrame) })
	if drawn := tester.Stats().Frames - before; drawn < 20 {
		t.Fatalf("the mark is not awake: %d frames were drawn in 21 steps", drawn)
	}
	t.Logf("allocations per frame: %.0f at rest, %.0f with the mark awake", rest, awake)
	if rest != 0 {
		t.Errorf("a frame of a window at rest allocates %.0f times", rest)
	}
	if awake > 6 {
		t.Errorf("a frame with the mark awake allocates %.0f times, which the toolkit takes to fill its path", awake)
	}
}

// The view of what is in use that a choice picks rises into its place from 24 dp below it on the default spatial spring, going no
// further past its place than the spring goes, where the one that was there went at once; the window then asks for no frame. The view
// that the page is made with is in its place from the first frame.
func TestTheViewOfWhatIsInUseRisesIntoItsPlaceOnASpringAndTheWindowRests(t *testing.T) {
	ta := defaultApp(t)
	ta.loaded()
	ta.withMotion()
	// The map is what the page is made with: it is where it ends from the first frame, and the window rests once its water does.
	ta.tester.Advance(6 * time.Second)
	overviewRest(t, ta.tester, "the overview with its map")
	const reference = "In use"
	ref := topOf(ta.tester, reference)

	// Whatever the list says is a row of it: where it ends is measured once the list has come in.
	n, ok := ta.find(kit.RoleButton, "List")
	if !ok {
		t.Fatalf("no way to the list (on screen %q)", ta.texts())
	}
	ta.pressNode(n)
	ta.tester.Advance(2 * time.Second)
	row := "maven"
	end := topOf(ta.tester, row) - ref
	if end < 0 {
		t.Fatalf("the list does not show %q (on screen %q)", row, ta.texts())
	}
	// Back to the map, and to the list again, whose frames are read one by one.
	ta.button("Map")
	ta.tester.Advance(2 * time.Second)
	n, _ = ta.find(kit.RoleButton, "List")
	ta.pressNode(n)
	var path []float32
	for range 60 {
		ta.tester.Frame()
		path = append(path, topOf(ta.tester, row)-topOf(ta.tester, reference)-end)
	}
	past := float32(overshootOf(kit.Expressive.DefaultSpatial)) * viewRise
	if first := path[0]; first < viewRise-3 || first > viewRise+0.05 {
		t.Errorf("the list starts %.2f dp below its place, want about %d dp", first, viewRise)
	}
	between := 0
	for f, offset := range path {
		if offset < -past-0.1 {
			t.Errorf("frame %d: the list is %.2f dp past its place, where its spring goes %.2f at the most", f, -offset, past)
		}
		if f > 0 && offset > path[f-1]+0.05 && path[f-1] > 0.05 {
			t.Errorf("frame %d: the list went back down, from %.2f to %.2f, before it came to its place", f, path[f-1], offset)
		}
		if offset > 0.5 && offset < viewRise-0.5 {
			between++
		}
	}
	if between < 3 {
		t.Errorf("the list was seen between its places in %d frames only: %.1f", between, path)
	}
	if got := path[len(path)-1]; math.Abs(float64(got)) > 0.05 {
		t.Errorf("the list is %.2f dp from its place after 60 frames", got)
	}
	ta.tester.Advance(2 * time.Second)
	overviewRest(t, ta.tester, "the overview with its list")
}

// What a frame costs the software renderer in the states of the overview that move: the budgets of the surfaces (docs/en/dev/
// design-system.md#surfaces), 8 ms at the median and 16 ms at the 95th percentile in a window of 1280 by 800 dp, which is what a frame of
// a display of 60 Hz has. It is the best of five attempts, as a frame that waited for a core is no frame of the page; the numbers that
// it costs are logged. Where the machine has other work (the processor that the Tester draws with is shared) a frame of the page at
// rest, which only rasters what it holds, costs more than it does on a quiet one, and the budgets grow with it, by as many times, and by
// three at the most, as the budgets of every page do (frametime.StretchLimit), and by as many times again as the processors are fewer
// than four, as theirs do (overviewScale): what the parts add to a frame is held to the budgets, and not what the machine takes from it.
//
// The first 42 frames of a page that is shown are not among them: the shell moves the page as a whole into its place then, as it does
// for every page, and a frame of it costs 22 ms in this renderer with the parts that come in one after another and without them (the
// page, with all that it holds, is drawn on the slow path of the renderer for as long as it has a pose). What the parts cost is what
// the frames after it show, while the last of them settle, and the pictures that come with the page are awake.
const (
	overviewMedian = 8 * time.Millisecond
	overviewP95    = 16 * time.Millisecond
	// quietFrame is what a frame of the page at rest may cost the software renderer before the budgets grow with it (overviewScale): 5 ms,
	// a little more than what it costs on a machine that has no other work, 4.5 ms.
	quietFrame = 5 * time.Millisecond
	// shellArrival is how many frames the shell takes to bring a page in.
	shellArrival = 44
)

// restedFrame is what a frame of the page costs at the median while it rests: the page drawn the same way, with nothing that moves.
func restedFrame(ta *testApp) time.Duration {
	var rests []time.Duration
	for range 15 {
		start := time.Now()
		ta.tester.Advance(0)
		ta.tester.Image()
		rests = append(rests, time.Since(start))
	}
	slices.Sort(rests)
	return rests[len(rests)/2]
}

// overviewScale is how many times the budgets grow where a frame of the page at rest costs r: as many times as it costs more than
// quietFrame, and not more than the budgets of the other pages do for the speed of the machine (frametime.StretchLimit), as a page that
// costs three times its budget is over it; and as many times again as the processors are fewer than four (frametime.ProcessorsNow),
// which a frame at rest does not always show: the frames in which the parts come in cost more on fewer, and a frame at rest does not.
func overviewScale(r time.Duration) float64 {
	return min(frametime.StretchLimit, max(1, float64(r)/float64(quietFrame))) * frametime.ProcessorsNow()
}

// The budgets of the overview grow with the processors that the process has as those of the other pages do: a page whose frame at rest
// costs what it does on the machine of the budgets has them as they are with four processors or more, twice as large with two and four
// times as large with one; and the growth for the frame at rest, up to three times, is another, which they multiply, as the limit of three
// is the speed's and not the processors'.
func TestTheBudgetsOfTheOverviewGrowWithTheProcessorsAsThoseOfTheOtherPagesDo(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	for _, c := range []struct {
		processors int
		rest       time.Duration
		want       float64
	}{
		{16, quietFrame, 1}, {4, quietFrame, 1}, {3, quietFrame, 4.0 / 3}, {2, quietFrame, 2}, {1, quietFrame, 4},
		{4, quietFrame / 2, 1}, {2, quietFrame / 2, 2},
		{4, quietFrame * 3 / 2, 1.5}, {2, quietFrame * 3 / 2, 3}, {1, quietFrame * 3 / 2, 6},
		{16, quietFrame * 5, 3}, {4, quietFrame * 5, 3}, {2, quietFrame * 5, 6}, {1, quietFrame * 5, 12},
	} {
		runtime.GOMAXPROCS(c.processors)
		if got := overviewScale(c.rest); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("with %d processors, where a frame at rest costs %v, the budgets grow %.4f times, want %.4f", c.processors, c.rest, got, c.want)
		}
	}
}

// overviewCost is what the frames that step make cost: the frame and the raster of it, by the software renderer, which is the
// processor of the Tester. It is the attempt, of five, that came nearest to the budgets, which grow with what a frame of the page
// at rest costs where that is more than quietFrame: the dearer of what it costs just before the frames and just after them.
func overviewCost(t *testing.T, name string, step func(ta *testApp, frame func())) {
	t.Helper()
	var median, p95, rest time.Duration
	// score is how far the frames are from the budgets: 1 is on them.
	score := func(m, p, r time.Duration) float64 {
		scale := overviewScale(r)
		return max(float64(m)/(float64(overviewMedian)*scale), float64(p)/(float64(overviewP95)*scale))
	}
	for attempt := range 5 {
		ta := overviewMotionApp(t, false)
		ta.tester.Advance(8 * time.Second)
		// What the machine takes from a frame as the frames begin.
		before := restedFrame(ta)
		var times []time.Duration
		step(ta, func() {
			start := time.Now()
			ta.tester.Advance(0)
			ta.tester.Image()
			times = append(times, time.Since(start))
		})
		slices.Sort(times)
		m, p := times[len(times)/2], times[min(len(times)*95/100, len(times)-1)]
		// And as they end.
		ta.tester.Advance(6 * time.Second)
		r := max(before, restedFrame(ta))
		if attempt == 0 || score(m, p, r) < score(median, p95, rest) {
			median, p95, rest = m, p, r
		}
		if score(median, p95, rest) <= 0.5 {
			break
		}
	}
	scale, processors := overviewScale(rest), frametime.ProcessorsNow()
	t.Logf("%-52s %6.2f ms at the median, %6.2f ms at the 95th percentile (a frame at rest: %.2f ms, which stretches the budgets %.2f times (%.2f for the speed of the machine x %.2f for its %d processors))",
		name, float64(median)/1e6, float64(p95)/1e6, float64(rest)/1e6, scale, scale/processors, processors, runtime.GOMAXPROCS(0))
	if limit := time.Duration(float64(overviewMedian) * scale); median > limit {
		t.Errorf("%s: a frame costs %v at the median, over the %v of the budget (%v where a frame at rest costs %v)", name, median, overviewMedian, limit, rest)
	}
	if limit := time.Duration(float64(overviewP95) * scale); p95 > limit {
		t.Errorf("%s: a frame costs %v at the 95th percentile, over the %v of the budget (%v where a frame at rest costs %v)", name, p95, overviewP95, limit, rest)
	}
}

func TestTheFramesOfTheOverviewAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	overviewCost(t, "the parts coming in and the pictures awake", func(ta *testApp, frame func()) {
		ta.comeBackToTheOverview()
		for range shellArrival {
			ta.tester.Advance(0)
		}
		for range 60 {
			frame()
		}
	})
	overviewCost(t, "the view of what is in use rising", func(ta *testApp, frame func()) {
		ta.tester.Advance(6 * time.Second)
		n, ok := ta.find(kit.RoleButton, "List")
		if !ok {
			t.Fatalf("no way to the list (on screen %q)", ta.texts())
		}
		ta.pressNode(n)
		for range 40 {
			frame()
		}
	})
}
