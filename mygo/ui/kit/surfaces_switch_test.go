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

// switching is a window with one switch, which a click turns on and off, drawn by the springs of the desktop.
type switching struct {
	*tested
	on    *ui.Signal[bool]
	track ui.Rect
}

// newSwitching makes the window: a switch of 52 by 32 dp, off, at rest.
func newSwitching(t *testing.T, reduced bool) *switching {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	var on *ui.Signal[bool]
	tester := newTester(t, env, func(k Ctx) {
		on = ui.NewSignal(false)
		ui.Column().Style(s.Padding(40)).Children(func() {
			Switch(k, func() SwitchSpec {
				return SwitchSpec{ID: "sw", Label: "Notify", On: on.Get(), OnChange: func(v bool) { on.Set(v) }}
			})
		})
	}, 400, 300, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &switching{tested: h, on: on, track: h.rectOf(RoleSwitch, "Notify")}
}

// middle is the middle of the track.
func (h *switching) middle() ui.Point {
	return ui.Point{X: h.track.X + h.track.W/2, Y: h.track.Y + h.track.H/2}
}

// thumb is where the thumb is across the track, from the start of the track: the first and the last of the pixels of the row of
// its middle that are of the colour of the thumb, leaving out the first and the last 3 dp, which the outline of the track is of the
// colour of a thumb that is off. It is 0, 0 where the thumb is not seen.
func (h *switching) thumb(want s.Color) (from, to float32) { return h.thumbIn(h.tester.Image(), want) }

// thumbIn is thumb in a picture of the window.
func (h *switching) thumbIn(img *image.RGBA, want s.Color) (from, to float32) {
	y := int(h.track.Y + h.track.H/2)
	from = -1
	for x := 3; x < int(h.track.W)-3; x++ {
		if colourGap(pixelAt(img, int(h.track.X)+x, y), want) <= 18 {
			if from < 0 {
				from = float32(x)
			}
			to = float32(x + 1)
		}
	}
	return max(from, 0), to
}

// check is the check in the thumb as the window shows it: the icon inside the box of the track, with the colour that it was asked
// for, and whether it is there (it is made once the thumb has left the end that it is off at). Each call is a frame on.
func (h *switching) check() (el ui.Element, opacity float32, found bool) {
	for _, n := range h.nodes() {
		if n.Role == RoleIcon && n.Rect.X >= h.track.X && n.Rect.X+n.Rect.W <= h.track.X+h.track.W+2 &&
			n.Rect.Y >= h.track.Y-2 && n.Rect.Y+n.Rect.H <= h.track.Y+h.track.H+2 {
			return n.El, float32(n.Color.A) / 255, true
		}
	}
	return ui.Element{}, 0, false
}

// checked is what the check looks like in a frame: how large it is shown of its own size, how far it is turned in degrees, and how
// opaque it is.
type checked struct{ scale, turn, opacity float64 }

// checks is the check in each of the frames that follow, from where the window is now. A frame in which the check is not there has no
// entry in it: the first of them is the first in which it is made.
func (h *switching) checks(frames int) []checked {
	var seen []checked
	for range frames {
		el, opacity, found := h.check()
		if !found {
			continue
		}
		seen = append(seen, checked{scaleOf(el), turnOf(el), float64(opacity)})
	}
	return seen
}

// The thumb of a switch stretches while it is pressed: it grows to SwitchThumbPressed and reaches out SwitchStretch more toward the
// end that it will travel to, on a spring that gives a little, and goes back when it is let go, to the place of the state that the
// click gave. It keeps its edge at the other end: a switch that is off leans to the end, and one that is on to the start.
func TestTheThumbOfASwitchStretchesWhilePressedTowardWhereItWillGo(t *testing.T) {
	h := newSwitching(t, false)
	theme := h.env.theme.Peek()
	off, on := theme.Colors.Outline, theme.Colors.OnPrimary
	from, to := h.thumb(off)
	if to-from < SwitchThumbOff-2 || to-from > SwitchThumbOff+2 || from < 6 || from > 10 {
		t.Fatalf("the thumb of the switch that is off spans %.0f to %.0f dp of the track, where it is %d dp from 8", from, to, SwitchThumbOff)
	}

	// Pressed, it grows, reaching out toward the end.
	h.tester.PressButton(h.middle(), 0, 1)
	var widths []float32
	var right float32
	for range 14 {
		h.tester.Advance(16 * time.Millisecond)
		f, e := h.thumb(off)
		widths = append(widths, e-f)
		right = e
	}
	if widths[0] > SwitchThumbPressed {
		t.Errorf("the thumb is %.0f dp wide in the first frames of the press, where it grows from %d: %v", widths[0], SwitchThumbOff, widths)
	}
	last := widths[len(widths)-1]
	const stretched = SwitchThumbPressed + SwitchStretch
	if last < stretched-4 || last > stretched+6 {
		t.Errorf("the thumb of a pressed switch is %.0f dp wide, where it grows to %d and stretches to %d: %v", last, SwitchThumbPressed, stretched, widths)
	}
	if right < 36 {
		t.Errorf("the thumb of the pressed switch ends %.0f dp from the start of the track, where it reaches out to the end", right)
	}
	h.tester.Advance(600 * time.Millisecond)
	if f, e := h.thumb(off); e-f < stretched-3 || e-f > stretched+1 {
		t.Errorf("the thumb held down rests at %.0f dp wide, where %d is its size", e-f, stretched)
	}

	// Let go, it goes on, as the spring of the thumb takes it, to the end of the track and becomes the thumb of a switch that is on.
	h.tester.ReleaseButton(h.middle(), 0)
	h.tester.Advance(time.Second)
	if !h.on.Peek() {
		t.Fatal("the click did not turn the switch on")
	}
	f, e := h.thumb(on)
	if e-f < SwitchThumbOn-2 || e-f > SwitchThumbOn+2 || e < 46 {
		t.Errorf("the thumb of the switch that is on spans %.0f to %.0f dp of the track, where it is %d dp wide at the end", f, e, SwitchThumbOn)
	}

	// Pressed again, it reaches out toward the start, which it will go to.
	h.tester.PressButton(h.middle(), 0, 1)
	h.tester.Advance(700 * time.Millisecond)
	f, e = h.thumb(on)
	if f > 20 || e < 46 || e-f < stretched-3 {
		t.Errorf("the thumb of a pressed switch that is on spans %.0f to %.0f dp, where it keeps its end and reaches %d dp toward the start", f, e, SwitchStretch)
	}
	h.tester.ReleaseButton(h.middle(), 0)
	h.tester.Advance(time.Second)

	// Nothing asks for a frame once it is at rest, after the tail of the breath of the pointer, which does not touch a switch.
	if n, asks := h.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn a second after the switch came to rest (requested %v)", n, asks)
	}
}

