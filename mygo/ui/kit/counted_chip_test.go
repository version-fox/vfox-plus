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

// A chip that says a number (ChipSpec.Count) rolls it as the label of a button does (the generic tests of the controls that say a count, in
// labelcount_test.go, include it), and it is the chip that it was besides: named by the whole label, in its looks whether it is on, off or
// disabled, in its pose while it is pressed, and the same picture as the chip that says the line whole where it rests. The lines are those
// of the chips of the sources of the system (systemSourceChip, the one message that the desktop, the phone and the web interface say the chip
// with), in the languages of the applications.

import (
	"fmt"
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// chipLabel says the label of the chip of a source for a count, as the applications do, in a language.
func chipLabel(t testing.TB, language i18n.SupportedLanguage) func(n int) string {
	loc := messagesOf(t, language)
	name := map[i18n.SupportedLanguage]string{i18n.English: "Nodes", i18n.SimplifiedChinese: "节点"}[language]
	return func(n int) string { return loc.T("systemSourceChip", i18n.Arguments("name", name, "count", n)) }
}

// chipState is how a chip is, and chipWindow the window of a chip that says a count, and a chip after it, which follows its width.
type chipState struct {
	counted, selected, disabled bool
	// reduced makes the theme move nothing, and quiet has the desktop ask for less motion.
	reduced, quiet bool
}

type chipWindow struct {
	tester             *ui.Tester
	env                *Env
	n                  *ui.Signal[int]
	selected, disabled *ui.Signal[bool]
	say                func() string
	pressed            int
}

func newChipWindow(t *testing.T, say func(n int) string, first int, o chipState) *chipWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, o.reduced, 1))
	env.Reg.CollectText = true
	w := &chipWindow{env: env, n: ui.NewSignal(first), selected: ui.NewSignal(o.selected), disabled: ui.NewSignal(o.disabled)}
	w.say = func() string { return say(w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
				FilterChip(k, func() ChipSpec {
					spec := ChipSpec{ID: "source", Label: w.say(), Selected: w.selected.Get(), Disabled: w.disabled.Get(), OnClick: func() { w.pressed++ }}
					if o.counted {
						spec.Count = w.n.Get
					}
					return spec
				})
				FilterChip(k, ChipSpec{ID: "after", Label: "After", OnClick: func() {}})
			})
		})
	}, 360, 100, motionOptions(o.quiet))
	return w
}

// chip is the node of the chip that says the count, and after the node of the chip after it, as the census reads them after a frame.
func (w *chipWindow) chip(t *testing.T) (chip, after *Node) {
	t.Helper()
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		if n.Role == RoleButton && n.Visible() {
			if n.Name == "After" {
				after = n
			} else {
				chip = n
			}
		}
	}
	if chip == nil || after == nil {
		t.Fatalf("the window has no chip that says the count, and no chip after it: %q", w.tester.Texts())
	}
	return chip, after
}

// A chip that says its number rests as the chip that says the line whole, in the three looks that a chip has: the same picture of the window, to
// the pixel, and so the same width, which the chip after it shows.
func TestAChipThatSaysACountRestsAsTheChipThatSaysItWhole(t *testing.T) {
	needTabularAt(t, Type(LabelLarge), 1)
	for _, state := range []struct {
		name string
		o    chipState
	}{
		{"off", chipState{}}, {"on", chipState{selected: true}}, {"disabled", chipState{disabled: true}}, {"on and disabled", chipState{selected: true, disabled: true}},
	} {
		for _, language := range separatorLanguages {
			label := chipLabel(t, language)
			for _, n := range []int{3, 12, 999, 1234} {
				plain := newChipWindow(t, label, n, state.o)
				state.o.counted = true
				counted := newChipWindow(t, label, n, state.o)
				state.o.counted = false
				plain.tester.Advance(time.Second)
				counted.tester.Advance(time.Second)
				if got := primDifferences(plain.tester.Image(), counted.tester.Image()); got != 0 {
					t.Errorf("%s, %s, %q: the chip rests in a picture that is not that of the chip that says it whole, which %d pixels tell from it", state.name, language, label(n), got)
				}
				chip, after := counted.chip(t)
				plainChip, plainAfter := plain.chip(t)
				if chip.Rect != plainChip.Rect || after.Rect != plainAfter.Rect || chip.Name != label(n) || chip.Name != plainChip.Name {
					t.Errorf("%s, %s: the chip is %v named %q, and the one after it %v; the plain chip is %v named %q, and the one after it %v", state.name, language, chip.Rect, chip.Name, after.Rect, plainChip.Rect, plainChip.Name, plainAfter.Rect)
				}
				if chip.Enabled == state.o.disabled || chip.Selected != state.o.selected {
					t.Errorf("%s, %s: the chip is selected %v and enabled %v", state.name, language, chip.Selected, chip.Enabled)
				}
			}
		}
	}
}

