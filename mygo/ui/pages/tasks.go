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

// What the pages say of a task of the queue of the computer, in the words of the web
// interface (progressText of mygo/web/src/task-text.ts), and how far it has come in the
// row of what it works on.

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// TaskInfo is what the pages say of a task: what it does, where, how far it has come,
// and why it failed.
type TaskInfo struct {
	Task
	// Title says what it does, as the list of the tasks names it: "Install nodejs@24.11.0".
	Title string
	// Place names its environment on a computer that has more than one, and is empty on
	// a computer that has only its own.
	Place string
	// Progress is how far its download has come, from 0 to 1, and negative where it does
	// not say.
	Progress float64
	// Error is what vfox said of a failure, empty where it said nothing, and ErrorCode the code of its reason where it has one: its
	// words are said in the language of the page (see Failure).
	Error     string
	ErrorCode string
	// Install says that the task installs a version, which has stages, and Stage is the stage that vfox said it reached (resolve, download,
	// verify, unpack or done), empty before it said any: the row of the stages and the shape of the mark follow it.
	Install bool
	Stage   string
}

// Doing says how a task that waits or runs stands, as the dock of the tasks and the
// rows that show a task say it:
// that it waits for its turn (taskStatusQueued), how far its download has come
// (taskDownloading), or that it runs (taskRunning).
func (t TaskInfo) Doing(text Text) string {
	switch {
	case t.Status == Queued:
		return text("taskStatusQueued")
	case t.Progress >= 0:
		return text("taskDownloading", "percent", int(math.Round(t.Progress*100)))
	}
	return text("taskRunning")
}

// Failure is what the page says of why a task failed: the message of its code in the language of text (the codes of
// state.TaskCodeUndoInUse and the others, which the three interfaces say in their own language), and what vfox said
// where the failure has no code that the page knows.
func (t TaskInfo) Failure(text Text) string {
	switch t.ErrorCode {
	case "planUndoRunInUse", "planUndoRunUnread":
		return text(t.ErrorCode)
	}
	return t.Error
}

// StatusLine is the line under the title of a task in the lists of the tasks, as the web interface says it
// (statusLine of mygo/web/src/task-text.ts): where it runs (on a computer with more than one environment), how it stands, how
// far its download has come while it runs, and what vfox said of a failure, joined with a middle dot: `Running · 42%`,
// `Failed · no such version`. The dock and the rows of the tools say how far a task has come with Doing instead.
func (t TaskInfo) StatusLine(text Text) string {
	var word string
	switch t.Status {
	case Queued:
		word = text("taskStatusQueued")
	case Running:
		word = text("taskStatusRunning")
	case Succeeded:
		word = text("taskStatusSucceeded")
	case Failed:
		word = text("taskStatusFailed")
	default:
		word = text("taskStatusCancelled")
	}
	var percent, message string
	if t.Status == Running && t.Progress >= 0 {
		percent = strconv.Itoa(int(math.Round(t.Progress*100))) + "%"
	}
	if t.Status == Failed {
		message = t.Failure(text)
	}
	return join(" · ", t.Place, word, percent, message)
}

// Ended is what the snack bar says of a task that ended, which every interface says alike: what the task was, with its
// environment on a computer with more than one (`taskInEnvironment`), as done (`taskSucceeded`) or, for a failure,
// failed (`taskFailed`) with what vfox said on the line after. A task that was cancelled is not said, as the person asked
// for it: the text is empty, and so it is for a task that has not ended.
func (t TaskInfo) Ended(text Text) string {
	title := t.Title
	if t.Place != "" {
		title = text("taskInEnvironment", "title", title, "name", t.Place)
	}
	switch t.Status {
	case Succeeded:
		return text("taskSucceeded", "title", title)
	case Failed:
		return strings.TrimSpace(text("taskFailed", "title", title) + "\n" + t.Failure(text))
	}
	return ""
}

// progressWidth is the width in dp of how far a task has come, at the end of a row.
const progressWidth = 220

// TaskInfoValue is what TaskProgress takes: a TaskInfo, which it reads once, or a function giving one, which it follows.
type TaskInfoValue interface {
	TaskInfo | func() TaskInfo
}

// TaskProgress shows at the end of a row how far the task that works on what the row is
// about has come, with the button that cancels it: a wavy bar, which stands still while
// the task waits and moves while it runs without saying how far, and under it what the
// dock of the tasks says (Doing). The rows of the tools of a project and of the versions
// of a plugin show it, on the desktop and on the phone. It follows task, given as a function, as the task goes on.
func TaskProgress[I TaskInfoValue](k kit.Ctx, text Text, task I, cancel func()) ui.Element {
	info := valueOf[TaskInfo](task)
	return ui.Row().Style(s.Width(progressWidth), s.MaxWidth(s.Percent(100)), s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			kit.WavyProgress(k, func() kit.WavySpec {
				task := info()
				value, indeterminate := 0.0, task.Status == Running && task.Progress < 0
				if task.Status == Running && task.Progress >= 0 {
					value = task.Progress
				}
				return kit.WavySpec{ID: "progress", Value: value, Indeterminate: indeterminate, Label: task.Title}
			})
			kit.Label(k, func() string { return info().Doing(text) }, kit.Type(kit.LabelSmall), k.Colors().OnSurfaceVariant, kit.Breakable())
		})
		kit.IconButton(k, func() kit.IconButtonSpec {
			return kit.IconButtonSpec{ID: "cancel", Icon: "cancel", Tooltip: text("actionCancel"), OnClick: cancel}
		})
	})
}
