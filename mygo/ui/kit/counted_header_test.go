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

// The title of a group that says a number (GroupHeader with TitleCount) rolls it, and is the heading that a plain title is besides: of the same
// role and level for assistive technology, named by the whole title, one text for the census that is marked as the title of a group, and the
// same picture where it rests. The titles are those of the catalogues, in the languages of the applications.

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// headerWindow is a window with the title of a group and a button at its end, which stands for what the title leaves the room of.
type headerWindow struct {
	tester *ui.Tester
	env    *Env
	n      *ui.Signal[int]
	say    func() string
}

type headerState struct {
	// counted gives the title the count (TitleCount), and plain does not.
	counted bool
	// reduced makes the theme move nothing, and quiet has the desktop ask for less motion.
	reduced, quiet bool
	// width is the width of the window in dp, 360 where it is 0, and scale the scale of the text, 1 where it is 0.
	width, scale float32
}

func newHeaderWindow(t *testing.T, say func(n int) string, first int, o headerState) *headerWindow {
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
	w := &headerWindow{env: env, n: ui.NewSignal(first)}
	w.say = func() string { return say(w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() {
			var options []GroupOption
			if o.counted {
				options = append(options, TitleCount(w.n.Get))
			}
			GroupHeader(k, w.say, func() {
				Button(k, ButtonSpec{ID: "more", Label: "More", Kind: TextButton, OnClick: func() {}})
			}, options...)
		})
	}, o.width, 400, motionOptions(o.quiet))
	return w
}

// census is what the census reads of the window after a frame: its texts, as what the registry gives of each, which the tests compare as they
// are, and the access tree that assistive technology reads.
func (w *headerWindow) census() []string {
	var out []string
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		out = append(out, fmt.Sprintf("%v %q %q heading=%v %v size=%v weight=%v lines=%d", n.Role, n.Text, n.Name, n.Heading, n.Rect, n.Size, n.Weight, n.Lines))
	}
	return out
}

// headings are the texts of the window that the census marks as the title of a group, and the headings that assistive technology reads.
func (w *headerWindow) headings(t *testing.T) (marked []*Node, read []ui.AccessInfo) {
	t.Helper()
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		if n.Role == RoleText && n.Heading && n.Visible() {
			marked = append(marked, n)
		}
	}
	for _, a := range w.tester.AccessAll() {
		if a.Role == ui.RoleHeading {
			read = append(read, a)
		}
	}
	return marked, read
}

// titleLines are messages of the catalogues that are the titles of a group that says a count: the number at the end of the words, and between
// them.
var titleLines = []string{"noticesGroupNew", "noticesGroupRead", "noticesGroupResolved", "sdkTabVersions"}

// The title of a group that says a number is the heading that a plain title is: the census reads the one text of the whole title, marked as the
// title of a group, as it reads the plain one, and not the pieces that it is drawn in; assistive technology reads the one heading of the
// second level, named by the whole title, and the button at the end of the header; and it rests as the plain title does, to the pixel.
func TestTheTitleOfAGroupThatSaysACountIsTheHeadingThatAPlainTitleIs(t *testing.T) {
	needTabularAt(t, Type(TitleSmall), 1)
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		for _, key := range titleLines {
			for _, n := range []int{2, 12, 999, 1234} {
				say := func(n int) string { return said(loc, key, n) }
				plain := newHeaderWindow(t, say, n, headerState{})
				counted := newHeaderWindow(t, say, n, headerState{counted: true})
				plain.tester.Advance(time.Second)
				counted.tester.Advance(time.Second)
				if got, want := counted.census(), plain.census(); !slices.Equal(got, want) {
					t.Errorf("%s %s %q: the census reads %q, and of the plain title %q", language, key, say(n), got, want)
				}
				marked, read := counted.headings(t)
				if len(marked) != 1 || marked[0].Text != say(n) {
					t.Errorf("%s %s: the census marks %d texts as a title of a group, want the one of %q", language, key, len(marked), say(n))
				}
				if len(read) != 1 || read[0].Name != say(n) || read[0].Level != 2 {
					t.Errorf("%s %s: assistive technology reads the headings %+v, want one of the second level named %q", language, key, read, say(n))
				}
				if got, want := counted.tester.AccessAll(), plain.tester.AccessAll(); !reflect.DeepEqual(got, want) {
					t.Errorf("%s %s %q: assistive technology reads %+v, and of the plain title %+v", language, key, say(n), got, want)
				}
				if got := primDifferences(plain.tester.Image(), counted.tester.Image()); got != 0 {
					t.Errorf("%s %s %q: the title rests in a picture that is not that of the plain title, which %d pixels tell from it", language, key, say(n), got)
				}
			}
		}
	}
}

