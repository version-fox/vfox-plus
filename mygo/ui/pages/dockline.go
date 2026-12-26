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
// queued`). Its numbers roll their digits as the number changes, as the others that run end and the others that wait begin: the line reads as a count that goes
// down, and not as a text that is another one. A count of a thousand and more is written as the language writes it (`1,234 queued`) and rolls place by place, its
// separator staying.
//
// The line is a row of the words of how it stands and of a line for each count (kit.Counted). The row wraps between those parts, so that a number goes to the next
// line with its words and is never left at the end of one apart from them (`1 more running ·` goes whole), which at the narrowest widths and the largest text can take
// the line one row more than a row of the words and the numbers each apart would. A line of a count is the text that the language says for its number, whole, which
// the kit cuts at the number that the text writes (kit.SplitNumber), so that a language that puts the number inside its sentence (`另有 1 个运行中`) still reads right,
// and a number with separators is drawn as the text writes it. The row is named, for assistive technology and for the tests and the census that read what a window
// says, by the whole line, as a text would be (docs/en/dev/design-system.md#the-tasks-and-the-dock).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// dockLine makes the line of the dock for a task that runs or waits, as dockWords says it, out of the words that shown gives and the counts that it holds.
func dockLine(k kit.Ctx, text Text, shown func() docked) {
	cs := k.Colors()
	style, color := kit.Type(kit.BodySmall), cs.OnSurfaceVariant
	row := ui.Row().Style(s.Wrap(true), s.Gap(2), s.GapY(0), s.Align(s.Center))
	row.Label(func() string { _, detail := dockWords(text, shown()); return detail })
	row.Children(func() {
		// How it stands, and a middle dot after it where the count of others follows.
		said := func() string {
			d := shown()
			doing := d.about.Doing(text)
			if doing != "" && (d.running > 0 || d.queued > 0) {
				return doing + " ·"
			}
			return doing
		}
		ui.Show(func() bool { return said() != "" }, func() {
			kit.Label(k, said, style, color, kit.Lines(2), kit.Breakable())
		})
		// part is the line of the number of a kind of other tasks, as the language says it; more says that a part of the line follows it, which it takes a middle dot to.
		part := func(key string, number func(docked) int, more func(docked) bool) {
			ui.Show(func() bool { return number(shown()) > 0 }, func() {
				kit.Counted(k, func() string {
					d := shown()
					line := text(key, "count", number(d))
					if more(d) {
						line += " ·"
					}
					return line
				}, func() int { return number(shown()) }, style, color)
			})
		}
		part("tasksDockRunning", func(d docked) int { return d.running }, func(d docked) bool { return d.queued > 0 })
		part("tasksDockQueued", func(d docked) int { return d.queued }, func(docked) bool { return false })
	})
}
