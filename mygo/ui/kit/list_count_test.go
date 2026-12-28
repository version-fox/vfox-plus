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

// The title of an item of a list that says a number (ListItemSpec.TitleCount) rolls it, and is the text that a plain title is besides: the one
// text of the title for the census, named by the whole title for assistive technology, wrapping at its words where the room ends as the plain
// title does, giving the control at the end of the item the room that it has beside a plain title, and the same picture where it rests, at
// every width of window and size of text that the applications are drawn at. The titles are those of the catalogues, in the languages of the
// applications.

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// itemWindow is a window with an item of a list that has a mark before its title and a chevron after it, as the item of the tasks that are
// queued has.
type itemWindow struct {
	tester *ui.Tester
	env    *Env
	n      *ui.Signal[int]
	say    func() string
	// selected is whether the item is highlighted, which has the colours of its content change.
	selected *ui.Signal[bool]
	// pressed is how many times the item was pressed.
	pressed int
}

type itemState struct {
	// counted gives the title the count (TitleCount), and plain does not.
	counted bool
	// reduced makes the theme move nothing, and quiet has the desktop ask for less motion; dark is the dark theme.
	reduced, quiet, dark bool
	// width is the width of the window in dp, 360 where it is 0, and scale the scale of the text, 1 where it is 0.
	width, scale float32
}

func newItemWindow(t *testing.T, say func(n int) string, first int, o itemState) *itemWindow {
	t.Helper()
	loadTestIcons(t)
	if o.width == 0 {
		o.width = 360
	}
	if o.scale == 0 {
		o.scale = 1
	}
	env := NewEnv(NewTheme(testSeed, o.dark, o.reduced, o.scale))
	env.Reg.CollectText = true
	w := &itemWindow{env: env, n: ui.NewSignal(first), selected: ui.NewSignal(false)}
	w.say = func() string { return say(w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ListItem(k, func() ListItemSpec {
				spec := ListItemSpec{
					ID: "queued-more", Position: PosSingle, Title: w.say(),
					Leading: func(func() Color) {
						ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							Icon(k, "queued", 24, k.Colors().OnSurfaceVariant, 0)
						})
					},
					Trailing: func() { Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
					OnClick:  func() { w.pressed++ },
					Selected: w.selected.Get(),
				}
				if o.counted {
					spec.TitleCount = w.n.Get
				}
				return spec
			})
		})
	}, o.width, 700, motionOptions(o.quiet))
	return w
}

func (w *itemWindow) nodes() []*Node { return w.env.Reg.Snapshot(w.tester.Frame) }

// census is what the census reads of the window after a frame: its nodes, as what the registry gives of each, which the tests compare as they
// are.
func (w *itemWindow) census() []string {
	var out []string
	for _, n := range w.nodes() {
		out = append(out, fmt.Sprintf("%v %q %q heading=%v %v size=%v weight=%v lines=%d", n.Role, n.Text, n.Name, n.Heading, n.Rect, n.Size, n.Weight, n.Lines))
	}
	return out
}

// titles are the texts that the census reads in the window: the one text of the title, and nothing else says a text there.
func (w *itemWindow) titles() []*Node {
	var out []*Node
	for _, n := range w.nodes() {
		if n.Role == RoleText && n.Visible() {
			out = append(out, n)
		}
	}
	return out
}

// read is what assistive technology reads of the texts of the window: the names of its text nodes.
func (w *itemWindow) read() []string {
	var out []string
	for _, a := range w.tester.AccessAll() {
		if a.Role == ui.RoleText {
			out = append(out, a.Name)
		}
	}
	return out
}

// places are the rectangles of what the item holds, by what they are: the item, its title, its mark and its chevron.
func (w *itemWindow) places() map[string]ui.Rect {
	out := map[string]ui.Rect{}
	for _, n := range w.nodes() {
		switch {
		case n.Role == RoleListItem:
			out["item"] = n.Rect
		case n.Role == RoleText:
			out["title"] = n.Rect
		case n.Role == RoleIcon && n.Name == "queued":
			out["mark"] = n.Rect
		case n.Role == RoleIcon && n.Name == "chevronRight":
			out["chevron"] = n.Rect
		}
	}
	return out
}

