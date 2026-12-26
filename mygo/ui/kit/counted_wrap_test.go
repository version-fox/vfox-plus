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

// A label that says a number that changes (ButtonSpec.Count, ChipSpec.Count) breaks where the plain label that says it whole breaks: the
// control lays its label out as one paragraph with the number in it, so that at every width of the control and every size of the text it goes
// on as many lines as the plain label does, is as wide as it, and has the words that follow the number beside it where the plain label puts
// them. The one thing that it does not do as the text does is break inside its number, which is a box: where the room that the label has is
// less than the number and the characters that touch it (the `(12)` of `Plan (12)`), the two are not held to each other.
//
// The tests hold it to that over labels of the catalogues, in both languages, and over labels of several words on both sides of the number,
// at every width of a control from 64 dp up to the width at which the plain label is on one line (above it nothing wraps), one dp at a time:
// the window is resized and not made again, which is what makes a sweep of every dp cheap enough to run. With the race detector, which makes
// what is drawn many times slower, the sweeps compare at the widths that sweptWidths picks.

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// sweepStride is how many widths apart the widths are that a sweep compares under the race detector where the plain widget does not change its shape.
const sweepStride = 7

// sweptWidths are the widths of a window or of a control, from "from" to "to" and "step" dp apart, at which a sweep compares the counted widget with the
// plain one: all of them, and, with the race detector, which makes what is drawn and measured many times slower (raceDetector), those that changeIndices
// picks. shape is the shape of the plain widget alone at a width, asked of each width once, and only with the detector. It is read in a window of its own and not
// in the plain window that is compared, so that the two windows of a comparison are resized to the same widths in the same order.
func sweptWidths[S comparable](from, to, step int, shape func(width int) S) []int {
	var widths []int
	for width := from; width <= to; width += step {
		widths = append(widths, width)
	}
	if !raceDetector {
		return widths
	}
	shapes := make([]S, len(widths))
	for i, width := range widths {
		shapes[i] = shape(width)
	}
	var kept []int
	for _, i := range changeIndices(shapes) {
		kept = append(kept, widths[i])
	}
	return kept
}

// changeIndices are the widths that are worth comparing, as indices into shapes, the shapes of the plain widget at the widths of a sweep in their order: the
// two ends, every sweepStride-th of them, and each at which the shape changes with the one before it and the one after it. The counted widget and the plain
// one are as wide as each other to a hundredth of a dp, so that a break that one of them has and the other does not is at a change of the shape of the plain
// one, or beside it.
func changeIndices[S comparable](shapes []S) []int {
	changes := func(i int) bool { return i > 0 && i < len(shapes) && shapes[i] != shapes[i-1] }
	var kept []int
	for i := range shapes {
		if i%sweepStride == 0 || i == len(shapes)-1 || changes(i-1) || changes(i) || changes(i+1) {
			kept = append(kept, i)
		}
	}
	return kept
}

// The widths that the sweeps compare with the race detector are the ends, every seventh, and each at which the plain widget changes its shape with the one
// before it and the one after it, each once.
func TestTheSweepsCompareEverySeventhWidthAndThoseAroundAChangeOfThePlainShape(t *testing.T) {
	// The shapes of 30 widths: three lines, then two from the eleventh, then one from the twenty-fifth.
	shapes := make([]int, 30)
	for i := range shapes {
		switch {
		case i < 10:
			shapes[i] = 3
		case i < 24:
			shapes[i] = 2
		default:
			shapes[i] = 1
		}
	}
	want := []int{0, 7, 9, 10, 11, 14, 21, 23, 24, 25, 28, 29}
	if got := changeIndices(shapes); !slices.Equal(got, want) {
		t.Errorf("the widths are %v, want %v", got, want)
	}
	// Where nothing changes, every seventh width and the two ends; and a shape that changes at the second width or at the last is compared there.
	if got, want := changeIndices(make([]int, 16)), []int{0, 7, 14, 15}; !slices.Equal(got, want) {
		t.Errorf("where nothing changes the widths are %v, want %v", got, want)
	}
	ends := []int{1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 3}
	if got, want := changeIndices(ends), []int{0, 1, 2, 7, 10, 11}; !slices.Equal(got, want) {
		t.Errorf("where the shape changes at the ends the widths are %v, want %v", got, want)
	}
}

