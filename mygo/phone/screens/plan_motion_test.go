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

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// slide is how far a step of the dialog comes in from, in dp (kit's slideFrom).
const slide = 30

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

// leftOf is where the text starts, in dp of the window, as it shows: moved by the pose that its step arrives with.
func leftOf(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
	}
	return box.X
}

// arrival steps the clock 16 ms at a time while the step moves into its place, and says where the text of the step was in each frame.
// The text is where the step starts from `side` * slide dp off its place in the first frame that shows it, goes through places between
// that and its own in the frames after, and is in its own when the spring has settled: the frames then ask for nothing more. quiet is
// called once it has, to stop what else asks for frames, such as the caret of a field that has the focus.
func arrival(t *testing.T, tt *ui.Tester, text string, side float32, quiet func()) {
	t.Helper()
	layers := tt.Stats().Layers
	start := leftOf(t, tt, text)
	var path []float32
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		path = append(path, leftOf(t, tt, text))
	}
	tt.Advance(2 * time.Second)
	rest := leftOf(t, tt, text)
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
	if between < 4 {
		t.Errorf("the step was seen between its places in %d frames only: %.1f", between, path)
	}
	if math.Abs(float64(path[len(path)-1]-rest)) > 0.01 {
		t.Errorf("the step ends at %.2f after 60 frames, and at %.2f once settled", path[len(path)-1], rest)
	}
	if tt.Animating() || tt.FrameRequested() {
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
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the step made %d layers, and none may be made: the phone draws no transition", got)
	}
}

func TestThePreviewOfThePlanComesInFromTheEndOnASpring(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	f.plan = planOfTheComputer()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	planAsking(t, tt, root)
	planPreviewing(t, tt)
	// The field goes at once: the two steps are not seen together.
	if hasText(tt, "Plugins and versions") {
		t.Errorf("the field is still shown as the preview comes in; the frame shows %q", tt.Texts())
	}
	arrival(t, tt, "Commands", 1, func() {})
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
	arrival(t, tt, "Plugins and versions", -1, func() { tt.SetFocused(false) })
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
	start := leftOf(t, tt, "Commands")
	tt.Advance(2 * time.Second)
	if rest := leftOf(t, tt, "Commands"); math.Abs(float64(start-rest)) > 0.01 {
		t.Errorf("the preview is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", start, rest)
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the window asks for frames where nothing moves (animating %v, frame requested %v)", tt.Animating(), tt.FrameRequested())
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("Click(Back): %v", err)
	}
	tt.Frame()
	if !hasText(tt, "Plugins and versions") || hasText(tt, "Commands") {
		t.Errorf("the field is not back at once; the frame shows %q", tt.Texts())
	}
	field := leftOf(t, tt, "Plugins and versions")
	tt.Advance(2 * time.Second)
	if rest := leftOf(t, tt, "Plugins and versions"); math.Abs(float64(field-rest)) > 0.01 {
		t.Errorf("the field is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", field, rest)
	}
}