// queued is the title of the item that says how many tasks are queued, as the applications say it in a language.
func queued(t *testing.T, key string, language int) func(n int) string {
	t.Helper()
	loc := messagesOf(t, separatorLanguages[language])
	return func(n int) string { return said(loc, key, n) }
}

// The title of an item that says a number is the text that a plain title is: the census reads the one text of the whole title, as it reads the
// plain one, and not the pieces that it is drawn in; assistive technology reads the one text, named by the whole title, inside the item, which
// is named by it too; and it rests as the plain title does, to the pixel.
func TestTheTitleOfAnItemThatSaysACountIsTheTextThatAPlainTitleIs(t *testing.T) {
	for language := range separatorLanguages {
		say := queued(t, "tasksMoreQueued", language)
		for _, n := range []int{2, 12, 999, 1000, 1234, 1234567} {
			plain := newItemWindow(t, say, n, itemState{width: 800})
			counted := newItemWindow(t, say, n, itemState{width: 800, counted: true})
			needTabular(t, Ctx{Env: plain.env}, Type(BodyLarge), 1)
			plain.tester.Advance(time.Second)
			counted.tester.Advance(time.Second)
			if got, want := counted.census(), plain.census(); !slices.Equal(got, want) {
				t.Errorf("%s %q: the census reads %q, and of the plain title %q", separatorLanguages[language], say(n), got, want)
			}
			if titles := counted.titles(); len(titles) != 1 || titles[0].Text != say(n) || titles[0].Heading {
				t.Errorf("%s: the census reads %d texts %q, want the one text of %q, which is no title of a group", separatorLanguages[language], len(titles), texts(titles), say(n))
			}
			if got := counted.read(); !slices.Equal(got, []string{say(n)}) {
				t.Errorf("%s: assistive technology reads the texts %q, want the one of %q", separatorLanguages[language], got, say(n))
			}
			if got, want := counted.tester.AccessAll(), plain.tester.AccessAll(); !reflect.DeepEqual(got, want) {
				t.Errorf("%s %q: assistive technology reads %+v, and of the plain title %+v", separatorLanguages[language], say(n), got, want)
			}
			if !told(counted.tester, say(n)) {
				t.Errorf("%s: the window does not tell %q: %q", separatorLanguages[language], say(n), counted.tester.Texts())
			}
			if got := primDifferences(plain.tester.Image(), counted.tester.Image()); got != 0 {
				t.Errorf("%s %q: the title rests in a picture that is not that of the plain title, which %d pixels tell from it", separatorLanguages[language], say(n), got)
			}
			primRests(t, counted.tester, fmt.Sprintf("%s %d", separatorLanguages[language], n))
		}
	}
}

