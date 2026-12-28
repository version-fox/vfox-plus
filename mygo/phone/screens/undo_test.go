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

// undoKept is why the phone says that it undoes nothing where what was done was changed since, and undoUnread where it cannot read
// what it checks.
const (
	undoKept   = "Not undone: it was changed since"
	undoUnread = "Could not check it, so it was not undone."
)

// The things that the actions of these tests take away, as the phone names them where an Undo leaves them.
const (
	globalGo  = "Global version of go"
	aliasGo   = "Alias latest of go"
	nodejsApp = "nodejs in app"
	proxyURL  = "proxy.url"
)

// leftAs is what the phone says where an Undo leaves item, for reason.
func leftAs(item, reason string) string { return item + " · " + reason }

// saysLeft reports whether the frame says that an Undo leaves something for reason.
func saysLeft(tt *ui.Tester, reason string) bool {
	return slices.ContainsFunc(tt.Texts(), func(text string) bool { return strings.HasSuffix(text, leftAs("", reason)) })
}

// finishTasks ends every task of the computer, which succeeded, as the computer does with what it ran.
func finishTasks(fake *sdkFake) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	for i := range fake.Tasks {
		fake.Tasks[i].Status = remote.TaskSucceeded
	}
}

// offered waits for the offer to undo an action, which comes once the computer has answered: it records a request before it
// lists the task of it.
func offered(t *testing.T, tt *ui.Tester) {
	t.Helper()
	sdkWaitText(t, tt, "Undo")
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
	undoes := func(t *testing.T, tt *ui.Tester, fake *sdkFake, item string) {
		t.Helper()
		// The snack bar of the end of the task comes in above the Undo, which has it move: let it get there.
		tt.Advance(time.Second)
		tt.Frame()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWaitText(t, tt, leftAs(item, undoKept))
		sdkSettle(tt)
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the undo wrote over what was changed since: %+v", got)
		}
	}
	// acted waits for the task of the action, which then ends, and for the phone to say that it did, as it does before a
	// person gets to the Undo: what the phone says last would take the place of what the Undo says.
	acted := func(t *testing.T, tt *ui.Tester, fake *sdkFake) {
		t.Helper()
		offered(t, tt)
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
		undoes(t, tt, fake, globalGo)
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
		undoes(t, tt, fake, aliasGo)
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
		undoes(t, tt, fake, nodejsApp)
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
		tsWaitText(t, tt, leftAs(proxyURL, undoKept))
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
	offered(t, tt)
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
			// A snack bar that is leaving may be over the button.
			sdkWait(t, tt, "the alias cannot be removed", func() bool { return tt.Click("Remove") == nil })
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
			// The phone may not have read yet that the project is back.
			sdkWait(t, tt, "the project has no menu", func() bool { return tt.Click("Actions") == nil })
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
		offered(t, tt)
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
			return len(sdkTaskRequests(t, fake)) > 1 || saysLeft(tt, undoKept)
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
	taken := func(operation, sdk, version string) remote.Task {
		return remote.Task{Operation: operation, Sdk: sdk, Version: version, Status: remote.TaskQueued, Log: []string{}}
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
		{name: "the version is to be uninstalled", of: global, own: remote.TaskSucceeded,
			since: []remote.Task{taken(remote.OperationUninstall, "go", "1.22.0")}},
		{name: "the plugin is to be removed", of: global, own: remote.TaskSucceeded,
			since: []remote.Task{taken(remote.OperationRemovePlugin, "go", "")}},
		{name: "the version of the alias is to be uninstalled", of: alias, own: remote.TaskSucceeded,
			since: []remote.Task{taken(remote.OperationUninstall, "go", "1.22.0")}},
		{name: "the plugin of the alias is to be removed", of: alias, own: remote.TaskSucceeded,
			since: []remote.Task{taken(remote.OperationRemovePlugin, "go", "")}},
		{name: "the version of the tool is to be uninstalled", of: tool, own: remote.TaskSucceeded,
			since: []remote.Task{taken(remote.OperationUninstall, "nodejs", "22")}},
		{name: "the plugin of the tool is to be removed", of: tool, own: remote.TaskSucceeded,
			since: []remote.Task{taken(remote.OperationRemovePlugin, "nodejs", "")}},

		{name: "the use failed", of: global, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{use(remote.TaskFailed, "go", ""), use(remote.TaskCancelled, "go", "")}},
		{name: "what waits is of others", of: global, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{use(remote.TaskQueued, "java", ""), use(remote.TaskQueued, "go", "/home/me/app"),
				{Operation: remote.OperationInstall, Sdk: "go", Version: "1.23.0", Status: remote.TaskQueued, Log: []string{}},
				{Operation: remote.OperationUse, Sdk: "go", Version: "1.21.0", Environment: "wsl:Ubuntu", Status: remote.TaskQueued, Log: []string{}}}},
		{name: "another version is to be uninstalled", of: global, own: remote.TaskSucceeded, write: true,
			since: []remote.Task{taken(remote.OperationUninstall, "go", "1.21.0"), taken(remote.OperationRemovePlugin, "java", "")}},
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

// removeNodejs opens the project of the computer and takes nodejs out of it, which an Undo is then offered for.
func removeNodejs(t *testing.T, fake *sdkFake) *ui.Tester {
	t.Helper()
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
	return tt
}

// stopUsingGo opens the page of go on the computer and stops using 1.22.0, which an Undo is then offered for.
func stopUsingGo(t *testing.T, fake *sdkFake) *ui.Tester {
	t.Helper()
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.22.0")
	if err := tt.Click("Stop using"); err != nil {
		t.Fatalf("Click(Stop using): %v", err)
	}
	return tt
}

// acted waits for the offer to undo the action, and then has the computer do what did says, such as what the task of the
// action wrote. The phone is not told of anything, as what it shows would take the place of the offer.
func acted(t *testing.T, tt *ui.Tester, fake *sdkFake, did func()) {
	t.Helper()
	offered(t, tt)
	change(fake, did)
	tt.Advance(time.Second)
	tt.Frame()
}

// finished marks every task of the computer as done.
func finished(fake *sdkFake) {
	for i := range fake.Tasks {
		fake.Tasks[i].Status, fake.Tasks[i].FinishedAt = remote.TaskSucceeded, "2026-11-29T10:00:05Z"
	}
}

// gone are what the task of Stop using and that of Remove from project wrote.
func goGone(fake *sdkFake) {
	fake.Inventory.Installed.Value[0].Current, fake.Inventory.Installed.Value[0].HasCurrent = "", false
}

func nodejsGone(fake *sdkFake) {
	fake.Projects.Projects[0].Tools = slices.DeleteFunc(fake.Projects.Projects[0].Tools,
		func(t remote.ProjectTool) bool { return t.Sdk == "nodejs" })
}

// What the computer answers without being asked to read anew may be older than what was done on it outside of vfox+, as in
// a terminal: an Undo has it read anew before it checks. A version of a plugin that is given up on the phone, and set to
// another in a terminal afterwards, which the page of the phone does not show, is not set to the one that was given up by the
// Undo, and nor are the version of a project and a value of the configuration.
func TestAnUndoReadsAnewWhatItChecks(t *testing.T) {
	// kept presses Undo, and expects that nothing is written, and that the computer was asked to read anew what the Undo
	// checks, by the request that the computer answers with what was done outside.
	kept := func(t *testing.T, tt *ui.Tester, fake *sdkFake, anew string) {
		t.Helper()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWait(t, tt, "the Undo neither writes nor says that it does not", func() bool {
			return len(sdkTaskRequests(t, fake)) > 1 || saysLeft(tt, undoKept)
		})
		sdkSettle(tt)
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the Undo wrote over what was done in a terminal: %+v", got[1:])
		}
		if len(fake.Requests("GET", anew)) == 0 {
			t.Errorf("the Undo did not ask the computer to read anew: no %s", anew)
		}
	}

	t.Run("the global version", func(t *testing.T) {
		fake := sdkDetailFake(t)
		tt := stopUsingGo(t, fake)
		acted(t, tt, fake, func() {
			finished(fake)
			goGone(fake)
			// Then `vfox use --global go@1.21.0`.
			fake.outside = map[string]func(){"installed": func() {
				fake.Inventory.Installed.Value[0].Current, fake.Inventory.Installed.Value[0].HasCurrent = "1.21.0", true
			}}
		})
		// The page still says that 1.22.0 is in use, as the phone has not heard of either.
		if !sdkHasText(tt, "In use") {
			t.Fatalf("the page does not show the version that was in use; the frame shows %q", tt.Texts())
		}
		kept(t, tt, fake, "/api/inventory?refresh=installed")
	})

	t.Run("a tool of a project", func(t *testing.T) {
		fake := projectFake(t)
		tt := removeNodejs(t, fake)
		acted(t, tt, fake, func() {
			finished(fake)
			nodejsGone(fake)
			// Then `vfox use --project nodejs@20.19.5`.
			fake.outside = map[string]func(){"projects": func() {
				fake.Projects.Projects[0].Tools = append(fake.Projects.Projects[0].Tools,
					remote.ProjectTool{Sdk: "nodejs", Required: "20.19.5", Current: "20.19.5", Plugin: true})
			}}
		})
		kept(t, tt, fake, "/api/projects?refresh=true")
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
		// Then `vfox config proxy.url`.
		f.mu.Lock()
		f.outside = map[string]func(){"config": func() {
			f.config = []remote.ConfigEntry{{Key: "proxy.url", Value: "http://other:8080"}}
		}}
		f.mu.Unlock()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v", err)
		}
		tsWaitUntil(t, tt, "the Undo neither writes nor says that it does not", func() bool {
			return len(configCalls(f)) > 1 || saysLeft(tt, undoKept)
		})
		tsSettle(tt)
		if want := []string{"DELETE /api/config proxy.url"}; !slices.Equal(configCalls(f), want) {
			t.Errorf("the computer was asked %q, want %q", configCalls(f), want)
		}
	})
}

