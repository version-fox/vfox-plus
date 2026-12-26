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

// A text that has a counter in it (the label of a button or of a chip that says a count, the title of an item of a list or of a group that does)
// registers once for the census, as the whole line, as a plain text does; the digits of the counter are no text of the census. Node.Counted tells
// the number that the counter shows, so that a test of a screen can say that a line rolls its number, which it could say of a line made of pieces
// by the text of the number that was one of them.

import (
	"testing"
	"time"
)

// countedOf is the Counted of the texts that the census reads inside the control of the window, which are the one text of the label where the
// control wraps it.
func countedOf(t *testing.T, w *countWindow) []string {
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
	var out []string
	for _, n := range nodes {
		if n.Role == RoleText && n.Visible() && n.Inside(control) {
			out = append(out, n.Counted)
		}
	}
	return out
}

// The label of a button or of a chip tells the number that it rolls where it says one, follows it as it changes, and tells none where it says none
// (a plain label, and the label of a control that has a count and says no number); the label of a segment of a group is made of pieces, and the
// number of it is a text of its own, so that none of its texts rolls a number inside them.
func TestTheCensusTellsTheNumberThatTheLabelOfAControlRollsAndNoneWhereItRollsNothing(t *testing.T) {
	for _, c := range countedControls {
		w := newCountWindow(t, c, 3, false, true)
		w.tester.Advance(time.Second)
		for _, step := range []struct {
			n    int
			want string
		}{{3, "3"}, {12, "12"}, {0, ""}, {7, "7"}} {
			w.n.Set(step.n)
			got := countedOf(t, w)
			switch {
			case !c.paragraph:
				for _, counted := range got {
					if counted != "" {
						t.Errorf("%s: at %d the pieces of the label roll the number %q inside them, and the number is a text of its own", c.name, step.n, counted)
					}
				}
			case len(got) != 1 || got[0] != step.want:
				t.Errorf("%s: at %d the census reads %d texts that roll %q, want the one text that rolls %q", c.name, step.n, len(got), got, step.want)
			}
		}
	}
}

// The number that the label tells is the one that is written in it, with the separators of its groups of digits in the languages that the
// catalogues are in, and the plain label says none, whatever the control has as its count.
func TestTheCensusTellsTheNumberOfTheLabelAsItIsWrittenWithItsSeparators(t *testing.T) {
	for _, c := range wrapControls {
		for _, l := range wrapLabels(t) {
			_, number, _, ok := SplitNumber(l.label, l.n)
			if !ok {
				t.Fatalf("%q does not say the number %d", l.label, l.n)
			}
			counted := newWrapWindow(t, c, l.label, l.n, 1, true, 600, 200)
			plain := newWrapWindow(t, c, l.label, l.n, 1, false, 600, 200)
			// The label of a control that has the count and says a number that is not the count is a plain label.
			other := newWrapWindow(t, c, l.label, l.n+1, 1, true, 600, 200)
			for _, w := range []struct {
				name string
				win  *wrapWindow
				want string
			}{{"counted", counted, number}, {"plain", plain, ""}, {"another number", other, ""}} {
				_, text := w.win.control(t)
				if text.Text != l.label || text.Counted != w.want {
					t.Errorf("%s, %s %q: the text of the %s control is %q and rolls %q, want %q that rolls %q", c.name, l.name, l.label, w.name, text.Text, text.Counted, l.label, w.want)
				}
			}
		}
	}
}

// The title of an item of a list and the title of a group tell the number that they roll, in each language, as the label of a control does, and the
// plain title tells none.
func TestTheCensusTellsTheNumberThatTheTitleOfAnItemOrOfAGroupRolls(t *testing.T) {
	for language := range separatorLanguages {
		say := queued(t, "tasksMoreQueued", language)
		for _, n := range []int{2, 12, 1234, 1234567} {
			_, number, _, ok := SplitNumber(say(n), n)
			if !ok {
				t.Fatalf("%q does not say the number %d", say(n), n)
			}
			for _, counted := range []bool{true, false} {
				want := ""
				if counted {
					want = number
				}
				item := newItemWindow(t, say, n, itemState{width: 800, counted: counted})
				if titles := item.titles(); len(titles) != 1 || titles[0].Counted != want {
					t.Errorf("%s: the title of the item %q (counted %v) is read as %q, want the one text that rolls %q", separatorLanguages[language], say(n), counted, texts(titles), want)
				}
				header := newHeaderWindow(t, say, n, headerState{width: 800, counted: counted})
				if marked, _ := header.headings(t); len(marked) != 1 || marked[0].Counted != want {
					t.Errorf("%s: the title of the group %q (counted %v) is read as %q, want the one heading that rolls %q", separatorLanguages[language], say(n), counted, texts(marked), want)
				}
			}
		}
	}
}
