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

package ui

// The dock of the work that runs, under every page but the overview and the list
// of the tasks, which show it themselves (docs/en/dev/ui-spec.md#task-dock). The
// phone draws the same dock (pages.TaskDock), over the tasks that the computer lists.

import (
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// taskQueue is the queue of the tasks of every environment, as the dock reads it.
type taskQueue struct {
	app *App
}

// queue is the queue of the tasks that the dock shows.
func (a *App) queue() pages.Queue[*state.VfoxTask] {
	return taskQueue{app: a}
}

// Tasks are the tasks of every environment.
func (q taskQueue) Tasks() []*state.VfoxTask { return q.app.workspace.Tasks.Tasks() }

// Task is what the decision of the dock reads of a task.
func (q taskQueue) Task(task *state.VfoxTask) pages.Task { return pageTask(task) }

// About is what the dock says of a task, with its environment on a computer that has
// more than one.
func (q taskQueue) About(task *state.VfoxTask) pages.TaskInfo {
	about := q.app.taskInfo(task)
	about.Place = q.app.taskPlace(task)
	return about
}

// taskInfo is what the pages say of a task, but its place: its title, how far its
// download has come, and what vfox said of a failure.
func (a *App) taskInfo(task *state.VfoxTask) pages.TaskInfo {
	about := pages.TaskInfo{Task: pageTask(task), Title: a.taskTitle(task.Command), Progress: -1}
	if progress, ok := task.Progress(); ok {
		about.Progress = progress
	}
	about.Error, _ = task.ErrorMessage()
	return about
}

// Unseen reports whether the failure of a task was not seen.
func (q taskQueue) Unseen(task *state.VfoxTask) bool { return !q.app.shell.seenFailures[task.ID] }

// Cancel cancels a task.
func (q taskQueue) Cancel(task *state.VfoxTask) { q.app.workspace.Tasks.Cancel(task) }

// SeeFailures takes every failure as seen.
func (q taskQueue) SeeFailures() { q.app.seeTasks() }

// OpenTasks shows the list of the tasks.
func (q taskQueue) OpenTasks() { q.app.showTasks() }

// news is what the dock says now (pages.Showing): the newest task that runs, else the
// first that waits, else the newest failure that was not seen, and whether there is any.
func (a *App) news() (pages.Dock[*state.VfoxTask], bool) {
	return pages.Showing(a.queue())
}

// pageTask is what the decisions of the pages read of a task of the queue.
func pageTask(task *state.VfoxTask) pages.Task {
	return pages.Task{ID: task.ID, Status: pages.Status(task.Status())}
}

// seeTasks takes every failure there is as seen.
func (a *App) seeTasks() {
	seen := map[int]bool{}
	for _, task := range a.workspace.Tasks.Tasks() {
		if task.Status() == state.TaskFailed {
			seen[task.ID] = true
		}
	}
	a.shell.seenFailures = seen
}

// docked reports whether the page that shows has the dock: the overview and the
// list of the tasks show the work themselves.
func (a *App) docked() bool {
	return a.shell.destination != destOverview && a.shell.destination != destTasks
}

// dockSays reports whether the dock of the page that shows says that task failed,
// which a snack bar would only say again.
func (a *App) dockSays(task *state.VfoxTask) bool {
	if !a.docked() {
		return false
	}
	news, shown := a.news()
	return shown && news.Failed && news.Task == task
}

// taskDock shows the dock under a page, where the page has one and there is news,
// with the margin in dp at its sides (pages.TaskDock), and tells the snack bars how
// high it is.
func (a *App) taskDock(k kit.Ctx, margin float32) {
	dock, shown := pages.TaskDock(k, a.T, a.queue(), &a.pages.dock, a.docked(), pages.DockInset{Top: gapS, Side: margin})
	dock.Shrink(0)
	if !shown {
		a.env.Dock = 0
		return
	}
	dock.Draw(func(_ *mui.Painter, r mui.Rect) { a.env.Dock = r.H })
}
