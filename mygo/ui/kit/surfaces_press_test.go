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
	"image"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// touched is a window with one wide button, which the tests of what a touch does to a pressable area (press_life.go) touch.
type touched struct {
	*tested
	button ui.Rect
}

// newTouched makes the window of an 800 by 600 dp: a tonal button of 300 dp at its top left, with a text button and a chip after it,
// where the desktop asks for less motion if reduced says so. It is drawn and at rest.
func newTouched(t *testing.T, reduced bool) *touched {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(40), s.Gap(24), s.Align(s.Start)).Children(func() {
			Button(k, ButtonSpec{ID: "wide", Label: "Install", Kind: TonalButton, OnClick: func() {}}).Style(s.Width(300))
			Button(k, ButtonSpec{ID: "off", Label: "Remove", Kind: TextButton, Disabled: true})
			FilterChip(k, ChipSpec{ID: "chip", Label: "Stable", OnClick: func() {}})
		})
	}, 800, 600, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &touched{tested: h, button: h.rectOf(RoleButton, "Install")}
}

// at is a point of the button, from its left and its middle.
func (h *touched) at(fromLeft float32) ui.Point {
	return ui.Point{X: h.button.X + fromLeft, Y: h.button.Y + h.button.H/2}
}

// ink is how far the pixel of the window at the point is from the colour, in the steps of a channel of 255.
func (h *touched) gap(img *image.RGBA, p ui.Point, from s.Color) float32 {
	return colourGap(pixelAt(img, int(p.X), int(p.Y)), from)
}

// colourGap is the largest difference between a channel of the two colours, in steps of 255.
func colourGap(a, b s.Color) float32 {
	d := func(x, y uint8) float32 { return float32(math.Abs(float64(x) - float64(y))) }
	return max(d(a.R, b.R), d(a.G, b.G), d(a.B, b.B))
}

// settled is how many frames the window draws in the time, and whether it asks for one after it.
func (h *touched) frames(d time.Duration) (drawn int, asks bool) {
	before := h.tester.Stats().Frames
	h.tester.Advance(d)
	return h.tester.Stats().Frames - before, h.tester.FrameRequested()
}

// A press spreads a ripple from where the pointer pressed, on the default spatial spring: a moment after it, the light is at the
// point that was pressed and has not reached the other end of the button, and the other way round for a press at the other end.
// The ripple fades out once the press is let go, and nothing is drawn after it.
func TestAPressSpreadsARippleFromWherePressedAndFadesItOutOnRelease(t *testing.T) {
	tint := func(h *touched, press ui.Point, probe ui.Point, after time.Duration) float32 {
		h.tester.MoveTo(press)
		h.tester.Advance(300 * time.Millisecond)
		before := pixelAt(h.tester.Image(), int(probe.X), int(probe.Y))
		h.tester.PressButton(press, 0, 1)
		h.tester.Advance(after)
		return colourGap(pixelAt(h.tester.Image(), int(probe.X), int(probe.Y)), before)
	}
	left, right := newTouched(t, false), newTouched(t, false)
	near, far := left.at(24), left.at(left.button.W-24)
	// 90 ms into the press the ripple has not reached the far end, where the press itself has changed what shows by the layer
	// of the press only: pressing at the near end changes the near end, and pressing at the far end changes the far end more.
	nearFromNear := tint(left, near, near, 90*time.Millisecond)
	nearFromFar := tint(right, far, near, 90*time.Millisecond)
	t.Logf("ripple: near end after a press at it %.1f, after a press at the far end %.1f", nearFromNear, nearFromFar)
	if nearFromNear < nearFromFar+4 {
		t.Errorf("the near end shows %.1f steps of change 90 ms into a press at it, and %.1f into a press at the far end: the ripple is where it was pressed",
			nearFromNear, nearFromFar)
	}

	// Held, the ripple has spread over the whole button; let go, it fades, and the button is what it was.
	h := newTouched(t, false)
	press := h.at(60)
	h.tester.MoveTo(press)
	h.tester.Advance(300 * time.Millisecond)
	plain := pixelAt(h.tester.Image(), int(h.at(h.button.W-24).X), int(h.at(0).Y))
	h.tester.PressButton(press, 0, 1)
	h.tester.Advance(700 * time.Millisecond)
	held := h.gap(h.tester.Image(), h.at(h.button.W-24), plain)
	h.tester.ReleaseButton(press, 0)
	var fading []float32
	for range 24 {
		h.tester.Advance(16 * time.Millisecond)
		fading = append(fading, h.gap(h.tester.Image(), h.at(h.button.W-24), plain))
	}
	h.tester.Advance(time.Second)
	rest := h.gap(h.tester.Image(), h.at(h.button.W-24), plain)
	t.Logf("ripple: held %.1f, fading %v, at rest %.1f", held, fading, rest)
	if held < 5 {
		t.Errorf("the far end of the button shows %.1f steps of change while the press is held over the spread ripple", held)
	}
	if rest > 3 {
		t.Errorf("the far end of the button shows %.1f steps of change a second after the press was let go", rest)
	}
	if fading[len(fading)-1] >= held {
		t.Errorf("the ripple does not fade: %v from %.1f", fading, held)
	}

	// Once the breath of the hover has had its tail, the window asks for nothing more.
	h.tester.Advance(DesktopTail + 2*time.Second)
	if n, asks := h.frames(2 * time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn two seconds after the tail was over (requested %v)", n, asks)
	}
}

