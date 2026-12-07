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

	"github.com/egoist/mygo/ui"
)

// closingDialog is a window with a dialog that saves what a field holds, as the dialogs of the application do: its button and the
// Enter key of its field both close it and run the action once, and the springs are those of a person's desktop, so that the dialog
// takes a quarter of a second to leave.
type closingDialog struct {
	*tested
	// clicks counts how often the button of the dialog acted, and submits how often the Enter key of its field did.
	clicks, submits int
	text            string
	// x and y are where the pointer clicked last.
	x, y float32
}

func newClosingDialog(t *testing.T) *closingDialog {
	t.Helper()
	d := &closingDialog{}
	d.tested = newTested(t, 700, 500, func(c Ctx) {
		Column(c).Fill().Children(func() {})
		c.Env.LayoutDialogs(c)
	})
	// The other tests turn the springs off, which has a dialog gone at the next frame; a double click needs it on the screen.
	d.tester.SetPreferences(ui.Preferences{ReduceMotion: false, TextScale: 1})
	return d
}

// open shows the dialog, and lets it arrive.
func (d *closingDialog) open() {
	d.t.Helper()
	d.text = ""
	d.env.ShowDialog("save", func(c Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{
			Title: "Add host",
			Content: func() {
				TextField(c, TextFieldSpec{
					ID: "name", Label: "Name", Text: &d.text, AutoFocus: true,
					OnSubmit: func(string) { d.submits++; closeDialog() },
				})
			},
			Actions: []func(){func() {
				Button(c, ButtonSpec{ID: "add", Kind: FilledButton, Label: "Add", OnClick: func() { d.clicks++; closeDialog() }})
			}},
		}
	})
	d.tester.Frame()
	d.tester.Advance(time.Second)
	d.mustText("Add host")
}

// add clicks the button of the dialog as a person does, in the middle of it.
func (d *closingDialog) add() {
	d.t.Helper()
	button, ok := d.node(RoleButton, "Add")
	if !ok {
		d.t.Fatalf("no button %q (on screen %q)", "Add", d.tester.Texts())
	}
	d.x, d.y = button.Rect.X+button.Rect.W/2, button.Rect.Y+button.Rect.H/2
	d.tester.ClickAt(d.x, d.y)
}

// addAgain clicks where the pointer clicked last, as the second click of a double click does: the button is where it was, the
// panel only fades.
func (d *closingDialog) addAgain() {
	d.t.Helper()
	d.tester.ClickAt(d.x, d.y)
}

// A dialog that is closing reacts to nothing. Its panel is on the screen while it fades out, about a quarter of a second, and a
// double click on its button, or a second press of Enter in its field, would do again what the first one did: save the same host
// twice, or queue the same removal twice.
func TestAClosingDialogReactsToNothing(t *testing.T) {
	t.Run("a second click on the button", func(t *testing.T) {
		d := newClosingDialog(t)
		d.open()
		d.add()
		d.tester.Advance(100 * time.Millisecond)
		d.mustText("Add host")
		d.addAgain()
		d.tester.Advance(time.Second)
		if d.clicks != 1 {
			t.Errorf("a double click acted %d times, want once", d.clicks)
		}
		if d.tester.HasText("Add host") {
			t.Error("the dialog stays")
		}
	})

	t.Run("a second press of Enter in the field", func(t *testing.T) {
		d := newClosingDialog(t)
		d.open()
		d.tester.Key(0, ui.KeyEnter)
		d.tester.Advance(60 * time.Millisecond)
		d.mustText("Add host")
		d.tester.Key(0, ui.KeyEnter)
		d.tester.Advance(time.Second)
		if d.submits != 1 {
			t.Errorf("two presses of Enter acted %d times, want once", d.submits)
		}
	})

	t.Run("a click on the button after a press of Enter", func(t *testing.T) {
		d := newClosingDialog(t)
		d.open()
		button, ok := d.node(RoleButton, "Add")
		if !ok {
			t.Fatalf("no button (on screen %q)", d.tester.Texts())
		}
		d.x, d.y = button.Rect.X+button.Rect.W/2, button.Rect.Y+button.Rect.H/2
		d.tester.Key(0, ui.KeyEnter)
		d.tester.Advance(60 * time.Millisecond)
		d.addAgain()
		d.tester.Advance(time.Second)
		if d.submits != 1 || d.clicks != 0 {
			t.Errorf("Enter then a click acted %d and %d times, want once and never", d.submits, d.clicks)
		}
	})

	// A dialog that is closed one way and opened again at once works: the new one is not the one that fades.
	t.Run("the next dialog", func(t *testing.T) {
		d := newClosingDialog(t)
		d.open()
		d.add()
		d.tester.Advance(time.Second)
		d.open()
		d.add()
		d.tester.Advance(time.Second)
		if d.clicks != 2 {
			t.Errorf("two dialogs acted %d times, want twice", d.clicks)
		}
	})
}

// A dialog that is closing does not turn pale, as a disabled control does: it fades out on its own spring, and one that dimmed in
// the first frame of it would jump to half its opacity and then fade.
func TestAClosingDialogDoesNotDim(t *testing.T) {
	d := newClosingDialog(t)
	d.open()
	panel, ok := d.node(RoleDialog, "Add host")
	if !ok {
		t.Fatalf("no dialog (on screen %q)", d.tester.Texts())
	}
	// A point of the panel that nothing is drawn on: in the padding above its title, at the middle of its straight edge.
	x, y := int(panel.Rect.X+panel.Rect.W/2), int(panel.Rect.Y)+6
	open := d.tester.Image().RGBAAt(x, y)
	d.add()
	// The click has drawn the frame in which the dialog begins to close, and a little later it is still in the tree.
	for _, wait := range []time.Duration{0, 16 * time.Millisecond} {
		d.tester.Advance(wait)
		d.mustText("Add host")
		closing := d.tester.Image().RGBAAt(x, y)
		for name, channels := range map[string][2]uint8{"red": {open.R, closing.R}, "green": {open.G, closing.G}, "blue": {open.B, closing.B}} {
			if difference := int(channels[0]) - int(channels[1]); difference > 12 || difference < -12 {
				t.Errorf("the %s of the panel is %d open and %d, %v after it began to close", name, channels[0], channels[1], wait)
			}
		}
	}
}
