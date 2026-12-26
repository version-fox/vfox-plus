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
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// staggering is a window with a column of ten items, "item 0" to "item 9", each of which comes in on its turn (Stagger).
type staggering struct {
	tester     *ui.Tester
	background [3]float64
	ink        [3]float64
}

// newStaggering makes the window, in a theme that moves what it moves or, where reduced says so, that moves nothing; and where
// quiet is set the window is the one whose desktop asks for less motion, in a theme that moves.
func newStaggering(t *testing.T, reduced, quiet bool) *staggering {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	g := &staggering{}
	g.tester = newTester(t, env, func(k Ctx) {
		cs := k.Colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface)).Children(func() {
			for i := range 10 {
				row := ui.Row().Style(s.Padding(8))
				row.Children(func() { Label(k, "item "+strconv.Itoa(i), Type(BodyLarge), cs.OnSurface) })
				Stagger(k, row, i)
			}
		})
	}, 400, 600, motionOptions(quiet))
	g.background, g.ink = primRoleRGB(env, func(cs *Scheme) Color { return cs.Surface }), primRoleRGB(env, func(cs *Scheme) Color { return cs.OnSurface })
	return g
}

// primRoleRGB is the colour of a role of the scheme in the theme of the window, as the three numbers that the pictures are read in.
func primRoleRGB(env *Env, role func(*Scheme) Color) [3]float64 {
	c := Ctx{Env: env}.Now(role(Ctx{Env: env}.Colors()))
	return [3]float64{float64(c.R), float64(c.G), float64(c.B)}
}

// staggerItem is the text of the item with the index.
func staggerItem(i int) string { return "item " + strconv.Itoa(i) }

// tops are where the ten items are drawn.
func (g *staggering) tops(t *testing.T) []float32 {
	t.Helper()
	tops := make([]float32, 10)
	for i := range tops {
		y, ok := primTop(g.tester, staggerItem(i))
		if !ok {
			t.Fatalf("the window does not show %q", staggerItem(i))
		}
		tops[i] = y
	}
	return tops
}

// inks are how strongly the ten items are drawn.
func (g *staggering) inks() []float64 {
	inks := make([]float64, 10)
	for i := range inks {
		inks[i] = primInk(g.tester, staggerItem(i), g.background, g.ink)
	}
	return inks
}

// primOvershoot is how far past its target a spring goes, as a share of the way: the largest of its positions less one.
func primOvershoot(sp Spring) float64 {
	farthest := 0.0
	for t := 0.0; t < 3; t += 0.001 {
		farthest = max(farthest, sp.Position(t)-1)
	}
	return farthest
}

// The first StaggerMax items come in, one StaggerStep after another; the others are where they end from the start.
func TestStaggerSaysWhichItemsTakePartAndWhenTheyStart(t *testing.T) {
	for i := range StaggerMax {
		delay, takes := StaggerDelay(i)
		if !takes || delay != time.Duration(i)*30*time.Millisecond {
			t.Errorf("item %d: %v, %v; want %v, true", i, delay, takes, time.Duration(i)*30*time.Millisecond)
		}
	}
	for _, i := range []int{StaggerMax, StaggerMax + 1, 100, -1} {
		if delay, takes := StaggerDelay(i); takes || delay != 0 {
			t.Errorf("item %d takes part (%v, %v), and only the first %d do", i, delay, takes, StaggerMax)
		}
	}
	if StaggerMax != 8 || StaggerStep != 30*time.Millisecond || StaggerRise != 12 {
		t.Errorf("the entrance is %d items, %v apart, from %d dp: the design system says 8, 30 ms and 12 dp", StaggerMax, StaggerStep, StaggerRise)
	}
}

