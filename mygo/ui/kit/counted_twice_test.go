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

// A line whose words hold the digits of its count has no count that can be told from them. The name of a source or of a plugin may be `jdk21` or `Node 22`, and the line that says how many
// versions it has is `jdk21 (21)` for twenty-one of them: the counter that sat on the first number that writes the count sat on the digits of the name, and moved to the end of the line when
// the count changed. A line that writes its count more than once is a text, whichever of the controls says it, until the count is one that it writes once (`jdk21 (22)`), where it rolls
// again, with no roll to start from.

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// The number that a text writes for the count is the one that it writes once; where it writes the count in more than one number the words cannot say which is the count, and it has none, whichever
// of the numbers comes first.
func TestALineThatWritesItsCountMoreThanOnceHasNoNumber(t *testing.T) {
	for _, c := range []struct {
		text                  string
		n                     int
		before, number, after string
		ok                    bool
	}{
		// The words hold the digits of the count, and the count is written again: two numbers write it, and none of them is the count.
		{"jdk21 (21)", 21, "", "", "", false},
		{"Node 22 22", 22, "", "", "", false},
		{"Install 22 (22)", 22, "", "", "", false},
		{"jdk21 21", 21, "", "", "", false},
		{"jdk21 (21) · 21", 21, "", "", "", false},
		{"x3 (3)", 3, "", "", "", false},
		{"v1 (1)", 1, "", "", "", false},
		{"节点21（21）", 21, "", "", "", false},
		{"21 个，共 21 个", 21, "", "", "", false},
		// The count is written twice by the sentence itself, as `2 of 2` is, and has none for as long as it is.
		{"2 of 2 ready", 2, "", "", "", false},
		{"21, 21", 21, "", "", "", false},
		{"1,234 of 1,234", 1234, "", "", "", false},
		// The count that the text writes once is the number, wherever it is, and the digits of the words are the words.
		{"jdk21 (3)", 3, "jdk21 (", "3", ")", true},
		{"jdk21 (22)", 22, "jdk21 (", "22", ")", true},
		{"jdk21 (2)", 2, "jdk21 (", "2", ")", true},
		{"jdk21 (1)", 1, "jdk21 (", "1", ")", true},
		{"jdk21 (211)", 211, "jdk21 (", "211", ")", true},
		{"jdk21 (1,234)", 1234, "jdk21 (", "1,234", ")", true},
		{"Install 22 (3)", 3, "Install 22 (", "3", ")", true},
		{"Node 22 23", 23, "Node 22 ", "23", "", true},
		{"jdk21 3", 3, "jdk21 ", "3", "", true},
		{"节点21（3）", 3, "节点21（", "3", "）", true},
		{"007 (7)", 7, "007 (", "7", ")", true},
		{"2 of 3 ready", 2, "", "2", " of 3 ready", true},
		{"2 of 3 ready", 3, "2 of ", "3", " ready", true},
		{"1,234 of 5", 5, "1,234 of ", "5", "", true},
		{"1,234 of 5", 1234, "", "1,234", " of 5", true},
		// A version is no number that writes the count, so it is no second one: the digits of `22.21.0` go on.
		{"nodejs 22.21.0 (22)", 22, "nodejs 22.21.0 (", "22", ")", true},
		{"22 · nodejs 22.21.0", 22, "", "22", " · nodejs 22.21.0", true},
		// No number writes the count: the words hold digits that are not it.
		{"jdk21 (21)", 3, "jdk21 (21)", "", "", false},
		{"jdk21 (21)", 2, "jdk21 (21)", "", "", false},
		{"jdk21 (21)", 1, "jdk21 (21)", "", "", false},
		{"Node 22 22", 2, "Node 22 22", "", "", false},
		{"jdk21 (21)", -1, "jdk21 (21)", "", "", false},
	} {
		want := func(before, number, after string, ok bool) string {
			return fmt.Sprintf("%q, %q, %q, %v", before, number, after, ok)
		}
		wantText := want(c.before, c.number, c.after, c.ok)
		if !c.ok {
			wantText = want(c.text, "", "", false)
		}
		for name, find := range map[string]func() (string, string, string, bool){
			"SplitNumber":                func() (string, string, string, bool) { return SplitNumber(c.text, c.n) },
			"the first number of a line": func() (string, string, string, bool) { return splitNumberBy(c.text, c.n, firstNumber) },
		} {
			if before, number, after, ok := find(); want(before, number, after, ok) != wantText {
				t.Errorf("%s(%q, %d) = %s; want %s", name, c.text, c.n, want(before, number, after, ok), wantText)
			}
		}
		before, after, ok := SplitAtNumber(c.text, c.n)
		wantBefore, wantAfter := c.before, c.after
		if !c.ok {
			wantBefore, wantAfter = c.text, ""
		}
		if before != wantBefore || after != wantAfter || ok != c.ok {
			t.Errorf("SplitAtNumber(%q, %d) = %q, %q, %v; want %q, %q, %v", c.text, c.n, before, after, ok, wantBefore, wantAfter, c.ok)
		}
	}
}

