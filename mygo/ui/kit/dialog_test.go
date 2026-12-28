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
	"cmp"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// closingDialog is a window with a dialog that saves what a field holds, as the dialogs of the application do: its button and the
// Enter key of its field both close it and run the action once, and the springs are those of a person's desktop, so that the dialog
// takes a quarter of a second to leave.
type closingDialog struct {
	*tested
	// clicks counts how often the button of the dialog acted, and submits how often the Enter key of its field did.
	clicks, submits int
	text            *ui.Signal[string]
	// x and y are where the pointer clicked last.
	x, y float32
}

func newClosingDialog(t *testing.T) *closingDialog {
	t.Helper()
	d := &closingDialog{}
	// The other tests turn the springs off, which has a dialog gone at the next frame; a double click needs it on the screen.
	env := testEnv(t, false)
	tester := newTester(t, env, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	}, 700, 500, motionOptions(false))
	tester.Frame()
	d.tested = &tested{t: t, env: env, tester: tester}
	return d
}

// open shows the dialog, and lets it arrive.
func (d *closingDialog) open() {
	d.t.Helper()
	d.text = ui.NewSignal("")
	d.env.ShowDialog("save", func(c Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{
			Title: "Add host",
			Content: func() {
				TextField(c, TextFieldSpec{
					ID: "name", Label: "Name", Text: d.text, AutoFocus: true,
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

// mustFade holds that the dialog is still drawn as it fades out. What goes is no longer among the texts of the window that a
// person acts on (ui.Tester.Texts), and is drawn until it is gone.
func (d *closingDialog) mustFade() {
	d.t.Helper()
	if panel, ok := d.node(RoleDialog, "Add host"); !ok || !panel.Visible() {
		d.t.Fatalf("the dialog is not drawn as it fades out: %+v", panel)
	}
}

// add clicks the button of the dialog as a person does, in the middle of it.
func (d *closingDialog) add() {
	d.t.Helper()
	button, ok := d.node(RoleButton, "Add")
	if !ok {
		d.t.Fatalf("no button %q (on screen %q)", "Add", d.tester.Texts())
	}
	d.x, d.y = button.Rect.X+button.Rect.W/2, button.Rect.Y+button.Rect.H/2
	d.tester.ClickAt(ui.Point{X: d.x, Y: d.y})
}

// addAgain clicks where the pointer clicked last, as the second click of a double click does: the button is where it was, the
// panel only fades.
func (d *closingDialog) addAgain() {
	d.t.Helper()
	d.tester.ClickAt(ui.Point{X: d.x, Y: d.y})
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
		d.mustFade()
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
		d.mustFade()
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
// the first frame of it would jump to half its opacity and then fade. The first frame of the fade, on the slow effects spring that
// the dialog fades on, is under a tenth of the way (13 steps of a channel at the most, as against the 127 of a dim to half).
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
		d.mustFade()
		closing := d.tester.Image().RGBAAt(x, y)
		for name, channels := range map[string][2]uint8{"red": {open.R, closing.R}, "green": {open.G, closing.G}, "blue": {open.B, closing.B}} {
			if difference := int(channels[0]) - int(channels[1]); difference > 24 || difference < -24 {
				t.Errorf("the %s of the panel is %d open and %d, %v after it began to close", name, channels[0], channels[1], wait)
			}
		}
	}
}

// Where the processor draws the window, as it does that of this test, the scrim comes and goes by its colour and not by an opacity of the
// backdrop (see dialogEntry.view): it still comes step by step, and goes so, at a corner of the window that only the scrim covers.
func TestTheScrimOfADialogComesAndGoesStepByStepWhereTheProcessorDrawsIt(t *testing.T) {
	d := newClosingDialog(t)
	corner := func() int {
		c := d.tester.Image().RGBAAt(2, 2)
		return int(c.R) + int(c.G) + int(c.B)
	}
	bare := corner()
	d.env.ShowDialog("about", func(c Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{Title: "About", Actions: []func(){func() {
			Button(c, ButtonSpec{ID: "close", Kind: TextButton, Label: "Close", OnClick: closeDialog})
		}}}
	})
	// steps are the colours of the corner in the frames of 16 ms after the one that begins it.
	steps := func() (shades []int) {
		for range 4 {
			d.tester.Advance(16 * time.Millisecond)
			shades = append(shades, corner())
		}
		return shades
	}
	darkens := func(shades ...int) bool {
		// Each shade is darker than the one before: two that are the same are not.
		return slices.IsSortedFunc(shades, func(a, b int) int { return cmp.Or(cmp.Compare(b, a), -1) })
	}
	d.tester.Frame()
	coming := steps()
	d.tester.Advance(time.Second)
	full := corner()
	if coming[0] > bare || !darkens(append(coming, full)...) {
		t.Errorf("the corner of the window is %d bare, %v as the dialog comes in and %d once it is there, want it to darken step by step", bare, coming, full)
	}
	button, ok := d.node(RoleButton, "Close")
	if !ok {
		t.Fatalf("no button %q (on screen %q)", "Close", d.tester.Texts())
	}
	d.tester.ClickAt(ui.Point{X: button.Rect.X + button.Rect.W/2, Y: button.Rect.Y + button.Rect.H/2})
	going := steps()
	d.tester.Advance(time.Second)
	lightens := slices.Clone(append(going, bare))
	slices.Reverse(lightens)
	if going[0] < full || !darkens(lightens...) || corner() != bare {
		t.Errorf("the corner of the window is %d with the dialog, %v as it goes and %d once it is gone (%d bare), want it to lighten step by step", full, going, corner(), bare)
	}
}

// A dialog that follows its state draws the icon of the state, in the colour of an error for a failure, and hides its
// actions while its state says so, as the dialog of a pairing does while it waits for the answer.
func TestADialogFollowsItsState(t *testing.T) {
	env := testEnv(t, false)
	tester := newTester(t, env, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	}, 700, 500, motionOptions(true))
	h := &tested{t: t, env: env, tester: tester}
	state := ui.NewSignal(DialogLive{Icon: "certificate"})
	env.ShowDialog("pair", func(c Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{
			Title: "Pair", Live: state.Get,
			Actions: []func(){func() {
				Button(c, ButtonSpec{ID: "close", Kind: TextButton, Label: "Close", OnClick: closeDialog})
			}},
		}
	})
	tester.Frame()
	icon := func() (*Node, bool) {
		for _, n := range h.nodes() {
			if n.Role == RoleIcon && n.Modal {
				return n, true
			}
		}
		return nil, false
	}
	first, ok := icon()
	if !ok || first.Name != "certificate" || !tester.HasText("Close") {
		t.Fatalf("the dialog opens with %+v and the texts %q", first, tester.Texts())
	}
	state.Set(DialogLive{Icon: "error", IconError: true, NoActions: true})
	tester.Frame()
	failed, ok := icon()
	if !ok || failed.Name != "error" || failed.Color == first.Color {
		t.Errorf("the icon of a failure is %+v, where it was %+v", failed, first)
	}
	if tester.HasText("Close") {
		t.Error("the actions show while the state hides them")
	}
	state.Set(DialogLive{Icon: "certificate"})
	tester.Frame()
	if !tester.HasText("Close") {
		t.Error("the actions do not come back")
	}
}

// A dialog whose title is a function of signals says it again as they change, where it is, as the title of a dialog in the
// language of the window does when the language changes while the dialog is open; the dialog stays as it is.
func TestTheTitleOfADialogFollowsItsFunction(t *testing.T) {
	h := newTested(t, 700, 500, func(Ctx) { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)) })
	language := ui.NewSignal("en")
	draft := ui.NewSignal("")
	h.env.ShowDialog("host", func(c Ctx, closeDialog func()) DialogSpec {
		return DialogSpec{
			TitleFunc: func() string {
				if language.Get() == "zh" {
					return "添加主机"
				}
				return "Add host"
			},
			Content: func() { TextField(c, TextFieldSpec{ID: "name", Label: "Name", Text: draft, AutoFocus: true}) },
		}
	})
	h.tester.Frame()
	h.tester.Advance(time.Second)
	h.mustText("Add host")
	h.tester.Type("web")
	language.Set("zh")
	h.tester.Frame()
	h.mustText("添加主机")
	if h.tester.HasText("Add host") {
		t.Errorf("the dialog says its title of before: %q", h.tester.Texts())
	}
	if !h.tester.Focused("Name") || draft.Peek() != "web" {
		t.Errorf("the dialog was made again: the field has the focus %t, and holds %q", h.tester.Focused("Name"), draft.Peek())
	}
	if panel, ok := h.node(RoleDialog, "Add host"); !ok || !panel.Visible() {
		t.Errorf("the census reads the dialog by the title that it was made with: %+v", panel)
	}
}
