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

// The subtitle of an item of a list that says a number (ListItemSpec.SubtitleCount) rolls it as the title does (TitleCount), and is the text that a plain subtitle is
// besides: the one text of the subtitle for the census, with the number that it rolls as its Node.Counted, named by the whole subtitle for assistive technology, wrapping at
// its words and cut at its lines where the room ends as the plain subtitle is, giving the control at the end of the item the room that it has beside a plain subtitle, and the
// same picture where it rests, at every width of window and size of text that the applications are drawn at. The subtitle is that of the row of a group of projects, which
// says how many projects the group holds and then the versions that it keeps (`2 projects · nodejs 22.21.0`), in the languages of the applications.
//
// The subtitle says its count first, and what comes after it has numbers of its own, the digits of which may be those of the count (a count of 22 and the version `22.21.0`,
// a count of 21 and the version `21` of java). Which of the numbers is the count is decided where the text begins (leadingNumber), and where it cannot be decided the subtitle
// is the plain one; both are held here.

import (
	"fmt"
	"image"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// subtitleOf is the subtitle of the row of a group of projects as the applications say it in a language: how many projects the group holds and the versions that it keeps.
func subtitleOf(loc *i18n.Localizations, n int, versions ...string) string {
	text := said(loc, "projectGroupProjects", n)
	if len(versions) > 0 {
		text += " · " + strings.Join(versions, loc.T("listSeparator", nil))
	}
	return text
}

// subtitleWindow is a window with an item of a list that is the row of a group: a mark before its title, the title and the subtitle that says its count, and a chevron after
// them.
type subtitleWindow struct {
	tester *ui.Tester
	env    *Env
	n      *ui.Signal[int]
	say    func() string
	// selected is whether the item is highlighted, which has the colours of its content change.
	selected *ui.Signal[bool]
	// pressed is how many times the item was pressed.
	pressed int
	// needs is how many lines the text of the subtitle needs in the room that it has, and natural how wide it is on one line, as the census read them in the last of the places.
	needs   int
	natural float32
}

type subtitleState struct {
	// counted gives the subtitle the count (SubtitleCount), and plain does not; titled gives the title the count of its own (TitleCount), which says `{n} more queued`.
	counted, titled bool
	// reduced makes the theme move nothing, and quiet has the desktop ask for less motion; dark is the dark theme.
	reduced, quiet, dark bool
	// width and height are the size of the window in dp, 360 by 480 where they are 0, and scale the scale of the text, 1 where it is 0.
	width, height, scale float32
	// lines is the lines that the subtitle is cut at (ListItemSpec.SubtitleLines), none where it is 0, and wrap is ListItemSpec.Wrap.
	lines int
	wrap  bool
}

func newSubtitleWindow(t *testing.T, say func(n int) string, first int, o subtitleState) *subtitleWindow {
	t.Helper()
	loadTestIcons(t)
	if o.width == 0 {
		o.width = 360
	}
	if o.height == 0 {
		o.height = 480
	}
	if o.scale == 0 {
		o.scale = 1
	}
	env := NewEnv(NewTheme(testSeed, o.dark, o.reduced, o.scale))
	env.Reg.CollectText = true
	w := &subtitleWindow{env: env, n: ui.NewSignal(first), selected: ui.NewSignal(false)}
	w.say = func() string { return say(w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ListItem(k, func() ListItemSpec {
				spec := ListItemSpec{
					ID: "group:frontend", Position: PosSingle, Title: "frontend", Subtitle: w.say(), SubtitleLines: o.lines, Wrap: o.wrap,
					Leading: func(func() Color) {
						ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							Icon(k, "group", 24, k.Colors().OnSurfaceVariant, 0)
						})
					},
					Trailing: func() { Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
					OnClick:  func() { w.pressed++ },
					Selected: w.selected.Get(),
				}
				if o.titled {
					spec.Title = fmt.Sprintf("%s more queued", formatted(w.n.Get()))
					spec.TitleCount = w.n.Get
				}
				if o.counted {
					spec.SubtitleCount = w.n.Get
				}
				return spec
			})
		})
	}, o.width, o.height, motionOptions(o.quiet))
	return w
}

func (w *subtitleWindow) nodes() []*Node { return w.env.Reg.Snapshot(w.tester.Frame) }

// census is what the census reads of the window after a frame: its nodes, as what the registry gives of each, which the tests compare as they are, but for the number that
// a text rolls (Node.Counted), which a plain text has not.
func (w *subtitleWindow) census() []string {
	var out []string
	for _, n := range w.nodes() {
		out = append(out, fmt.Sprintf("%v %q %q heading=%v %v size=%v weight=%v lines=%d needs=%d natural=%v", n.Role, n.Text, n.Name, n.Heading, n.Rect, n.Size, n.Weight, n.Lines, n.Needs, n.Natural))
	}
	return out
}

// shown are the texts that the census reads in the window: the one of the title and the one of the subtitle, and nothing else says a text there.
func (w *subtitleWindow) shown() []*Node {
	var out []*Node
	for _, n := range w.nodes() {
		if n.Role == RoleText && n.Visible() {
			out = append(out, n)
		}
	}
	return out
}

// subtitle is the text of the subtitle in the census, which is the second of the texts of the window.
func (w *subtitleWindow) subtitle(t testing.TB) *Node {
	t.Helper()
	shown := w.shown()
	if len(shown) != 2 {
		t.Fatalf("the census reads %d texts %q, want the two of the title and of the subtitle", len(shown), texts(shown))
	}
	return shown[1]
}

// read is what assistive technology reads of the texts of the window: the names of its text nodes.
func (w *subtitleWindow) read() []string {
	var out []string
	for _, a := range w.tester.AccessAll() {
		if a.Role == ui.RoleText {
			out = append(out, a.Name)
		}
	}
	return out
}

// places are the rectangles of what the item holds, by what they are: the item, its title, its subtitle, its mark and its chevron.
func (w *subtitleWindow) places() map[string]ui.Rect {
	out := map[string]ui.Rect{}
	seen := 0
	for _, n := range w.nodes() {
		switch {
		case n.Role == RoleListItem:
			out["item"] = n.Rect
		case n.Role == RoleText:
			out[[]string{"title", "subtitle"}[min(seen, 1)]] = n.Rect
			if seen == 1 {
				w.needs, w.natural = n.Needs, n.Natural
			}
			seen++
		case n.Role == RoleIcon && n.Name == "group":
			out["mark"] = n.Rect
		case n.Role == RoleIcon && n.Name == "chevronRight":
			out["chevron"] = n.Rect
		}
	}
	return out
}

// The groups that the tests give subtitles to, as the applications' groups are: none that keeps a version, and ones that keep one, two and three, among them the versions that
// are written as the count is (`21`, `22.21.0`).
var (
	versionsNone  = []string(nil)
	versionsOne   = []string{"nodejs 22.21.0"}
	versionsTwo   = []string{"nodejs 22.21.0", "java 21.0.8"}
	versionsThree = []string{"golang 1.26.4", "python 3.12.4", "nodejs 22.21.0", "java 21.0.8"}
	versionsJava  = []string{"java 21"}
)

