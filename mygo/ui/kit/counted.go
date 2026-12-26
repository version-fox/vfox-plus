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

// A line of words with a number in it that changes while it is watched (`3 versions`, `5 ready`): the number is a counter (Counter), which
// rolls its digits as the number changes, and the line reads as a count that goes up or down and not as a text that is another one
// (docs/en/dev/design-system.md#the-primitives-of-motion). It costs nothing at rest: the counter draws its digits as a text does, and asks for
// frames only while it rolls.
//
// The words are what the language says, split around the number, so that a language that puts the number inside its sentence still reads right,
// and one that says another thing for one (`1 version`) or for none (`No version installed`) says it: the words are the line as it is said for
// the count that is now, cut at the number. A line with no such number is a text, and so is a line that writes the count in more than one
// number (`jdk21 (21)`, the words of a name that hold the digits of the count): nothing in the words tells the count from the digits of the
// name, and a counter that sat on the wrong ones would roll them, and jump as the count changes. It is a line again when the count is one that
// the line writes once (`jdk21 (22)`).
//
// The number is the whole of what the line writes for it, with the separators of its groups of three digits that a language puts in a number
// of a thousand and more (`1,234` in English and in Chinese, `1.234` in German, `1 234` in French and in Russian): it rolls place by place,
// from the right, as one without them does, and a place that comes with a new thousand brings its separator with it, as one that goes takes
// its separator away.

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SplitAtNumber is text cut at the number n: the words before it and the words after it. It is the n that the text writes once, and that is no
// part of another number (the `2` of `12 files` is not one, nor the `5` of `1.5 GB`, nor the `500` of `1,500` where n is 500); ok is false where
// the text has none, as a text does that says `No version installed` for none, and for a number below none, and where it has two or more, as
// `jdk21 (21)` does for 21: nothing in the words tells the count from a number of the name, and a line that cannot say which is its count has
// none. A number that has separators between its groups of three digits is one number (`1,234` is n of 1234): SplitNumber says how the text
// writes it.
func SplitAtNumber(text string, n int) (before, after string, ok bool) {
	before, _, after, ok = SplitNumber(text, n)
	return before, after, ok
}

// SplitNumber is text cut at the number n as the text writes it: the words before it, the number itself, and the words after it. The number
// is the whole run of digits that the text has for n, with the separator that it puts between its groups of three digits where it has one: the
// `1,234` of `Versions (1,234)` for 1234, the `12` of `12 versions` for 12, the `1.234` of `1.234 Versionen`. The separators are the comma and
// the point, which English, Chinese and German write, and the spaces that do not break, which French and Russian write (U+202F and U+00A0);
// a number that has groups of another size, or more than one kind of separator, or digits that are not n, is no n, nor is one that goes
// on as a number does (`1.5`, `1,234.5`, `1.2.3`), so that a version or a size in the text is not taken for the count. ok is false where the
// text has no such number, and for a number below none, and the text is before then; and it is false where the text has several, which the
// words cannot tell apart (`jdk21 (21)` for 21, `Node 22 22` for 22): a count that the text writes twice is none, and the line is a text
// until the count is one that the text writes once, which `jdk21 (22)` does for 22.
func SplitNumber(text string, n int) (before, number, after string, ok bool) {
	return splitNumberBy(text, n, firstNumber)
}

// numberRule is how the number that a line writes is found among the numbers of its text.
type numberRule int

const (
	// firstNumber is the number that the text writes once: the rule of SplitNumber, and of every line that is not the subtitle of an item. A
	// text that has several numbers that write the count (`jdk21 (21)`, `Node 22 22`) cannot say which of them is the count, since the words
	// of a name may hold the digits of the count, and it has none: the line is a text, whatever the first of the numbers is.
	firstNumber numberRule = iota
	// leadingNumber is the rule of a line that says its count first and has other numbers after it, as the subtitle of a group of projects
	// does (`22 projects · nodejs 22`): where only one number of the text writes the count it is that one, as on the other rule; where several
	// do, it is the one that begins the text, which is what a line that says its count first has as its first; and a text that has several and
	// does not begin with one of them (`nodejs 22 · 22 projects`) cannot say which is the count, and has none. A version or a size is never one
	// of them, on either rule: the `2` and the `22` of `nodejs 22.21.0` are the digits of a number that goes on, which is no n.
	leadingNumber
)

