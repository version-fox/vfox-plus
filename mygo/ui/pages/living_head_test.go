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

package pages_test

// The tile at the head of the page of a project is the tile of a row outside its row (living.go: Tile and TileTail): it breathes as the
// page is shown, and while the pointer or a finger is on it, for the tail of the touch, and then rests, the window asking for nothing.
// With less motion it is still, and a window that is hidden stops it at once. The desktop makes it with Tile, whose tail is that of a
// pointer, 2 s, the phone app with TileTail and the tail of a finger, 3 s. The tests step the clock 16 ms at a time, as a display of
// 60 Hz does, and read the tile from where its letters are drawn, which is all that a person sees of it.

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// headWay is how an application makes the tile at the head of its page.
type headWay struct {
	name string
	// tail is how long the tile keeps moving after the last touch.
	tail time.Duration
	tile func(k kit.Ctx, spec pages.TileSpec) ui.Element
}

// headWays are the two ways: the desktop's, whose pointer is a point that covers nothing, and the phone's, whose finger covers what it
// touches, so that the motion is kept for longer.
var headWays = []headWay{
	{"desktop", kit.DesktopTail, pages.Tile},
	{"phone", kit.PhoneTail, func(k kit.Ctx, spec pages.TileSpec) ui.Element { return pages.TileTail(k, spec, kit.PhoneTail) }},
}

// settled is how long a window needs, after it was made, for the entrance of the tile and the tail of a touch to be over.
func (w headWay) settled() time.Duration { return kit.AvatarEntrance + w.tail + time.Second }

// headName is the name of the project of the page, whose tile shows its letters (core.ProjectMonogram).
const headName = "my-app"

// headAway is the button that the pointer goes to, away from the tile.
const headAway = "Somewhere else"

// head is a window with the head of the page of a project: its tile, which is in no row of a list, beside its name, and a button.
type head struct {
	tt *ui.Tester
}

// newHead makes the window, whose desktop asks for less motion where reduced says so.
func newHead(t *testing.T, reduced bool, way headWay) *head {
	t.Helper()
	loadIcons(t)
	h := &head{}
	env := kit.NewEnv(kit.NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	h.tt = ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			cs := k.Colors()
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface), s.Padding(16), s.Gap(16)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(16)).Children(func() {
					way.tile(k, pages.TileSpec{Name: headName, Size: 56})
					kit.Label(k, headName, kit.Emph(kit.HeadlineMedium), cs.OnSurface)
				})
				kit.Button(k, kit.ButtonSpec{ID: "away", Kind: kit.TonalButton, Label: headAway, OnClick: func() {}})
			})
		})
	}, 412, 300, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1}})
	t.Cleanup(func() {
		checkReactive(t, h.tt)
		h.tt.Close()
	})
	return h
}

// step moves the clock on by n frames of a display of 60 Hz.
func (h *head) step(n int) {
	for range n {
		h.tt.Frame()
	}
}

// letters is where the letters of the tile are drawn, which the pose of the tile moves and scales.
func (h *head) letters(t *testing.T) ui.Rect {
	t.Helper()
	box, ok := h.tt.Find(core.ProjectMonogram(headName))
	if !ok {
		t.Fatalf("the window shows no tile of %q: %q", headName, h.tt.Texts())
	}
	return box
}

// still is where the letters are drawn where the tile does not move: the shape that it was drawn with.
func (w headWay) still(t *testing.T) ui.Rect {
	t.Helper()
	h := newHead(t, true, w)
	h.tt.Frame()
	return h.letters(t)
}

// rests holds the window at rest: it asks for no frame, draws none in two seconds, and made no layer since the layers were counted.
func (h *head) rests(t *testing.T, what string, layers int) {
	t.Helper()
	if h.tt.Animating() || h.tt.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, h.tt.Animating(), h.tt.FrameRequested())
	}
	frames := h.tt.Stats().Frames
	h.tt.Advance(time.Second)
	h.tt.Advance(time.Second)
	if got := h.tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := h.tt.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made, and none may be: the desktop draws no transition", what, got)
	}
}