// The subtitle of an item that says a number is the text that a plain subtitle is: the census reads the one text of the whole subtitle, as it reads the plain one, with the
// number that the subtitle rolls as its own; assistive technology reads the one text, named by the whole subtitle, and the item, named by it too; and it rests as the plain
// subtitle does, to the pixel.
func TestTheSubtitleOfAnItemThatSaysACountIsTheTextThatAPlainSubtitleIs(t *testing.T) {
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		for _, versions := range [][]string{versionsNone, versionsOne, versionsTwo, versionsJava} {
			for _, n := range []int{1, 2, 12, 21, 22, 999, 1000, 1234, 1234567} {
				say := func(n int) string { return subtitleOf(loc, n, versions...) }
				name := fmt.Sprintf("%s %q", language, say(n))
				plain := newSubtitleWindow(t, say, n, subtitleState{width: 800, lines: 2})
				counted := newSubtitleWindow(t, say, n, subtitleState{width: 800, lines: 2, counted: true})
				needTabular(t, Ctx{Env: plain.env}, Type(BodyMedium), 1)
				plain.tester.Advance(time.Second)
				counted.tester.Advance(time.Second)
				if got, want := counted.census(), plain.census(); !slices.Equal(got, want) {
					t.Errorf("%s: the census reads %q, and of the plain subtitle %q", name, got, want)
				}
				if shown := counted.shown(); len(shown) != 2 || shown[0].Text != "frontend" || shown[1].Text != say(n) || shown[0].Heading || shown[1].Heading {
					t.Errorf("%s: the census reads the texts %q, want those of the title and of the whole subtitle, which are no title of a group", name, texts(shown))
				}
				if got, want := counted.subtitle(t).Counted, formatted(n); got != want {
					t.Errorf("%s: the subtitle rolls the number %q in the census, want %q", name, got, want)
				}
				if got := plain.subtitle(t).Counted; got != "" {
					t.Errorf("%s: the plain subtitle rolls the number %q in the census", name, got)
				}
				if got := counted.shown()[0].Counted; got != "" {
					t.Errorf("%s: the title of the item rolls the number %q in the census", name, got)
				}
				if got := counted.read(); !slices.Equal(got, []string{"frontend", say(n)}) {
					t.Errorf("%s: assistive technology reads the texts %q, want those of the title and of the subtitle", name, got)
				}
				if got, want := counted.tester.AccessAll(), plain.tester.AccessAll(); !reflect.DeepEqual(got, want) {
					t.Errorf("%s: assistive technology reads %+v, and of the plain subtitle %+v", name, got, want)
				}
				if !told(counted.tester, say(n)) {
					t.Errorf("%s: the window does not tell the subtitle: %q", name, counted.tester.Texts())
				}
				if got := primDifferences(plain.tester.Image(), counted.tester.Image()); got != 0 {
					t.Errorf("%s: the subtitle rests in a picture that is not that of the plain subtitle, which %d pixels tell from it", name, got)
				}
				primRests(t, counted.tester, name)
			}
		}
	}
}

// subtitleCase is a subtitle that the sweeps go over, with the count that it says.
type subtitleCase struct {
	name string
	say  func(n int) string
	n    int
	// through says that a cut of the subtitle at its lines may go through its number: the plain subtitle shows the digits of it that the line has the room for, and the
	// ellipsis after them, where the number that rolls is one box, which is shown whole or not at all. The pictures of such a subtitle are not held where it is cut.
	// (The pictures of a subtitle that is cut at one line are not held where it is cut either, for any number: the ellipsis of a line of a paragraph that has a box in it
	// may come a letter later than that of the plain text, in the room that both have.)
	through bool
}

// subtitleCases are the subtitles that the sweeps of the widths hold to the plain subtitle: those of the groups, in both languages, with the versions that begin as the count
// does, and some that are not those of the catalogues: the number in the middle, and a word that is longer than the room.
func subtitleCases(t *testing.T) []subtitleCase {
	t.Helper()
	en, zh := messagesOf(t, i18n.English), messagesOf(t, i18n.SimplifiedChinese)
	say := func(loc *i18n.Localizations, versions ...string) func(n int) string {
		return func(n int) string { return subtitleOf(loc, n, versions...) }
	}
	return []subtitleCase{
		{"two projects and a version that begins as the count", say(en, versionsOne...), 2, false},
		{"21 projects and the version 21 of java", say(en, versionsJava...), 21, false},
		{"1,234 projects and four versions", say(en, versionsThree...), 1234, false},
		{"a project and no version", say(en), 1, false},
		{"12 projects, in Chinese, and two versions", say(zh, versionsTwo...), 12, false},
		{"the number in the middle", func(n int) string {
			return fmt.Sprintf("Projects that are installed and %s ready · nodejs 22.21.0", formatted(n))
		}, 12, true},
		{"a word longer than the room", func(n int) string {
			return fmt.Sprintf("%s projects · extraordinarilylongnameofaplugin-1.2.3 nodejs 22.21.0", formatted(n))
		}, 22, false},
	}
}

// subtitleSweep is what a sweep of the widths of an item finds of the subtitle that rolls, against the plain subtitle of the same item.
type subtitleSweep struct {
	// differ are the widths at which the item of the counted subtitle is not that of the plain subtitle, in its places or in its picture.
	differ []string
	// heights are the heights that the subtitle of the plain item had over the widths, cut how many times the plain subtitle was cut at its lines, and under and beside the
	// widths at which the control at the end of the item was under the text and beside it: what a sweep that holds anything sees of the plain item.
	heights       map[float32]int
	cut           int
	under, beside int
}

// The widths of an item that a sweep goes over, in dp: from a window narrower than the narrowest that the application opens in (360 dp) up to one in which the subtitles are on
// one line at the largest size of the text.
const (
	subtitleSweepFrom = 240
	subtitleSweepTo   = 480
)

