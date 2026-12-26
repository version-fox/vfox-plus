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

package screens

// The tile at the head of the page of a project is the tile of a row outside its row (pages.TileTail): it leans out of the page and
// breathes while a finger is on it, for the grace of the touch and the tail of a finger, 3 s, which is longer than the desktop's, and
// then the window asks for nothing; where the phone asks for less motion it is still. The mechanics of the tile are held by
// mygo/ui/pages (living_head_test.go there); this holds that the page makes it so.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// headPage is the window of a phone paired with the fake computer of the projects, on the page of the project /home/me/app, whose
// tile at the head shows the letter A. Its springs move unless reduced says that the phone asks for less motion.
func headPage(t *testing.T, reduced bool) *ui.Tester {
	t.Helper()
	root := sdkRoot(t, projectFake(t))
	root.App().SelectTab(app.TabProjects)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1}})
	projectOpen(t, root, tt, "/home/me/app")
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	return tt
}

// headLetters is where the letters of the tile at the head of the page are drawn, as they show.
func headLetters(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	box, ok := tt.Find("A")
	if !ok {
		t.Fatalf("the page shows no tile at its head: %q", tt.Texts())
	}
	return box
}

// The tile at the head of the page of a project is awake while a finger is on it, for the grace of the touch and the tail of a finger,
// 3 s, and not for the tail of a pointer, 2 s: it leans out of the page (it rises and swells) and breathes, and rests leaning, the
// window asking for nothing and making no layer.
func TestTheTileAtTheHeadOfTheProjectPageIsAwakeForTheTailOfAFingerAndNoLonger(t *testing.T) {
	tt := headPage(t, false)
	layers := tt.Stats().Layers
	hold(t, tt, "the page is shown and its entrance is over", layers)
	rest := headLetters(t, tt)
	if err := tt.Hover("A"); err != nil {
		t.Fatal(err)
	}
	const came = 300 * time.Millisecond
	tt.Advance(came)
	if moving := headLetters(t, tt); moving.H < rest.H*(1+pages.TileLeanScale/2) || moving.Center().Y > rest.Center().Y-0.5*kit.LiftRise {
		t.Errorf("the tile at the head did not lean out as the finger came onto it: its letters are %.2f dp high at %.2f, from %.2f at %.2f",
			moving.H, moving.Center().Y, rest.H, rest.Center().Y)
	}
	var asked time.Duration
	for f := 1; f <= int(10*time.Second/(16*time.Millisecond)); f++ {
		tt.Frame()
		if !tt.FrameRequested() && !tt.Animating() {
			asked = came + time.Duration(f)*16*time.Millisecond
			break
		}
	}
	over := kit.AwakeGrace + kit.PhoneTail
	if asked < over-500*time.Millisecond || asked > over+time.Second {
		t.Errorf("the window asked for frames for %v after the finger came onto the tile at the head: the grace and the tail of a finger are %v", asked, over)
	}
	if desktop := kit.AwakeGrace + kit.DesktopTail; asked <= desktop+300*time.Millisecond {
		t.Errorf("the window rested after %v, with the tail of a pointer, %v, and not of a finger", asked, desktop)
	}
	if end := headLetters(t, tt); end.H < rest.H*(1+pages.TileLeanScale-0.01) || end.H > rest.H*(1+pages.TileLeanScale+0.01) {
		t.Errorf("the tile at the head that rests leaning has letters %.2f dp high, from %.2f", end.H, rest.H)
	}
	hold(t, tt, "the tail of the finger is over", layers)
}

// Where the phone asks for less motion the tile at the head of the page of a project is still: the finger on it moves nothing and the
// window asks for nothing.
func TestTheTileAtTheHeadOfTheProjectPageIsStillWhereThePhoneAsksForLessMotion(t *testing.T) {
	tt := headPage(t, true)
	layers := tt.Stats().Layers
	rest := headLetters(t, tt)
	if err := tt.Hover("A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if box := headLetters(t, tt); box != rest {
		t.Errorf("the finger moved the tile at the head where nothing moves: its letters are %+v, from %+v", box, rest)
	}
	hold(t, tt, "the finger is on the tile at the head", layers)
}