// sameShape says that the letters are drawn as they are where the tile does not move.
func sameShape(box, rest ui.Rect) bool {
	return near(box.W, rest.W, 0.001) && near(box.H, rest.H, 0.001) && near(box.X, rest.X, 0.001) && near(box.Y, rest.Y, 0.001)
}

// The tile at the head of a page breathes as the page is shown, for the entrance, and is the shape that it was drawn with once the
// entrance is over: no tail follows an entrance, so that it rests, its loop of frames stopped and the window asking for nothing,
// with no pointer having come near it.
func TestTheTileAtTheHeadOfAPageBreathesAsThePageIsShownAndRestsAfterItsEntrance(t *testing.T) {
	for _, way := range headWays {
		t.Run(way.name, func(t *testing.T) {
			rest := way.still(t)
			h := newHead(t, false, way)
			layers := h.tt.Stats().Layers
			breathed := 0
			for range int((kit.AvatarEntrance + 300*time.Millisecond) / livingFrame) {
				h.step(1)
				if !sameShape(h.letters(t), rest) {
					breathed++
				}
			}
			if breathed < 5 {
				t.Errorf("the tile breathed in %d frames of the entrance: it is awake as the page is shown", breathed)
			}
			h.tt.Advance(way.settled())
			if box := h.letters(t); !sameShape(box, rest) {
				t.Errorf("the letters of the tile are %+v once the entrance is over, and %+v where the tile does not move", box, rest)
			}
			h.rests(t, "the entrance is over", layers)
		})
	}
}

// The pointer wakes the tile at the head of a page as it comes onto it: the tile leans out of the page (it rises and swells, and its
// shadow grows) and breathes, for the grace of the touch and the tail, 2 s of a pointer and 3 s of a finger, and not longer; it rests
// leaning, with the pointer still on it, the window asking for nothing; and it settles back as the pointer leaves.
func TestTheTileAtTheHeadOfAPageLeansAndBreathesWhileThePointerIsOnItForTheTailAndNoLonger(t *testing.T) {
	for _, way := range headWays {
		t.Run(way.name, func(t *testing.T) {
			rest := way.still(t)
			h := newHead(t, false, way)
			h.tt.Advance(way.settled())
			layers := h.tt.Stats().Layers
			if box := h.letters(t); !sameShape(box, rest) {
				t.Fatalf("the tile is not the shape that it was drawn with at rest: its letters are %+v, from %+v", box, rest)
			}
			h.tt.MoveTo(rest.Center())
			const came = 300 * time.Millisecond
			h.tt.Advance(came)
			if moving := h.letters(t); moving.H < rest.H*(1+pages.TileLeanScale/2) || moving.Center().Y > rest.Center().Y-0.5*kit.LiftRise {
				t.Errorf("the tile did not lean out as the pointer came onto it: its letters are %.2f dp high at %.2f, from %.2f at %.2f",
					moving.H, moving.Center().Y, rest.H, rest.Center().Y)
			}
			var asked time.Duration
			for f := 1; f <= int(10*time.Second/livingFrame); f++ {
				h.tt.Frame()
				if !h.tt.FrameRequested() && !h.tt.Animating() {
					asked = came + time.Duration(f)*livingFrame
					break
				}
			}
			over := kit.AwakeGrace + way.tail
			if asked < over-500*time.Millisecond || asked > over+time.Second {
				t.Errorf("the window asked for frames for %v after the pointer came onto the tile: the grace and the tail are %v", asked, over)
			}
			if desktop := kit.AwakeGrace + kit.DesktopTail; way.tail > kit.DesktopTail && asked <= desktop+300*time.Millisecond {
				t.Errorf("the window rested after %v, with the tail of a pointer, %v, and not of a finger", asked, desktop)
			}
			// It rests leaning: as high as it swells with the shape that it has, and no more than the breath adds to it.
			if end := h.letters(t); end.H < rest.H*(1+pages.TileLeanScale-0.01) || end.H > rest.H*(1+pages.TileLeanScale+0.01) ||
				end.Center().Y > rest.Center().Y-0.9*kit.LiftRise {
				t.Errorf("the tile that rests leaning has letters %.2f dp high at %.2f, from %.2f at %.2f", end.H, end.Center().Y, rest.H, rest.Center().Y)
			}
			h.rests(t, "the tail is over", layers)
			if err := h.tt.Hover(headAway); err != nil {
				t.Fatal(err)
			}
			h.tt.Advance(way.settled())
			if back := h.letters(t); !near(back.H, rest.H, 0.05) || !near(back.Center().Y, rest.Center().Y, 0.05) {
				t.Errorf("the tile did not settle back as the pointer left: its letters are %+v, from %+v", back, rest)
			}
			h.rests(t, "the pointer left", layers)
		})
	}
}