// splitNumberBy is SplitNumber by a rule that says which of the numbers of the text that write n is the count.
func splitNumberBy(text string, n int, rule numberRule) (before, number, after string, ok bool) {
	if n < 0 {
		return text, "", "", false
	}
	digits := strconv.Itoa(n)
	start, end, found := 0, 0, 0
	for from := 0; from < len(text); {
		// The bytes of a character of more than one are never those of a digit, so that the scan goes on a byte at a time.
		if !isDigit(text[from]) {
			from++
			continue
		}
		stop := numberEnd(text, from)
		if writes(text[from:stop], digits) {
			if found == 0 {
				start, end = from, stop
			}
			found++
			if found > 1 {
				// A second is all that the rules ask of the others: the count is one number or none, and which of the rest there are, or how
				// many, does not change what it is.
				break
			}
		}
		from = stop
	}
	if found == 0 || found > 1 && (rule == firstNumber || !begins(text[:start])) {
		return text, "", "", false
	}
	return text[:start], text[start:end], text[end:], true
}

// begins says that what comes before a number leaves it the first of its text: there are no words and no digits before it, whatever else
// (a space, a bracket, a sign) there is.
func begins(before string) bool {
	return strings.IndexFunc(before, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) < 0
}

// isDigit says that a byte is one of the digits 0 to 9.
func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// separatesGroups says that a character is one that a language puts between the groups of three digits of a number: a comma or a point, or a
// space that does not break (the narrow one of French, the one of Russian).
func separatesGroups(r rune) bool {
	return r == ',' || r == '.' || r == '\u202f' || r == '\u00a0'
}

// numberEnd is where the number that starts at from, at a digit, ends: after the digits, and after each separator that a digit comes after
// and another follows, so that `1.5`, `1,234.5` and `1.2.3` are each one number, and a sentence that ends in `5.` or goes on `5, 6` is not.
func numberEnd(text string, from int) int {
	end := from
	for {
		for end < len(text) && isDigit(text[end]) {
			end++
		}
		sep, size := utf8.DecodeRuneInString(text[end:])
		if size == 0 || !separatesGroups(sep) || end+size >= len(text) || !isDigit(text[end+size]) {
			return end
		}
		end += size
	}
}

// writes says that run, which is digits and the separators between them, is how a text writes the number whose digits are digits: its digits
// are those, and where it has separators they are one character, which cuts the digits into groups of three from the right, the first of
// which may be shorter.
func writes(run, digits string) bool {
	at, groups, size := 0, 0, 0
	var separator rune
	for _, r := range run {
		if r >= '0' && r <= '9' {
			if at == len(digits) || digits[at] != byte(r) {
				return false
			}
			at++
			size++
			continue
		}
		// A separator ends a group: the first has one to three digits, and the others three.
		if size == 0 || size > 3 || groups > 0 && size != 3 || separator != 0 && r != separator {
			return false
		}
		separator, groups, size = r, groups+1, 0
	}
	return at == len(digits) && (groups == 0 || size == 3)
}

// numberGrows says that the number that a text writes is beyond the one that another writes, whatever separates their digits: it has more
// digits, or as many and comes after in the order of the digits. It is what has the digits of a number that rolls travel upwards.
func numberGrows(next, last string) bool {
	count := func(text string) (n int) {
		for i := range len(text) {
			if isDigit(text[i]) {
				n++
			}
		}
		return n
	}
	if a, b := count(next), count(last); a != b {
		return a > b
	}
	i, j := 0, 0
	for {
		for i < len(next) && !isDigit(next[i]) {
			i++
		}
		for j < len(last) && !isDigit(last[j]) {
			j++
		}
		if i == len(next) || j == len(last) {
			return false
		}
		if next[i] != last[j] {
			return next[i] > last[j]
		}
		i, j = i+1, j+1
	}
}

