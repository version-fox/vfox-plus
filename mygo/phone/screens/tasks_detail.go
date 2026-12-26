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
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// taskCopy puts text on the clipboard, with the clipboard of mygo, as the desktop
// does. It is called from a click.
func taskCopy(text string) {
	mygo.Clipboard.WriteText(text)
}

// The states of a resource that a part of a page shows.
const (
	partReady = iota
	partFailed
	partLoading
)

// partOf is the state of a resource that a part shows: its value, why it has none, or
// that it loads.
func partOf[T any](res app.Resource[T]) int {
	if _, ok := res.Value(); ok {
		return partReady
	}
	if res.Phase() == app.Failed {
		return partFailed
	}
	return partLoading
}

// taskOutput is the output of a task as a page shows it: its newest lines (logTail),
// how many lines it has, and how many of them show.
type taskOutput struct {
	text, output string
	total, shown int
}

// taskDetail is what a task ran and printed: the command, how many lines of its
// output the computer dropped, the newest lines of the output, and the actions of
// the task. The row of the list (inList) also opens the task page. The row and the
// page show the same detail, and differ only in how many lines of output they show.
func (r *Root) taskDetail(k kit.Ctx, id int, lines int, inList bool) {
	cs := k.Colors()
	res := r.src.task.use(k, id)
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.DynamicOn(func() int { return partOf(res.Get()) }, func(part int) {
			switch part {
			case partFailed:
				kit.Label(k, func() string { return noticeText(app.KindOf(res.Get().Err())) }, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
			case partLoading:
				kit.LoadingIndicator(k, func() kit.LoadingSpec { return kit.LoadingSpec{ID: "detail", Size: 24, Label: tr("loading")} })
			default:
				task := res.SelectFunc(func(res *app.Resource[remote.Task]) remote.Task {
					task, _ := res.Value()
					return task
				}, func(a, b remote.Task) bool { return reflect.DeepEqual(a, b) })
				r.taskShown(k, id, task.Get, lines, inList)
			}
		})
	})
}

// taskShown is the detail of a task that has loaded, which task gives and which it
// follows.
func (r *Root) taskShown(k kit.Ctx, id int, task func() remote.Task, lines int, inList bool) {
	cs := k.Colors()
	places := r.taskPlaces(k)
	output := ui.NewMemo(func() taskOutput {
		text := strings.Join(task().Log, "\n")
		output, total, shown := logTail(text, lines, taskOutputBytes)
		return taskOutput{text: text, output: output, total: total, shown: shown}
	})
	// A row of the list names the environment of its task already.
	if !inList {
		place := func() string { return places(task()) }
		ui.Show(func() bool { return place() != "" }, func() {
			kit.Label(k, place, kit.Type(kit.LabelLarge), cs.Primary, kit.Breakable())
		})
	}
	kit.Label(k, func() string { return task().CommandLine }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
	kit.Collapsible(k, "droppedLines", func() bool { return task().DroppedLines > 0 }, func() {
		kit.Label(k, func() string { return droppedLines(task().DroppedLines) }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
	})
	ui.Show(func() bool { return output.Get().output == "" }, func() {
		kit.StatusMessage(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "docs", Title: tr("taskNoOutput")} })
	}, func() {
		kit.Collapsible(k, "outputTail", func() bool { o := output.Get(); return o.shown < o.total }, func() {
			note := func() string {
				o := output.Get()
				return tr("phoneTaskLogTail", "shown", o.shown, "total", o.total)
			}
			kit.Label(k, note, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
		})
		// The output follows its end, unless the user has scrolled up from it.
		ui.ScrollView().FollowEnd().Style(s.MaxHeight(260)).Children(func() {
			kit.Label(k, func() string { return output.Get().output }, kit.Type(kit.BodySmall), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable())
		})
	})
	// A task of the environment shown cannot run again with a vfox that is too old,
	// which is said where the button would be.
	view := r.environments(k)
	readOnly := func() bool { return view().outdated() && taskEnvironment(task()) == r.place.Get().Environment }
	kit.Collapsible(k, "retryReadOnly", func() bool { return taskRetryable(task().Status) && readOnly() }, func() {
		kit.Label(k, msg("phoneErrReadOnly"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
	})
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Show(func() bool { return taskActive(task().Status) }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "cancel", Kind: kit.TonalButton, Label: tr("actionCancel"), Icon: "cancel",
					OnClick: func() { r.taskCancel(id) },
				}
			})
		})
		ui.Show(func() bool { return taskRetryable(task().Status) && !readOnly() }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "retry", Kind: kit.TonalButton, Label: tr("actionRetry"), Icon: "retry",
					OnClick: func() { r.taskRetry(id) },
				}
			})
		})
		ui.Show(func() bool { return task().HasFullLog }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "full-log", Kind: kit.TextButton, Label: tr("taskFullLog"), Icon: "docs",
					OnClick: func() { r.app.Push(app.Page{Kind: app.PageLog, Name: strconv.Itoa(id)}) },
				}
			})
		})
		if inList {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "details", Kind: kit.TextButton, Label: tr("phoneTaskDetails"), Icon: "openInNew",
					OnClick: func() { r.app.Push(app.Page{Kind: app.PageTask, Name: strconv.Itoa(id)}) },
				}
			})
		}
		kit.IconButton(k, func() kit.IconButtonSpec {
			return kit.IconButtonSpec{
				ID: "copy", Icon: "copy", Tooltip: tr("phoneTaskCopyLog"),
				OnClick: func() {
					taskCopy(output.Peek().text)
					k.Env.ShowSnackbar(kit.Snack{Text: once("phoneCopied")})
				},
			}
		})
	})
}

