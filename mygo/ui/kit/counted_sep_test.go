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

// A number of a thousand and more is written with the separators of its groups of digits (`1,234`), and the number that a line says rolls with
// them: the line is the same picture as the text that says it whole where it rests, which the whitespace around the number is held to too
// (counted.go). The lines are those of the catalogues of the applications, said by the formatter of the applications, in both languages.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// separatorLanguages are the languages of the applications, which say a number in a thousand with a comma in the same place.
var separatorLanguages = []i18n.SupportedLanguage{i18n.English, i18n.SimplifiedChinese}

// countMessages are messages of the catalogues that say a count, in the forms that the screens give them: the number inside the words, at the
// start of the line, at its end, and between words with a space on each side of it.
var countMessages = []string{"sdkTabVersions", "availableCount", "noticesGroupNew", "tasksMoreQueued"}

var (
	cataloguesOnce sync.Once
	catalogues     map[i18n.SupportedLanguage]*i18n.Localizations
	cataloguesErr  error
)

// messagesOf are the messages of a language as the applications format them: its catalogue over that of English.
func messagesOf(t testing.TB, language i18n.SupportedLanguage) *i18n.Localizations {
	t.Helper()
	cataloguesOnce.Do(func() {
		read := func(language i18n.SupportedLanguage) i18n.ArbCatalogue {
			content, err := assets.Files.ReadFile("i18n/app_" + string(language) + ".arb")
			if err != nil {
				cataloguesErr = err
				return nil
			}
			messages, err := i18n.ParseMessages(content)
			if err != nil {
				cataloguesErr = err
			}
			return messages
		}
		english := read(i18n.English)
		catalogues = map[i18n.SupportedLanguage]*i18n.Localizations{
			i18n.English:           i18n.NewLocalizations(i18n.English, english, english),
			i18n.SimplifiedChinese: i18n.NewLocalizations(i18n.SimplifiedChinese, read(i18n.SimplifiedChinese), english),
		}
	})
	if cataloguesErr != nil {
		t.Fatal(cataloguesErr)
	}
	return catalogues[language]
}

// said is the message of the key for the count n, as the applications say it.
func said(loc *i18n.Localizations, key string, n int) string {
	return loc.T(key, i18n.Arguments("count", n))
}