// Where what an Undo checks cannot be read, as the computer says of it, it writes nothing and says that it did not.
func TestAnUndoWritesNothingWhereWhatItChecksCannotBeRead(t *testing.T) {
	nothing := func(t *testing.T, tt *ui.Tester, fake *sdkFake) {
		t.Helper()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWait(t, tt, "the Undo neither writes nor says that it does not", func() bool {
			return len(sdkTaskRequests(t, fake)) > 1 || saysLeft(tt, undoUnread)
		})
		sdkSettle(tt)
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the Undo wrote although it could not check: %+v", got[1:])
		}
	}
	for name, unread := range map[string]func(*remote.Inventory){
		"the installed versions are being read": func(i *remote.Inventory) { i.Installed.Loading = true },
		"the installed versions cannot be read": func(i *remote.Inventory) { i.Installed.Error = "vfox did not answer" },
		"vfox does not run": func(i *remote.Inventory) {
			i.Vfox.Availability, i.Installed.Value = remote.AvailabilityBroken, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			tt := stopUsingGo(t, fake)
			acted(t, tt, fake, func() {
				finished(fake)
				goGone(fake)
				unread(&fake.Inventory)
			})
			nothing(t, tt, fake)
		})
	}
	for name, unread := range map[string]func(*remote.Projects){
		"the project is being read": func(p *remote.Projects) { p.Projects[0].Loading, p.Projects[0].Tools = true, nil },
		"the project cannot be read": func(p *remote.Projects) {
			p.Projects[0].Error, p.Projects[0].Tools = ".vfox.toml: toml: line 2", nil
		},
		"the project is not listed": func(p *remote.Projects) { p.Projects = p.Projects[1:] },
	} {
		t.Run(name, func(t *testing.T) {
			fake := projectFake(t)
			tt := removeNodejs(t, fake)
			acted(t, tt, fake, func() {
				finished(fake)
				nodejsGone(fake)
				unread(fake.Projects)
			})
			nothing(t, tt, fake)
		})
	}
	t.Run("the aliases cannot be read", func(t *testing.T) {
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
		acted(t, tt, fake, func() {
			finished(fake)
			fake.Fail["GET /api/sdks/go/aliases"] = sdkFailure{Status: http.StatusBadGateway, Message: "vfox did not answer"}
		})
		nothing(t, tt, fake)
	})
}

