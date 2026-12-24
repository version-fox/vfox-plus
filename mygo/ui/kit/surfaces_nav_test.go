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

// navigated is a window with a navigation bar of three destinations at the bottom, the first of them selected, and one with a rail
// of the same at its side, drawn by the springs of the desktop.
type navigated struct{ *tested }

func newNavigated(t *testing.T, reduced bool) *navigated {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	destinations := []NavDestination{{Icon: "check", Label: "Home"}, {Icon: "add", Label: "Plugins"}, {Icon: "more", Label: "Settings"}}
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
			NavBar(k, NavBarSpec{ID: "bar", Destinations: destinations, Selected: 0, OnSelect: func(int) {}})
		})
	}, 360, 300, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &navigated{h}
}

// indicatorOf is the indicator of the destination, at its full width: 64 dp wide and 32 high, in the middle of the destination,
// below its padding. A destination that is not selected draws it half as wide, as a disc, until it is.
func (h *navigated) indicatorOf(name string) ui.Rect {
	r := h.rectOf(RoleButton, name)
	return ui.Rect{X: r.X + (r.W-64)/2, Y: r.Y + barPadding, W: 64, H: 32}
}

// A destination of the navigation that has the keyboard focus draws the ring of it around its indicator, growing out from its edge
// on the default spatial spring, as the ring of a button does: it is at the edge, and faint, in the first frames, and then it is
// out from the edge, in the colour of the secondary role; and it goes with the focus.
func TestTheRingOfADestinationOfTheNavigationGrowsOutFromTheIndicator(t *testing.T) {
	h := newNavigated(t, false)
	ring := h.env.theme.Peek().Colors.Secondary
	ind := h.indicatorOf("Home")
	edge := ui.Point{X: ind.X + 1, Y: ind.Y + ind.H/2}
	out := ui.Point{X: ind.X - 3.5, Y: ind.Y + ind.H/2}
	before := func(at ui.Point) s.Color { return pixelAt(h.tester.Image(), int(at.X), int(at.Y)) }
	edgeBefore, outBefore := before(edge), before(out)
	full := colourGap(ring, outBefore)
	if full < 40 {
		t.Fatalf("the ring has the colour of what is under it (%v and %v)", ring, outBefore)
	}
	if err := h.tester.Focus("Home"); err != nil {
		t.Fatalf("Focus(Home): %v", err)
	}
	var atEdge, atOut []float32
	for range 24 {
		h.tester.Advance(0)
		atEdge = append(atEdge, colourGap(before(edge), edgeBefore))
		atOut = append(atOut, colourGap(before(out), outBefore))
	}
	h.tester.Advance(time.Second)
	restOut, restEdge := colourGap(before(out), outBefore), colourGap(before(edge), edgeBefore)
	reached := func(gaps []float32, share float32) int {
		for i, g := range gaps {
			if g >= full*share {
				return i
			}
		}
		return -1
	}
	if atOut[0] > full*0.5 {
		t.Errorf("the ring is out from the edge in the first frame after the focus (%.0f of %.0f): it grows out", atOut[0], full)
	}
	if restOut < full*0.85 {
		t.Errorf("the ring shows %.0f of %.0f out from the edge a second after the focus came", restOut, full)
	}
	if first := reached(atEdge, 0.2); first < 0 || first > reached(atOut, 0.85) {
		t.Errorf("the ring was not at the edge before it was out from it: at the edge %.0f, out from it %.0f", atEdge, atOut)
	}
	if restEdge > full*0.2 {
		t.Errorf("the ring still shows %.0f of %.0f at the edge a second after the focus came: it moved out", restEdge, full)
	}
	// It goes with the focus, which the window takes away as it loses the keyboard.
	h.tester.SetFocused(false)
	h.tester.Advance(time.Second)
	if gone := colourGap(before(out), outBefore); gone > full*0.2 {
		t.Errorf("the ring still shows %.0f of %.0f a second after the focus went", gone, full)
	}
}

// Where the desktop asks for less motion the ring is at its place at once.
func TestTheRingOfADestinationOfTheNavigationIsAtItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	h := newNavigated(t, true)
	ring := h.env.theme.Peek().Colors.Secondary
	ind := h.indicatorOf("Home")
	out := ui.Point{X: ind.X - 3.5, Y: ind.Y + ind.H/2}
	background := pixelAt(h.tester.Image(), int(out.X), int(out.Y))
	if err := h.tester.Focus("Home"); err != nil {
		t.Fatalf("Focus(Home): %v", err)
	}
	h.tester.Frame()
	h.tester.Frame()
	if gap, full := colourGap(pixelAt(h.tester.Image(), int(out.X), int(out.Y)), background), colourGap(ring, background); gap < full*0.85 {
		t.Errorf("the ring shows %.0f of %.0f two frames after the focus came, where nothing moves", gap, full)
	}
}

// A press on the selected destination spreads a ripple over its indicator from where it was pressed, as it does on a button: a
// moment after the press the end of the indicator that was pressed has changed more than the other end.
func TestAPressOnADestinationOfTheNavigationSpreadsARippleOverItsIndicator(t *testing.T) {
	tint := func(h *navigated, press, probe ui.Point, after time.Duration) float32 {
		h.tester.MoveTo(press)
		h.tester.Advance(300 * time.Millisecond)
		before := pixelAt(h.tester.Image(), int(probe.X), int(probe.Y))
		h.tester.PressButton(press, 0, 1)
		h.tester.Advance(after)
		return colourGap(pixelAt(h.tester.Image(), int(probe.X), int(probe.Y)), before)
	}
	a, b := newNavigated(t, false), newNavigated(t, false)
	ind := a.indicatorOf("Home")
	near := ui.Point{X: ind.X + 6, Y: ind.Y + 4}
	far := ui.Point{X: ind.X + ind.W - 6, Y: ind.Y + 4}
	nearFromNear := tint(a, near, near, 24*time.Millisecond)
	nearFromFar := tint(b, far, near, 24*time.Millisecond)
	t.Logf("ripple on the indicator: the near end after a press at it %.1f, after a press at the far end %.1f", nearFromNear, nearFromFar)
	if nearFromNear < nearFromFar+2 {
		t.Errorf("the near end shows %.1f steps of change 40 ms into a press at it, and %.1f into a press at the far end: the ripple is where it was pressed",
			nearFromNear, nearFromFar)
	}
}
