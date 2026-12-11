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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// undoKept is what the phone says where it undoes nothing.
const undoKept = "Not undone: it was changed since"

// finishTasks ends every task of the computer, which succeeded, as the computer does with what it ran.
func finishTasks(fake *sdkFake) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	for i := range fake.Tasks {
		fake.Tasks[i].Status = remote.TaskSucceeded
	}
}

// change changes what the computer has, as someone else does.
func change(fake *sdkFake, edit func()) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	edit()
}

// An Undo writes back what was there before only while what the action wrote is still there: a change made since, on the
// computer or from another device, stays, and the phone says that it undid nothing.
func TestAnUndoKeepsWhatWasChangedSince(t *testing.T) {
	// undoes presses Undo once the one task of the action has ended, and expects no other task.
	undoes := func(t *testing.T, tt *ui.Tester, fake *sdkFake) {
		t.Helper()
		// The snack bar of the end of the task comes in above the Undo, which has it move: let it get there.
		tt.Advance(time.Second)
		tt.Frame()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWaitText(t, tt, undoKept)
		sdkSettle(tt)
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the undo wrote over what was changed since: %+v", got)
		}
	}
	// acted waits for the task of the action, which then ends, and for the phone to say that it did, as it does before a
	// person gets to the Undo: what the phone says last would take the place of what the Undo says.
	acted := func(t *testing.T, tt *ui.Tester, fake *sdkFake) {
		t.Helper()
		sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
		finishTasks(fake)
		fake.events <- [2]string{remote.EventTask, "{}"}
		sdkWait(t, tt, "the end of the task is not told", func() bool {
			return slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.HasSuffix(text, ": done") })
		})
	}

	t.Run("the global version", func(t *testing.T) {
		fake := sdkDetailFake(t)
		root, tt := sdkActionsPage(t, fake)
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		acted(t, tt, fake)
		sdkWaitText(t, tt, "go has no global version now")
		// Meanwhile another version was chosen on the computer.
		change(fake, func() {
			fake.Inventory.Installed.Value[0].Current, fake.Inventory.Installed.Value[0].HasCurrent = "1.21.0", true
		})
		undoes(t, tt, fake)
	})

	t.Run("an alias", func(t *testing.T) {
		fake := sdkDetailFake(t)
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "Options")
		if err := tt.Click("Options"); err != nil {
			t.Fatalf("Click(Options): %v", err)
		}
		sdkSettle(tt)
		sdkWaitText(t, tt, "Remove")
		change(fake, func() { fake.Aliases["go"] = nil })
		if err := tt.Click("Remove"); err != nil {
			t.Fatalf("Click(Remove): %v", err)
		}
		acted(t, tt, fake)
		sdkWaitText(t, tt, "Removed alias latest")
		// Meanwhile the alias was named again, for another version.
		change(fake, func() { fake.Aliases["go"] = []remote.VersionAlias{{Sdk: "go", Alias: "latest", Target: "go@1.21.0"}} })
		undoes(t, tt, fake)
	})

	t.Run("a tool of a project", func(t *testing.T) {
		fake := projectFake(t)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		if err := tt.Click("Actions: nodejs"); err != nil {
			t.Fatalf("Click(Actions: nodejs): %v", err)
		}
		sdkSettle(tt)
		if err := tt.Click("Remove from project"); err != nil {
			t.Fatalf("Click(Remove from project): %v", err)
		}
		acted(t, tt, fake)
		sdkWaitText(t, tt, "Removed nodejs from app")
		// Meanwhile the project asked for another version of it.
		change(fake, func() {
			fake.Projects.Projects[0].Tools[0] = remote.ProjectTool{Sdk: "nodejs", Required: "20.19.5", Current: "20.19.5", Plugin: true}
		})
		undoes(t, tt, fake)
	})

	t.Run("a value of the configuration", func(t *testing.T) {
		f := settingsServer(t)
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
		press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
		tsSettle(tt)
		if err := tt.Click("Reset"); err != nil {
			t.Fatalf("Click(Reset): %v", err)
		}
		tsWaitText(t, tt, "proxy.url is back to its default")
		// Meanwhile the address was set on the computer.
		f.mu.Lock()
		f.config = []remote.ConfigEntry{{Key: "proxy.url", Value: "http://other:8080"}}
		f.mu.Unlock()
		tsSettle(tt)
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v", err)
		}
		tsWaitText(t, tt, undoKept)
		tsSettle(tt)
		for _, call := range configCalls(f) {
			if call == `PUT /api/config {"key":"proxy.url","value":"http://proxy:3128"}` {
				t.Errorf("the undo wrote over what was set since: %q", configCalls(f))
			}
		}
	})
}