// A name that holds digits makes a line with no number for the one count that is those digits, and for no other: of a count from none to three hundred, `jdk21 (n)` says its number for every n
// but 21, at the end, and `Node 22 n` for every n but 22.
func TestTheNameOfALineHoldsTheDigitsOfItsCountAtOneCountOnly(t *testing.T) {
	for _, c := range []struct {
		say   func(n int) string
		twice int
	}{
		{func(n int) string { return fmt.Sprintf("jdk21 (%d)", n) }, 21},
		{func(n int) string { return fmt.Sprintf("Node 22 %d", n) }, 22},
		{func(n int) string { return fmt.Sprintf("%d · jdk21", n) }, 21},
	} {
		for n := range 300 {
			line := c.say(n)
			before, number, after, ok := SplitNumber(line, n)
			if n == c.twice {
				if ok {
					t.Errorf("%q for %d has the number %q, and the count is written twice in it", line, n, number)
				}
				continue
			}
			if !ok || before+number+after != line || number != fmt.Sprint(n) {
				t.Errorf("%q for %d is cut as %q, %q, %q, %v, want the number %d", line, n, before, number, after, ok, n)
			}
		}
	}
}

// walks are the labels whose words hold digits, as a control says them for a count, and the counts that a walk of the tests takes each through: one at which the line says its number, the count
// at which it writes it twice, and the two after it, at which it says it again.
var walks = []struct {
	// words is the key of the label in countLabels, and name what the label is.
	words, name string
	say         func(n int) string
	// twice is the count at which the line writes it twice, and the others are a count before it, and the two after it.
	twice, before, once, then int
}{
	{"jdk", "a name with digits before the count", countLabels["jdk"], 21, 3, 22, 23},
	{"node", "a name with digits and the count after it", countLabels["node"], 22, 3, 23, 24},
}

// around is the region of whole pixels that r takes, a pixel more at each side, and right dp more to its right, where a number that gains a place grows into.
func around(r ui.Rect, right float32) ui.Rect {
	x, y := math.Floor(float64(r.X))-1, math.Floor(float64(r.Y))-1
	return ui.Rect{X: float32(x), Y: float32(y), W: float32(math.Ceil(float64(r.X+r.W+right)) + 1 - x), H: float32(math.Ceil(float64(r.Y+r.H)) + 1 - y)}
}

// movedIn steps the window for n frames and says in how many of them what it draws in the region is not what it drew in the frame before.
func movedIn(tester *ui.Tester, region ui.Rect, n int) int {
	last, moved := crop(tester.Image(), region), 0
	primSteps(tester, n, func() {
		if img := crop(tester.Image(), region); primDifferences(img, last) != 0 {
			moved++
			last = img
		}
	})
	return moved
}

// saysItsNumber says that the texts that the census reads of a line that says its number are the label cut at it, whitespace and all, with the number as one of them: the words and the number, and
// the words after it where there are some.
func saysItsNumber(pieces []string, label, number string) bool {
	return len(pieces) >= 2 && len(pieces) <= 3 && strings.Join(pieces, "") == label && slices.Contains(pieces, number)
}

