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

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// tasksPage lists what vfox did and is doing, in every environment.
func (a *App) tasksPage(k kit.Ctx) {
	tasks := a.mirror.tasks
	kit.Pane(k, func() {
		back := func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "back", Icon: "back", Tooltip: a.T("actionBack"), OnClick: a.leaveTasks,
				}
			})
		}
		header := func() {
			kit.PageHeader(k, func() string { return a.T("navTasks") }, "", back, func() {
				kit.Button(k, func() kit.ButtonSpec {
					finished := slices.ContainsFunc(tasks.Get(), func(task taskView) bool { return task.Ended })
					return kit.ButtonSpec{
						ID: "clear", Kind: kit.TextButton, Icon: "succeeded", Label: a.T("tasksClearFinished"),
						Disabled: !finished, OnClick: a.clearTasks,
					}
				})
			})
		}
		// What runs, what waits in the order that it starts in, then what ended, the newest first.
		ordered := mui.NewMemoFunc(func() []taskView { return core.OrderTasks(tasks.Get(), viewStatus) }, nil)
		rows := mui.NewMemoFunc(func() []int {
			list := []int{0}
			for _, task := range ordered.Get() {
				list = append(list, task.ID)
			}
			return list
		}, sameRows[int])
		// A task that is queued after the list was shown rises into it, and those that were there give way to it.
		arrives := newcomers(tasks.Peek)
		mui.Show(func() bool { return len(tasks.Get()) == 0 }, func() {
			headerAndBody(header, func() {
				kit.StatusMessage(k, func() kit.StatusSpec {
					return kit.StatusSpec{Icon: "tasks", Shape: shapes.ShapeSunny, Title: a.T("tasksEmptyTitle")}
				})
			})
		}, func() {
			// The header is the first row of the list; the IDs of the tasks start at 1. The rows below a row that comes, goes or moves glide to
			// their places on the spring that the row that comes rises on, as a pose and with no layer, and a scroll is not glided
			// (pages.RowGlide): the list is virtual, and its rows cannot take room as they come or go.
			var width listWidth
			width.sized(mui.List(rows, func(id int) int { return id }, func(id int, _ mui.ListRow) {
				width.wide(func() {
					if id == 0 {
						header()
						return
					}
					position := func() kit.Position {
						list := rows.Get()
						return kit.PositionOf(slices.Index(list, id)-1, len(list)-1)
					}
					a.taskRow(k, id, position, arrives(id)).Style(s.Margin(0, gapXL, hairline, gapXL))
				})
			}).Style(s.Grow(1)).MoveAnimation(pages.RowGlide(k)).TrackScroll(a.pages.tasksList))
		})
	}).Style(s.Grow(1))
}

// viewStatus is the status of a task, as core.OrderTasks reads it.
func viewStatus(task taskView) string { return string(task.Status) }

// newcomers tells of the row of a task, as it is made, whether the task was queued after the list was shown: it is not among those that the list was made
// with, and its row is not made again as the list scrolls (the rows of the tasks that were there, and those that came, are made as they come into view).
func newcomers(tasks func() []taskView) func(id int) bool {
	initial := map[int]bool{}
	for _, task := range tasks() {
		initial[task.ID] = true
	}
	var shown bool
	mui.OnFrame(func(mui.Frame) bool {
		shown = true
		return false
	})
	return func(id int) bool {
		if !shown || initial[id] {
			return false
		}
		initial[id] = true
		return true
	}
}

// markOf is what the mark of a task shows of it (pages.TaskMark).
func markOf(task taskView) pages.MarkSpec {
	return pages.MarkSpec{Status: pages.Status(task.Status), Stage: string(task.Stage), Progress: progressOf(task)}
}

// progressOf is how far the download of a task has come, from 0 to 1, and negative where it does not say.
func progressOf(task taskView) float64 {
	if !task.HasProgress {
		return -1
	}
	return task.Progress
}

// waitingPlaces are the places in line of the tasks that wait, by their IDs, in
// each environment on its own.
func waitingPlaces(ordered []taskView) map[int]int {
	return core.WaitingPlaces(ordered, viewStatus,
		func(task taskView) string { return task.Environment }, func(task taskView) int { return task.ID })
}

// placeInLine is the place in line of the task of id while it waits, 0 otherwise, which a binding follows.
func (a *App) placeInLine(id int) int {
	return waitingPlaces(core.OrderTasks(a.mirror.tasks.Get(), viewStatus))[id]
}

// taskNow is the task of id as it is, which a binding follows; its ID is 0 once it is gone.
func (a *App) taskNow(id int) taskView {
	for _, task := range a.mirror.tasks.Get() {
		if task.ID == id {
			return task
		}
	}
	return taskView{}
}

