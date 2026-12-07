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

// The dock of the tasks, at the bottom of the pages, as the desktop draws it
// (pages.TaskDock): what runs on the computer, in whatever environment, and the newest
// failure that the person has not seen. It opens the list of tasks, and it is on every
// page but the overview, whose activity says what runs, and the pages that show the
// tasks.

import (
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// taskQueue is the queue of the tasks of the computer, as the dock reads it.
type taskQueue struct {
	root *Root
}

// queue is the queue of the tasks that the dock shows.
func (r *Root) queue() pages.Queue[remote.Task] {
	return taskQueue{root: r}
}

// Tasks are the tasks that the computer lists, of every environment.
func (q taskQueue) Tasks() []remote.Task {
	tasks, _ := q.root.service.Tasks().Value()
	return tasks
}

// Task is what the decision of the dock reads of a task.
func (q taskQueue) Task(task remote.Task) pages.Task { return pageTask(task) }

// About is what the dock says of a task, with its environment on a computer that has
// more than one.
func (q taskQueue) About(task remote.Task) pages.TaskInfo {
	about := taskInfo(task)
	about.Place = q.root.taskPlace(task)
	return about
}

// Unseen reports whether the person has not seen the failure of a task.
func (q taskQueue) Unseen(task remote.Task) bool { return q.root.service.Unseen(task) }

// Cancel has the computer cancel a task.
func (q taskQueue) Cancel(task remote.Task) { q.root.taskCancel(task.ID) }

// SeeFailures takes every failure as seen.
func (q taskQueue) SeeFailures() { q.root.service.SeeFailures() }

// OpenTasks shows the list of the tasks.
func (q taskQueue) OpenTasks() { q.root.openTasks() }

// pageTask is what the decisions of the pages read of a task of the computer.
func pageTask(task remote.Task) pages.Task {
	return pages.Task{ID: task.ID, Status: pages.Status(task.Status)}
}

// taskInfo is what the pages say of a task of the computer, but its place: its title,
// how far its download has come, and what vfox said of a failure.
func taskInfo(task remote.Task) pages.TaskInfo {
	about := pages.TaskInfo{Task: pageTask(task), Title: taskTitle(task), Progress: -1, Error: task.ErrorMessage}
	if task.Progress != nil {
		about.Progress = *task.Progress
	}
	return about
}

// taskStateText says how a task that waits or runs stands, as the dock says it
// (pages.TaskInfo.Doing): that it waits, how far its download has come, or that it runs.
func taskStateText(task remote.Task) string {
	return taskInfo(task).Doing(i18n.Text)
}

// dockSays reports whether the page shown has a dock that says the failure of task,
// which a message would only say again.
func (r *Root) dockSays(task remote.Task) bool {
	if r.app.Screen() != app.ScreenTabs {
		return false
	}
	here := tabHasDock(r.app.Tab())
	if page, ok := r.app.Top(); ok {
		here = pageHasDock(page.Kind)
	}
	if !here {
		return false
	}
	content, shown := pages.Showing(r.queue())
	return shown && content.Failed && content.Task.ID == task.ID && content.Task.CreatedAt == task.CreatedAt
}

// taskDock draws the dock at the bottom of a page that has it (pages.TaskDock), which
// opens when there is something to show and shuts when there is not. bottom is the room
// under it.
func (r *Root) taskDock(k kit.Ctx, here bool, bottom float32) {
	dock, _ := pages.TaskDock(k, i18n.Text, r.queue(), &r.dock, here, pages.DockInset{Top: 8, Side: 16, Bottom: bottom})
	if box := dock.Bounds(); box.H > 0 {
		_, height := k.Size()
		r.dockRoom = max(r.dockRoom, height-box.Y)
	}
}

// openTasks shows the list of tasks above the page shown.
func (r *Root) openTasks() {
	r.app.Push(app.Page{Kind: app.PageTasks})
}