// Counted makes the line that say gives, in a style and a colour of the scheme, whose number count gives rolls as it changes. The line is a
// row of three pieces, the words before the number, the counter and the words after it, each a text of its own for the census, which the tests
// of the screens read as they are cut, whitespace and all; and it is named for assistive technology by the whole line, as a text would be.
// count is the number that is in the line, or below none where the line says none. The number is as the line writes it, with the separators
// of its groups of digits (SplitNumber): `1,234 versions` rolls its number as `12 versions` does, and is the same picture as the text at rest
// where the digits of the font are all as wide.
// A line that writes the count in more than one number (`jdk21 (21)` for 21) says none, and is the text until the count is one that it writes once.
//
// The pieces wrap as pieces do: a piece that has not the room that its line has left goes whole to the next, and each is cut at two lines. A
// line of one word beside its number wraps where the text that says it whole does; a line of several words may not, since the words that
// follow the number are one piece and not a word at a time. What has to break where the plain text breaks, as the label of a button or of a
// chip does, is not this line but the paragraph that those make (countedLabel).
//
// The row follows say and count and is made once: a counter that is made new has no number to roll from, so a line that is made again as its
// number changes does not roll it. What holds a line that changes (a button whose count goes up) has it follow, and does not make it again.
func Counted(k Ctx, say func() string, count func() int, style TextStyle, color Color) ui.Element {
	return counted(k, say, count, style, func() Color { return color }, 2, linePieces)
}

// lineCut is a line cut at its number, and the room that is needed so that the line rests as the text that says it whole does.
//
// A text that is set whole puts the words, the whitespace between them and the number, and the number in one run of characters, and a line
// that is made of the words and the number apart is not set so by what the engine does with whitespace. It does not measure the whitespace
// at the end of a text (a text of `New · ` is as wide as one of `New ·`), so the number would be drawn a space too far to the left; and it
// sets the whitespace at the start of a text in the font of the words that follow it, which is not the font that it has after a number (the
// space before `个版本` is a dp wider on its own than after `12`), so the words after the number would be drawn a dp to the right; and a
// space that is next to a box that stands for the number is set in the font that the box takes, and not kerned with the digit that comes
// after it. What a line needs is worked out from where the line that is set whole puts its characters, in two forms, for the two ways that a
// line is made (lineKind):
//
//   - a line of pieces, the words and the number each a text of their own, keeps the texts that the line is cut into, whitespace and all,
//     which the census and the tests of the screens read as the line cuts them: the room is the padding of the words before the number
//     (gapBefore), which stays with them where a line wraps, and the margin of the number (gapAfter), which is negative where the
//     whitespace of the words after it is wider on its own than in the line. A line of pieces that wraps right after its number begins its
//     next line with the whitespace that the words after it start with;
//   - a paragraph with the number in it for a box (countedText) is given the words without the whitespace that touches the number (head,
//     rest), and the room that the line gives it is the margin of the words at their side of the number (jointBefore, joint), which a line
//     that wraps drops at its start and its end as it does a space.
type lineCut struct {
	// ok says that the line says the number; where it does not it is one text, in before.
	ok bool
	// before and after are the words before the number and after it, and number is the number as the line writes it (SplitNumber); head
	// is before without the whitespace that ends it, and rest is after without the whitespace that starts it; jointBefore and joint are the
	// room in dp that this whitespace takes as the line is set whole, between head and the number and between the number and rest, which
	// is what a paragraph that has the number in it for a box gives the words beside the box instead of the whitespace (countedText).
	before, number, after, head, rest string
	jointBefore, joint                float32
	// gapBefore is the room in dp that the words before the number lack for the number to be where the line puts it, and gapAfter the room
	// that the words after the number lack for their first character to be where the line puts it. Each is 0 where no whitespace touches
	// the number on that side.
	gapBefore, gapAfter float32
}

// cutLine is line cut at the number n, and the room of its pieces, for a style at a scale of the text. It reads nothing that changes but
// what it is given and the text system that shapes the line.
func (k Ctx) cutLine(line string, n int, style TextStyle, scale float32) lineCut {
	return k.cutLineBy(line, n, firstNumber, style, scale)
}

