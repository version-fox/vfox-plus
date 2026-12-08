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
	"reflect"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// taskPage is the page of a task, opened from the list of tasks: its title and status,
// and the detail that a row shows under it, with more of its output. The page's
// name is the ID of the task.
func (r *Root) taskPage(k kit.Ctx, page app.Page) {
	id, err := strconv.Atoi(page.Name)
	if err != nil {
		kit.StatusMessage(k, func() kit.StatusSpec {
			return kit.StatusSpec{Icon: "error", IsError: true, Title: tr("phoneErrNotFound")}
		})
		return
	}
	cs := k.Colors()
	res := r.src.task.use(k, id)
	task := res.SelectFunc(func(res *app.Resource[remote.Task]) remote.Task {
		task, _ := res.Value()
		return task
	}, func(a, b remote.Task) bool { return reflect.DeepEqual(a, b) })
	kit.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(16, 16, 24, 16), s.Gap(12)).Children(func() {
			ui.Show(func() bool { return partOf(res.Get()) == partReady }, func() {
				kit.Label(k, func() string { return taskTitle(task.Get()) }, kit.Emph(kit.TitleLarge), cs.OnSurface, kit.Breakable())
				statusColor := func() kit.Color {
					if task.Get().Status == remote.TaskFailed {
						return cs.Error
					}
					return cs.OnSurfaceVariant
				}
				kit.Label(k, func() string { return taskStatusText(task.Get()) }, kit.Type(kit.BodyLarge), statusColor, kit.Breakable())
				ui.Show(func() bool { return taskActive(task.Get().Status) }, func() {
					taskProgress(k, task.Get)
				})
			})
			r.taskDetail(k, id, taskPageLines, false)
		})
	})
}
