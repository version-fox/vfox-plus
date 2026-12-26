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

// The two steps of the plan dialog, the field that asks and the preview of what it comes to, are one flow: the preview comes in from the
// end and the field again from the start, on the spring of a view that gives way to the details of its list (kit.SwitchView,
// docs/en/dev/design-system.md#motion). The desktop draws no transition (Theme.Transitions, docs/en/dev/memory.md), so the old step goes
// at once and the new one moves into its place a frame at a time, which draws no layer. The tests of the other pages let the springs
// jump; these let them move, and step the clock 16 ms at a time.

import (
	"math"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// planSlide is how far a step of the dialog comes in from, in dp (kit's slideFrom), and planFade the frame by which the buttons that swap
// with the step have faded.
const (
	planSlide = 30
	planFade  = 8
)

// planAsking opens the dialog of the plan over the registry with two plugins typed in its field, and lets its springs move.
func planAsking(t *testing.T, reduceMotion bool) *testApp {
	t.Helper()
	ta := defaultApp(t)
	if !reduceMotion {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	ta.button("Plan")
	field, _ := ta.find(kit.RoleTextField, "Plugins and versions")
	ta.fill(field, "nodejs@22 java@21", false)
	ta.settle()
	return ta
}

// planPress presses the button as a person does, without letting the interface settle: what moves is seen as it moves.
func planPress(t *testing.T, ta *testApp, name string) {
	t.Helper()
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, kit.RoleButton, name) }) {
		t.Fatalf("no button %q (%q)", name, ta.texts())
	}
}

// planShown draws frames until the text is shown, which is the first frame of the step that has it: where the step starts from.
func planShown(t *testing.T, ta *testApp, text string) {
	t.Helper()
	for range 10 {
		if _, ok := ta.tester.Find(text); ok {
			return
		}
		ta.tester.Frame()
	}
	t.Fatalf("the frame does not show %q; it shows %q", text, ta.texts())
}

// planPanel is where the dialog is, in dp of the window: it is as wide as the step that it shows, and goes from the width of one step to
// that of the next on a spring, so that its left edge moves with it. It reads the registry of the widgets, which has every widget paint
// in a frame of its own: the clock goes on by a frame, and the window asks for another.
func planPanel(t *testing.T, ta *testApp) mui.Rect {
	t.Helper()
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleDialog {
			return n.Rect
		}
	}
	t.Fatalf("no dialog; the frame shows %q", ta.texts())
	return mui.Rect{}
}

// planLeft is where the text of the dialog starts, in dp from the left edge of the dialog, as it shows: moved by the pose that its step
// arrives with (the registry of the widgets has where they were laid out, and Find where they are drawn). The edge is the one that the
// dialog has in the frame that the registry drew, which moves as the dialog changes its width.
func planLeft(t *testing.T, ta *testApp, text string) float32 {
	t.Helper()
	panel := planPanel(t, ta)
	box, ok := ta.tester.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, ta.texts())
	}
	return box.X - panel.X
}

// planStart is where the text of the first frame of a step is, in dp from the left edge that the dialog had before the step: in that
// frame the dialog has not begun to change its width, and the registry would draw one more.
func planStart(t *testing.T, ta *testApp, text string, before mui.Rect) float32 {
	t.Helper()
	box, ok := ta.tester.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, ta.texts())
	}
	return box.X - before.X
}