func TestANumberThatHasSeparatorsIsOneNumberOfTheLine(t *testing.T) {
	for _, c := range []struct {
		text                  string
		n                     int
		before, number, after string
		ok                    bool
	}{
		// What the formatter of the applications writes, in English and in Chinese, and what other languages write.
		{"Versions (1,234)", 1234, "Versions (", "1,234", ")", true},
		{"1,234 versions", 1234, "", "1,234", " versions", true},
		{"版本（1,234）", 1234, "版本（", "1,234", "）", true},
		{"1,234 个版本", 1234, "", "1,234", " 个版本", true},
		{"New · 12", 12, "New · ", "12", "", true},
		{"New · 1,234,567", 1234567, "New · ", "1,234,567", "", true},
		{"1,000 versions", 1000, "", "1,000", " versions", true},
		{"999 versions", 999, "", "999", " versions", true},
		{"1.234 Versionen", 1234, "", "1.234", " Versionen", true},
		{"1\u202f234 versions", 1234, "", "1\u202f234", " versions", true},
		{"1\u00a0234 версии", 1234, "", "1\u00a0234", " версии", true},
		{"1234 versions", 1234, "", "1234", " versions", true},
		{"Installed 1,234.", 1234, "Installed ", "1,234", ".", true},
		{"1,234, 5,678", 5678, "1,234, ", "5,678", "", true},
		{"1,234, 5,678", 1234, "", "1,234", ", 5,678", true},
		// A group of digits of a number is no number of its own, nor is a part of a number with separators.
		{"1,234 versions", 234, "1,234 versions", "", "", false},
		{"1,234 versions", 1, "1,234 versions", "", "", false},
		{"1,234 versions", 34, "1,234 versions", "", "", false},
		{"1,234 versions", 123, "1,234 versions", "", "", false},
		{"1,234,567 files", 1234, "1,234,567 files", "", "", false},
		{"1,234,567 files", 567, "1,234,567 files", "", "", false},
		// A number that goes on as a number does is no count: a size, a version, a decimal.
		{"1.5 GB", 15, "1.5 GB", "", "", false},
		{"1,234.5 MB", 1234, "1,234.5 MB", "", "", false},
		{"1,234.567", 1234567, "1,234.567", "", "", false},
		{"v1.2.3", 123, "v1.2.3", "", "", false},
		{"v1.2.3 used 123 times", 123, "v1.2.3 used ", "123", " times", true},
		// Groups of another size, or another separator in the same number, or a space that breaks, are no groups of a number.
		{"1,23 files", 123, "1,23 files", "", "", false},
		{"12,34 files", 1234, "12,34 files", "", "", false},
		{"1,2345 files", 12345, "1,2345 files", "", "", false},
		{"1234,567 files", 1234567, "1234,567 files", "", "", false},
		{"1,234 567 files", 1234567, "1,234 567 files", "", "", false},
		{"12 345 files", 12345, "12 345 files", "", "", false},
		{"12 345 files", 345, "12 ", "345", " files", true},
		{"0,123 files", 123, "0,123 files", "", "", false},
		// And what was a number before is one still.
		{"3 versions", 3, "", "3", " versions", true},
		{"12 files", 2, "12 files", "", "", false},
		{"No version installed", 0, "No version installed", "", "", false},
		{"3 versions", -1, "3 versions", "", "", false},
	} {
		before, number, after, ok := SplitNumber(c.text, c.n)
		if before != c.before || number != c.number || after != c.after || ok != c.ok {
			t.Errorf("SplitNumber(%q, %d) = %q, %q, %q, %v; want %q, %q, %q, %v", c.text, c.n, before, number, after, ok, c.before, c.number, c.after, c.ok)
		}
		// SplitAtNumber is the same cut without the number.
		if b, a, k := SplitAtNumber(c.text, c.n); b != c.before || a != c.after || k != c.ok {
			t.Errorf("SplitAtNumber(%q, %d) = %q, %q, %v; want %q, %q, %v", c.text, c.n, b, a, k, c.before, c.after, c.ok)
		}
	}
}

func TestANumberIsBeyondAnotherWhateverSeparatesItsDigits(t *testing.T) {
	for _, c := range []struct {
		next, last string
		grows      bool
	}{
		{"1,234", "12", true}, {"12", "1,234", false}, {"1,000", "999", true}, {"999", "1,000", false}, {"1,235", "1,234", true},
		{"1,234", "1,235", false}, {"5,234", "1,299", true}, {"1,234", "1,234", false}, {"10,000", "9,999", true}, {"1.000", "999", true},
		{"1\u202f000", "999", true}, {"12", "9", true}, {"9", "12", false}, {"1234", "1,235", false},
	} {
		if got := numberGrows(c.next, c.last); got != c.grows {
			t.Errorf("numberGrows(%q, %q) = %v, want %v", c.next, c.last, got, c.grows)
		}
	}
}

// The formatter of the applications writes a number of a thousand and more with a comma between its groups of three, in English and in
// Chinese alike, and the cut of a line reads that number, for each message of the catalogues that says a count.
func TestTheNumbersThatTheCataloguesWriteAreTheNumbersThatTheLineReads(t *testing.T) {
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		for _, key := range countMessages {
			for _, n := range []int{2, 12, 999, 1000, 1234, 12345, 123456, 1234567} {
				line := said(loc, key, n)
				before, number, after, ok := SplitNumber(line, n)
				if !ok {
					t.Errorf("%s %s for %d is %q, which has no number", language, key, n, line)
					continue
				}
				if before+number+after != line {
					t.Errorf("%s %s for %d: %q + %q + %q is not %q", language, key, n, before, number, after, line)
				}
				// The digits are those of the count, and the groups of a number from a thousand are cut with a comma, as the formatter does
				// for every language that the applications have.
				if got := strings.ReplaceAll(number, ",", ""); got != strconv.Itoa(n) {
					t.Errorf("%s %s for %d: the number is %q", language, key, n, number)
				}
				if want := n >= 1000; strings.Contains(number, ",") != want {
					t.Errorf("%s %s for %d: the number is %q, and %v was expected of its separator", language, key, n, number, want)
				}
			}
		}
	}
	t.Logf("English says %q and %q, Chinese %q and %q", said(messagesOf(t, i18n.English), "sdkTabVersions", 1234567), said(messagesOf(t, i18n.English), "tasksMoreQueued", 1234),
		said(messagesOf(t, i18n.SimplifiedChinese), "sdkTabVersions", 1234567), said(messagesOf(t, i18n.SimplifiedChinese), "tasksMoreQueued", 1234))
}

