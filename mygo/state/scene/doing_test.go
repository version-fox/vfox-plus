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

package scene_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	pictures "github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/state/scene"
)

// doingWorkspace is a workspace whose runner answers for the tasks of the tests.
func doingWorkspace(t *testing.T, runner *testsupport.FakeProcessRunner) *state.EnvModel {
	t.Helper()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: runner, SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment:  map[string]string{"HOME": t.TempDir()},
		Locator:      vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		Discover:     testsupport.Discover(),
		FindInstalls: fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	workspace.Local.Vfox.Check()
	return workspace.Local
}

// ran runs command and waits for it to end.
func ran(t *testing.T, model *state.EnvModel, command vfox.VfoxCommand, err error) *state.VfoxTask {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	task := model.Run(command)
	waitFor(t, "the end of "+command.CommandLine(), func() bool { return !task.Status().IsActive() })
	return task
}

func tasksOf(parcels []pictures.Parcel) []int {
	var numbers []int
	for _, parcel := range parcels {
		numbers = append(numbers, parcel.Task)
	}
	return numbers
}

// The other tasks that have a picture are in a pipeline of their own, with what they act on and what vfox said, and with no
// stage; those that have no picture are in none.
func TestTheOtherTasksThatHaveAPictureAreInThePipelineOfTheOthers(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("add rust", core.ProcessOutput{ExitCode: 1, Stderr: "no such plugin\n"}).
		On("use --global golang@1.27.0", core.ProcessOutput{Stdout: "Now using golang@1.27.0\n"})
	model := doingWorkspace(t, runner)
	cli := model.Cli
	var tasks []*state.VfoxTask
	do := func(command vfox.VfoxCommand, err error) *state.VfoxTask {
		task := ran(t, model, command, err)
		tasks = append(tasks, task)
		return task
	}
	uninstalled := do(cli.Uninstall("java", "17"))
	used := do(cli.Use("golang", "1.27.0", core.UseScopeGlobal, ""))
	do(cli.AliasSet("golang", "lts", "1.27.0"))
	updated := do(cli.UpdatePlugin("nodejs"))
	added := do(cli.AddPlugin("rust", "", ""))
	do(cli.LinkDetect("java", true))
	installed := do(cli.Install("java", "21"))
	migrated := do(vfox.VfoxCommand{Operation: vfox.OperationMigrate, Arguments: []string{"migrate", "/data/sdks"}}, nil)
	unused := do(cli.Unuse("golang", core.UseScopeGlobal, ""))
	if added.Status() != state.TaskFailed || used.Status() != state.TaskSucceeded {
		t.Fatalf("the tasks ended as %v and %v", added.Status(), used.Status())
	}
	// The tasks are listed the newest first.
	newest := slices.Clone(newestFirst(tasks))
	installs, doing := scene.NewPipelines(newest)

	if installs.Current != nil || len(installs.Queue) != 0 || !slices.Equal(tasksOf(installs.Ended), []int{installed.ID}) {
		t.Errorf("the installations: %+v", installs)
	}
	if installs.Ended[0].Operation != "" || installs.Ended[0].Target != "" {
		t.Errorf("an installation says an operation: %+v", installs.Ended[0])
	}
	// What has no picture (an alias, a link that detects) is in neither pipeline.
	for _, pipeline := range []pictures.Pipeline{installs, doing} {
		for _, parcel := range pipeline.Ended {
			if parcel.Operation == "aliasSet" || parcel.Operation == "linkDetect" {
				t.Errorf("a task that has no picture is in a pipeline: %+v", parcel)
			}
		}
	}
	// The latest that ended is first, among all the families: the migration, then the plugin that failed to be added.
	want := []int{unused.ID, used.ID, migrated.ID, added.ID, updated.ID, uninstalled.ID}
	got := tasksOf(doing.Ended)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("the others ended: %v, want %v", got, want)
	}
	byTask := map[int]pictures.Parcel{}
	for _, parcel := range doing.Ended {
		byTask[parcel.Task] = parcel
	}
	for task, expected := range map[int]pictures.Parcel{
		uninstalled.ID: {Operation: "uninstall", Sdk: "java", Version: "17", Status: pictures.StatusSucceeded},
		used.ID:        {Operation: "use", Sdk: "golang", Version: "1.27.0", Status: pictures.StatusSucceeded, Line: "Now using golang@1.27.0"},
		updated.ID:     {Operation: "updatePlugin", Sdk: "nodejs", Status: pictures.StatusSucceeded},
		added.ID:       {Operation: "addPlugin", Sdk: "rust", Status: pictures.StatusFailed, Error: "no such plugin"},
		migrated.ID:    {Operation: "migrate", Target: "/data/sdks", Status: pictures.StatusSucceeded},
		unused.ID:      {Operation: "unuse", Sdk: "golang", Status: pictures.StatusSucceeded},
	} {
		parcel := byTask[task]
		if parcel.Operation != expected.Operation || parcel.Sdk != expected.Sdk || parcel.Version != expected.Version || parcel.Target != expected.Target ||
			parcel.Status != expected.Status || parcel.Error != expected.Error || (expected.Line != "" && parcel.Line != expected.Line) {
			t.Errorf("task %d is %+v, want %+v", task, parcel, expected)
		}
		// vfox says no stage and no download of them, and none is made up.
		if parcel.Stage != "" || parcel.Progress != nil {
			t.Errorf("task %d has a stage or a download: %+v", task, parcel)
		}
	}
	// The picture of each family has its own parcels.
	for family, expected := range map[pictures.Family][]int{
		pictures.FamilyUse: {unused.ID, used.ID}, pictures.FamilyPlugins: {added.ID, updated.ID},
		pictures.FamilyMigrate: {migrated.ID}, pictures.FamilyUninstall: {uninstalled.ID},
	} {
		of := doing.Of(family)
		if ids := tasksOf(of.Ended); !slices.Equal(ids, expected) {
			t.Errorf("the picture of %s has %v, want %v", family, ids, expected)
		}
	}
	// The scene leaves them to the installations in the rivers of the map, and says them for the pictures.
	encoded, err := json.Marshal(pictures.Scene{Pipeline: installs, Doing: doing})
	if err != nil || !strings.Contains(string(encoded), `"doing":{`) || !strings.Contains(string(encoded), `"operation":"migrate","target":"/data/sdks"`) {
		t.Errorf("%s %v", encoded, err)
	}
}

