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

// The rise of a row (rise.go) and the parts that a list gives a whole row (ListItemSpec.Parts): a row that has the Part of Rise comes in
// StaggerRise dp below its place on its turn, as the rows of an entrance do, and draws no layer for it; where the theme or the desktop
// asks for less motion it is in its place at once.

import (
	"fmt"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// risen is a window with a list of rows that rise as they are made, in the group that options make, under a label that does not move.
type risen struct {
	*tested
	ref string
}

func newRisen(t *testing.T, reduced bool, rows int, options ...ListOption) *risen {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	h := &risen{ref: "above the list"}
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			Label(k, func() string { return h.ref }, Type(BodyMedium), k.Colors().OnSurface)
			ListGroup(k, func() []ListItemSpec {
				items := make([]ListItemSpec, rows)
				for i := range items {
					items[i] = ListItemSpec{
						ID: fmt.Sprint("row", i), Title: fmt.Sprint("row ", i),
						Parts: func() []Part { return []Part{Rise(k, i)} },
					}
				}
				return items
			}, options...)
		})
	}, 360, 800, motionOptions(reduced))
	h.tested = &tested{t: t, env: env, tester: tester}
	return h
}

// below is how far the row is drawn below the label above the list, in dp.
func (h *risen) below(row int) float32 {
	h.t.Helper()
	ref, ok := primTop(h.tester, h.ref)
	if !ok {
		h.t.Fatalf("the window does not show %q", h.ref)
	}
	y, ok := primTop(h.tester, fmt.Sprint("row ", row))
	if !ok {
		h.t.Fatalf("the window does not show row %d", row)
	}
	return y - ref
}

// risenOptions are the groups that a list is made as: plain, and the two that move their rows as they come and go and are moved.
var risenOptions = map[string][]ListOption{
	"plain":    nil,
	"collapse": {CollapseRows()},
	"reorder":  {CollapseRows(), ReorderRows()},
}

func TestARowThatHasARiseComesInAfterTheOneBeforeIt(t *testing.T) {
	for name, options := range risenOptions {
		t.Run(name, func(t *testing.T) {
			h := newRisen(t, false, 10, options...)
			h.tester.Frame()
			// Where the rows are once the springs have settled.
			rest := map[int]float32{}
			after := newRisen(t, true, 10, options...)
			after.tester.Frame()
			for i := range 10 {
				rest[i] = after.below(i)
			}
			// The first frame that shows the rows has each StaggerRise dp below its place, the eighth too: it waits for its turn there.
			for i := range StaggerMax {
				if got := h.below(i) - rest[i]; math.Abs(float64(got-StaggerRise)) > 0.6 {
					t.Errorf("row %d starts %.1f dp from its place, want %d", i, got, StaggerRise)
				}
			}
			// The ninth and the tenth do not take part: they are where they are.
			for _, i := range []int{StaggerMax, StaggerMax + 1} {
				if got := h.below(i) - rest[i]; math.Abs(float64(got)) > 0.01 {
					t.Errorf("row %d is %.1f dp from its place: it takes no part in the entrance", i, got)
				}
			}
			// They come nearer their places, the first before the next; and they make no layer.
			layers := h.tester.Stats().Layers
			for frame := range 40 {
				h.tester.Advance(primFrame)
				for i := range StaggerMax {
					off := h.below(i) - rest[i]
					if i == 0 {
						continue
					}
					if before := h.below(i-1) - rest[i-1]; math.Abs(float64(off)) < math.Abs(float64(before))-0.3 {
						t.Errorf("frame %d: row %d is %.1f dp from its place, nearer than row %d, %.1f, which set off before it", frame, i, off, i-1, before)
					}
				}
			}
			if made := h.tester.Stats().Layers - layers; made != 0 {
				t.Errorf("%d layers were made as the rows rose: the rise is a pose, which draws none", made)
			}
			h.tester.Advance(2 * time.Second)
			for i := range StaggerMax {
				if got := h.below(i) - rest[i]; math.Abs(float64(got)) > 0.01 {
					t.Errorf("row %d is %.2f dp from its place after the rise", i, got)
				}
			}
			if h.tester.Animating() || h.tester.FrameRequested() {
				t.Error("the window still asks for frames once the rows are in their places")
			}
		})
	}
}

func TestARowThatHasARiseIsInItsPlaceAtOnceWhereTheThemeAsksForLessMotion(t *testing.T) {
	for name, options := range risenOptions {
		t.Run(name, func(t *testing.T) {
			h := newRisen(t, true, 10, options...)
			h.tester.Frame()
			var first []float32
			for i := range 10 {
				first = append(first, h.below(i))
			}
			// No spring is made for a row that does not move, and nothing asks for a frame to run one.
			if h.tester.Animating() || h.tester.FrameRequested() {
				t.Error("the window asks for frames after the first, where the rows do not move")
			}
			h.tester.Advance(2 * time.Second)
			for i := range 10 {
				if got := h.below(i); got != first[i] {
					t.Errorf("row %d is at %.1f dp in the first frame and at %.1f at rest: it moved where nothing moves", i, first[i], got)
				}
			}
		})
	}
}