// The number of the title rolls as it changes, in each language, and the title is the heading that it was in each frame of the roll: named by
// the whole title for the count that it has, marked as a title of a group, of the second level. It moves over at least six frames, ends as
// the plain title does, in place, and asks for nothing after, and no layer is made.
func TestTheNumberInTheTitleOfAGroupRollsAndTheTitleIsSaidWhole(t *testing.T) {
	needTabularAt(t, Type(TitleSmall), 1)
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		say := func(n int) string { return said(loc, "noticesGroupNew", n) }
		w := newHeaderWindow(t, say, 12, headerState{counted: true})
		w.tester.Advance(time.Second)
		primRests(t, w.tester, fmt.Sprintf("%s at 12", language))
		layers := w.tester.Stats().Layers
		from := 12
		for _, to := range []int{1234, 3, 1000, 12} {
			w.n.Set(to)
			moved, last := 0, w.tester.Image()
			for f := range 45 {
				marked, read := w.headings(t)
				if len(marked) != 1 || marked[0].Text != say(to) || len(read) != 1 || read[0].Name != say(to) || read[0].Level != 2 {
					t.Fatalf("%s, %d to %d, frame %d: the census marks %d texts and says %q, assistive technology reads %+v, want one heading named %q", language, from, to, f, len(marked), texts(marked), read, say(to))
				}
				if img := w.tester.Image(); primDifferences(img, last) != 0 {
					moved++
					last = img
				}
			}
			if moved < 6 {
				t.Errorf("%s: from %d to %d the title moved in %d frames, six at the least", language, from, to, moved)
			}
			primRests(t, w.tester, fmt.Sprintf("%s after %d", language, to))
			plain := newHeaderWindow(t, say, to, headerState{})
			plain.tester.Advance(time.Second)
			if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
				t.Errorf("%s: after %d the title is not the picture of the plain title, which %d pixels tell from it", language, to, got)
			}
			from = to
		}
		if got := w.tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: the rolls made %d layers", language, got)
		}
	}
}

// texts are the texts of the nodes.
func texts(nodes []*Node) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Text
	}
	return out
}

// A title that says no number is the plain title, for a count that gives none (`New`, for none), and one that says it again is the title that
// rolls, with no roll to start from: the heading is the same, and the number is in its place at once.
func TestATitleThatSaysNoNumberIsThePlainHeadingAndGoesBackToTheCountedOne(t *testing.T) {
	say := func(n int) string {
		if n == 0 {
			return "New"
		}
		return fmt.Sprintf("New · %d", n)
	}
	w := newHeaderWindow(t, say, 0, headerState{counted: true})
	w.tester.Advance(time.Second)
	plain := newHeaderWindow(t, say, 0, headerState{})
	plain.tester.Advance(time.Second)
	if got, want := w.census(), plain.census(); !slices.Equal(got, want) {
		t.Fatalf("for none the census reads %q, and of the plain title %q", got, want)
	}
	if got, want := w.tester.AccessAll(), plain.tester.AccessAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("for none assistive technology reads %+v, and of the plain title %+v", got, want)
	}
	primRests(t, w.tester, "the title for none")

	w.n.Set(3)
	w.tester.Frame()
	if marked, read := w.headings(t); len(marked) != 1 || marked[0].Text != "New · 3" || len(read) != 1 || read[0].Name != "New · 3" {
		t.Fatalf("for three the census marks %q and assistive technology reads %+v", texts(marked), read)
	}
	w.n.Set(4)
	rolled := 0
	last := w.tester.Image()
	for range 45 {
		w.tester.Frame()
		if img := w.tester.Image(); primDifferences(img, last) != 0 {
			rolled++
			last = img
		}
	}
	if rolled < 6 {
		t.Errorf("the number rolled over %d frames, six at the least", rolled)
	}
	primRests(t, w.tester, "the title for four")

	w.n.Set(0)
	w.tester.Frame()
	if got, want := w.census(), plain.census(); !slices.Equal(got, want) {
		t.Errorf("for none again the census reads %q, and of the plain title %q", got, want)
	}
	primRests(t, w.tester, "the title for none again")
}

