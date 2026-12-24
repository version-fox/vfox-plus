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

// The line under the title of the dock, for a task that runs or waits: how it stands, and how many others run and wait (`Downloading 42% · 1 more running · 2
// queued`). Its numbers are counters (kit.Counter), which roll their digits as the number changes, as the others that run end and the others that wait begin:
// the line reads as a count that goes down, and not as a text that is another one.
//
// The line is a row of the words, which wrap as a text does, and of the counters. The words are what the language says, split around their number, so that a
// language that puts the number inside its sentence (`另有 1 个运行中`) still reads right. The row is named, for assistive technology and for the tests and
// the census that read what a window says, by the whole line, as a text would be (docs/en/dev/design-system.md#the-tasks-and-the-dock).

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// countMark stands for the number of a translated text, where the text is split around it (around).
const countMark = "\uE000"

// around is the text of key, which has a count, as it reads before its number and after it. The two are empty where the text has no words on that side.
func around(text Text, key string) (before, after string) {
	before, after, _ = strings.Cut(text(key, "count", countMark), countMark)
	return before, after
}

// dockLine makes the line of the dock for a task that runs or waits, as dockWords says it, out of the words that shown gives and the counts that it holds.
func dockLine(k kit.Ctx, text Text, shown func() docked) {
	cs := k.Colors()
	style, color := kit.Type(kit.BodySmall), cs.OnSurfaceVariant
	row := ui.Row().Style(s.Wrap(true), s.Gap(2), s.GapY(0), s.Align(s.Center))
	row.Label(func() string { _, detail := dockWords(text, shown()); return detail })
	row.Children(func() {
		// words are some words of the line, and nothing for words that are empty; more says that a part of the line follows them, which they take a middle dot
		// to.
		words := func(say func() string, more func() bool) {
			said := func() string {
				w := say()
				if w != "" && more() {
					return w + " ·"
				}
				return w
			}
			ui.Show(func() bool { return said() != "" }, func() {
				kit.Label(k, said, style, color, kit.Lines(2), kit.Breakable())
			})
		}
		others := func() bool { d := shown(); return d.running > 0 || d.queued > 0 }
		words(func() string { return shown().about.Doing(text) }, others)
		// part is the number of a kind of other tasks, between the words that the language puts before it and after it.
		part := func(key string, number func(docked) int, more func(docked) bool) {
			ui.Show(func() bool { return number(shown()) > 0 }, func() {
				words(func() string { before, _ := around(text, key); return before }, func() bool { return false })
				kit.Counter(k, func() int { return number(shown()) }, style, color)
				words(func() string { _, after := around(text, key); return after }, func() bool { return more(shown()) })
			})
		}
		part("tasksDockRunning", func(d docked) int { return d.running }, func(d docked) bool { return d.queued > 0 })
		part("tasksDockQueued", func(d docked) int { return d.queued }, func(docked) bool { return false })
	})
}
