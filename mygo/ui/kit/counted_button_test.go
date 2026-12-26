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

// A button that says a number (ButtonSpec.Count) is the button that it was besides: its label is one paragraph, which is the picture of the plain
// label where the button rests (counted_wrap_test.go), and in the frames in which the button moves, whatever its kind and with an icon or without
// one: the breath of the pointer over it, the pinch of its corners as it is pressed, and the release; a press is heard once, and a button that
// is disabled does not answer to it.

import (
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// buttonState is how a button is, and buttonWindow the window of a button that says a count, or says the line whole.
type buttonState struct {
	counted, disabled bool
	kind              ButtonKind
	icon              string
}

type buttonWindow struct {
	tester  *ui.Tester
	env     *Env
	pressed int
}

func newButtonWindow(t *testing.T, label string, n int, o buttonState) *buttonWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	w := &buttonWindow{env: env}
	value := ui.NewSignal(n)
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
				Button(k, func() ButtonSpec {
					spec := ButtonSpec{ID: "plan", Kind: o.kind, Icon: o.icon, Label: label, Disabled: o.disabled, OnClick: func() { w.pressed++ }}
					if o.counted {
						spec.Count = value.Get
					}
					return spec
				})
			})
		})
	}, 360, 100, motionOptions(false))
	return w
}

// button is the node of the button, as the census reads it after a frame.
func (w *buttonWindow) button(t *testing.T) *Node {
	t.Helper()
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		if n.Role == RoleButton && n.Visible() {
			return n
		}
	}
	t.Fatalf("the window has no button: %q", w.tester.Texts())
	return nil
}

// A button that says a count rests, is hovered, is pressed and is released as the button that says the line whole is, in each of its kinds, with
// an icon and without: the same picture in each frame, within the rounding of a glyph that a moving control has (roundedGlyphPixels), and to the
// pixel where it rests; and a button that is disabled looks as the plain one does, and answers to no press. A control breathes on a phase of its
// own, which the count of the controls that were made gives it: the count starts again for each window, and the two windows are in step.
func TestAButtonThatSaysACountIsHoveredAndPressedAsTheButtonThatSaysItWhole(t *testing.T) {
	label := said(messagesOf(t, i18n.English), "planOpenPicked", 12)
	needTabularAt(t, Type(LabelLarge), 1)
	for _, kind := range []ButtonKind{FilledButton, TonalButton, OutlinedButton, TextButton} {
		for _, icon := range []string{"", "link"} {
			for _, disabled := range []bool{false, true} {
				name := fmt.Sprintf("kind %d, icon %q, disabled %v", kind, icon, disabled)
				var windows [2]*buttonWindow
				for i, counted := range []bool{false, true} {
					breaths.Store(0)
					windows[i] = newButtonWindow(t, label, 12, buttonState{counted: counted, kind: kind, icon: icon, disabled: disabled})
					windows[i].tester.Advance(time.Second)
				}
				if got := primDifferences(windows[0].tester.Image(), windows[1].tester.Image()); got != 0 {
					t.Errorf("%s: at rest the counted button is not the picture of the plain button, which %d pixels tell from it", name, got)
				}
				button := windows[0].button(t)
				at := ui.Point{X: button.Rect.X + button.Rect.W/2, Y: button.Rect.Y + button.Rect.H/2}
				same := func(when string) {
					t.Helper()
					if pixels, levels := closeDifferences(windows[0].tester.Image(), windows[1].tester.Image()); pixels > roundedGlyphPixels || levels > roundedGlyphLevels {
						t.Errorf("%s, %s: the counted button is not the picture of the plain button, which %d pixels tell from it, by %d levels at the most", name, when, pixels, levels)
					}
				}
				step := func(frames int, when string) {
					for f := range frames {
						for _, w := range windows {
							w.tester.Frame()
						}
						same(fmt.Sprintf("%s, frame %d", when, f))
					}
				}
				resting := windows[1].tester.Image()
				for _, w := range windows {
					w.tester.MoveTo(at)
				}
				step(30, "hovered")
				hovered := windows[1].tester.Image()
				for _, w := range windows {
					w.tester.PressButton(at, 0, 1)
				}
				same("pressed")
				step(30, "pressed")
				pressed := windows[1].tester.Image()
				for _, w := range windows {
					w.tester.ReleaseButton(at, 0)
				}
				step(30, "released")
				want := 1
				if disabled {
					want = 0
				}
				for i, w := range windows {
					if w.pressed != want {
						t.Errorf("%s, window %d: the press was heard %d times, want %d", name, i, w.pressed, want)
					}
				}
				// The test would not see the pose lost if it were not in the picture: the pointer over the button and the press each change it, where
				// the button answers to them.
				if !disabled && (primDifferences(resting, hovered) == 0 || primDifferences(hovered, pressed) == 0) {
					t.Errorf("%s: the breath and the press are not in the picture of the button, and the test would not see them lost", name)
				}
			}
		}
	}
}
