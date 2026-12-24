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

package kit

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// snacking is a window of 400 by 600 dp in which a snack bar that offers an undo is shown, with the springs of the desktop, or
// where the desktop asks for less motion.
type snacking struct{ *tested }

// newSnacking makes the window, with nothing shown yet, drawn and at rest.
func newSnacking(t *testing.T, reduced bool) *snacking {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	}, 400, 600, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &snacking{h}
}

// show asks for the bar, which the next frame makes.
func (h *snacking) show() {
	h.env.ShowSnackbar(Snack{Text: "Version removed", Action: "Undo", OnAction: func() {}})
}

// lift is how far below its place the text of the bar is drawn, in dp (negative above it), and whether it is drawn: the pose of the
// bar, which the text follows and the pulse of the action does not touch.
func (h *snacking) lift() (float32, bool) {
	for _, n := range h.nodes() {
		if n.Role == RoleText && n.Text == "Version removed" && n.El.Bounds().W > 0 {
			return n.El.Bounds().Y - n.El.LayoutBounds().Y, true
		}
	}
	return 0, false
}

// pulse is how much larger than the layout gives it the action of the bar shows.
func (h *snacking) pulse() float32 {
	for _, n := range h.nodes() {
		if n.Role == RoleButton && n.Name == "Undo" {
			return n.El.Bounds().W / n.El.LayoutBounds().W
		}
	}
	return 0
}

// A snack bar comes up from below the edge of the window on a spring that gives a little: it is lower than its place as it comes, goes a
// little above it and settles, and goes back down as it closes, where the theme draws no transitions, as the desktop and the phone
// draw none, and with no layer.
func TestASnackbarRisesFromBelowOnASpringAndGoesBackDownAsItCloses(t *testing.T) {
	h := newSnacking(t, false)
	h.show()
	var lifts []float32
	for range 24 {
		if got, ok := h.lift(); ok {
			lifts = append(lifts, got)
		}
	}
	if len(lifts) < 20 {
		t.Fatalf("the bar was seen in %d frames only", len(lifts))
	}
	// Each sample is two frames, 32 ms, after the one before it.
	if lifts[0] < SnackRise/4 {
		t.Errorf("the bar is %.1f dp below its place in the first frame, where it comes from %d dp: %v", lifts[0], SnackRise, lifts)
	}
	if lifts[1] >= lifts[0] {
		t.Errorf("the bar went from %.1f to %.1f dp below its place as it came up: %v", lifts[0], lifts[1], lifts)
	}
	most := float32(0)
	for _, v := range lifts {
		most = min(most, v)
	}
	if most > -1 || most < -SnackRise/4 {
		t.Errorf("the bar goes %.1f dp above its place, where the spring gives a little of the %d dp that it comes: %v", -most, SnackRise, lifts)
	}
	h.tester.Advance(time.Second)
	if got, _ := h.lift(); got != 0 {
		t.Errorf("the bar rests %.3f dp from its place", got)
	}
	if layers := h.tester.Stats().Layers; layers != 0 {
		t.Errorf("the bar drew %d layers as it came", layers)
	}

	// Closed, it goes back down, and is gone once it has.
	if err := h.tester.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	var down []float32
	for range 30 {
		got, ok := h.lift()
		if !ok {
			break
		}
		down = append(down, got)
	}
	if len(down) < 3 || down[len(down)-1] < SnackRise/3 {
		t.Errorf("the bar goes down by %v as it closes, where it goes %d dp", down, SnackRise)
	}
	h.tester.Advance(time.Second)
	if _, ok := h.lift(); ok {
		t.Error("the bar is drawn after it closed")
	}
	if n, asks := h.frames(2 * time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn after the bar was gone (requested %v)", n, asks)
	}
}

// frames is how many frames the window draws in the time, and whether it asks for one after it.
func (h *snacking) frames(d time.Duration) (drawn int, asks bool) {
	before := h.tester.Stats().Frames
	h.tester.Advance(d)
	return h.tester.Stats().Frames - before, h.tester.FrameRequested()
}

// The undo that a bar offers pulses once: it is its size while the bar comes, swells to PulseScale (and a little over, on the spring)
// PulseDelay after it came, and is its size again PulseHold later, when nothing asks for a frame.
func TestTheUndoOfASnackbarPulsesOnce(t *testing.T) {
	h := newSnacking(t, false)
	h.show()
	var scales []float32
	for range 45 {
		scales = append(scales, h.pulse())
	}
	// Each sample is 32 ms after the one before it (a frame, and the one that reading the registry draws): the delay of the pulse
	// is over in the seventh. The size is a quotient of two sizes that are drawn where the bar is on its way up, which is its size to
	// the last bit on amd64 and a bit off it on arm64, where a multiplication and an addition are fused (macOS on CI): a thousandth
	// is its size, and the pulse that is looked for is 12 hundredths.
	for i, sc := range scales[:6] {
		if !isItsSize(sc) {
			t.Errorf("sample %d (%d ms): the undo shows at %.6f of its size before the delay is over", i, (i+1)*32, sc)
		}
	}
	most, at := float32(0), 0
	for i, sc := range scales {
		if sc > most {
			most, at = sc, i
		}
	}
	if most < 1+(PulseScale-1)*0.8 || most > PulseScale+0.08 {
		t.Errorf("the undo swells to %.3f of its size, where PulseScale is %.2f: %v", most, PulseScale, scales)
	}
	if time.Duration(at+1)*32*time.Millisecond < PulseDelay {
		t.Errorf("the undo is at its largest %d ms after it came, where it swells after %v", (at+1)*32, PulseDelay)
	}
	// Once: it is its size again, and does not swell a second time.
	swollen := 0
	for _, sc := range scales {
		if sc > 1.02 {
			swollen++
		}
	}
	if swollen == 0 || swollen > 12 {
		t.Errorf("the undo is swollen in %d of %d samples: %v", swollen, len(scales), scales)
	}
	if last := scales[len(scales)-1]; !isItsSize(last) {
		t.Errorf("the undo shows at %.6f of its size at the end of its pulse", last)
	}
	h.tester.Advance(3 * time.Second)
	if got := h.pulse(); !isItsSize(got) {
		t.Errorf("the undo shows at %.6f of its size at rest", got)
	}
}

// isItsSize reports whether a quotient of two sizes is 1, within a thousandth.
func isItsSize(scale float32) bool { return primNear(scale, 1, 0.001) }

// Where the desktop asks for less motion the bar is at its place at once and its undo does not pulse.
func TestASnackbarIsAtItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	h := newSnacking(t, true)
	h.show()
	h.tester.Frame()
	if got, ok := h.lift(); !ok || got != 0 {
		t.Errorf("the bar is %.1f dp from its place two frames after it was asked for (drawn %v)", got, ok)
	}
	for range 40 {
		h.tester.Advance(16 * time.Millisecond)
		if got := h.pulse(); !isItsSize(got) {
			t.Fatalf("the undo shows at %.6f of its size where nothing moves", got)
		}
	}
}
