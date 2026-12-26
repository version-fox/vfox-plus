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

// The title of a group that stands in a row that a page makes, with controls beside it (InRow): the folded header of the notices that are resolved is a title that says how many
// they are, a note and a button that opens the group, in one row. The title is the title of a group that it is anywhere (the heading of the second level, named by the whole title,
// with the number that it rolls), without the padding of the row of a page and as wide as its words, so that what is beside it stays beside it, and it is the title that a header
// nested in the row with its padding taken off, which is how the page did it before, was.

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rowOfAHeader is a window with a row that has the title of a group, a mark and the button that folds the group, as the page of the notices has for the notices that are
// resolved.
type rowOfAHeader struct {
	tester *ui.Tester
	env    *Env
	n      *ui.Signal[int]
	say    func() string
}

// rowOfAHeaderState says how the row is made: with the option of the kit (inRow), or with a header that is nested in the row with the padding taken off and its growth stopped, as
// the page did; with the count (counted); and in a window of a width and a scale of the text.
type rowOfAHeaderState struct {
	inRow, counted bool
	reduced        bool
	width, scale   float32
}

func newRowOfAHeader(t *testing.T, say func(n int) string, o rowOfAHeaderState) *rowOfAHeader {
	t.Helper()
	loadTestIcons(t)
	if o.width == 0 {
		o.width = 360
	}
	if o.scale == 0 {
		o.scale = 1
	}
	env := NewEnv(NewTheme(testSeed, false, o.reduced, o.scale))
	env.Reg.CollectText = true
	w := &rowOfAHeader{env: env, n: ui.NewSignal(12)}
	w.say = func() string { return say(w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() {
			ui.Row().Style(s.Margin(16, 16, 8, 16), s.Align(s.Center), s.Gap(8)).Children(func() {
				var options []GroupOption
				if o.counted {
					options = append(options, TitleCount(w.n.Get))
				}
				if o.inRow {
					GroupHeader(k, w.say, nil, append(options, InRow())...)
				} else {
					GroupHeader(k, w.say, nil, options...).Style(s.Padding(0), s.Grow(0), s.Shrink(1), s.MinWidth(0))
				}
				Icon(k, "info", 20, k.Colors().OnSurfaceVariant, 0)
				IconButton(k, func() IconButtonSpec {
					return IconButtonSpec{ID: "fold", Icon: "expandMore", Tooltip: "Fold", OnClick: func() {}}
				})
			})
		})
	}, o.width, 400, motionOptions(false))
	return w
}

// census is what the census reads of the window after a frame, as what the registry gives of each node.
func (w *rowOfAHeader) census() []string {
	var out []string
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		out = append(out, fmt.Sprintf("%v %q %q heading=%v %v size=%v weight=%v lines=%d", n.Role, n.Text, n.Name, n.Heading, n.Rect, n.Size, n.Weight, n.Lines))
	}
	return out
}

// places are the rectangles of the title, of the mark beside it and of the button after it.
func (w *rowOfAHeader) places(t *testing.T) (title, mark, button ui.Rect, node *Node) {
	t.Helper()
	found := 0
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		switch {
		case n.Role == RoleText && n.Heading:
			title, node = n.Rect, n
			found++
		case n.Role == RoleIcon && n.Name == "info":
			mark = n.Rect
			found++
		case n.Role == RoleButton:
			button = n.Rect
			found++
		}
	}
	if found != 3 {
		t.Fatalf("the census reads %d of the title, the mark and the button: %q", found, w.tester.Texts())
	}
	return title, mark, button, node
}

// The title that stands in a row is the title that a header nested in the row with its padding taken off was: the same texts, in the same places, with the same names and roles, and the
// same picture, in the languages of the applications, at every size of the window from the narrowest and of the text that the applications are drawn at.
func TestTheTitleOfAGroupInARowIsTheHeaderThatTheRowHadWithItsPaddingTakenOff(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2.25} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularAt(t, Type(TitleSmall), scale)
			for _, language := range separatorLanguages {
				loc := messagesOf(t, language)
				for _, key := range titleLines {
					say := func(n int) string { return said(loc, key, n) }
					for _, counted := range []bool{true, false} {
						nested := newRowOfAHeader(t, say, rowOfAHeaderState{counted: counted, scale: scale, width: 480})
						made := newRowOfAHeader(t, say, rowOfAHeaderState{counted: counted, inRow: true, scale: scale, width: 480})
						for width := float32(200); width <= 480; width += 8 {
							nested.tester.Resize(width, 400)
							made.tester.Resize(width, 400)
							name := fmt.Sprintf("%s %s, counted %v, at %v dp", language, key, counted, width)
							if got, want := made.census(), nested.census(); !slices.Equal(got, want) {
								t.Fatalf("%s: the census reads %q, and with the header nested %q", name, got, want)
							}
							if got, want := made.tester.AccessAll(), nested.tester.AccessAll(); !reflect.DeepEqual(got, want) {
								t.Fatalf("%s: assistive technology reads %+v, and with the header nested %+v", name, got, want)
							}
							if got := primDifferences(made.tester.Image(), nested.tester.Image()); got != 0 {
								t.Fatalf("%s: the row is not the picture of the row with the header nested, which %d pixels tell from it", name, got)
							}
						}
					}
				}
			}
		})
	}
}