// cutLineBy is cutLine for a line whose number is found by a rule (numberRule).
func (k Ctx) cutLineBy(line string, n int, rule numberRule, style TextStyle, scale float32) lineCut {
	before, number, after, ok := splitNumberBy(line, n, rule)
	if !ok {
		return lineCut{before: line, head: line}
	}
	cut := lineCut{ok: true, before: before, number: number, after: after, head: strings.TrimRightFunc(before, unicode.IsSpace), rest: strings.TrimLeftFunc(after, unicode.IsSpace)}
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(after)
	spaceBefore, spaceAfter := before != "" && unicode.IsSpace(last), after != "" && unicode.IsSpace(first)
	if !spaceBefore && !spaceAfter {
		return cut
	}
	attrs := textAttrs(style, scale, false)
	whole := k.layout(line, attrs, 0)
	at := func(l *ui.TextLayout, runes int) float32 {
		x, _, _ := l.CaretAt(ui.TextCaretPosition{Index: runes})
		return x
	}
	start := utf8.RuneCountInString(before)
	end := start + utf8.RuneCountInString(number)
	if spaceBefore {
		own, _ := k.shape(before, attrs, 0)
		cut.gapBefore = max(at(whole, start)-own, 0)
		cut.jointBefore = at(whole, start) - at(whole, utf8.RuneCountInString(cut.head))
	}
	if spaceAfter {
		// The first character of the words after the number that is not whitespace: where the line puts it from the end of the number, and
		// where the words put it from their own start.
		space := utf8.RuneCountInString(after) - utf8.RuneCountInString(cut.rest)
		cut.joint = at(whole, end+space) - at(whole, end)
		cut.gapAfter = cut.joint - at(k.layout(after, attrs, 0), space)
	}
	return cut
}

// numberWidth is how wide the number that a line writes is as a counter has it: each digit as wide as the widest digit, and the separators
// of its groups as they measure.
func (k Ctx) numberWidth(number string, style TextStyle, scale float32) float32 {
	var widest, width float32
	for d := '0'; d <= '9'; d++ {
		w, _ := k.shape(string(d), digitAttrs(style, scale), 0)
		widest = max(widest, w)
	}
	for _, r := range number {
		if r >= '0' && r <= '9' {
			width += widest
			continue
		}
		w, _ := k.Measure(string(r), style, scale, 0)
		width += w
	}
	return width
}

// saidWidth is how wide a label is, in dp, at a scale of the text: as its text measures where it says no number that rolls (count is nil
// then, or the label says none), and as the line that Counted makes is where it does, as it rests: the words as they measure, the room that
// the whitespace around the number takes as the label is set whole (lineCut), and the number as a counter has it: the digits each as wide
// as the widest digit, which differs a little from the whole text where the digits of the font are not all as wide, and the
// separators of its groups as they measure. What lays out by the width of a label, as the fit of a group of buttons does, reads it so, and
// is as wide as the label that is drawn, and not a dp less. It reads count, which a binding that calls it follows.
func (k Ctx) saidWidth(label string, count func() int, style TextStyle, scale float32) float32 {
	if count != nil {
		if cut := k.cutLine(label, count(), style, scale); cut.ok {
			width := cut.gapBefore + cut.gapAfter + k.numberWidth(cut.number, style, scale)
			for _, words := range []string{cut.before, cut.after} {
				if words != "" {
					w, _ := k.Measure(words, style, scale, 0)
					width += w
				}
			}
			return width
		}
	}
	w, _ := k.Measure(label, style, scale, 0)
	return w
}

// lineKind is how a line that says a number registers for the census and shows itself to assistive technology.
type lineKind int

const (
	// linePieces is a line of pieces: its words and its number each a text of their own, in a row that wraps, and each registers as the text
	// that it is, as the label of a control does; the control that holds the line is what is named by it.
	linePieces lineKind = iota
	// lineText is a line that is one paragraph of text with the number in it: it wraps at its words as the text that says it whole does, is
	// the same picture as that text where it rests, registers once for the census, as the one text that a label of it is, with the whole line as
	// its text, and is read by assistive technology as that text: the title of an item of a list, and the label of a button or of a chip.
	lineText
	// lineHeading is lineText marked as the title of a group (Node.Heading), which the census holds to the rules of a title: that of a group.
	lineHeading
	// lineSubtitle is lineText for the subtitle of an item, which says its count first and may have other numbers after it, a version among
	// them: its number is found by the rule of such a line (leadingNumber).
	lineSubtitle
)