// A family keeps the three latest that ended, and no other family takes the place of one.
func TestEachFamilyKeepsTheThreeLatestThatEnded(t *testing.T) {
	model := doingWorkspace(t, testsupport.FixtureRunner())
	var tasks []*state.VfoxTask
	var uses []int
	for _, version := range []string{"1.21", "1.22", "1.23", "1.24", "1.25"} {
		command, err := model.Cli.Use("golang", version, core.UseScopeGlobal, "")
		task := ran(t, model, command, err)
		tasks, uses = append(tasks, task), append(uses, task.ID)
	}
	command, err := model.Cli.Uninstall("java", "17")
	removed := ran(t, model, command, err)
	tasks = append(tasks, removed)
	_, doing := scene.NewPipelines(newestFirst(tasks))
	use := doing.Of(pictures.FamilyUse)
	if want := []int{uses[4], uses[3], uses[2]}; !slices.Equal(tasksOf(use.Ended), want) {
		t.Errorf("the uses that ended: %v, want %v", tasksOf(use.Ended), want)
	}
	if got := tasksOf(doing.Of(pictures.FamilyUninstall).Ended); !slices.Equal(got, []int{removed.ID}) {
		t.Errorf("the removals that ended: %v", got)
	}
	if len(doing.Ended) != 4 {
		t.Errorf("the others keep %d that ended, want 3 of the uses and 1 of the removals", len(doing.Ended))
	}
}

// A task that runs is the current one of its pipeline, and the picture is of its family, an installation first.
func TestAnotherKindThatRunsIsPicturedWhereNoInstallationRuns(t *testing.T) {
	updating := testsupport.NewFakeRunningProcess()
	installing := testsupport.NewFakeRunningProcess()
	runner := testsupport.FixtureRunner().
		OnStart("update nodejs", func() *testsupport.FakeRunningProcess { return updating }).
		OnStart("install --yes java@21", func() *testsupport.FakeRunningProcess { return installing })
	model := doingWorkspace(t, runner)
	t.Cleanup(func() { updating.Exit(0); installing.Exit(0) })
	update := model.Run(mustCommand(t)(model.Cli.UpdatePlugin("nodejs")))
	waitFor(t, "the update", func() bool { return update.Status() == state.TaskRunning })
	install := model.Run(mustCommand(t)(model.Cli.Install("java", "21")))
	tasks := newestFirst([]*state.VfoxTask{update, install})

	installs, doing := scene.NewPipelines(tasks)
	if doing.Current == nil || doing.Current.Task != update.ID || doing.Current.Operation != "updatePlugin" || len(doing.Queue) != 0 {
		t.Fatalf("the others: %+v", doing)
	}
	// The installation waits behind the update in this environment: nothing of the installations runs.
	if installs.Current != nil || !slices.Equal(tasksOf(installs.Queue), []int{install.ID}) {
		t.Fatalf("the installations: %+v", installs)
	}
	picture := pictures.Choose(installs, doing)
	if picture.Family != pictures.FamilyPlugins || picture.Pipeline.Current == nil || picture.Pipeline.Current.Task != update.ID {
		t.Errorf("the picture is of %q %+v, want the plugins and the update", picture.Family, picture.Pipeline)
	}
	updating.Exit(0)
	waitFor(t, "the installation", func() bool { return install.Status() == state.TaskRunning })
	installs, doing = scene.NewPipelines(newestFirst([]*state.VfoxTask{update, install}))
	if picture := pictures.Choose(installs, doing); picture.Family != pictures.FamilyInstall || picture.Pipeline.Current == nil || picture.Pipeline.Current.Task != install.ID {
		t.Errorf("the installation runs: %q %+v", picture.Family, picture.Pipeline)
	}
	installing.Exit(0)
	waitFor(t, "the end of the installation", func() bool { return install.Status() == state.TaskSucceeded })
	// The installation was started after the update, so it is the one that was started last of those that ended.
	installs, doing = scene.NewPipelines(newestFirst([]*state.VfoxTask{update, install}))
	if picture := pictures.Choose(installs, doing); picture.Family != pictures.FamilyInstall {
		t.Errorf("both ended and the installation was started last: %q", picture.Family)
	}
}