// taskLeading is what a row of a task starts with: its place in line while it waits, and else its mark (pages.TaskMark), which says in a face of its own
// whether it waits, runs, succeeded, failed or was cancelled, and rings its check or shakes as the task ends. touches wake it with the rest of the row.
func (a *App) taskLeading(k kit.Ctx, id int, touches *pages.Touches) {
	cs := k.Colors()
	mui.DynamicOn(func() bool {
		return a.taskNow(id).Status == state.TaskQueued && a.placeInLine(id) > 0
	}, func(waiting bool) {
		if !waiting {
			pages.TaskMark(k, func() pages.MarkSpec { return markOf(a.taskNow(id)) }, 32, touches)
			return
		}
		mui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), k.Background(cs.SurfaceContainerHighest), s.Align(s.Center),
			s.Justify(s.Center)).Children(func() {
			kit.Line(k, func() string { return itoa(a.placeInLine(id)) }, kit.Emph(kit.LabelLarge), cs.OnSurfaceVariant, kit.InitialText())
		})
	})
}

// taskStatusText says how a task stands, in the row of the task, as the web interface and the phone say it: where it runs, how it stands,
// how far it has come while it runs, and what vfox said of a failure (pages.TaskInfo.StatusLine). A binding follows it.
func (a *App) taskStatusText(task taskView) string {
	about := a.taskInfo(task)
	about.Place = a.taskPlace(task.Environment)
	return about.StatusLine(a.T)
}

// retry runs task again. A vfox that is only read takes no task, which is said instead.
func (a *App) retry(task *state.VfoxTask) {
	if model, ok := a.workspace.Model(task.Environment); ok && model.Vfox.Availability() == state.VfoxOutdated {
		a.notifyOf(model, a.T("environmentReadOnly"))
		return
	}
	// Off the main thread: a task that copied a file into another environment copies it again, which waits.
	go a.workspace.Tasks.Retry(task)
}

// clearTasks takes the finished tasks out of the list, which Undo puts back with their output.
func (a *App) clearTasks() {
	finished := 0
	for _, task := range a.mirror.tasks.Peek() {
		if task.Ended {
			finished++
		}
	}
	if finished == 0 {
		return
	}
	clearing, cleared := a.workspace.Tasks.ClearFinishedCount()
	// Another device may have cleared them first: there is then nothing to say, nor to take back, where Undo would give
	// back what that device cleared.
	if clearing == 0 {
		return
	}
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("tasksCleared", "count", cleared), Action: a.T("actionUndo"), Group: "tasks-cleared",
		OnAction: func() {
			// Undo takes back its own clearing alone: tasks that were cleared again since, as from another device, stay so.
			if a.workspace.Tasks.RestoreClearing(clearing) == 0 {
				a.mustSee(a.T("tasksNotRestored"))
			}
		},
	})
}

// taskOpen says whether the output of the task of id shows, which the rows of the task, made anew as the list scrolls,
// share.
func (a *App) taskOpen(id int) *mui.Signal[bool] {
	open, ok := a.pages.openTasks[id]
	if !ok {
		open = mui.NewSignal(false)
		a.pages.openTasks[id] = open
	}
	return open
}

