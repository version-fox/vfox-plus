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
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// tasksInEnglish sets the English messages for a test, which reads them.
func tasksInEnglish(t *testing.T) {
	t.Helper()
	i18n.SetLanguage(i18n.English)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
}

func TestTasksTitleFollowsTheWebRules(t *testing.T) {
	tasksInEnglish(t)
	cases := []struct {
		name string
		task remote.Task
		want string
	}{
		{"install with its version", remote.Task{Operation: remote.OperationInstall, Sdk: "nodejs", Version: "24.11.0"}, "Install nodejs@24.11.0"},
		{"install and use", remote.Task{Operation: remote.OperationInstallUse, Sdk: "go", Version: "1.24"}, "Install and use go@1.24"},
		{"uninstall without a version", remote.Task{Operation: remote.OperationUninstall, Sdk: "java"}, "Uninstall java"},
		{"alias set names the alias", remote.Task{Operation: remote.OperationAliasSet, Sdk: "java", Version: "21", Alias: "lts"}, "Name alias lts for java@21"},
		{"alias unset", remote.Task{Operation: remote.OperationAliasUnset, Sdk: "java", Alias: "lts"}, "Remove alias lts of java"},
		{"a plugin added by its name", remote.Task{Operation: remote.OperationAddPlugin, Sdk: "nodejs"}, "Add plugin nodejs"},
		{"update of every plugin", remote.Task{Operation: remote.OperationUpdateAllPlugins}, "Update all"},
		{"an operation the phone does not know", remote.Task{Operation: "frobnicate", Sdk: "x"}, "Frobnicate x"},
		{"a copy names the version and the copy", remote.Task{
			Operation: remote.OperationInstall, Sdk: "python", Version: "3.12.7-copy", CopyOf: "3.12.7",
		}, "Install a copy of python 3.12.7 as 3.12.7-copy"},
		{"a copy that is used once installed", remote.Task{
			Operation: remote.OperationInstallUse, Sdk: "go", Version: "tools", CopyOf: "1.24.0",
		}, "Install a copy of go 1.24.0 as tools"},
		{"a move of the installed versions", remote.Task{
			Operation: remote.OperationMigrate, CommandLine: "vfox migrate /data/my sdks",
		}, "Move installed versions to /data/my sdks"},
	}
	for _, tc := range cases {
		if got := taskTitle(tc.task); got != tc.want {
			t.Errorf("%s: taskTitle = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestTheMessagesOfTasksAreInTheCatalogues(t *testing.T) {
	for op, key := range taskTitleKeys {
		for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
			if !i18n.Has(lang, key) {
				t.Errorf("operation %s: the message %q is missing in %s", op, key, lang)
			}
		}
	}
}

// A title of a task is a message with the subject in it, and not words put together: every operation that the
// phone knows has one, with or without an SDK, in both languages.
func TestTheTitleOfATaskIsAMessageOfItsOwn(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		i18n.SetLanguage(lang)
		for op := range taskTitleKeys {
			for _, task := range []remote.Task{{Operation: op, Sdk: "nodejs", Version: "24.11.0"}, {Operation: op}} {
				title := taskTitle(task)
				if title == "" || strings.Contains(title, "{") || strings.HasSuffix(title, " ") {
					t.Errorf("%s: the title of %+v is %q", lang, task, title)
				}
			}
		}
	}
	i18n.SetLanguage(i18n.Chinese)
	if got := taskTitle(remote.Task{Operation: remote.OperationUse, Sdk: "nodejs", Version: "24"}); got != "设为全局 nodejs@24" {
		t.Errorf("the title of a task that uses a version, in Chinese: %q", got)
	}
}

// useTitles are the uses of go@1.24 that the lists, the dock and the page of a task name, with the title that each has in English and in Chinese.
// "Use globally" says where the use acts, which only a use that acts for the user may say: a use in a project, and a use that says it acts
// elsewhere, are named as the desktop names every use, which says no more than is known. The computer says the scope of a use as the flag of
// its command line (`vfox use --global|--project`), and the folder of a project use as Path, which a computer with an older vfox+ leaves out.
func useTitles() []struct {
	name    string
	task    remote.Task
	english string
	chinese string
} {
	use := func(path, commandLine string, unlink bool) remote.Task {
		return remote.Task{Operation: remote.OperationUse, Sdk: "go", Version: "1.24", Path: path, CommandLine: commandLine, Unlink: unlink}
	}
	unuse := remote.Task{Operation: remote.OperationUnuse, Sdk: "go", Path: "/work/app", CommandLine: "vfox unuse --project go"}
	const (
		globally, globallyZh = "Use globally go@1.24", "设为全局 go@1.24"
		plainly, plainlyZh   = "Use go@1.24", "使用 go@1.24"
	)
	return []struct {
		name    string
		task    remote.Task
		english string
		chinese string
	}{
		{"global", use("", "vfox use --global go@1.24", false), globally, globallyZh},
		// A task that says no command line, as the fakes of the tests make them, has nothing that says another scope.
		{"no scope said", use("", "", false), globally, globallyZh},
		{"project", use("/work/app", "vfox use --project go@1.24", false), plainly, plainlyZh},
		{"project without a link", use("/work/app", "vfox use --project --unlink go@1.24", true), plainly, plainlyZh},
		// A computer with an older vfox+ names no folder, and its command line says the scope all the same.
		{"project of a computer that names no folder", use("", "vfox use --project go@1.24", false), plainly, plainlyZh},
		{"session", use("", "vfox use --session go@1.24", false), plainly, plainlyZh},
		{"a folder that the command line does not name", use("/work/app", "", false), plainly, plainlyZh},
		// An unuse has its own words, which say no scope, in whichever scope it acts.
		{"unuse", unuse, "Unuse go", "取消使用 go"},
	}
}

func TestTheTitleOfAUseSaysGloballyOnlyOfOneThatActsForTheUser(t *testing.T) {
	tasksInEnglish(t)
	for _, tc := range useTitles() {
		t.Run(tc.name, func(t *testing.T) {
			if got := taskTitle(tc.task); got != tc.english {
				t.Errorf("the title is %q, want %q", got, tc.english)
			}
			// The dock and the snack bars say the title as the lists do.
			if got := taskInfo(tc.task).Title; got != tc.english {
				t.Errorf("the dock names it %q, want %q", got, tc.english)
			}
		})
	}
}

func TestTheTitleOfAUseSaysGloballyOnlyOfOneThatActsForTheUserInChinese(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	i18n.SetLanguage(i18n.Chinese)
	for _, tc := range useTitles() {
		t.Run(tc.name, func(t *testing.T) {
			if got := taskTitle(tc.task); got != tc.chinese {
				t.Errorf("the title is %q, want %q", got, tc.chinese)
			}
			if got := taskInfo(tc.task).Title; got != tc.chinese {
				t.Errorf("the dock names it %q, want %q", got, tc.chinese)
			}
		})
	}
}

// The line under the title of a task in the lists is the one that the desktop and the web interface say: where it runs, how it stands,
// how far it has come while it runs, and why a failure failed (pages.TaskInfo.StatusLine).
func TestTheLineOfATaskSaysWhereHowAndHowFar(t *testing.T) {
	tasksInEnglish(t)
	half := 0.4
	cases := []struct {
		task  remote.Task
		place string
		want  string
	}{
		{remote.Task{Status: remote.TaskQueued}, "", "Queued"},
		{remote.Task{Status: remote.TaskRunning, Progress: &half}, "", "Running · 40%"},
		{remote.Task{Status: remote.TaskRunning}, "", "Running"},
		{remote.Task{Status: remote.TaskRunning, Progress: &half}, "Ubuntu", "Ubuntu · Running · 40%"},
		{remote.Task{Status: remote.TaskSucceeded}, "", "Done"},
		{remote.Task{Status: remote.TaskFailed}, "", "Failed"},
		{remote.Task{Status: remote.TaskFailed, ErrorMessage: "disk full"}, "", "Failed · disk full"},
		{remote.Task{Status: remote.TaskCancelled, Progress: &half}, "", "Cancelled"},
	}
	for _, tc := range cases {
		if got := taskLine(tc.task, tc.place); got != tc.want {
			t.Errorf("taskLine(%s, %q) = %q, want %q", tc.task.Status, tc.place, got, tc.want)
		}
	}
}

func TestTheOverviewListsTheActiveTasksAndTheLastThatEnded(t *testing.T) {
	tasks := []remote.Task{
		{ID: 1, Status: remote.TaskSucceeded, FinishedAt: "2026-11-29T10:00:00Z"},
		{ID: 2, Status: remote.TaskRunning},
		{ID: 3, Status: remote.TaskFailed, FinishedAt: "2026-11-29T12:00:00Z"},
		{ID: 4, Status: remote.TaskQueued},
		{ID: 5, Status: remote.TaskCancelled, FinishedAt: "2026-11-29T11:00:00Z"},
		{ID: 6, Status: remote.TaskSucceeded, FinishedAt: "2026-11-29T09:00:00Z"},
		{ID: 7, Status: remote.TaskSucceeded, FinishedAt: "2026-11-29T09:00:00Z"},
	}
	ids := func(tasks []remote.Task) []int {
		var out []int
		for _, task := range tasks {
			out = append(out, task.ID)
		}
		return out
	}
	if got := ids(activeTasks(tasks)); !slices.Equal(got, []int{4, 2}) {
		t.Errorf("the active tasks are %v, want 4 and 2", got)
	}
	if got := ids(recentTasks(tasks)); !slices.Equal(got, []int{3, 5, 1}) {
		t.Errorf("the recent tasks are %v, want 3, 5 and 1", got)
	}
	if got := ids(recentTasks(tasks[5:])); !slices.Equal(got, []int{7, 6}) {
		t.Errorf("the tasks that ended at once are %v, want the newer first", got)
	}
	if tasks[0].ID != 1 || tasks[6].ID != 7 {
		t.Error("the lists of the overview reordered the tasks that they were given")
	}
}

func TestTheListIsNewestFirstAndBounded(t *testing.T) {
	var tasks []remote.Task
	for id := 1; id <= taskListLimit+5; id++ {
		tasks = append(tasks, remote.Task{ID: id})
	}
	before := tasks[0].ID
	out, cut := newestTasks(tasks)
	if len(out) != taskListLimit || cut != 5 {
		t.Fatalf("newestTasks kept %d and cut %d, want %d and 5", len(out), cut, taskListLimit)
	}
	if out[0].ID != taskListLimit+5 || out[len(out)-1].ID != 6 {
		t.Errorf("the list runs from %d to %d, want from %d to 6", out[0].ID, out[len(out)-1].ID, taskListLimit+5)
	}
	if tasks[0].ID != before || tasks[0].ID != 1 {
		t.Error("newestTasks changed the tasks it was given")
	}
}

func TestTheWatchReportsTheTasksThatEndedSinceTheLastLook(t *testing.T) {
	tasksInEnglish(t)
	var watch taskWatch
	install := func(id int, status string) remote.Task {
		return remote.Task{ID: id, Operation: remote.OperationInstall, Sdk: "nodejs", Version: strconv.Itoa(id), Status: status}
	}
	first := []remote.Task{
		install(1, remote.TaskRunning),
		install(2, remote.TaskQueued),
		install(3, remote.TaskRunning),
	}
	if got := watch.observe(first); len(got) != 0 {
		t.Fatalf("the first look reported %v; the tasks that ended before it are not news", got)
	}
	failed := install(2, remote.TaskFailed)
	failed.ErrorMessage = "disk full"
	second := []remote.Task{install(1, remote.TaskSucceeded), failed, install(3, remote.TaskCancelled), install(4, remote.TaskSucceeded)}
	var got []string
	for _, ended := range watch.observe(second) {
		got = append(got, ended.text)
	}
	// A task is told by what it was, as the desktop and the web interface tell it; the person cancelled task 3, which is not told.
	want := []string{"Install nodejs@1: done", "Install nodejs@2 failed\ndisk full", "Install nodejs@4: done"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the look reported %q, want %q (task 4 is new, so it was queued since the last look, and it has ended)", got, want)
	}
	if again := watch.observe(second); len(again) != 0 {
		t.Errorf("the same tasks again reported %v", again)
	}
}

// A task that the first look does not have is queued since then, and told when it has ended:
// a vfox that fails at once ends the task before any look at it shows it active. Told once, and
// not before it has ended.
func TestATaskThatIsNewAndHasEndedIsReportedOnce(t *testing.T) {
	tasksInEnglish(t)
	var watch taskWatch
	if got := watch.observe([]remote.Task{{ID: 1, Status: remote.TaskRunning}}); len(got) != 0 {
		t.Fatalf("the first look reported %v", got)
	}
	failed := remote.Task{ID: 2, Operation: remote.OperationInstall, Sdk: "nodejs", Version: "99", Status: remote.TaskFailed, ErrorMessage: "no such version", CreatedAt: "2026-12-06T10:00:00Z"}
	list := []remote.Task{
		{ID: 1, Status: remote.TaskRunning}, failed,
		{ID: 3, Operation: remote.OperationInstall, Sdk: "go", Version: "1", Status: remote.TaskRunning, CreatedAt: "2026-12-06T10:00:01Z"},
	}
	got := watch.observe(list)
	if len(got) != 1 || got[0].task.ID != 2 || got[0].text != "Install nodejs@99 failed\nno such version" {
		t.Fatalf("the look reported %v, want the failure of task 2 only: task 3 has not ended", got)
	}
	if again := watch.observe(list); len(again) != 0 {
		t.Errorf("the same tasks again reported %v: a task that ended is told once", again)
	}
	list[2].Status = remote.TaskSucceeded
	if got := watch.observe(list); len(got) != 1 || got[0].task.ID != 3 || got[0].text != "Install go@1: done" {
		t.Errorf("the end of task 3, which was new and active, reported %v", got)
	}
}

// The first look at a computer reports nothing, whatever the watch knew of the one before,
// and a task of another computer is not the one that has its number. The looks after it are
// those of a watch that has looked.
func TestTheFirstLookAtAComputerReportsNothing(t *testing.T) {
	tasksInEnglish(t)
	var watch taskWatch
	watch.follow(1)
	watch.observe([]remote.Task{{ID: 1, Status: remote.TaskRunning, CreatedAt: "2026-12-06T10:00:00Z"}})
	// Another computer: its task 1 has ended since long before.
	watch.follow(2)
	if got := watch.observe([]remote.Task{{ID: 1, Status: remote.TaskSucceeded, CreatedAt: "2026-11-30T09:00:00Z"}}); len(got) != 0 {
		t.Fatalf("the first look at the second computer reported %v", got)
	}
	// Its later looks are looks: a new task that has ended is reported, once, and the same computer, said again, is no other.
	watch.follow(2)
	list := []remote.Task{
		{ID: 1, Status: remote.TaskSucceeded, CreatedAt: "2026-11-30T09:00:00Z"},
		{ID: 2, Status: remote.TaskFailed, ErrorMessage: "disk full", CreatedAt: "2026-12-06T10:05:00Z"},
	}
	if got := watch.observe(list); len(got) != 1 || got[0].task.ID != 2 {
		t.Fatalf("the second look at the second computer reported %v, want the failure of its task 2", got)
	}
	watch.follow(2)
	if got := watch.observe(list); len(got) != 0 {
		t.Errorf("the same list again reported %v", got)
	}
	// A computer that is shown again is a first look again: what ended meanwhile is not news.
	watch.follow(3)
	if got := watch.observe(list); len(got) != 0 {
		t.Errorf("the first look at the third computer reported %v", got)
	}
}

// A task that the list drops and lists again is not new: one that had ended is not told
// again, and one that was active when it was dropped is told once, as it ended since the
// watch saw it.
func TestATaskThatTheListDroppedIsNotNewWhenItComesBack(t *testing.T) {
	tasksInEnglish(t)
	var watch taskWatch
	watch.observe([]remote.Task{{ID: 7, Status: remote.TaskRunning}, {ID: 8, Status: remote.TaskRunning}, {ID: 9, Status: remote.TaskSucceeded}})
	if got := watch.observe([]remote.Task{{ID: 7, Status: remote.TaskRunning}, {ID: 8, Status: remote.TaskSucceeded}, {ID: 9, Status: remote.TaskSucceeded}}); len(got) != 1 || got[0].task.ID != 8 {
		t.Fatalf("task 8 ended, and the look reported %v", got)
	}
	if got := watch.observe(nil); len(got) != 0 {
		t.Fatalf("a look at no task reported %v", got)
	}
	back := watch.observe([]remote.Task{{ID: 7, Status: remote.TaskFailed}, {ID: 8, Status: remote.TaskSucceeded}, {ID: 9, Status: remote.TaskSucceeded}})
	if len(back) != 1 || back[0].task.ID != 7 {
		t.Errorf("the tasks came back and the look reported %v, want task 7 only: it ended since it was seen; 8 was told, and 9 had ended before", back)
	}
}

// The watch keeps the statuses of the tasks that the computer no longer lists only up to a
// bound, and the tasks that it lists are kept whatever it holds.
func TestTheWatchKeepsABoundedMemoryOfTheTasksThatTheListDropped(t *testing.T) {
	tasksInEnglish(t)
	var watch taskWatch
	watch.observe([]remote.Task{{ID: 1, Status: remote.TaskRunning}})
	for id := 2; id < 2*taskWatchMemory; id++ {
		watch.observe([]remote.Task{{ID: id, Status: remote.TaskSucceeded}})
		if len(watch.seen) > taskWatchMemory {
			t.Fatalf("the watch holds %d tasks after %d looks, more than the %d that it may keep", len(watch.seen), id, taskWatchMemory)
		}
	}
	if _, kept := watch.seen[app.IdentityOf(remote.Task{ID: 2*taskWatchMemory - 1})]; !kept {
		t.Error("the watch does not hold the task that the last look listed")
	}
}