// The title wraps where the plain title wraps, at its words, and the item is as high and as wide, with its mark and its control where they are
// beside the plain title: at the widths that the applications are drawn at down to the narrowest (320 dp), at the larger text of the system,
// and for the titles that the catalogues say and some that have the number in the middle or follow a word that is longer than the room. In
// windows that are narrower the number is a short one: the number of the title is one box, which does not break, and where it is wider than
// the room of the line it is not the digits of the plain title that are broken over lines.
func TestTheTitleOfAnItemThatSaysACountWrapsAndFitsAsThePlainTitleDoes(t *testing.T) {
	type title struct {
		name string
		say  func(n int) string
	}
	var titles []title
	for language := range separatorLanguages {
		for _, key := range countMessages {
			titles = append(titles, title{fmt.Sprintf("%s %s", separatorLanguages[language], key), queued(t, key, language)})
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
		title{"a word longer than the room", func(n int) string { return fmt.Sprintf("Extraordinarilylongnameofaplugin %s", formatted(n)) }},
	)
	windows := []struct {
		width   float32
		numbers []int
	}{
		{800, []int{12, 1234567}}, {360, []int{12, 1234567}}, {320, []int{12, 1234567}}, {280, []int{12}}, {240, []int{12}},
	}
	wrapped, ran := 0, 0
	// Each scale is a test of its own, where the digits of the font are asked for once, and each title is one, which closes its windows as it ends.
	scales := []float32{1, 1.5, 2, 2.25}
	for _, scale := range scales {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularAt(t, Type(BodyLarge), scale)
			ran++
			for _, window := range windows {
				for _, c := range titles {
					for _, n := range window.numbers {
						t.Run(fmt.Sprintf("%s, %v dp, %d", c.name, window.width, n), func(t *testing.T) {
							plain := newItemWindow(t, c.say, n, itemState{width: window.width, scale: scale})
							counted := newItemWindow(t, c.say, n, itemState{width: window.width, scale: scale, counted: true})
							plain.tester.Advance(time.Second)
							counted.tester.Advance(time.Second)
							got, want := counted.places(), plain.places()
							if !reflect.DeepEqual(got, want) {
								t.Errorf("the item is %v, and with the plain title %v", got, want)
							}
							if title := want["title"]; title.H > 1.5*Type(BodyLarge).Line*scale {
								wrapped++
							}
							if diff := primDifferences(plain.tester.Image(), counted.tester.Image()); diff != 0 {
								t.Errorf("%q rests in a picture that is not that of the plain title, which %d pixels tell from it", c.say(n), diff)
							}
							// The control at the end is beside the title, or under it, where the plain title has it, and nothing is over anything.
							if title, chevron := got["title"], got["chevron"]; chevron.W == 0 || title.X+title.W > chevron.X+0.5 && chevron.Y < title.Y+title.H-0.5 {
								t.Errorf("the title %v and the chevron %v are not apart", title, chevron)
							}
						})
					}
				}
			}
		})
	}
	if ran == len(scales) && wrapped < 100 {
		t.Errorf("only %d of the titles wrapped: the test would not see how the title wraps", wrapped)
	}
}

// The number of the title rolls as it changes, in each language, and the title is the text that it was in each frame of the roll: the one
// text of the census, named by the whole title for the count that it has, and the one that assistive technology reads. It moves over at least
// six frames, ends as the plain title does, in place, and asks for nothing after, and no layer is made.
func TestTheNumberInTheTitleOfAnItemRollsAndTheTitleIsSaidWhole(t *testing.T) {
	for language := range separatorLanguages {
		say := queued(t, "tasksMoreQueued", language)
		name := string(separatorLanguages[language])
		w := newItemWindow(t, say, 12, itemState{counted: true, width: 480})
		needTabular(t, Ctx{Env: w.env}, Type(BodyLarge), 1)
		w.tester.Advance(time.Second)
		primRests(t, w.tester, name+" at 12")
		layers := w.tester.Stats().Layers
		from := 12
		for _, to := range []int{1234, 3, 1000, 12} {
			w.n.Set(to)
			moved, last := 0, w.tester.Image()
			for f := range 45 {
				if titles := w.titles(); len(titles) != 1 || titles[0].Text != say(to) {
					t.Fatalf("%s, %d to %d, frame %d: the census reads %q, want the one text of %q", name, from, to, f, texts(titles), say(to))
				}
				if read := w.read(); !slices.Equal(read, []string{say(to)}) {
					t.Fatalf("%s, %d to %d, frame %d: assistive technology reads the texts %q, want the one of %q", name, from, to, f, read, say(to))
				}
				if img := w.tester.Image(); primDifferences(img, last) != 0 {
					moved++
					last = img
				}
			}
			if moved < 6 {
				t.Errorf("%s: from %d to %d the title moved in %d frames, six at the least", name, from, to, moved)
			}
			primRests(t, w.tester, fmt.Sprintf("%s after %d", name, to))
			plain := newItemWindow(t, say, to, itemState{width: 480})
			plain.tester.Advance(time.Second)
			if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
				t.Errorf("%s: after %d the title is not the picture of the plain title, which %d pixels tell from it", name, to, got)
			}
			from = to
		}
		if got := w.tester.Stats().Layers - layers; got != 0 {
			t.Errorf("%s: the rolls made %d layers", name, got)
		}
	}
}

