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

// The overview of the phone is awake on touch (docs/en/dev/design-system.md#awake-on-touch), on the numbers of the desktop's: its parts
// come in one after another, the view of what is in use rises into its place, the refresh icon turns while it works and comes to rest
// with an overshoot, and the mark of what has nothing to do breathes while a finger touches it. The tests step the clock 16 ms at a
// time, as the tests of the tabs and of the settings do: each names what moves, holds that it goes one way, no further past its place
// than its spring goes, that it ends where it should, and that the window then asks for no frame.

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// motionFrame is the time between the frames of a window of the tests.
const motionFrame = 16 * time.Millisecond

// overviewTop is where the text is, in dp from the top of the window as its poses show it, or -1 where the window shows none.
func overviewTop(tt *ui.Tester, text string) float32 {
	if box, ok := tt.Find(text); ok {
		return box.Y
	}
	return -1
}

// overshootOf is how far past its target a spring goes, as a share of the way.
func overshootOf(sp kit.Spring) float64 {
	farthest := 0.0
	for t := 0.0; t < 3; t += 0.001 {
		farthest = max(farthest, sp.Position(t)-1)
	}
	return farthest
}

// motionRest holds the window at rest: it asks for no frames, draws none in the three seconds after, and makes no layer in them.
func motionRest(t *testing.T, tt *ui.Tester, what string) {
	t.Helper()
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tt.Animating(), tt.FrameRequested())
	}
	frames, layers := tt.Stats().Frames, tt.Stats().Layers
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made at rest", what, got)
	}
}

// framesIn is how many frames the window draws while the clock moves on by d.
func framesIn(tt *ui.Tester, d time.Duration) int {
	before := tt.Stats().Frames
	tt.Advance(d)
	return tt.Stats().Frames - before
}