// planArrival steps the clock 16 ms at a time while the step moves into its place. The text of the step is `side` * planSlide dp off its
// place in the first frame that shows it, between that and its own in the frames after, and in its own once the spring has settled,
// when the frames ask for nothing more. quiet is called then, to stop what else asks for frames, such as the caret of a field.
func planArrival(t *testing.T, ta *testApp, text string, side float32, before mui.Rect, quiet func()) {
	t.Helper()
	tester := ta.tester
	start := planStart(t, ta, text, before)
	var path []float32
	var layers []int
	for range 60 {
		tester.Advance(16 * time.Millisecond)
		path = append(path, planLeft(t, ta, text))
		layers = append(layers, tester.Stats().Layers)
	}
	tester.Advance(2 * time.Second)
	// Asked before the registry is read, which draws every widget again.
	busy := tester.Animating() || tester.FrameRequested()
	rest := planLeft(t, ta, text)
	if got := start - rest; math.Abs(float64(got-side*planSlide)) > 0.5 {
		t.Errorf("the step starts %.1f dp from its place, want %.1f", got, side*planSlide)
	}
	// In every frame it is between where it starts and where it ends, bar the little that a spring goes past its place (the spatial
	// springs overshoot), and it comes nearer to its place from one frame to the next until it is there.
	between, nearest := 0, float32(math.Inf(1))
	for i, x := range path {
		off := (x - rest) * side
		if off > planSlide+0.5 || off < -1.5 {
			t.Errorf("frame %d: the step is %.1f dp from its place, outside its way from %.1f", i, off, side*planSlide)
		}
		if off > 0.5 && off < planSlide-0.5 {
			between++
		}
		if off > 0.5 && off > nearest+0.01 {
			t.Errorf("frame %d: the step went back, to %.1f dp from its place, from %.1f", i, off, nearest)
		}
		if off > 0.5 {
			nearest = off
		}
	}
	if between < 4 {
		t.Errorf("the step was seen between its places in %d frames only: %.1f", between, path)
	}
	if math.Abs(float64(path[len(path)-1]-rest)) > 0.01 {
		t.Errorf("the step ends at %.2f after 60 frames, and at %.2f once settled", path[len(path)-1], rest)
	}
	if busy {
		t.Errorf("the step is in its place and the window still asks for frames (animating %v, frame requested %v)", tester.Animating(), tester.FrameRequested())
	}
	quiet()
	tester.Advance(time.Second)
	frames := tester.Stats().Frames
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the step was in its place", got)
	}
	// The step itself moves by its pose, which draws no layer: the buttons that swap with it fade in layers of their own, small ones and
	// three at the most, and those are made while they fade, which is over long before the step is in its place (the frames have the
	// dialog change its width, and move the text in it, for longer).
	if made := layers[len(layers)-1] - layers[planFade]; made != 0 {
		t.Errorf("%d layers were made after the buttons had faded, as the step still moved: the desktop draws no transition", made)
	}
}

func TestThePreviewOfThePlanComesInFromTheEndOnASpring(t *testing.T) {
	ta := planAsking(t, false)
	before := planPanel(t, ta)
	planPress(t, ta, "Preview")
	planShown(t, ta, "Commands")
	// The field goes at once: the two steps are not seen together.
	if _, ok := ta.tester.Find("Plugins and versions"); ok {
		t.Errorf("the field is still shown as the preview comes in; the frame shows %q", ta.texts())
	}
	planArrival(t, ta, "Commands", 1, before, func() {})
}

func TestTheFieldOfThePlanComesBackFromTheStartOnASpring(t *testing.T) {
	ta := planAsking(t, false)
	ta.button("Preview")
	ta.mustText("Commands")
	ta.settle()
	before := planPanel(t, ta)
	planPress(t, ta, "Back")
	planShown(t, ta, "Plugins and versions")
	if _, ok := ta.tester.Find("Commands"); ok {
		t.Errorf("the preview is still shown as the field comes back; the frame shows %q", ta.texts())
	}
	// The field has the focus, as it had where it was made, and its caret blinks: that is its own, and not the step's.
	planArrival(t, ta, "Plugins and versions", -1, before, func() { ta.tester.SetFocused(false) })
	field, ok := ta.find(kit.RoleTextField, "Plugins and versions")
	if !ok || field.Text != "nodejs@22 java@21" {
		t.Errorf("the field does not hold what was typed: %+v", field)
	}
}

func TestTheStepsOfThePlanChangeAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	ta := planAsking(t, true)
	planPress(t, ta, "Preview")
	planShown(t, ta, "Commands")
	// The dialog is as wide as the preview at once, and the preview is in its place as it shows.
	start, panel := planLeft(t, ta, "Commands"), planPanel(t, ta)
	ta.tester.Advance(2 * time.Second)
	busy := ta.tester.Animating() || ta.tester.FrameRequested()
	if rest := planLeft(t, ta, "Commands"); math.Abs(float64(start-rest)) > 0.01 {
		t.Errorf("the preview is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", start, rest)
	}
	if now := planPanel(t, ta); math.Abs(float64(now.W-panel.W)) > 0.01 || math.Abs(float64(now.X-panel.X)) > 0.01 {
		t.Errorf("the dialog is %+v in the frame that shows the preview, and %+v at rest: it moved where nothing moves", panel, now)
	}
	if busy {
		t.Errorf("the window asks for frames where nothing moves (animating %v, frame requested %v)", ta.tester.Animating(), ta.tester.FrameRequested())
	}
	planPress(t, ta, "Back")
	planShown(t, ta, "Plugins and versions")
	field, panel := planLeft(t, ta, "Plugins and versions"), planPanel(t, ta)
	ta.tester.Advance(2 * time.Second)
	if rest := planLeft(t, ta, "Plugins and versions"); math.Abs(float64(field-rest)) > 0.01 {
		t.Errorf("the field is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", field, rest)
	}
	if now := planPanel(t, ta); math.Abs(float64(now.W-panel.W)) > 0.01 || math.Abs(float64(now.X-panel.X)) > 0.01 {
		t.Errorf("the dialog is %+v in the frame that shows the field, and %+v at rest: it moved where nothing moves", panel, now)
	}
}

