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
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// The picture of the overview is that of the function whose task it shows (docs/en/dev/design-system.md#the-pictures-of-the-functions):
// each kind of task has a picture, and the stages are those of an installation only. What the picture says is the title of the task
// in the words of the list of the tasks, which the overview adds none to.
func TestTheOverviewPicturesTheTaskOfEachFunction(t *testing.T) {
	for _, run := range []struct {
		name, started string
		family        scene.Family
		command       func(ta *testApp) (vfox.VfoxCommand, error)
		title         string
	}{
		{"use", "use --global maven@3.8.9", scene.FamilyUse, func(ta *testApp) (vfox.VfoxCommand, error) {
			return ta.app.model().Cli.Use("maven", "3.8.9", core.UseScopeGlobal, "")
		}, "Use maven@3.8.9"},
		{"unuse", "unuse --global maven", scene.FamilyUse, func(ta *testApp) (vfox.VfoxCommand, error) {
			return ta.app.model().Cli.Unuse("maven", core.UseScopeGlobal, "")
		}, "Stop using maven"},
		{"add a plugin", "add golang", scene.FamilyPlugins, func(ta *testApp) (vfox.VfoxCommand, error) {
			return ta.app.model().Cli.AddPlugin("golang", "", "")
		}, "Add plugin golang"},
		{"update a plugin", "update golang", scene.FamilyPlugins, func(ta *testApp) (vfox.VfoxCommand, error) {
			return ta.app.model().Cli.UpdatePlugin("golang")
		}, "Update plugin golang"},
		{"migrate", "migrate /data/sdks", scene.FamilyMigrate, func(ta *testApp) (vfox.VfoxCommand, error) {
			return ta.app.model().Cli.Migrate("/data/sdks")
		}, "Move installed versions to /data/sdks"},
		{"uninstall", "uninstall maven@3.8.9", scene.FamilyUninstall, func(ta *testApp) (vfox.VfoxCommand, error) {
			return ta.app.model().Cli.Uninstall("maven", "3.8.9")
		}, "Uninstall maven@3.8.9"},
	} {
		t.Run(run.name, func(t *testing.T) {
			runner := testsupport.FixtureRunner()
			process := testsupport.NewFakeRunningProcess()
			runner.OnStart(run.started, func() *testsupport.FakeRunningProcess { return process })
			ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			t.Cleanup(func() { process.Exit(0) })
			ta.mustText("In use")
			if _, ok := ta.picture(run.title); ok {
				t.Fatalf("a picture of work before any: %q", ta.texts())
			}
			command, err := run.command(ta)
			if err != nil {
				t.Fatal(err)
			}
			running := ta.app.model().Run(command)
			ta.until("the picture of the task", func() bool { _, ok := ta.picture(run.title); return ok })
			ta.settle()
			if got := ta.app.pictured().Family; got != run.family {
				t.Errorf("the overview pictures the family %q, want %q", got, run.family)
			}
			ta.mustText("Activity")
			// The stages are those of an installation: a task of another function has none, in words or in the picture.
			for _, stage := range []string{"Resolve", "Download", "Verify", "Unpack", "Installed"} {
				if ta.text(stage) {
					t.Errorf("a task that is no installation shows the stage %q: %q", stage, ta.texts())
				}
			}
			ta.snapshot("overview-" + string(run.family) + "-" + run.name)
			// It says what became of the task as it ends, in the words of the tasks.
			process.Exit(0)
			ta.until("the end", func() bool { return running.Status() == state.TaskSucceeded })
			ta.settle()
			if _, ok := ta.picture(run.title + ": done"); !ok {
				t.Errorf("the picture does not say that the task is done: %q", ta.texts())
			}
			if got := ta.app.pictured().Family; got != run.family {
				t.Errorf("once it ended the overview pictures the family %q, want %q", got, run.family)
			}
		})
	}
}

// What runs is pictured before what waits: a task of another kind that runs keeps the picture while an installation waits behind it
// (the tasks of a computer run one after another), and the picture goes back to the conveyor as the installation starts.
func TestThePictureGoesBackToTheConveyorAsTheInstallationThatWaitedStarts(t *testing.T) {
	runner := testsupport.FixtureRunner()
	installing, using := testsupport.NewFakeRunningProcess(), testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return installing })
	runner.OnStart("use --global maven@3.8.9", func() *testsupport.FakeRunningProcess { return using })
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	t.Cleanup(func() { installing.Exit(0); using.Exit(0) })
	ta.mustText("In use")
	use, err := ta.app.model().Cli.Use("maven", "3.8.9", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	ta.app.model().Run(use)
	ta.until("the picture of the use", func() bool { _, ok := ta.picture("Use maven@3.8.9"); return ok })
	install, err := ta.app.model().Cli.Install("maven", "3.9.16")
	if err != nil {
		t.Fatal(err)
	}
	running := ta.app.model().Run(install)
	// The map of what is in use reads the installations only, as it did: the installation that waits is one, the use is none.
	ta.until("the installation to wait", func() bool { return len(ta.app.pipeline().Queue) == 1 })
	ta.settle()
	if pipeline := ta.app.pipeline(); pipeline.Current != nil || pipeline.Queue[0].Operation != "" || len(pipeline.Ended) != 0 {
		t.Errorf("the installations of the map: %+v", pipeline)
	}
	if got := ta.app.pictured().Family; got != scene.FamilyUse {
		t.Errorf("a use runs and an installation waits: the overview pictures %q", got)
	}
	if _, ok := ta.picture("Use maven@3.8.9"); !ok || ta.text("Resolve") {
		t.Errorf("the picture of the use, with no stages: %q", ta.texts())
	}
	// The use ends, and the installation starts: its conveyor, with its stages.
	using.Exit(0)
	ta.until("the conveyor", func() bool { _, ok := ta.picture("Installing maven 3.9.16"); return ok })
	ta.settle()
	if got := ta.app.pictured().Family; got != scene.FamilyInstall {
		t.Errorf("the installation runs: the overview pictures %q", got)
	}
	ta.mustText("Resolve")
	installing.Exit(0)
	ta.until("the end", func() bool { return running.Status() == state.TaskSucceeded })
}
