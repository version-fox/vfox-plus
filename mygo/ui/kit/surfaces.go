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

// The surfaces of the interface (docs/en/dev/design-system.md#surfaces): the dialogs, menus, switches, chips, buttons, fields,
// snack bars, avatars and lists that every page is made of, which move with detail while they are touched and cost nothing at
// rest. This file holds the numbers that they share with the web interface (mygo/web/src/surfaces.ts, which a test holds to
// these) and what the components need to know of each other: which control opened a dialog.

import (
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// The numbers of the surfaces, which the web interface has as well, under the names in capitals with underscores (DialogFrom
// is DIALOG_FROM).
const (
	// DialogFrom is the share of its size that a dialog that no control opened shows as it comes, about its centre. The web
	// interface scales the dialog to it; the desktop and the phone open a window of that share on it, which keeps its words at
	// their size (docs/en/dev/memory.md#the-surfaces-and-the-memory).
	DialogFrom = 0.8
	// MenuFrom is the share of its size that a menu shows as it comes, about where it hangs from its anchor.
	MenuFrom = 0.6
	// A dialog that a control opened grows from the box of that control: centred on it, and as large as the control is in the
	// direction that it is the more of, at the least ContainFromLeast of the size of the dialog and at the most ContainFromMost:
	// it never starts larger than it ends, as it would from a control that is wider than it (a button that fills a column), and
	// comes from the middle of such a control at its own size.
	ContainFromLeast = 0.1
	ContainFromMost  = 1

	// The thumb of a switch is SwitchThumbOff dp across where the switch is off, SwitchThumbOn where it is on and
	// SwitchThumbPressed while it is pressed, and while it is pressed it is SwitchStretch dp wider than it is high, stretched
	// toward the end that it will travel to.
	SwitchThumbOff     = 16
	SwitchThumbOn      = 24
	SwitchThumbPressed = 28
	SwitchStretch      = 8
	// The outline of a field that has the focus is drawn from the middle out, and is at most OutlineOvershoot of its width as
	// it arrives, before it settles at its width.
	OutlineOvershoot = 1.3
	// The check in the thumb of a switch grows from SwitchCheckFrom of its size as the thumb arrives, and turns in from
	// SwitchCheckTurn degrees (a quarter of a turn back).
	SwitchCheckFrom = 0.4
	SwitchCheckTurn = -90

	// LoadingEntrance is how large, as a share of its size, the shape of a loading indicator is as the indicator comes: it grows
	// from there to its size.
	LoadingEntrance = 0.4

	// HoverBreath is how much of the breath of a shape (Breath) a button or a chip that the pointer is over takes: half of the
	// swell, so that it swells by 3 % at most, and none of the turn.
	HoverBreath = 0.5
	// RippleAlpha is the opacity of the ripple that a press makes, in the colour of the content of what is pressed.
	RippleAlpha = 0.12

	// SnackRise is how far below its place, in dp, a snack bar starts as it comes; PulseScale how large the action of a bar
	// grows to as it pulses, once, PulseDelay after the bar has come, and PulseHold how long it holds that before it is back.
	SnackRise  = 64
	PulseScale = 1.12
	// AvatarEntrance is the burst of the energy of an avatar as it is first drawn: shorter than that of a picture, since a page
	// has many of them.
	AvatarEntrance = 600 * time.Millisecond
)

// The delays of the pulse of the action of a snack bar.
const (
	PulseDelay = 200 * time.Millisecond
	PulseHold  = 120 * time.Millisecond
)

// activation is the control whose click is being handled, for as long as its handler runs: a dialog that the handler opens
// grows from it, and goes back into it (pop). It is empty where nothing is being clicked, so that a dialog that a timer or a
// task opens has no control to grow from.
var activation struct {
	sync.Mutex
	env *Env
	el  ui.Element
	on  bool
}

// activate says that el, a control of the window of e, is being clicked, until done is called.
func (e *Env) activate(el ui.Element) (done func()) {
	activation.Lock()
	was, wasEl, wasEnv := activation.on, activation.el, activation.env
	activation.env, activation.el, activation.on = e, el, true
	activation.Unlock()
	return func() {
		activation.Lock()
		activation.env, activation.el, activation.on = wasEnv, wasEl, was
		activation.Unlock()
	}
}

// opener is the control whose click is being handled in the window of e, and whether there is one.
func (e *Env) opener() (ui.Element, bool) {
	activation.Lock()
	defer activation.Unlock()
	if activation.on && activation.env == e {
		return activation.el, true
	}
	return ui.Element{}, false
}
