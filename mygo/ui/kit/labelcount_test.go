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
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The number in the label of a button, of a segment of a group and of a chip (ButtonSpec.Count, Segment.Count, ChipSpec.Count) rolls as it changes, as
// the number of a line of a list does, and the control is named, and read by the census, by the whole label.

// countedControl is a control whose label says a number, which the tests of the count read alike: a button, a segment of a group, and a chip.
type countedControl struct {
	name string
	// paragraph says that the control wraps its label, which is then one paragraph with the number in it, and the one text that the census reads
	// in the control (a button, a chip); a segment does not wrap, and its label is cut in the words, the number and the words.
	paragraph bool
	// make draws the control with the label that say gives, and the count that count gives, and runs press as it is pressed.
	make func(k Ctx, say func() string, count func() int, press func())
}

// countedControls are the controls that may say a number in their label.
var countedControls = []countedControl{
	{"a button", true, func(k Ctx, say func() string, count func() int, press func()) {
		Button(k, func() ButtonSpec {
			return ButtonSpec{ID: "plan", Kind: TonalButton, Label: say(), Count: count, OnClick: press}
		})
	}},
	{"a segment", false, func(k Ctx, say func() string, count func() int, press func()) {
		ButtonGroup(k, func() ButtonGroupSpec {
			return ButtonGroupSpec{
				ID: "tabs", Selected: "options", OnSelect: func(string) { press() },
				Segments: []Segment{{Value: "plan", Label: say(), Count: count}, {Value: "options", Label: "Options"}},
			}
		}).Style(s.AlignSelf(s.Start))
	}},
	{"a chip", true, func(k Ctx, say func() string, count func() int, press func()) {
		FilterChip(k, func() ChipSpec {
			return ChipSpec{ID: "plan", Label: say(), Count: count, OnClick: press}
		})
	}},
}

// saysItWhole says that the texts that the census reads inside the control are what its kind makes of the label: the one text, the whole label,
// where the control wraps its label as one paragraph, and the words, the number and the words, which are the label cut at its number, where it
// does not.
func (c countedControl) saysItWhole(pieces []string, label string) bool {
	if c.paragraph {
		return slices.Equal(pieces, []string{label})
	}
	return strings.Join(pieces, "") == label && len(pieces) == 3
}

// countLabels say a label for a count, in the languages that the tests switch between: English and Chinese say no number for none and for
// the sentence that is in no language of the digits, and the others say it in the digits.
var countLabels = map[string]func(n int) string{
	"en": func(n int) string {
		if n == 0 {
			return "Plan"
		}
		return fmt.Sprintf("Plan (%d)", n)
	},
	"zh": func(n int) string {
		if n == 0 {
			return "计划"
		}
		return fmt.Sprintf("计划（%d）", n)
	},
	"words": func(int) string { return "Plan, a few changes" },
	// The words of a name that holds digits, which are those of the count at one count (counted_twice_test.go): 21 for the first, 22 for the second.
	"jdk":  func(n int) string { return fmt.Sprintf("jdk21 (%d)", n) },
	"node": func(n int) string { return fmt.Sprintf("Node 22 %d", n) },
}

// countWindow is a window with a control that says a count in it, which the tests read as pictures, as the nodes that the census reads and
// as the texts that the window says.
type countWindow struct {
	tester  *ui.Tester
	env     *Env
	n       *ui.Signal[int]
	words   *ui.Signal[string]
	pressed int
	reader  *counterWindow
}

// countWindowWidth is the width of the windows of the controls that say a count, in dp: the narrowest window of the phone.
const countWindowWidth = 360

// newCountWindow makes the window of a control of a count of first in English, countWindowWidth dp wide, in a theme that moves what it moves
// or, where reduced says so, that moves nothing; where quiet is set the desktop asks for less motion.
func newCountWindow(t *testing.T, c countedControl, first int, reduced, quiet bool) *countWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, reduced, 1))
	env.Reg.CollectText = true
	w := &countWindow{env: env, n: ui.NewSignal(first), words: ui.NewSignal("en")}
	say := func() string { return countLabels[w.words.Get()](w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ui.Row().Children(func() { c.make(k, say, w.n.Get, func() { w.pressed++ }) })
		})
	}, countWindowWidth, 120, motionOptions(quiet))
	w.reader = &counterWindow{tester: w.tester, window: primBrightness(w.tester.Image(), 4, 4)}
	return w
}