// taskCancel cancels a task, which the computer runs or waits to run.
func (r *Root) taskCancel(id int) { r.doTask(id, r.service.CancelTask) }

// taskRetry runs a task that failed or was cancelled again.
func (r *Root) taskRetry(id int) { r.doTask(id, r.service.RetryTask) }

// doTask asks the computer for do on the task with id, in the background. The routes of the tasks are of the computer, so that the
// task says which environment a failure was about, which the snack bar names while the phone shows another one.
func (r *Root) doTask(id int, do func(ctx context.Context, id int) error) {
	computer, environment := r.service.Place().Computer, ""
	if at := slices.IndexFunc(r.tasks.Peek().Tasks, func(task remote.Task) bool { return task.ID == id }); at >= 0 {
		environment = taskEnvironment(r.tasks.Peek().Tasks[at])
	}
	r.Do(func(ctx context.Context) error {
		err := do(ctx, id)
		if err != nil && environment != "" {
			return &remote.EnvironmentError{Environment: environment, Computer: computer, Err: err}
		}
		return err
	}, "")
}

// taskClearFinished forgets the tasks that ended, on the computer.
func (r *Root) taskClearFinished() {
	count := finishedTasks(r.tasks.Peek().Tasks)
	// A computer with an older vfox+ cannot take the clearing back, and numbers none.
	inventory, _ := r.service.Inventory().Value()
	restorable := inventory.Supports(remote.FeatureRestoreClearedTasks)
	// The computer whose tasks are cleared, which is where the Undo puts them back.
	place := r.service.Place()
	r.Do(func(ctx context.Context) error {
		clearing, err := r.service.ClearFinished(ctx)
		if err != nil {
			return err
		}
		// A computer that numbers clearings numbers 0 one that forgot nothing, as where the tasks were cleared there
		// already: there is nothing to say, and an Undo of it would put back what that other clearing forgot.
		if restorable && clearing == 0 {
			return nil
		}
		// The clearing is taken back until the next one: the offer of an earlier one gives way to it.
		r.later(func() {
			// The clearing is of every environment of the computer, and goes with it.
			if r.service.Place().Computer != place.Computer {
				return
			}
			snack := kit.Snack{Text: once("tasksCleared", "count", count), Group: "tasks-cleared", Kind: computerKind(place.Computer)}
			if restorable {
				snack.Action = once("actionUndo")
				snack.OnAction = func() {
					r.service.DoUndo(func(ctx context.Context) error {
						restored, err := r.service.RestoreClearedAt(ctx, place, clearing)
						if err == nil && restored == 0 {
							r.sayNotUndone(place, "tasksNotRestored")
						}
						return err
					})
				}
			}
			r.env.ShowSnackbar(snack)
		})
		return nil
	}, "")
}

// droppedLines says how many old lines of the output of a task are gone.
func droppedLines(n int) string {
	return tr("taskDroppedLines", "count", n)
}