// A terminal changed the global version before the action, while the phone still showed the old one. The computer read what
// the task actually took, and Undo writes that back and not the version that the page showed.
func TestAnUndoWritesBackWhatTheComputerTook(t *testing.T) {
	fake := sdkDetailFake(t)
	tt := stopUsingGo(t, fake)
	acted(t, tt, fake, func() {
		finished(fake)
		// What the computer read under its locks, as the command ran: not what the page showed.
		fake.Tasks[len(fake.Tasks)-1].Taken = "1.21.0"
		ready, known := true, true
		fake.Tasks[len(fake.Tasks)-1].TakenReady = &ready
		fake.Tasks[len(fake.Tasks)-1].TakenKnown = &known
		goGone(fake)
	})
	sdkWaitText(t, tt, "go has no global version now")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the undo", func() bool { return len(sdkTaskRequests(t, fake)) > 1 })
	sdkSettle(tt)
	got := sdkTaskRequests(t, fake)
	want := remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.21.0", Scope: remote.ScopeGlobal}
	if len(got) != 2 || got[1] != want {
		t.Errorf("the Undo queued %+v, want the version that the computer took: %+v", got, want)
	}
	calls := fake.Requests(http.MethodGet, "/api/tasks/")
	if !slices.ContainsFunc(calls, func(call sdkCall) bool { return strings.HasSuffix(call.Path, "?wait=taken") }) {
		t.Errorf("the Undo did not wait for the computer's read: %+v", calls)
	}
}