// control is the node of the control that says the count, as the census reads it after a frame, and the texts that are drawn inside it from
// the left to the right: its name, and the pieces of the line that it says.
func (w *countWindow) control(t *testing.T) (*Node, []string) {
	t.Helper()
	nodes := w.env.Reg.Snapshot(w.tester.Frame)
	var control *Node
	for _, n := range nodes {
		if n.Role == RoleButton && n.Visible() && n.Name != "Options" {
			control = n
		}
	}
	if control == nil {
		t.Fatalf("the window has no control that says the count: %v", nodes)
	}
	var pieces []*Node
	for _, n := range nodes {
		if n.Role == RoleText && n.Visible() && n.Inside(control) {
			pieces = append(pieces, n)
		}
	}
	slices.SortFunc(pieces, func(a, b *Node) int { return int(a.Rect.X*100) - int(b.Rect.X*100) })
	texts := make([]string, len(pieces))
	for i, n := range pieces {
		texts[i] = n.Text
	}
	return control, texts
}

// changes steps the window for the 40 frames that a roll is watched for and says in how many of them what it draws in the region is not what it
// drew in the frame before.
func (w *countWindow) changes(region ui.Rect) int {
	last, changed := w.reader.picture(region), 0
	primSteps(w.tester, 40, func() {
		next := w.reader.picture(region)
		if primDifferences(next, last) != 0 {
			changed++
		}
		last = next
	})
	return changed
}

// whole is the region of whole pixels that the control takes, and a little more to the right where its number may grow a place.
func (w *countWindow) whole(t *testing.T) ui.Rect {
	t.Helper()
	control, _ := w.control(t)
	r := control.Rect
	return ui.Rect{X: float32(math.Floor(float64(r.X))), Y: float32(math.Floor(float64(r.Y))), W: float32(math.Ceil(float64(r.W))) + 1, H: float32(math.Ceil(float64(r.H))) + 1}
}

// A control whose count goes up rolls the number of its label: it changes in picture over at least six frames and ends on the new label, in place,
// and asks for no frame after, and none before; it is named by the whole label, whatever the roll, the census reads the label whole (as one
// text, or cut in the pieces that a segment makes of it), and pressing it does what it did.
func TestTheCountInTheLabelOfAControlRollsAndTheLabelIsSaidWhole(t *testing.T) {
	for _, c := range countedControls {
		w := newCountWindow(t, c, 3, false, false)
		tester := w.tester
		tester.Advance(time.Second)
		primRests(t, tester, c.name+" at rest")
		if !told(tester, "Plan (3)") {
			t.Fatalf("%s: the window does not say the label whole: %q", c.name, tester.Texts())
		}
		control, pieces := w.control(t)
		if control.Name != "Plan (3)" || !c.saysItWhole(pieces, "Plan (3)") {
			t.Fatalf("%s: the control is named %q and its texts are %q, want the label whole, in the one text of a paragraph or in three pieces: the words, the number and the words", c.name, control.Name, pieces)
		}
		region := w.whole(t)
		layers := tester.Stats().Layers

		w.n.Set(4)
		var names []string
		changed := 0
		last := w.reader.picture(region)
		for range 40 {
			node, texts := w.control(t)
			names = append(names, node.Name, strings.Join(texts, ""))
			if next := w.reader.picture(region); primDifferences(next, last) != 0 {
				changed++
				last = next
			}
		}
		for _, name := range names {
			if name != "Plan (4)" {
				t.Fatalf("%s: the control reads %q while its number rolls, want the whole label of the count that it has", c.name, name)
			}
		}
		if changed < 6 {
			t.Errorf("%s: the number rolled over %d frames, six at the least", c.name, changed)
		}
		if !told(tester, "Plan (4)") || !told(tester, "4") {
			t.Errorf("%s: the window says %q after the number rolled", c.name, tester.Texts())
		}
		primRests(t, tester, c.name+" after the roll")
		if got := tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: the roll made %d layers, and none may be made", c.name, got)
		}

		// Pressing it does what it did, whether or not its number rolls.
		w.n.Set(5)
		primSteps(tester, 3, func() {})
		if err := tester.Click("Plan (5)"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if w.pressed != 1 {
			t.Errorf("%s: the press of the control that rolls was heard %d times, want one", c.name, w.pressed)
		}
	}
}

