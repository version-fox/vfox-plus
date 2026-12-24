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

// The entrance of the entries of the command palette (palette.go): the entries that are new come in one after another, StaggerStep
// apart, the first StaggerMax of them, rising StaggerRise dp into their places as they fade in; the first entries, those of the
// frame that the palette opens in, wait PaletteResultsAfter for the panel to have grown, and the ones that come as the query changes
// do not; the entries that were there stay where they are. The web interface does the same (mygo/web/src/palette-motion.ts).

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// paletteMoving is a window with a palette open over it, of the entries that the list holds, in the order that it holds them.
type paletteMoving struct {
	*tested
	list *ui.Signal[[]string]
	// ref is the text that the entries are read against: one that takes no part in the entrance.
	ref string
	// background and ink are the colours that the entries are drawn in, which their strength is read against.
	background, ink [3]float64
}

// entryText is the title of the entry with the ID.
func entryText(id string) string { return "entry " + id }

func newPaletteMoving(t *testing.T, reduced bool, ids []string) *paletteMoving {
	t.Helper()
	return newPaletteMotion(t, reduced, reduced, ids)
}

// newPaletteMotion is newPaletteMoving where the theme asks for less motion, or the desktop does, or both: each is a reason for the
// entries to be in their places.
func newPaletteMotion(t *testing.T, theme, desktop bool, ids []string) *paletteMoving {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, theme, 1))
	h := &paletteMoving{ref: "Keys", list: ui.NewSignalFunc(ids, func(a, b []string) bool { return slices.Equal(a, b) })}
	tester := newTester(t, env, func(Ctx) {}, 800, 600, ui.TesterOptions{ReduceMotion: desktop, Preferences: ui.Preferences{ReduceMotion: desktop, TextScale: 1}})
	h.tested = &tested{t: t, env: env, tester: tester}
	h.background = primRoleRGB(env, func(cs *Scheme) Color { return cs.SurfaceContainerHigh })
	h.ink = primRoleRGB(env, func(cs *Scheme) Color { return cs.OnSurface })
	env.ShowPalette(PaletteSpec{
		Title: func() string { return "Commands" }, Hint: func() string { return "Type a command" }, Keys: func() string { return "Keys" },
		Rows: func(string) []PaletteRow {
			var rows []PaletteRow
			for _, id := range h.list.Get() {
				rows = append(rows, PaletteRow{ID: id, Title: entryText(id), Run: func() {}})
			}
			return rows
		},
		Empty: func(string) string { return "Nothing" },
	})
	return h
}

// ids are the IDs "r0" to "r(n-1)".
func paletteIDs(from, to int) []string {
	var ids []string
	for i := from; i < to; i++ {
		ids = append(ids, "r"+strconv.Itoa(i))
	}
	return ids
}

// below is how far the entry is drawn below the text that it is read against, in dp, and whether the window shows it: the palette
// moves as a whole as it comes (it grows out of what opened it), and what the entry does of its own is what it does against what
// stays.
func (h *paletteMoving) below(id string) (float32, bool) {
	ref, ok := primTop(h.tester, h.ref)
	if !ok {
		return 0, false
	}
	y, ok := primTop(h.tester, entryText(id))
	return y - ref, ok
}

// strength is how strongly the entry is drawn, from 0 to 1.
func (h *paletteMoving) strength(id string) float64 {
	return primInk(h.tester, entryText(id), h.background, h.ink)
}

// unknown is what shown says while the palette is too faint to tell what an entry does against one that does not: it fades in with
// its backdrop, and the strongest pixel of a text that is drawn at a twentieth of its strength is not a measure of anything.
const unknown = -1

// shown is how strongly the entry is drawn as a share of how strongly it is drawn at rest (full, from a window that moves nothing),
// as a share of the same of the entry that steady names, which takes no part: the palette comes in as a whole too, fading in with
// its backdrop, and what the entry does of its own is what it does against an entry that does not.
func (h *paletteMoving) shown(id string, full map[string]float64, steady string) float64 {
	reference := h.strength(steady) / full[steady]
	if reference < 0.3 {
		return unknown
	}
	return h.strength(id) / full[id] / reference
}