// A control that has a count and says a label that writes it twice has a plain label: the one text of the label, which tells no number that rolls, in the frame in which the count is the
// one, and none of the frames that follow moves what it draws. The count that it has before is a line that rolls; the one that it has after is a line that is made new, in its place at once,
// and the next number after it rolls again.
func TestAControlThatSaysACountWhoseLabelWritesItTwiceHasAPlainLabelUntilItWritesItOnce(t *testing.T) {
	for _, c := range countedControls {
		for _, walk := range walks {
			name := c.name + ", " + walk.name
			w := newCountWindow(t, c, walk.before, false, false)
			w.words.Set(walk.words)
			tester := w.tester
			tester.Advance(time.Second)
			layers := tester.Stats().Layers
			counted := func(n int) {
				t.Helper()
				control, pieces := w.control(t)
				if control.Name != walk.say(n) || c.paragraph && !slices.Equal(pieces, []string{walk.say(n)}) || !c.paragraph && !saysItsNumber(pieces, walk.say(n), fmt.Sprint(n)) {
					t.Fatalf("%s, at %d: the control is named %q and its texts are %q, want the label %q whole, in the one text of a paragraph or cut at its number", name, n, control.Name, pieces, walk.say(n))
				}
				if got := countedOf(t, w); c.paragraph && !slices.Equal(got, []string{fmt.Sprint(n)}) {
					t.Errorf("%s, at %d: the census reads the number %q to roll, want %d", name, n, got, n)
				}
			}
			plain := func(n int) {
				t.Helper()
				control, pieces := w.control(t)
				if control.Name != walk.say(n) || !slices.Equal(pieces, []string{walk.say(n)}) {
					t.Fatalf("%s, at %d: the control is named %q and its texts are %q, want the one text of the plain label %q", name, n, control.Name, pieces, walk.say(n))
				}
				if got := countedOf(t, w); slices.ContainsFunc(got, func(s string) bool { return s != "" }) {
					t.Errorf("%s, at %d: the census reads the number %q to roll in a label that says none", name, n, got)
				}
			}
			counted(walk.before)
			primRests(t, tester, name+" before")

			// The count is the one that the words hold: the line is a text at once, and nothing in the picture moves after it.
			w.n.Set(walk.twice)
			tester.Frame()
			plain(walk.twice)
			if got := w.changes(w.whole(t)); got != 0 {
				t.Errorf("%s, at %d: what the control draws moved in %d frames after the plain label was there", name, walk.twice, got)
			}
			primRests(t, tester, fmt.Sprintf("%s at %d", name, walk.twice))

			// The count that the line writes once: the line is made new, and its number is where it is at once, as the first one of a line is.
			w.n.Set(walk.once)
			tester.Frame()
			counted(walk.once)
			if got := w.changes(w.whole(t)); got != 0 {
				t.Errorf("%s, at %d: the number rolled over %d frames from a label that had none, and it is in its place at once", name, walk.once, got)
			}
			primRests(t, tester, fmt.Sprintf("%s at %d", name, walk.once))

			// And the next number of that line rolls, as the number of a line does.
			w.n.Set(walk.then)
			if got := w.changes(w.whole(t)); got < 6 {
				t.Errorf("%s, from %d to %d: the number rolled over %d frames, six at the least", name, walk.once, walk.then, got)
			}
			counted(walk.then)
			primRests(t, tester, fmt.Sprintf("%s at %d", name, walk.then))

			// A number that rolls and goes to the count of the words ends its roll: the plain label is there at once, and nothing is left rolling.
			w.n.Set(walk.then + 1)
			primSteps(tester, 4, func() {})
			w.n.Set(walk.twice)
			tester.Frame()
			plain(walk.twice)
			if got := w.changes(w.whole(t)); got != 0 {
				t.Errorf("%s: what the control drew moved in %d frames after a roll was left for the plain label", name, got)
			}
			primRests(t, tester, name+" after the roll was left")
			if got := tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s: the walk made %d layers", name, got)
			}

			// Pressing the control does what it did, whether it says a number or not.
			if err := tester.Click(walk.say(walk.twice)); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if w.pressed != 1 {
				t.Errorf("%s: the press of the control with the plain label was heard %d times, want one", name, w.pressed)
			}
		}
	}
}

// The chip of a source whose name holds the digits of its count, as the id of a source of a profile of the person may (`jdk21`), is said with the message that the three applications say it
// with, and is a chip with a plain label at that count: the whole label, named so, with no number that rolls; at the others it says its number, as the chip of `nvm` does.
func TestTheChipOfASourceWhoseNameHoldsTheDigitsOfItsCountIsAPlainChipAtThatCount(t *testing.T) {
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		say := func(n int) string { return loc.T("systemSourceChip", i18n.Arguments("name", "jdk21", "count", n)) }
		w := newChipWindow(t, say, 3, chipState{counted: true})
		counts := func() (named string, rolls []string) {
			t.Helper()
			chip, _ := w.chip(t)
			for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
				if n.Role == RoleText && n.Visible() && n.Inside(chip) {
					rolls = append(rolls, n.Counted)
				}
			}
			return chip.Name, rolls
		}
		w.tester.Advance(time.Second)
		for _, step := range []struct {
			n    int
			want string
			roll bool
		}{{3, "3", false}, {21, "", false}, {22, "22", false}, {23, "23", true}, {21, "", false}, {1234, "1,234", false}} {
			w.n.Set(step.n)
			w.tester.Frame()
			chip, _ := w.chip(t)
			moved := movedIn(w.tester, around(chip.Rect, 24), 40)
			named, rolls := counts()
			if named != say(step.n) || !slices.Equal(rolls, []string{step.want}) {
				t.Errorf("%s at %d: the chip is named %q and rolls %q, want %q and the number %q", language, step.n, named, rolls, say(step.n), step.want)
			}
			if step.roll != (moved >= 6) || !step.roll && moved != 0 {
				t.Errorf("%s at %d: the chip moved in %d frames, where it rolls %v", language, step.n, moved, step.roll)
			}
			primRests(t, w.tester, fmt.Sprintf("%s at %d", language, step.n))
		}
	}
}