// Where the theme moves nothing, or the desktop asks for less motion, the number of the title is the new one in the frame that it changes in:
// that title is the picture of the plain title, and the window asks for nothing and makes no layer.
func TestTheNumberInTheTitleOfAGroupIsInItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	needTabularAt(t, Type(TitleSmall), 1)
	for _, o := range []headerState{{counted: true, reduced: true}, {counted: true, quiet: true}} {
		for _, language := range separatorLanguages {
			loc := messagesOf(t, language)
			say := func(n int) string { return said(loc, "sdkTabVersions", n) }
			w := newHeaderWindow(t, say, 12, o)
			w.tester.Advance(time.Second)
			layers := w.tester.Stats().Layers
			for _, n := range []int{1234, 999, 1000, 12} {
				w.n.Set(n)
				w.tester.Frame()
				plain := newHeaderWindow(t, say, n, headerState{})
				plain.tester.Advance(time.Second)
				if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
					t.Errorf("%s, %+v: the title of %d is not at once the picture of the plain title: %d pixels", language, o, n, got)
				}
				primRests(t, w.tester, fmt.Sprintf("%s %d", language, n))
			}
			if got := w.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s, %+v: %d layers were made", language, o, got)
			}
		}
	}
}

// The title takes the room that the end of the header leaves it, and no more, and the end of the header is where it was: the button at the end
// is at the same place as it is beside a plain title, in a window that has the room for the title and in one that has not, where the title goes
// on a second line.
func TestTheEndOfTheHeaderOfATitleThatSaysACountStaysAtTheEnd(t *testing.T) {
	long := func(n int) string { return fmt.Sprintf("Plugins that are installed and ready to be used (%d)", n) }
	for _, width := range []float32{480, 240, 180} {
		plain := newHeaderWindow(t, long, 1234, headerState{width: width})
		counted := newHeaderWindow(t, long, 1234, headerState{counted: true, width: width})
		plain.tester.Advance(time.Second)
		counted.tester.Advance(time.Second)
		end := func(w *headerWindow) ui.Rect {
			for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
				if n.Role == RoleButton && n.Name == "More" {
					return n.Rect
				}
			}
			t.Fatalf("no button at the end of the header: %q", w.tester.Texts())
			return ui.Rect{}
		}
		if got, want := end(counted), end(plain); got.X+got.W != want.X+want.W {
			t.Errorf("in %v dp the button at the end of the header is %v beside the title that says a count, and %v beside the plain one", width, got, want)
		}
		marked, _ := counted.headings(t)
		if len(marked) != 1 || marked[0].Text != long(1234) {
			t.Errorf("in %v dp the census marks %q as a title of a group", width, texts(marked))
		}
		if len(marked) == 1 && marked[0].Rect.X+marked[0].Rect.W > end(counted).X+0.5 {
			t.Errorf("in %v dp the title is %v, and goes under the button at the end, which is %v", width, marked[0].Rect, end(counted))
		}
		// The title wraps in the windows that have not the room for it, and the test would not see it go under the button where it did not.
		if wrapped := len(marked) == 1 && marked[0].Rect.H > 1.5*Type(TitleSmall).Line; wrapped != (width < 480) {
			t.Errorf("in %v dp the title is %v high, and wraps: %v", width, marked[0].Rect.H, wrapped)
		}
	}
}