// Where the label says no number, as a label that says none does, it is a plain label of one text, whatever the count is, and it is a line that
// rolls as soon as it says one: the control that has one gets a line of its own, which has no number to roll from, so the label is in its place
// at once, and a number that goes to none leaves the plain label at once.
func TestAControlWhoseLabelSaysNoNumberHasAPlainLabel(t *testing.T) {
	for _, c := range countedControls {
		w := newCountWindow(t, c, 0, false, false)
		tester := w.tester
		tester.Advance(time.Second)
		if control, pieces := w.control(t); control.Name != "Plan" || !slices.Equal(pieces, []string{"Plan"}) {
			t.Fatalf("%s: for none the control is %q and its pieces are %q, want the plain label", c.name, control.Name, pieces)
		}
		primRests(t, tester, c.name+" with no count")

		w.n.Set(2)
		tester.Frame()
		if control, pieces := w.control(t); control.Name != "Plan (2)" || !c.saysItWhole(pieces, "Plan (2)") {
			t.Fatalf("%s: for two the control is %q and its texts are %q", c.name, control.Name, pieces)
		}
		w.n.Set(3)
		rolled := w.changes(w.whole(t))
		if rolled < 6 {
			t.Errorf("%s: the number rolled over %d frames, six at the least", c.name, rolled)
		}
		primRests(t, tester, c.name+" after the roll")

		w.n.Set(0)
		tester.Frame()
		if control, pieces := w.control(t); control.Name != "Plan" || !slices.Equal(pieces, []string{"Plan"}) {
			t.Fatalf("%s: for none again the control is %q and its pieces are %q, want the plain label", c.name, control.Name, pieces)
		}
		primRests(t, tester, c.name+" with no count again")
	}
}

// Where the theme moves nothing, or the desktop asks for less motion, the number of the label is the new one in the frame that it changes in,
// to the pixel, and the window asks for nothing and makes no layer.
func TestTheCountInTheLabelOfAControlIsInPlaceAtOnceWhereNothingMoves(t *testing.T) {
	for _, c := range countedControls {
		after := newCountWindow(t, c, 4, false, false)
		region := after.whole(t)
		for name, w := range map[string]*countWindow{
			"a theme that moves nothing":   newCountWindow(t, c, 3, true, false),
			"a desktop that asks for less": newCountWindow(t, c, 3, false, true),
		} {
			tester := w.tester
			tester.Advance(time.Second)
			layers := tester.Stats().Layers
			w.n.Set(4)
			tester.Frame()
			if got := primDifferences(w.reader.picture(region), after.reader.picture(region)); got != 0 {
				t.Errorf("%s, %s: the first frame of the new number differs from it in %d pixels", c.name, name, got)
			}
			if control, _ := w.control(t); control.Name != "Plan (4)" || !told(tester, "Plan (4)") {
				t.Errorf("%s, %s: the control is named %q, and the window says %q", c.name, name, control.Name, tester.Texts())
			}
			primRests(t, tester, c.name+", "+name)
			if got := tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s, %s: %d layers were made", c.name, name, got)
			}
		}
		// The control: where things move, the first frame of the change is not yet the new number.
		w := newCountWindow(t, c, 3, false, false)
		w.tester.Advance(time.Second)
		w.n.Set(4)
		w.tester.Frame()
		if got := primDifferences(w.reader.picture(region), after.reader.picture(region)); got == 0 {
			t.Errorf("%s: the number is the new one in the first frame of its change, where it rolls", c.name)
		}
	}
}

