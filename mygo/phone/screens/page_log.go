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

package screens

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// logPage is the complete output of a task, as the computer kept it. A long log is
// shown by its newest lines (see logPageLines and logPageBytes), and the page says
// how many lines it left out; the copy button copies what is shown. A task whose
// complete output the computer did not keep says so.
func (r *Root) logPage(k kit.Ctx, page app.Page) {
	id, err := strconv.Atoi(page.Name)
	if err != nil {
		kit.StatusMessage(k, func() kit.StatusSpec {
			return kit.StatusSpec{Icon: "error", IsError: true, Title: tr("phoneErrNotFound")}
		})
		return
	}
	res := r.src.taskLog.use(k, id)
	// What the page shows: the log, that the computer kept none, why it failed, or that
	// it loads.
	const none = partLoading + 1
	shown := func() int {
		res := res.Get()
		part := partOf(res)
		if part == partFailed && app.KindOf(res.Err()) == app.KindNotFound {
			return none
		}
		return part
	}
	ui.DynamicOn(shown, func(part int) {
		switch part {
		case partReady:
			r.logShown(k, func() string {
				text, _ := res.Get().Value()
				return text
			})
		case none:
			ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				kit.StatusMessage(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "docs", Title: tr("phoneTaskLogNone")} })
			})
		case partFailed:
			ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				kit.StatusMessage(k, func() kit.StatusSpec {
					return kit.StatusSpec{Icon: "error", IsError: true, Title: tr("phoneFailed"), Body: noticeText(app.KindOf(res.Get().Err()))}
				})
			})
		default:
			ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				kit.LoadingMessage(k, "", msg("loading"))
			})
		}
	})
}

// logShown is the log that text gives, which it follows: its newest lines, with how
// many it leaves out, and the button that copies what it shows.
func (r *Root) logShown(k kit.Ctx, text func() string) {
	cs := k.Colors()
	tail := ui.NewMemo(func() taskOutput {
		tail, total, shown := logTail(text(), logPageLines, logPageBytes)
		return taskOutput{output: tail, total: total, shown: shown}
	})
	scroll := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Padding(8, 16, 0, 16), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { t := tail.Get(); return t.shown < t.total }, func() {
				note := func() string {
					t := tail.Get()
					return tr("phoneTaskLogTail", "shown", t.shown, "total", t.total)
				}
				kit.Label(k, note, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Lines(2), kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
			}, func() {
				ui.Spacer().Style(s.Grow(1))
			})
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "copy", Kind: kit.TonalButton, Label: tr("phoneTaskCopyLog"), Icon: "copy",
					OnClick: func() {
						taskCopy(tail.Peek().output)
						k.Env.ShowSnackbar(kit.Snack{Text: once("phoneCopied")})
					},
				}
			})
		})
		ui.Show(func() bool { return tail.Get().output == "" }, func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				kit.StatusMessage(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "docs", Title: tr("taskNoOutput")} })
			})
		}, func() {
			// The log follows its end, unless the user has scrolled up from it.
			followEnd(scroll, func() string { return tail.Get().output })
			kit.ScrollView().TrackScroll(scroll).Style(s.Grow(1), s.Shrink(1), s.Padding(0, 16, 16, 16)).Children(func() {
				kit.Label(k, func() string { return tail.Get().output }, kit.Type(kit.BodySmall), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable())
			})
		})
	})
}