// An Undo writes nothing where the action changed nothing, as one that failed, and runs after an action that has not ended,
// which has written nothing yet.
func TestAnUndoOfAnActionThatFailedWritesNothing(t *testing.T) {
	fake := sdkDetailFake(t)
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.22.0")
	if err := tt.Click("Stop using"); err != nil {
		t.Fatalf("Click(Stop using): %v", err)
	}
	sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	change(fake, func() { fake.Tasks[0].Status = remote.TaskFailed })
	sdkSettle(tt)
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkSettle(tt)
	sdkWait(t, tt, "the task is not asked about", func() bool { return len(fake.Requests("GET", "/api/tasks/1")) > 0 })
	sdkSettle(tt)
	if got := sdkTaskRequests(t, fake); len(got) != 1 {
		t.Errorf("the undo of a failed action wrote: %+v", got)
	}
}

// Of the offers to undo what was done to one thing, the newest is the one that stands: an older one would write back what was
// there before the one that it is of.
func TestTheNewestUndoOfAThingIsTheOneThatStands(t *testing.T) {
	// offered is how many offers to undo the window shows, once the snack bars have come and gone.
	offered := func(tt *ui.Tester) int {
		tt.Advance(time.Second)
		tt.Frame()
		count := 0
		for _, text := range tt.Texts() {
			if text == "Undo" {
				count++
			}
		}
		return count
	}
	// done waits for the computer to have the nth task of the action, and for the phone to say what it did. The computer then
	// forgets the task, as one that was cleared, so that no snack bar of its end takes the place of an offer to undo, and what
	// was chosen from, a menu or a row, is there to be chosen from again.
	done := func(t *testing.T, tt *ui.Tester, fake *sdkFake, n int, said string) {
		t.Helper()
		sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == n })
		sdkWaitText(t, tt, said)
		change(fake, func() { fake.Tasks = nil })
		fake.events <- [2]string{remote.EventTask, "{}"}
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	}
	check := func(t *testing.T, tt *ui.Tester) {
		t.Helper()
		if got := offered(tt); got != 1 {
			t.Errorf("%d offers to undo, want 1; the frame shows %q", got, tt.Texts())
		}
	}

	// The computer of these changes nothing, so that each thing can be done again.
	t.Run("the global version", func(t *testing.T) {
		fake := sdkDetailFake(t)
		root, tt := sdkActionsPage(t, fake)
		for n := 1; n <= 2; n++ {
			versionMenu(t, root, tt, "1.22.0")
			if err := tt.Click("Stop using"); err != nil {
				t.Fatalf("Click(Stop using): %v", err)
			}
			done(t, tt, fake, n, "go has no global version now")
		}
		check(t, tt)
	})

	t.Run("an alias", func(t *testing.T) {
		fake := sdkDetailFake(t)
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "Options")
		if err := tt.Click("Options"); err != nil {
			t.Fatalf("Click(Options): %v", err)
		}
		sdkSettle(tt)
		sdkWaitText(t, tt, "Remove")
		for n := 1; n <= 2; n++ {
			if err := tt.Click("Remove"); err != nil {
				t.Fatalf("Click(Remove): %v", err)
			}
			done(t, tt, fake, n, "Removed alias latest")
		}
		check(t, tt)
	})

	t.Run("a tool of a project", func(t *testing.T) {
		fake := projectFake(t)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		for n := 1; n <= 2; n++ {
			sdkWait(t, tt, "the tool has no menu", func() bool { return tt.Click("Actions: nodejs") == nil })
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			if err := tt.Click("Remove from project"); err != nil {
				t.Fatalf("Click(Remove from project): %v", err)
			}
			done(t, tt, fake, n, "Removed nodejs from app")
		}
		check(t, tt)
	})

	t.Run("a project of the list", func(t *testing.T) {
		fake := projectFake(t)
		app := fake.Projects.Projects[0]
		root, tt := projectWindow(t, fake)
		for n := 1; n <= 2; n++ {
			projectOpen(t, root, tt, app.Path)
			if err := tt.Click("Actions"); err != nil {
				t.Fatalf("Click(Actions): %v; the frame shows %q", err, tt.Texts())
			}
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			if err := tt.Click("Remove from list"); err != nil {
				t.Fatalf("Click(Remove from list): %v", err)
			}
			sdkWait(t, tt, "the project is not removed", func() bool {
				return len(fake.Requests(http.MethodDelete, "/api/projects")) == n
			})
			sdkWaitText(t, tt, "Removed app")
			// It is added again on the computer.
			change(fake, func() { fake.Projects.Projects = append([]remote.Project{app}, fake.Projects.Projects...) })
			fake.events <- [2]string{remote.EventProjects, "{}"}
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
		}
		check(t, tt)
	})
}