// A title that wraps rolls its number as one that does not: it is the picture of the plain title that wraps where it rests, after a roll that
// makes the number longer and after one that makes it shorter, at the largest text and in the narrowest window, and its words are the
// words of the title in each frame of the roll.
func TestTheNumberInATitleThatWrapsRollsAndTheTitleEndsAsThePlainTitleDoes(t *testing.T) {
	say := queued(t, "tasksMoreQueued", 0)
	w := newItemWindow(t, say, 12, itemState{counted: true, width: 280, scale: 2})
	needTabular(t, Ctx{Env: w.env}, Type(BodyLarge), 2)
	w.tester.Advance(time.Second)
	from := 12
	for _, to := range []int{1234567, 3, 1000, 12} {
		w.n.Set(to)
		moved, last := 0, w.tester.Image()
		for f := range 60 {
			if titles := w.titles(); len(titles) != 1 || titles[0].Text != say(to) {
				t.Fatalf("%d to %d, frame %d: the census reads %q, want the one text of %q", from, to, f, texts(titles), say(to))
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
		plain := newItemWindow(t, say, to, itemState{width: 280, scale: 2})
		plain.tester.Advance(time.Second)
		if got, want := w.places(), plain.places(); !reflect.DeepEqual(got, want) {
			t.Errorf("after %d the item is %v, and with the plain title %v", to, got, want)
		}
		if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
			t.Errorf("after %d the title is not the picture of the plain title, which %d pixels tell from it", to, got)
		}
		from = to
	}
}

// Where the theme moves nothing, or the desktop asks for less motion, the number of the title is the new one in the frame that it changes in:
// that title is the picture of the plain title, and the window asks for nothing and makes no layer.
func TestTheNumberInTheTitleOfAnItemIsInItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	for _, o := range []itemState{{counted: true, reduced: true, width: 480}, {counted: true, quiet: true, width: 480}} {
		for language := range separatorLanguages {
			say := queued(t, "tasksMoreQueued", language)
			name := string(separatorLanguages[language])
			w := newItemWindow(t, say, 12, o)
			needTabular(t, Ctx{Env: w.env}, Type(BodyLarge), 1)
			w.tester.Advance(time.Second)
			layers := w.tester.Stats().Layers
			for _, n := range []int{1234, 999, 1000, 12} {
				w.n.Set(n)
				w.tester.Frame()
				plain := newItemWindow(t, say, n, itemState{width: 480})
				plain.tester.Advance(time.Second)
				if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
					t.Errorf("%s, %+v: the title of %d is not at once the picture of the plain title: %d pixels", name, o, n, got)
				}
				primRests(t, w.tester, fmt.Sprintf("%s %d", name, n))
			}
			if got := w.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s, %+v: %d layers were made", name, o, got)
			}
		}
	}
}

// A title that says no number is the plain title, for a count that gives none (`Nothing is queued`), and one that says it again is the title
// that rolls, with no roll to start from: the item is the same, and the number is in its place at once.
func TestATitleThatSaysNoNumberIsThePlainTitleOfTheItemAndGoesBackToTheCountedOne(t *testing.T) {
	say := func(n int) string {
		if n == 0 {
			return "Nothing is queued"
		}
		return fmt.Sprintf("%d more queued", n)
	}
	w := newItemWindow(t, say, 0, itemState{counted: true})
	w.tester.Advance(time.Second)
	plain := newItemWindow(t, say, 0, itemState{})
	plain.tester.Advance(time.Second)
	if got, want := w.census(), plain.census(); !slices.Equal(got, want) {
		t.Fatalf("for none the census reads %q, and of the plain title %q", got, want)
	}
	if got, want := w.tester.AccessAll(), plain.tester.AccessAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("for none assistive technology reads %+v, and of the plain title %+v", got, want)
	}
	if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
		t.Errorf("for none the title is not the picture of the plain title: %d pixels", got)
	}
	primRests(t, w.tester, "the title for none")

	w.n.Set(3)
	w.tester.Frame()
	if titles := w.titles(); len(titles) != 1 || titles[0].Text != "3 more queued" {
		t.Fatalf("for three the census reads %q", texts(titles))
	}
	w.n.Set(4)
	rolled, last := 0, w.tester.Image()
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

