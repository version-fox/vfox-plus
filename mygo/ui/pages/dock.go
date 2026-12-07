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

// The dock of the tasks (docs/en/dev/ui-spec.md#task-dock): which task of the queue of
// the computer it shows, and the dock itself, as both applications draw it.

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// Status is how a task stands. The state of the desktop and the remote protocol name
// the states alike.
type Status string

// The states of a task.
const (
	Queued    Status = "queued"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

// Task is what the decisions read of a task of the queue of the computer.
type Task struct {
	// ID numbers the task in the queue of its computer, which counts up with each task
	// that it queues: of two tasks, the newer one has the greater ID.
	ID int
	// Status is how it stands.
	Status Status
}

// Dock is what the dock of the tasks shows: a task of the queue, of the type that the
// caller reads, and how many others run and wait.
type Dock[T any] struct {
	// Task is the newest task that runs, else the first that waits, else the newest
	// failure that the person has not seen.
	Task T
	// Failed says that Task is that failure.
	Failed bool
	// Running counts the tasks that run besides Task, and Queued those that wait
	// besides it.
	Running, Queued int
}

// DockOf decides what the dock shows of tasks, in any order, whose ID and status task
// says: the newest task that runs; where none runs, the first that waits, which is the
// next to run; and where none waits either, the newest failure that unseen says the
// person has not seen. It reports false when there is nothing to show. It reads each
// task once, and asks unseen only of a failure that is newer than the one it has.
func DockOf[T any](tasks []T, task func(T) Task, unseen func(T) bool) (Dock[T], bool) {
	running, waiting, failed := -1, -1, -1
	var runningID, waitingID, failedID int
	runs, queued := 0, 0
	for i, each := range tasks {
		about := task(each)
		switch about.Status {
		case Running:
			runs++
			if running < 0 || about.ID > runningID {
				running, runningID = i, about.ID
			}
		case Queued:
			queued++
			if waiting < 0 || about.ID < waitingID {
				waiting, waitingID = i, about.ID
			}
		case Failed:
			if (failed < 0 || about.ID > failedID) && unseen(each) {
				failed, failedID = i, about.ID
			}
		}
	}
	switch {
	case running >= 0:
		return Dock[T]{Task: tasks[running], Running: runs - 1, Queued: queued}, true
	case waiting >= 0:
		return Dock[T]{Task: tasks[waiting], Queued: queued - 1}, true
	case failed >= 0:
		return Dock[T]{Task: tasks[failed], Failed: true}, true
	}
	return Dock[T]{}, false
}

// DockMemory is what the dock of the tasks showed last, which it goes on saying while it
// closes. The application keeps one for its dock, from frame to frame.
type DockMemory struct {
	last *docked
}

// docked is what the dock shows: its task, and what its buttons do.
type docked struct {
	about TaskInfo
	// failed says that the task is the newest failure that the person has not seen.
	failed bool
	// running and queued count the other tasks that run and wait.
	running, queued int
	// cancel cancels the task.
	cancel func()
}

// DockInset is the room around the dock, in dp.
type DockInset struct {
	// Top is the room above it, Side that at its start and its end, Bottom that under
	// it.
	Top, Side, Bottom float32
}

// TaskDock draws the dock of the tasks of queue at the foot of a page, as both
// applications draw it (docs/en/dev/ui-spec.md#task-dock). While the page has it (here)
// and there is something to show (DockOf), it grows into the page; else it shrinks out of
// it, saying meanwhile what it said last, which memory keeps. It returns its element, as
// high as what shows of it, and whether it shows something.
func TaskDock[T any](k kit.Ctx, text Text, queue Queue[T], memory *DockMemory, here bool, inset DockInset) (ui.Element, bool) {
	var dock Dock[T]
	shown := false
	if here {
		dock, shown = Showing(queue)
	}
	if shown {
		task := dock.Task
		memory.last = &docked{
			about: queue.About(task), failed: dock.Failed, running: dock.Running, queued: dock.Queued,
			cancel: func() { queue.Cancel(task) },
		}
	}
	last := memory.last
	return kit.Collapsible(k, "taskDock", shown, func() {
		if last == nil {
			return
		}
		ui.Column(k.Context).Padding(inset.Top, inset.Side, inset.Bottom, inset.Side).Children(func() {
			dockCard(k, text, last, queue.OpenTasks, queue.SeeFailures)
		})
	}), shown
}

// dockCard is the card of the dock that shows a task: for one that runs or waits, how it
// stands and how many others run and wait, with the button that cancels it; for a
// failure, what vfox said, with the button that dismisses it. Both open the list of the
// tasks.
func dockCard(k kit.Ctx, text Text, shown *docked, open, dismiss func()) ui.Element {
	about := shown.about
	view := func() {
		kit.Button(k, kit.ButtonSpec{ID: "dockView", Kind: kit.TextButton, Label: text("taskView"), OnClick: open})
	}
	spec := kit.DockSpec{ID: "dock", Progress: -1, OnClick: open}
	if shown.failed {
		spec.Failed = true
		spec.Title = text("taskFailed", "title", about.Title)
		spec.Detail = strings.TrimSpace(about.Error)
		spec.Actions = []func(){view, func() {
			kit.IconButton(k, kit.IconButtonSpec{ID: "dockDismiss", Icon: "close", Tooltip: text("tasksDockDismiss"), OnClick: dismiss})
		}}
		return kit.TaskDock(k, spec)
	}
	var running, queued string
	if shown.running > 0 {
		running = text("tasksDockRunning", "count", shown.running)
	}
	if shown.queued > 0 {
		queued = text("tasksDockQueued", "count", shown.queued)
	}
	spec.Title = join(" · ", about.Title, about.Place)
	spec.Detail = join(" · ", about.Doing(text), running, queued)
	if about.Status == Running && about.Progress >= 0 {
		spec.Progress = about.Progress
	}
	spec.Actions = []func(){func() {
		kit.IconButton(k, kit.IconButtonSpec{ID: "dockCancel", Icon: "cancel", Tooltip: text("actionCancel"), OnClick: shown.cancel})
	}, view}
	return kit.TaskDock(k, spec)
}
