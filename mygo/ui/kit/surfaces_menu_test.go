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

// menued is a window with a split button whose menu has five entries, which the tests open and count frame by frame.
type menued struct {
	*tested
	names []string
}

func newMenued(t *testing.T, reduced bool) *menued {
	t.Helper()
	return newMenuedWith(t, reduced, []string{"Alpha", "Bravo", "Charlie", "Delta", "Echo"})
}

// newMenuedWith is newMenued for a menu that has the entries named.
func newMenuedWith(t *testing.T, reduced bool, names []string) *menued {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Align(s.Start)).Children(func() {
			items := make([]MenuItem, len(names))
			for i, name := range names {
				items[i] = MenuItem{Label: name, OnClick: func() {}}
			}
			SplitButton(k, SplitButtonSpec{ID: "use", Label: "Use", MenuTooltip: "Options", OnClick: func() {}, Items: items})
		})
	}, 400, 800, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &menued{tested: h, names: names}
}

// rises is how far each entry is below the place that the menu gives it, in dp, as it is shown: the entry and the panel are as the
// poses of them show them. The panel is moved and not scaled as it grows, so its box and the entry's differ by the rise alone.
func (h *menued) rises(panel ui.Element, entries []ui.Element) []float32 {
	shown, laid := panel.Bounds(), panel.LayoutBounds()
	if shown.H <= 0 || laid.H <= 0 {
		return make([]float32, len(entries))
	}
	rises := make([]float32, len(entries))
	for i, entry := range entries {
		eShown, eLaid := entry.Bounds(), entry.LayoutBounds()
		rises[i] = (eShown.Y - shown.Y) - (eLaid.Y - laid.Y)
	}
	return rises
}

// open opens the menu with a click, and gives its panel and its entries, in the order that the menu has them.
func (h *menued) open() (panel ui.Element, entries []ui.Element) {
	if err := h.tester.Click("Options"); err != nil {
		h.t.Fatal(err)
	}
	for _, n := range h.nodes() {
		if n.Role == RoleMenu {
			panel = n.El
		}
	}
	for _, name := range h.names {
		n, ok := h.node(RoleMenuItem, name)
		if !ok {
			h.t.Fatalf("the menu has no entry %q; it shows %q", name, h.tester.Texts())
		}
		entries = append(entries, n.El)
	}
	return panel, entries
}

// The entries of a menu come in one after the other: they start StaggerRise below their places, and each one sets off StaggerStep
// after the one before it, so that the first is nearer its place than the second, and the second than the third, until they are all
// in their places. Where the desktop asks for less motion they are in their places as the menu opens.
func TestTheEntriesOfAMenuComeInOneAfterTheOther(t *testing.T) {
	h := newMenued(t, false)
	panel, entries := h.open()
	if panel.LayoutBounds().H == 0 {
		t.Fatal("the menu has no panel")
	}
	var frames [][]float32
	for range 40 {
		h.tester.Advance(0)
		frames = append(frames, h.rises(panel, entries))
	}
	for i, rises := range frames {
		// While they come, an entry is never further from its place than where it starts, and none goes past it.
		for j, rise := range rises {
			if rise > StaggerRise+0.5 || rise < -3 {
				t.Errorf("frame %d: entry %d is %.1f dp below its place, where it starts at %v", i, j, rise, float32(StaggerRise))
			}
		}
	}
	ordered := 0
	for _, rises := range frames {
		inOrder := true
		for j := 1; j < len(rises); j++ {
			if rises[j] < rises[j-1]+0.05 {
				inOrder = false
			}
		}
		if inOrder {
			ordered++
		}
	}
	if ordered < 3 {
		t.Errorf("the first entry was nearer its place than the second, and so on, in %d frames only: %.1f", ordered, frames)
	}
	h.tester.Advance(time.Second)
	for j, rise := range h.rises(panel, entries) {
		if rise > 0.1 || rise < -0.1 {
			t.Errorf("entry %d is %.2f dp from its place once the menu has come", j, rise)
		}
	}
}

// A menu is in view whole, so no entry of it is nearer its place than one above it, however long it is: the entries after the last that
// takes part in the entrance (StaggerMax of them) come in with that one, and not at once, which would show the last of them while the
// first are not yet there.
func TestNoEntryOfALongMenuIsNearerItsPlaceThanOneAboveIt(t *testing.T) {
	names := make([]string, StaggerMax+3)
	for i := range names {
		names[i] = "Entry " + string(rune('A'+i))
	}
	h := newMenuedWith(t, false, names)
	panel, entries := h.open()
	if panel.LayoutBounds().H == 0 {
		t.Fatal("the menu has no panel")
	}
	staggered := false
	for frame := range 40 {
		h.tester.Advance(0)
		rises := h.rises(panel, entries)
		for j := 1; j < len(rises); j++ {
			// An entry rests within RisePrecision of its place, and the one below it, which sets off later, may still be in the tail of its
			// spring, past its place by that much and a little more, when the one above it has rested.
			if rises[j] < rises[j-1]-2*RisePrecision {
				t.Errorf("frame %d: entry %d is %.2f dp below its place and the entry %d above it %.2f: the lower is the nearer", frame, j, rises[j], j-1, rises[j-1])
			}
		}
		// The entries from the last that takes part on come in together.
		for j := StaggerMax; j < len(rises); j++ {
			if d := rises[j] - rises[StaggerMax-1]; d > 0.05 || d < -0.05 {
				t.Errorf("frame %d: entry %d is %.2f dp below its place, where entry %d, which it comes in with, is %.2f", frame, j, rises[j], StaggerMax-1, rises[StaggerMax-1])
			}
		}
		if rises[0] < rises[len(rises)-1]-2 {
			staggered = true
		}
	}
	if !staggered {
		t.Error("the first entry was never nearer its place than the last: the entries do not come in one after the other")
	}
	h.tester.Advance(time.Second)
	for j, rise := range h.rises(panel, entries) {
		if rise > 0.1 || rise < -0.1 {
			t.Errorf("entry %d is %.2f dp from its place once the menu has come", j, rise)
		}
	}
}

func TestTheEntriesOfAMenuAreInTheirPlacesAtOnceWhereNothingMoves(t *testing.T) {
	h := newMenued(t, true)
	panel, entries := h.open()
	h.tester.Frame()
	for j, rise := range h.rises(panel, entries) {
		if rise > 0.1 || rise < -0.1 {
			t.Errorf("entry %d is %.2f dp from its place a frame after the menu opened, where nothing moves", j, rise)
		}
	}
}