// sweepSubtitle goes over the widths of a window one step of dp at a time, and tells the item of the counted subtitle from the item of the plain one: the window is resized and
// not made again, which is what makes a sweep of every dp cheap enough to run. With the race detector it compares them at the widths that sweptWidths picks, and counts what the
// plain item does at every one.
func sweepSubtitle(t *testing.T, c subtitleCase, o subtitleState, step int) subtitleSweep {
	t.Helper()
	if o.height == 0 {
		o.height = 480
	}
	plainState, countedState := o, o
	plainState.counted, countedState.counted = false, true
	plainState.width, countedState.width = subtitleSweepTo, subtitleSweepTo
	plain := newSubtitleWindow(t, c.say, c.n, plainState)
	counted := newSubtitleWindow(t, c.say, c.n, countedState)
	needTabular(t, Ctx{Env: plain.env}, Type(BodyMedium), max(o.scale, 1))
	found := subtitleSweep{heights: map[float32]int{}}
	// read is what the plain item is at a width, which the sweep counts the first time that it reads it.
	type plainItem struct {
		places     map[string]ui.Rect
		cut, under bool
	}
	seen := map[int]bool{}
	read := func(w *subtitleWindow, width int) plainItem {
		w.tester.Resize(float32(width), o.height)
		item := plainItem{places: w.places()}
		subtitle, chevron := item.places["subtitle"], item.places["chevron"]
		item.cut = o.lines > 1 && w.needs > o.lines || o.lines == 1 && w.natural > subtitle.W+0.5
		item.under = chevron.Y >= subtitle.Y+subtitle.H-0.5
		if seen[width] {
			return item
		}
		seen[width] = true
		found.heights[subtitle.H]++
		if item.cut {
			found.cut++
		}
		if item.under {
			found.under++
		} else {
			found.beside++
		}
		return item
	}
	// The shape of the plain item is how high it and its texts are, whether the subtitle is cut and whether the control is under the text.
	type shape struct {
		item, title, subtitle float32
		cut, under            bool
	}
	var apart *subtitleWindow
	widths := sweptWidths(subtitleSweepFrom, subtitleSweepTo, step, func(width int) shape {
		if apart == nil {
			apart = newSubtitleWindow(t, c.say, c.n, plainState)
		}
		item := read(apart, width)
		return shape{item.places["item"].H, item.places["title"].H, item.places["subtitle"].H, item.cut, item.under}
	})
	for _, width := range widths {
		item := read(plain, width)
		counted.tester.Resize(float32(width), o.height)
		want, got := item.places, counted.places()
		if !reflect.DeepEqual(got, want) {
			found.differ = append(found.differ, fmt.Sprintf("%d dp (the item is %v, and with the plain subtitle %v)", width, got, want))
			continue
		}
		if item.cut && (c.through || o.lines == 1) {
			continue
		}
		if n := primDifferences(plain.tester.Image(), counted.tester.Image()); n != 0 {
			found.differ = append(found.differ, fmt.Sprintf("%d dp (the pictures differ by %d pixels)", width, n))
		}
	}
	return found
}

// report says what a sweep found wrong.
func (f subtitleSweep) report(t *testing.T, what string) {
	t.Helper()
	if len(f.differ) > 0 {
		t.Errorf("%s: the item of the counted subtitle is not that of the plain subtitle at %d widths, the first of them %q", what, len(f.differ), f.differ[:min(3, len(f.differ))])
	}
}

// The subtitle wraps where the plain subtitle wraps, at its words, and is cut where the plain subtitle is, with an ellipsis, so that the item is as high and as wide, and its
// mark and its control are where they are beside the plain subtitle: at every width of window from 240 dp to 480 dp, one dp at a time, at the sizes of the text that the
// applications are drawn at up to the largest (225 %), for the subtitles of the groups in both languages, with versions that are written as the count is, and some that are
// not those of the catalogues. This is the proof that a row that rolls the number of its subtitle is not a line higher or lower than the plain row at any width. The sweeps
// hold that they cross what they are meant to see: widths at which the subtitles go on a line more, at which they are cut, and at which the control goes under the text.
func TestTheSubtitleOfAnItemThatSaysACountWrapsAndFitsAsThePlainSubtitleDoes(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2, 2.25} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			crossed, cut, under, beside := 0, 0, 0, 0
			for _, c := range subtitleCases(t) {
				found := sweepSubtitle(t, c, subtitleState{scale: scale, lines: 2}, 1)
				found.report(t, fmt.Sprintf("%s, at %v, cut at two lines", c.name, scale))
				if len(found.heights) > 1 {
					crossed++
				}
				cut += found.cut
				under += found.under
				beside += found.beside
				for height := range found.heights {
					if limit := Type(BodyMedium).Line*scale*2 + 0.5; height > limit {
						t.Errorf("%s, at %v: a subtitle that is cut at two lines was %v dp high", c.name, scale, height)
					}
				}
			}
			if crossed < 1 || cut < 20 || under < 20 || beside < 20 {
				t.Errorf("at %v the sweeps crossed %d subtitles that go on a line more or less, %d widths at which the subtitle is cut, %d at which the control is under the text and %d at which it is beside it: they would not see how the subtitle wraps", scale, crossed, cut, under, beside)
			}
		})
	}
}

// The same holds for the other limits of the lines that an item sets (one line, three, four, and none), and for an item that moves its control under the text whatever the width
// is (Wrap): the paragraph that the subtitle is is cut as the plain subtitle is cut, and the room of the text is that of the plain text.
func TestTheSubtitleOfAnItemThatSaysACountIsCutAtItsLinesAsThePlainSubtitleIs(t *testing.T) {
	cases := subtitleCases(t)
	for _, o := range []subtitleState{{lines: 1}, {lines: 3}, {lines: 4}, {lines: 0}, {lines: 2, wrap: true}, {lines: 0, wrap: true}} {
		for _, scale := range []float32{1, 2.25} {
			t.Run(fmt.Sprintf("lines %d, wrap %v, at %.0f %%", o.lines, o.wrap, scale*100), func(t *testing.T) {
				o.scale = scale
				crossed, cut := 0, 0
				for _, c := range []subtitleCase{cases[2], cases[4], cases[5], cases[6]} {
					found := sweepSubtitle(t, c, o, 3)
					found.report(t, fmt.Sprintf("%s, at %v, lines %d, wrap %v", c.name, scale, o.lines, o.wrap))
					if len(found.heights) > 1 {
						crossed++
					}
					cut += found.cut
					for height := range found.heights {
						if limit := float32(o.lines); limit > 0 && height > Type(BodyMedium).Line*scale*limit+0.5 {
							t.Errorf("%s, at %v: a subtitle that is cut at %d lines was %v dp high", c.name, scale, o.lines, height)
						}
					}
				}
				if o.lines > 0 && cut < 10 || (o.lines == 0 || o.lines >= 3) && crossed < 1 {
					t.Errorf("at %v, lines %d, wrap %v: the sweeps cut the subtitle at %d widths and crossed %d subtitles that go on a line more or less: they would not see how it is cut", scale, o.lines, o.wrap, cut, crossed)
				}
			})
		}
	}
}

