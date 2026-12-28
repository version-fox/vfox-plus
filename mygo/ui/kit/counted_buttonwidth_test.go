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

// ButtonWidth is what a layout reads of a button before it draws it (the phone sizes a button that goes beside another by it), and it is the width that the button has where it has
// the room for its label. A button that says a number that rolls (ButtonSpec.Count) lays its label out as a line of words and the places of its number, which is not always as wide as
// the text that says it whole: where the digits of the font are not all as wide, and where a test has the text set wider (Tracking), which the places of a number do not carry. A width
// that was read off the text that says the label whole is then not the width that is drawn, and a layout that decided by it has a button that is not as wide as it said.
//
// The fonts of this machine have digits that are all as wide, in which the two are the same width, so the tests ask for the width of a text that is set wider, which the kit lets a
// test do (Tracking). There the line that a counted button draws is narrower than the text that says its label whole by the letter spacing of the characters of its number, and the
// width that the kit lays out by (saidWidth) is within a letter spacing of it: the one thing that it does not carry is what the engine does at the edges of the runs of words of a
// paragraph, half a letter spacing at each. Without Tracking, which is how an application is drawn, it is the width that is drawn, to a hundredth of a dp.

import (
	"fmt"
	"math"
	"testing"
)

// buttonWidthLabels are the labels that a button of the catalogues says a count in, in both languages, and labels of several words on both sides of the number, as the
// tests of the wrap have them (wrapLabels), and a label that says no number though its button has a Count, which is measured as the text that it is.
func buttonWidthLabels(t testing.TB) []wrapLabel {
	return append(wrapLabels(t), wrapLabel{"a label that says no number", "Cancel", 3})
}

// A button is as wide as ButtonWidth says where it has the room for its label, with a Count and without one, with an icon and without, in both languages and at the sizes of the
// text that the application has: the width that a layout reads is the width that is drawn, to a hundredth of a dp where nothing sets the text wider, and within a letter spacing of it
// where a test does, in which the width of the text that says the label whole is further from it.
func TestTheWidthOfAButtonIsTheWidthThatItIsDrawnIn(t *testing.T) {
	for _, tracking := range []float32{0, 0.03} {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("a tracking of %v at %.0f %%", tracking, scale*100), func(t *testing.T) {
				Tracking = tracking
				t.Cleanup(func() { Tracking = 0 })
				// What a width may be off by: nothing, or the letter spacing of one character.
				allowed := 0.01 + float64(tracking*Type(LabelLarge).Size*scale)
				var counted, apart int
				for _, c := range wrapControls[:2] {
					for _, l := range buttonWidthLabels(t) {
						w := newWrapWindow(t, c, l.label, l.n, scale, true, wideWindow, 200)
						control, _ := w.control(t)
						spec := ButtonSpec{Label: l.label, Count: func() int { return l.n }}
						if c.name != wrapControls[0].name {
							spec.Icon = "link"
						}
						k := Ctx{Env: w.env}
						got := ButtonWidth(k, spec)
						if math.Abs(float64(got-control.Rect.W)) > allowed {
							t.Errorf("%s, %s %q: ButtonWidth says %.3f dp, and the button is %.3f dp wide", c.name, l.name, l.label, got, control.Rect.W)
						}
						// The width of a button without a Count is that of its label as a text, which is what the button of the plain label draws.
						spec.Count = nil
						whole := ButtonWidth(k, spec)
						plain := newWrapWindow(t, c, l.label, l.n, scale, false, wideWindow, 200)
						drawn, _ := plain.control(t)
						if math.Abs(float64(whole-drawn.Rect.W)) > 0.01 {
							t.Errorf("%s, %s %q without a count: ButtonWidth says %.3f dp, and the button is %.3f dp wide", c.name, l.name, l.label, whole, drawn.Rect.W)
						}
						counted++
						if math.Abs(float64(whole-control.Rect.W)) > allowed {
							apart++
						}
					}
				}
				// Where the text is set wider, the width of the text that says the label whole is further from the button than a letter spacing for the labels whose number has more
				// than a character, so that a ButtonWidth that read the text and not the line would be found out; where it is not, the two are the same width.
				if tracking > 0 && apart < counted/2 {
					t.Errorf("a tracking of %v: the text that says the label whole is further from the button than a letter spacing for %d of %d buttons, and a ButtonWidth that measured the text would not be found out", tracking, apart, counted)
				}
				// The line has a counter whose digits are all as wide, and the text that says it whole has those of the font.
				if tracking == 0 && tabularAt(Type(LabelLarge), scale) && apart != 0 {
					t.Errorf("without a tracking, the text that says the label whole is not the width of the button for %d of %d buttons, in a font whose digits are all as wide", apart, counted)
				}
				t.Logf("%d buttons, %d of them as far from the text that says the label whole as more than %.2f dp", counted, apart, allowed)
			})
		}
	}
}
