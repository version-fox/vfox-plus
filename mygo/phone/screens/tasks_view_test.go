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
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// tasksWindow returns the window of a phone paired with f, on the list of tasks.
func tasksWindow(t *testing.T, f *tsFake) (*Root, *ui.Tester) {
	t.Helper()
	root := tsRoot(t, f)
	// The App is paired before the page is pushed: pairing closes the pages.
	root.App().SetSession(root.seen)
	if !root.App().Push(app.Page{Kind: app.PageTasks}) {
		t.Fatal("the list of tasks was refused")
	}
	return root, newTester(t, root, 480, 900)
}

// tsWaitInventory draws frames until the phone has read the inventory of the computer, which says that it takes a clearing back: the bar
// that a clearing makes offers an Undo only where it has been read, so that one that is pressed before it is has none (the computer that
// answers a moment late, as one that is busy does).
func tsWaitInventory(t *testing.T, root *Root, tt *ui.Tester) {
	t.Helper()
	tsWaitUntil(t, tt, "the inventory of the computer", func() bool {
		inventory, _ := root.service.Inventory().Value()
		return inventory.Supports(remote.FeatureRestoreClearedTasks)
	})
}

func TestTheListShowsEachStatusWithItsTitle(t *testing.T) {
	f := tsNewFake(t)
	half := 0.5
	running := tsTask(4, "installUse", "go", "1.24", remote.TaskRunning)
	running.Progress = &half
	alias := tsTask(7, "aliasSet", "java", "21", remote.TaskCancelled)
	alias.Alias, alias.FinishedAt = "lts", "2026-11-20T10:00:05Z"
	f.tsSetTasks(
		tsTask(5, "install", "nodejs", "24.11.0", remote.TaskQueued),
		running,
		tsTask(3, "uninstall", "java", "21", remote.TaskRunning),
		tsTask(2, "addPlugin", "nodejs", "", remote.TaskSucceeded),
		tsTask(1, "link", "node", "20", remote.TaskFailed),
		alias,
	)
	root, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Install nodejs@24.11.0")
	tsWaitInventory(t, root, tt)
	for _, want := range []string{
		"Queued", "Install and use go@1.24", "Running · 50%", "Uninstall java@21", "Running",
		"Add plugin nodejs", "Done", "Link node@20", "Failed", "Name alias lts for java@21", "Cancelled",
		"Clear finished",
	} {
		if !tsHas(tt, want) {
			t.Errorf("the list of tasks has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	tsShot(t, tt, "tasks-list")
	if err := tt.Click("Clear finished"); err != nil {
		t.Fatalf("Click(Clear finished): %v", err)
	}
	tsWaitCall(t, tt, f, "DELETE /api/tasks/finished")
	tsWaitUntil(t, tt, "the finished tasks to go", func() bool { return !tsHas(tt, "Done") })
	// The clearing is offered back, and there is nothing left to clear meanwhile.
	tsWaitText(t, tt, "3 tasks cleared")
	if info, ok := tt.AccessByRole(ui.RoleButton, "Clear finished"); !ok || !info.Disabled {
		t.Errorf("the button to clear what there is nothing of is %+v (%v)", info, ok)
	}
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	tsWaitCall(t, tt, f, "POST /api/tasks/finished/restore")
	tsWaitText(t, tt, "Done")
}

func TestTheListSaysSoWhenThereAreNoTasks(t *testing.T) {
	f := tsNewFake(t)
	_, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "No tasks yet.")
	tsWaitText(t, tt, "Install, update or remove a version, and its task is listed here.")
	tsShot(t, tt, "tasks-empty")
}

func TestATaskOpensItsOutputAndCanBeCancelled(t *testing.T) {
	f := tsNewFake(t)
	half := 0.5
	task := tsTask(4, "installUse", "go", "1.24", remote.TaskRunning)
	task.Progress = &half
	task.DroppedLines = 3
	task.Log = []string{"downloading go1.24", "unpacking go1.24"}
	f.tsSetTasks(task)
	_, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Install and use go@1.24")
	if err := tt.Click("Install and use go@1.24"); err != nil {
		t.Fatalf("Click(the row): %v", err)
	}
	tsWaitText(t, tt, "vfox installUse go@1.24")
	if !tsHas(tt, "3 earlier lines dropped") {
		t.Errorf("the open row does not say that lines were dropped; the frame shows %q", tt.Texts())
	}
	if !tt.HasText("unpacking go1.24") {
		t.Errorf("the open row does not show the newest output; the frame shows %q", tt.Texts())
	}
	tsShot(t, tt, "task-row-open")
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("Click(Cancel): %v", err)
	}
	tsWaitCall(t, tt, f, "POST /api/tasks/4/cancel")
	tsWaitText(t, tt, "Retry")
	// A task that was cancelled says that it was, and no percentage: the percentage is how far a task that runs has come.
	if !tsHas(tt, "Cancelled") || tsHas(tt, "Cancelled · 50%") {
		t.Errorf("the cancelled task is not shown as cancelled; the frame shows %q", tt.Texts())
	}
}

func TestTheDroppedLinesOfAnOutputAreCounted(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	for n, want := range map[int]string{1: "1 earlier line dropped", 2: "2 earlier lines dropped"} {
		if got := droppedLines(n); got != want {
			t.Errorf("droppedLines(%d) = %q, want %q", n, got, want)
		}
	}
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	for n, want := range map[int]string{1: "更早的 1 行日志已丢弃", 2: "更早的 2 行日志已丢弃"} {
		if got := droppedLines(n); got != want {
			t.Errorf("droppedLines(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTheTaskPageShowsTheNewestLinesAndTheFullLog(t *testing.T) {
	f := tsNewFake(t)
	task := tsTask(4, "installUse", "go", "1.24", remote.TaskFailed)
	task.ErrorMessage = "disk full"
	task.HasFullLog = true
	f.tsSetTasks(task)
	var lines []string
	for i := 1; i <= 700; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	f.logs[4] = strings.Join(lines, "\n") + "\n"
	root, tt := tasksWindow(t, f)
	root.App().Push(app.Page{Kind: app.PageTask, Name: "4"})
	tsWaitText(t, tt, "Install and use go@1.24")
	tsWaitText(t, tt, "Failed · disk full")
	tsShot(t, tt, "task-page")
	if err := tt.Click("Full log"); err != nil {
		t.Fatalf("Click(Full log): %v", err)
	}
	tsWaitText(t, tt, "Showing the last 500 of 700 lines.")
	if !tt.HasText("line 700") {
		t.Errorf("the full log does not show its last line; the frame shows %q", tt.Texts())
	}
	if !tt.HasText("line 201") || tt.HasText("line 200") {
		t.Error("the full log does not start at the 201st line, which is the first of the newest 500")
	}
	tsShot(t, tt, "log-page")
}

func TestAMissingFullLogSaysThereIsNoOutput(t *testing.T) {
	f := tsNewFake(t)
	task := tsTask(3, "uninstall", "java", "21", remote.TaskFailed)
	task.HasFullLog = true
	f.tsSetTasks(task)
	root, tt := tasksWindow(t, f)
	root.App().Push(app.Page{Kind: app.PageLog, Name: "3"})
	tsWaitText(t, tt, "No output yet.")
}

// TestAFinishedTaskIsAnnouncedOnAnyTab checks that the message of a task that ends is
// shown on the overview too: the web shows it on every page.
func TestAFinishedTaskIsAnnouncedOnAnyTab(t *testing.T) {
	f := tsNewFake(t)
	f.tsSetTasks(tsTask(9, "install", "node", "20", remote.TaskRunning))
	root := tsRoot(t, f)
	tt := newTester(t, root, 480, 900)
	// The first look only records the statuses, so the change comes after it.
	tsWaitUntil(t, tt, "the window to record the running task", func() bool { return root.watch.looked })
	f.tsSetStatus(9, remote.TaskFailed)
	root.Service().Refresh()
	tsWaitText(t, tt, "Install node@20 failed")
	if tab := root.App().Tab(); tab != app.TabOverview {
		t.Errorf("the message was shown with the window on tab %v, want the overview", tab)
	}
}

func TestAFinishedTaskIsAnnouncedOnce(t *testing.T) {
	f := tsNewFake(t)
	f.tsSetTasks(tsTask(9, "install", "node", "20", remote.TaskRunning))
	root := tsRoot(t, f)
	tt := newTester(t, root, 480, 900)
	tsWaitUntil(t, tt, "the window to record the running task", func() bool { return root.watch.looked })
	f.tsSetStatus(9, remote.TaskSucceeded)
	root.Service().Refresh()
	tsWaitText(t, tt, "Install node@20: done")
}

// A task that the list has for the first time after the phone has read it once may have ended
// already: the task of a vfox that fails at once is over before the phone asks for the list again, so
// no list ever showed it active, and the overview, which has no dock, would say nothing of it. Its
// end is news all the same, and is said once.
func TestATaskThatIsNewAndHasEndedAlreadyIsAnnouncedOnce(t *testing.T) {
	f := tsNewFake(t)
	root := tsRoot(t, f)
	tt := newTester(t, root, 480, 900)
	// The first look, of a list that holds no task, only records.
	tsWaitUntil(t, tt, "the window to look at the list of tasks", func() bool { return root.watch.looked })
	failed := tsTask(1, remote.OperationInstall, "node", "20", remote.TaskFailed)
	failed.ErrorMessage = "no such version"
	f.tsSetTasks(failed)
	root.Service().Refresh()
	// The message names the task and says why it failed; the list of recent tasks says it too, in its own words.
	tsWaitText(t, tt, "Install node@20 failed\nno such version")
	if tab := root.App().Tab(); tab != app.TabOverview {
		t.Errorf("the message was shown with the window on tab %v, want the overview", tab)
	}

	// Once: the person dismisses it, and neither another look at the same task nor the end of another one says it again.
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("Click(Close): %v; the frame shows %q", err, tt.Texts())
	}
	f.tsSetTasks(failed, tsTask(2, remote.OperationInstall, "deno", "2", remote.TaskRunning))
	root.Service().Refresh()
	tsWaitUntil(t, tt, "the window to look at the list again", func() bool { return len(root.watch.seen) == 2 })
	tsSettle(tt)
	if tsHas(tt, "Install node@20 failed\nno such version") {
		t.Errorf("the failure of a task that was announced is said again: %q", tt.Texts())
	}
	f.tsSetStatus(2, remote.TaskSucceeded)
	root.Service().Refresh()
	tsWaitText(t, tt, "Install deno@2: done")
	if tsHas(tt, "Install node@20 failed\nno such version") {
		t.Errorf("the failure of the first task is said with the end of the second: %q", tt.Texts())
	}
}

// A task of the computer that was paired before is not the one of the new computer
// that has its number: the end of the new computer's task #1, which ended before
// the phone saw it, is not announced as news.
func TestATaskOfANewComputerIsNotTheEndOfOneOfTheOld(t *testing.T) {
	task := func(sdk, version, status, created string) string {
		return `[{"id":1,"operation":"install","sdk":"` + sdk + `","version":"` + version + `","status":"` + status +
			`","commandLine":"","createdAt":"` + created + `","log":[],"droppedLines":0}]`
	}
	before := newPairDesktop(t)
	before.taskList = task("go", "1.23.0", remote.TaskRunning, "2026-12-01T10:00:00Z")
	after := newPairDesktop(t)
	after.taskList = task("nodejs", "22.0.0", remote.TaskSucceeded, "2026-11-30T09:00:00Z")
	root := pairSavedRoot(t, before.server.URL, before.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitFor(t, tt, "Install go@1.23.0")

	root.OpenURL(after.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	envClick(t, tt, "Trust and pair")
	pairWaitFor(t, tt, "Install nodejs@22.0.0")
	tt.Frame()
	if said := "Install nodejs@22.0.0: done"; hasText(tt, said) {
		t.Errorf("the task of the new computer that ended long ago is said to have ended: %q", tt.Texts())
	}
}

// A computer with an older vfox+ cannot take a clearing back, so none is offered.
func TestClearingTheTasksOfAnOlderComputerOffersNoUndo(t *testing.T) {
	f := tsNewFake(t)
	f.older = true
	f.tsSetTasks(tsTask(1, "install", "go", "1.24", remote.TaskSucceeded))
	_, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Install go@1.24")
	if err := tt.Click("Clear finished"); err != nil {
		t.Fatalf("Click(Clear finished): %v", err)
	}
	tsWaitCall(t, tt, f, "DELETE /api/tasks/finished")
	tsWaitText(t, tt, "1 task cleared")
	if tsHas(tt, "Undo") {
		t.Errorf("the clearing is offered back; the frame shows %q", tt.Texts())
	}
}

// Tasks that were cleared again since, as from another device, are not what Undo gives back: it says so instead.
func TestUndoOfAClearingThatAnotherCameAfterSaysSo(t *testing.T) {
	f := tsNewFake(t)
	f.tsSetTasks(tsTask(1, "install", "nodejs", "24.11.0", remote.TaskSucceeded))
	root, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Done")
	tsWaitInventory(t, root, tt)
	if err := tt.Click("Clear finished"); err != nil {
		t.Fatalf("Click(Clear finished): %v", err)
	}
	tsWaitText(t, tt, "1 task cleared")
	f.mu.Lock()
	f.clearing++
	f.mu.Unlock()
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	tsWaitText(t, tt, "The tasks were cleared again since, so they could not be put back.")
}

// A clearing that took nothing, as where the computer had cleared the tasks already, is not said and offers no Undo, which
// would put back what that other clearing forgot.
// A task that was cancelled while it ran is not cleared before its command has ended, which its finish says.
func TestACancelledTaskWhoseCommandGoesOnIsNotCounted(t *testing.T) {
	ending := tsTask(2, "install", "go", "1.23", remote.TaskCancelled)
	ended := tsTask(3, "install", "go", "1.22", remote.TaskCancelled)
	ended.FinishedAt = "2026-12-11T09:00:00Z"
	if n := finishedTasks([]remote.Task{tsTask(1, "install", "go", "1.24", remote.TaskSucceeded), ending, ended}); n != 2 {
		t.Errorf("%d tasks have ended, want 2: the one whose command goes on is none of them", n)
	}
}

func TestClearingWhatTheComputerHadClearedAlreadySaysNothing(t *testing.T) {
	f := tsNewFake(t)
	f.tsSetTasks(tsTask(1, "install", "go", "1.24", remote.TaskSucceeded))
	_, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Install go@1.24")
	tsSettle(tt)
	// The computer clears the tasks, which the phone has not heard of.
	f.mu.Lock()
	f.cleared, f.clearing, f.tasks = f.tasks, 1, []remote.Task{}
	f.mu.Unlock()
	if err := tt.Click("Clear finished"); err != nil {
		t.Fatalf("Click(Clear finished): %v", err)
	}
	tsWaitCall(t, tt, f, "DELETE /api/tasks/finished")
	tsWaitUntil(t, tt, "the list to be read again", func() bool { return !tsHas(tt, "Install go@1.24") })
	tsSettle(tt)
	for _, said := range []string{"1 task cleared", "Undo"} {
		if tsHas(tt, said) {
			t.Errorf("a clearing of nothing says %q; the frame shows %q", said, tt.Texts())
		}
	}
}