// The number of the subtitle rolls as it changes, in each language, and the subtitle is the text that it was in each frame of the roll: the one text of the census, named by
// the whole subtitle for the count that it has, with the number that it rolls, and the one that assistive technology reads. It moves over at least six frames, ends as the plain
// subtitle does, in place, and asks for nothing after, and no layer is made; and the versions that come after the number, which may be written with its digits, stay as they are.
func TestTheNumberInTheSubtitleOfAnItemRollsAndTheSubtitleIsSaidWhole(t *testing.T) {
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		for _, versions := range [][]string{versionsTwo, versionsJava} {
			say := func(n int) string { return subtitleOf(loc, n, versions...) }
			name := fmt.Sprintf("%s, %q", language, versions)
			w := newSubtitleWindow(t, say, 12, subtitleState{counted: true, width: 640, lines: 2})
			needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), 1)
			w.tester.Advance(time.Second)
			primRests(t, w.tester, name+" at 12")
			layers := w.tester.Stats().Layers
			from := 12
			for _, to := range []int{1234, 3, 21, 1000, 22, 12} {
				w.n.Set(to)
				moved, last := 0, w.tester.Image()
				for f := range 45 {
					shown := w.shown()
					if len(shown) != 2 || shown[1].Text != say(to) {
						t.Fatalf("%s, %d to %d, frame %d: the census reads %q, want the texts of the title and of %q", name, from, to, f, texts(shown), say(to))
					}
					if got, want := shown[1].Counted, formatted(to); got != want {
						t.Fatalf("%s, %d to %d, frame %d: the subtitle rolls the number %q in the census, want %q", name, from, to, f, got, want)
					}
					if read := w.read(); !slices.Equal(read, []string{"frontend", say(to)}) {
						t.Fatalf("%s, %d to %d, frame %d: assistive technology reads the texts %q, want those of the title and of %q", name, from, to, f, read, say(to))
					}
					if img := w.tester.Image(); primDifferences(img, last) != 0 {
						moved++
						last = img
					}
				}
				if moved < 6 {
					t.Errorf("%s: from %d to %d the subtitle moved in %d frames, six at the least", name, from, to, moved)
				}
				primRests(t, w.tester, fmt.Sprintf("%s after %d", name, to))
				plain := newSubtitleWindow(t, say, to, subtitleState{width: 640, lines: 2})
				plain.tester.Advance(time.Second)
				if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
					t.Errorf("%s: after %d the subtitle is not the picture of the plain subtitle, which %d pixels tell from it", name, to, got)
				}
				from = to
			}
			if got := w.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s: the rolls made %d layers", name, got)
			}
		}
	}
}

// A subtitle that wraps rolls its number as one that does not: it is the picture of the plain subtitle that wraps where it rests, after a roll that makes the number longer and
// after one that makes it shorter, at the largest text and in the narrowest window, and its words are the words of the subtitle in each frame of the roll.
func TestTheNumberInASubtitleThatWrapsRollsAndTheSubtitleEndsAsThePlainSubtitleDoes(t *testing.T) {
	loc := messagesOf(t, i18n.English)
	say := func(n int) string { return subtitleOf(loc, n, versionsThree...) }
	for _, o := range []subtitleState{{width: 280, scale: 2, lines: 4}, {width: 320, scale: 2.25, lines: 2}, {width: 240, scale: 1.5}} {
		t.Run(fmt.Sprintf("%v dp at %.0f %%", o.width, o.scale*100), func(t *testing.T) {
			w := newSubtitleWindow(t, say, 12, subtitleState{counted: true, width: o.width, scale: o.scale, lines: o.lines})
			needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), o.scale)
			w.tester.Advance(time.Second)
			from := 12
			for _, to := range []int{1234567, 3, 1000, 12} {
				w.n.Set(to)
				moved, last := 0, w.tester.Image()
				for f := range 60 {
					shown := w.shown()
					if len(shown) != 2 || shown[1].Text != say(to) {
						t.Fatalf("%+v, %d to %d, frame %d: the census reads %q, want the texts of the title and of %q", o, from, to, f, texts(shown), say(to))
					}
					if img := w.tester.Image(); primDifferences(img, last) != 0 {
						moved++
						last = img
					}
				}
				if moved < 6 {
					t.Errorf("%+v: from %d to %d the subtitle moved in %d frames, six at the least", o, from, to, moved)
				}
				primRests(t, w.tester, fmt.Sprintf("%+v after %d", o, to))
				plain := newSubtitleWindow(t, say, to, subtitleState{width: o.width, scale: o.scale, lines: o.lines})
				plain.tester.Advance(time.Second)
				if got, want := w.places(), plain.places(); !reflect.DeepEqual(got, want) {
					t.Errorf("%+v: after %d the item is %v, and with the plain subtitle %v", o, to, got, want)
				}
				if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
					t.Errorf("%+v: after %d the subtitle is not the picture of the plain subtitle, which %d pixels tell from it", o, to, got)
				}
				from = to
			}
		})
	}
}

// Where the theme moves nothing, or the desktop asks for less motion, the number of the subtitle is the new one in the frame that it changes in: that subtitle is the picture of
// the plain subtitle, and the window asks for nothing and makes no layer.
func TestTheNumberInTheSubtitleOfAnItemIsInItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	for _, o := range []subtitleState{{counted: true, reduced: true, width: 640, lines: 2}, {counted: true, quiet: true, width: 640, lines: 2}} {
		for _, language := range separatorLanguages {
			loc := messagesOf(t, language)
			say := func(n int) string { return subtitleOf(loc, n, versionsJava...) }
			name := string(language)
			w := newSubtitleWindow(t, say, 12, o)
			needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), 1)
			w.tester.Advance(time.Second)
			layers := w.tester.Stats().Layers
			for _, n := range []int{1234, 999, 1000, 21, 22, 12} {
				w.n.Set(n)
				w.tester.Frame()
				plain := newSubtitleWindow(t, say, n, subtitleState{width: 640, lines: 2})
				plain.tester.Advance(time.Second)
				if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
					t.Errorf("%s, %+v: the subtitle of %d is not at once the picture of the plain subtitle: %d pixels", name, o, n, got)
				}
				if got, want := w.subtitle(t).Counted, formatted(n); got != want {
					t.Errorf("%s, %+v: the subtitle of %d rolls the number %q in the census, want %q", name, o, n, got, want)
				}
				primRests(t, w.tester, fmt.Sprintf("%s %d", name, n))
			}
			if got := w.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s, %+v: %d layers were made", name, o, got)
			}
		}
	}
}

// numberOfSubtitle is a way that a subtitle says its count together with other numbers, and the number that it rolls for each count that the test gives it: where the count can
// be told from the other numbers it is the number that the subtitle says first, and where it cannot the subtitle is the plain one and rolls none.
type numberOfSubtitle struct {
	name string
	say  func(n int) string
	// counts are the counts that the subtitle says in turn, and numbers what it rolls for each ("" where it is the plain subtitle).
	counts  []int
	numbers []string
}