// lineWindow is the window of a line that says a count, which the tests read as pictures and as the pieces that the census reads: the line as
// Counted makes it, or the plain label of the same text.
type lineWindow struct {
	tester *ui.Tester
	env    *Env
	n      *ui.Signal[int]
	say    func() string
	// scale is the scale of the text of the window.
	scale float32
}

type lineOptions struct {
	// plain makes the line the plain label of its text, which a number does not roll in.
	plain bool
	// reduced makes the theme move nothing; quiet has the desktop ask for less motion.
	reduced, quiet bool
	// width is the width of the window in dp, 360 where it is 0, and scale the scale of the text, 1 where it is 0.
	width, scale float32
}

// newLineWindow makes the window of the line that say gives for the count, which starts as first.
func newLineWindow(t *testing.T, say func(n int) string, first int, o lineOptions) *lineWindow {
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
	w := &lineWindow{env: env, n: ui.NewSignal(first), scale: o.scale}
	w.say = func() string { return say(w.n.Get()) }
	w.tester = newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), k.Background(k.Colors().Surface)).Children(func() {
			if o.plain {
				Label(k, w.say, Type(BodyMedium), k.Colors().OnSurface, Breakable())
				return
			}
			Counted(k, w.say, w.n.Get, Type(BodyMedium), k.Colors().OnSurface)
		})
	}, o.width, 100, motionOptions(o.quiet))
	return w
}

// strip is the strip of the window that the line takes, in whole pixels and a pixel more at each side.
func (w *lineWindow) strip(t *testing.T) ui.Rect {
	t.Helper()
	box, ok := w.tester.Find(w.say())
	if !ok {
		t.Fatalf("the window says no %q: %q", w.say(), w.tester.Texts())
	}
	return ui.Rect{X: float32(math.Floor(float64(box.X))) - 1, Y: float32(math.Floor(float64(box.Y))) - 1, W: float32(math.Ceil(float64(box.W))) + 2, H: float32(math.Ceil(float64(box.H))) + 2}
}

// crop is a copy of the region of a picture.
func crop(img *image.RGBA, region ui.Rect) *image.RGBA {
	at := image.Rect(int(region.X), int(region.Y), int(region.X+region.W), int(region.Y+region.H))
	out := image.NewRGBA(image.Rect(0, 0, at.Dx(), at.Dy()))
	for y := range at.Dy() {
		for x := range at.Dx() {
			out.SetRGBA(x, y, img.RGBAAt(at.Min.X+x, at.Min.Y+y))
		}
	}
	return out
}

// pieces are the texts that the window draws for the line, from the left to the right, as the census reads them: the words and the number.
func (w *lineWindow) pieces() []*Node {
	var pieces []*Node
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		if n.Role == RoleText && n.Visible() {
			pieces = append(pieces, n)
		}
	}
	slices.SortFunc(pieces, func(a, b *Node) int { return int(a.Rect.X*100) - int(b.Rect.X*100) })
	return pieces
}

// read is what the pieces say together.
func joined(pieces []*Node) string {
	var sb strings.Builder
	for _, n := range pieces {
		sb.WriteString(n.Text)
	}
	return sb.String()
}

// needTabularDigits skips a test of the pictures of a number that rolls where the font of the window has digits that are not all as wide: a
// counter has each of them as wide as the widest, which is a little wider than the text that says the number whole, and no picture of it is
// the picture of that text.
func needTabularDigits(t *testing.T, w *lineWindow) {
	t.Helper()
	needTabular(t, Ctx{Env: w.env}, Type(BodyMedium), w.scale)
}