// fulls are how strongly the entries are drawn once the palette has come in.
func (h *paletteMoving) fulls(ids []string) map[string]float64 {
	out := map[string]float64{}
	for _, id := range ids {
		out[id] = h.strength(id)
	}
	return out
}

// readBelow reads where each of the entries is, and fails the test for one that the window does not show.
func (h *paletteMoving) readBelow(ids []string) []float32 {
	h.t.Helper()
	out := make([]float32, len(ids))
	for i, id := range ids {
		y, ok := h.below(id)
		if !ok {
			h.t.Fatalf("the window does not show %q; it shows %q", entryText(id), h.tester.Texts())
		}
		out[i] = y
	}
	return out
}

// open draws frames until the palette is on show, and returns how many it took.
func (h *paletteMoving) open() {
	h.t.Helper()
	for range 10 {
		h.tester.Frame()
		if _, ok := h.below(h.list.Peek()[0]); ok {
			return
		}
	}
	h.t.Fatalf("the palette did not open: %q", h.tester.Texts())
}

// The entries of a palette that opens come in one after another, the first StaggerMax of them, PaletteResultsAfter after the panel
// sets off and then StaggerStep apart, each from StaggerRise dp below its place and transparent, and the ones after the eighth are
// where they end; the window then asks for no frame.
func TestTheEntriesOfAPaletteThatOpensComeInOneAfterAnother(t *testing.T) {
	ids := paletteIDs(0, 10)
	want := newPaletteMoving(t, true, ids)
	want.open()
	want.tester.Advance(time.Second)
	place := want.readBelow(ids)
	full := want.fulls(ids)
	// The ninth entry takes no part: what the others do is read against it.
	steady := ids[StaggerMax]

	h := newPaletteMoving(t, false, ids)
	h.open()
	const frames = 90
	path := make([][]float32, len(ids))
	ink := make([][]float64, len(ids))
	h.tester.Frame()
	start := h.readBelow(ids)
	for i := range StaggerMax {
		if !primNear(start[i]-place[i], StaggerRise, 0.5) {
			t.Errorf("entry %d starts %.2f dp below its place, want %d dp", i, start[i]-place[i], StaggerRise)
		}
	}
	for i := StaggerMax; i < len(ids); i++ {
		if !primNear(start[i], place[i], 0.5) {
			t.Errorf("entry %d takes no part and starts %.2f dp from its place", i, start[i]-place[i])
		}
	}
	checked := false
	primSteps(h.tester, frames, func() {
		for i, y := range h.readBelow(ids) {
			path[i] = append(path[i], y)
			ink[i] = append(ink[i], h.shown(ids[i], full, steady))
		}
		// In the first frame that the palette is strong enough to read, none that takes part has begun: they wait for the panel.
		if last := len(path[0]) - 1; !checked && ink[StaggerMax][last] != unknown {
			checked = true
			for i := range StaggerMax {
				// A third of its strength is more than the floor of a read of a faint picture, which the highlighted entry has most of.
				if ink[i][last] > 0.3 {
					t.Errorf("entry %d is drawn %.2f of its strength in frame %d, where the entries wait %v for the panel and are transparent until they come in", i, ink[i][last], last, PaletteResultsAfter)
				}
			}
			if ink[StaggerMax+1][last] < 0.8 {
				t.Errorf("entry %d, which takes no part, is drawn %.2f of its strength in frame %d", StaggerMax+1, ink[StaggerMax+1][last], last)
			}
		}
	})
	if !checked {
		t.Fatalf("the palette was never strong enough to read in %d frames", frames)
	}
	set := make([]int, StaggerMax)
	for i := range StaggerMax {
		set[i] = -1
		for f, y := range path[i] {
			if set[i] < 0 && start[i]-y > 1 {
				set[i] = f
			}
			if f > 0 && ink[i][f] != unknown && ink[i][f-1] != unknown && ink[i][f] < ink[i][f-1]-0.08 && ink[i][f-1] < 0.9 {
				t.Errorf("entry %d, frame %d: it faded back out, from %.2f to %.2f", i, f, ink[i][f-1], ink[i][f])
			}
		}
		if set[i] < 0 {
			t.Fatalf("entry %d did not move in %d frames: %.1f", i, frames, path[i])
		}
		if got := path[i][len(path[i])-1]; !primNear(got, place[i], 0.5) {
			t.Errorf("entry %d ends %.2f dp from its place", i, got-place[i])
		}
		if got := ink[i][len(ink[i])-1]; got < 0.9 || got > 1.1 {
			t.Errorf("entry %d ends %.2f of its strength", i, got)
		}
	}
	// None sets off before the panel has had PaletteResultsAfter to grow, and each sets off StaggerStep after the one before it.
	if first := time.Duration(set[0]) * primFrame; first < PaletteResultsAfter-2*primFrame {
		t.Errorf("the first entry sets off %v after the palette showed, where the panel gets %v to grow first", first, PaletteResultsAfter)
	}
	for i := 1; i < StaggerMax; i++ {
		gap := time.Duration(set[i]-set[0]) * primFrame
		if diff := gap - time.Duration(i)*StaggerStep; diff < -primFrame || diff > primFrame {
			t.Errorf("entry %d sets off %v after the first, want %v within a frame", i, gap, time.Duration(i)*StaggerStep)
		}
	}
	for i := StaggerMax; i < len(ids); i++ {
		for f, y := range path[i] {
			if !primNear(y, place[i], 0.5) || (ink[i][f] != unknown && ink[i][f] < 0.85) {
				t.Errorf("entry %d takes no part, and is %.2f dp from its place and %.2f of its strength in frame %d", i, y-place[i], ink[i][f], f)
			}
		}
	}
	h.tester.Advance(time.Second)
	if h.tester.Animating() || h.tester.FrameRequested() {
		t.Errorf("the window still asks for frames after the entries came in")
	}
}