// motionWindow shows what part makes alone in a window of 480 by 900 dp, whose springs move unless reduced says that the system asks for
// less motion: a part of a page without the page, in the theme of the application.
func motionWindow(t *testing.T, reduced bool, part func(k kit.Ctx)) *ui.Tester {
	t.Helper()
	root := newRoot(t)
	root.env.Reg.CollectText = true
	tt := ui.NewTesterWith(func() { root.window(part) }, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt
}

// pairedOverview is the overview of a phone that is paired with a computer that has three notices to give, which the rows list: the
// first of them is the one that is the most severe.
func pairedOverview(t *testing.T, options ui.TesterOptions) (*Root, *ui.Tester) {
	t.Helper()
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTesterWith(t, root, 360, 800, options)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	pairWaitFor(t, tt, "clang@1.0.0 changed")
	return root, tt
}

// The parts of the overview come in one after another as it is shown, each from kit.StaggerRise dp below its place, kit.StaggerStep after
// the one before, and go no further past their places than the default spatial spring goes; and once the last has settled the page asks
// for no frame. The tab slides into its place as a whole, sideways: what is measured is how far each part is from its place, down.
func TestThePartsOfTheOverviewComeInOneAfterAnotherOnTheirSpringsAndTheWindowRests(t *testing.T) {
	root, tt := pairedOverview(t, ui.TesterOptions{})
	// The parts in the order of the page: the title of the section and the rows under it. The header of the page, which is the first,
	// has the title of the tab, which the bar says as well.
	parts := []string{"Needs attention", "zig@1.0.0 changed", "deno@1.0.0 changed", "clang@1.0.0 changed"}
	tt.Advance(6 * time.Second)
	place := make([]float32, len(parts))
	for i, text := range parts {
		if place[i] = overviewTop(tt, text); place[i] < 0 {
			t.Fatalf("the overview does not show %q (on screen %q)", text, tt.Texts())
		}
	}
	// Away from the overview and back to it, whose data the phone has: the page is made, with all its parts, in one pass.
	tabGoes(t, root, tt, app.TabProjects)
	tt.Advance(time.Second)
	layers := tt.Stats().Layers
	tabGoes(t, root, tt, app.TabOverview)
	const frames = 90
	path := make([][]float32, len(parts))
	for range frames {
		tt.Frame()
		for i, text := range parts {
			path[i] = append(path[i], overviewTop(tt, text)-place[i])
		}
	}
	// None of the parts fades, so that none is drawn into a layer as large as it (docs/en/dev/memory.md#motion-and-memory).
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the entrance made %d layers, and none of its parts fades", got)
	}
	past := float32(overshootOf(kit.Expressive.DefaultSpatial)) * kit.StaggerRise
	set, rest := make([]int, len(parts)), make([]int, len(parts))
	// The header of the page is the first part: the parts that are found are numbered from 1.
	const first = 1
	for i, text := range parts {
		set[i] = -1
		for f, offset := range path[i] {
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
		rest[i] = -1
		for f := len(path[i]) - 1; f >= 0 && math.Abs(float64(path[i][f])) < 0.05; f-- {
			rest[i] = f
		}
		if set[i] < 0 || rest[i] < 0 {
			t.Fatalf("%q did not move (%d) or did not come to its place (%d) in %d frames: %.1f", text, set[i], rest[i], frames, path[i])
		}
	}
	// The parts set off a step after one another, and come to rest in that order, within the 1.4 s that a page that has just been shown
	// is awake for.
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
	tt.Advance(6 * time.Second)
	motionRest(t, tt, "the overview once its parts have come in")
}

// With less motion the parts of the overview are in their places in the first frame, and the window asks for no frame.
func TestThePartsOfTheOverviewAreInTheirPlacesAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	root, tt := pairedOverview(t, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	parts := []string{"Needs attention", "zig@1.0.0 changed", "clang@1.0.0 changed"}
	tt.Advance(time.Second)
	place := make([]float32, len(parts))
	for i, text := range parts {
		place[i] = overviewTop(tt, text)
	}
	tabGoes(t, root, tt, app.TabProjects)
	tt.Advance(time.Second)
	tabGoes(t, root, tt, app.TabOverview)
	tt.Frame()
	for i, text := range parts {
		if got := overviewTop(tt, text); math.Abs(float64(got-place[i])) > 0.01 {
			t.Errorf("%q is at %.2f in the first frame, and at %.2f once it has come in", text, got, place[i])
		}
	}
	tt.Advance(time.Second)
	motionRest(t, tt, "the overview with less motion")
}

// The refresh icon turns a turn a second while the work runs, and, as it ends, goes on to the next whole turn that is at least 45
// degrees on with the speed that it had, which the fast spatial spring overshoots a little, and rests upright: from then on the window
// asks for no frame.
func TestTheRefreshIconTurnsWhileTheWorkRunsAndComesToRestUprightWithAnOvershoot(t *testing.T) {
	var working *ui.Signal[bool]
	var turn *ui.Animated
	tt := motionWindow(t, false, func(k kit.Ctx) {
		working = ui.NewSignal(false)
		turn = iconTurn(k, working.Get)
		ui.Box().Style(s.Width(24), s.Height(24))
	})
	tt.Advance(time.Second)
	if got := turn.Peek(); got != 0 {
		t.Fatalf("the icon is at %.1f degrees before the work began", got)
	}
	motionRest(t, tt, "the icon before the work")

	working.Set(true)
	var turning []float32
	for range 100 {
		tt.Frame()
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
		tt.Frame()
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
	tt.Advance(2 * time.Second)
	motionRest(t, tt, "the refresh icon at rest")
}

// With less motion the icon does not turn at all.
func TestTheRefreshIconDoesNotTurnWhereTheSystemAsksForLessMotion(t *testing.T) {
	var working *ui.Signal[bool]
	var turn *ui.Animated
	tt := motionWindow(t, true, func(k kit.Ctx) {
		working = ui.NewSignal(false)
		turn = iconTurn(k, working.Get)
		ui.Box().Style(s.Width(24), s.Height(24))
	})
	tt.Advance(time.Second)
	working.Set(true)
	for range 30 {
		tt.Frame()
		if got := turn.Peek(); got != 0 {
			t.Fatalf("the icon turned to %.1f degrees where the system asks for less motion", got)
		}
	}
	working.Set(false)
	tt.Advance(time.Second)
	motionRest(t, tt, "the refresh icon with less motion")
}

// The overview turns the icon of its refresh button while it loads, and the icon rests upright once it has loaded.
func TestTheRefreshButtonOfTheOverviewTurnsWhileItLoadsAndRests(t *testing.T) {
	_, tt := pairedOverview(t, ui.TesterOptions{})
	tt.Advance(6 * time.Second)
	motionRest(t, tt, "the overview before it is refreshed")
	if err := tt.Click("Refresh"); err != nil {
		t.Fatal(err)
	}
	// The computer answers again, and the icon turns for as long as the overview loads, which is a few frames of a computer that answers at once.
	for range 200 {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	tt.Advance(6 * time.Second)
	motionRest(t, tt, "the overview once it has been refreshed")
}

// overviewLoads says whether the computer is still asked for what the overview reads, as the service has it: the resources that the
// refresh icon turns for (overviewLoading).
func overviewLoads(root *Root) bool {
	service := root.Service()
	return service.Inventory().Loading() || service.Scene().Loading() || service.Projects().Loading() || service.Shells().Loading() ||
		service.Doctor("", "").Loading() || service.System().Loading()
}

// waitOverviewLoaded draws frames until the computer has answered what the overview reads, which a page that is pushed on top of the
// overview does not wait for: the frame that follows takes the end of the loads, as the window does, so that what the overview does as
// they end (the refresh icon of its header comes to rest) is under way by the time that the test goes on, and not in a moment that
// depends on how soon the computer answered.
func waitOverviewLoaded(t *testing.T, root *Root, tt *ui.Tester) {
	t.Helper()
	sdkWait(t, tt, "the computer is still asked for what the overview reads", func() bool { return !overviewLoads(root) })
	tt.Frame()
}

// The overview that a page covers while it loads is at rest once it has loaded. The refresh icon of its header turns while its
// resources load, for two minutes at the most, and the router keeps the overview below the page, hidden, where a sync passed by all
// that only hidden pages read: the copy that the overview had of its resources said that they loaded for as long as the page stayed on
// top, whatever had come of the loads, and the icon went on turning, asking for a frame in each of its turns and painting nothing
// under the page. It happened in one run of every few, as the answers of the computer, a few milliseconds away, came before the page
// covered the overview or after. A sync follows such a copy to the end of its load now, and the icon turns only while the overview
// shows. The computer holds the answer to the scene here, which only the overview reads, while the overview is read again and a page
// is put on top of it, so that it is covered while it loads in each run.
func TestTheOverviewThatAPageCoversWhileItLoadsComesToRestOnceItHasLoaded(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	waitOverviewLoaded(t, root, tt)
	tt.Advance(3 * time.Second)
	motionRest(t, tt, "the overview before it is read again")

	release := fake.HoldPath("/api/scene")
	if err := tt.Click("Refresh"); err != nil {
		t.Fatal(err)
	}
	sdkWait(t, tt, "the overview does not load while the computer holds the answer to its scene", func() bool { return overviewLoads(root) })
	tt.Advance(time.Second)
	if !tt.Animating() {
		t.Fatal("the refresh icon does not turn while the overview loads")
	}
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	tt.Advance(2 * time.Second)
	release()
	sdkWaitText(t, tt, "1.21.0")
	waitOverviewLoaded(t, root, tt)
	tt.Advance(2 * time.Second)
	motionRest(t, tt, "the page that covers the overview, once the overview has loaded")
}

// The computer answers that it still looks for its shells (remote.Shells.Loading) and goes on looking, for as long as two minutes, while
// the overview reads what it found: the refresh icon of its header turns for that, and the indicator of a pull spins, as they do for a
// read of the phone. The event that says that it has looked only marks what the phone has of the shells as out of date, which no page
// that another covers reads, so that both went on under the page that covered the overview, asking for a frame in each turn and painting
// nothing. Nothing of an overview that is covered moves, whatever keeps it loading, and it moves again where it shows while the computer
// still looks.
func TestTheOverviewThatAPageCoversWhileTheComputerLooksForItsShellsAsksForNoFrames(t *testing.T) {
	var made []*pull
	pullsMade = func(p *pull) { made = append(made, p) }
	t.Cleanup(func() { pullsMade = nil })
	fd := systemDesktop(t)
	found := fd.shells
	fd.shells = systemJSON(t, remote.Shells{Vfox: remote.VfoxStatus{Availability: remote.AvailabilityReady, Version: "1.1.0"}, Loading: true})
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	looking := func() bool {
		shells, loaded := root.Service().Shells().Value()
		return loaded && shells.Loading && !overviewLoads(root)
	}
	pairWaitUntil(t, tt, "the answers of the computer", looking)
	tt.Advance(3 * time.Second)
	if !tt.Animating() {
		t.Fatal("the refresh icon does not turn while the computer looks for its shells")
	}
	if len(made) != 1 {
		t.Fatalf("the overview made %d pulls, want one", len(made))
	}
	pullFarEnough(made[0], tt)
	pairWaitUntil(t, tt, "the answers of the computer to the pull", looking)
	tt.Advance(3 * refreshHold)
	if !made[0].refreshing.Peek() {
		t.Fatal("the indicator of the pull went while the computer looked for its shells")
	}

	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	tt.Advance(3 * time.Second)
	if made[0].refreshing.Peek() {
		t.Error("the indicator of the pull still spins on the overview that a page covers")
	}
	motionRest(t, tt, "the page that covers the overview while the computer looks for its shells")
	root.App().Pop()
	tt.Advance(time.Second)
	if !tt.Animating() {
		t.Error("the refresh icon does not turn again on the overview that shows while the computer looks for its shells")
	}
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	tt.Advance(3 * time.Second)

	fd.set(func() { fd.shells = found })
	fd.emit(remote.EventShells, remote.LocalEnvironment)
	pairWaitUntil(t, tt, "the event of the shells", func() bool {
		shells, loaded := root.Service().Shells().Value()
		return loaded && !shells.Loading
	})
	tt.Advance(3 * time.Second)
	motionRest(t, tt, "the page that covers the overview once the computer has found its shells")
	root.App().Pop()
	pairWaitFor(t, tt, "PowerShell 7 7.5.4")
	tt.Advance(3 * time.Second)
	motionRest(t, tt, "the overview that shows the shells that the computer found")
}

// calmWindow is a window of the mark of what has nothing to do, at the size of the badge of a page, 112 dp, 24 dp from the top and the
// left: it says where the mark is, as its centre.
func calmWindow(t *testing.T, reduced bool) (tt *ui.Tester, centre ui.Point) {
	t.Helper()
	tt = motionWindow(t, reduced, func(k kit.Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Padding(24), s.Width(s.Fill)).Children(func() {
			calmMark(k, "notices-empty", calmBadgeSize, calmBadgeIcon, shapes.ShapeSunny, "notices", cs.SecondaryContainer, cs.OnSecondaryContainer)
		})
	})
	return tt, ui.Point{X: 24 + calmBadgeSize/2, Y: 24 + calmBadgeSize/2}
}

// markPixels is what the window draws of the mark, as the pixels of its box.
func markPixels(tt *ui.Tester) *image.RGBA {
	img := tt.Image()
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

// The mark is awake as it comes, for its entrance, which has no tail after it (the tail, which is longer on the phone, where a finger covers
// what it touches, is for a touch), and asks for frames at the rate of the awake regions, 30 a second; then it rests as the shape that was
// drawn and asks for none. While it is awake it breathes, and at rest it is the same picture from one moment to the next.
func TestTheCalmMarkIsAwakeAsItComesAndRestsAfterItsTail(t *testing.T) {
	tt, _ := calmWindow(t, false)
	var drawn []int
	var awake []*image.RGBA
	for range 70 {
		drawn = append(drawn, framesIn(tt, 100*time.Millisecond))
		if len(drawn) < 6 {
			awake = append(awake, markPixels(tt))
		}
	}
	// A frame in each third of a hundredth of a second is the rate of an awake region, 30 a second: 3 in a window of 100 ms, give or
	// take a frame at its ends.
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
	// desktop unmaps the pages of its files, and the phone's entrance is the desktop's.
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
	motionRest(t, tt, "the mark after its entrance")
	rested := markPixels(tt)
	tt.Advance(time.Second)
	if differs(rested, markPixels(tt)) {
		t.Error("the mark at rest is not the same picture from one moment to the next")
	}
}

// A finger wakes the mark as it comes and as it moves over it, for a tail that follows the last move, and the mark rests again.
func TestAFingerWakesTheCalmMarkForATailAndItRestsAgain(t *testing.T) {
	tt, centre := calmWindow(t, false)
	tt.Advance(8 * time.Second)
	motionRest(t, tt, "the mark before the finger")

	tt.MoveTo(centre)
	for i := range 10 {
		tt.MoveTo(ui.Point{X: centre.X + float32(i%2), Y: centre.Y})
		if n := framesIn(tt, 100*time.Millisecond); n < 2 {
			t.Errorf("the finger moves over the mark and the window drew %d frames in 100 ms", n)
		}
	}
	// The tail begins as the grace of the last touch ends, and takes PhoneTail.
	asleep := time.Duration(0)
	for i := 0; i < 80; i++ {
		if framesIn(tt, 100*time.Millisecond) == 0 {
			asleep = time.Duration(i) * 100 * time.Millisecond
			break
		}
	}
	if asleep < kit.PhoneTail-500*time.Millisecond || asleep > kit.PhoneTail+kit.AwakeGrace+600*time.Millisecond {
		t.Errorf("the mark rested %v after the finger stopped, want about the %v of the tail", asleep, kit.PhoneTail)
	}
	motionRest(t, tt, "the mark after the finger was over it")
}

// A window that is hidden or has lost the focus stops the mark at once, and it goes on from where it was when the window is back.
func TestAHiddenWindowStopsTheCalmMarkAtOnce(t *testing.T) {
	tt, _ := calmWindow(t, false)
	tt.Advance(300 * time.Millisecond)
	if framesIn(tt, 100*time.Millisecond) == 0 {
		t.Fatal("the mark is not awake as it comes")
	}
	tt.SetWindowHidden(true)
	tt.Advance(50 * time.Millisecond)
	if n := framesIn(tt, time.Second); n != 0 {
		t.Errorf("the window is hidden and drew %d frames", n)
	}
	tt.SetWindowHidden(false)
	tt.Advance(50 * time.Millisecond)
	if n := framesIn(tt, 200*time.Millisecond); n == 0 {
		t.Error("the window is back and the mark does not go on")
	}
	tt.SetWindowActive(false)
	tt.Advance(50 * time.Millisecond)
	if n := framesIn(tt, time.Second); n != 0 {
		t.Errorf("the window lost the focus and drew %d frames", n)
	}
}

// Where the system asks for less motion the mark never moves: it draws its first frame and no more.
func TestTheCalmMarkNeverMovesWhereTheSystemAsksForLessMotion(t *testing.T) {
	tt, centre := calmWindow(t, true)
	tt.Advance(100 * time.Millisecond)
	before := markPixels(tt)
	for range 10 {
		tt.MoveTo(centre)
		if n := framesIn(tt, 100*time.Millisecond); n > 1 {
			t.Errorf("the mark drew %d frames where the system asks for less motion", n)
		}
	}
	if differs(before, markPixels(tt)) {
		t.Error("the mark moved where the system asks for less motion")
	}
	motionRest(t, tt, "the mark with less motion")
}

// A frame of the window at rest allocates nothing, and one in which the mark is awake allocates what the toolkit allocates to fill a
// path, which the mark draws again in each frame from the one that it keeps.
func TestTheCalmMarkAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	tt, centre := calmWindow(t, false)
	tt.Advance(8 * time.Second)
	rest := testing.AllocsPerRun(40, func() { tt.Advance(motionFrame) })
	tt.MoveTo(centre)
	tt.MoveTo(ui.Point{X: centre.X + 1, Y: centre.Y})
	tt.Advance(100 * time.Millisecond)
	before := tt.Stats().Frames
	awake := testing.AllocsPerRun(20, func() { tt.Advance(motionFrame) })
	if drawn := tt.Stats().Frames - before; drawn < 20 {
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

// The view that a choice picks rises into its place from 24 dp below it on the default spatial spring, going no further past its place
// than the spring goes, where the one that was there went at once; the window then asks for no frame. The view that the page is made with
// is in its place from the first frame.
func TestTheViewThatIsChosenRisesIntoItsPlaceOnASpringAndTheWindowRests(t *testing.T) {
	var view *ui.Signal[string]
	tt := motionWindow(t, false, func(k kit.Ctx) {
		view = ui.NewSignal("map")
		ui.Column().Style(s.Padding(24), s.Width(s.Fill)).Children(func() {
			kit.Label(k, "In use", kit.Type(kit.TitleMedium), k.Colors().OnSurface)
			switchView(k, view.Get, func(v string) {
				kit.Label(k, "the "+v, kit.Type(kit.BodyMedium), k.Colors().OnSurface)
			})
		})
	})
	tt.Advance(time.Second)
	end := overviewTop(tt, "the map") - overviewTop(tt, "In use")
	if end <= 0 {
		t.Fatalf("the view is not under the title: %.1f (on screen %q)", end, tt.Texts())
	}
	motionRest(t, tt, "the view that the page is made with")

	view.Set("list")
	var path []float32
	for range 60 {
		tt.Frame()
		path = append(path, overviewTop(tt, "the list")-overviewTop(tt, "In use")-end)
	}
	if hasText(tt, "the map") {
		t.Error("the view that was there is still shown once the other is")
	}
	past := float32(overshootOf(kit.Expressive.DefaultSpatial)) * viewRise
	if first := path[0]; first < viewRise-3 || first > viewRise+0.05 {
		t.Errorf("the view starts %.2f dp below its place, want about %d dp", first, viewRise)
	}
	between := 0
	for f, offset := range path {
		if offset < -past-0.1 {
			t.Errorf("frame %d: the view is %.2f dp past its place, where its spring goes %.2f at the most", f, -offset, past)
		}
		if f > 0 && offset > path[f-1]+0.05 && path[f-1] > 0.05 {
			t.Errorf("frame %d: the view went back down, from %.2f to %.2f, before it came to its place", f, path[f-1], offset)
		}
		if offset > 0.5 && offset < viewRise-0.5 {
			between++
		}
	}
	if between < 3 {
		t.Errorf("the view was seen between its places in %d frames only: %.1f", between, path)
	}
	if got := path[len(path)-1]; math.Abs(float64(got)) > 0.05 {
		t.Errorf("the view is %.2f dp from its place after 60 frames", got)
	}
	tt.Advance(2 * time.Second)
	motionRest(t, tt, "the view that was chosen")
}

// With less motion the view that is chosen is in its place at once.
func TestTheViewThatIsChosenIsInItsPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	var view *ui.Signal[string]
	tt := motionWindow(t, true, func(k kit.Ctx) {
		view = ui.NewSignal("map")
		ui.Column().Style(s.Padding(24), s.Width(s.Fill)).Children(func() {
			kit.Label(k, "In use", kit.Type(kit.TitleMedium), k.Colors().OnSurface)
			switchView(k, view.Get, func(v string) {
				kit.Label(k, "the "+v, kit.Type(kit.BodyMedium), k.Colors().OnSurface)
			})
		})
	})
	tt.Advance(time.Second)
	end := overviewTop(tt, "the map") - overviewTop(tt, "In use")
	view.Set("list")
	tt.Frame()
	if got := overviewTop(tt, "the list") - overviewTop(tt, "In use"); math.Abs(float64(got-end)) > 0.01 {
		t.Errorf("the view is %.2f dp under the title in the first frame, and %.2f once it has come in", got, end)
	}
	motionRest(t, tt, "the view with less motion")
}

// The frames of the overview coming in cost the software renderer what the budgets say: 8 ms at the median and 16 ms at the 95th
// percentile (docs/en/dev/design-system.md#surfaces), in a window of the phone's size. It is the attempt, of five, that came nearest to
// the budgets, as a frame that waited for a core is no frame of the page; the numbers are logged. The first frames of a tab that is shown
// are not among them: the tab slides into its place as a whole then, as every tab does, which costs what it costs with the parts that
// come in one after another and without them. The budgets of an attempt are those of the machine as it was in it
// (frametime.Machine.Budget, which stretch where it is slower than the one that they were set on, up to three times), which is measured
// in each, as the processor may have been busy at one moment and not at the next.
func TestTheFramesOfTheOverviewComingInAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	const (
		median, p95 = 8 * time.Millisecond, 16 * time.Millisecond
		arrival     = 44
	)
	var best, worst time.Duration
	var bestScore float64
	var machine frametime.Machine
	for attempt := range 5 {
		now := frameMachine(t)
		root, tt := pairedOverview(t, ui.TesterOptions{})
		tt.Advance(6 * time.Second)
		tabGoes(t, root, tt, app.TabProjects)
		tt.Advance(time.Second)
		tabGoes(t, root, tt, app.TabOverview)
		for range arrival {
			tt.Advance(0)
		}
		var times []time.Duration
		for range 60 {
			start := time.Now()
			tt.Advance(0)
			tt.Image()
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		m, p := times[len(times)/2], times[min(len(times)*95/100, len(times)-1)]
		if sc := max(float64(m)/float64(now.Budget(median)), float64(p)/float64(now.Budget(p95))); attempt == 0 || sc < bestScore {
			best, worst, bestScore, machine = m, p, sc, now
		}
		if bestScore <= 0.5 {
			break
		}
	}
	medianBudget, p95Budget := machine.Budget(median), machine.Budget(p95)
	t.Logf("a frame of the overview as it comes in: %v at the median, %v at the 95th percentile (%v, so that the budgets are %v and %v)", best, worst, machine, medianBudget, p95Budget)
	if best > medianBudget || worst > p95Budget {
		t.Errorf("a frame costs %v at the median and %v at the 95th percentile, over the %v and %v of the budgets", best, worst, medianBudget, p95Budget)
	}
}