// Where the desktop or the phone asks for less motion the tile at the head of a page is still: it has no clock, its letters are where
// they are drawn from the first frame, the pointer on it moves nothing, and the window asks for nothing.
func TestTheTileAtTheHeadOfAPageIsStillWhereTheDesktopAsksForLessMotion(t *testing.T) {
	for _, way := range headWays {
		t.Run(way.name, func(t *testing.T) {
			h := newHead(t, true, way)
			layers := h.tt.Stats().Layers
			rest := h.letters(t)
			for f := range int((kit.AvatarEntrance + 300*time.Millisecond) / livingFrame) {
				h.step(1)
				if box := h.letters(t); !sameShape(box, rest) {
					t.Fatalf("frame %d: the letters of the tile are %+v, from %+v: nothing moves", f, box, rest)
				}
			}
			h.rests(t, "nothing moves", layers)
			h.tt.MoveTo(rest.Center())
			h.tt.Advance(time.Second)
			if box := h.letters(t); !sameShape(box, rest) {
				t.Errorf("the pointer moved the tile where nothing moves: its letters are %+v, from %+v", box, rest)
			}
			h.rests(t, "the pointer is on the tile", layers)
		})
	}
}

// A window that is hidden or that the system does not draw as active stops the tile at once, and asks for no frame once the springs
// of the tile have settled; the clock of the tile stays where it was, and goes on from there when the window is back.
func TestTheTileAtTheHeadOfAPageStopsAtOnceWhereTheWindowIsHiddenOrNotActiveAndGoesOnWhenItIsBack(t *testing.T) {
	for _, way := range headWays {
		for name, away := range map[string]struct{ leave, back func(*ui.Tester) }{
			"not active": {func(tt *ui.Tester) { tt.SetWindowActive(false) }, func(tt *ui.Tester) { tt.SetWindowActive(true) }},
			"hidden":     {func(tt *ui.Tester) { tt.SetWindowHidden(true) }, func(tt *ui.Tester) { tt.SetWindowHidden(false) }},
		} {
			t.Run(way.name+"/"+name, func(t *testing.T) {
				h := newHead(t, false, way)
				h.tt.Advance(way.settled())
				h.tt.MoveTo(h.letters(t).Center())
				h.step(10)
				away.leave(h.tt)
				h.step(2)
				// What was settling settles, in a second and a half; nothing is drawn after. The wait is in the steps of a display: a
				// hidden window that waits in one step is drawn once or twice as it ends.
				wait := int(3 * time.Second / livingFrame)
				for range wait {
					h.tt.Advance(livingFrame)
				}
				stopped := h.letters(t)
				frames := h.tt.Stats().Frames
				for range wait {
					h.tt.Advance(livingFrame)
				}
				if got := h.tt.Stats().Frames - frames; got != 0 || h.tt.FrameRequested() || h.tt.Animating() {
					t.Errorf("%d frames were drawn in the three seconds that the window was away (frame requested %v, animating %v)", got, h.tt.FrameRequested(), h.tt.Animating())
				}
				if box := h.letters(t); !sameShape(box, stopped) {
					t.Errorf("the tile went on while the window was away: its letters are %+v, from %+v", box, stopped)
				}
				away.back(h.tt)
				moved := false
				for range 20 {
					h.step(1)
					moved = moved || !sameShape(h.letters(t), stopped)
				}
				if !moved {
					t.Errorf("the tile did not go on once the window was back: its letters are still %+v", stopped)
				}
				h.tt.Advance(way.settled())
				h.rests(t, "the window is back and the tail is over", h.tt.Stats().Layers)
			})
		}
	}
}