// A press on the title of the item, on its number or on its words, is a press on the item, as one on a plain title is: the paragraph that the
// title is takes none of it, and the item is pressed once.
func TestAPressOnTheTitleOfAnItemThatSaysACountIsAPressOnTheItem(t *testing.T) {
	say := queued(t, "tasksMoreQueued", 0)
	for _, counted := range []bool{false, true} {
		w := newItemWindow(t, say, 12, itemState{counted: counted})
		w.tester.Advance(time.Second)
		titles := w.titles()
		if len(titles) != 1 {
			t.Fatalf("counted %v: the census reads %d texts: %q", counted, len(titles), texts(titles))
		}
		title := titles[0].Rect
		for i, at := range []ui.Point{
			{X: title.X + 4, Y: title.Y + title.H/2},
			{X: title.X + title.W/2, Y: title.Y + title.H/2},
		} {
			w.tester.PressButton(at, 0, 1)
			w.tester.ReleaseButton(at, 0)
			w.tester.Advance(time.Second)
			if w.pressed != i+1 {
				t.Errorf("counted %v: a press at %v of the title %v was heard %d times in all, want %d", counted, at, title, w.pressed, i+1)
			}
		}
	}
}

// A widget that builds the title of an item replaces the title and its count: the item is the one that its widget makes, whatever its
// TitleCount says, and nothing rolls in it that its widget does not roll.
func TestAWidgetThatBuildsTheTitleOfAnItemLeavesItsCountOut(t *testing.T) {
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	n := ui.NewSignal(12)
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ListItem(k, func() ListItemSpec {
				return ListItemSpec{
					ID: "widget", Position: PosSingle, Title: formatted(n.Get()) + " more queued", TitleCount: n.Get,
					TitleWidget: func(foreground func() Color) {
						Label(k, func() string { return formatted(n.Get()) + " more" }, Type(BodyLarge), foreground)
					},
				}
			})
		})
	}, 360, 200, motionOptions(false))
	tester.Advance(time.Second)
	n.Set(1234)
	tester.Frame()
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("a title that a widget builds rolls a number that the widget does not roll")
	}
	var said []string
	for _, node := range env.Reg.Snapshot(tester.Frame) {
		if node.Role == RoleText && node.Visible() {
			said = append(said, node.Text)
		}
	}
	if !slices.Equal(said, []string{"1,234 more"}) {
		t.Errorf("the census reads the texts %q, want the one that the widget draws", said)
	}
	primRests(t, tester, "the item of the widget")
}

// An item whose title starts to say a count, or stops, makes its title anew and nothing else: its mark and the control at its end are not
// made again, which would have the focus that is on the control go, as the item changes the words that it says.
func TestAnItemThatGainsAndLosesTheCountOfItsTitleKeepsItsMarkAndItsControl(t *testing.T) {
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	counted := ui.NewSignal(false)
	n := ui.NewSignal(12)
	leads, trails := 0, 0
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ListItem(k, func() ListItemSpec {
				spec := ListItemSpec{
					ID: "queued-more", Position: PosSingle, Title: formatted(n.Get()) + " more queued",
					Leading:  func(func() Color) { leads++; Icon(k, "queued", 24, k.Colors().OnSurfaceVariant, 0) },
					Trailing: func() { trails++; Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
				}
				if counted.Get() {
					spec.TitleCount = n.Get
				}
				return spec
			})
		})
	}, 360, 200, motionOptions(false))
	tester.Advance(time.Second)
	if leads != 1 || trails != 1 {
		t.Fatalf("the item made its mark %d times and its control %d times, once each", leads, trails)
	}
	for i, want := range []bool{true, false, true} {
		counted.Set(want)
		tester.Advance(time.Second)
		if leads != 1 || trails != 1 {
			t.Errorf("change %d, to a count that is %v: the mark was made %d times and the control %d times, once each", i, want, leads, trails)
		}
		n.Set(n.Peek() + 1)
		tester.Advance(time.Second)
		if titles := (&itemWindow{env: env, tester: tester}).titles(); len(titles) != 1 || titles[0].Text != formatted(n.Peek())+" more queued" {
			t.Errorf("change %d: the census reads %q", i, texts(titles))
		}
	}
}