// The entries that come as the results change come in on their own, without the wait that the panel needs, in the order that they
// come in among themselves and not among all of the entries; the ones that were there stay where the layout puts them, and none moves
// of its own.
func TestTheEntriesThatComeAsTheResultsChangeComeInAndTheOthersStay(t *testing.T) {
	// "a" and "b" come above "c" and "d", which are there.
	h := newPaletteMoving(t, false, []string{"c", "d"})
	h.ref = entryText("c")
	h.open()
	h.tester.Advance(time.Second)
	h.list.Set([]string{"a", "b", "c", "d"})
	want := newPaletteMoving(t, true, []string{"a", "b", "c", "d"})
	want.ref = entryText("c")
	want.open()
	want.tester.Advance(time.Second)
	place := want.readBelow([]string{"a", "b", "c", "d"})

	full := want.fulls([]string{"a", "b", "c", "d"})
	// d is the one that was there and is not highlighted, as it is in the window that is read against; the highlight stays on c.
	var path = map[string][]float32{}
	var ink = map[string][]float64{}
	primSteps(h.tester, 60, func() {
		for i, id := range []string{"a", "b", "c", "d"} {
			y, ok := h.below(id)
			if !ok {
				t.Fatalf("the window does not show %q", entryText(id))
			}
			path[id] = append(path[id], y-place[i])
			ink[id] = append(ink[id], h.shown(id, full, "d"))
		}
	})
	// c and d are the ones that were there: where the layout puts them in each frame, as strong as they were.
	for _, id := range []string{"c", "d"} {
		for f, off := range path[id] {
			if !primNear(off, 0, 0.5) || (id == "d" && (ink[id][f] < 0.9 || ink[id][f] > 1.1)) {
				t.Errorf("entry %s, which was there, is %.2f dp from its place and %.2f of its strength in frame %d: it stays", id, off, ink[id][f], f)
			}
		}
	}
	// a and b are new: each starts StaggerRise dp below its place, a with no wait, b a step after it.
	first := map[string]int{}
	for _, id := range []string{"a", "b"} {
		first[id] = -1
		if got := path[id][0]; got < StaggerRise*0.5 {
			t.Errorf("entry %s is %.2f dp from its place in the first frame: it comes in from %d dp below", id, got, StaggerRise)
		}
		for f, off := range path[id] {
			if first[id] < 0 && StaggerRise-off > 1 && f > 0 {
				first[id] = f
			}
		}
		if last := path[id][len(path[id])-1]; !primNear(last, 0, 0.5) {
			t.Errorf("entry %s ends %.2f dp from its place", id, last)
		}
	}
	if started := time.Duration(first["a"]) * primFrame; first["a"] < 0 || started > PaletteResultsAfter-primFrame {
		t.Errorf("the first new entry sets off %v after the results changed: it does not wait for a panel that has grown already (%v)", started, PaletteResultsAfter)
	}
	if gap := time.Duration(first["b"]-first["a"]) * primFrame; gap < StaggerStep-primFrame || gap > StaggerStep+primFrame {
		t.Errorf("the second new entry sets off %v after the first, want %v within a frame", gap, StaggerStep)
	}
}