// wrapControl is a control that wraps its label, which is made with the count that says its number, or without one for the plain label.
type wrapControl struct {
	name string
	make func(k Ctx, label string, count func() int)
}

// wrapControls are the controls that lay their label out in the room that they have, on as many lines as it needs.
var wrapControls = []wrapControl{
	{"a button", func(k Ctx, label string, count func() int) {
		Button(k, ButtonSpec{ID: "plan", Kind: TonalButton, Label: label, Count: count})
	}},
	// The button of the phone that links the installs that are picked has the icon of a link before its label.
	{"a button with an icon", func(k Ctx, label string, count func() int) {
		Button(k, ButtonSpec{ID: "link", Kind: FilledButton, Icon: "link", Label: label, Count: count})
	}},
	{"a chip", func(k Ctx, label string, count func() int) {
		FilterChip(k, ChipSpec{ID: "plan", Label: label, Count: count})
	}},
}

// wrapLabel is a label that says a number, and the number that it says.
type wrapLabel struct {
	name  string
	label string
	n     int
}

// wrapLabels are labels of the catalogues that controls say a count in, in both languages, with a number of one place and of several, and
// labels of several words before and after their number, which the catalogues do not have yet but a screen may.
func wrapLabels(t testing.TB) []wrapLabel {
	var labels []wrapLabel
	for _, c := range []struct {
		language i18n.SupportedLanguage
		key      string
		n        int
	}{
		{i18n.English, "systemLinkSelected", 1}, {i18n.English, "systemLinkSelected", 12}, {i18n.English, "planOpenPicked", 3},
		{i18n.English, "noticesShowAll", 12}, {i18n.English, "sdkTabVersions", 1234},
		{i18n.SimplifiedChinese, "systemLinkSelected", 12}, {i18n.SimplifiedChinese, "noticesShowAll", 12}, {i18n.SimplifiedChinese, "sdkTabVersions", 1234},
	} {
		labels = append(labels, wrapLabel{fmt.Sprintf("%s %s %d", c.language, c.key, c.n), said(messagesOf(t, c.language), c.key, c.n), c.n})
	}
	return append(labels,
		wrapLabel{"words on both sides", "Install the 12 versions that this project misses", 12},
		wrapLabel{"words, then the number and a bracket", "Install all the tools that are missing (12)", 12},
		wrapLabel{"the number, then words", "12 versions that this project misses", 12},
		wrapLabel{"a thousand among words", "This project misses 1,234 of the tools that it names", 1234},
	)
}

// wrapWindow is the window of a control that says a label in the style of the plain label, or with a count, which is resized as the tests sweep
// the widths of the room.
type wrapWindow struct {
	tester *ui.Tester
	env    *Env
}

func newWrapWindow(t *testing.T, c wrapControl, label string, n int, scale float32, counted bool, width, height float32) *wrapWindow {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, scale))
	env.Reg.CollectText = true
	value := ui.NewSignal(n)
	var count func() int
	if counted {
		count = value.Get
	}
	return &wrapWindow{env: env, tester: newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() {
			ui.Row().Children(func() { c.make(k, label, count) })
		})
	}, width, height, motionOptions(false))}
}

// control is the control of the window as the census reads it after a frame, and its one text, which is the label: the label of a control that
// wraps registers once, whether it says a count or not, and its room is the width of that text.
func (w *wrapWindow) control(t *testing.T) (control, text *Node) {
	t.Helper()
	nodes := w.env.Reg.Snapshot(w.tester.Frame)
	for _, n := range nodes {
		if n.Role == RoleButton && n.Visible() {
			control = n
		}
	}
	if control == nil {
		t.Fatalf("the window has no control: %v", nodes)
	}
	for _, n := range nodes {
		if n.Role == RoleText && n.Visible() && n.Inside(control) {
			if text != nil {
				t.Fatalf("the control has more than one text: %q and %q", text.Text, n.Text)
			}
			text = n
		}
	}
	if text == nil {
		t.Fatalf("the control has no text: %v", nodes)
	}
	return control, text
}

// needTabularWindow skips the test where the digits of the font that a window of the text scale draws in are not all as wide as the widest, in
// which a counted label is a little wider than the plain label by the places of its number, and the two are not held to the same widths.
func needTabularWindow(t *testing.T, scale float32) {
	t.Helper()
	needTabularAt(t, Type(LabelLarge), scale)
}

