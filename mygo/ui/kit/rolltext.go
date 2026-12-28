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

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// RollText shows the text that value gives, which it follows, in a style and a colour of the scheme, and rolls the characters that change
// as it does, with the springs, the steps and the overshoot of Counter, whose builder it shares: a version that goes from `22.11.0` to
// `22.12.1` rolls the `1` that became a `2` and the `0` that became a `1`, and the characters between them and before them stay where
// they are, and a text that is longer or shorter than the one before it gets or loses places on the left, as a number does. The places are
// the runes of the text, set off from the right, RollStep apart.
//
// The characters travel upwards where the new text is beyond the old one, and downwards where it is before it: a text is beyond another
// when it has more characters, and where they have as many, when it comes after the other in the order of the characters (which is the
// order of the versions of one length, and of the numbers).
//
// It is for a short token, a version or a code, and not for a sentence: it draws the text a character at a time, in a cell of the width of
// the character (every digit has that of the widest), the characters that do not change too, and it keeps the width and the shape of what it
// has drawn for each of the characters that it has met, which is a handful for a version and would be a great many for a sentence. It is
// as wide as its places, as high as a line of its style, and takes the room of the longer of the two texts while it rolls. It is named for
// assistive technology, and read by the census of the screens, by the whole text, whatever it is rolling. It draws itself again in each
// frame that it rolls and in none while it rests; where the theme or the desktop asks for less motion the text changes at once.
func RollText(k Ctx, value func() string, style TextStyle, color Color) ui.Element {
	return rolling(k, rollSpec[string]{
		value: value, source: value, say: func(text string) string { return text }, later: follows,
		style: style, ink: func() Color { return color },
		scale: func(scale float32) float32 { return scale },
	})
}

// follows says that a text is beyond another, which has the characters of RollText travel upwards: it has more characters, or it has as many
// and comes after it in the order of the characters.
func follows(next, last string) bool {
	if n, l := utf8.RuneCountInString(next), utf8.RuneCountInString(last); n != l {
		return n > l
	}
	return next > last
}