// planNatural is how wide the dialog is as it holds the step that the Preview button asks for, and as it holds the one before: the widths
// that it goes between, which the layout gives where nothing moves (the system asks for less motion, so that the dialog is as wide as
// the step at once).
func planNatural(t *testing.T) (before, after float32) {
	t.Helper()
	ta := planAsking(t, true)
	before = planPanel(t, ta).W
	planPress(t, ta, "Preview")
	ta.settle()
	return before, planPanel(t, ta).W
}

// planWidths presses the button and steps the clock while the dialog changes its width: how wide it is in the frame that shows the new
// step, and in each of the frames after (the registry of the widgets draws one frame for each).
func planWidths(t *testing.T, ta *testApp, button string, frames int) (before mui.Rect, path []mui.Rect) {
	t.Helper()
	before = planPanel(t, ta)
	planPress(t, ta, button)
	ta.tester.Frame()
	path = append(path, planPanel(t, ta))
	for range frames {
		ta.tester.Advance(16 * time.Millisecond)
		path = append(path, planPanel(t, ta))
	}
	return before, path
}

// planCheckGlide checks that the dialog went from `from` to `to` dp wide on a spring: it is between them in the frame that shows the new
// step, comes nearer to `to` from one frame to the next, goes past it by the little that a spatial spring does, and is `to` wide when it
// has settled. It stays where it is centred, and the window asks for no frames once it is at rest.
func planCheckGlide(t *testing.T, ta *testApp, from, to float32, path []mui.Rect, quiet func()) {
	t.Helper()
	distance := float64(to - from)
	centre := path[0].X + path[0].W/2
	progress := func(w float32) float64 { return float64(w-from) / distance }
	between := 0
	for i, panel := range path {
		p := progress(panel.W)
		if p < -0.001 || p > 1.05 {
			t.Errorf("frame %d: the dialog is %.1f dp wide, outside its way from %.1f to %.1f", i, panel.W, from, to)
		}
		if p > 0.02 && p < 0.98 {
			between++
		}
		if math.Abs(float64(panel.X+panel.W/2-centre)) > 0.6 {
			t.Errorf("frame %d: the dialog is centred at %.1f, and was at %.1f: a dialog grows and shrinks about its centre", i, panel.X+panel.W/2, centre)
		}
		if panel.H != path[0].H {
			t.Errorf("frame %d: the dialog is %.1f dp high, and was %.1f: only its width changes", i, panel.H, path[0].H)
		}
	}
	// The way is one: the dialog does not go back the way it came, bar the little that the spring goes past its end.
	best := -1.0
	for i, panel := range path {
		p := progress(panel.W)
		if p < best-0.06 {
			t.Errorf("frame %d: the dialog went back to %.0f%% of its way, from %.0f%%", i, p*100, best*100)
		}
		best = max(best, p)
	}
	if first := progress(path[0].W); first > 0.9 {
		t.Errorf("the dialog is %.0f%% of its way in the frame that shows the step: it jumped", first*100)
	}
	if between < 3 {
		t.Errorf("the dialog was seen between its widths in %d frames only: %+v", between, path)
	}
	// Past its end by a few per cent at the most: the default spatial spring, which is not as bouncy as to be seen so.
	for _, panel := range path {
		if progress(panel.W) > 1.05 {
			t.Errorf("the dialog goes %.1f dp past its end of %.1f", panel.W-to, to)
		}
	}
	ta.tester.Advance(2 * time.Second)
	busy := ta.tester.Animating() || ta.tester.FrameRequested()
	if rest := planPanel(t, ta); math.Abs(float64(rest.W-to)) > 0.01 {
		t.Errorf("the dialog is %.2f dp wide at rest, and the step needs %.2f", rest.W, to)
	}
	if busy {
		t.Errorf("the dialog is as wide as the step and the window still asks for frames (animating %v, frame requested %v)", ta.tester.Animating(), ta.tester.FrameRequested())
	}
	quiet()
	ta.tester.Advance(time.Second)
	frames := ta.tester.Stats().Frames
	ta.tester.Advance(time.Second)
	ta.tester.Advance(time.Second)
	if got := ta.tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the dialog was as wide as its step", got)
	}
}