// needTabular is needTabularDigits for a style and a scale of the text of a window. It skips where the digits are not all as wide, and
// TestTheDigitsOfTheFontAreAllAsWideOnTheRunnerOfCI is what fails in their place on the runner of CI, so that a font that turns the tests of
// the counted labels off turns the build red: call it once, before the loops of a test, and not in the innermost of them, where the first
// skip ends the whole test, and the scales that come after never run.
func needTabular(t *testing.T, k Ctx, style TextStyle, scale float32) {
	t.Helper()
	ok, digit, width, first := tabularDigits(func(text string) float32 { m, _ := k.Measure(text, style, scale, 0); return m })
	if !ok {
		t.Skipf("the digits of the font are not all as wide at a text scale of %v (0 is %v dp and %c is %v dp)", scale, first, digit, width)
	}
}

// tabularAt says whether the digits that the text of style at scale is set in are all as wide (tabularDigits), for a test that holds
// the counted label and the plain text of it to the same room only where they are: a counter sets every digit in the room of the
// widest, and the system fonts of Windows and macOS set the figures of a text in proportion.
func tabularAt(style TextStyle, scale float32) bool {
	ok, _, _, _ := tabularDigits(func(text string) float32 { m, _ := Measure(text, style, scale, 0); return m })
	return ok
}

// needTabularAt is needTabular in a window of its own, which is closed as the test ends: for a test that makes its windows in loops, and
// asks once, before them, whether the digits of the font are as wide as the pictures that it compares need.
func needTabularAt(t *testing.T, style TextStyle, scale float32) {
	t.Helper()
	w := newWrapWindow(t, wrapControls[0], "0", 0, scale, false, 300, 100)
	needTabular(t, Ctx{Env: w.env}, style, scale)
}

// A line that says a number, with the separators of its groups where it has a thousand, rests as the text that says it whole does: the same
// picture, to the pixel, in both languages, in each of the forms that the catalogues say a count in, and at the larger text of the system.
// Each line is a test of its own, which closes its windows as it ends.
func TestALineThatSaysItsNumberRestsAsTheTextThatSaysItWhole(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularAt(t, Type(BodyMedium), scale)
			for _, language := range separatorLanguages {
				loc := messagesOf(t, language)
				for _, key := range countMessages {
					for _, n := range []int{2, 12, 999, 1000, 1234, 1234567} {
						t.Run(fmt.Sprintf("%s %s %d", language, key, n), func(t *testing.T) {
							say := func(n int) string { return said(loc, key, n) }
							plain := newLineWindow(t, say, n, lineOptions{plain: true, scale: scale})
							counted := newLineWindow(t, say, n, lineOptions{scale: scale})
							region := plain.strip(t)
							if !told(counted.tester, say(n)) {
								t.Errorf("the line is not said whole: %q", counted.tester.Texts())
							}
							if got := primDifferences(crop(plain.tester.Image(), region), crop(counted.tester.Image(), region)); got != 0 {
								t.Errorf("%q rests in a picture that is not that of its text, which %d pixels tell from it", say(n), got)
							}
						})
					}
				}
			}
		})
	}
}

// A number that gains a thousand, loses it, and gains it again, rolls its places from the right with the separators among them: a line that
// goes 12, 1,234, 999, 1,000 and 12 again is named by the line that it says now in each frame of each roll, is drawn in pieces that say that
// line, moves for at least six frames, ends as the plain label of the line does, and asks for nothing after.
func TestTheNumberThatGainsAndLosesAThousandRollsWithItsSeparators(t *testing.T) {
	for _, language := range separatorLanguages {
		loc := messagesOf(t, language)
		for _, key := range []string{"sdkTabVersions", "availableCount"} {
			say := func(n int) string { return said(loc, key, n) }
			w := newLineWindow(t, say, 12, lineOptions{})
			needTabularDigits(t, w)
			tester := w.tester
			tester.Advance(time.Second)
			primRests(t, tester, fmt.Sprintf("%s %s at 12", language, key))
			layers := tester.Stats().Layers
			region := w.strip(t)
			resting := func(n int) *image.RGBA {
				plain := newLineWindow(t, say, n, lineOptions{plain: true})
				return crop(plain.tester.Image(), region)
			}
			from := 12
			for _, to := range []int{1234, 999, 1000, 12} {
				w.n.Set(to)
				want := say(to)
				moved := 0
				last := crop(tester.Image(), region)
				for f := range 45 {
					pieces := w.pieces()
					if got := joined(pieces); got != want {
						t.Fatalf("%s %s, %d to %d, frame %d: the pieces say %q, want the line whole: %q", language, key, from, to, f, got, want)
					}
					if _, ok := tester.Find(want); !ok {
						t.Fatalf("%s %s, %d to %d, frame %d: the line is not named by %q: %q", language, key, from, to, f, want, tester.Texts())
					}
					if next := crop(tester.Image(), region); primDifferences(next, last) != 0 {
						moved++
						last = next
					}
				}
				if moved < 6 {
					t.Errorf("%s %s: from %d to %d the line moved in %d frames, six at the least", language, key, from, to, moved)
				}
				primRests(t, tester, fmt.Sprintf("%s %s after %d", language, key, to))
				if got := primDifferences(crop(tester.Image(), region), resting(to)); got != 0 {
					t.Errorf("%s %s: after %d the line is not the picture of %q, which %d pixels tell from it", language, key, to, want, got)
				}
				from = to
			}
			if got := tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s %s: the rolls made %d layers", language, key, got)
			}
		}
	}
}