var numbersOfSubtitles = []numberOfSubtitle{
	// The count first, and a version after it that is written as the count is, or that begins as it does: the count is the number that begins the text, whatever the version says.
	{"the version of nodejs begins as the count", func(n int) string { return fmt.Sprintf("%d projects · nodejs 22.21.0", n) }, []int{2, 22, 21, 22, 2},
		[]string{"2", "22", "21", "22", "2"}},
	{"the version is only the digits of the count", func(n int) string { return fmt.Sprintf("%d projects · 22.21.0", n) }, []int{2, 22, 2},
		[]string{"2", "22", "2"}},
	{"the version of java is the count", func(n int) string { return fmt.Sprintf("%d projects · java 21", n) }, []int{20, 21, 22, 21, 2},
		[]string{"20", "21", "22", "21", "2"}},
	{"the versions are the count twice", func(n int) string { return fmt.Sprintf("%d projects · nodejs 22, java 22, go 22", n) }, []int{21, 22, 21},
		[]string{"21", "22", "21"}},
	{"in Chinese", func(n int) string { return fmt.Sprintf("%d 个项目 · nodejs 22.21.0、java 21", n) }, []int{2, 21, 22, 2},
		[]string{"2", "21", "22", "2"}},
	{"thousands, and a version that is written as them", func(n int) string { return fmt.Sprintf("%s projects · nodejs 1,234", formatted(n)) }, []int{999, 1234, 12},
		[]string{"999", "1,234", "12"}},
	// The count not first: where it is the one number of the text that writes it, it is that one, as for a title; where another number writes it too, which of the two is the
	// count cannot be told, and the subtitle is the plain one.
	{"the count after a word, and a version that is not it", func(n int) string { return fmt.Sprintf("Projects: %d · nodejs 22.21.0", n) }, []int{2, 22, 2},
		[]string{"2", "22", "2"}},
	{"the count after a word, and a version that is written as it", func(n int) string { return fmt.Sprintf("Projects: %d · java 21", n) }, []int{3, 21, 3, 21},
		[]string{"3", "", "3", ""}},
	{"the version first and the count after it", func(n int) string { return fmt.Sprintf("java 21 · %d projects", n) }, []int{3, 21, 22, 21, 3},
		[]string{"3", "", "22", "", "3"}},
	{"the version first, and a count that begins as it", func(n int) string { return fmt.Sprintf("nodejs 22 · %d projects", n) }, []int{2, 22, 2},
		[]string{"2", "", "2"}},
	{"the count after a letter", func(n int) string { return fmt.Sprintf("v%d projects · java 21", n) }, []int{3, 21, 3},
		[]string{"3", "", "3"}},
	{"the count after a bracket, which is not a word", func(n int) string { return fmt.Sprintf("(%d) projects · java 21", n) }, []int{3, 21, 3},
		[]string{"3", "21", "3"}},
	{"the count after a space", func(n int) string { return fmt.Sprintf(" %d projects · java 21", n) }, []int{3, 21, 3},
		[]string{"3", "21", "3"}},
	// A count that the text does not say at all is none, whatever the numbers of the versions are.
	{"a subtitle that says no count", func(n int) string { return "Nothing is kept · nodejs 22.21.0" }, []int{2, 22, 21, 0},
		[]string{"", "", "", ""}},
}

// Which of the numbers of the subtitle is the count is decided as the finder of the kit decides it for a subtitle (leadingNumber), and the subtitle that it cannot be decided of
// is the plain one: the census of the subtitle says the number that rolls (Node.Counted), which is "" where there is none, the picture of every state is that of the plain
// subtitle, and the number is the one that begins the text where there are two of the digits of the count. A count that goes from one that can be decided to one that cannot, and
// back, makes the subtitle the plain one and the counted one again, with no roll to start from and with the mark and the control that it was.
func TestTheNumberOfASubtitleIsTheOneThatBeginsItWhereSeveralAreWrittenAsTheCountIs(t *testing.T) {
	for _, c := range numbersOfSubtitles {
		w := newSubtitleWindow(t, c.say, c.counts[0], subtitleState{counted: true, width: 640, lines: 2})
		needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), 1)
		w.tester.Advance(time.Second)
		for i, n := range c.counts {
			w.n.Set(n)
			w.tester.Advance(time.Second)
			plain := newSubtitleWindow(t, c.say, n, subtitleState{width: 640, lines: 2})
			plain.tester.Advance(time.Second)
			node := w.subtitle(t)
			if node.Text != c.say(n) {
				t.Errorf("%s, count %d: the census reads %q, want the whole subtitle %q", c.name, n, node.Text, c.say(n))
			}
			if node.Counted != c.numbers[i] {
				t.Errorf("%s, count %d (%q): the subtitle rolls the number %q, want %q", c.name, n, c.say(n), node.Counted, c.numbers[i])
			}
			if got, want := w.census(), plain.census(); !slices.Equal(got, want) {
				t.Errorf("%s, count %d: the census reads %q, and of the plain subtitle %q", c.name, n, got, want)
			}
			if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
				t.Errorf("%s, count %d: the subtitle is not the picture of the plain subtitle, which %d pixels tell from it", c.name, n, got)
			}
			primRests(t, w.tester, fmt.Sprintf("%s, count %d", c.name, n))
		}
	}
}

// differencesBeyond is how many pixels of the two pictures, in the rows of the band and from x to its end, are not the same.
func differencesBeyond(a, b *image.RGBA, band ui.Rect, x float32) int {
	n := 0
	for y := int(band.Y); y < int(band.Y+band.H+0.999); y++ {
		for px := int(x); px < int(band.X+band.W+0.999); px++ {
			if a.RGBAAt(px, y) != b.RGBAAt(px, y) {
				n++
			}
		}
	}
	return n
}

// The line of the kind of a subtitle finds its number by the rule of a line that says its count first, whatever holds it: the item guards its subtitle by the same rule, and a
// line that is made of the kind alone, which an item that is made anew may do, finds the number that the item would have rolled, or none where the item would have drawn the plain
// subtitle. The line of the kind of a title is not held to it: it finds the first of the numbers that write the count, as it did.
func TestTheLineOfTheKindOfASubtitleFindsItsNumberByTheRuleOfALineThatSaysItsCountFirst(t *testing.T) {
	loadTestIcons(t)
	for _, c := range numbersOfSubtitles {
		for _, kind := range []lineKind{lineSubtitle, lineText} {
			env := NewEnv(NewTheme(testSeed, false, false, 1))
			env.Reg.CollectText = true
			n := ui.NewSignal(c.counts[0])
			say := func() string { return c.say(n.Get()) }
			tester := newTester(t, env, func(k Ctx) {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
					counted(k, say, n.Get, Type(BodyMedium), func() Color { return k.Colors().OnSurfaceVariant }, 0, kind)
				})
			}, 640, 120, motionOptions(true))
			for i, count := range c.counts {
				n.Set(count)
				tester.Frame()
				found := ""
				for _, node := range env.Reg.Snapshot(tester.Frame) {
					if node.Role == RoleText && node.Visible() {
						found = node.Counted
					}
				}
				want := c.numbers[i]
				if kind == lineText {
					// The line of a title takes the first of the numbers that write the count, where the subtitle cannot tell which of them it is.
					if _, number, _, ok := SplitNumber(c.say(count), count); ok {
						want = number
					} else {
						want = ""
					}
				}
				if found != want {
					t.Errorf("%s, kind %d, count %d (%q): the line rolls the number %q, want %q", c.name, kind, count, c.say(count), found, want)
				}
			}
		}
	}
}

