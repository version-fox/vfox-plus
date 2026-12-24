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

package pages

// A line of words with a number in it that changes while it is watched (`3 versions`, `5 ready`): the number is a counter (kit.Counter), which
// rolls its digits as the number changes, and the line reads as a count that goes up or down and not as a text that is another one
// (docs/en/dev/design-system.md#the-primitives-of-motion). It costs nothing at rest: the counter draws its digits as a text does, and asks for
// frames only while it rolls.
//
// The words are what the language says, split around the number, so that a language that puts the number inside its sentence still reads right,
// and one that says another thing for one (`1 version`) or for none (`No version installed`) says it: the words are the line as it is said for
// the count that is now, cut at the number. A line with no such number is a text.

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// SplitAtNumber is text cut at the number n: the words before it and the words after it. It is the first n that is no part of another number
// (the `2` of `12 files` is not one, nor the `5` of `1.5 GB` or of `1,500`); ok is false where the text has none, as a text does that says
// `No version installed` for none, and for a number below none.
func SplitAtNumber(text string, n int) (before, after string, ok bool) {
	if n < 0 {
		return text, "", false
	}
	digits := strconv.Itoa(n)
	at := func(i int) byte {
		if i < 0 || i >= len(text) {
			return 0
		}
		return text[i]
	}
	digit := func(i int) bool { return at(i) >= '0' && at(i) <= '9' }
	// A number goes on over a point or a comma between digits, which `1.5` and `1,500` have, and a sentence that ends in a number does not.
	goesOn := func(next, beyond int) bool {
		return digit(next) || ((at(next) == '.' || at(next) == ',') && digit(beyond))
	}
	for from := 0; from <= len(text)-len(digits); {
		i := strings.Index(text[from:], digits)
		if i < 0 {
			break
		}
		i += from
		if end := i + len(digits); !goesOn(i-1, i-2) && !goesOn(end, end+1) {
			return text[:i], text[end:], true
		}
		from = i + 1
	}
	return text, "", false
}

// Counted makes the line that say gives, in a style and a colour of the scheme, whose number count gives rolls as it changes. The line is a
// row of the words and the counter, which wrap as a text does, named for assistive technology and for the tests and the census that read what a
// window says by the whole line, as a text would be. count is the number that is in the line, or below none where the line says none.
func Counted(k kit.Ctx, say func() string, count func() int, style kit.TextStyle, color kit.Color) ui.Element {
	cut := func() (before, after string, ok bool) { return SplitAtNumber(say(), count()) }
	row := ui.Row().Style(s.Wrap(true), s.Gap(0), s.GapY(0), s.Align(s.Center))
	row.Label(say)
	row.Children(func() {
		// What comes before the number is the whole line where there is none.
		ui.Show(func() bool { before, _, ok := cut(); return !ok || before != "" }, func() {
			kit.Label(k, func() string {
				if before, _, ok := cut(); ok {
					return before
				}
				return say()
			}, style, color, kit.Lines(2), kit.Breakable())
		})
		ui.Show(func() bool { _, _, ok := cut(); return ok }, func() {
			kit.Counter(k, count, style, color)
		})
		ui.Show(func() bool { _, after, ok := cut(); return ok && after != "" }, func() {
			kit.Label(k, func() string { _, after, _ := cut(); return after }, style, color, kit.Lines(2), kit.Breakable())
		})
	})
	return row
}