// The number takes the colours that the words of the title take, in both themes, in an item that is highlighted and in one that is not, and
// in each frame of the change from one to the other: the picture of the counted title is that of the plain title in every frame, so that
// the number is not left in the colour that it was in.
func TestTheNumberOfTheTitleOfAnItemTakesTheColoursOfItsWords(t *testing.T) {
	say := queued(t, "tasksMoreQueued", 0)
	for _, dark := range []bool{false, true} {
		plain := newItemWindow(t, say, 1234, itemState{width: 480, dark: dark})
		counted := newItemWindow(t, say, 1234, itemState{width: 480, dark: dark, counted: true})
		needTabular(t, Ctx{Env: plain.env}, Type(BodyLarge), 1)
		plain.tester.Advance(time.Second)
		counted.tester.Advance(time.Second)
		resting := counted.tester.Image()
		for _, selected := range []bool{true, false, true} {
			plain.selected.Set(selected)
			counted.selected.Set(selected)
			changed := 0
			for f := range 40 {
				plain.tester.Frame()
				counted.tester.Frame()
				if got := primDifferences(plain.tester.Image(), counted.tester.Image()); got != 0 {
					t.Fatalf("dark %v, selected %v, frame %d: the counted title is not the picture of the plain title: %d pixels", dark, selected, f, got)
				}
				if primDifferences(counted.tester.Image(), resting) != 0 {
					changed++
				}
			}
			if changed == 0 {
				t.Errorf("dark %v, selected %v: the item does not change its colours, and the test would not see the number keep its own", dark, selected)
			}
			resting = counted.tester.Image()
			primRests(t, counted.tester, fmt.Sprintf("dark %v, selected %v", dark, selected))
		}
	}
}

// The title follows the language of the window and the size of its text as they change: the words that it says are those of the new language,
// and its picture, at the size that the text has, is that of the plain title, which a window that has the language and the size from the start
// draws.
func TestTheTitleOfAnItemThatSaysACountFollowsTheLanguageAndTheSizeOfTheText(t *testing.T) {
	loc := []func(n int) string{queued(t, "tasksMoreQueued", 0), queued(t, "tasksMoreQueued", 1)}
	language := ui.NewSignal(0)
	say := func(n int) string { return loc[language.Get()](n) }
	w := newItemWindow(t, say, 1234, itemState{counted: true, width: 360})
	needTabular(t, Ctx{Env: w.env}, Type(BodyLarge), 1)
	w.tester.Advance(time.Second)
	for _, step := range []struct {
		language int
		scale    float32
	}{{1, 1}, {1, 2}, {0, 2}, {0, 1.5}, {1, 1}} {
		language.Set(step.language)
		w.env.SetTheme(NewTheme(testSeed, false, false, step.scale))
		w.tester.Advance(time.Second)
		reference := newItemWindow(t, func(n int) string { return loc[step.language](n) }, 1234, itemState{width: 360, scale: step.scale})
		reference.tester.Advance(time.Second)
		if titles := w.titles(); len(titles) != 1 || titles[0].Text != loc[step.language](1234) {
			t.Fatalf("language %d at %v: the census reads %q, want the one text of %q", step.language, step.scale, texts(titles), loc[step.language](1234))
		}
		if got, want := w.places(), reference.places(); !reflect.DeepEqual(got, want) {
			t.Errorf("language %d at %v: the item is %v, and with the plain title %v", step.language, step.scale, got, want)
		}
		if got := primDifferences(w.tester.Image(), reference.tester.Image()); got != 0 {
			t.Errorf("language %d at %v: the title is not the picture of the plain title, which %d pixels tell from it", step.language, step.scale, got)
		}
		primRests(t, w.tester, fmt.Sprintf("language %d at %v", step.language, step.scale))
	}
}
