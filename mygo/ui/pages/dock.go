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
	"time"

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

// Afterglow is how long the dock stays on the last task that succeeded, ringing its check, before it folds away: as long as the ring of light
// and the check take (RingSpan and RingDelay), and a moment to read "done" by.
const Afterglow = 1400 * time.Millisecond

// DockOption sets how the dock of the tasks moves.
type DockOption func(*dockOptions)

type dockOptions struct{ motion Motion }

// DockMotion says how the drawn parts of the dock move (Motion): the phone has the tail of a finger.
func DockMotion(motion Motion) DockOption { return func(o *dockOptions) { o.motion = motion } }

// TaskDock draws the dock of the tasks of queue at the foot of a page, as both applications draw it
// (docs/en/dev/ui-spec.md#task-dock). While here reports that the page has it and there is something to show (DockOf),
// it grows into the page; else it shrinks out of it, saying meanwhile what it said last. It follows here, inset, which
// is the room around it, and queue: what its Tasks, Task, About and Unseen read of the state of the application. It
// returns its element, as high as what shows of it, and a function that reports whether it shows something, which a
// binding follows.
//
// The last task that ends well is not said away at once: the dock stays on it for Afterglow, its mark ringing its check, and then folds away
// (docs/en/dev/design-system.md#the-tasks-and-the-dock).
func TaskDock[T any, I DockInsetValue](k kit.Ctx, text Text, queue Queue[T], here func() bool, inset I, options ...DockOption) (ui.Element, func() bool) {
	var set dockOptions
	for _, option := range options {
		option(&set)
	}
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
	// The task that has just succeeded, which the dock says for Afterglow when there is nothing else to say.
	glow := ui.NewSignalFunc[*docked](nil, nil)
	c := ui.Current()
	var cancelGlow func()
	ui.Watch(news.Get, func(now, was *docked) {
		if now != nil {
			if cancelGlow != nil {
				cancelGlow()
				cancelGlow = nil
			}
			glow.Set(nil)
			return
		}
		if was == nil || was.failed || !here() {
			return
		}
		info, ok := succeeded(queue, was.about.ID)
		if !ok {
			return
		}
		if cancelGlow != nil {
			cancelGlow()
		}
		glow.Set(&docked{about: info})
		cancelGlow = c.After(Afterglow, func() {
			cancelGlow = nil
			glow.Set(nil)
		})
	})
	// What the dock said last, which it goes on saying while it shrinks.
	var last *docked
	said := ui.NewMemoFunc(func() *docked {
		if shown := news.Get(); shown != nil {
			last = shown
		} else if shown := glow.Get(); shown != nil {
			last = shown
		}
		return last
	}, nil)
	shown := func() bool { return news.Get() != nil || glow.Get() != nil }
	return kit.Collapsible(k, "taskDock", shown, func() {
		ui.Column().Style(s.Padding(func() s.Edges {
			r := room()
			return s.Pad(r.Top, r.Side, r.Bottom, r.Side)
		})).Children(func() {
			// The census takes what the dock holds as fixed at the foot of the page, as it did when the kit drew the card.
			kit.DockScope(k, func() {
				dockCard(k, text, set.motion, said.Get, queue.OpenTasks, queue.SeeFailures)
			})
		})
	}), shown
}

// succeeded is the task of queue with id, as the dock says it, if it succeeded.
func succeeded[T any](queue Queue[T], id int) (TaskInfo, bool) {
	for _, task := range queue.Tasks() {
		if about := queue.Task(task); about.ID == id && about.Status == Succeeded {
			return queue.About(task), true
		}
	}
	return TaskInfo{}, false
}

// dockKind is what the buttons and the line under the title of the dock say: a task that runs or waits, one that failed, or one that just succeeded.
type dockKind uint8

const (
	dockActive dockKind = iota
	dockFailed
	dockDone
)

// kindOf is the kind of what the dock shows.
func (d docked) kindOf() dockKind {
	switch {
	case d.failed:
		return dockFailed
	case d.about.Status == Succeeded:
		return dockDone
	}
	return dockActive
}