// With less motion there is no ripple and no light, and the layer of the state is what it was.
func TestThereIsNoRippleAndNoLightWhereTheDesktopAsksForLessMotion(t *testing.T) {
	h := newTouched(t, true)
	press := h.at(60)
	h.tester.MoveTo(press)
	h.tester.Advance(300 * time.Millisecond)
	plain := pixelAt(h.tester.Image(), int(h.at(h.button.W-24).X), int(h.at(0).Y))
	h.tester.PressButton(press, 0, 1)
	h.tester.Advance(30 * time.Millisecond)
	// The far end shows the layer of the press and nothing that spreads: the same 30 ms and 700 ms into it.
	early := h.gap(h.tester.Image(), h.at(h.button.W-24), plain)
	h.tester.Advance(700 * time.Millisecond)
	late := h.gap(h.tester.Image(), h.at(h.button.W-24), plain)
	if math.Abs(float64(late-early)) > 1 {
		t.Errorf("the far end changes from %.1f to %.1f steps while a press is held where the desktop asks for less motion", early, late)
	}
	if n, asks := h.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn while a press is held with less motion (requested %v)", n, asks)
	}
}

// The light under the pointer follows it: it is darker where the pointer is than at the other end of the button, and goes over to
// the other end as the pointer does.
func TestTheLightUnderThePointerFollowsIt(t *testing.T) {
	h := newTouched(t, false)
	near, far := h.at(24), h.at(h.button.W-24)
	plain := pixelAt(h.tester.Image(), int(far.X), int(far.Y))
	h.tester.MoveTo(near)
	h.tester.Advance(400 * time.Millisecond)
	img := h.tester.Image()
	atNear, atFar := h.gap(img, near, plain), h.gap(img, far, plain)
	t.Logf("light: at the pointer %.1f, at the other end %.1f", atNear, atFar)
	if atNear < atFar+4 {
		t.Errorf("the light is %.1f steps of change at the pointer and %.1f at the other end, where the pointer is at the near end", atNear, atFar)
	}
	h.tester.MoveTo(far)
	h.tester.Advance(400 * time.Millisecond)
	img = h.tester.Image()
	atNear, atFar = h.gap(img, near, plain), h.gap(img, far, plain)
	if atFar < atNear+4 {
		t.Errorf("the light is %.1f steps of change at the pointer and %.1f at the other end, where the pointer went to the far end", atFar, atNear)
	}
	// It goes with the pointer, which leaves: the button is what it was.
	h.tester.MoveTo(ui.Point{X: 700, Y: 500})
	h.tester.Advance(time.Second)
	if gone := h.gap(h.tester.Image(), far, plain); gone > 2 {
		t.Errorf("the light is still %.1f steps of change at the far end a second after the pointer left", gone)
	}
}