// whole says that the line is one paragraph of text, and one text for the census and for assistive technology, and not pieces.
func (kind lineKind) whole() bool { return kind != linePieces }

// rule is how the number of a line of this kind is found in its text.
func (kind lineKind) rule() numberRule {
	if kind == lineSubtitle {
		return leadingNumber
	}
	return firstNumber
}

// countedLabel is the label of a control that says a number that changes, as a button, a chip or a segment of a group does: the line that
// rolls the number (counted, which shrinks as the plain label does) while the label says one, and what plain makes while it says none. The
// line is made once while the label says a number, and follows it, so that the number rolls; it is made again only when the label stops
// saying one, or starts to, which is not a roll.
//
// A label that wraps (lines is 0, as that of a button and of a chip is) is one paragraph with the number in it (lineText), so that it breaks
// where the plain label breaks, at every width and at every size of text, but inside its number, which is a box: a label that is made of
// pieces would break by them, and put the words that follow the number on a line of their own where the plain label has them beside it. The
// control has the one text, the whole label, for the census, as a plain label has. A label of a single line (lines is 1, as that of a segment
// is) does not wrap, and is cut in its pieces.
func countedLabel(k Ctx, say func() string, count func() int, style TextStyle, ink func() Color, lines int, plain func()) {
	kind := linePieces
	if lines == 0 {
		kind = lineText
	}
	ui.Show(func() bool { _, _, ok := SplitAtNumber(say(), count()); return ok }, func() {
		counted(k, say, count, style, ink, lines, kind).Style(s.Shrink(1))
	}, plain)
}

// counted is Counted in a colour that it follows, and in the room that the line has. For a line of pieces, where lines is more than 1 the
// pieces are cut at that many lines (a line of a list is cut at two), where it is 1 the line is of a single line that does not wrap, and
// ends with an ellipsis where it has not the room, as the label of a segment of a group does, and where it is 0 the pieces go on as many
// lines as they need. A paragraph (countedText) goes on as many as its words need, as the plain text of a title or of the label of a button does,
// where lines is 0, and is cut at that many lines, with an ellipsis, where it is more (the subtitle of an item, SubtitleLines).
//
// The kind says how the line is made, and how it registers for the census and is read by assistive technology (lineKind): a line of pieces,
// the words and the number each a text that registers as it is, or the one text that a title or the label of a control is, a paragraph with the
// number in it (countedText).
func counted(k Ctx, say func() string, count func() int, style TextStyle, ink func() Color, lines int, kind lineKind) ui.Element {
	if kind.whole() {
		return countedText(k, say, count, style, ink, kind, lines)
	}
	// The line as it is cut now, which is worked out once as the line, the count or the text scale change, and not for each of the pieces.
	cut := ui.NewMemoFunc(func() lineCut { return k.cutLine(say(), count(), style, k.TextScale()) }, func(a, b lineCut) bool { return a == b })
	words := []LabelOption{Breakable()}
	row := ui.Row().Style(s.Gap(0), s.GapY(0), s.Align(s.Center))
	switch {
	case lines == 1:
		words = []LabelOption{Lines(1)}
	case lines > 1:
		words = append(words, Lines(lines))
		row.Style(s.Wrap(true))
	default:
		row.Style(s.Wrap(true))
	}
	// A word of the line is a label that gives way where the line has not the room, as the whole line of a single line does.
	word := func(text func() string) ui.Element {
		piece := Label(k, text, style, ink, words...)
		if lines == 1 {
			piece.Style(s.Shrink(1))
		}
		return piece
	}
	// The number that the counter rolls is the one that the line writes, with the separators of its groups of digits. It is the one that
	// the line wrote last where it writes none, which is the line that the counter goes with, in the frame that it is made again in.
	var written string
	number := func() string {
		if c := cut.Get(); c.ok {
			written = c.number
		}
		return written
	}
	row.Label(say)
	row.Children(func() {
		// What comes before the number is the whole line where there is none. The room of the whitespace between it and the number is its
		// padding, so that it stays with it where the line wraps.
		ui.Show(func() bool { c := cut.Get(); return !c.ok || c.before != "" }, func() {
			word(func() string { return cut.Get().before }).Style(s.PaddingRight(func() float32 { return cut.Get().gapBefore }))
		})
		ui.Show(func() bool { return cut.Get().ok }, func() {
			numberCounter(k, number, style, ink, false).Style(s.MarginRight(func() float32 { return cut.Get().gapAfter }))
		})
		ui.Show(func() bool { c := cut.Get(); return c.ok && c.after != "" }, func() {
			word(func() string { return cut.Get().after })
		})
	})
	return row
}