// numberCells are the widths of the cells that the places of a number take, from the left: a digit as wide as the widest, a separator as it
// measures.
func numberCells(w *lineWindow, number string) (widths []float32) {
	k := Ctx{Env: w.env}
	for _, r := range number {
		widths = append(widths, k.numberWidth(string(r), Type(BodyMedium), 1))
	}
	return widths
}

// The places of a number that do not change stay as they are while the places beside them roll, the separators among them: in each frame
// of the roll of 1,234 to 5,234 the picture of the comma and of the three digits after it is that of 5,234, and the place of the thousands is
// the only one that moves.
func TestTheSeparatorsStayWhereTheyAreWhileTheDigitsAroundThemRoll(t *testing.T) {
	for _, c := range []struct {
		from, to int
		// still are the places, from the left, that do not change.
		still []int
	}{
		{1234, 5234, []int{1, 2, 3, 4}},
		{1234, 1299, []int{0, 1, 2}},
		{1234567, 1234568, []int{0, 1, 2, 3, 4, 5, 6, 7}},
		{12, 13, []int{0}},
	} {
		say := func(n int) string { return said(messagesOf(t, i18n.English), "availableCount", n) }
		w := newLineWindow(t, say, c.from, lineOptions{})
		needTabularDigits(t, w)
		tester := w.tester
		tester.Advance(time.Second)
		region := w.strip(t)
		plain := newLineWindow(t, say, c.to, lineOptions{plain: true})
		after := plain.tester.Image()
		before := tester.Image()
		number := ""
		for _, n := range w.pieces() {
			if n.Text == strconv.Itoa(c.from) || n.Text == formatted(c.from) {
				number = n.Text
			}
		}
		widths := numberCells(w, formatted(c.to))
		// The line starts with its number: the counter is where the line sets off.
		x := float32(16)
		cells := make([]ui.Rect, len(widths))
		for i, width := range widths {
			cells[i] = ui.Rect{X: x, Y: region.Y, W: width, H: region.H}
			x += width
		}
		if number == "" || len(cells) != len(formatted(c.from)) {
			t.Fatalf("%d to %d: the number of the line is %q in %d cells", c.from, c.to, number, len(cells))
		}
		w.n.Set(c.to)
		moved := make([]bool, len(cells))
		for f := range 40 {
			tester.Frame()
			now := tester.Image()
			for i, cell := range cells {
				differs := primDifferences(crop(now, cell), crop(after, cell)) != 0
				if slices.Contains(c.still, i) && differs {
					t.Fatalf("%d to %d, frame %d: the place %d of %q, which does not change, is not as it is when the number rests", c.from, c.to, f, i, formatted(c.to))
				}
				moved[i] = moved[i] || differs
			}
		}
		for i, cell := range cells {
			if !slices.Contains(c.still, i) && !moved[i] {
				t.Errorf("%d to %d: the place %d (%v) did not move: the test would not see it roll", c.from, c.to, i, cell)
			}
			if !slices.Contains(c.still, i) && primDifferences(crop(before, cell), crop(after, cell)) == 0 {
				t.Errorf("%d to %d: the place %d is the same before and after, and is not one that changes", c.from, c.to, i)
			}
		}
	}
}

