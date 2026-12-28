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
	"strconv"

	"github.com/egoist/mygo/ui"
)

// CountedMost is the largest count that a capped counter says in digits: a larger one is said as 999+, as the badge of a destination
// of the navigation does.
const CountedMost = 999

// countWords is what a capped counter says of a count: its digits, and 999+ for one beyond CountedMost.
func countWords(n int) string {
	if n > CountedMost {
		return strconv.Itoa(CountedMost) + "+"
	}
	return strconv.Itoa(n)
}

// CounterCapped is Counter for what has a room that does not grow with the text of the system, as the badge of a destination of the
// navigation has: its digits are as large as the text scale of the system makes them, and no larger than scaleCap (ScaleCap of a
// label), and its height and its width follow that size; a count beyond CountedMost is said as 999+. It rolls the digits as Counter
// does (the places, their travel and their fade are those of AppendRoll), and is as expensive: nothing at rest, a frame in each
// frame that it rolls. fade, where it is not nil, is how strongly the digits are drawn, from 0 to 1, which they follow: the badge of
// a destination has them come with the pill that grows under them (a digit is drawn at the size of its text and never scaled, since
// text under a scale makes a font for each of the sizes that it passes through, docs/en/dev/memory.md#motion-and-memory).
func CounterCapped(k Ctx, value func() int, style TextStyle, color Color, scaleCap float32, fade func() float32) ui.Element {
	env := k.Env
	return rolling(k, rollSpec[int]{
		value: value,
		// The roll follows the theme as well as the count, as that of the badge always has, so that a count that never changes still has
		// the watch follow something.
		source: func() int { env.theme.Get(); return value() },
		say:    countWords, later: grows,
		style: style, ink: func() Color { return color },
		scale: func(scale float32) float32 {
			if scaleCap > 0 {
				return min(scale, scaleCap)
			}
			return scale
		},
		fade: fade,
	})
}
