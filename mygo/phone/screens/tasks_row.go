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
// the row follows them, and its task, in place.
func (r *Root) taskRow(k kit.Ctx, id int, position func() kit.Position, place func() int) ui.Element {
	cs := k.Colors()
	task := r.taskOf(id)
	places := r.taskPlaces(k)
	open := ui.NewSignal(false)
	turn := k.Animate(func() float32 { return kit.Flag(open.Get()) }, kit.FastSpatial)
	status := func() string {
		t := task.Get()
		status := taskStatusText(t)
		if place := places(t); place != "" {
			status = place + " · " + status
		}
		return status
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
	return ui.Column().Key(id).Children(func() {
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
						taskLeading(k, task.Get, place)
					})
				},
				SubtitleWidget: func(func() kit.Color) {
					ui.Column().Children(func() {
						kit.Label(k, status, kit.Type(kit.BodyMedium), statusColor, kit.Lines(2), kit.Breakable())
						// A bar for each that waits would move without end in a long line.
						ui.Show(func() bool { return task.Get().Status == remote.TaskRunning }, func() {
							taskProgress(k, task.Get)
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

// leading is what a row of a task starts with (see taskLeading): its kind, and the
// plugin whose avatar it is.
type leading struct {
	kind int
	sdk  string
}

// The kinds of the start of a row of a task.
const (
	leadingPlace = iota
	leadingQueued
	leadingRunning
	leadingFailed
	leadingAvatar
	leadingSucceeded
	leadingCancelled
)

// taskLeading is what a row of a task starts with, as on the desktop: its place in
// line while it waits, a spinner while it runs, the error that failed it, and else
// the avatar of the plugin that it was about. It follows the task and its place.
func taskLeading(k kit.Ctx, task func() remote.Task, place func() int) {
	cs := k.Colors()
	shown := func() leading {
		t := task()
		switch {
		case t.Status == remote.TaskQueued && place() > 0:
			return leading{kind: leadingPlace}
		case t.Status == remote.TaskQueued:
			return leading{kind: leadingQueued}
		case t.Status == remote.TaskRunning:
			return leading{kind: leadingRunning}
		case t.Status == remote.TaskFailed:
			return leading{kind: leadingFailed}
		case t.Sdk != "":
			return leading{kind: leadingAvatar, sdk: t.Sdk}
		case t.Status == remote.TaskSucceeded:
			return leading{kind: leadingSucceeded}
		}
		return leading{kind: leadingCancelled}
	}
	ui.DynamicOn(shown, func(shown leading) {
		switch shown.kind {
		case leadingPlace:
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), k.Background(cs.SurfaceContainerHighest), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				kit.Line(k, func() string { return strconv.Itoa(place()) }, kit.Emph(kit.LabelLarge), cs.OnSurfaceVariant, kit.InitialText())
			})
		case leadingQueued:
			kit.Icon(k, "queued", 24, cs.OnSurfaceVariant, 0)
		case leadingRunning:
			kit.LoadingIndicator(k, kit.LoadingSpec{ID: "running", Size: 32})
		case leadingFailed:
			kit.Icon(k, "error", 24, cs.Error, 1)
		case leadingAvatar:
			sdkAvatar(k, shown.sdk, 32)
		case leadingSucceeded:
			kit.Icon(k, "succeeded", 24, cs.Primary, 1)
		default:
			kit.Icon(k, "cancel", 24, cs.OnSurfaceVariant, 0)
		}
	})
}

// taskStatus is the status of a task, as core.OrderTasks reads it.
func taskStatus(task remote.Task) string { return task.Status }

// waitingPlaces are the places in line of the tasks that wait, by their IDs, in
// each environment on its own; tasks are in the order of core.OrderTasks.
func waitingPlaces(tasks []remote.Task) map[int]int {
	return core.WaitingPlaces(tasks, taskStatus,
		func(task remote.Task) string { return task.Environment }, func(task remote.Task) int { return task.ID })
}

// taskProgress is the bar of a task that waits or runs, which follows it. It is
// determinate when the computer reports a progress, and it moves without a value when
// it reports none.
func taskProgress(k kit.Ctx, task func() remote.Task) {
	kit.WavyProgress(k, func() kit.WavySpec {
		t := task()
		value, indeterminate := 0.0, t.Progress == nil
		if !indeterminate {
			value = *t.Progress
		}
		return kit.WavySpec{ID: "progress", Value: value, Indeterminate: indeterminate, Label: taskTitle(t)}
	}).Style(s.MaxWidth(480), s.Margin(4, 0, 0, 0))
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
					ID: "queued-more", Position: kit.PositionOf(rows()-1, rows()), Title: title, Name: title,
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