// Of the entries that come as the results change, the first StaggerMax come in, counted among the new ones and not among all.
func TestTheEntriesThatComeAfterTheEighthNewOneAreInPlace(t *testing.T) {
	h := newPaletteMoving(t, false, paletteIDs(0, 3))
	h.ref = entryText("r0")
	h.open()
	h.tester.Advance(time.Second)
	all := paletteIDs(0, 14)
	h.list.Set(all)
	want := newPaletteMoving(t, true, all)
	want.ref = entryText("r0")
	want.open()
	want.tester.Advance(time.Second)
	place := want.readBelow(all)
	h.tester.Frame()
	for _, i := range []int{3, 4, 10, 11} {
		y, ok := h.below(all[i])
		if !ok {
			continue
		}
		off := y - place[i]
		switch {
		case i < 3+StaggerMax && off < StaggerRise*0.5:
			t.Errorf("new entry %d is %.2f dp from its place in the first frame: it comes in", i-3, off)
		case i >= 3+StaggerMax && !primNear(off, 0, 0.5):
			t.Errorf("new entry %d, after the eighth, is %.2f dp from its place in the first frame: it takes no part", i-3, off)
		}
	}
}

// Where the desktop asks for less motion the entries are in their places and drawn fully as the palette shows them, and as they
// change.
func TestTheEntriesOfAPaletteAreInPlaceAtOnceWhereNothingMoves(t *testing.T) {
	ids := paletteIDs(0, 10)
	all := append(paletteIDs(20, 22), ids...)
	want := newPaletteMoving(t, true, all)
	want.ref = entryText("r0")
	want.open()
	want.tester.Advance(time.Second)
	place := want.readBelow([]string{"r20", "r21"})
	for name, c := range map[string]struct{ theme, desktop bool }{
		"the theme and the desktop ask": {true, true}, "the theme asks": {true, false}, "the desktop asks": {false, true},
	} {
		t.Run(name, func(t *testing.T) {
			h := newPaletteMotion(t, c.theme, c.desktop, ids)
			h.ref = entryText("r0")
			h.open()
			h.tester.Frame()
			first := h.readBelow(ids)
			h.tester.Advance(time.Second)
			for i, y := range h.readBelow(ids) {
				if !primNear(y, first[i], 0.01) {
					t.Errorf("entry %d moved %.2f dp where nothing moves", i, y-first[i])
				}
				if got := h.strength(ids[i]); got < 0.2 {
					t.Errorf("entry %d is %.2f strong where nothing moves", i, got)
				}
			}
			// In the frame that shows them, the entries that come are where they stay.
			h.list.Set(all)
			h.tester.Frame()
			for i, y := range h.readBelow([]string{"r20", "r21"}) {
				if !primNear(y, place[i], 0.01) {
					t.Errorf("the new entry %d is %.2f dp from its place in the frame that shows it where nothing moves", i, y-place[i])
				}
			}
			h.tester.Advance(time.Second)
			if h.tester.Animating() || h.tester.FrameRequested() {
				t.Error("the window asks for frames where nothing moves")
			}
		})
	}
}
