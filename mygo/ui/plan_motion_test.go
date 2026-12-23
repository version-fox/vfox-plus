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

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// planSlide is how far a step of the dialog comes in from, in dp (kit's slideFrom).
const planSlide = 30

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

// planLeft is where the text of the dialog starts, in dp of the window, as it shows: moved by the pose that its step arrives with (the
// registry of the widgets has where they were laid out, and Find where they are drawn).
func planLeft(t *testing.T, ta *testApp, text string) float32 {
	t.Helper()
	box, ok := ta.tester.Find(text)
	if !ok {
		t.Fatalf("the frame does not show %q; it shows %q", text, ta.texts())
	}
	return box.X
}

// planArrival steps the clock 16 ms at a time while the step moves into its place. The text of the step is `side` * planSlide dp off its
// place in the first frame that shows it, between that and its own in the frames after, and in its own once the spring has settled,
// when the frames ask for nothing more. quiet is called then, to stop what else asks for frames, such as the caret of a field.
func planArrival(t *testing.T, ta *testApp, text string, side float32, quiet func()) {
	t.Helper()
	tester := ta.tester
	layers := tester.Stats().Layers
	start := planLeft(t, ta, text)
	var path []float32
	for range 60 {
		tester.Advance(16 * time.Millisecond)
		path = append(path, planLeft(t, ta, text))
	}
	tester.Advance(2 * time.Second)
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
	if tester.Animating() || tester.FrameRequested() {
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
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the step made %d layers, and none may be made: the desktop draws no transition", got)
	}
}

func TestThePreviewOfThePlanComesInFromTheEndOnASpring(t *testing.T) {
	ta := planAsking(t, false)
	planPress(t, ta, "Preview")
	planShown(t, ta, "Commands")
	// The field goes at once: the two steps are not seen together.
	if _, ok := ta.tester.Find("Plugins and versions"); ok {
		t.Errorf("the field is still shown as the preview comes in; the frame shows %q", ta.texts())
	}
	planArrival(t, ta, "Commands", 1, func() {})
}

func TestTheFieldOfThePlanComesBackFromTheStartOnASpring(t *testing.T) {
	ta := planAsking(t, false)
	ta.button("Preview")
	ta.mustText("Commands")
	planPress(t, ta, "Back")
	planShown(t, ta, "Plugins and versions")
	if _, ok := ta.tester.Find("Commands"); ok {
		t.Errorf("the preview is still shown as the field comes back; the frame shows %q", ta.texts())
	}
	// The field has the focus, as it had where it was made, and its caret blinks: that is its own, and not the step's.
	planArrival(t, ta, "Plugins and versions", -1, func() { ta.tester.SetFocused(false) })
	field, ok := ta.find(kit.RoleTextField, "Plugins and versions")
	if !ok || field.Text != "nodejs@22 java@21" {
		t.Errorf("the field does not hold what was typed: %+v", field)
	}
}

func TestTheStepsOfThePlanChangeAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	ta := planAsking(t, true)
	planPress(t, ta, "Preview")
	planShown(t, ta, "Commands")
	start := planLeft(t, ta, "Commands")
	ta.tester.Advance(2 * time.Second)
	if rest := planLeft(t, ta, "Commands"); math.Abs(float64(start-rest)) > 0.01 {
		t.Errorf("the preview is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", start, rest)
	}
	if ta.tester.Animating() || ta.tester.FrameRequested() {
		t.Errorf("the window asks for frames where nothing moves (animating %v, frame requested %v)", ta.tester.Animating(), ta.tester.FrameRequested())
	}
	planPress(t, ta, "Back")
	planShown(t, ta, "Plugins and versions")
	field := planLeft(t, ta, "Plugins and versions")
	ta.tester.Advance(2 * time.Second)
	if rest := planLeft(t, ta, "Plugins and versions"); math.Abs(float64(field-rest)) > 0.01 {
		t.Errorf("the field is at %.1f in the frame that shows it, and at %.1f at rest: it moved where nothing moves", field, rest)
	}
}
