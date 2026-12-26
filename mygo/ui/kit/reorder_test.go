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
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// reordering is a window with a column of rows made by a ui.For, which the items that it follows put in order, whose rows glide to the
// places that the layout gives them (Reorder, or ReorderRows of a group).
type reordering struct {
	tester *ui.Tester
	set    func([]string)
}

// newReordering makes the window with the rows of the items, in a theme that moves what it moves or, where reduced says so, that moves
// nothing; where quiet is set the desktop asks for less motion. Where glide is not set, the rows have no style of motion.
func newReordering(t *testing.T, items []string, reduced, quiet, glide bool) *reordering {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	names := ui.NewSignalFunc(items, slices.Equal[[]string])
	r := &reordering{set: names.Set}
	r.tester = newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface)).Children(func() {
			ui.For(names.Get, func(name string) string { return name }, func(name string) {
				row := ui.Row().Style(s.Height(40), s.Padding(8), s.Align(s.Center))
				row.Children(func() { Label(k, name, Type(BodyLarge), cs.OnSurface) })
				if glide {
					row.Style(Reorder(k))
				}
			})
		})
	}, 300, 320, motionOptions(quiet))
	r.tester.Frame()
	return r
}

// tops are where the rows with the names are drawn.
func (r *reordering) tops(t *testing.T, names ...string) []float64 {
	t.Helper()
	tops := make([]float64, len(names))
	for i, name := range names {
		box, ok := r.tester.Find(name)
		if !ok {
			t.Fatalf("the window does not show %q", name)
		}
		tops[i] = float64(box.Y)
	}
	return tops
}

// Rows that the layout moves glide to their new places on the default spatial spring: each is where it was in the first frame, goes one
// way, past its place by no more than its spring goes, and settles in it; those that do not move do not move at all; the window then asks
// for no frame and has made no layer.
func TestTheRowsThatChangePlaceGlideToTheirNewPlacesOnTheirSpring(t *testing.T) {
	names := []string{"alpha", "bravo", "charlie", "delta", "echo"}
	for name, order := range map[string][]string{
		"put in another order":             {"delta", "bravo", "echo", "alpha", "charlie"},
		"one comes and the rest move down": {"foxtrot", "alpha", "bravo", "charlie", "delta", "echo"},
		"one goes and the rest move up":    {"bravo", "charlie", "delta", "echo"},
	} {
		r := newReordering(t, names, false, false, true)
		tester := r.tester
		layers := tester.Stats().Layers
		kept := make([]string, 0, len(order))
		for _, n := range order {
			if n != "foxtrot" {
				kept = append(kept, n)
			}
		}
		from := r.tops(t, kept...)
		r.set(order)
		var paths [][]float64
		for range kept {
			paths = append(paths, nil)
		}
		primSteps(tester, 60, func() {
			for i, y := range r.tops(t, kept...) {
				paths[i] = append(paths[i], y)
			}
		})
		moved := 0
		for i, n := range kept {
			start, end := from[i], paths[i][len(paths[i])-1]
			distance := end - start
			if math.Abs(distance) < 0.5 {
				// Those that stay do not move at all.
				for f, y := range paths[i] {
					if math.Abs(y-start) > 0.01 {
						t.Errorf("%s: %s stays in its place and is at %.3f in frame %d, it was at %.3f", name, n, y, f, start)
					}
				}
				continue
			}
			moved++
			rel := make([]float64, len(paths[i]))
			for f, y := range paths[i] {
				rel[f] = (y - start) / distance
			}
			if got := primSpringFit(rel, 0, 1, Expressive.DefaultSpatial) * math.Abs(distance); got > 0.05*math.Abs(distance)+0.1 {
				t.Errorf("%s: %s is %.2f dp from the curve of its spring from %.0f to %.0f", name, n, got, start, end)
			}
			past := math.Abs(distance) * primOvershoot(Expressive.DefaultSpatial)
			for f, y := range rel {
				if y < -0.01 || y > 1+past/math.Abs(distance)+0.005 {
					t.Errorf("%s: %s is %.3f of the way to its place in frame %d, its spring goes from 0 to %.3f", name, n, y, f, 1+past/math.Abs(distance))
				}
			}
			if rel[0] > 0.12 {
				t.Errorf("%s: %s is %.3f of the way in the first frame, it starts where it was", name, n, rel[0])
			}
			if got := rel[len(rel)-1]; math.Abs(got-1) > 0.001 {
				t.Errorf("%s: %s ends %.4f of the way to its place", name, n, got)
			}
		}
		if moved == 0 {
			t.Errorf("%s: no row moved", name)
		}
		primRests(t, tester, name)
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: the rows made %d layers, and none may be made", name, got)
		}
	}
}