// taskRow is a task: what it does, how far it is, and its output. position is where it sits in its list, and arrives says that the task was queued after the
// list was shown, whose row then rises into the list. The mark of the row, its stages and its wave are awake while the pointer is over the row, and
// while the task runs.
func (a *App) taskRow(k kit.Ctx, id int, position func() kit.Position, arrives ...bool) mui.Element {
	cs := k.Colors()
	touches := pages.NewTouches(k, pages.Motion{})
	expanded := a.taskOpen(id)
	task := func() taskView { return a.taskNow(id) }
	statusText := func() string { return a.taskStatusText(task()) }
	toggle := func() { expanded.Set(!expanded.Peek()) }
	turn := k.Animate(func() float32 { return kit.Flag(expanded.Get()) }, kit.FastSpatial)
	trailing := func() {
		mui.Row().Children(func() {
			type button int
			mui.DynamicOn(func() button {
				switch status := task().Status; {
				case status.IsActive():
					return 1
				case status == state.TaskFailed || status == state.TaskCancelled || status == state.TaskSucceeded:
					return 2
				}
				return 0
			}, func(b button) {
				switch b {
				case 1:
					kit.IconButton(k, func() kit.IconButtonSpec {
						// Every row has the button: the name says whose task it cancels.
						tooltip := a.T("actionCancel")
						return kit.IconButtonSpec{
							ID: "cancel", Icon: "cancel", Tooltip: tooltip, Name: tooltip + " " + a.taskTitle(task().Command),
							OnClick: func() {
								if t := task().Task; t != nil {
									a.workspace.Tasks.Cancel(t)
								}
							},
						}
					})
				case 2:
					kit.IconButton(k, func() kit.IconButtonSpec {
						tooltip := a.T("actionRetry")
						return kit.IconButtonSpec{
							ID: "retry", Icon: "retry", Tooltip: tooltip, Name: tooltip + " " + a.taskTitle(task().Command),
							OnClick: func() {
								if t := task().Task; t != nil {
									a.retry(t)
								}
							},
						}
					})
				}
			})
			// The output is copied from the row, without opening it.
			kit.IconButton(k, func() kit.IconButtonSpec {
				// Every row has the button: the name says whose output it copies.
				tooltip := a.T("taskCopyOutput")
				return kit.IconButtonSpec{ID: "copy-output", Icon: "copy", Tooltip: tooltip, Name: tooltip + " " + a.taskTitle(task().Command), OnClick: func() {
					a.copy(a.taskLogOf(task()).text())
					a.notify(a.T("actionCopied"))
				}}
			})
			kit.Discloses(kit.IconButton(k, func() kit.IconButtonSpec {
				tooltip := a.T("taskShowOutput")
				if expanded.Get() {
					tooltip = a.T("taskHideOutput")
				}
				return kit.IconButtonSpec{ID: "toggle", Icon: "expandMore", Tooltip: tooltip, Name: tooltip + " " + a.taskTitle(task().Command), OnClick: toggle, Rotation: 180 * turn.Get()}
			}), expanded.Get, nil)
		})
	}
	titleStyle := kit.Emph(kit.BodyLarge)
	isLast := func() bool { p := position(); return p == kit.PosLast || p == kit.PosSingle }
	row := mui.Column().Key("task:" + itoa(id))
	touches.Attach(row)
	pages.Live(k, row, len(arrives) > 0 && arrives[0], func() bool { return task().Status == state.TaskFailed })
	return row.Children(func() {
		kit.ListItem(k, func() kit.ListItemSpec {
			now := task()
			itemPosition := position()
			switch {
			case expanded.Get() && itemPosition == kit.PosLast:
				itemPosition = kit.PosMiddle
			case expanded.Get() && itemPosition == kit.PosSingle:
				itemPosition = kit.PosFirst
			}
			return kit.ListItemSpec{
				// The row is one button, which assistive technology reads by its name:
				// the status is part of it, as it is of what the row shows.
				ID: "item", Position: itemPosition, Title: a.taskTitle(now.Command), TitleStyle: &titleStyle,
				Name: a.taskTitle(now.Command) + ", " + statusText(),
				Leading: func(func() kit.Color) {
					mui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						a.taskLeading(k, id, touches)
					})
				},
				SubtitleWidget: func(func() kit.Color) {
					mui.Column().Children(func() {
						kit.Label(k, statusText, kit.Type(kit.BodyMedium), func() kit.Color {
							if task().Status == state.TaskFailed {
								return cs.Error
							}
							return cs.OnSurfaceVariant
						}, kit.Lines(2), kit.Breakable())
						// How far it has come stays for a moment after the task ended, while its mark rings the check, and folds away.
						running := pages.Linger(k, func() bool { return task().Status == state.TaskRunning }, pages.Afterglow)
						kit.Collapsible(k, "running", running, func() {
							mui.Row().Style(s.Width(pages.TaskWaveWidth), s.MaxWidth(s.Percent(100)), s.Gap(12), s.Align(s.Center), s.Margin(gapS, 0, 0, 0)).Children(func() {
								mui.Show(func() bool { return task().Command.IsInstall() }, func() {
									pages.TaskStages(k, func() pages.StagesSpec {
										t := task()
										return pages.StagesSpec{Stage: string(t.Stage), Progress: progressOf(t), Status: pages.Status(t.Status)}
									}, touches)
								})
								pages.TaskWave(k, func() pages.WaveSpec {
									t := task()
									return pages.WaveSpec{ID: "progress", Label: a.taskTitle(t.Command), Status: pages.Status(t.Status), Progress: progressOf(t)}
								}, touches).Style(s.Grow(1))
							})
						})
					})
				},
				Trailing: trailing,
				OnClick:  toggle,
			}
		})
		kit.Collapsible(k, "output", expanded, func() {
			a.taskOutput(k, task, isLast).Style(s.Margin(hairline, 0, 0, 0))
		})
	})
}