// reach is how far out of the left edge of the button the ring of the focus reaches, in dp: where it is drawn, in the pixels of a
// row of the middle of the button, against the window that is behind it.
func (h *touched) reach(window s.Color) float32 {
	img := h.tester.Image()
	y := int(h.button.Y + h.button.H/2)
	for out := 12; out > 0; out-- {
		if colourGap(pixelAt(img, int(h.button.X)-out, y), window) > 40 {
			return float32(out)
		}
	}
	return 0
}

// The ring of the keyboard focus grows out from the edge of the button to its place, focusRingOffset and the width of the ring out
// of it, on a spring that does not overshoot, and nothing is drawn once it is there. Where the desktop asks for less motion it is
// at its place at once.
func TestTheRingOfTheKeyboardGrowsOutFromTheEdge(t *testing.T) {
	h := newTouched(t, false)
	window := pixelAt(h.tester.Image(), 600, 500)
	if got := h.reach(window); got != 0 {
		t.Fatalf("a ring of %.0f dp is drawn before the keyboard has the focus", got)
	}
	h.tester.Key(0, ui.KeyTab)
	var reaches []float32
	for range 40 {
		h.tester.Advance(16 * time.Millisecond)
		reaches = append(reaches, h.reach(window))
	}
	const place = focusRingOffset + focusRingWidth
	t.Logf("ring reaches: %v", reaches)
	if reaches[0] > 3 {
		t.Errorf("the ring reaches %.0f dp out in the first frame, where it grows from the edge: %v", reaches[0], reaches)
	}
	for i := 1; i < len(reaches); i++ {
		if reaches[i] < reaches[i-1] {
			t.Errorf("frame %d: the ring went from %.0f to %.0f dp as it grew: %v", i, reaches[i-1], reaches[i], reaches)
		}
		if reaches[i] > place+1 {
			t.Errorf("frame %d: the ring reaches %.0f dp, past its place at %d: %v", i, reaches[i], place, reaches)
		}
	}
	if last := reaches[len(reaches)-1]; last < place-1 || last > place {
		t.Errorf("the ring reaches %.0f dp out at rest, where its place is %d", last, place)
	}
	// It leaves with the focus, which goes on to the chip (the button after the wide one is disabled).
	h.tester.Key(0, ui.KeyTab)
	h.tester.Advance(time.Second)
	if got := h.reach(window); got != 0 {
		t.Errorf("a ring of %.0f dp is drawn round the button with the focus on the chip", got)
	}
	// And the chip has it, growing out as the button's did.
	chip := h.rectOf(RoleButton, "Stable")
	if got := colourGap(pixelAt(h.tester.Image(), int(chip.X)-4, int(chip.Y+chip.H/2)), window); got < 40 {
		t.Errorf("the chip with the focus has no ring: %.0f steps from the window at 4 dp out of it", got)
	}

	still := newTouched(t, true)
	window = pixelAt(still.tester.Image(), 600, 500)
	still.tester.Key(0, ui.KeyTab)
	still.tester.Frame()
	still.tester.Frame()
	if got := still.reach(window); got < place-1 {
		t.Errorf("the ring reaches %.0f dp out in the second frame where the desktop asks for less motion, where its place is %d", got, place)
	}
}

// scaleOf is how much larger than the layout gives it the box of the button shows.
func (h *touched) scaleOf(name string) float32 {
	for _, n := range h.nodes() {
		if n.Role == RoleButton && n.Name == name {
			return n.El.Bounds().W / n.El.LayoutBounds().W
		}
	}
	return 0
}