func TestAnUndoDoesNotRestoreWhenTheComputerReadNoValue(t *testing.T) {
	fake := sdkDetailFake(t)
	tt := stopUsingGo(t, fake)
	acted(t, tt, fake, func() {
		finished(fake)
		ready, known := true, true
		last := &fake.Tasks[len(fake.Tasks)-1]
		last.TakenReady, last.TakenKnown = &ready, &known
		goGone(fake)
	})
	sdkWaitText(t, tt, "go has no global version now")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWaitText(t, tt, leftAs(globalGo, "There was no value to restore."))
	sdkSettle(tt)
	if got := sdkTaskRequests(t, fake); len(got) != 1 {
		t.Errorf("the Undo restored a value that the computer said was not set: %+v", got[1:])
	}
}

func TestAnUndoDoesNotUseTheShownValueWhenTheComputerCouldNotReadIt(t *testing.T) {
	fake := sdkDetailFake(t)
	tt := stopUsingGo(t, fake)
	acted(t, tt, fake, func() {
		finished(fake)
		ready, known := true, false
		last := &fake.Tasks[len(fake.Tasks)-1]
		last.TakenReady, last.TakenKnown = &ready, &known
		goGone(fake)
	})
	sdkWaitText(t, tt, "go has no global version now")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWaitText(t, tt, leftAs(globalGo, undoUnread))
	sdkSettle(tt)
	if got := sdkTaskRequests(t, fake); len(got) != 1 {
		t.Errorf("the Undo restored a possibly stale value: %+v", got[1:])
	}
}

