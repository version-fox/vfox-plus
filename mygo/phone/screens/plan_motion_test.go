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

// The two steps of the plan dialog, the field that asks and the preview of what it comes to, are one flow: the preview comes in from the
// end and the field again from the start, on the spring of a view that gives way to the details of its list (kit.SwitchView,
// docs/en/dev/design-system.md#motion). The phone draws no transition (Theme.Transitions), so the old step goes at once and the new one
// moves into its place a frame at a time, which draws no layer. The tests step the clock 16 ms at a time and read where the step is.

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// slide is how far a step of the dialog comes in from, in dp (kit's slideFrom), and planFaded the frame by which the buttons that swap
// with the step have faded.
const (
	slide     = 30
	planFaded = 8
)

// planAsking opens the dialog of the plan over the registry with nodejs@22 typed in its field, and settles it.
func planAsking(t *testing.T, tt *ui.Tester, root *Root) {
	t.Helper()
	pluginOpenPage(t, root, tt)
	if err := tt.Click("Plan"); err != nil {
		t.Fatalf("Click(Plan): %v", err)
	}
	availWaitText(t, tt, "Preview a plan")
	tt.Type("nodejs@22")
	tt.Advance(2 * time.Second)
}

// planPreviewing asks for the preview and returns at the first frame that shows it, which is where the step starts from.
func planPreviewing(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Preview"); err != nil {
		t.Fatalf("Click(Preview): %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !hasText(tt, "Commands") {
		if time.Now().After(deadline) {
			t.Fatalf("the preview does not come; the frame shows %q", tt.Texts())
		}
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
}

// panelOf is where the dialog is, in dp of the window: it is as wide as the step that it shows, and goes from the width of one step to
// that of the next on a spring, so that its left edge moves with it. It reads the registry of the widgets, which has every widget paint in
// a frame of its own: the clock goes on by a frame, and the window asks for another.
func panelOf(t *testing.T, root *Root, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleDialog {
			return n.Rect
		}
	}
	t.Fatalf("no dialog; the frame shows %q", tt.Texts())
	return ui.Rect{}
}

// leftOf is where the text starts, in dp from the left edge of the dialog, as it shows: moved by the pose that its step arrives with. The
// edge is the one that the dialog has in the frame that the registry drew, which moves as the dialog changes its width.
func leftOf(t *testing.T, root *Root, tt *ui.Tester, text string) float32 {
	t.Helper()
	panel := panelOf(t, root, tt)
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
	}
	return box.X - panel.X
}

// startOf is where the text of the first frame of a step is, in dp from the left edge that the dialog had before the step: in that frame
// the dialog has not begun to change its width, and the registry would draw one more.
func startOf(t *testing.T, tt *ui.Tester, text string, before ui.Rect) float32 {
	t.Helper()
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
	}
	return box.X - before.X
}