// The title has no padding of its own and the room that its words need, and gives way to what is beside it: it starts where the row does, the mark and the button follow it with the
// gap of the row and not at the end of the row, and where the words are longer than the room they go on more lines and the button stays in the window.
func TestTheTitleOfAGroupInARowHasNoPaddingAndTheRoomOfItsWords(t *testing.T) {
	loc := messagesOf(t, "en")
	say := func(n int) string { return said(loc, "noticesGroupResolved", n) }
	for _, scale := range []float32{1, 2.25} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			w := newRowOfAHeader(t, say, rowOfAHeaderState{counted: true, inRow: true, scale: scale, width: 480})
			needTabular(t, Ctx{Env: w.env}, Type(TitleSmall), scale)
			wide := Ctx{Env: w.env}
			words, _ := wide.Measure(say(12), Type(TitleSmall), scale, 0)
			w.tester.Advance(time.Second)
			title, mark, button, node := w.places(t)
			if title.X != 16 {
				t.Errorf("at %v: the title starts at %v dp, where the row does (16 dp): it has padding of its own", scale, title.X)
			}
			if title.W < words-0.5 || title.W > words+0.5 {
				t.Errorf("at %v: the title is %v dp wide, and its words are %v dp: it is not as wide as its words", scale, title.W, words)
			}
			if gap := mark.X - (title.X + title.W); gap < 7.5 || gap > 8.5 {
				t.Errorf("at %v: the mark is %v dp after the title, want the 8 dp of the row: the title grows to the end of the row", scale, gap)
			}
			if got, want := node.Counted, "12"; got != want {
				t.Errorf("at %v: the title rolls the number %q in the census, want %q", scale, got, want)
			}
			if button.X+button.W > 480 {
				t.Errorf("at %v: the button is at %v, past the window", scale, button)
			}
			// Where the room is short the title goes on more lines, and the mark and the button stay in the window and beside it.
			for width := float32(160); width <= 320; width += 16 {
				w.tester.Resize(width, 400)
				title, mark, button, _ = w.places(t)
				if button.X+button.W > width {
					t.Errorf("at %v and %v dp: the button is at %v, past the window: the title did not give way", scale, width, button)
				}
				if mark.X < title.X+title.W-0.5 || mark.X > title.X+title.W+8.5 {
					t.Errorf("at %v and %v dp: the mark is at %v and the title is %v: it is not beside it", scale, width, mark, title)
				}
			}
			line := Type(TitleSmall).Line * scale
			w.tester.Resize(160, 400)
			if title, _, _, _ := w.places(t); title.H < 2*line-0.5 {
				t.Errorf("at %v and 160 dp: the title is %v dp high, one line is %v: it did not go on a second line", scale, title.H, line)
			}
		})
	}
}

// The number in the title that stands in a row rolls as it does in any title of a group: the title is the one text of the census in each frame, with the number that it rolls, and the
// row asks for nothing at rest.
func TestTheNumberInTheTitleOfAGroupInARowRolls(t *testing.T) {
	loc := messagesOf(t, "en")
	say := func(n int) string { return said(loc, "noticesGroupResolved", n) }
	w := newRowOfAHeader(t, say, rowOfAHeaderState{counted: true, inRow: true, width: 480})
	needTabular(t, Ctx{Env: w.env}, Type(TitleSmall), 1)
	w.tester.Advance(time.Second)
	primRests(t, w.tester, "the row at 12")
	from := 12
	for _, to := range []int{1234, 3, 12} {
		w.n.Set(to)
		moved, last := 0, w.tester.Image()
		for f := range 45 {
			_, _, _, node := w.places(t)
			if node.Text != say(to) || node.Counted != formatted(to) {
				t.Fatalf("%d to %d, frame %d: the census reads %q with the number %q, want %q with %q", from, to, f, node.Text, node.Counted, say(to), formatted(to))
			}
			if img := w.tester.Image(); primDifferences(img, last) != 0 {
				moved++
				last = img
			}
		}
		if moved < 6 {
			t.Errorf("from %d to %d the title moved in %d frames, six at the least", from, to, moved)
		}
		primRests(t, w.tester, fmt.Sprintf("after %d", to))
		from = to
	}
}
