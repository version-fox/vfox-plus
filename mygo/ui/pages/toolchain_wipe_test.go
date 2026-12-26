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

// The fill of a wipe plays for as long as its spring moves and goes with the row that holds the button (docs/en/dev/design-system.md#the-plugins-in-motion).
// The loop that ends it was made by the press, in a handler, where nothing owns it: a row that was gone while the fill crossed the button
// took the spring with it, which then never came to rest, and the loop asked for a frame in every refresh of the window until the window
// closed. The loop is made with the wipe, in the scope of the row, so that it goes with it.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// wipeWindow shows a row with the button that plays its wipe, as the row of an installed version has it, and the signal that has the row
// leave and come back as the list that holds it makes it again.
func wipeWindow(t *testing.T) (tt *ui.Tester, wipe func() *pages.Wipe, show *ui.Signal[bool]) {
	t.Helper()
	show = ui.NewSignal(true)
	var current *pages.Wipe
	tt, _ = window(t, false, func(k kit.Ctx) {
		cs := k.Colors()
		ui.Column().Children(func() {
			ui.Show(show.Get, func() {
				w := pages.NewWipe(k)
				current = w
				w.Over(func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "use", Kind: kit.TonalButton, Label: "Use now", OnClick: func() { w.Play() }}
					})
				}, cs.Primary, cs.OnPrimary, "check")
			})
		})
	})
	tt.Advance(time.Second)
	return tt, func() *pages.Wipe { return current }, show
}

// A wipe that crosses the button of a row that stays ends, and the window asks for no frame after it.
func TestAWipeThatPlaysToItsEndLeavesTheWindowAtRest(t *testing.T) {
	tt, wipe, _ := wipeWindow(t)
	if err := tt.Click("Use now"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(48 * time.Millisecond)
	if !wipe().Holding() {
		t.Fatal("the fill is not playing 48 ms after the button was pressed")
	}
	tt.Advance(3 * time.Second)
	if wipe().Holding() {
		t.Error("the fill still plays 3 s after the button was pressed")
	}
	if tt.FrameRequested() || tt.Animating() {
		t.Errorf("the window asks for frames once the fill has crossed the button (requested %v, animating %v)", tt.FrameRequested(), tt.Animating())
	}
}

// A row that leaves while the fill crosses its button takes the wipe with it: the window asks for no frame a few seconds after, and none in
// the minute after that.
func TestAWipeWhoseRowLeavesWhileItPlaysLeavesNoLoopAskingForFrames(t *testing.T) {
	tt, wipe, show := wipeWindow(t)
	if err := tt.Click("Use now"); err != nil {
		t.Fatal(err)
	}
	// 48 ms is well within the fill, which crosses the button in a few hundred.
	tt.Advance(48 * time.Millisecond)
	if !wipe().Holding() {
		t.Fatal("the fill is not playing 48 ms after the button was pressed, so the row does not leave while it does")
	}
	show.Set(false)
	tt.Advance(3 * time.Second)
	if tt.FrameRequested() || tt.Animating() {
		t.Errorf("the window asks for frames 3 s after the row left in the middle of the fill (requested %v, animating %v)", tt.FrameRequested(), tt.Animating())
	}
	frames := tt.Stats().Frames
	tt.Advance(time.Minute)
	if tt.FrameRequested() || tt.Stats().Frames != frames {
		t.Errorf("the window asks for frames in the minute after (requested %v, %d drawn)", tt.FrameRequested(), tt.Stats().Frames-frames)
	}
}

// The row that comes back after one that left in the middle of the fill has a wipe of its own, which plays and ends as the first did.
func TestAWipeOfTheRowThatComesBackPlaysAndEnds(t *testing.T) {
	tt, wipe, show := wipeWindow(t)
	if err := tt.Click("Use now"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(48 * time.Millisecond)
	show.Set(false)
	tt.Advance(time.Second)
	show.Set(true)
	tt.Advance(time.Second)
	if wipe().Holding() {
		t.Fatal("the wipe of the row that came back plays before it was pressed")
	}
	if err := tt.Click("Use now"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(48 * time.Millisecond)
	if !wipe().Holding() {
		t.Fatal("the fill of the row that came back is not playing 48 ms after its button was pressed")
	}
	tt.Advance(3 * time.Second)
	if wipe().Holding() || tt.FrameRequested() {
		t.Errorf("the fill of the row that came back did not end (playing %v, requested %v)", wipe().Holding(), tt.FrameRequested())
	}
}
