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
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// A person presses Undo and leaves the app at once: what the Undo reads and writes goes on while the app is in the background,
// where every other call of the service is cancelled. Each of these presses Undo with the app gone there, as where it goes before
// the call is sent; those that read before they write, or whose answer says what was not undone, also with the call under way.
func TestAnUndoGoesOnAsTheAppGoesToTheBackground(t *testing.T) {
	// undoAway presses the Undo that is offered, once the app is in the background.
	undoAway := func(t *testing.T, root *Root, tt *ui.Tester) {
		t.Helper()
		root.Service().Suspend()
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
	}
	// stopped stops using go, and waits for the computer to have done it.
	stopped := func(t *testing.T) (*sdkFake, *Root, *ui.Tester) {
		t.Helper()
		fake := sdkDetailFake(t)
		root, tt := sdkActionsPage(t, fake)
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		acted(t, tt, fake, func() {
			finished(fake)
			goGone(fake)
		})
		return fake, root, tt
	}
	usedAgain := func(t *testing.T, tt *ui.Tester, fake *sdkFake) {
		t.Helper()
		sdkWait(t, tt, "the version is not set again", func() bool { return len(sdkTaskRequests(t, fake)) > 1 })
		want := remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.22.0", Scope: remote.ScopeGlobal}
		if got := sdkTaskRequests(t, fake)[1:]; !slices.Equal(got, []remote.TaskRequest{want}) {
			t.Errorf("the Undo queued %+v, want %+v", got, want)
		}
	}

	t.Run("the global version", func(t *testing.T) {
		fake, root, tt := stopped(t)
		undoAway(t, root, tt)
		usedAgain(t, tt, fake)
	})

	t.Run("the global version, with the read under way", func(t *testing.T) {
		fake, root, tt := stopped(t)
		var id int
		change(fake, func() { id = fake.Tasks[0].ID })
		read := "/api/tasks/" + strconv.Itoa(id)
		release := fake.HoldPath(read)
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v", err)
		}
		sdkWait(t, tt, "the Undo does not read the task", func() bool { return len(fake.Requests("GET", read)) > 0 })
		root.Service().Suspend()
		release()
		usedAgain(t, tt, fake)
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
		acted(t, tt, fake, func() {
			finished(fake)
			nodejsGone(fake)
		})
		undoAway(t, root, tt)
		sdkWait(t, tt, "the tool is not put back", func() bool { return len(sdkTaskRequests(t, fake)) > 1 })
	})

	t.Run("a reset of the configuration", func(t *testing.T) {
		f := settingsServer(t)
		root, tt := configWindow(t, f, remote.ConfigEntry{Key: "proxy.url", Value: "http://proxy:3128"})
		press(t, root, tt, "Proxy URL", "Actions: Proxy URL")
		tsSettle(tt)
		if err := tt.Click("Reset"); err != nil {
			t.Fatalf("Click(Reset): %v", err)
		}
		tsWaitText(t, tt, "proxy.url is back to its default")
		undoAway(t, root, tt)
		tsWaitCall(t, tt, f, `PUT /api/config {"key":"proxy.url","value":"http://proxy:3128"}`)
	})

	t.Run("an ignored finding", func(t *testing.T) {
		fd := newPairDesktop(t)
		fd.doctor = reportOf(t, drifted("zig", "error"))
		root, tt := noticesPaired(t, fd)
		pairWaitFor(t, tt, "zig@1.0.0 changed")
		envClick(t, tt, "Ignore: zig@1.0.0 changed")
		pairWaitFor(t, tt, "Ignored: zig@1.0.0 changed")
		root.Service().Suspend()
		envClick(t, tt, "Undo")
		pairWaitUntil(t, tt, "the finding to be shown again", func() bool {
			return slices.Contains(fd.ignored(), "DELETE sdk.drift:zig@1.0.0")
		})
	})

	t.Run("a mark of a notice", func(t *testing.T) {
		fd := newPairDesktop(t)
		fd.doctor = reportOf(t, drifted("zig", "error"))
		root, tt := noticesPaired(t, fd)
		pairWaitFor(t, tt, "zig@1.0.0 changed")
		envClick(t, tt, "Mark zig@1.0.0 changed as read")
		pairWaitFor(t, tt, "Marked as read")
		root.Service().Suspend()
		envClick(t, tt, "Undo")
		pairWaitUntil(t, tt, "the notice to be new again", func() bool { return len(fd.desk.marked()) > 1 })
	})

	t.Run("a removed project", func(t *testing.T) {
		fake := projectFake(t)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		root.removeProject("/home/me/app")
		sdkWaitText(t, tt, "Undo")
		undoAway(t, root, tt)
		sdkWait(t, tt, "the project is not put back", func() bool { return len(fake.Requests("POST", "/api/projects")) == 1 })
	})

	t.Run("cleared tasks", func(t *testing.T) {
		f := tsNewFake(t)
		f.tsSetTasks(tsTask(2, "addPlugin", "nodejs", "", remote.TaskSucceeded))
		root, tt := tasksWindow(t, f)
		tsWaitInventory(t, root, tt)
		if err := tt.Click("Clear finished"); err != nil {
			t.Fatalf("Click(Clear finished): %v", err)
		}
		tsWaitText(t, tt, "1 task cleared")
		undoAway(t, root, tt)
		tsWaitCall(t, tt, f, "POST /api/tasks/finished/restore")
	})

	// The undo of a plan answers what it did not take back, which the phone says once it is in front of the person again.
	left := remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{3}, Skipped: []remote.PlanSkipped{
		{Task: 3, Line: "vfox use --global nodejs@22", Reason: remote.PlanSkipChanged},
	}}
	const said = "Not undone: vfox use --global nodejs@22: it was changed since"
	for name, underWay := range map[string]bool{"a plan": false, "a plan, with the call under way": true} {
		t.Run(name, func(t *testing.T) {
			f := availNewComputer(t)
			f.undoes(left)
			root := availRoot(t, f)
			i18n.SetLanguage(i18n.English)
			tt := newTester(t, root, 480, 900)
			release := func() {}
			if underWay {
				release = f.holdUndo(t)
			} else {
				root.Service().Suspend()
			}
			root.undoPlan(root.Service().Place(), "run-1")
			if got := availWaitCalls(t, tt, f); got[0].Path != "/api/plan/undo" {
				t.Fatalf("the computer was asked %+v, want the undo of the run", got)
			}
			if underWay {
				root.Service().Suspend()
				release()
			}
			root.Service().Resume()
			availWaitText(t, tt, said)
		})
	}
}