// frames is how many frames the window draws in the time, and whether it asks for one after it.
func (h *switching) frames(d time.Duration) (drawn int, asks bool) {
	before := h.tester.Stats().Frames
	h.tester.Advance(d)
	return h.tester.Stats().Frames - before, h.tester.FrameRequested()
}

// The check mark morphs into the thumb as it arrives: it grows from SwitchCheckFrom of its size, turns in from a quarter of a turn back
// and comes out of nothing, all on the spring of the thumb, so that it is small, turned and faint in the first frames that it is
// seen in, and settles at its size, upright and whole, as the thumb comes to its place. (It is measured by where the window shows
// it, and not by pixels: the picture of a test window does not draw the icons that the census is told of.)
func TestTheCheckInTheThumbOfASwitchGrowsAndTurnsInAsTheThumbArrives(t *testing.T) {
	h := newSwitching(t, false)
	if _, _, found := h.check(); found {
		t.Fatal("the switch that is off has a check in it")
	}
	if err := h.tester.Click("Notify"); err != nil {
		t.Fatal(err)
	}
	seen := h.checks(40)
	if len(seen) < 30 {
		t.Fatalf("the check is seen in %d of 40 frames after the click", len(seen))
	}
	first, last := seen[0], seen[len(seen)-1]
	t.Logf("first %+v, last %+v", first, last)
	if first.scale > 0.75 || first.scale < SwitchCheckFrom-0.05 {
		t.Errorf("the check is %.2f of its size where it is first seen, where it grows from %.1f", first.scale, SwitchCheckFrom)
	}
	if first.turn > SwitchCheckTurn/3 {
		t.Errorf("the check is turned by %.0f degrees where it is first seen, where it turns in from %d", first.turn, SwitchCheckTurn)
	}
	if first.opacity > 0.6 {
		t.Errorf("the check is %.2f opaque where it is first seen, where it comes out of nothing", first.opacity)
	}
	if math.Abs(last.scale-1) > 0.01 || math.Abs(last.turn) > 0.5 || last.opacity < 0.99 {
		t.Errorf("the check at rest is %.2f of its size, turned by %.1f degrees, %.2f opaque: want 1, 0, 1", last.scale, last.turn, last.opacity)
	}
	// It grows and turns in on its way, in steps, and goes a little past where it stops, as the thumb does, before it settles.
	rising, most, turning := 0, 0.0, 0
	for i, c := range seen {
		most = max(most, c.scale)
		if i > 0 && c.scale > seen[i-1].scale {
			rising++
		}
		if i > 0 && c.turn > seen[i-1].turn {
			turning++
		}
	}
	if rising < 4 || turning < 4 {
		t.Errorf("the check grows in %d frames and turns in %d, where it takes a few: %+v", rising, turning, seen[:12])
	}
	if most < 1.01 || most > 1.3 {
		t.Errorf("the check goes to %.2f of its size on its way to 1, where the spring gives a little", most)
	}

	// And it goes the way that it came as the switch is turned off: out of sight, small and faint, and then it is gone.
	if err := h.tester.Click("Notify"); err != nil {
		t.Fatal(err)
	}
	out := h.checks(40)
	if len(out) == 0 || len(out) > 38 {
		t.Fatalf("the check was seen in %d of 40 frames after the switch was turned off, where it goes once the thumb is back", len(out))
	}
	if out[0].scale < 0.6 || out[len(out)-1].scale > 0.7 {
		t.Errorf("the check goes from %.2f to %.2f of its size as the thumb goes back, where it shrinks", out[0].scale, out[len(out)-1].scale)
	}
}

// Where the desktop asks for less motion the thumb is where the state is at once, and the press draws no stretch that moves.
func TestTheThumbOfASwitchIsAtItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	h := newSwitching(t, true)
	if err := h.tester.Click("Notify"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.tester.Frame()
	on := h.env.theme.Peek().Colors.OnPrimary
	if f, e := h.thumb(on); e-f < SwitchThumbOn-2 || e < 46 {
		t.Errorf("the thumb spans %.0f to %.0f dp two frames after the click, where it is at the end at once", f, e)
	}
	// So is the check in it: whole, upright and opaque from the first frame that it is seen in.
	for _, c := range h.checks(3) {
		if math.Abs(c.scale-1) > 0.01 || math.Abs(c.turn) > 0.5 || c.opacity < 0.99 {
			t.Errorf("the check is %.2f of its size, turned by %.1f degrees and %.2f opaque where nothing moves", c.scale, c.turn, c.opacity)
		}
	}
	if n, asks := h.frames(time.Second); n != 0 || asks {
		t.Errorf("%d frames were drawn where nothing moves (requested %v)", n, asks)
	}
}
