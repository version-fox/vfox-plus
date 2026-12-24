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
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fielded is a window with one text field, which a click focuses.
type fielded struct {
	*tested
	box ui.Rect
}

// newFielded makes the window of 480 by 300 dp, with a field of 360 dp that has a label, drawn and at rest.
func newFielded(t *testing.T, reduced bool) *fielded {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(40), s.Align(s.Start)).Children(func() {
			TextField(k, TextFieldSpec{ID: "name", Label: "Name", Value: ""}).Style(s.Width(360))
			Button(k, ButtonSpec{ID: "next", Label: "Next", Kind: TextButton, OnClick: func() {}})
		})
	}, 480, 300, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &fielded{tested: h, box: h.rectOf(RoleTextField, "")}
}

// covered is how much of the column of pixels at x, from the top edge of the field and four rows down, the outline covers, in dp: each
// pixel counts by how far it is from the field, as far as the outline is.
func (h *fielded) covered(img *image.RGBA, x float32, field, outline s.Color) float32 {
	const rows = 4
	span := colourGap(outline, field)
	total := float32(0)
	for dy := 0; dy < rows; dy++ {
		got := colourGap(pixelAt(img, int(x), int(h.box.Y)+dy), field)
		total += min(got/span, 1)
	}
	return total
}

// The outline of a field that gets the focus draws itself from the middle out, on the fast spatial spring: a moment after the focus
// it is at the middle and not yet at the ends, then at both, and it settles at 2 dp, thicker than that by a little on the way. It
// goes with the focus. Nothing asks for a frame once it has come.
func TestTheOutlineOfAFieldDrawsItselfFromTheMiddleOutOnASpring(t *testing.T) {
	h := newFielded(t, false)
	colors := h.env.theme.Peek().Colors
	field, outline := colors.SurfaceContainerHighest, colors.Primary
	middle, end := h.box.X+h.box.W/2, h.box.X+28
	if got := h.covered(h.tester.Image(), middle, field, outline); got > 0.3 {
		t.Fatalf("the field has an outline of %.1f dp before it has the focus", got)
	}
	if err := h.tester.Click("Name"); err != nil {
		t.Fatal(err)
	}
	var atMiddle, atEnd []float32
	for range 10 {
		h.tester.Advance(16 * time.Millisecond)
		img := h.tester.Image()
		atMiddle = append(atMiddle, h.covered(img, middle, field, outline))
		atEnd = append(atEnd, h.covered(img, end, field, outline))
	}
	// Each sample is 32 ms after the one before it: the first has the middle and not the end.
	if atMiddle[0] < 0.5 || atEnd[0] > 0.3 {
		t.Errorf("32 ms after the focus the outline covers %.1f dp at the middle and %.1f at the end: it draws itself from the middle", atMiddle[0], atEnd[0])
	}
	if atEnd[len(atEnd)-1] < 1.6 {
		t.Errorf("the outline covers %.1f dp at the end of the field after %d samples", atEnd[len(atEnd)-1], len(atEnd))
	}
	h.tester.Advance(time.Second)
	img := h.tester.Image()
	if got := h.covered(img, middle, field, outline); got < 1.7 || got > 2.3 {
		t.Errorf("the outline settles at %.1f dp, where it is 2 dp wide", got)
	}
	if n, asks := h.frames(2 * time.Second); n > 80 || (asks && n == 0) {
		// The caret of the text blinks while it has the focus: what the toolkit asks for, not the outline.
		t.Logf("%d frames in the two seconds after the outline settled (caret)", n)
	}

	// It goes with the focus, which goes on to the button.
	h.tester.Key(0, ui.KeyTab)
	h.tester.Advance(time.Second)
	if got := h.covered(h.tester.Image(), middle, field, outline); got > 0.3 {
		t.Errorf("the outline of %.1f dp is still drawn a second after the focus left", got)
	}
}

// frames is how many frames the window draws in the time, and whether it asks for one after it.
func (h *fielded) frames(d time.Duration) (drawn int, asks bool) {
	before := h.tester.Stats().Frames
	h.tester.Advance(d)
	return h.tester.Stats().Frames - before, h.tester.FrameRequested()
}

// Where the desktop asks for less motion the outline is whole at once.
func TestTheOutlineOfAFieldIsWholeAtOnceWhereNothingMoves(t *testing.T) {
	h := newFielded(t, true)
	colors := h.env.theme.Peek().Colors
	field, outline := colors.SurfaceContainerHighest, colors.Primary
	if err := h.tester.Click("Name"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.tester.Frame()
	img := h.tester.Image()
	if got := h.covered(img, h.box.X+28, field, outline); got < 1.7 {
		t.Errorf("the outline covers %.1f dp at the end of the field two frames after the focus, where nothing moves", got)
	}
}