// The number of a chip rolls as it changes, a place that it gains makes the chip wider by it and the chip after it follows, one that it loses
// is taken back, and the chip ends as the chip that says the line whole does, in place, with the window asking for nothing and no layer
// made. The chip is named by the whole label in each frame of the roll.
func TestTheNumberOfAChipRollsAndTheChipAfterItFollows(t *testing.T) {
	needTabularAt(t, Type(LabelLarge), 1)
	for _, language := range separatorLanguages {
		label := chipLabel(t, language)
		w := newChipWindow(t, label, 12, chipState{counted: true})
		w.tester.Advance(time.Second)
		primRests(t, w.tester, fmt.Sprintf("%s at 12", language))
		layers := w.tester.Stats().Layers
		from := 12
		for _, to := range []int{1234, 999, 1000, 12} {
			w.n.Set(to)
			plain := newChipWindow(t, label, to, chipState{})
			plain.tester.Advance(time.Second)
			plainChip, plainAfter := plain.chip(t)
			moved, last := 0, w.tester.Image()
			var widest float32
			for f := range 45 {
				chip, after := w.chip(t)
				if chip.Name != label(to) {
					t.Fatalf("%s, %d to %d, frame %d: the chip is named %q, want the whole label %q", language, from, to, f, chip.Name, label(to))
				}
				if after.Rect.X < chip.Rect.X+chip.Rect.W {
					t.Fatalf("%s, %d to %d, frame %d: the chip after it, at %v, is under the chip, at %v", language, from, to, f, after.Rect, chip.Rect)
				}
				widest = max(widest, chip.Rect.W)
				if img := w.tester.Image(); primDifferences(img, last) != 0 {
					moved++
					last = img
				}
			}
			if moved < 6 {
				t.Errorf("%s: from %d to %d the chip moved in %d frames, six at the least", language, from, to, moved)
			}
			primRests(t, w.tester, fmt.Sprintf("%s after %d", language, to))
			chip, after := w.chip(t)
			if chip.Rect != plainChip.Rect || after.Rect != plainAfter.Rect {
				t.Errorf("%s: after %d the chip is %v and the one after it %v, and for the chip that says it whole they are %v and %v", language, to, chip.Rect, after.Rect, plainChip.Rect, plainAfter.Rect)
			}
			if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
				t.Errorf("%s: after %d the window is not the picture of the window of the chip that says it whole, which %d pixels tell from it", language, to, got)
			}
			from = to
		}
		if got := w.tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: the rolls made %d layers", language, got)
		}
	}
}

// closeDifferences are how many pixels of two pictures differ, and by how many levels of a colour channel the pixel that differs the most does.
func closeDifferences(a, b *image.RGBA) (pixels, levels int) {
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if p == q {
				continue
			}
			pixels++
			for _, d := range []int{int(p.R) - int(q.R), int(p.G) - int(q.G), int(p.B) - int(q.B), int(p.A) - int(q.A)} {
				levels = max(levels, max(d, -d))
			}
		}
	}
	return pixels, levels
}

// roundedGlyphs is how far the picture of a chip that says a count may be, in a frame in which the chip moves, from that of the chip that says
// the line whole: the label of the first is one paragraph, whose glyphs after the number are set by the sum of the widths of the runs before
// them, and that of the second is one run, so that a breath that scales the chip lands a glyph a hair of a pixel apart in some frames, which
// the antialiasing shows as one level of one channel in a pixel or two (at most one pixel by one level in 540 frames of the scenario of the
// test on this machine, and three pixels in the frames of an earlier run). Where the chip rests the two are the same picture to the pixel
// (the test of its rest), and a pose that is lost, a colour that is not followed or a number that is not where it is differs in hundreds of
// pixels by dozens of levels, so that the bounds are those of the rounding of other fonts and other machines, and no more.
const (
	roundedGlyphPixels = 12
	roundedGlyphLevels = 3
)

