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

	s "github.com/egoist/mygo/style"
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

// sameDocked reports whether two docks say the same, which the dock shows again only when they do not: the task that a dock
// shows is the one that its ID names.
func sameDocked(a, b *docked) bool {
	return a == b || a != nil && b != nil &&
		a.about == b.about && a.failed == b.failed && a.running == b.running && a.queued == b.queued
}

// DockInset is the room around the dock, in dp.
type DockInset struct {
	// Top is the room above it, Side that at its start and its end, Bottom that under
	// it.
	Top, Side, Bottom float32
}

// DockInsetValue is what TaskDock takes as the room around it: a DockInset, which it reads once, or a function giving one,
// which it follows.
type DockInsetValue interface {
	DockInset | func() DockInset
}

// TaskDock draws the dock of the tasks of queue at the foot of a page, as both applications draw it
// (docs/en/dev/ui-spec.md#task-dock). While here reports that the page has it and there is something to show (DockOf),
// it grows into the page; else it shrinks out of it, saying meanwhile what it said last. It follows here, inset, which
// is the room around it, and queue: what its Tasks, Task, About and Unseen read of the state of the application. It
// returns its element, as high as what shows of it, and a function that reports whether it shows something, which a
// binding follows.
func TaskDock[T any, I DockInsetValue](k kit.Ctx, text Text, queue Queue[T], here func() bool, inset I) (ui.Element, func() bool) {
	room := valueOf[DockInset](inset)
	news := ui.NewMemoFunc(func() *docked {
		if !here() {
			return nil
		}
		dock, ok := Showing(queue)
		if !ok {
			return nil
		}
		task := dock.Task
		return &docked{
			about: queue.About(task), failed: dock.Failed, running: dock.Running, queued: dock.Queued,
			cancel: func() { queue.Cancel(task) },
		}
	}, sameDocked)
	// What the dock said last, which it goes on saying while it shrinks.
	var last *docked
	said := ui.NewMemoFunc(func() *docked {
		if shown := news.Get(); shown != nil {
			last = shown
		}
		return last
	}, nil)
	shown := func() bool { return news.Get() != nil }
	return kit.Collapsible(k, "taskDock", shown, func() {
		ui.Column().Style(s.Padding(func() s.Edges {
			r := room()
			return s.Pad(r.Top, r.Side, r.Bottom, r.Side)
		})).Children(func() {
			dockCard(k, text, said.Get, queue.OpenTasks, queue.SeeFailures)
		})
	}), shown
}

// dockCard is the card of the dock that shows a task, what said gives: for one that runs or waits, how it stands and how
// many others run and wait, with the button that cancels it; for a failure, what vfox said, with the button that
// dismisses it. Both open the list of the tasks. The card is made again when what it shows turns from the one to the
// other.
func dockCard(k kit.Ctx, text Text, said func() *docked, open, dismiss func()) {
	shown := func() docked {
		if d := said(); d != nil {
			return *d
		}
		return docked{}
	}
	view := func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{ID: "dockView", Kind: kit.TextButton, Label: text("taskView"), OnClick: open}
		})
	}
	ui.DynamicOn(func() bool { return shown().failed }, func(failed bool) {
		if failed {
			kit.TaskDock(k, func() kit.DockSpec {
				about := shown().about
				return kit.DockSpec{
					ID: "dock", Failed: true, Progress: -1, OnClick: open,
					Title: text("taskFailed", "title", about.Title), Detail: strings.TrimSpace(about.Error),
					Actions: []func(){view, func() {
						kit.IconButton(k, func() kit.IconButtonSpec {
							return kit.IconButtonSpec{ID: "dockDismiss", Icon: "close", Tooltip: text("tasksDockDismiss"), OnClick: dismiss}
						})
					}},
				}
			})
			return
		}
		cancel := func() {
			if d := ui.Untrack(said); d != nil {
				d.cancel()
			}
		}
		kit.TaskDock(k, func() kit.DockSpec {
			d := shown()
			spec := kit.DockSpec{ID: "dock", Progress: -1, OnClick: open}
			var running, queued string
			if d.running > 0 {
				running = text("tasksDockRunning", "count", d.running)
			}
			if d.queued > 0 {
				queued = text("tasksDockQueued", "count", d.queued)
			}
			spec.Title = join(" · ", d.about.Title, d.about.Place)
			spec.Detail = join(" · ", d.about.Doing(text), running, queued)
			if d.about.Status == Running && d.about.Progress >= 0 {
				spec.Progress = d.about.Progress
			}
			spec.Actions = []func(){func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{ID: "dockCancel", Icon: "cancel", Tooltip: text("actionCancel"), OnClick: cancel}
				})
			}, view}
			return spec
		})
	})
}