// A label that is said in another language, as the application switches, is made again without a roll that does not end: a label with a number
// in it keeps its line, and its words change; a label that says no number is a plain one, and goes back to a line that has the number in its
// place, whether the switch is at rest or in the middle of a roll.
func TestALanguageSwitchRebuildsTheLabelOfACountedControlWithoutAStuckRoll(t *testing.T) {
	for _, c := range countedControls {
		w := newCountWindow(t, c, 3, false, false)
		tester := w.tester
		tester.Advance(time.Second)

		// At rest the words change and nothing rolls: the count is the same.
		w.words.Set("zh")
		tester.Frame()
		if control, pieces := w.control(t); control.Name != "计划（3）" || strings.Join(pieces, "") != "计划（3）" {
			t.Fatalf("%s: in Chinese the control is %q and its pieces are %q", c.name, control.Name, pieces)
		}
		primRests(t, tester, c.name+" in Chinese")

		// In the middle of a roll the line that has the number goes on rolling in the other language, and ends.
		w.n.Set(4)
		primSteps(tester, 4, func() {})
		w.words.Set("en")
		primSteps(tester, 60, func() {})
		if control, pieces := w.control(t); control.Name != "Plan (4)" || strings.Join(pieces, "") != "Plan (4)" {
			t.Fatalf("%s: after the switch in the middle of a roll the control is %q and its pieces are %q", c.name, control.Name, pieces)
		}
		primRests(t, tester, c.name+" after a switch in a roll")

		// In the middle of a roll, to a label that says no number: the line goes, with its roll, and the plain label is there at once.
		w.n.Set(5)
		primSteps(tester, 4, func() {})
		w.words.Set("words")
		tester.Frame()
		if control, pieces := w.control(t); control.Name != "Plan, a few changes" || !slices.Equal(pieces, []string{"Plan, a few changes"}) {
			t.Fatalf("%s: in a label that says no number the control is %q and its pieces are %q", c.name, control.Name, pieces)
		}
		primSteps(tester, 3, func() {})
		primRests(t, tester, c.name+" after the roll was left")

		// And back: the line is made for the number that is now, which it shows in its place, and nothing rolls.
		w.words.Set("en")
		tester.Frame()
		if control, pieces := w.control(t); control.Name != "Plan (5)" || strings.Join(pieces, "") != "Plan (5)" {
			t.Fatalf("%s: back in English the control is %q and its pieces are %q", c.name, control.Name, pieces)
		}
		primSteps(tester, 2, func() {})
		primRests(t, tester, c.name+" back in English")
		if !told(tester, "Plan (5)") {
			t.Errorf("%s: the window says %q", c.name, tester.Texts())
		}
	}
}

// A control that says a count is as wide as its label as the fit of a group measures it, to a fraction of a dp: the number is as wide as its
// places, each as wide as the widest digit, and the words are as wide as they measure; and a number that loses a place takes the room of the
// longer while it rolls, which is at most the widest digit more than the width that the fit has measured, for the time that it rolls.
func TestAControlThatSaysACountIsAsWideAsItsLabelIsMeasured(t *testing.T) {
	for _, c := range countedControls {
		for _, n := range []int{3, 12, 4096} {
			w := newCountWindow(t, c, n, false, false)
			w.tester.Advance(time.Second)
			control, _ := w.control(t)
			k := Ctx{Env: w.env}
			style := Type(LabelLarge)
			counted := k.saidWidth(countLabels["en"](n), func() int { return n }, style, 1)
			plain, _ := k.Measure(countLabels["en"](n), style, 1, 0)
			if tabularAt(style, 1) && math.Abs(float64(counted-plain)) > 1.5 {
				t.Errorf("%s, %d: the label is %.2f dp wide as it is drawn, and %.2f as its text measures", c.name, n, counted, plain)
			}
			var padding float32 = 2 * buttonPadding
			switch c.name {
			case "a segment":
				padding = 2 * segmentFits[0].padding
			case "a chip":
				// 12 dp of padding and the border of 1 dp, at each side; the room of the check mark is nothing while the filter is off.
				padding = 2 * (12 + 1)
			}
			if got := padding + counted; math.Abs(float64(control.Rect.W-got)) > 0.6 {
				t.Errorf("%s, %d: the control is %.2f dp wide, its label and its padding are %.2f", c.name, n, control.Rect.W, got)
			}
		}
	}
	// The places that a number has while it rolls to one that is shorter: one more than it has when it ends.
	for _, c := range countedControls {
		w := newCountWindow(t, c, 100, false, false)
		w.tester.Advance(time.Second)
		before, _ := w.control(t)
		w.n.Set(99)
		var widest, last float32
		primSteps(w.tester, 40, func() {
			control, _ := w.control(t)
			widest, last = max(widest, control.Rect.W), control.Rect.W
		})
		var digit float32
		k := Ctx{Env: w.env}
		for d := '0'; d <= '9'; d++ {
			w, _ := k.shape(string(d), digitAttrs(Type(LabelLarge), 1), 0)
			digit = max(digit, w)
		}
		if widest > before.Rect.W+0.01 || before.Rect.W-last < digit-1 || before.Rect.W-last > digit+1 {
			t.Errorf("%s: from 100 to 99 the control is %.2f dp wide at the most, %.2f at the start and %.2f at the end; a digit is %.2f", c.name, widest, before.Rect.W, last, digit)
		}
		t.Logf("%s: from 100 to 99 the control is %.2f dp wide, %.2f at the end; the widest digit is %.2f dp", c.name, before.Rect.W, last, digit)
	}
}