// dockCard is the card of the dock that shows a task, what said gives: for one that runs or waits, how it stands and how many others run and wait, with
// the button that cancels it; for a failure, what vfox said, with the button that dismisses it; for one that succeeded, that it is done. Each opens
// the list of the tasks. The card is one card for all three, whose mark, stages and wave follow the task and so animate as it changes from one to the
// next: the mark rings its check where the task succeeds, and shakes where it fails.
func dockCard(k kit.Ctx, text Text, motion Motion, said func() *docked, open, dismiss func()) {
	cs := k.Colors()
	shown := func() docked {
		if d := said(); d != nil {
			return *d
		}
		return docked{}
	}
	kind := func() dockKind { return shown().kindOf() }
	name := func() string {
		d := shown()
		title, detail := dockWords(text, d)
		if detail != "" {
			return title + ", " + detail
		}
		return title
	}
	touches := NewTouches(k, motion)
	// The card is pressable, and draws its state layer and its light from the handler of the pointer that it has: an element has one, so
	// the touches listen on the element that holds the card, as those of a row of a list do (Rows.row), and not on the card.
	holder := ui.Column().Group()
	holder.Children(func() {
		kit.Card(k, func() kit.CardSpec {
			return kit.CardSpec{
				ID: "dock", Color: cs.SurfaceContainerHigh, Radius: kit.CornerLargeInc, Content: cs.OnSurface, Name: name(), OnClick: open,
				Children: func() {
					ui.Column().Style(s.Padding(8, 8, 8, 16), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Gap(12), s.GapY(4), s.Align(s.Center)).Children(func() {
							TaskMark(k, func() MarkSpec {
								about := shown().about
								return MarkSpec{Status: about.Status, Stage: about.Stage, Progress: about.Progress}
							}, 32, touches)
							// The text keeps a room to be read in, and the buttons go under it where both do not fit.
							ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return 200 * k.TextScale() }), s.MinWidth(0)).Children(func() {
								kit.Label(k, func() string { title, _ := dockWords(text, shown()); return title }, kit.Type(kit.TitleSmall), cs.OnSurface,
									kit.Lines(3), kit.Breakable())
								ui.Show(func() bool { _, detail := dockWords(text, shown()); return detail != "" }, func() {
									say := func() string { _, detail := dockWords(text, shown()); return detail }
									ui.DynamicOn(kind, func(of dockKind) {
										switch of {
										case dockActive:
											// How it stands, with the counts of the other tasks, which roll as they change.
											dockLine(k, text, shown)
										case dockFailed:
											// The list of the tasks has the message of a failure in full.
											kit.Label(k, say, kit.Type(kit.BodySmall), cs.Error, kit.Lines(2), kit.Breakable(), kit.Excerpt())
										default:
											kit.Label(k, say, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Lines(2), kit.Breakable())
										}
									})
								})
							})
							// The buttons are as high as the largest of them (an icon button is 48 dp), whichever they are: the card does not change its height as the
							// Cancel button goes with the end of the task, on the line of its own that they have where the phone has no room for them beside the text.
							ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MinHeight(48)).Children(func() {
								dockActions(k, text, kind, said, open, dismiss)
							})
						})
						// How far it has come: the stages of an installation and the wave, while it runs and as it ends well.
						kit.Collapsible(k, "dockProgress", func() bool { d := shown(); return d.about.Status == Running || d.about.Status == Succeeded }, func() {
							// It starts under the title, after the mark and the room that the two have between them.
							ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Margin(0, 8, 0, 44)).Children(func() {
								ui.Show(func() bool { return shown().about.Install }, func() {
									TaskStages(k, func() StagesSpec {
										about := shown().about
										return StagesSpec{Stage: about.Stage, Progress: about.Progress, Status: about.Status}
									}, touches)
								})
								TaskWave(k, func() WaveSpec {
									about := shown().about
									return WaveSpec{ID: "dock-progress", Label: about.Title, Status: about.Status, Progress: about.Progress}
								}, touches).Style(s.Grow(1))
							})
						})
					})
				},
			}
		})
	})
	touches.Attach(holder)
}

// dockWords are the title of the dock and the line under it: of a failure the title says that it failed and the line what vfox said; of a task that
// succeeded the title is its own and the line says that it is done; of the others the title is the task, with its environment, and the line how it
// stands and how many others run and wait.
func dockWords(text Text, d docked) (title, detail string) {
	about := d.about
	switch d.kindOf() {
	case dockFailed:
		return text("taskFailed", "title", about.Title), strings.TrimSpace(about.Failure(text))
	case dockDone:
		return join(" · ", about.Title, about.Place), text("taskStatusSucceeded")
	}
	var running, queued string
	if d.running > 0 {
		running = text("tasksDockRunning", "count", d.running)
	}
	if d.queued > 0 {
		queued = text("tasksDockQueued", "count", d.queued)
	}
	return join(" · ", about.Title, about.Place), join(" · ", about.Doing(text), running, queued)
}

// dockActions are the buttons at the end of the dock: Cancel and View for a task that runs or waits, View and Dismiss for a failure, and View for a task
// that succeeded. The buttons are made again where the kind changes.
func dockActions(k kit.Ctx, text Text, kind func() dockKind, said func() *docked, open, dismiss func()) {
	view := func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{ID: "dockView", Kind: kit.TextButton, Label: text("taskView"), OnClick: open}
		})
	}
	ui.DynamicOn(kind, func(kind dockKind) {
		switch kind {
		case dockFailed:
			view()
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{ID: "dockDismiss", Icon: "close", Tooltip: text("tasksDockDismiss"), OnClick: dismiss}
			})
		case dockDone:
			view()
		default:
			cancel := func() {
				if d := ui.Untrack(said); d != nil && d.cancel != nil {
					d.cancel()
				}
			}
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{ID: "dockCancel", Icon: "cancel", Tooltip: text("actionCancel"), OnClick: cancel}
			})
			view()
		}
	})
}
