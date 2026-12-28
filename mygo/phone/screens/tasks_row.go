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
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// taskOf returns the task with id as the computer lists it, which a binding follows,
// and which wakes it only as the task changes; one that the list no longer has keeps
// what it last said.
func (r *Root) taskOf(id int) *ui.Memo[remote.Task] {
	last := remote.Task{ID: id}
	return r.tasks.SelectFunc(func(st *taskState) remote.Task {
		for _, task := range st.Tasks {
			if task.ID == id {
				last = task
				return task
			}
		}
		return last
	}, func(a, b remote.Task) bool { return reflect.DeepEqual(a, b) })
}

// taskRow is the task with id in a list: its title, its status with its progress, and
// the button that opens its output under the row. The output is read from the computer
// only while it is open, so a closed row costs no request. position is the place of
// the row in its list, and place its place in line while it waits (see waitingPlaces);
// the row follows them, and its task, in place. arrives says that the task was queued after the list was shown, whose row then rises into the list; the
// mark of the row, its stages and its wave are awake while a finger is on the row, and while the task runs (pages.Touches).
func (r *Root) taskRow(k kit.Ctx, id int, position func() kit.Position, place func() int, arrives ...bool) ui.Element {
	cs := k.Colors()
	task := r.taskOf(id)
	places := r.taskPlaces(k)
	touches := pages.NewTouches(k, taskMotion)
	open := ui.NewSignal(false)
	turn := k.Animate(func() float32 { return kit.Flag(open.Get()) }, kit.FastSpatial)
	status := func() string {
		t := task.Get()
		return taskLine(t, places(t))
	}
	statusColor := func() kit.Color {
		if task.Get().Status == remote.TaskFailed {
			return cs.Error
		}
		return cs.OnSurfaceVariant
	}
	toggle := func() { open.Set(!open.Peek()) }
	last := func() bool {
		position := position()
		return position == kit.PosLast || position == kit.PosSingle
	}
	titleStyle := kit.Emph(kit.BodyLarge)
	row := ui.Column().Key(id)
	touches.Attach(row)
	pages.Live(k, row, len(arrives) > 0 && arrives[0], func() bool { return task.Get().Status == remote.TaskFailed })
	return row.Children(func() {
		kit.ListItem(k, func() kit.ListItemSpec {
			title := taskTitle(task.Get())
			// An open row has its output under it, so its corners at the bottom are square.
			itemPosition := position()
			switch {
			case open.Get() && itemPosition == kit.PosLast:
				itemPosition = kit.PosMiddle
			case open.Get() && itemPosition == kit.PosSingle:
				itemPosition = kit.PosFirst
			}
			return kit.ListItemSpec{
				ID: "item", Position: itemPosition, Title: title, TitleStyle: &titleStyle,
				// The status is part of the name of the row, for assistive technology, as it is of what the row shows.
				Name: title + ", " + status(),
				Leading: func(func() kit.Color) {
					ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						taskLeading(k, task.Get, place, touches)
					})
				},
				SubtitleWidget: func(func() kit.Color) {
					ui.Column().Children(func() {
						kit.Label(k, status, kit.Type(kit.BodyMedium), statusColor, kit.Lines(2), kit.Breakable())
						// A bar for each that waits would move without end in a long line. How far the task has come stays for a moment after it ended, while
						// its mark rings the check, and folds away.
						running := pages.Linger(k, func() bool { return task.Get().Status == remote.TaskRunning }, pages.Afterglow)
						kit.Collapsible(k, "running", running, func() {
							taskProgress(k, task.Get, touches)
						})
					})
				},
				Trailing: func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						tooltip := tr("taskShowOutput")
						if open.Get() {
							tooltip = tr("taskHideOutput")
						}
						return kit.IconButtonSpec{ID: "toggle", Icon: "expandMore", Tooltip: tooltip, OnClick: toggle, Rotation: 180 * turn.Get()}
					})
				},
				OnClick: toggle,
			}
		})
		kit.Collapsible(k, "output", open, func() {
			r.taskPanel(k, id, last)
		})
	})
}

// taskMotion is how the drawn parts of a row of a task move: for the tail of a finger (kit.PhoneTail).
var taskMotion = pages.Motion{Tail: kit.PhoneTail}

// taskLeading is what a row of a task starts with, as on the desktop: its place in line while it waits, and else its mark (pages.TaskMark), which says in a
// face of its own whether the task waits, runs, succeeded, failed or was cancelled, and rings its check or shakes as the task ends. It follows the
// task and its place; touches wake the mark with the rest of the row.
func taskLeading(k kit.Ctx, task func() remote.Task, place func() int, touches *pages.Touches) {
	cs := k.Colors()
	ui.DynamicOn(func() bool { return task().Status == remote.TaskQueued && place() > 0 }, func(waiting bool) {
		if !waiting {
			pages.TaskMark(k, func() pages.MarkSpec { return markOf(task()) }, 32, touches)
			return
		}
		ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), k.Background(cs.SurfaceContainerHighest), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			kit.Line(k, func() string { return strconv.Itoa(place()) }, kit.Emph(kit.LabelLarge), cs.OnSurfaceVariant, kit.InitialText())
		})
	})
}