// A button breathes while the pointer is over it and moves over it: it swells by a few per cent at the most, never shrinks, and
// settles to exactly its size once the tail of the desktop is over, when nothing asks for a frame. A pointer that rests on it lets
// it come to rest.
func TestAButtonBreathesWhileThePointerMovesOverItAndSettlesAfterTheTail(t *testing.T) {
	h := newTouched(t, false)
	centre := h.at(h.button.W / 2)
	if got := h.scaleOf("Install"); got != 1 {
		t.Fatalf("the button shows at %.4f of its size before the pointer comes", got)
	}
	h.tester.MoveTo(centre)
	var scales []float32
	for range 150 {
		h.tester.Advance(16 * time.Millisecond)
		scales = append(scales, h.scaleOf("Install"))
	}
	most, least := float32(0), float32(2)
	for _, sc := range scales {
		most, least = max(most, sc), min(least, sc)
	}
	limit := float32(1 + HoverBreath*BreathScale)
	t.Logf("breath: least %.4f most %.4f limit %.4f", least, most, limit)
	if most < 1.002 || most > limit+0.0005 || least < 1-0.0005 {
		t.Errorf("the button shows between %.4f and %.4f of its size while the pointer is over it, where it swells to %.4f at the most", least, most, limit)
	}
	// It moves: the swell is not the same in each frame.
	moved := 0
	for i := 1; i < len(scales); i++ {
		if scales[i] != scales[i-1] {
			moved++
		}
	}
	if moved < 30 {
		t.Errorf("the scale changed in %d of %d frames", moved, len(scales))
	}
	// The pointer rests: the tail ends, the button is its size and the window asks for nothing.
	h.tester.Advance(DesktopTail + time.Second)
	if got := h.scaleOf("Install"); got != 1 {
		t.Errorf("the button shows at %.5f of its size after the tail", got)
	}
	if n, asks := h.frames(2 * time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn two seconds after the tail, with the pointer resting on the button (requested %v)", n, asks)
	}
	// Moving over it wakes it again.
	h.tester.MoveTo(h.at(h.button.W/2 + 20))
	h.tester.Advance(300 * time.Millisecond)
	if _, asks := h.frames(16 * time.Millisecond); !asks {
		t.Error("the button does not wake as the pointer moves over it")
	}
}

// A button that is disabled does not breathe, and where the desktop asks for less motion none does: the chip is the same.
func TestOnlyAnEnabledButtonBreathesAndNotWhereTheDesktopAsksForLess(t *testing.T) {
	h := newTouched(t, false)
	h.tester.MoveTo(ui.Point{X: h.rectOf(RoleButton, "Remove").X + 20, Y: h.rectOf(RoleButton, "Remove").Y + 10})
	for range 60 {
		h.tester.Advance(16 * time.Millisecond)
		if got := h.scaleOf("Remove"); got != 1 {
			t.Fatalf("a disabled button shows at %.4f of its size", got)
		}
	}
	chip := h.rectOf(RoleButton, "Stable")
	h.tester.MoveTo(ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2})
	grew := false
	for range 100 {
		h.tester.Advance(16 * time.Millisecond)
		if h.scaleOf("Stable") > 1.002 {
			grew = true
		}
	}
	if !grew {
		t.Error("a chip does not breathe while the pointer is over it")
	}

	still := newTouched(t, true)
	still.tester.MoveTo(still.at(still.button.W / 2))
	for range 60 {
		still.tester.Advance(16 * time.Millisecond)
		if got := still.scaleOf("Install"); got != 1 {
			t.Fatalf("a button shows at %.4f of its size where the desktop asks for less motion", got)
		}
	}
	if n, asks := still.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn with the pointer on a button where the desktop asks for less motion (requested %v)", n, asks)
	}
}

// A window that is hidden, or has lost the focus, stops the breath of a button at once: it is its size in the next frame, and
// nothing asks for a frame.
func TestAButtonStopsBreathingAtOnceInAWindowThatIsHiddenOrLosesTheFocus(t *testing.T) {
	for name, stop := range map[string]func(*touched){
		"hidden":    func(h *touched) { h.tester.SetWindowHidden(true) },
		"unfocused": func(h *touched) { h.tester.SetWindowActive(false) },
	} {
		h := newTouched(t, false)
		h.tester.MoveTo(h.at(h.button.W / 2))
		h.tester.Advance(200 * time.Millisecond)
		if n, _ := h.frames(200 * time.Millisecond); n < 4 {
			t.Fatalf("%s: the button is not awake with the pointer moving over it: %d frames in 200 ms", name, n)
		}
		stop(h)
		h.tester.Advance(16 * time.Millisecond)
		if got := h.scaleOf("Install"); got != 1 {
			t.Errorf("%s: the button shows at %.4f of its size after the window stopped", name, got)
		}
		if n, asks := h.frames(time.Second); n > 1 || asks {
			t.Errorf("%s: %d frames were drawn in the second after the window stopped (requested %v)", name, n, asks)
		}
	}
}
