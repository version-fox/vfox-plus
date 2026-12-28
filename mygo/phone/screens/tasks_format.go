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
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// taskListLimit bounds the tasks that the list shows: the newest ones.
const taskListLimit = 200

// taskTitleKeys are the messages of the titles of the tasks, by the name the computer
// gives the operation of the task; each names the SDK, with its version, as its
// subject. The web shows the plugin operations by their own names; the phone says
// the operations they are (add, remove, update).
var taskTitleKeys = map[string]string{
	remote.OperationInstall:          "taskInstall",
	remote.OperationInstallUse:       "taskInstallUse",
	remote.OperationUninstall:        "taskUninstall",
	remote.OperationUse:              "phoneTaskUse",
	remote.OperationUnuse:            "phoneTaskUnuse",
	remote.OperationAddPlugin:        "taskAddPlugin",
	remote.OperationRemovePlugin:     "phoneTaskRemovePlugin",
	remote.OperationUpdatePlugin:     "phoneTaskUpdatePlugin",
	remote.OperationUpdateAllPlugins: "phoneTaskUpdateAllPlugins",
	remote.OperationLink:             "taskLink",
	remote.OperationLinkDetect:       "taskLinkDetect",
	remote.OperationDoctorAdopt:      "phoneTaskDoctorAdopt",
}

// taskTitle is what a task does, as the web writes it: the operation and the SDK
// with its version, such as "Install nodejs@24.11.0". The alias operations have
// their own messages, which name the alias and the SDK. An operation that the
// phone does not know is said by its name.
func taskTitle(task remote.Task) string { return taskTitleBy(tr, task) }

// taskTitleBy is taskTitle said with say, such as once for a message that stays in the language it was said in.
func taskTitleBy(say sayer, task remote.Task) string {
	subject := task.Sdk
	if task.Version != "" {
		subject += "@" + task.Version
	}
	// The version of a copy is its name, and CopyOf the version that it copies.
	if task.CopyOf != "" {
		return say("taskInstallCopy", "name", task.Sdk, "version", task.CopyOf, "copy", task.Version)
	}
	switch task.Operation {
	case remote.OperationMigrate:
		// The folder that the versions move to is what the command line ends with.
		_, target, _ := strings.Cut(task.CommandLine, " migrate ")
		return say("taskMigrate", "path", target)
	case remote.OperationAliasSet:
		return say("taskAliasSet", "alias", task.Alias, "subject", subject)
	case remote.OperationAliasUnset:
		return say("taskAliasUnset", "alias", task.Alias, "subject", subject)
	}
	if key, ok := taskTitleKeys[task.Operation]; ok {
		// "Use globally" says where the use acts: a use in a project, or one that acts elsewhere, is named as the desktop names every use.
		if task.Operation == remote.OperationUse && !actsForTheUser(task) {
			key = "taskUse"
		}
		return strings.TrimSpace(say(key, "subject", subject))
	}
	return strings.TrimSpace(upperFirst(task.Operation) + " " + subject)
}

// actsForTheUser tells whether the use of a task is the user's own, the global version, which "Use globally" may say of it. A use that
// works in the folder of a project (Path, which asks no link of vfox where Unlink says so) is not, and neither is one whose command line
// says another scope than `--global` (`vfox use --global|--project <name>@<version>`, which is what the computer reads of a use for the
// picture of the overview): a computer with an older vfox+ leaves the folder out of a task, and its command line says the scope all the
// same. A task that says nothing of a scope has nothing against it, as the tasks of the fakes of the tests are.
func actsForTheUser(task remote.Task) bool {
	if task.Path != "" || task.Unlink {
		return false
	}
	words := strings.Fields(task.CommandLine)
	if i := slices.Index(words, "use"); i >= 0 && i+1 < len(words) && strings.HasPrefix(words[i+1], "-") {
		return words[i+1] == "--global"
	}
	return true
}

// upperFirst capitalises the first letter of s, as the web does with the names of
// the operations.
func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// taskLine is the line under the title of a task in the lists, which every interface says alike: where it runs, how it stands, how far its
// download has come while it runs, and what vfox said of a failure (pages.TaskInfo.StatusLine). place is the name of its environment on a
// computer that has more than one, and is empty on one that has only its own.
func taskLine(task remote.Task, place string) string {
	info := taskInfo(task)
	info.Place = place
	return info.StatusLine(tr)
}