func TestTheDialogOfThePlanGoesToTheWidthOfThePreviewOnASpring(t *testing.T) {
	field, preview := planNatural(t)
	if field == preview {
		t.Fatalf("the field and the preview are both %.1f dp wide, and there is nothing to go between", field)
	}
	t.Logf("the dialog goes from %.1f dp wide, as it asks, to %.1f dp, as it previews", field, preview)
	ta := planAsking(t, false)
	before, path := planWidths(t, ta, "Preview", 40)
	if before.W != field {
		t.Errorf("the dialog is %.1f dp wide as it asks, and %.1f where nothing moves", before.W, field)
	}
	planCheckGlide(t, ta, field, preview, path, func() {})
}

// The code of the motion of the dialog of the plan allocates nothing of its own in a frame: the width that the dialog goes to, and the
// buttons that swap as its step changes, are on springs that were set off with the step, so that no line of the code of the motion
// (pages.StepRoom and pages.Crossfade) allocates in the frames in which they move, and a window at rest allocates nothing.
func TestTheMotionOfThePlanAllocatesNothingOfItsOwnInAFrame(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	ta := planAsking(t, false)
	planPress(t, ta, "Preview")
	ta.tester.Frame()
	ta.tester.Advance(16 * time.Millisecond)
	before := ta.tester.Stats().Frames
	sites := testsupport.Allocations(func() {
		for range 8 {
			ta.tester.Advance(16 * time.Millisecond)
		}
	})
	if drawn := ta.tester.Stats().Frames - before; drawn < 8 || sites.Total() == 0 {
		t.Fatalf("the frames of the dialog were not recorded: %d drawn, %d allocations", drawn, sites.Total())
	}
	if own := sites.In(motionFiles...); len(own) > 0 {
		t.Errorf("the code of the motion allocated in the frames in which the dialog moved: %v", own)
	}
	ta.tester.Advance(10 * time.Second)
	// The services of the tests that ran before go on in the background, and what they allocate meanwhile is counted too: the least of
	// five is the window's.
	rest := testing.AllocsPerRun(40, func() { ta.tester.Advance(0) })
	for range 4 {
		rest = min(rest, testing.AllocsPerRun(40, func() { ta.tester.Advance(0) }))
	}
	if rest != 0 {
		t.Errorf("a frame of the dialog at rest allocates %.0f times", rest)
	}
}

// A line of the plan goes on one line where the dialog is as wide as the preview, and the dialog is as wide as that at the least while
// it narrows to it: a spring that goes past its end would have it narrower than the preview for a few frames, and the line, which fits
// the preview by a few dp, would go on two lines and come back to one as the dialog settles.
func TestTheLinesOfThePreviewStayOnTheirLinesAsTheDialogNarrowsToIt(t *testing.T) {
	const line = "vfox install --yes nodejs@22"
	rest := planAsking(t, true)
	planPress(t, rest, "Preview")
	rest.settle()
	want, ok := rest.tester.Find(line)
	if !ok {
		t.Fatalf("the preview does not show %q: %q", line, rest.texts())
	}
	_, preview := planNatural(t)
	ta := planAsking(t, false)
	planPress(t, ta, "Preview")
	seen := 0
	for frame := range 60 {
		ta.tester.Advance(16 * time.Millisecond)
		box, shown := ta.tester.Find(line)
		if !shown {
			continue
		}
		seen++
		if box.H > want.H+0.5 {
			t.Errorf("frame %d: the line is %.1f dp high, and %.1f at rest: it went on %d lines as the dialog narrowed", frame, box.H, want.H, int(box.H/want.H+0.5))
		}
	}
	if seen < 30 {
		t.Errorf("the line was shown in %d frames of 60", seen)
	}
	if got := planPanel(t, ta).W; math.Abs(float64(got-preview)) > 0.01 {
		t.Errorf("the dialog is %.2f dp wide at rest, and the preview needs %.2f", got, preview)
	}
}

func TestTheDialogOfThePlanGoesBackToTheWidthOfTheFieldOnASpring(t *testing.T) {
	field, preview := planNatural(t)
	ta := planAsking(t, false)
	ta.button("Preview")
	ta.mustText("Commands")
	ta.settle()
	before, path := planWidths(t, ta, "Back", 40)
	if before.W != preview {
		t.Errorf("the dialog is %.1f dp wide as it previews, and %.1f where nothing moves", before.W, preview)
	}
	// The field has the focus, as it had where it was made, and its caret blinks: that is its own, and not the dialog's.
	planCheckGlide(t, ta, preview, field, path, func() { ta.tester.SetFocused(false) })
}