// formatted is a count as the applications write it: its digits cut in groups of three with commas.
func formatted(n int) string {
	digits := strconv.Itoa(n)
	var out []string
	for len(digits) > 3 {
		out = append([]string{digits[len(digits)-3:]}, out...)
		digits = digits[:len(digits)-3]
	}
	return strings.Join(append([]string{digits}, out...), ",")
}

// The separator of a thousand comes with its digit as the number grows past it, and goes with it as the number falls: it is not drawn at the
// start of the roll of 999 to 1,000, is there at its end, and is drawn at the start of the roll back and not at its end.
func TestTheSeparatorOfAThousandComesAndGoesWithItsDigit(t *testing.T) {
	say := func(n int) string { return said(messagesOf(t, i18n.English), "availableCount", n) }
	w := newLineWindow(t, say, 999, lineOptions{})
	needTabularDigits(t, w)
	tester := w.tester
	tester.Advance(time.Second)
	region := w.strip(t)
	// The line starts with its number; the places of 1,000 from the left are the digit of the thousands, the comma and three digits.
	widths := numberCells(w, "1,000")
	cell := func(i int) ui.Rect {
		x := float32(16)
		for _, width := range widths[:i] {
			x += width
		}
		return ui.Rect{X: x, Y: region.Y, W: widths[i], H: region.H}
	}
	ink := func(img *image.RGBA, r ui.Rect) int {
		background := primBrightness(img, 4, 4)
		n := 0
		picture := crop(img, r)
		for y := range picture.Bounds().Dy() {
			for x := range picture.Bounds().Dx() {
				if primBrightness(picture, x, y) != background {
					n++
				}
			}
		}
		return n
	}
	// A line of its own width, which the number of one more place pushes to the right: the cells are where the number of five places is.
	w.n.Set(1000)
	tester.Frame()
	if got := ink(tester.Image(), cell(1)); got != 0 {
		t.Errorf("the comma of 1,000 is drawn in the first frame of the roll of 999: %d pixels of ink", got)
	}
	primSteps(tester, 40, func() {})
	if got := ink(tester.Image(), cell(1)); got == 0 {
		t.Errorf("the comma of 1,000 is not drawn when the roll of 999 has ended")
	}
	w.n.Set(999)
	tester.Frame()
	if got := ink(tester.Image(), cell(1)); got == 0 {
		t.Errorf("the comma of 1,000 is not drawn in the first frame of the roll back to 999")
	}
	// The line has lost the place when the roll has ended: it is the picture of the plain label of 999, with no comma in it.
	primSteps(tester, 40, func() {})
	plain := newLineWindow(t, say, 999, lineOptions{plain: true})
	if got := primDifferences(crop(tester.Image(), region), crop(plain.tester.Image(), region)); got != 0 {
		t.Errorf("the line is not the picture of its text when the roll back to 999 has ended: %d pixels tell it from it", got)
	}
}

// Where the theme moves nothing, or the desktop asks for less motion, the number with its separators is in its place in the frame that it
// changes in: that line is the picture of the plain label of its text, and the window asks for nothing.
func TestTheNumberWithSeparatorsIsInItsPlaceAtOnceWhereNothingMoves(t *testing.T) {
	for _, o := range []lineOptions{{reduced: true}, {quiet: true}} {
		for _, language := range separatorLanguages {
			loc := messagesOf(t, language)
			say := func(n int) string { return said(loc, "sdkTabVersions", n) }
			w := newLineWindow(t, say, 12, o)
			needTabularDigits(t, w)
			w.tester.Advance(time.Second)
			layers := w.tester.Stats().Layers
			region := w.strip(t)
			for _, n := range []int{1234, 999, 1000, 12} {
				w.n.Set(n)
				w.tester.Frame()
				plain := newLineWindow(t, say, n, lineOptions{plain: true})
				if got := primDifferences(crop(w.tester.Image(), region), crop(plain.tester.Image(), region)); got != 0 {
					t.Errorf("%s, %+v: the line of %d is not at once the picture of its text: %d pixels", language, o, n, got)
				}
				primRests(t, w.tester, fmt.Sprintf("%s %d", language, n))
			}
			if got := w.tester.Stats().Layers - layers; got != 0 {
				t.Errorf("%s, %+v: %d layers were made", language, o, got)
			}
		}
	}
}