// countedText is the line of a title or of a subtitle (lineText, lineHeading, lineSubtitle): one paragraph of text, with the number in it as a box that stands on the baseline
// of the line, as the words of a text wrap around an inline object. It wraps where the text that says the line whole wraps, at its words, and
// takes the room that text takes; and what the engine does with whitespace and with the script of the words around the number, which a line of
// pieces has to make up for (lineCut), is its own, but for the whitespace beside the number: a space next to the box is shaped in the font that
// the box takes, which is not the one that the line gives it (a space between a Chinese word and a number is a dp wider beside a box), and a
// space is kerned with the digit that follows it. So the words beside the number are given no whitespace, and the room that the line gives
// it is the margin of the words, at their side of the number (lineCut.jointBefore, lineCut.joint), which a line that wraps drops at its start
// and its end as it does a space. Where it rests it is the picture of the text that says the line whole, to the pixel.
//
// The box is as high as a line of the style and stands so that the characters drawn in it are on the baseline of the paragraph, whose
// line it does not make higher: the box that the text lays out is the font's own, and the room that a fixed line has above and below it is
// taken off the margins of the box. The line registers once, as the one text of the whole line, as a label of it does, and is named by it; the
// number is left out of what assistive technology reads, as it is drawn.
//
// What the paragraph does not do as the text that says the line whole does is break inside its number: the number is one box. Where a line
// has not the room for it beside the words before it, the number goes on a line of its own, whole, as a word that does not fit goes, and where
// it is wider than the room of the line (a number of seven digits at 200 % of the text in a window of 240 dp) it is wider than its line, where
// the text would break its digits; and a line that has to wrap at the brackets that touch the number (`版本（12）` in a room of two characters)
// may put them apart from it, where the breaks of a line around a box are not those of the text that says it whole. In the windows that the
// applications are drawn at (320 dp and wider), at the sizes of text that they hold the budgets for (up to 225 %), neither comes up, and the
// two are the same picture, wrapped or not (list_count_test.go, counted_header_test.go).
func countedText(k Ctx, say func() string, count func() int, style TextStyle, ink func() Color, kind lineKind, lines int) ui.Element {
	env := k.Env
	cut := ui.NewMemoFunc(func() lineCut { return k.cutLineBy(say(), count(), kind.rule(), style, k.TextScale()) }, func(a, b lineCut) bool { return a == b })
	var written string
	number := func() string {
		if c := cut.Get(); c.ok {
			written = c.number
		}
		return written
	}
	// Where the box stands: the shift puts the baseline of the characters of the box on the baseline of the text, and the margin takes the
	// room that a fixed line leaves above and below the font from the box, which a box as high as the line would make the line higher by.
	type stand struct{ shift, margin float32 }
	box := ui.NewMemoFunc(func() stand {
		scale := k.TextScale()
		l := k.layout("0", textAttrs(style, scale, false), 0)
		var ascent, descent float32
		if len(l.Lines) > 0 {
			ascent, descent = l.Lines[0].Ascent, l.Lines[0].Descent
		}
		line := style.Line * scale
		half := (line - ascent - descent) / 2
		return stand{shift: half + ascent - line, margin: -max(half, 0)}
	}, func(a, b stand) bool { return a == b })
	para := ui.RichText(func() {
		ui.Show(func() bool { c := cut.Get(); return !c.ok || c.head != "" }, func() {
			ui.Text(func() string { return cut.Get().head }).Style(s.MarginRight(func() float32 { return cut.Get().jointBefore }))
		})
		ui.Show(func() bool { return cut.Get().ok }, func() {
			numberCounter(k, number, style, ink, true).Style(
				s.BaselineShift(func() float32 { return box.Get().shift }),
				s.Margin(func() s.Edges {
					// Whitespace that has no words before it, as a line that starts with a space has, is the room of the box and not of a run of words that is not
					// there: the plain text keeps the space at the start of its line, and so does the paragraph.
					lead := float32(0)
					if c := cut.Get(); c.ok && c.head == "" {
						lead = c.jointBefore
					}
					return s.Edges{Top: box.Get().margin, Bottom: box.Get().margin, Left: lead}
				})).AccessHidden(true)
		})
		ui.Show(func() bool { c := cut.Get(); return c.ok && c.rest != "" }, func() {
			ui.Text(func() string { return cut.Get().rest }).Style(s.MarginLeft(func() float32 { return cut.Get().joint }))
		})
	})
	para.Style(
		s.FontSize(func() float32 { return style.Size * env.theme.Get().TextScale }),
		s.FontWeight(s.Weight(style.Weight)),
		s.FixedLineHeight(func() float32 { return style.Line * env.theme.Get().TextScale }),
		s.TextColor(func() s.Color { return ink().In(env.theme.Get()) }),
		s.MinWidth(0), s.MaxWidth(s.Percent(100)))
	if Tracking != 0 {
		para.Style(s.LetterSpacing(func() float32 { return Tracking * style.Size * env.theme.Get().TextScale }))
	}
	// A paragraph that is cut at lines ends the last with an ellipsis, and is cut as the plain label that has them is (Lines): one line is a line
	// that gives way to what is beside it, and more are the lines that the text may have.
	switch {
	case lines == 1:
		para.Style(s.SingleLine(true))
	case lines > 1:
		para.Style(s.MaxLines(lines))
	}
	// A paragraph is a text for assistive technology, as the plain label of the line is, and is named by the whole line; the title of a group is
	// given its role by its maker.
	para.Label(say)
	// The digits of the counter are no text of the census, which reads the line whole; what the counter shows is the node's Counted, so that what
	// reads the census can tell a line that rolls its number from one that says it in a plain text.
	node := Node{Role: RoleText, Size: style.Size, Weight: style.Weight, Heading: kind == lineHeading}
	if lines > 1 {
		node.Lines = lines
	}
	en := k.register(para, node, liveNode{
		text: say, color: func() s.Color { return ink().In(env.theme.Get()) },
		counted: func() string {
			if c := cut.Get(); c.ok {
				return c.number
			}
			return ""
		},
	})
	// The census holds a line that is cut to what it needs, as it does the plain label: the lines that the text says whole takes in the room that the paragraph has.
	if en != nil && lines >= 1 {
		en.measure = func(p *ui.Painter, r ui.Rect, n *Node) {
			attrs := textAttrs(style, ui.Untrack(func() float32 { return env.theme.Get().TextScale }), false)
			if lines == 1 {
				n.Natural = p.ShapeText(n.Text, attrs, 0).Width
				return
			}
			n.Needs = len(p.ShapeText(n.Text, attrs, r.W).Lines)
		}
	}
	paints(k, para, en, nil, nil)
	return para
}

// numberCounter is the counter of the number that a line writes, as it writes it (`1,234`): it rolls the characters of the number, from the
// right, place by place, as counterOf rolls a number: the separators of its groups stand where they are while the digits around them change,
// and come with the digit of the thousand that they belong to and go with it. The digits travel upwards where the number is beyond the one
// before it (numberGrows). Where unregistered is set it registers no text of its own for the census, as the line that it is part of is one.
func numberCounter(k Ctx, number func() string, style TextStyle, ink func() Color, unregistered bool) ui.Element {
	return rolling(k, rollSpec[string]{
		value: number, source: number, say: func(text string) string { return text }, later: numberGrows,
		style: style, ink: ink, unregistered: unregistered,
		scale: func(scale float32) float32 { return scale },
	})
}
