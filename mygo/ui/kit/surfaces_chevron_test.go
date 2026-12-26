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
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// chevroned is a window with a split button and a dropdown, whose chevrons turn over while their menus are open, drawn by the
// springs of the desktop.
type chevroned struct{ *tested }

func newChevroned(t *testing.T, reduced bool) *chevroned {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(60), s.Align(s.Start)).Children(func() {
			SplitButton(k, SplitButtonSpec{
				ID: "use", Label: "Use", MenuTooltip: "Options", OnClick: func() {},
				Items: []MenuItem{{Label: "Globally"}},
			})
			Dropdown(k, DropdownSpec{ID: "language", Value: "b", Choices: []Choice{{"a", "System"}, {"b", "English"}}, OnSelect: func(string) {}, Width: 240})
		})
	}, 400, 400, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &chevroned{h}
}

// chevronOf is the chevron of the control that opens a menu, which the button of the name holds.
func (h *chevroned) chevronOf(name string) ui.Element {
	box := h.rectOf(RoleButton, name)
	for _, n := range h.nodes() {
		if n.Role == RoleIcon && n.Rect.X >= box.X && n.Rect.X+n.Rect.W <= box.X+box.W && n.Rect.Y >= box.Y && n.Rect.Y+n.Rect.H <= box.Y+box.H {
			return n.El
		}
	}
	h.t.Fatalf("no chevron in the button %q", name)
	return ui.Element{}
}

// turnOf is how far the element is turned, in degrees to the right, as it is shown: where the middle of its top edge is, seen from
// its middle. A turn past a half comes back as less than 0, and is counted from 180 on.
func turnOf(el ui.Element) float64 {
	box := el.LayoutBounds()
	topX, topY := el.LocalToWindow(box.W/2, 0)
	midX, midY := el.LocalToWindow(box.W/2, box.H/2)
	turn := math.Atan2(float64(topX-midX), float64(midY-topY)) * 180 / math.Pi
	if turn < -90 {
		turn += 360
	}
	return turn
}

// scaleOf is how large the element is shown of the size that the layout gave it: the length of its middle line as it is shown (the box
// that a turned element covers is larger than it, and says nothing of its size).
func scaleOf(el ui.Element) float64 {
	box := el.LayoutBounds()
	x0, y0 := el.LocalToWindow(0, box.H/2)
	x1, y1 := el.LocalToWindow(box.W, box.H/2)
	return math.Hypot(float64(x1-x0), float64(y1-y0)) / float64(box.W)
}

// sampled is how far the chevron is turned in each of the frames that the time takes, from the first after the call.
func (h *chevroned) sampled(el ui.Element, frames int) []float64 {
	var turns []float64
	for range frames {
		h.tester.Advance(0)
		turns = append(turns, turnOf(el))
	}
	return turns
}

// extremes are the least and the greatest of the turns, and how many of them are neither at the start nor at the end of the turn
// from `from` to `to` degrees (more than 5 away from both).
func extremes(turns []float64, from, to float64) (least, most float64, between int) {
	least, most = turns[0], turns[0]
	for _, v := range turns {
		least, most = min(least, v), max(most, v)
		if math.Abs(v-from) > 5 && math.Abs(v-to) > 5 {
			between++
		}
	}
	return least, most, between
}

// The chevron of a split button, and that of a dropdown, turn over on the fast spatial spring while their menus are open, and turn
// back as they shut: in steps, and not at once, going past where they stop by a little before they settle, and they rest at the
// half turn and at none.
func TestTheChevronsTurnOverWhileTheirMenusAreOpenAndBackAsTheyShut(t *testing.T) {
	for name, open := range map[string]string{"the split button": "Options", "the dropdown": "English"} {
		h := newChevroned(t, false)
		chevron := h.chevronOf(open)
		if got := turnOf(chevron); math.Abs(got) > 0.5 {
			t.Fatalf("%s: the chevron of a menu that is shut is turned by %.1f degrees", name, got)
		}
		if err := h.tester.Click(open); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		opening := h.sampled(chevron, 40)
		least, most, between := extremes(opening, 0, 180)
		if between < 3 || least < -1 {
			t.Errorf("%s: the chevron is seen between its ends in %d frames as the menu opens, and at least %.1f: %.0f", name, between, least, opening)
		}
		if most < 181 || most > 215 {
			t.Errorf("%s: the chevron goes to %.1f degrees on its way to 180, where the spring of the desktop takes it past by a little", name, most)
		}
		for i := 1; i < 6; i++ {
			if opening[i] < opening[i-1]-0.5 {
				t.Errorf("%s: the chevron turned back at the start, in frame %d: %.0f", name, i, opening)
			}
		}
		h.tester.Advance(time.Second)
		if got := turnOf(chevron); math.Abs(got-180) > 0.5 {
			t.Errorf("%s: the chevron of a menu that is open is turned by %.1f degrees, want 180", name, got)
		}

		h.tester.Key(0, ui.KeyEscape)
		closing := h.sampled(chevron, 40)
		_, _, between = extremes(closing, 180, 0)
		if between < 3 {
			t.Errorf("%s: the chevron is seen between its ends in %d frames as the menu shuts: %.0f", name, between, closing)
		}
		h.tester.Advance(time.Second)
		if got := turnOf(chevron); math.Abs(got) > 0.5 {
			t.Errorf("%s: the chevron of a menu that is shut again is turned by %.1f degrees, want 0", name, got)
		}
		before := h.tester.Stats().Frames
		h.tester.Advance(2 * time.Second)
		if n := h.tester.Stats().Frames - before; n != 0 || h.tester.FrameRequested() {
			t.Errorf("%s: %d frames were drawn in the two seconds after the chevron was still (requested %v)", name, n, h.tester.FrameRequested())
		}
	}
}

// Where the desktop asks for less motion the chevron is over at once.
func TestTheChevronsTurnOverAtOnceWhereNothingMoves(t *testing.T) {
	h := newChevroned(t, true)
	chevron := h.chevronOf("Options")
	if err := h.tester.Click("Options"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if got := turnOf(chevron); math.Abs(got-180) > 0.5 {
		t.Errorf("the chevron is turned by %.1f degrees a frame after the menu opened, where nothing moves, want 180", got)
	}
}