// A chip that says a number is hovered and pressed as the chip that says the line whole is: the breath of the pointer over it, the pinch of its
// corners and the label inside them are the same picture in each frame, whether the filter is off or on, within the rounding of a glyph that a
// moving chip has (roundedGlyphPixels); the release flips the filter once; and a chip that is disabled does not answer to a press. A control
// breathes on a phase of its own, which the count of the controls that were made gives it, so that neighbours are not in step: the count starts
// again for each window, and the two windows are in step.
func TestAChipThatSaysACountIsPressedAsTheChipThatSaysItWhole(t *testing.T) {
	needTabularAt(t, Type(LabelLarge), 1)
	label := chipLabel(t, i18n.English)
	for _, selected := range []bool{false, true} {
		var windows [2]*chipWindow
		for i, counted := range []bool{false, true} {
			breaths.Store(0)
			windows[i] = newChipWindow(t, label, 12, chipState{counted: counted, selected: selected})
			windows[i].tester.Advance(time.Second)
		}
		chip, _ := windows[0].chip(t)
		at := ui.Point{X: chip.Rect.X + chip.Rect.W/2, Y: chip.Rect.Y + chip.Rect.H/2}
		same := func(when string) {
			t.Helper()
			if pixels, levels := closeDifferences(windows[0].tester.Image(), windows[1].tester.Image()); pixels > roundedGlyphPixels || levels > roundedGlyphLevels {
				t.Errorf("selected %v, %s: the chip that says a count is not the picture of the chip that says it whole, which %d pixels tell from it, by %d levels at the most", selected, when, pixels, levels)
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
		for i, w := range windows {
			if w.pressed != 1 {
				t.Errorf("selected %v, window %d: the press was heard %d times, want one", selected, i, w.pressed)
			}
		}
		// The test would not see the pose lost if it were not in the picture: the pointer over the chip and the press each change it.
		if primDifferences(resting, hovered) == 0 || primDifferences(hovered, pressed) == 0 {
			t.Errorf("selected %v: the breath and the press are not in the picture of the chip, and the test would not see them lost", selected)
		}
	}
	w := newChipWindow(t, label, 12, chipState{counted: true, disabled: true})
	w.tester.Advance(time.Second)
	chip, _ := w.chip(t)
	at := ui.Point{X: chip.Rect.X + chip.Rect.W/2, Y: chip.Rect.Y + chip.Rect.H/2}
	w.tester.PressButton(at, 0, 1)
	w.tester.ReleaseButton(at, 0)
	if w.pressed != 0 {
		t.Errorf("a chip that is disabled and says a count was pressed %d times", w.pressed)
	}
}

// The filter turned on or off, and the chip disabled or enabled, while the number rolls, end in place: the chip is the one that says the line whole,
// in the look that it has been given, and nothing is left rolling.
func TestAChipThatChangesItsLookWhileItsNumberRollsEndsInPlace(t *testing.T) {
	needTabularAt(t, Type(LabelLarge), 1)
	label := chipLabel(t, i18n.English)
	for _, change := range []string{"selected", "disabled"} {
		w := newChipWindow(t, label, 12, chipState{counted: true})
		w.tester.Advance(time.Second)
		w.n.Set(1234)
		primSteps(w.tester, 5, func() {})
		if change == "selected" {
			w.selected.Set(true)
		} else {
			w.disabled.Set(true)
		}
		primSteps(w.tester, 80, func() {})
		primRests(t, w.tester, "the chip after it changed its "+change)
		plain := newChipWindow(t, label, 1234, chipState{selected: change == "selected", disabled: change == "disabled"})
		plain.tester.Advance(time.Second)
		if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
			t.Errorf("a chip that was %s while its number rolled is not the chip that says it whole, which %d pixels tell from it", change, got)
		}
	}
}