func TestAnUndoDoesNotUseTheShownValueWhenANewerComputerHasForgottenTheTask(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Inventory.Features = []string{remote.FeatureTaskTaken}
	tt := stopUsingGo(t, fake)
	acted(t, tt, fake, func() {
		finished(fake)
		fake.Tasks = nil
		goGone(fake)
	})
	sdkWaitText(t, tt, "go has no global version now")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWaitText(t, tt, leftAs(globalGo, undoUnread))
	sdkSettle(tt)
	if got := sdkTaskRequests(t, fake); len(got) != 1 {
		t.Errorf("the Undo restored a value from a task the computer had forgotten: %+v", got[1:])
	}
}

func TestAnUndoRestoresAProjectToolsUnlinkOption(t *testing.T) {
	fake := projectFake(t)
	tt := removeNodejs(t, fake)
	acted(t, tt, fake, func() {
		finished(fake)
		nodejsGone(fake)
		ready, known := true, true
		last := &fake.Tasks[len(fake.Tasks)-1]
		last.Taken, last.TakenReady, last.TakenKnown, last.TakenUnlink = "20.19.5", &ready, &known, true
	})
	sdkWaitText(t, tt, "Removed nodejs from app")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the Undo queues a project use", func() bool { return len(sdkTaskRequests(t, fake)) > 1 })
	sdkSettle(tt)
	got := sdkTaskRequests(t, fake)
	want := remote.TaskRequest{
		Operation: remote.RequestUse, Sdk: "nodejs", Version: "20.19.5", Scope: remote.ScopeProject,
		Path: "/home/me/app", Unlink: true,
	}
	if len(got) != 2 || got[1] != want {
		t.Errorf("the Undo queued %+v, want the taken value and its unlink option: %+v", got, want)
	}
}

