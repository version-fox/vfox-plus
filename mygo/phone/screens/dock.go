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
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// taskQueue is the queue of the tasks of the computer, as the dock reads it: what it
// reads of the model, a binding of the dock follows.
type taskQueue struct {
	root *Root
	// place names the environment of a task.
	place func(remote.Task) string
}

// queue is the queue of the tasks that the dock of a page of k shows.
func (r *Root) queue(k kit.Ctx) pages.Queue[remote.Task] {
	return taskQueue{root: r, place: r.taskPlaces(k)}
}

// Tasks are the tasks that the computer lists, of every environment.
func (q taskQueue) Tasks() []remote.Task {
	return q.root.tasks.Get().Tasks
}

// Task is what the decision of the dock reads of a task.
func (q taskQueue) Task(task remote.Task) pages.Task { return pageTask(task) }

// About is what the dock says of a task, with its environment on a computer that has
// more than one.
func (q taskQueue) About(task remote.Task) pages.TaskInfo {
	about := taskInfo(task)
	about.Place = q.place(task)
	return about
}

// Unseen reports whether the person has not seen the failure of a task.
func (q taskQueue) Unseen(task remote.Task) bool {
	return slices.Contains(q.root.tasks.Get().Unseen, task.ID)
}

// Cancel has the computer cancel a task.
func (q taskQueue) Cancel(task remote.Task) { q.root.taskCancel(task.ID) }

// SeeFailures takes every failure as seen.
func (q taskQueue) SeeFailures() { q.root.seeFailures() }

// OpenTasks shows the list of the tasks.
func (q taskQueue) OpenTasks() { q.root.openTasks() }

// seeFailures takes every failure that the phone has read as seen, which the dock
// then says no more. It is called on the main thread.
func (r *Root) seeFailures() {
	r.service.SeeFailures()
	r.syncTasks()
}

// syncTasks brings the tasks of the model up to the service.
func (r *Root) syncTasks() {
	res, computer, unseen := readTasks(r.service)
	r.tasks.Update(func(st *taskState) { st.put(res, computer, unseen) })
}

// pageTask is what the decisions of the pages read of a task of the computer.
func pageTask(task remote.Task) pages.Task {
	return pages.Task{ID: task.ID, Status: pages.Status(task.Status)}
}

// taskInfo is what the pages say of a task of the computer, but its place: its title,
// how far its download has come, and what vfox said of a failure.
func taskInfo(task remote.Task) pages.TaskInfo { return taskInfoBy(tr, task) }

// taskInfoBy is taskInfo with the title said by say, such as once for a message that stays in the language it was said in.
func taskInfoBy(say sayer, task remote.Task) pages.TaskInfo {
	about := pages.TaskInfo{
		Task: pageTask(task), Title: taskTitleBy(say, task), Progress: -1, Error: task.ErrorMessage, ErrorCode: task.ErrorCode,
		Install: task.Operation == remote.OperationInstall, Stage: task.Stage,
	}
	if task.Progress != nil {
		about.Progress = *task.Progress
	}
	return about
}

// taskStateText says how a task that waits or runs stands, as the dock says it
// (pages.TaskInfo.Doing): that it waits, how far its download has come, or that it runs.
func taskStateText(task remote.Task) string {
	return taskInfo(task).Doing(tr)
}

// dockSays reports whether the page shown has a dock that says the failure of task,
// which a message would only say again. sync asks it, outside the views.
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
	content, shown := pages.Showing[remote.Task](taskQueue{root: r, place: r.taskPlace})
	return shown && content.Failed && content.Task.ID == task.ID && content.Task.CreatedAt == task.CreatedAt
}

// taskDock makes the dock at the bottom of a page that has it while here reports so
// (pages.TaskDock), which opens when there is something to show and shuts when there is
// not. bottom is the room under it. The snack bars of the window stay above it.
func (r *Root) taskDock(k kit.Ctx, here func() bool, bottom float32) {
	r.bottomRoom(k, func() {
		pages.TaskDock(k, tr, r.queue(k), here, pages.DockInset{Top: 8, Side: 16, Bottom: bottom}, pages.DockMotion(pages.Motion{Tail: kit.PhoneTail}))
	})
}

// bottomRoom makes what content makes, at the bottom of the page of k, in a column
// whose room at the bottom of the window, as the window last painted it, the snack bars
// stay above. A column that shows nothing takes none, and nor does the column of a page
// that the router keeps but does not show, under another page or gone back from.
func (r *Root) bottomRoom(k kit.Ctx, content func()) {
	c := ui.Current()
	size := c.Size()
	var box ui.Element
	key := new(float32)
	told := float32(-1)
	tell := func(room float32) {
		if room != told {
			told = room
			c.Post(func() { r.setDockRoom(key, room) })
		}
	}
	page, _ := k.Scope.(*pageScope)
	shows := true
	ui.Column().Ref(&box).Children(content).Draw(func(_ *ui.Painter, _ ui.Rect) {
		if bounds := box.LayoutBounds(); shows && bounds.H > 0 {
			tell(size.Peek().Height - bounds.Y)
		}
	})
	ui.Watch(func() bool {
		return (page == nil || r.router.Path() == page.path) && box.Size().Get().Height > 0
	}, func(has, _ bool) {
		shows = has
		if !has {
			tell(0)
			return
		}
		// The frame that laid the column out painted it before it showed: it says its
		// room as it paints again.
		box.Repaint()
	})
	ui.OnCleanup(func() { c.Post(func() { r.setDockRoom(key, 0) }) })
}

// setDockRoom keeps the room that the dock of key takes, and gives the snack bars the
// room of the docks that take the most.
func (r *Root) setDockRoom(key *float32, room float32) {
	if room > 0 {
		r.docks[key] = room
	} else {
		delete(r.docks, key)
	}
	most := float32(0)
	for _, room := range r.docks {
		most = max(most, room)
	}
	r.env.SnackbarRoom.Set(most)
}

// openTasks shows the list of tasks above the page shown.
func (r *Root) openTasks() {
	r.app.Push(app.Page{Kind: app.PageTasks})
}