// The items settle in order, each from StaggerRise dp below its place and transparent, moving up and no further past its place than
// its spring goes; they set off StaggerStep after one another; the items after the eighth are in their places from the first
// frame; and once the last has settled the window asks for no frame and makes no layer. The only layers are the first paint of each
// item that fades (a faded element paints once into one to see whether what it holds overlaps, and flat after that when it does
// not: ui/group.go), and none is larger than the item.
func TestTheItemsOfAGroupSettleInOneAfterAnotherOnTheirSprings(t *testing.T) {
	want := newStaggering(t, true, false)
	want.tester.Frame()
	place := want.tops(t)

	g := newStaggering(t, false, false)
	tester := g.tester
	layers := tester.Stats().Layers
	// The first frame of the window is the one that shows the items where they start.
	start, startInk := g.tops(t), g.inks()
	for i := range start {
		if i < StaggerMax {
			if !primNear(start[i], place[i]+StaggerRise, 0.01) || startInk[i] > 0.02 {
				t.Errorf("item %d starts %.2f dp below its place at %.2f strong, want %d dp and none", i, start[i]-place[i], startInk[i], StaggerRise)
			}
		} else if !primNear(start[i], place[i], 0.01) || startInk[i] < 0.95 {
			t.Errorf("item %d takes no part and starts %.2f dp from its place at %.2f strong", i, start[i]-place[i], startInk[i])
		}
	}

	const frames = 90
	path, ink := make([][]float32, 10), make([][]float64, 10)
	primSteps(tester, frames, func() {
		for i, y := range g.tops(t) {
			path[i] = append(path[i], y)
		}
		for i, v := range g.inks() {
			ink[i] = append(ink[i], v)
		}
	})

	past := StaggerRise*float32(primOvershoot(Expressive.DefaultSpatial)) + 0.05
	set, rest := make([]int, StaggerMax), make([]int, StaggerMax)
	for i := range StaggerMax {
		set[i] = -1
		for f, y := range path[i] {
			if set[i] < 0 && start[i]-y > 0.25 {
				set[i] = f
			}
			if y < place[i]-past {
				t.Errorf("item %d, frame %d: %.2f dp past its place, where its spring goes %.2f at the most", i, f, place[i]-y, past)
			}
			// It goes one way, up, until it has come to its place, and then back no further than its overshoot.
			if f > 0 && y > path[i][f-1]+0.01 && path[i][f-1] > place[i]+0.01 {
				t.Errorf("item %d, frame %d: it went back down, from %.2f to %.2f, before it came to its place", i, f, path[i][f-1], y)
			}
			if f > 0 && ink[i][f] < ink[i][f-1]-0.03 {
				t.Errorf("item %d, frame %d: it faded back out, from %.2f to %.2f", i, f, ink[i][f-1], ink[i][f])
			}
			if ink[i][f] > 1.03 {
				t.Errorf("item %d, frame %d: it is drawn %.2f strong, and an effects spring does not overshoot", i, f, ink[i][f])
			}
		}
		rest[i] = primFirstAfter(path[i], place[i], 0.01)
		if set[i] < 0 || rest[i] < 0 {
			t.Fatalf("item %d did not move (%d) or did not come to rest (%d) in %d frames: %.2f", i, set[i], rest[i], frames, path[i])
		}
		if got := ink[i][len(ink[i])-1]; got < 0.95 {
			t.Errorf("item %d ends %.2f strong", i, got)
		}
	}
	// They set off a step after one another (within a frame), and come to rest in the same order, the whole of it within the 1.4 s
	// that a page that was just shown is awake for.
	for i := 1; i < StaggerMax; i++ {
		gap := time.Duration(set[i]-set[0]) * primFrame
		if diff := gap - time.Duration(i)*StaggerStep; diff < -primFrame || diff > primFrame {
			t.Errorf("item %d sets off %v after the first, want %v within a frame", i, gap, time.Duration(i)*StaggerStep)
		}
		if rest[i] <= rest[i-1] {
			t.Errorf("item %d came to rest in frame %d, not after item %d in frame %d", i, rest[i], i-1, rest[i-1])
		}
	}
	if end := time.Duration(rest[StaggerMax-1]) * primFrame; end > 1400*time.Millisecond {
		t.Errorf("the last item comes to rest after %v, and a page is awake for its entrance for 1.4 s", end)
	}
	// A rise rests within RisePrecision of its place, which no eye tells from the place: 339 ms after it sets off, where the toolkit's own
	// precision, a thousandth of a dp, takes 633 ms and draws frames that move the item by less than a tenth of a pixel. The last item
	// sets off 210 ms after the first.
	if end, most := time.Duration(rest[StaggerMax-1])*primFrame, 210*time.Millisecond+360*time.Millisecond; end > most {
		t.Errorf("the last item comes to rest after %v, and a rise rests within %v dp of its place by %v", end, RisePrecision, most)
	}
	for i := StaggerMax; i < 10; i++ {
		for f, y := range path[i] {
			if !primNear(y, place[i], 0.01) || ink[i][f] < 0.95 {
				t.Errorf("item %d takes no part, and is %.2f dp from its place and %.2f strong in frame %d", i, y-place[i], ink[i][f], f)
			}
		}
	}
	if made := tester.Stats().Layers - layers; made > StaggerMax {
		t.Errorf("%d layers were made for %d items that fade: one each at the most, in the frame that shows it", made, StaggerMax)
	}
	primRests(t, tester, "the items have come to rest")
}

// Where the theme moves nothing, or the desktop asks for less motion, the items are in their places, drawn whole, in the first frame,
// make no layer at all, and the window asks for nothing.
func TestTheItemsOfAGroupAreInPlaceInTheFirstFrameWhereNothingMoves(t *testing.T) {
	want := newStaggering(t, true, false)
	want.tester.Frame()
	place := want.tops(t)
	for name, g := range map[string]*staggering{
		"a theme that moves nothing":   newStaggering(t, true, false),
		"a desktop that asks for less": newStaggering(t, false, true),
	} {
		tester := g.tester
		layers := tester.Stats().Layers
		tops, inks := g.tops(t), g.inks()
		for i := range tops {
			if !primNear(tops[i], place[i], 0.01) || inks[i] < 0.95 {
				t.Errorf("%s: item %d is %.2f dp from its place and %.2f strong in the first frame", name, i, tops[i]-place[i], inks[i])
			}
		}
		// The window asked for a frame after the first, as every window does, to lay out what it measured; the one after that is
		// all that it needs.
		tester.Frame()
		if made := tester.Stats().Layers - layers; made != 0 {
			t.Errorf("%s: %d layers were made by items that do not move", name, made)
		}
		primRests(t, tester, name)
	}
	// The control: a theme and a desktop that move set the first item below its place in its first frame.
	g := newStaggering(t, false, false)
	if top, _ := primTop(g.tester, staggerItem(0)); primNear(top, place[0], 0.5) {
		t.Errorf("the first item is in its place in its first frame, where it comes in")
	}
}