// A version that was asked for before the action, by a task that had not ended as the action was made, is what the person
// chose last, though the page did not show it yet: the Undo writes it back, and not the one that the page showed.
func TestAnUndoWritesBackWhatWasChosenBeforeTheAction(t *testing.T) {
	// earlier is a task from before the action.
	earlier := func(operation, sdk, version, path, status, finishedAt string) remote.Task {
		return remote.Task{
			ID: 1, Operation: operation, Sdk: sdk, Version: version, Path: path, Status: status, FinishedAt: finishedAt,
			CreatedAt: "2026-11-29T08:00:00Z", Log: []string{},
		}
	}
	// wrote presses Undo and returns the task that it queued, nil where it queued none and the computer was asked of the
	// task of the action.
	wrote := func(t *testing.T, tt *ui.Tester, fake *sdkFake) *remote.TaskRequest {
		t.Helper()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWait(t, tt, "the Undo does not ask about the action", func() bool { return len(fake.Requests("GET", "/api/tasks/2")) > 0 })
		for range 3 {
			sdkSettle(tt)
			time.Sleep(20 * time.Millisecond)
		}
		if got := sdkTaskRequests(t, fake); len(got) > 1 {
			return &got[1]
		}
		return nil
	}
	global := func(version string) *remote.TaskRequest {
		return &remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: version, Scope: remote.ScopeGlobal}
	}
	equal := func(t *testing.T, got, want *remote.TaskRequest) {
		t.Helper()
		if (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("the Undo queued %+v, want %+v", got, want)
		}
	}
	// stopped stops using go 1.22.0 while task waits, which then ends as ended says, as does the action.
	stopped := func(t *testing.T, task remote.Task, ended func(fake *sdkFake)) (*ui.Tester, *sdkFake) {
		t.Helper()
		fake := sdkDetailFake(t)
		fake.Tasks = []remote.Task{task}
		tt := stopUsingGo(t, fake)
		acted(t, tt, fake, func() {
			ended(fake)
			goGone(fake)
		})
		return tt, fake
	}
	done := func(fake *sdkFake) { finished(fake) }

	t.Run("a version that was to be used", func(t *testing.T) {
		tt, fake := stopped(t, earlier(remote.OperationUse, "go", "1.21.0", "", remote.TaskQueued, ""), done)
		equal(t, wrote(t, tt, fake), global("1.21.0"))
	})
	t.Run("a copy that was being installed and used", func(t *testing.T) {
		tt, fake := stopped(t, earlier(remote.OperationInstallUse, "go", "1.22.0-copy", "", remote.TaskRunning, ""), done)
		equal(t, wrote(t, tt, fake), global("1.22.0-copy"))
	})
	t.Run("one that was stopped since", func(t *testing.T) {
		tt, fake := stopped(t, earlier(remote.OperationUse, "go", "1.21.0", "", remote.TaskQueued, ""), func(fake *sdkFake) {
			done(fake)
			fake.Tasks[0].Status = remote.TaskCancelled
		})
		equal(t, wrote(t, tt, fake), global("1.22.0"))
	})
	t.Run("one that had ended long before", func(t *testing.T) {
		tt, fake := stopped(t, earlier(remote.OperationUse, "go", "1.21.0", "", remote.TaskSucceeded, "2026-11-29T09:00:00Z"),
			func(fake *sdkFake) { fake.Tasks[1].Status = remote.TaskSucceeded })
		equal(t, wrote(t, tt, fake), global("1.22.0"))
	})
	t.Run("the version was to be given up already", func(t *testing.T) {
		tt, fake := stopped(t, earlier(remote.OperationUnuse, "go", "", "", remote.TaskQueued, ""), done)
		equal(t, wrote(t, tt, fake), nil)
		sdkWaitText(t, tt, leftAs(globalGo, undoKept))
	})

	t.Run("a version that an alias was to be given to", func(t *testing.T) {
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
		// The phone has not heard of the task yet.
		change(fake, func() {
			task := earlier(remote.OperationAliasSet, "go", "1.21.0", "", remote.TaskQueued, "")
			task.Alias = "latest"
			fake.Tasks = []remote.Task{task}
		})
		if err := tt.Click("Remove"); err != nil {
			t.Fatalf("Click(Remove): %v", err)
		}
		acted(t, tt, fake, func() {
			done(fake)
			fake.Aliases["go"] = nil
		})
		equal(t, wrote(t, tt, fake), &remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: "go", Alias: "latest", Version: "1.21.0"})
	})

	t.Run("a version that a project was to use", func(t *testing.T) {
		fake := projectFake(t)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		// The phone has not heard of the task yet.
		change(fake, func() {
			fake.Tasks = []remote.Task{earlier(remote.OperationUse, "nodejs", "20.19.5", "/home/me/app", remote.TaskQueued, "")}
		})
		if err := tt.Click("Actions: nodejs"); err != nil {
			t.Fatalf("Click(Actions: nodejs): %v", err)
		}
		sdkSettle(tt)
		if err := tt.Click("Remove from project"); err != nil {
			t.Fatalf("Click(Remove from project): %v", err)
		}
		acted(t, tt, fake, func() {
			done(fake)
			nodejsGone(fake)
		})
		equal(t, wrote(t, tt, fake), &remote.TaskRequest{
			Operation: remote.RequestUse, Sdk: "nodejs", Version: "20.19.5", Scope: remote.ScopeProject, Path: "/home/me/app",
		})
	})

	// A version that is being taken away from before the action cannot be written back either.
	t.Run("a version that was to be uninstalled", func(t *testing.T) {
		fake := sdkDetailFake(t)
		root, tt := sdkActionsPage(t, fake)
		// The phone has not heard of the task yet.
		change(fake, func() {
			fake.Tasks = []remote.Task{earlier(remote.OperationUninstall, "go", "1.22.0", "", remote.TaskQueued, "")}
		})
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		acted(t, tt, fake, func() { goGone(fake) })
		equal(t, wrote(t, tt, fake), nil)
		sdkWaitText(t, tt, leftAs(globalGo, undoKept))
	})
}