// numberUnit is the width of the number of a label as it is drawn and of the characters that touch it without whitespace, which is the least room
// that the number has where it does not break: a number is one box, and the bracket that is set against it goes with it.
func (k Ctx) numberUnit(label string, n int, style TextStyle, scale float32) float32 {
	before, number, after, ok := SplitNumber(label, n)
	if !ok {
		return 0
	}
	unit := k.numberWidth(number, style, scale)
	if last, _ := utf8.DecodeLastRuneInString(before); before != "" && !unicode.IsSpace(last) {
		w, _ := k.Measure(string(last), style, scale, 0)
		unit += w
	}
	if first, _ := utf8.DecodeRuneInString(after); after != "" && !unicode.IsSpace(first) {
		w, _ := k.Measure(string(first), style, scale, 0)
		unit += w
	}
	return unit
}

// The widths of a control that a sweep goes over, in dp: from a control that is hardly wider than its padding, up to the width at which the
// plain label is on one line, or to sweepTo where it is not on one line by then.
const (
	sweepFrom = 64
	sweepTo   = 420
	// wideWindow is a window that has the room for any of the labels on a line, which is where the width that a label takes is read.
	wideWindow = 1400
)

// wrapCase is a control that says a label at a size of the text, in the two windows that the tests compare, the counted one and the plain one.
type wrapCase struct {
	control        wrapControl
	label          wrapLabel
	scale          float32
	counted, plain *wrapWindow
	// height is the height of the windows, and unit the room that the number and what touches it need; to is the widest width that is worth a
	// test, at which the plain control is on one line.
	height, unit float32
	to           int
}

// newWrapCase makes the two windows, wide, and reads the width that the plain control takes on a line.
func newWrapCase(t *testing.T, c wrapControl, l wrapLabel, scale, height float32) wrapCase {
	t.Helper()
	w := wrapCase{control: c, label: l, scale: scale, height: height}
	w.counted = newWrapWindow(t, c, l.label, l.n, scale, true, wideWindow, height)
	w.plain = newWrapWindow(t, c, l.label, l.n, scale, false, wideWindow, height)
	natural, _ := w.plain.control(t)
	w.to = min(int(math.Ceil(float64(natural.Rect.W)))+2, sweepTo)
	w.unit = Ctx{Env: w.plain.env}.numberUnit(l.label, l.n, Type(LabelLarge), scale)
	return w
}

// plainAt makes the window of the plain control width dp wide, and reads the control and its text as the census does after a frame.
func (w wrapCase) plainAt(t *testing.T, width int) (control, text *Node) {
	t.Helper()
	w.plain.tester.Resize(float32(width), w.height)
	return w.plain.control(t)
}

// plainShape is what a sweep of the widths of a control sees of the plain label at a width: how high the control is, and whether the label has the room for its
// number, under which the two are not held to each other.
type plainShape struct {
	height float32
	fits   bool
}

// shape is the shape of the plain control at a width of its window (plainAt).
func (w wrapCase) shape(t *testing.T, width int) plainShape {
	t.Helper()
	control, text := w.plainAt(t, width)
	return plainShape{height: control.Rect.H, fits: text.Rect.W >= w.unit}
}

// at makes the two windows width dp wide, and reads the controls and their texts as the census does after a frame.
func (w wrapCase) at(t *testing.T, width int) (counted, countedText, plain, plainText *Node) {
	t.Helper()
	w.counted.tester.Resize(float32(width), w.height)
	w.plain.tester.Resize(float32(width), w.height)
	counted, countedText = w.counted.control(t)
	plain, plainText = w.plain.control(t)
	return counted, countedText, plain, plainText
}