// Where the theme moves nothing, or the desktop asks for less motion, the rows are in their new places in the first frame, and the window
// asks for nothing; and rows that are given no style of motion jump there, as they do where they move, in the first frame.
func TestTheRowsAreInTheirNewPlacesInTheFirstFrameWhereNothingMoves(t *testing.T) {
	names := []string{"alpha", "bravo", "charlie", "delta"}
	order := []string{"delta", "charlie", "alpha", "bravo"}
	want := newReordering(t, order, true, false, false)
	place := want.tops(t, names...)
	for name, r := range map[string]*reordering{
		"a theme that moves nothing":   newReordering(t, names, true, false, true),
		"a desktop that asks for less": newReordering(t, names, false, true, true),
		"rows with no style of motion": newReordering(t, names, false, false, false),
	} {
		tester := r.tester
		layers := tester.Stats().Layers
		r.set(order)
		tester.Frame()
		for i, y := range r.tops(t, names...) {
			if math.Abs(y-place[i]) > 0.01 {
				t.Errorf("%s: %s is at %.3f in the first frame, its place is %.3f", name, names[i], y, place[i])
			}
		}
		primRests(t, tester, name)
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: %d layers were made", name, got)
		}
	}
	// The control: where things move, the rows are not in their new places in the first frame.
	r := newReordering(t, names, false, false, true)
	r.set(order)
	r.tester.Frame()
	if got := r.tops(t, "delta")[0]; math.Abs(got-place[3]) < 1 {
		t.Errorf("the row is at its new place in its first frame, where it glides")
	}
}

// A group of the list of the kit that is given ReorderRows glides its rows as Reorder does, and one that is not given it does not; both make
// no layer.
func TestAGroupOfRowsGlidesItsRowsOnlyWhereItIsGivenReorderRows(t *testing.T) {
	for _, glide := range []bool{true, false} {
		loadTestIcons(t)
		env := NewEnv(NewTheme(testSeed, false, false, 1))
		env.Reg.CollectText = true
		names := ui.NewSignalFunc([]string{"alpha", "bravo", "charlie", "delta"}, slices.Equal[[]string])
		tester := newTester(t, env, func(k Ctx) {
			cs := k.Colors()
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface)).Children(func() {
				var options []ListOption
				if glide {
					options = append(options, ReorderRows())
				}
				ListGroup(k, func() []ListItemSpec {
					var specs []ListItemSpec
					for _, name := range names.Get() {
						specs = append(specs, ListItemSpec{ID: name, Title: name})
					}
					return specs
				}, options...)
			})
		}, 360, 360, motionOptions(false))
		tester.Frame()
		layers := tester.Stats().Layers
		top := func() float64 {
			box, _ := tester.Find("delta")
			return float64(box.Y)
		}
		before := top()
		names.Set([]string{"delta", "alpha", "bravo", "charlie"})
		tester.Frame()
		first := top()
		var end float64
		primSteps(tester, 60, func() { end = top() })
		if glide {
			if math.Abs(first-before) > 0.2*math.Abs(end-before) || math.Abs(end-before) < 10 {
				t.Errorf("glide: the row is at %.2f in its first frame, from %.2f to %.2f, it should start where it was", first, before, end)
			}
		} else if math.Abs(first-end) > 0.01 {
			t.Errorf("no glide: the row is at %.2f in its first frame and ends at %.2f, it should be there at once", first, end)
		}
		primRests(t, tester, "the group of rows")
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("glide %v: %d layers were made", glide, got)
		}
	}
}
