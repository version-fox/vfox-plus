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
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// storageApp is the application against a vfox whose versions are in the folder from, shown on its settings.
func storageApp(t *testing.T, from string) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner().
		On("config storage.sdkPath", core.ProcessOutput{Stdout: from + "\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openSettings()
	ta.until("the folder", func() bool { return ta.text(from) })
	return ta
}

// The folder that vfox installs into is shown, and moving it asks for the new one, which says what the move does, refuses
// the folder that the versions are in, and warns of one that is not empty.
func TestTheInstalledVersionsAreMovedToAnotherFolder(t *testing.T) {
	from, full := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "something"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "sdks")
	ta := storageApp(t, from)
	ta.app.model().Projects.Keep(projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n"))
	ta.settle()
	ta.button("Move…")
	ta.mustText("Projects keep their links to the old folder: use their versions again there.\nmy-app")
	for _, text := range []string{
		"Move the installed versions", "vfox moves every installed version to the new folder and sets storage.sdkPath to it.",
		"vfox refuses while the old folder holds other files or an installation runs.",
	} {
		ta.mustText(text)
	}
	if button, ok := ta.find(kit.RoleButton, "Move"); !ok || button.Enabled {
		t.Error("nothing is moved before a folder is named")
	}
	field := ta.dialogField("New folder")
	ta.fill(field, from, false)
	ta.mustText("The versions are in this folder already.")
	if button, _ := ta.find(kit.RoleButton, "Move"); button.Enabled {
		t.Error("the versions are moved to where they are")
	}
	ta.fill(ta.dialogField("New folder"), full, false)
	ta.until("the warning", func() bool { return ta.text("This folder is not empty: the versions join what it holds.") })
	ta.fill(ta.dialogField("New folder"), to, false)
	ta.button("Move")
	ta.until("the move", func() bool { return len(ta.runner.Calls("migrate "+to)) == 1 })
	ta.mustText("Move installed versions to " + to)
	if got := ta.app.shell.destination.Peek(); got != destTasks {
		t.Errorf("the tasks show the move, not %v", got)
	}
}

// A move that was interrupted says so on the settings, and is finished from there.
func TestAnInterruptedMoveIsFinishedFromTheSettings(t *testing.T) {
	from := t.TempDir()
	pending := filepath.Join(t.TempDir(), "moved")
	if err := os.WriteFile(filepath.Join(from, ".vfox-migrating-to"), []byte(`{"dest":"`+filepath.ToSlash(pending)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ta := storageApp(t, from)
	ta.mustText("A move to " + filepath.ToSlash(pending) + " was interrupted: finish it before you install.")
	ta.button("Finish the move")
	ta.until("the move", func() bool { return len(ta.runner.Calls("migrate "+filepath.ToSlash(pending))) == 1 })
}

// A vfox that is read only shows the folder, and moves nothing.
func TestAReadOnlyVfoxMovesNothing(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("--version", core.ProcessOutput{Stdout: "vfox version 1.0.13\n"}).
		On("config storage.sdkPath", core.ProcessOutput{Stdout: "/srv/sdks\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openSettings()
	ta.until("the folder", func() bool { return ta.text("/srv/sdks") })
	if _, ok := ta.find(kit.RoleButton, "Move…"); ok {
		t.Errorf("a read-only vfox offers to move: %q", ta.texts())
	}
}

// lingering runs the commands as its FakeProcessRunner does, but for the move of the installed versions, whose process goes
// on after it is told to end, until the test ends it, as vfox does while it undoes what it moved.
type lingering struct{ *testsupport.FakeProcessRunner }

func (r lingering) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	process, err := r.FakeProcessRunner.Start(executable, args, options, listener)
	if fake, ok := process.(*testsupport.FakeRunningProcess); ok && err == nil && len(args) > 0 && args[0] == "migrate" {
		return deaf{fake}, nil
	}
	return process, err
}

// deaf is a process that does not end as it is told to.
type deaf struct {
	*testsupport.FakeRunningProcess
}

func (deaf) Kill() {}

// A move that is cancelled says that it was interrupted only where it was: not while vfox still ends it, and, once it has,
// only where vfox could not undo it.
func TestACancelledMoveIsSaidToBeInterruptedOnlyWhereVfoxLeftItSo(t *testing.T) {
	for _, run := range []struct {
		name string
		left bool
	}{{"undone", false}, {"left", true}} {
		t.Run(run.name, func(t *testing.T) {
			from, to := t.TempDir(), filepath.Join(t.TempDir(), "sdks")
			marker := filepath.Join(from, ".vfox-migrating-to")
			var started atomic.Pointer[testsupport.FakeRunningProcess]
			runner := testsupport.FixtureRunner().
				On("config storage.sdkPath", core.ProcessOutput{Stdout: from + "\n"}).
				OnStart("migrate "+to, func() *testsupport.FakeRunningProcess {
					if err := os.WriteFile(marker, []byte(`{"dest":"`+filepath.ToSlash(to)+`"}`), 0o600); err != nil {
						t.Error(err)
					}
					process := testsupport.NewFakeRunningProcess()
					started.Store(process)
					return process
				})
			ta := newTestAppRunning(t, t.TempDir(), "linux", "en_US.UTF-8", runner, lingering{runner}, windowWidth, windowHeight,
				settings.NewMemorySettingsStore(settings.DefaultSettings()))
			t.Cleanup(func() {
				if process := started.Load(); process != nil {
					process.Exit(-15)
				}
			})
			ta.start()
			ta.openSettings()
			ta.until("the folder", func() bool { return ta.text(from) })
			ta.button("Move…")
			ta.fill(ta.dialogField("New folder"), to, false)
			ta.button("Move")
			ta.until("the move to start", func() bool { return started.Load() != nil })
			task := ta.app.workspace.Tasks.Tasks()[0]
			ta.app.workspace.Tasks.Cancel(task)
			ta.settle()
			ta.openSettings()
			read := func() bool { return !ta.app.pages.storage.Peek().loading && ta.app.pages.storage.Peek().path != "" }
			ta.until("the folder to be read", read)
			ta.settle()
			if ta.shows("was interrupted") {
				t.Errorf("a move that vfox still ends is said to be interrupted: %q", ta.texts())
			}
			if !run.left {
				if err := os.Remove(marker); err != nil {
					t.Fatal(err)
				}
			}
			started.Load().Exit(-15)
			ta.until("vfox to end", func() bool { _, ended := task.FinishedAt(); return ended })
			if run.left {
				ta.until("what was left", func() bool { return ta.shows("was interrupted") })
				return
			}
			for range 20 {
				time.Sleep(5 * time.Millisecond)
				ta.settle()
			}
			ta.until("the folder to be read", read)
			if ta.shows("was interrupted") {
				t.Errorf("a move that vfox undid is said to be interrupted: %q", ta.texts())
			}
		})
	}
}

// The dialog that moves the versions comes once vfox has said where they are, and not once the person has left the page or
// the environment that it was asked from.
func TestTheDialogOfAMoveComesOnlyWhereItWasAskedFor(t *testing.T) {
	for _, run := range []struct {
		name  string
		leave func(ta *testApp)
		comes bool
	}{
		{"where it was asked", func(*testApp) {}, true},
		{"on another page", func(ta *testApp) { ta.key(mui.Cmd, mui.Key2) }, false},
		{"in another environment", func(ta *testApp) {
			ta.app.selectEnvironment(boxID)
			ta.settle()
		}, false},
	} {
		t.Run(run.name, func(t *testing.T) {
			ta, e := environmentsApp(t, windowWidth, windowHeight)
			e.box.Change(func(info *env.Info) { info.Running = true })
			<-ta.app.workspace.Discover()
			ta.settle()
			respond, release := held(t, nil)
			ta.runner.OnDynamic("config storage.sdkPath", respond)
			ta.app.moveVersions(ta.app.model())
			ta.until("vfox to be asked", func() bool { return len(ta.runner.Calls("config storage.sdkPath")) > 0 })
			run.leave(ta)
			release()
			came := func() bool {
				_, ok := ta.find(kit.RoleDialog, "Move the installed versions")
				return ok
			}
			if run.comes {
				ta.until("the dialog", came)
				return
			}
			for range 50 {
				time.Sleep(5 * time.Millisecond)
				ta.settle()
			}
			if came() {
				t.Errorf("the dialog comes over what the person went to: %q", ta.texts())
			}
		})
	}
}