// A counted label goes on as many lines as the plain label does, and is as wide, at every width of the control that has the room for the number:
// the words that follow the number are beside it where the plain label has them beside it, a label of several words wraps at the same word, and
// the label of the button of the phone that links the installs that are picked, which wraps in the narrowest window at the largest text, wraps as
// the plain label does there.
func TestACountedLabelHasAsManyLinesAsThePlainLabelAtEveryWidth(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularWindow(t, scale)
			var compared, wrappedAt int
			for _, c := range wrapControls {
				for _, l := range wrapLabels(t) {
					w := newWrapCase(t, c, l, scale, 600)
					// heights are those of the plain label at the widths of the sweep at which it has the room for its number: of every one of them, which the pass that
					// picks the widths to compare reads with the race detector, and the comparisons read without it. checked counts the widths that are compared.
					var heights []float32
					var differ []string
					checked := 0
					var apart *wrapCase
					widths := sweptWidths(sweepFrom, w.to, 1, func(width int) plainShape {
						if apart == nil {
							other := w
							other.plain = newWrapWindow(t, c, l.label, l.n, scale, false, wideWindow, w.height)
							apart = &other
						}
						shape := apart.shape(t, width)
						if shape.fits {
							heights = append(heights, shape.height)
						}
						return shape
					})
					for _, width := range widths {
						counted, _, plain, text := w.at(t, width)
						// A number is one box, and does not break where the text that says it whole does: where the room is less than the number
						// and what touches it, the two are not held to each other.
						if text.Rect.W < w.unit {
							continue
						}
						checked++
						if !raceDetector {
							heights = append(heights, plain.Rect.H)
						}
						if counted.Rect.H != plain.Rect.H || math.Abs(float64(counted.Rect.W-plain.Rect.W)) > 0.01 {
							differ = append(differ, fmt.Sprintf("%d dp (%.0f by %.0f, and %.0f by %.0f for the plain label)", width, counted.Rect.W, counted.Rect.H, plain.Rect.W, plain.Rect.H))
						}
					}
					if len(differ) > 0 {
						t.Errorf("%s, %s %q at %.0f %%: the counted label is not as the plain label is at %d of %d widths, at the first of them at %s", c.name, l.name, l.label, scale*100, len(differ), checked, differ[0])
					}
					// The sweep sees nothing where the label has the room for its line at each of its widths: it must have gone over a good many at
					// which the plain label has more lines than the least that it has.
					wrapped := 0
					for _, h := range heights {
						if h >= slices.Min(heights)+Type(LabelLarge).Line*scale/2 {
							wrapped++
						}
					}
					if wrapped < 4 {
						t.Errorf("%s, %s %q at %.0f %%: the sweep went over %d widths, %d of them with the label on more lines than its least, and would not see a label that wraps differently", c.name, l.name, l.label, scale*100, len(heights), wrapped)
					}
					compared += checked
					wrappedAt += wrapped
				}
			}
			t.Logf("%d widths of %d controls and %d labels compared, the label on more lines than its least at %d widths of their sweeps", compared, len(wrapControls), len(wrapLabels(t)), wrappedAt)
		})
	}
}

// The counted label breaks where the plain label breaks, and not only in as many lines: the two are the same picture to the pixel at the widths
// at which the plain label goes on another line, and one dp on either side of them, where a break moves from a word to another.
func TestACountedLabelBreaksAtTheWordsThatThePlainLabelBreaksAt(t *testing.T) {
	// The button with an icon is the picture of the plain one in the window of the phone (the last test of the file), where the icon is.
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularWindow(t, scale)
			for _, c := range []wrapControl{wrapControls[0], wrapControls[2]} {
				for _, l := range wrapLabels(t) {
					w := newWrapCase(t, c, l, scale, 400)
					// The widths at which the plain label goes on another line, found as the control is made narrower.
					heights := map[int]float32{}
					for width := sweepFrom; width <= w.to; width++ {
						control, _ := w.plainAt(t, width)
						heights[width] = control.Rect.H
					}
					seen := map[int]bool{}
					var widths []int
					add := func(width int) {
						if width >= sweepFrom && width <= w.to && !seen[width] {
							seen[width] = true
							widths = append(widths, width)
						}
					}
					add(sweepFrom)
					add(w.to)
					for width := sweepFrom + 1; width <= w.to; width++ {
						if heights[width] != heights[width-1] {
							add(width - 1)
							add(width)
							add(width + 1)
						}
					}
					compared := 0
					for _, width := range widths {
						_, _, _, text := w.at(t, width)
						if text.Rect.W < w.unit {
							continue
						}
						compared++
						if got := primDifferences(w.counted.tester.Image(), w.plain.tester.Image()); got != 0 {
							t.Errorf("%s, %s %q at %.0f %%, %d dp wide: the counted label is not the picture of the plain label, which %d pixels tell from it", c.name, l.name, l.label, scale*100, width, got)
							break
						}
					}
					if compared < 3 {
						t.Errorf("%s, %s %q at %.0f %%: the pictures were compared at %d widths, and would not see a break that is moved", c.name, l.name, l.label, scale*100, compared)
					}
				}
			}
		})
	}
}

