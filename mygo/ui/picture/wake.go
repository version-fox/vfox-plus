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

package picture

// A picture is awake on touch (docs/en/dev/design-system.md#awake-on-touch): its drawing steps the clock of kit.Awake, moves
// what moves by itself with the energy and the phase that the clock gives, and asks for frames only while the clock is awake.
// What touches the picture touches the clock, which this file wires: the pointer over it, a press, the keyboard on it, the
// wheel and the fingers over it, and a window that is hidden or in the background, which pauses it.

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// touch is what touches a picture: its clock, the element that it is drawn on and the time of the window.
type touch struct {
	el   ui.Element
	wake *kit.Awake
	now  func() time.Time
	// over and pressed say that the pointer is over the picture and that something presses it.
	over, pressed bool
}

// poke touches the picture for a moment, and paints it again where it rested, which draws the first of the frames that follow.
func (t *touch) poke(kind kit.Touch) {
	now := t.now()
	rested := !t.wake.Awake(now)
	t.wake.Poke(kind, now)
	if rested {
		t.el.Repaint()
	}
}

// hold touches the picture while on says, and lets go of it when it does not. The picture is painted again where it rested.
func (t *touch) hold(kind kit.Touch, on bool) {
	now := t.now()
	rested := !t.wake.Awake(now)
	t.wake.Hold(kind, on, now)
	if rested && on {
		t.el.Repaint()
	}
}

// pointer holds the picture while the pointer is over it or presses it.
func (t *touch) pointer() { t.hold(kit.TouchPointer, t.over || t.pressed) }

// attach has what touches the element touch the clock, for a picture that has no handlers of the pointer and the focus of its
// own (the map has, and calls poke and pointer from them):
//
//   - the pointer over the picture holds it, a mouse as it hovers it and a finger as it presses it (OnPress, which ends as a
//     scroll takes the finger, so that the page still scrolls under a finger on the picture: an OnPointer would take it);
//   - the keyboard, as the picture takes the focus and as a key is pressed on it, touches it for a moment;
//   - the wheel and the fingers that scroll over it touch it for a moment, and take nothing: the scroll goes on to what holds the
//     picture.
func (t *touch) attach() {
	t.el.OnHover(func(in bool) {
		t.over = in
		t.pointer()
	})
	t.el.OnPress(func(down bool) {
		t.pressed = down
		t.pointer()
	})
	t.el.OnFocus(func(in bool) {
		if in {
			t.poke(kit.TouchKey)
		}
	})
	t.el.OnKey(func(ui.KeyEvent) bool {
		t.poke(kit.TouchKey)
		return false
	})
	t.el.OnScroll(func(ui.ScrollEvent) bool {
		t.poke(kit.TouchScroll)
		return false
	})
}

// follow pauses the picture while the window is hidden or is not the one in use, which stops it at once, and lets it go on from
// where it was when the window is back.
func (t *touch) follow(c *ui.Context) {
	active, hidden := c.WindowActive(), c.WindowHidden()
	ui.Effect(func() {
		t.wake.Pause(!active.Get() || hidden.Get(), t.now())
		t.el.Repaint()
	})
}