// markOf is what the mark of a task shows of it (pages.TaskMark).
func markOf(task remote.Task) pages.MarkSpec {
	return pages.MarkSpec{Status: pages.Status(task.Status), Stage: task.Stage, Progress: progressOf(task)}
}

// progressOf is how far the download of a task has come, from 0 to 1, and negative where the computer says none.
func progressOf(task remote.Task) float64 {
	if task.Progress == nil {
		return -1
	}
	return *task.Progress
}

// taskStatus is the status of a task, as core.OrderTasks reads it.
func taskStatus(task remote.Task) string { return task.Status }

// waitingPlaces are the places in line of the tasks that wait, by their IDs, in
// each environment on its own; tasks are in the order of core.OrderTasks.
func waitingPlaces(tasks []remote.Task) map[int]int {
	return core.WaitingPlaces(tasks, taskStatus,
		func(task remote.Task) string { return task.Environment }, func(task remote.Task) int { return task.ID })
}

// taskProgress is how far a task that runs has come, which follows it: the stages of an installation, as a row of shapes that fill in turn, and the wave, whose
// amplitude and speed follow the progress. The wave is determinate when the computer reports a progress, and it moves without a value when it reports none. The
// parts are awake with the row that touches says; a page that has no row makes its own touches, for the finger that is on it.
func taskProgress(k kit.Ctx, task func() remote.Task, touches ...*pages.Touches) {
	own := touches
	if len(own) == 0 {
		own = []*pages.Touches{pages.NewTouches(k, taskMotion)}
	}
	row := ui.Row().Style(s.Width(pages.TaskWaveWidth), s.MaxWidth(s.Percent(100)), s.Gap(12), s.Align(s.Center), s.Margin(4, 0, 0, 0))
	if len(touches) == 0 {
		own[0].Attach(row)
	}
	row.Children(func() {
		ui.Show(func() bool { return task().Operation == remote.OperationInstall }, func() {
			pages.TaskStages(k, func() pages.StagesSpec {
				t := task()
				return pages.StagesSpec{Stage: t.Stage, Progress: progressOf(t), Status: pages.Status(t.Status)}
			}, own[0])
		})
		pages.TaskWave(k, func() pages.WaveSpec {
			t := task()
			return pages.WaveSpec{ID: "progress", Label: taskTitle(t), Status: pages.Status(t.Status), Progress: progressOf(t)}
		}, own[0]).Style(s.Grow(1))
	})
}

// taskPanel is the output of a row, under it: the detail of the task, with the
// newest lines of its output. last says whether the row is the last of the list,
// which decides its bottom corners.
func (r *Root) taskPanel(k kit.Ctx, id int, last func() bool) {
	ui.DynamicOn(last, func(last bool) {
		bottom := kit.CornerExtraSmall
		if last {
			bottom = kit.CornerLargeInc
		}
		kit.Panel(k, k.Colors().SurfaceContainerHighest, kit.CornerExtraSmall, bottom, func() {
			ui.Column().Style(s.Padding(12, 16, 12, 16), s.Gap(8)).Children(func() {
				r.taskDetail(k, id, taskRowLines, true)
			})
		})
	})
}

// taskRowsAndMore is the segmented list of the tasks that ids gives, those that wait
// with their places in line, and at its end how many more are queued than it lists,
// which leads to all of them; none for 0. It follows what it is given.
func (r *Root) taskRowsAndMore(k kit.Ctx, ids func() []int, more func() int, places func() map[int]int) ui.Element {
	rows := func() int {
		rows := len(ids())
		if more() > 0 {
			rows++
		}
		return rows
	}
	return ui.Column().Style(s.Gap(2)).Children(func() {
		ui.For(ids, func(id int) int { return id }, func(id int) {
			position := func() kit.Position { return kit.PositionOf(slices.Index(ids(), id), rows()) }
			place := ui.NewMemo(func() int { return places()[id] })
			r.taskRow(k, id, position, place.Get)
		})
		ui.Show(func() bool { return more() > 0 }, func() {
			kit.ListItem(k, func() kit.ListItemSpec {
				title := tr("tasksMoreQueued", "count", more())
				return kit.ListItemSpec{
					// The number rolls as the computer queues more tasks, or the tasks that waited begin to run.
					ID: "queued-more", Position: kit.PositionOf(rows()-1, rows()), Title: title, TitleCount: more, Name: title,
					Leading: func(func() kit.Color) {
						ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							kit.Icon(k, "queued", 24, k.Colors().OnSurfaceVariant, 0)
						})
					},
					Trailing: func() { kit.Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
					OnClick:  r.openTasks,
				}
			})
		})
	})
}