// arrival steps the clock 16 ms at a time while the step moves into its place, and says where the text of the step was in each frame.
// The text is where the step starts from `side` * slide dp off its place in the first frame that shows it, goes through places between
// that and its own in the frames after, and is in its own when the spring has settled: the frames then ask for nothing more. quiet is
// called once it has, to stop what else asks for frames, such as the caret of a field that has the focus.
func arrival(t *testing.T, root *Root, tt *ui.Tester, text string, side float32, before ui.Rect, quiet func()) {
	t.Helper()
	start := startOf(t, tt, text, before)
	var path []float32
	var layers []int
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		path = append(path, leftOf(t, root, tt, text))
		layers = append(layers, tt.Stats().Layers)
	}
	tt.Advance(2 * time.Second)
	// Asked before the registry is read, which draws every widget again.
	busy := tt.Animating() || tt.FrameRequested()
	rest := leftOf(t, root, tt, text)
	if got := start - rest; math.Abs(float64(got-side*slide)) > 0.5 {
		t.Errorf("the step starts %.1f dp from its place, want %.1f", got, side*slide)
	}
	// In every frame it is between where it starts and where it ends, bar the little that a spring goes past its place (the spatial
	// springs overshoot), and it comes nearer to its place from one frame to the next until it is there.
	between, nearest := 0, float32(math.Inf(1))
	for i, x := range path {
		off := (x - rest) * side
		if off > slide+0.5 || off < -1.5 {
			t.Errorf("frame %d: the step is %.1f dp from its place, outside its way from %.1f", i, off, side*slide)
		}
		if off > 0.5 && off < slide-0.5 {
			between++
		}
		if off > 0.5 && float32(math.Abs(float64(off))) > nearest+0.01 {
			t.Errorf("frame %d: the step went back, to %.1f dp from its place, from %.1f", i, off, nearest)
		}
		if off > 0.5 {
			nearest = float32(math.Abs(float64(off)))
		}
	}
	if between < 3 {
		t.Errorf("the step was seen between its places in %d frames only: %.1f", between, path)
	}
	if math.Abs(float64(path[len(path)-1]-rest)) > 0.01 {
		t.Errorf("the step ends at %.2f after 60 frames, and at %.2f once settled", path[len(path)-1], rest)
	}
	if busy {
		t.Errorf("the step is in its place and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	quiet()
	tt.Advance(time.Second)
	frames := tt.Stats().Frames
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the step was in its place", got)
	}
	// The step itself moves by its pose, which draws no layer: the buttons that swap with it fade in layers of their own, small ones and
	// three at the most, and those are made while they fade, which is over long before the step is in its place (the frames have the
	// dialog change its width, and move the text in it, for longer).
	if made := layers[len(layers)-1] - layers[planFaded]; made != 0 {
		t.Errorf("%d layers were made after the buttons had faded, as the step still moved: the phone draws no transition", made)
	}
}

func TestThePreviewOfThePlanComesInFromTheEndOnASpring(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	before := panelOf(t, root, tt)
	planPreviewing(t, tt)
	// The field goes at once: the two steps are not seen together.
	if hasText(tt, "Plugins and versions") {
		t.Errorf("the field is still shown as the preview comes in; the frame shows %q", tt.Texts())
	}
	arrival(t, root, tt, "Commands", 1, before, func() {})
}

func TestTheFieldOfThePlanComesBackFromTheStartOnASpring(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	tt.Advance(2 * time.Second)
	before := panelOf(t, root, tt)
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("Click(Back): %v", err)
	}
	if !hasText(tt, "Plugins and versions") {
		availWaitText(t, tt, "Plugins and versions")
	}
	if hasText(tt, "Commands") {
		t.Errorf("the preview is still shown as the field comes back; the frame shows %q", tt.Texts())
	}
	// The field has the focus, as it had where it was made, and its caret blinks: that is its own, and not the step's.
	arrival(t, root, tt, "Plugins and versions", -1, before, func() { tt.SetFocused(false) })
	// What was typed is still in the field, which the step shows again.
	typed := false
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleInput && n.Name == "Plugins and versions" && n.Text == "nodejs@22" {
			typed = true
		}
	}
	if !typed {
		t.Errorf("the field does not hold what was typed; the frame shows %q", tt.Texts())
	}
}

func TestTheStepsOfThePlanChangeAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	// The dialog is as wide as the preview at once, and the preview is in its place as it shows.
	start, panel := leftOf(t, root, tt, "Commands"), panelOf(t, root, tt)
	tt.Advance(2 * time.Second)
	busy := tt.Animating() || tt.FrameRequested()
	if rest := leftOf(t, root, tt, "Commands"); math.Abs(float64(start-rest)) > 0.01 {
		t.Errorf("the preview is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", start, rest)
	}
	if now := panelOf(t, root, tt); math.Abs(float64(now.W-panel.W)) > 0.01 || math.Abs(float64(now.X-panel.X)) > 0.01 {
		t.Errorf("the dialog is %+v in the frame that shows the preview, and %+v at rest: it moved where nothing moves", panel, now)
	}
	if busy {
		t.Errorf("the window asks for frames where nothing moves (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("Click(Back): %v", err)
	}
	tt.Frame()
	if !hasText(tt, "Plugins and versions") || hasText(tt, "Commands") {
		t.Errorf("the field is not back at once; the frame shows %q", tt.Texts())
	}
	field, panel := leftOf(t, root, tt, "Plugins and versions"), panelOf(t, root, tt)
	tt.Advance(2 * time.Second)
	if rest := leftOf(t, root, tt, "Plugins and versions"); math.Abs(float64(field-rest)) > 0.01 {
		t.Errorf("the field is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", field, rest)
	}
	if now := panelOf(t, root, tt); math.Abs(float64(now.W-panel.W)) > 0.01 || math.Abs(float64(now.X-panel.X)) > 0.01 {
		t.Errorf("the dialog is %+v in the frame that shows the field, and %+v at rest: it moved where nothing moves", panel, now)
	}
}