// The whitespace between the words and the number is where the line that is set whole puts it: the engine does not measure the whitespace at
// the end of a text, and sets the whitespace at the start of one in the font of the text that follows it, so that a line made of its words and
// its number apart would draw the number a space to the left (`Used in12`), and the words after it a dp to the right of where they are
// (`12 个版本`). The line rests as its text does, whichever of the seams has whitespace, and in whichever script it is on each side.
func TestTheWhitespaceAroundTheNumberOfALineIsWhereTheWholeTextPutsIt(t *testing.T) {
	cases := []struct {
		line string
		n    int
	}{
		{"New · 12", 12}, {"Used in 12 projects", 12}, {"Link 12 selected", 12}, {"另有 12 个排队", 12}, {"12 个版本", 12}, {"版本 12", 12},
		{"12 versions", 12}, {"Versions (12)", 12}, {"Used  in  12  projects", 12}, {"Used in 1,234 projects", 1234}, {"另有 1,234 个排队", 1234},
		{"版本 1,234 个", 1234}, {"1,234", 1234}, {"Plan 12 ✓", 12}, {"12 · 12 ·", 12},
	}
	for _, scale := range []float32{1, 1.5} {
		t.Run(fmt.Sprintf("at %.0f %%", scale*100), func(t *testing.T) {
			needTabularAt(t, Type(BodyMedium), scale)
			for _, c := range cases {
				say := func(int) string { return c.line }
				plain := newLineWindow(t, say, c.n, lineOptions{plain: true, scale: scale})
				counted := newLineWindow(t, say, c.n, lineOptions{scale: scale})
				region := plain.strip(t)
				if got := primDifferences(crop(plain.tester.Image(), region), crop(counted.tester.Image(), region)); got != 0 {
					t.Errorf("%q: the line is not the picture of its text, which %d pixels tell from it", c.line, got)
				}
			}
		})
	}
}

// The pieces of a line are the texts that SplitNumber cuts it into, whitespace and all: the room that makes up for the whitespace is laid
// out around them and is not taken from them, so what the tests of the screens read of a line (` ready` after a number, `New · ` before it)
// is what they read of it before.
func TestThePiecesOfALineKeepTheTextsThatTheLineIsCutInto(t *testing.T) {
	for _, c := range []struct {
		line string
		n    int
	}{
		{"New · 12", 12}, {"Used in 12 projects", 12}, {"另有 1,234 个排队", 1234}, {"12 个版本", 12}, {"Versions (1,234)", 1234}, {"3 ready", 3}, {"No version 3", 3},
	} {
		w := newLineWindow(t, func(int) string { return c.line }, c.n, lineOptions{})
		w.tester.Advance(time.Second)
		before, number, after, ok := SplitNumber(c.line, c.n)
		if !ok {
			t.Fatalf("%q says no %d", c.line, c.n)
		}
		want := slices.DeleteFunc([]string{before, number, after}, func(piece string) bool { return piece == "" })
		var got []string
		for _, piece := range w.pieces() {
			got = append(got, piece.Text)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q is drawn in the pieces %q, want %q", c.line, got, want)
		}
		for _, piece := range want {
			if !told(w.tester, piece) {
				t.Errorf("%q: the window says no piece %q: %q", c.line, piece, w.tester.Texts())
			}
		}
	}
}

// A label is as wide as it is measured, where it says a number beside whitespace too: what lays out by the width of a label reads the same
// width as the pieces of the line take, from the start of the first to the end of the last.
func TestALineThatSaysANumberIsAsWideAsItIsMeasured(t *testing.T) {
	for _, c := range []struct {
		line string
		n    int
	}{
		{"New · 12", 12}, {"Used in 12 projects", 12}, {"另有 12 个排队", 12}, {"12 个版本", 12}, {"Versions (1,234)", 1234}, {"Used in 1,234 projects", 1234}, {"12 versions", 12},
	} {
		w := newLineWindow(t, func(int) string { return c.line }, c.n, lineOptions{})
		w.tester.Advance(time.Second)
		pieces := w.pieces()
		first, last := pieces[0], pieces[len(pieces)-1]
		drawn := last.Rect.X + last.Rect.W - first.Rect.X
		measured := Ctx{Env: w.env}.saidWidth(c.line, func() int { return c.n }, Type(BodyMedium), 1)
		if math.Abs(float64(drawn-measured)) > 0.01 {
			t.Errorf("%q: the line takes %.2f dp from its first piece to its last, and is measured as %.2f", c.line, drawn, measured)
		}
	}
}