// A number that rolls is the one that the subtitle says first and not the one of a version that is written with the same digits: the number moves as the count does, and what is
// said after it stays as it is, in each frame of the roll. Where the count comes to the digits of the version (`21 projects · java 21`) the version does not roll, and where it
// leaves them it does not either.
func TestTheNumberThatRollsIsNotThatOfAVersionThatIsWrittenAsTheCountIs(t *testing.T) {
	say := func(n int) string { return fmt.Sprintf("%d projects · java 21", n) }
	w := newSubtitleWindow(t, say, 20, subtitleState{counted: true, width: 640, lines: 2})
	k := Ctx{Env: w.env}
	needTabular(t, k, Type(BodyMedium), 1)
	w.tester.Advance(time.Second)
	// The number has two places in each of the rolls, and so the same width: what comes after it is where it is at rest, in each frame, and it is only the number that moves.
	number, _ := k.Measure("22", Type(BodyMedium), 1, 0)
	for _, to := range []int{21, 22, 20, 21} {
		w.n.Set(to)
		var frames []*image.RGBA
		moved, last := 0, w.tester.Image()
		for f := range 45 {
			node := w.subtitle(t)
			if node.Text != say(to) || node.Counted != fmt.Sprint(to) {
				t.Fatalf("to %d, frame %d: the census reads %q with the number %q, want %q with %d", to, f, node.Text, node.Counted, say(to), to)
			}
			img := w.tester.Image()
			frames = append(frames, img)
			if primDifferences(img, last) != 0 {
				moved++
				last = img
			}
		}
		if moved < 6 {
			t.Errorf("to %d the number moved in %d frames, six at the least", to, moved)
		}
		primRests(t, w.tester, fmt.Sprintf("to %d", to))
		resting, band := w.tester.Image(), w.subtitle(t).Rect
		for f, img := range frames {
			if got := differencesBeyond(img, resting, band, band.X+number+2); got != 0 {
				t.Errorf("to %d, frame %d: what the subtitle says after its number is not as it is at rest, which %d pixels tell from it: the version rolled or moved", to, f, got)
				break
			}
		}
		plain := newSubtitleWindow(t, say, to, subtitleState{width: 640, lines: 2})
		plain.tester.Advance(time.Second)
		if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
			t.Errorf("to %d: the subtitle is not the picture of the plain subtitle, which %d pixels tell from it", to, got)
		}
	}
}

// The finder of the number of a line that says its count first, for what the subtitles say: where it begins the text, where it does not and one number of the text writes
// the count, where it does not and several do, and where none does. A version is never taken for a count whatever its digits are, and the finder of the other lines (SplitNumber)
// takes the number that the line writes once, and none where it writes the count in several: a line that is not told apart by where it begins has no count at all.
func TestTheNumberOfALineThatSaysItsCountFirstIsTheOneThatBeginsIt(t *testing.T) {
	for _, c := range []struct {
		text                  string
		n                     int
		before, number, after string
		ok                    bool
	}{
		// The count first, and a version after it that has its digits, whole or in part: the version is a number that goes on, and is none of the count.
		{"2 projects · nodejs 22.21.0", 2, "", "2", " projects · nodejs 22.21.0", true},
		{"22 projects · nodejs 22.21.0", 22, "", "22", " projects · nodejs 22.21.0", true},
		{"22 projects · 22.21.0", 22, "", "22", " projects · 22.21.0", true},
		{"21 projects · nodejs 21.0.8", 21, "", "21", " projects · nodejs 21.0.8", true},
		{"2 个项目 · nodejs 22.21.0、java 21.0.8", 2, "", "2", " 个项目 · nodejs 22.21.0、java 21.0.8", true},
		{"1 project · python 3.12.4", 3, "1 project · python 3.12.4", "", "", false},
		// The count first, and a number after it that is written as it is: it begins the text, so that it is the count.
		{"21 projects · java 21", 21, "", "21", " projects · java 21", true},
		{"2 projects · java 2", 2, "", "2", " projects · java 2", true},
		{"22 projects · nodejs 22, java 22", 22, "", "22", " projects · nodejs 22, java 22", true},
		{"1,234 projects · nodejs 1,234", 1234, "", "1,234", " projects · nodejs 1,234", true},
		{"0 projects · java 0", 0, "", "0", " projects · java 0", true},
		// What stands before the count and is neither a word nor a number leaves it the first of its text.
		{" 21 projects · java 21", 21, " ", "21", " projects · java 21", true},
		{"(21) projects · java 21", 21, "(", "21", ") projects · java 21", true},
		{"· 21 projects · java 21", 21, "· ", "21", " projects · java 21", true},
		{"“21” projects · java 21", 21, "“", "21", "” projects · java 21", true},
		// The count after a word or a number, and the one number that writes it: it is that one, as it is for the title of an item.
		{"Projects: 2 · nodejs 22.21.0", 2, "Projects: ", "2", " · nodejs 22.21.0", true},
		{"nodejs 22.21.0 · 2 projects", 2, "nodejs 22.21.0 · ", "2", " projects", true},
		{"java 21 · 3 projects", 3, "java 21 · ", "3", " projects", true},
		{"nodejs 22 · 2 projects", 2, "nodejs 22 · ", "2", " projects", true},
		// The count after a word or a number, and another number that writes it: which of the two is the count cannot be told, and there is none.
		{"java 21 · 21 projects", 21, "java 21 · 21 projects", "", "", false},
		{"Projects: 21 · java 21", 21, "Projects: 21 · java 21", "", "", false},
		{"nodejs 22 · 22 projects", 22, "nodejs 22 · 22 projects", "", "", false},
		{"v21 projects · java 21", 21, "v21 projects · java 21", "", "", false},
		{"21 个项目，共 21 个", 21, "", "21", " 个项目，共 21 个", true},
		{"共 21 个，21 个项目", 21, "共 21 个，21 个项目", "", "", false},
		{"1,234 · 1,234", 1234, "", "1,234", " · 1,234", true},
		{"nodejs 1,234 · 1,234", 1234, "nodejs 1,234 · 1,234", "", "", false},
		// No number writes the count.
		{"Nothing is kept · nodejs 22.21.0", 22, "Nothing is kept · nodejs 22.21.0", "", "", false},
		{"nodejs 22.21.0", 22, "nodejs 22.21.0", "", "", false},
		{"nodejs 22.21.0", 2, "nodejs 22.21.0", "", "", false},
		{"nodejs 22.21.0", 21, "nodejs 22.21.0", "", "", false},
		{"nodejs 22.21.0", 0, "nodejs 22.21.0", "", "", false},
		{"2 projects", 22, "2 projects", "", "", false},
		{"22 projects", 2, "22 projects", "", "", false},
		{"2 projects · 22.21.0", 22, "2 projects · 22.21.0", "", "", false},
		{"", 2, "", "", "", false},
		{"2 projects", -2, "2 projects", "", "", false},
	} {
		before, number, after, ok := splitNumberBy(c.text, c.n, leadingNumber)
		if c.ok {
			if before != c.before || number != c.number || after != c.after || !ok {
				t.Errorf("the number of %q for %d is %q, %q, %q, %v; want %q, %q, %q, %v", c.text, c.n, before, number, after, ok, c.before, c.number, c.after, c.ok)
			}
			continue
		}
		if ok || before != c.text || number != "" || after != "" {
			t.Errorf("the number of %q for %d is %q, %q, %q, %v; want none, and the text whole", c.text, c.n, before, number, after, ok)
		}
	}
	// The finder of the other lines takes the number that the line writes once, wherever it is, and none where it writes the count in several numbers, whichever of them comes first: the
	// line is not told apart by where it begins, as the subtitle of an item is.
	for _, c := range []struct {
		text, before, number string
		n                    int
		ok                   bool
	}{
		{"nodejs 22.21.0 · 2 projects", "nodejs 22.21.0 · ", "2", 2, true},
		{"java 21 · 3 projects", "java 21 · ", "3", 3, true},
		{"2 projects · nodejs 22.21.0", "", "2", 2, true},
		{"java 21 · 21 projects", "", "", 21, false},
		{"Projects: 21 · java 21", "", "", 21, false},
		{"21 projects · java 21", "", "", 21, false},
		{"22 projects · nodejs 22, java 22", "", "", 22, false},
	} {
		before, number, _, ok := SplitNumber(c.text, c.n)
		if ok != c.ok || ok && (before != c.before || number != c.number) || !ok && (before != c.text || number != "") {
			t.Errorf("SplitNumber(%q, %d) = %q, %q, %v; want %q, %q, %v", c.text, c.n, before, number, ok, c.before, c.number, c.ok)
		}
	}
}