func TestTheDialogOfThePlanIsAsWideAsItsStepAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	field, preview := planNatural(t)
	ta := planAsking(t, true)
	planPress(t, ta, "Preview")
	planShown(t, ta, "Commands")
	if got := planPanel(t, ta).W; got != preview {
		t.Errorf("the dialog is %.1f dp wide in the frame that shows the preview, and the preview needs %.1f", got, preview)
	}
	planPress(t, ta, "Back")
	planShown(t, ta, "Plugins and versions")
	if got := planPanel(t, ta).W; got != field {
		t.Errorf("the dialog is %.1f dp wide in the frame that shows the field, and the field needs %.1f", got, field)
	}
}

// planButtons are the buttons of the dialog as the frame shows them, where each is drawn.
func planButtons(ta *testApp) map[string]mui.Rect {
	buttons := map[string]mui.Rect{}
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Modal {
			buttons[n.Name] = n.Rect
		}
	}
	return buttons
}

// planOverlap is how far the two buttons are drawn over each other, in dp: the one that comes takes the place of the one that goes.
func planOverlap(buttons map[string]mui.Rect, going, coming string) float32 {
	a, aok := buttons[going]
	b, bok := buttons[coming]
	if !aok || !bok {
		return 0
	}
	return max(0, min(a.X+a.W, b.X+b.W)-max(a.X, b.X))
}

func TestTheButtonsOfThePlanSwapAsTheStepChanges(t *testing.T) {
	ta := planAsking(t, false)
	planPress(t, ta, "Preview")
	ta.tester.Frame()
	// The button that goes and the one that comes are there together for a moment, the one over the other: they cross-fade, and the
	// one that goes does not vanish as the step changes.
	var seen []map[string]mui.Rect
	for range 24 {
		ta.tester.Advance(16 * time.Millisecond)
		seen = append(seen, planButtons(ta))
	}
	crossing, from, widest := 0, -1, float32(0)
	for i, buttons := range seen {
		if overlap := planOverlap(buttons, "Preview", "Apply"); overlap > 1 {
			crossing++
			widest = max(widest, overlap)
			if from < 0 {
				from = i
			}
		}
	}
	if crossing < 2 {
		t.Errorf("the button that goes was drawn over the one that comes in %d frames only: %v", crossing, seen)
	}
	// What they share grows as the one that comes takes its room, and is the whole of the smaller by the end of it.
	if apply := seen[from]["Apply"]; widest < apply.W-1 {
		t.Errorf("the two buttons overlapped by %.1f dp at the most, and the one that comes is %.1f wide", widest, apply.W)
	}
	last := seen[len(seen)-1]
	if _, going := last["Preview"]; going {
		t.Errorf("the button that goes is still there once the step has changed: %v", last)
	}
	for _, name := range []string{"Cancel", "Back", "Apply"} {
		if last[name].W < 40 {
			t.Errorf("%q is not a button of the preview, which has %v", name, last)
		}
	}
	// And the other way: Back goes and Preview comes.
	planPress(t, ta, "Back")
	ta.tester.Frame()
	crossing = 0
	var back []map[string]mui.Rect
	for range 24 {
		ta.tester.Advance(16 * time.Millisecond)
		buttons := planButtons(ta)
		back = append(back, buttons)
		if planOverlap(buttons, "Apply", "Preview") > 1 {
			crossing++
		}
	}
	if crossing < 2 {
		t.Errorf("the button that goes was drawn over the one that comes in %d frames only, going back: %v", crossing, back)
	}
	if end := back[len(back)-1]; end["Preview"].W < 40 || end["Apply"].W != 0 || end["Back"].W != 0 {
		t.Errorf("the buttons of the field are not the ones that are there once the step is back: %v", end)
	}
}

func TestTheButtonsOfThePlanSwapAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	ta := planAsking(t, true)
	planPress(t, ta, "Preview")
	planShown(t, ta, "Commands")
	buttons := planButtons(ta)
	if _, going := buttons["Preview"]; going {
		t.Errorf("the button that goes is still there in the frame that shows the preview: %v", buttons)
	}
	for _, name := range []string{"Cancel", "Back", "Apply"} {
		if buttons[name].W < 40 {
			t.Errorf("%q is not a button of the preview, which has %v", name, buttons)
		}
	}
}