// inkCentre is the row at which the ink of the region of a picture is centred, as the mean of the rows that it fills, each by how far its
// pixels are from the colour of the window; -1 where the region is empty.
func inkCentre(img *image.RGBA, region image.Rectangle, window color.RGBA) float64 {
	var sum, weight float64
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			p := img.RGBAAt(x, y)
			away := math.Abs(float64(p.R)-float64(window.R)) + math.Abs(float64(p.G)-float64(window.G)) + math.Abs(float64(p.B)-float64(window.B))
			sum += away * float64(y)
			weight += away
		}
	}
	if weight == 0 {
		return -1
	}
	return sum / weight
}

// The digits of a number that has separators travel the way that the number goes: up where it grows and down where it falls, as those of a
// number that has none do. The last place of the number is watched, for the first frame in which it has moved by half a row of pixels:
// it has moved up where the number grows, whichever other places come and go with it (999 to 1,000), and down where it falls.
func TestTheDigitsOfANumberWithSeparatorsTravelTheWayTheNumberGoes(t *testing.T) {
	style := Type(DisplaySmall)
	for _, c := range []struct {
		from, to int
		up       bool
	}{{1234, 1235, true}, {1235, 1234, false}, {999, 1000, true}, {1000, 999, false}, {12, 1234, true}, {1234, 12, false}} {
		loadTestIcons(t)
		env := NewEnv(NewTheme(testSeed, false, false, 1))
		env.Reg.CollectText = true
		n := ui.NewSignal(c.from)
		tester := newTester(t, env, func(k Ctx) {
			cs := k.Colors()
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 16), k.Background(cs.Surface)).Children(func() {
				Counted(k, func() string { return formatted(n.Get()) }, n.Get, style, cs.OnSurface)
			})
		}, 240, 80, motionOptions(false))
		tester.Advance(time.Second)
		box, ok := tester.Find(formatted(c.from))
		if !ok {
			t.Fatalf("%d: the window says no %q: %q", c.from, formatted(c.from), tester.Texts())
		}
		// The last place is as wide as the widest digit, and is at the end of the number as it rests, and at the end of the box that holds
		// it while it rolls, which is as wide as the longer of the two numbers, from the start that the number has: the places of the shorter
		// one are the last of those of the longer, as its digits are the last of its.
		digit, _ := Measure("0", style, 1, 0)
		k := Ctx{Env: env}
		cellAt := func(end float32) image.Rectangle {
			return image.Rect(int(end-digit), int(box.Y)-4, int(end), int(box.Y+box.H)+4)
		}
		resting, rolling := cellAt(box.X+k.numberWidth(formatted(c.from), style, 1)), cellAt(box.X+k.numberWidth(formatted(max(c.from, c.to)), style, 1))
		window := tester.Image().RGBAAt(2, 2)
		rest := inkCentre(tester.Image(), resting, window)
		if rest < 0 {
			t.Fatalf("%d: the last place of the number is empty at rest", c.from)
		}
		n.Set(c.to)
		first := 0.0
		for range 4 {
			tester.Frame()
			if d := inkCentre(tester.Image(), rolling, window) - rest; math.Abs(d) >= 0.5 {
				first = d
				break
			}
		}
		if first == 0 {
			t.Errorf("%d to %d: the last place did not move in the first frames of the roll", c.from, c.to)
		} else if (first < 0) != c.up {
			t.Errorf("%d to %d: the last place first moved by %.2f rows, which is %s, and the number goes %s", c.from, c.to, first, map[bool]string{true: "down", false: "up"}[first > 0], map[bool]string{true: "up", false: "down"}[c.up])
		}
	}
}