// The title of an item of a list, the title of a group and a line that Counted makes have no number to roll at the count that their words hold, and say it again as the count goes on, in the
// same way as the label of a control does.
func TestTheTitlesAndLinesWhoseWordsHoldTheDigitsOfTheirCountRollNoNumberAtThatCount(t *testing.T) {
	for _, walk := range walks {
		steps := []struct {
			n    int
			want string
			roll bool
		}{{walk.before, fmt.Sprint(walk.before), false}, {walk.twice, "", false}, {walk.once, fmt.Sprint(walk.once), false}, {walk.then, fmt.Sprint(walk.then), true}, {walk.twice, "", false}}

		item := newItemWindow(t, walk.say, walk.before, itemState{width: 480, counted: true})
		header := newHeaderWindow(t, walk.say, walk.before, headerState{width: 480, counted: true})
		line := newLineWindow(t, walk.say, walk.before, lineOptions{width: 480})
		for _, tester := range []*ui.Tester{item.tester, header.tester, line.tester} {
			tester.Advance(time.Second)
		}
		for _, step := range steps {
			item.n.Set(step.n)
			header.n.Set(step.n)
			line.n.Set(step.n)
			for _, tester := range []*ui.Tester{item.tester, header.tester, line.tester} {
				tester.Frame()
			}
			var regions [3]ui.Rect
			if titles := item.titles(); len(titles) != 1 || titles[0].Text != walk.say(step.n) || titles[0].Counted != step.want {
				t.Errorf("%s, the title of an item at %d: the census reads %q that roll %q, want the one text %q that rolls %q", walk.name, step.n, texts(titles), countedTexts(titles), walk.say(step.n), step.want)
			} else {
				regions[0] = titles[0].Rect
			}
			if marked, _ := header.headings(t); len(marked) != 1 || marked[0].Text != walk.say(step.n) || marked[0].Counted != step.want {
				t.Errorf("%s, the title of a group at %d: the census reads %q that roll %q, want the one heading %q that rolls %q", walk.name, step.n, texts(marked), countedTexts(marked), walk.say(step.n), step.want)
			} else {
				regions[1] = marked[0].Rect
			}
			pieces := line.pieces()
			if step.want == "" && !slices.Equal(texts(pieces), []string{walk.say(step.n)}) || step.want != "" && !saysItsNumber(texts(pieces), walk.say(step.n), step.want) {
				t.Errorf("%s, the line at %d: the census reads %q, want the one text %q where it says no number, and the words and the number %q where it does", walk.name, step.n, texts(pieces), walk.say(step.n), step.want)
			}
			if len(pieces) > 0 {
				right := pieces[len(pieces)-1].Rect
				regions[2] = ui.Rect{X: pieces[0].Rect.X, Y: pieces[0].Rect.Y, W: right.X + right.W - pieces[0].Rect.X, H: pieces[0].Rect.H}
			}
			for i, w := range []struct {
				what   string
				tester *ui.Tester
			}{{"the title of an item", item.tester}, {"the title of a group", header.tester}, {"the line", line.tester}} {
				moved := movedIn(w.tester, around(regions[i], 24), 30)
				if step.roll != (moved >= 6) || !step.roll && moved != 0 {
					t.Errorf("%s, %s at %d: it moved in %d frames, where it rolls %v", walk.name, w.what, step.n, moved, step.roll)
				}
				primRests(t, w.tester, fmt.Sprintf("%s, %s at %d", walk.name, w.what, step.n))
			}
		}
	}
}

// countedTexts are the numbers that the nodes tell that they roll.
func countedTexts(nodes []*Node) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Counted
	}
	return out
}

// A button that has a count is as wide as its label where the label writes the count twice: the width of the text that is drawn as it is measured, which is the width of a plain label, and
// the width that the button is drawn at.
func TestTheWidthOfAButtonWhoseLabelWritesItsCountTwiceIsThatOfAPlainLabel(t *testing.T) {
	for _, walk := range walks {
		for _, c := range wrapControls[:2] {
			label := walk.say(walk.twice)
			w := newWrapWindow(t, c, label, walk.twice, 1, true, wideWindow, 200)
			control, _ := w.control(t)
			spec := ButtonSpec{Label: label, Count: func() int { return walk.twice }}
			if c.name != wrapControls[0].name {
				spec.Icon = "link"
			}
			k := Ctx{Env: w.env}
			counted := ButtonWidth(k, spec)
			spec.Count = nil
			if plain := ButtonWidth(k, spec); counted != plain || counted-control.Rect.W > 0.01 || control.Rect.W-counted > 0.01 {
				t.Errorf("%s, %s: ButtonWidth says %.3f dp with the count and %.3f dp without it, and the button is %.3f dp wide", c.name, walk.name, counted, plain, control.Rect.W)
			}
		}
	}
}