// The title wraps where the plain title wraps, at its words, and the header is as high, with the button at its end where it is beside the
// plain title: in the windows that the applications are drawn at, at the larger text of the system, for the titles of the catalogues in both
// languages and for longer ones, the number at their end, at their start and in their middle. In a window that is narrower than the
// narrowest of the applications (320 dp) the number is a short one: it is one box, which does not break, and where it is wider than the room
// of the line it is not the digits of the plain title that are broken over lines; and the room of the title is more than two words of it
// (a title of the Chinese catalogue has a room of 59 dp at 200 % of the text in a window of 180 dp, where the line breaks of a text that has
// its number between brackets are not those of a paragraph with a box in it).
func TestTheTitleOfAGroupThatSaysACountWrapsAsThePlainTitleDoes(t *testing.T) {
	type title struct {
		name string
		say  func(n int) string
	}
	var titles []title
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		for _, key := range titleLines {
			titles = append(titles, title{fmt.Sprintf("%s %s", language, key), func(n int) string { return said(loc, key, n) }})
		}
	}
	titles = append(titles,
		title{"the number at the end", func(n int) string {
			return fmt.Sprintf("Plugins that are installed and ready to be used (%s)", formatted(n))
		}},
		title{"the number at the start", func(n int) string {
			return fmt.Sprintf("%s plugins that are installed and ready to be used", formatted(n))
		}},
		title{"the number in the middle", func(n int) string {
			return fmt.Sprintf("Plugins that are %s installed and ready to be used", formatted(n))
		}},
	)
	windows := []struct {
		width   float32
		numbers []int
	}{
		{800, []int{12, 1234567}}, {360, []int{12, 1234567}}, {320, []int{12, 1234567}}, {240, []int{12}},
	}
	// Each size of the text and each title is a test of its own, so that the windows of its widths and numbers are closed and checked as it ends, and a
	// size at which the digits of the font are not all as wide skips only itself.
	wrapped, ran := 0, 0
	scales := []float32{1, 1.5, 2, 2.25}
	for _, scale := range scales {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularAt(t, Type(TitleSmall), scale)
			ran++
			for _, c := range titles {
				t.Run(c.name, func(t *testing.T) {
					for _, window := range windows {
						for _, n := range window.numbers {
							plain := newHeaderWindow(t, c.say, n, headerState{width: window.width, scale: scale})
							counted := newHeaderWindow(t, c.say, n, headerState{width: window.width, scale: scale, counted: true})
							plain.tester.Advance(time.Second)
							counted.tester.Advance(time.Second)
							got, want := counted.census(), plain.census()
							if !slices.Equal(got, want) {
								t.Errorf("%s, %v dp at %v, %d: the census reads %q, and of the plain title %q", c.name, window.width, scale, n, got, want)
							}
							if marked, _ := plain.headings(t); len(marked) == 1 && marked[0].Rect.H > 1.5*Type(TitleSmall).Line*scale {
								wrapped++
							}
							if diff := primDifferences(plain.tester.Image(), counted.tester.Image()); diff != 0 {
								t.Errorf("%s, %v dp at %v, %d: %q rests in a picture that is not that of the plain title, which %d pixels tell from it", c.name, window.width, scale, n, c.say(n), diff)
							}
						}
					}
				})
			}
		})
	}
	// The count is the whole of the sizes of the text, or it says nothing: a size that the font skipped has not been through.
	if ran == len(scales) && wrapped < 80 {
		t.Errorf("only %d of the titles wrapped: the test would not see how the title wraps", wrapped)
	}
}