// A control that has the room for its label on one line is as wide as the plain control is, and its label as wide and as high: the counted label
// does not ask for more room than the text that says it whole, so that what lays out by the width of a label reads the width that is drawn.
func TestACountedLabelAsksForNoMoreRoomThanThePlainLabelDoes(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2, 2.25} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularWindow(t, scale)
			for _, c := range wrapControls {
				for _, l := range wrapLabels(t) {
					w := newWrapCase(t, c, l, scale, 400)
					counted, ct := w.counted.control(t)
					plain, pt := w.plain.control(t)
					if counted.Rect.W != plain.Rect.W || counted.Rect.H != plain.Rect.H || ct.Rect.W != pt.Rect.W || ct.Rect.H != pt.Rect.H {
						t.Errorf("%s, %s %q at %.0f %%: with the room the counted control is %.0f by %.0f dp with a label of %.0f by %.0f, and the plain one %.0f by %.0f with %.0f by %.0f",
							c.name, l.name, l.label, scale*100, counted.Rect.W, counted.Rect.H, ct.Rect.W, ct.Rect.H, plain.Rect.W, plain.Rect.H, pt.Rect.W, pt.Rect.H)
					}
					k := Ctx{Env: w.plain.env}
					if got, want := k.saidWidth(l.label, func() int { return l.n }, Type(LabelLarge), scale), pt.Rect.W; math.Abs(float64(got-want)) > 1 {
						t.Errorf("%s, %s %q at %.0f %%: a label that is laid out by its width is measured %.2f dp wide, and the plain label is drawn %.2f", c.name, l.name, l.label, scale*100, got, want)
					}
				}
			}
		})
	}
}

// The button of the phone that links the installs that are picked, in the narrowest window at the largest text, is 100 dp high: its label,
// which is 193 dp wide, has the 188 dp that the toolbar leaves it, so that it wraps, and the plain label wraps there as well. The label was one
// line before the whitespace between the words and the number was given its room (a label made of pieces had no room for the space before its
// number, and was 7 dp narrower than the text that says it whole): it wraps now because it is as wide as the text, as the plain label is.
func TestTheButtonThatLinksThePickedInstallsWrapsAsThePlainButtonDoesInTheNarrowestWindow(t *testing.T) {
	loc := messagesOf(t, i18n.English)
	c := wrapControls[1]
	// The room of the button: the window of 360 dp, less the margins and the padding of the toolbar (2 * (16 + 12) dp), the button that
	// closes it and the gap of the toolbar (48 dp and 8 dp).
	const room = 360 - 2*(16+12) - 48 - 8
	for _, n := range []int{1, 2, 3, 12} {
		label := said(loc, "systemLinkSelected", n)
		counted := newWrapWindow(t, c, label, n, 2, true, room, 400)
		plain := newWrapWindow(t, c, label, n, 2, false, room, 400)
		needTabular(t, Ctx{Env: plain.env}, Type(LabelLarge), 2)
		cc, ct := counted.control(t)
		pc, pt := plain.control(t)
		if cc.Rect != pc.Rect || ct.Rect != pt.Rect {
			t.Errorf("%q: the counted button is %v with a label of %v, the plain one %v with %v", label, cc.Rect, ct.Rect, pc.Rect, pt.Rect)
		}
		if pc.Rect.H != 100 {
			t.Errorf("%q: the plain button is %.0f dp high in the room of %d dp, which is two lines of the text at 200 %%, and the test is made of that", label, pc.Rect.H, room)
		}
		if got := primDifferences(counted.tester.Image(), plain.tester.Image()); got != 0 {
			t.Errorf("%q: the counted button is not the picture of the plain button, which %d pixels tell from it", label, got)
		}
	}
	// At the normal size of the text the same label is on one line in the same room, in the two.
	label := said(loc, "systemLinkSelected", 12)
	counted := newWrapWindow(t, c, label, 12, 1, true, room, 400)
	plain := newWrapWindow(t, c, label, 12, 1, false, room, 400)
	if cc, _ := counted.control(t); cc.Rect.H != 40 {
		t.Errorf("%q at 100 %%: the counted button is %.0f dp high, want the 40 dp of a line", label, cc.Rect.H)
	}
	if pc, _ := plain.control(t); pc.Rect.H != 40 {
		t.Errorf("%q at 100 %%: the plain button is %.0f dp high, want the 40 dp of a line", label, pc.Rect.H)
	}
}