// A subtitle that says no number is the plain subtitle of the item, for a count that gives none (`No projects`), and one that says it again is the subtitle that rolls, with no
// roll to start from: the item is the same, and the number is in its place at once.
func TestASubtitleThatSaysNoNumberIsThePlainSubtitleOfTheItemAndGoesBackToTheCountedOne(t *testing.T) {
	say := func(n int) string {
		if n == 0 {
			return "No projects · nodejs 22.21.0"
		}
		return fmt.Sprintf("%d projects · nodejs 22.21.0", n)
	}
	w := newSubtitleWindow(t, say, 0, subtitleState{counted: true, lines: 2})
	w.tester.Advance(time.Second)
	plain := newSubtitleWindow(t, say, 0, subtitleState{lines: 2})
	plain.tester.Advance(time.Second)
	if got, want := w.census(), plain.census(); !slices.Equal(got, want) {
		t.Fatalf("for none the census reads %q, and of the plain subtitle %q", got, want)
	}
	if got, want := w.tester.AccessAll(), plain.tester.AccessAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("for none assistive technology reads %+v, and of the plain subtitle %+v", got, want)
	}
	if got := w.subtitle(t).Counted; got != "" {
		t.Errorf("for none the subtitle rolls the number %q", got)
	}
	if got := primDifferences(w.tester.Image(), plain.tester.Image()); got != 0 {
		t.Errorf("for none the subtitle is not the picture of the plain subtitle: %d pixels", got)
	}
	primRests(t, w.tester, "the subtitle for none")

	w.n.Set(3)
	w.tester.Frame()
	if node := w.subtitle(t); node.Text != "3 projects · nodejs 22.21.0" || node.Counted != "3" {
		t.Fatalf("for three the census reads %q with the number %q", node.Text, node.Counted)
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
	primRests(t, w.tester, "the subtitle for four")

	w.n.Set(0)
	w.tester.Frame()
	if got, want := w.census(), plain.census(); !slices.Equal(got, want) {
		t.Errorf("for none again the census reads %q, and of the plain subtitle %q", got, want)
	}
	if got := w.subtitle(t).Counted; got != "" {
		t.Errorf("for none again the subtitle rolls the number %q", got)
	}
	primRests(t, w.tester, "the subtitle for none again")
}

// A press on the subtitle of the item, on its number or on its words, is a press on the item, as one on a plain subtitle is: the paragraph that the subtitle is takes none of it,
// and the item is pressed once.
func TestAPressOnTheSubtitleOfAnItemThatSaysACountIsAPressOnTheItem(t *testing.T) {
	loc := messagesOf(t, i18n.English)
	say := func(n int) string { return subtitleOf(loc, n, versionsOne...) }
	for _, counted := range []bool{false, true} {
		w := newSubtitleWindow(t, say, 12, subtitleState{counted: counted, lines: 2})
		w.tester.Advance(time.Second)
		subtitle := w.subtitle(t).Rect
		for i, at := range []ui.Point{
			{X: subtitle.X + 4, Y: subtitle.Y + subtitle.H/2},
			{X: subtitle.X + subtitle.W/2, Y: subtitle.Y + subtitle.H/2},
		} {
			w.tester.PressButton(at, 0, 1)
			w.tester.ReleaseButton(at, 0)
			w.tester.Advance(time.Second)
			if w.pressed != i+1 {
				t.Errorf("counted %v: a press at %v of the subtitle %v was heard %d times in all, want %d", counted, at, subtitle, w.pressed, i+1)
			}
		}
	}
}

// A widget that builds the subtitle of an item replaces the subtitle and its count: the item is the one that its widget makes, whatever its SubtitleCount says, and nothing
// rolls in it that its widget does not roll.
func TestAWidgetThatBuildsTheSubtitleOfAnItemLeavesItsCountOut(t *testing.T) {
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	n := ui.NewSignal(12)
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			ListItem(k, func() ListItemSpec {
				return ListItemSpec{
					ID: "widget", Position: PosSingle, Title: "frontend", Subtitle: formatted(n.Get()) + " projects", SubtitleCount: n.Get,
					SubtitleWidget: func(foreground func() Color) {
						Label(k, func() string { return formatted(n.Get()) + " in all" }, Type(BodyMedium), foreground)
					},
				}
			})
		})
	}, 360, 200, motionOptions(false))
	tester.Advance(time.Second)
	n.Set(1234)
	tester.Frame()
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("a subtitle that a widget builds rolls a number that the widget does not roll")
	}
	var said []string
	for _, node := range env.Reg.Snapshot(tester.Frame) {
		if node.Role == RoleText && node.Visible() {
			said = append(said, node.Text)
			if node.Counted != "" {
				t.Errorf("the text %q rolls the number %q in the census", node.Text, node.Counted)
			}
		}
	}
	if !slices.Equal(said, []string{"frontend", "1,234 in all"}) {
		t.Errorf("the census reads the texts %q, want the title and the one that the widget draws", said)
	}
	primRests(t, tester, "the item of the widget")
}

// An item whose subtitle starts to say a count, or stops, makes its text anew and nothing else: its mark and the control at its end are not made again, which would have the
// focus that is on the control go, as the item changes the words that it says.
func TestAnItemThatGainsAndLosesTheCountOfItsSubtitleKeepsItsMarkAndItsControl(t *testing.T) {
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
					ID: "group:frontend", Position: PosSingle, Title: "frontend", Subtitle: formatted(n.Get()) + " projects · nodejs 22.21.0",
					Leading:  func(func() Color) { leads++; Icon(k, "group", 24, k.Colors().OnSurfaceVariant, 0) },
					Trailing: func() { trails++; Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
				}
				if counted.Get() {
					spec.SubtitleCount = n.Get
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
		w := &subtitleWindow{env: env, tester: tester}
		shown := w.shown()
		if len(shown) != 2 || shown[1].Text != formatted(n.Peek())+" projects · nodejs 22.21.0" {
			t.Errorf("change %d: the census reads %q", i, texts(shown))
			continue
		}
		if got, wantNumber := shown[1].Counted, map[bool]string{true: formatted(n.Peek()), false: ""}[want]; got != wantNumber {
			t.Errorf("change %d, to a count that is %v: the subtitle rolls the number %q in the census, want %q", i, want, got, wantNumber)
		}
	}
}