// A label that has the room for its line is as wide and as high as the plain label is, but for the digits of a font that are not all as
// wide, which the counter sets all as wide (the width is then not compared, and a label that wraps may take a line more). One that has not goes on as many lines as it needs
// where the control wraps (a button, a chip), and is then as high as the plain label is: it is one paragraph, which breaks where the plain label
// does (TestACountedLabelHasAsManyLinesAsThePlainLabel holds it to that at every width); and it is cut where the control does not wrap (a
// segment), whose pieces are cut one by one. It is no wider than the room, as the plain one is.
func TestACountedLabelIsInTheRoomThatAPlainLabelHas(t *testing.T) {
	long := func(n int) string { return fmt.Sprintf("Install all the tools that are missing (%d)", n) }
	for _, c := range countedControls {
		for _, room := range []struct {
			width float32
			fits  bool
		}{{480, true}, {200, false}} {
			heights, widths := map[bool]float32{}, map[bool]float32{}
			for _, count := range []bool{false, true} {
				loadTestIcons(t)
				env := NewEnv(NewTheme(testSeed, false, false, 1))
				env.Reg.CollectText = true
				n := ui.NewSignal(12)
				var counts func() int
				if count {
					counts = n.Get
				}
				tester := newTester(t, env, func(k Ctx) {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
						ui.Row().Children(func() {
							switch c.name {
							case "a button":
								Button(k, func() ButtonSpec { return ButtonSpec{ID: "plan", Label: long(n.Get()), Count: counts} })
							case "a chip":
								FilterChip(k, func() ChipSpec { return ChipSpec{ID: "plan", Label: long(n.Get()), Count: counts} })
							default:
								ButtonGroup(k, func() ButtonGroupSpec {
									return ButtonGroupSpec{ID: "tabs", Selected: "plan", Segments: []Segment{{Value: "plan", Label: long(n.Get()), Count: counts}}}
								})
							}
						})
					})
				}, room.width, 160, motionOptions(false))
				tester.Advance(time.Second)
				box, ok := tester.Find(long(12))
				if !ok {
					t.Fatalf("%s: no control with the label %q: %q", c.name, long(12), tester.Texts())
				}
				heights[count], widths[count] = box.H, box.W
			}
			t.Logf("%s, in a room of %.0f dp: the counted one is %.1f by %.1f dp, the plain one %.1f by %.1f", c.name, room.width-32, widths[true], heights[true], widths[false], heights[false])
			if widths[true] > room.width-32+0.5 {
				t.Errorf("%s: the control that says a count is %.1f dp wide, in a room of %.1f", c.name, widths[true], room.width-32)
			}
			more := heights[true] - heights[false]
			switch {
			case room.fits && (tabularAt(Type(LabelLarge), 1) && math.Abs(float64(widths[true]-widths[false])) > 1.5 || more != 0):
				t.Errorf("%s: with the room the control that says a count is %.1f by %.1f dp, the plain one %.1f by %.1f", c.name, widths[true], heights[true], widths[false], heights[false])
			case !room.fits && c.paragraph && !tabularAt(Type(LabelLarge), 1) && (more < 0 || more > Type(LabelLarge).Line+0.5):
				t.Errorf("%s: without the room the control that says a count is %.1f dp high, the plain one %.1f, more than a line apart", c.name, heights[true], heights[false])
			case !room.fits && c.paragraph && tabularAt(Type(LabelLarge), 1) && (more != 0 || math.Abs(float64(widths[true]-widths[false])) > 0.5):
				t.Errorf("%s: without the room the control that says a count is %.1f by %.1f dp, the plain one %.1f by %.1f, and a label that wraps breaks where the plain label does", c.name, widths[true], heights[true], widths[false], heights[false])
			case !room.fits && !c.paragraph && (more < 0 || more > Type(LabelLarge).Line+0.5):
				t.Errorf("%s: without the room the control that says a count is %.1f dp high, the plain one %.1f", c.name, heights[true], heights[false])
			}
		}
	}
}