// A task that was started after the action, and that writes the same thing, has written nothing that could be read while it
// waits or runs, and an Undo queued after it would write over what the person chose with it: nothing is written back, as
// where it has ended and put back what the action wrote. A task that failed or was stopped, or that writes something else,
// does not keep the Undo from writing.
func TestAnUndoKeepsWhatATaskStartedSinceWrites(t *testing.T) {
	use := func(status, sdk, path string) remote.Task {
		return remote.Task{Operation: remote.OperationUse, Sdk: sdk, Version: "1.21.0", Path: path, Status: status, Log: []string{}}
	}
	// undone presses Undo, once the task of the action stands at own and the tasks of since were started after it, and
	// reports whether the Undo wrote: wrote makes what the task of the action wrote what the computer has.
	undone := func(t *testing.T, tt *ui.Tester, fake *sdkFake, own string, wrote func(), since []remote.Task) bool {
		t.Helper()
		sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
		change(fake, func() {
			fake.Tasks[0].Status = own
			if own == remote.TaskSucceeded {
				wrote()
			}
			for _, task := range since {
				task.ID = fake.Tasks[len(fake.Tasks)-1].ID + 1
				fake.Tasks = append(fake.Tasks, task)
			}
		})
		// The phone is not told of tasks that have ended, whose snack bars would take the place of the Undo: it reads them as
		// the Undo is pressed.
		if !slices.ContainsFunc(since, func(task remote.Task) bool { return task.Status == remote.TaskSucceeded }) {
			fake.events <- [2]string{remote.EventTask, "{}"}
		}
		tt.Advance(time.Second)
		tt.Frame()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWait(t, tt, "the Undo neither writes nor says that it does not", func() bool {
			return len(sdkTaskRequests(t, fake)) > 1 || sdkHasText(tt, undoKept)
		})
		sdkSettle(tt)
		return len(sdkTaskRequests(t, fake)) > 1
	}
	global := func(t *testing.T, own string, since ...remote.Task) bool {
		t.Helper()
		fake := sdkDetailFake(t)
		root, tt := sdkActionsPage(t, fake)
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		return undone(t, tt, fake, own, func() {
			fake.Inventory.Installed.Value[0].Current, fake.Inventory.Installed.Value[0].HasCurrent = "", false
		}, since)
	}
	alias := func(t *testing.T, own string, since ...remote.Task) bool {
		t.Helper()
		fake := sdkDetailFake(t)
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "Options")
		if err := tt.Click("Options"); err != nil {
			t.Fatalf("Click(Options): %v", err)
		}
		sdkSettle(tt)
		sdkWaitText(t, tt, "Remove")
		if err := tt.Click("Remove"); err != nil {
			t.Fatalf("Click(Remove): %v", err)
		}
		return undone(t, tt, fake, own, func() { fake.Aliases["go"] = nil }, since)
	}
	tool := func(t *testing.T, own string, since ...remote.Task) bool {
		t.Helper()
		fake := projectFake(t)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		if err := tt.Click("Actions: nodejs"); err != nil {
			t.Fatalf("Click(Actions: nodejs): %v", err)
		}
		sdkSettle(tt)
		if err := tt.Click("Remove from project"); err != nil {
			t.Fatalf("Click(Remove from project): %v", err)
		}
		return undone(t, tt, fake, own, func() {
			fake.Projects.Projects[0].Tools = slices.DeleteFunc(fake.Projects.Projects[0].Tools,
				func(t remote.ProjectTool) bool { return t.Sdk == "nodejs" })
		}, since)
	}
	named := func(operation, status string) remote.Task {
		return remote.Task{Operation: operation, Sdk: "go", Alias: "latest", Status: status, Log: []string{}}
	}

	for _, tc := range []struct {
		name  string
		of    func(t *testing.T, own string, since ...remote.Task) bool
		own   string
		since []remote.Task
		write bool
	}{
		{name: "another version is to be used", of: global, own: remote.TaskSucceeded,
			since: []remote.Task{use(remote.TaskQueued, "go", "")}},
		{name: "another version is being installed and used", of: global, own: remote.TaskSucceeded,
			since: []remote.Task{{Operation: remote.OperationInstallUse, Sdk: "go", Version: "1.23.0", Status: remote.TaskRunning, Log: []string{}}}},
		{name: "another version is to be used, before the action has run", of: global, own: remote.TaskQueued,
			since: []remote.Task{use(remote.TaskQueued, "go", "")}},
		// As where it was given up again, by a task that is cleared since: the computer has what the action wrote.
		{name: "a version was used since", of: global, own: remote.TaskSucceeded,
			since: []remote.Task{use(remote.TaskSucceeded, "go", "")}},
		{name: "the alias is to be named again", of: alias, own: remote.TaskSucceeded,
			since: []remote.Task{named(remote.OperationAliasSet, remote.TaskQueued)}},
		{name: "the project is to use another version", of: tool, own: remote.TaskSucceeded,
			since: []remote.Task{use(remote.TaskRunning, "nodejs", "/home/me/app")}},

		{name: "the use failed", of: global, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{use(remote.TaskFailed, "go", ""), use(remote.TaskCancelled, "go", "")}},
		{name: "what waits is of others", of: global, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{use(remote.TaskQueued, "java", ""), use(remote.TaskQueued, "go", "/home/me/app"),
				{Operation: remote.OperationInstall, Sdk: "go", Version: "1.23.0", Status: remote.TaskQueued, Log: []string{}},
				{Operation: remote.OperationUse, Sdk: "go", Version: "1.21.0", Environment: "wsl:Ubuntu", Status: remote.TaskQueued, Log: []string{}}}},
		{name: "another alias is to be named", of: alias, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{{Operation: remote.OperationAliasSet, Sdk: "go", Alias: "work", Status: remote.TaskQueued, Log: []string{}}}},
		{name: "another project, and the global version", of: tool, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{use(remote.TaskQueued, "nodejs", "/home/me/other"), use(remote.TaskQueued, "nodejs", "")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.of(t, tc.own, tc.since...); got != tc.write {
				t.Errorf("the Undo wrote: %v, want %v", got, tc.write)
			}
		})
	}
}