// A parcel says when its task ended, in milliseconds since the epoch, which the parcel of a task that has not ended does not: of the
// tasks of two environments the one that was started first may end last, and then the picture of the overview is of its end, as
// it would not be where the task numbers alone were taken.
func TestAParcelSaysWhenItsTaskEndedAndThePictureIsOfTheTaskThatEndedLast(t *testing.T) {
	runner := testsupport.FixtureRunner().On("use --global golang@1.27.0", core.ProcessOutput{Stdout: "Now using golang@1.27.0\n"})
	long := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes java@21", func() *testsupport.FakeRunningProcess { return long })
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: runner, SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment:  map[string]string{"HOME": t.TempDir()},
		Locator:      vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		Discover:     testsupport.Discover(),
		FindInstalls: fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	t.Cleanup(func() { long.Exit(0) })
	workspace.Start()
	model := workspace.Local
	model.Vfox.Check()
	install := model.Run(mustCommand(t)(model.Cli.Install("java", "21")))
	waitFor(t, "the installation", func() bool { return install.Status() == state.TaskRunning })

	installs, _ := scene.NewPipelines(workspace.Tasks.Tasks())
	if installs.Current == nil || installs.Current.Task != install.ID || installs.Current.Ended != 0 {
		t.Fatalf("an installation that runs says when it ended: %+v", installs.Current)
	}
	if raw, err := json.Marshal(installs.Current); err != nil || strings.Contains(string(raw), `"ended"`) {
		t.Errorf("a parcel that has not ended says it did: %s (%v)", raw, err)
	}

	// Another environment uses a version beside it, and ends first; the installation fails after it.
	used := workspace.Tasks.View("wsl:Ubuntu", model.Cli, "").Enqueue(mustCommand(t)(model.Cli.Use("golang", "1.27.0", core.UseScopeGlobal, "")))
	waitFor(t, "the use", func() bool { return used.Status() == state.TaskSucceeded })
	time.Sleep(5 * time.Millisecond) // So that the two end in different milliseconds.
	long.Exit(1)
	waitFor(t, "the failure", func() bool { return install.Status() == state.TaskFailed })

	installs, doing := scene.NewPipelines(workspace.Tasks.Tasks())
	if len(installs.Ended) != 1 || len(doing.Ended) != 1 {
		t.Fatalf("the installations that ended: %+v, the others: %+v", installs.Ended, doing.Ended)
	}
	failed, usedParcel := installs.Ended[0], doing.Ended[0]
	if failed.Task != install.ID || usedParcel.Task != used.ID || used.ID < install.ID {
		t.Fatalf("the parcels are of the tasks %d and %d, want %d and %d, started in that order", failed.Task, usedParcel.Task, install.ID, used.ID)
	}
	if usedParcel.Ended <= 0 || failed.Ended <= usedParcel.Ended {
		t.Errorf("the use ended at %d and the installation at %d: the installation ended last", usedParcel.Ended, failed.Ended)
	}
	if finished, ok := install.FinishedAt(); !ok || failed.Ended != finished.UnixMilli() {
		t.Errorf("the parcel says %d, the task ended at %v (%v)", failed.Ended, finished, ok)
	}
	// The use was started after the installation, and so would be taken by the numbers; it ended before, so the picture is of the
	// installation that failed.
	picture := pictures.Choose(installs, doing)
	if shown, ok := picture.Pipeline.Shown(); picture.Family != pictures.FamilyInstall || !ok || shown.Task != install.ID {
		t.Errorf("the picture is of %q showing %+v, want the installation that failed", picture.Family, shown)
	}
	bare := func(pipeline pictures.Pipeline) pictures.Pipeline {
		pipeline.Ended = slices.Clone(pipeline.Ended)
		for i := range pipeline.Ended {
			pipeline.Ended[i].Ended = 0
		}
		return pipeline
	}
	if picture := pictures.Choose(bare(installs), bare(doing)); picture.Family != pictures.FamilyUse {
		t.Errorf("by the task numbers the picture is of %q, want the use that was started last: the test would tell nothing", picture.Family)
	}
}

func mustCommand(t *testing.T) func(vfox.VfoxCommand, error) vfox.VfoxCommand {
	return func(command vfox.VfoxCommand, err error) vfox.VfoxCommand {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return command
	}
}

// newestFirst lists tasks as the queue does: the newest first.
func newestFirst(tasks []*state.VfoxTask) []*state.VfoxTask {
	newest := slices.Clone(tasks)
	slices.SortFunc(newest, func(a, b *state.VfoxTask) int { return b.ID - a.ID })
	return newest
}