// planWidthsAtRest are how wide the dialog is as it holds the field and as it holds the preview, where nothing moves (the system asks for
// less motion, so that the dialog is as wide as the step at once): the widths that it goes between.
func planWidthsAtRest(t *testing.T) (field, preview float32) {
	t.Helper()
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	planAsking(t, tt, root)
	field = panelOf(t, root, tt).W
	planPreviewing(t, tt)
	tt.Advance(2 * time.Second)
	return field, panelOf(t, root, tt).W
}

// checkGlide checks that the dialog went from `from` to `to` dp wide on a spring: it is between them in the frame that shows the new
// step, comes nearer to `to` from one frame to the next, goes past it by the little that a spatial spring does, and is `to` wide when it
// has settled. It stays where it is centred, and the window asks for no frames once it is at rest.
func checkGlide(t *testing.T, root *Root, tt *ui.Tester, from, to float32, path []ui.Rect, quiet func()) {
	t.Helper()
	distance := float64(to - from)
	centre := path[0].X + path[0].W/2
	progress := func(w float32) float64 { return float64(w-from) / distance }
	between, best := 0, -1.0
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
		// The way is one: the dialog does not go back the way it came, bar the little that the spring goes past its end.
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
	tt.Advance(2 * time.Second)
	busy := tt.Animating() || tt.FrameRequested()
	if rest := panelOf(t, root, tt); math.Abs(float64(rest.W-to)) > 0.01 {
		t.Errorf("the dialog is %.2f dp wide at rest, and the step needs %.2f", rest.W, to)
	}
	if busy {
		t.Errorf("the dialog is as wide as the step and the window still asks for frames (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	quiet()
	tt.Advance(time.Second)
	frames := tt.Stats().Frames
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the dialog was as wide as its step", got)
	}
}

// planGliding presses the button of the step that is shown and steps the clock while the dialog changes its width: how wide it is in the
// frame that shows the new step, and in each of the frames after.
func planGliding(t *testing.T, root *Root, tt *ui.Tester, press func(), shown string, frames int) []ui.Rect {
	t.Helper()
	press()
	deadline := time.Now().Add(5 * time.Second)
	for !hasText(tt, shown) {
		if time.Now().After(deadline) {
			t.Fatalf("%q does not come; the frame shows %q", shown, tt.Texts())
		}
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	path := []ui.Rect{panelOf(t, root, tt)}
	for range frames {
		tt.Advance(16 * time.Millisecond)
		path = append(path, panelOf(t, root, tt))
	}
	return path
}

// The code of the motion of the dialog of the plan allocates nothing of its own in a frame: the width that the dialog goes to, and the
// buttons that swap as its step changes, are on springs that were set off with the step, so that no line of the code of the motion
// (pages.StepRoom and pages.Crossfade) allocates in the frames in which they move, and a window at rest allocates nothing.
func TestTheMotionOfThePlanOfThePhoneAllocatesNothingOfItsOwnInAFrame(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	tt.Advance(16 * time.Millisecond)
	before := tt.Stats().Frames
	sites := testsupport.Allocations(func() {
		for range 8 {
			tt.Advance(16 * time.Millisecond)
		}
	})
	if drawn := tt.Stats().Frames - before; drawn < 8 || sites.Total() == 0 {
		t.Fatalf("the frames of the dialog were not recorded: %d drawn, %d allocations", drawn, sites.Total())
	}
	if own := sites.In(motionFiles...); len(own) > 0 {
		t.Errorf("the code of the motion allocated in the frames in which the dialog moved: %v", own)
	}
	tt.Advance(10 * time.Second)
	// The services of the tests that ran before go on in the background, and what they allocate meanwhile is counted too: the least of
	// five is the window's.
	rest := testing.AllocsPerRun(40, func() { tt.Advance(0) })
	for range 4 {
		rest = min(rest, testing.AllocsPerRun(40, func() { tt.Advance(0) }))
	}
	if rest != 0 {
		t.Errorf("a frame of the dialog at rest allocates %.0f times", rest)
	}
}

func TestTheDialogOfThePlanGoesToTheWidthOfThePreviewOnASpring(t *testing.T) {
	field, preview := planWidthsAtRest(t)
	if field == preview {
		t.Fatalf("the field and the preview are both %.1f dp wide, and there is nothing to go between", field)
	}
	t.Logf("the dialog goes from %.1f dp wide, as it asks, to %.1f dp, as it previews", field, preview)
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	if got := panelOf(t, root, tt).W; got != field {
		t.Errorf("the dialog is %.1f dp wide as it asks, and %.1f where nothing moves", got, field)
	}
	path := planGliding(t, root, tt, func() {
		if err := tt.Click("Preview"); err != nil {
			t.Fatalf("Click(Preview): %v", err)
		}
	}, "Commands", 40)
	checkGlide(t, root, tt, field, preview, path, func() {})
}

func TestTheDialogOfThePlanGoesBackToTheWidthOfTheFieldOnASpring(t *testing.T) {
	field, preview := planWidthsAtRest(t)
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	tt.Advance(2 * time.Second)
	if got := panelOf(t, root, tt).W; got != preview {
		t.Errorf("the dialog is %.1f dp wide as it previews, and %.1f where nothing moves", got, preview)
	}
	path := planGliding(t, root, tt, func() {
		if err := tt.Click("Back"); err != nil {
			t.Fatalf("Click(Back): %v", err)
		}
	}, "Plugins and versions", 40)
	// The field has the focus, as it had where it was made, and its caret blinks: that is its own, and not the dialog's.
	checkGlide(t, root, tt, preview, field, path, func() { tt.SetFocused(false) })
}

// planButtonsOf are the buttons of the dialog as the frame shows them, where each is drawn.
func planButtonsOf(root *Root, tt *ui.Tester) map[string]ui.Rect {
	buttons := map[string]ui.Rect{}
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleButton && n.Modal {
			buttons[n.Name] = n.Rect
		}
	}
	return buttons
}

// overlapOf is how far the two buttons are drawn over each other, in dp: the one that comes takes the place of the one that goes.
func overlapOf(buttons map[string]ui.Rect, going, coming string) float32 {
	a, aok := buttons[going]
	b, bok := buttons[coming]
	if !aok || !bok {
		return 0
	}
	return max(0, min(a.X+a.W, b.X+b.W)-max(a.X, b.X))
}

func TestTheButtonsOfThePlanSwapAsTheStepChanges(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	// The button that goes and the one that comes are there together for a moment, the one over the other: they cross-fade, and the
	// one that goes does not vanish as the step changes.
	var seen []map[string]ui.Rect
	crossing, widest := 0, float32(0)
	for range 24 {
		buttons := planButtonsOf(root, tt)
		seen = append(seen, buttons)
		if overlap := overlapOf(buttons, "Preview", "Apply"); overlap > 1 {
			crossing++
			widest = max(widest, overlap)
		}
		tt.Advance(16 * time.Millisecond)
	}
	if crossing < 2 {
		t.Errorf("the button that goes was drawn over the one that comes in %d frames only: %v", crossing, seen)
	}
	if apply := seen[len(seen)-1]["Apply"]; widest < apply.W-1 {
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
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("Click(Back): %v", err)
	}
	crossing = 0
	var back []map[string]ui.Rect
	for range 24 {
		tt.Advance(16 * time.Millisecond)
		buttons := planButtonsOf(root, tt)
		back = append(back, buttons)
		if overlapOf(buttons, "Apply", "Preview") > 1 {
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
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	buttons := planButtonsOf(root, tt)
	if _, going := buttons["Preview"]; going {
		t.Errorf("the button that goes is still there in the frame that shows the preview: %v", buttons)
	}
	for _, name := range []string{"Cancel", "Back", "Apply"} {
		if buttons[name].W < 40 {
			t.Errorf("%q is not a button of the preview, which has %v", name, buttons)
		}
	}
}