// The number takes the colours that the words of the subtitle take, in both themes, in an item that is highlighted and in one that is not, and in each frame of the change from
// one to the other: the picture of the counted subtitle is that of the plain subtitle in every frame, so that the number is not left in the colour that it was in.
func TestTheNumberOfTheSubtitleOfAnItemTakesTheColoursOfItsWords(t *testing.T) {
	loc := messagesOf(t, i18n.English)
	say := func(n int) string { return subtitleOf(loc, n, versionsTwo...) }
	for _, dark := range []bool{false, true} {
		plain := newSubtitleWindow(t, say, 1234, subtitleState{width: 640, dark: dark, lines: 2})
		counted := newSubtitleWindow(t, say, 1234, subtitleState{width: 640, dark: dark, lines: 2, counted: true})
		needTabular(t, Ctx{Env: plain.env}, Type(BodyMedium), 1)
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
					t.Fatalf("dark %v, selected %v, frame %d: the counted subtitle is not the picture of the plain subtitle: %d pixels", dark, selected, f, got)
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

// The subtitle follows the language of the window and the size of its text as they change: the words that it says are those of the new language, and its picture, at the size
// that the text has, is that of the plain subtitle, which a window that has the language and the size from the start draws.
func TestTheSubtitleOfAnItemThatSaysACountFollowsTheLanguageAndTheSizeOfTheText(t *testing.T) {
	locs := []*i18n.Localizations{messagesOf(t, i18n.English), messagesOf(t, i18n.SimplifiedChinese)}
	language := ui.NewSignal(0)
	say := func(n int) string { return subtitleOf(locs[language.Get()], n, versionsTwo...) }
	w := newSubtitleWindow(t, say, 1234, subtitleState{counted: true, width: 360, lines: 2})
	needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), 1)
	w.tester.Advance(time.Second)
	for _, step := range []struct {
		language int
		scale    float32
	}{{1, 1}, {1, 2}, {0, 2}, {0, 1.5}, {1, 1}} {
		language.Set(step.language)
		w.env.SetTheme(NewTheme(testSeed, false, false, step.scale))
		w.tester.Advance(time.Second)
		want := subtitleOf(locs[step.language], 1234, versionsTwo...)
		reference := newSubtitleWindow(t, func(n int) string { return subtitleOf(locs[step.language], n, versionsTwo...) }, 1234, subtitleState{width: 360, scale: step.scale, lines: 2})
		reference.tester.Advance(time.Second)
		if node := w.subtitle(t); node.Text != want || node.Counted != "1,234" {
			t.Fatalf("language %d at %v: the census reads %q with the number %q, want %q with 1,234", step.language, step.scale, node.Text, node.Counted, want)
		}
		if got, wantPlaces := w.places(), reference.places(); !reflect.DeepEqual(got, wantPlaces) {
			t.Errorf("language %d at %v: the item is %v, and with the plain subtitle %v", step.language, step.scale, got, wantPlaces)
		}
		if got := primDifferences(w.tester.Image(), reference.tester.Image()); got != 0 {
			t.Errorf("language %d at %v: the subtitle is not the picture of the plain subtitle, which %d pixels tell from it", step.language, step.scale, got)
		}
		primRests(t, w.tester, fmt.Sprintf("language %d at %v", step.language, step.scale))
	}
}

// An item that says a count in its title and another in its subtitle (the same, or not) rolls both, each as its own text of the census, with the number that it rolls: the
// title is not the subtitle, and neither takes the number of the other.
func TestAnItemThatSaysACountInItsTitleAndInItsSubtitleRollsBoth(t *testing.T) {
	loc := messagesOf(t, i18n.English)
	say := func(n int) string { return subtitleOf(loc, n, versionsJava...) }
	w := newSubtitleWindow(t, say, 21, subtitleState{counted: true, titled: true, width: 640, lines: 2})
	needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), 1)
	needTabular(t, Ctx{Env: w.env}, Type(BodyLarge), 1)
	w.tester.Advance(time.Second)
	for _, to := range []int{22, 2, 1234, 21} {
		w.n.Set(to)
		for f := range 45 {
			shown := w.shown()
			if len(shown) != 2 {
				t.Fatalf("to %d, frame %d: the census reads %q, want the title and the subtitle", to, f, texts(shown))
			}
			if want := formatted(to) + " more queued"; shown[0].Text != want || shown[0].Counted != formatted(to) {
				t.Fatalf("to %d, frame %d: the title is %q with the number %q, want %q with %q", to, f, shown[0].Text, shown[0].Counted, want, formatted(to))
			}
			if shown[1].Text != say(to) || shown[1].Counted != formatted(to) {
				t.Fatalf("to %d, frame %d: the subtitle is %q with the number %q, want %q with %q", to, f, shown[1].Text, shown[1].Counted, say(to), formatted(to))
			}
		}
		plain := newSubtitleWindow(t, say, to, subtitleState{titled: false, width: 640, lines: 2})
		reference := newSubtitleWindow(t, say, to, subtitleState{counted: true, titled: true, width: 640, lines: 2})
		plain.tester.Advance(time.Second)
		reference.tester.Advance(time.Second)
		primRests(t, w.tester, fmt.Sprintf("to %d", to))
		if got := primDifferences(w.tester.Image(), reference.tester.Image()); got != 0 {
			t.Errorf("to %d: the item that rolled to it is not the picture of the item that was made with it, which %d pixels tell from it", to, got)
		}
	}
}

// The room that the text of the item asks of its row (textBasis) is that of the plain subtitle, whether the subtitle says a count or not, and a longer subtitle asks for no more
// than the room of the text asks for at the most: the control at the end of the item sits beside the text where there is the room for both, and under it where there is not,
// at the widths where the plain subtitle has it so.
func TestTheRoomThatTheSubtitleOfAnItemAsksOfItsRowIsThatOfTheSubtitleThatIsPlain(t *testing.T) {
	loc := messagesOf(t, i18n.English)
	for _, scale := range []float32{1, 2.25} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularAt(t, Type(BodyMedium), scale)
			for _, versions := range [][]string{versionsNone, versionsOne, versionsThree} {
				say := func(n int) string { return subtitleOf(loc, n, versions...) }
				plain := newSubtitleWindow(t, say, 12, subtitleState{width: 360, scale: scale, lines: 2})
				counted := newSubtitleWindow(t, say, 12, subtitleState{width: 360, scale: scale, lines: 2, counted: true})
				spec := ListItemSpec{Title: "frontend", Subtitle: say(12), SubtitleLines: 2}
				with := spec
				with.SubtitleCount = func() int { return 12 }
				if got, want := textBasis(Ctx{Env: counted.env}, with), textBasis(Ctx{Env: plain.env}, spec); got != want {
					t.Errorf("at %v, %q: the text asks %v dp of the row with the count of its subtitle, and %v dp without", scale, say(12), got, want)
				}
				for width := float32(240); width <= 480; width += 4 {
					plain.tester.Resize(width, 480)
					counted.tester.Resize(width, 480)
					got, want := counted.places(), plain.places()
					if !reflect.DeepEqual(got, want) {
						t.Errorf("at %v and %v dp: the item is %v, and with the plain subtitle %v", scale, width, got, want)
					}
				}
			}
		})
	}
}