// taskActive reports whether a task waits for its turn or runs, so that it can be
// cancelled.
func taskActive(status string) bool {
	return status == remote.TaskQueued || status == remote.TaskRunning
}

// taskRetryable reports whether a task stopped without success, so that it can run
// again.
func taskRetryable(status string) bool {
	return status == remote.TaskFailed || status == remote.TaskCancelled
}

// newestTasks returns the tasks that the list shows, the newest first: at most
// taskListLimit of them, and the number of the older ones that were left out. It
// returns a new slice, and does not change tasks.
func newestTasks(tasks []remote.Task) ([]remote.Task, int) {
	out := slices.Clone(tasks)
	slices.SortFunc(out, func(a, b remote.Task) int { return b.ID - a.ID })
	if len(out) > taskListLimit {
		return out[:taskListLimit], len(out) - taskListLimit
	}
	return out, 0
}

// taskWatch finds the tasks that ended since the last look, which the window
// reports as messages, as the web does. The first look at the tasks of a computer only
// records the statuses, since the tasks that ended before it are not news. A task that a
// later look has for the first time was queued since the look before, as far as anyone can
// tell: it may have run and ended in between, as the task of a vfox that fails at once
// does, so that no look showed it active, and its end is news as much as that of the
// others. A task of another computer, or of another run of its application, is another task
// even where it has the number of one that was watched (app.TaskIdentity), and the first
// look at another computer is a first one (follow).
type taskWatch struct {
	// seen holds the last status of each task that the watch has seen, of the computer that
	// it follows: the tasks that the computer lists, and some of those that it listed.
	seen   map[app.TaskIdentity]string
	looked bool
	// computer is the computer whose tasks seen holds (app.Place.Computer).
	computer int
	// place names the environment of a task in its message, when it returns one; nil
	// names none.
	place func(remote.Task) string
}

// taskWatchMemory is how many tasks that the computer no longer lists the watch keeps
// the status of, so that one that is listed again is not new to it. The computer lists at
// most the 50 finished tasks that it keeps and those that are active, so a task that it
// drops does not come back, and the watch keeps no more than it needs to be sure of it.
const taskWatchMemory = 256

// taskEnd is a task that ended, with the message that says how.
type taskEnd struct {
	task remote.Task
	text string
}

// follow tells the watch whose tasks its next look is of (app.Place.Computer). The tasks
// of another computer are not news to it, and nothing that it knew of the one before is
// of use: its next look is a first one.
func (w *taskWatch) follow(computer int) {
	if computer != w.computer {
		w.seen, w.looked, w.computer = nil, false, computer
	}
}

// observe takes the tasks of a look, and returns the tasks that succeeded, failed or
// were cancelled since the last look, with their messages. A task that it has not seen
// before counts as queued, after the first look: it ended in between, if it has ended. It
// keeps the statuses of the tasks, and of those that the computer stops listing, for a
// while (taskWatchMemory), so that a task that has ended is told once.
func (w *taskWatch) observe(tasks []remote.Task) []taskEnd {
	if w.seen == nil {
		w.seen = make(map[app.TaskIdentity]string, len(tasks))
	}
	var ends []taskEnd
	for _, task := range tasks {
		identity := app.IdentityOf(task)
		prev, known := w.seen[identity]
		w.seen[identity] = task.Status
		if !w.looked {
			continue
		}
		if !known {
			prev = remote.TaskQueued
		}
		if prev != remote.TaskQueued && prev != remote.TaskRunning {
			continue
		}
		// What the snack bar says is what every interface says (pages.TaskInfo.Ended): the task by its title, with its environment on a
		// computer with more than one, as done or failed, with what vfox said of a failure. A task that the person cancelled is not told.
		info := taskInfoBy(once, task)
		if w.place != nil {
			info.Place = w.place(task)
		}
		message := info.Ended(once)
		if message == "" {
			continue
		}
		ends = append(ends, taskEnd{task: task, text: message})
	}
	w.looked = true
	if len(w.seen) > taskWatchMemory {
		listed := make(map[app.TaskIdentity]string, len(tasks))
		for _, task := range tasks {
			identity := app.IdentityOf(task)
			listed[identity] = w.seen[identity]
		}
		w.seen = listed
	}
	return ends
}