// taskLog is the output of a task as the rows of the list that shows it: the command, the note that older lines were dropped,
// the lines that vfox printed or the note that it printed none, and the note of where the full log is. Only the tail of a
// finished task is kept; older lines are counted, not shown.
type taskLog struct {
	// head and tail are the rows before and after the lines.
	head, tail []string
	// lines are the lines of the output, or the one note that there are none (none).
	lines []string
	none  bool
	// first is the number that the first of the lines has among all that the task printed. A line keeps its number when older
	// ones are dropped from the top as new ones come, so the list, which knows its rows by them, stays at the line that the user
	// scrolled up to.
	first int
}

// taskLogOf is the output of the task, which a binding that calls it follows in the language of the interface.
func (a *App) taskLogOf(task taskView) taskLog {
	log := taskLog{head: []string{"$ " + task.Command.CommandLine()}, lines: task.Log, first: task.Dropped}
	if log.first > 0 {
		log.head = append(log.head, a.T("taskDroppedLines", "count", log.first))
	}
	if len(log.lines) == 0 {
		log.lines, log.none = []string{a.T("taskNoOutput")}, true
	}
	if task.LogFile != "" {
		log.tail = []string{a.T("taskFullLog") + ": " + task.LogFile}
	}
	return log
}

// rows is the number of rows of the list.
func (l taskLog) rows() int { return len(l.head) + len(l.lines) + len(l.tail) }

// logRow is a row of the output of a task: its text, and what the list knows it by.
type logRow struct {
	text string
	key  any
}

// row is the text of row i, and what the list knows the row by.
func (l taskLog) row(i int) (text string, key any) {
	switch {
	case i < len(l.head):
		return l.head[i], "head:" + itoa(i)
	case i < len(l.head)+len(l.lines):
		i -= len(l.head)
		if l.none {
			return l.lines[i], "none"
		}
		return l.lines[i], l.first + i
	}
	i -= len(l.head) + len(l.lines)
	return l.tail[i], "tail:" + itoa(i)
}

// text is the whole output, as the rows show it, which the button that copies it puts on the clipboard.
func (l taskLog) text() string {
	rows := make([]string, 0, l.rows())
	for i := range l.rows() {
		text, _ := l.row(i)
		rows = append(rows, text)
	}
	return strings.Join(rows, "\n")
}

// taskOutput is what vfox printed, under the command, which can be copied. It is a list of lines, of which only those in view are
// made and laid out: a log of 2000 lines, which a task that prints a lot keeps, was one text of 200 KB, which every frame in which
// a line came laid out whole, for hundreds of milliseconds.
func (a *App) taskOutput(k kit.Ctx, task func() taskView, isLast func() bool) mui.Element {
	cs := k.Colors()
	style := kit.Type(kit.BodySmall)
	style.Line = style.Size * 1.5
	log := mui.NewMemoFunc(func() taskLog { return a.taskLogOf(task()) }, nil)
	rows := func() []logRow {
		l := log.Get()
		list := make([]logRow, l.rows())
		for i := range list {
			list[i].text, list[i].key = l.row(i)
		}
		return list
	}
	// The corners at the foot of the output are those of the end of the list where the task is the last.
	bottom := mui.Untrack(func() float32 {
		if isLast() {
			return kit.CornerLargeInc
		}
		return kit.CornerExtraSmall
	})
	return kit.Panel(k, cs.SurfaceContainerHighest, kit.CornerExtraSmall, bottom, func() {
		mui.Row().Style(s.Padding(gapS, gapXS, gapM, gapL), s.Align(s.Start)).Children(func() {
			// The list follows its end, unless the user scrolled up from it (FollowEnd). The lines are one selection, which
			// a drag crosses from a line to the next, as far as the lines that are made.
			var width listWidth
			width.sized(mui.List(rows, func(row logRow) any { return row.key }, func(row logRow, _ mui.ListRow) {
				width.wide(func() {
					kit.Label(k, row.text, style, cs.OnSurface, kit.Monospace(), kit.Breakable())
				})
			}).FollowEnd().Style(s.Grow(1), s.Shrink(1), s.MaxHeight(320)).Selectable())
			kit.IconButton(k, func() kit.IconButtonSpec {
				// The output of every task that is open has the button, as every row has the one of its header: the name says whose it is.
				tooltip := a.T("taskCopyOutput")
				return kit.IconButtonSpec{ID: "copy", Icon: "copy", Tooltip: tooltip, Name: tooltip + " " + a.taskTitle(task().Command), OnClick: func() {
					a.copy(log.Peek().text())
					a.notify(a.T("actionCopied"))
				}}
			})
		})
	})
}
