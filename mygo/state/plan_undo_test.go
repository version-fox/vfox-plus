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

package state_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// awaitPlan has what a plan is made of loaded, as the routes of the server do before they make one.
func awaitPlan(t *testing.T, model *state.EnvModel, folders ...string) {
	t.Helper()
	state.ShortenPlanAdvisoryWait(t, 2*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := model.AwaitPlanInputs(ctx, folders); err != nil {
		t.Fatal(err)
	}
}

// finished waits for the tasks to end, and for what the queue reads of them after that.
func finished(t *testing.T, tasks ...*state.VfoxTask) {
	t.Helper()
	for _, task := range tasks {
		select {
		case <-task.Done():
		case <-time.After(20 * time.Second):
			t.Fatalf("timed out waiting for %q", task.Command.CommandLine())
		}
	}
}

// commandLines are the command lines of the tasks, in their order.
func commandLines(tasks []*state.VfoxTask) []string {
	var out []string
	for _, task := range tasks {
		out = append(out, task.Command.CommandLine())
	}
	return out
}

// nodeWorld is a vfox with Node.js 24.11.1 and 22.21.0, the second of them in effect.
func nodeWorld() *planWorld {
	return newPlanWorld(planSdk{name: "nodejs", versions: []string{"24.11.1", "22.21.0"}, current: "22.21.0"})
}

func TestAPlanWaitsForTheInstalledSdksBeforeItIsMade(t *testing.T) {
	world := nodeWorld()
	release := world.holdLists(t)
	model := coldPlanModel(t, world.runner)
	entries := []state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeGlobal}}
	// What is not loaded is not nothing: the plan that is made of it says that what is in effect is not known, and the undo of
	// it puts nothing back.
	if cold := model.PlanFor(entries); len(cold.Uses) != 1 || cold.Uses[0].WasKnown || cold.Plugins[0].Added {
		t.Fatalf("%+v", cold)
	}
	release()
	awaitPlan(t, model)
	plan := model.PlanFor(entries)
	if got := strings.Join(lines(plan), "|"); got != "vfox use --global nodejs@24.11.1" {
		t.Errorf("a plugin and a version that are there are not added and installed again: %s", got)
	}
	if use := plan.Uses[0]; !use.WasKnown || use.Was != "22.21.0" || !plan.Plugins[0].Added || !plan.Versions[0].Installed {
		t.Errorf("%+v", plan)
	}
}

func TestTheWaitForAPlanEndsWithItsContext(t *testing.T) {
	world := nodeWorld()
	world.holdLists(t)
	model := coldPlanModel(t, world.runner)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := model.AwaitPlanInputs(ctx, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
}

func TestAPlanIsNotMadeWhereTheInstalledSdksCannotBeRead(t *testing.T) {
	world := nodeWorld()
	world.listFails = true
	model := coldPlanModel(t, world.runner)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// A list that cannot be read is no empty one: a plan made of it would add what is there and take it away again.
	if err := model.AwaitPlanInputs(ctx, nil); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
}

func TestAUseInAProjectThatCannotBeReadIsAProblemOfItsEntryAndNotAnEmptyProject(t *testing.T) {
	world := nodeWorld()
	model := planModel(t, world.runner)
	// What the file asks for is what the undo of a use would put back, and it cannot be read.
	folder := projectFolder(t, "[tools\nnodejs = \"22.21.0\"\n")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	if model.Projects.Status(folder).Error() == nil {
		t.Fatal("the file is read")
	}
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeProject, Project: folder}})
	if !plan.Empty() || len(plan.Uses) != 0 || len(plan.Problems) != 1 || plan.Problems[0].Entry.Project != folder || plan.Problems[0].Reason == "" {
		t.Errorf("%+v", plan)
	}
}

func TestAUseInAProjectWhoseFileCannotBeReadAnyMoreIsAProblemOfItsEntry(t *testing.T) {
	world := nodeWorld()
	model := planModel(t, world.runner)
	folder := projectFolder(t, "[tools]\nnodejs = \"22.21.0\"\n")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	if err := model.Projects.Status(folder).Error(); err != nil {
		t.Fatal(err)
	}
	// The file is written badly since, and the next read of it fails: the status keeps what the last good read said, which is
	// no longer what the file asks for, and an undo that put it back would write a version that is not the one that was there.
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte("[tools\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	status := model.Projects.Status(folder)
	<-status.Load()
	if _, kept := status.Value(); !kept || status.Error() == nil {
		t.Fatalf("%v %v", kept, status.Error())
	}
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeProject, Project: folder}})
	if !plan.Empty() || len(plan.Uses) != 0 || len(plan.Problems) != 1 || plan.Problems[0].Reason == "" {
		t.Errorf("%+v", plan)
	}
}

func TestAUseOverWhatWasNotReadIsNotTakenBack(t *testing.T) {
	world := nodeWorld()
	model := planModel(t, world.runner)
	input := planInput()
	// What is in effect is not known, which an empty answer must not be taken for: the use is made as it was asked, and no
	// unuse or use follows it where it is taken back.
	input.InstalledKnown = false
	plan := state.ComputePlan(input, []state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeGlobal}})
	run, err := model.ApplyPlan(plan)
	if err != nil || len(run.Tasks) != 1 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(undo.Tasks) != 0 || len(undo.Skipped) != 1 || undo.Skipped[0].Reason != state.UndoUnknown || undo.Skipped[0].Line != "vfox use --global nodejs@24.11.1" {
		t.Fatalf("%+v %v", undo, err)
	}
	if calls := world.runner.Calls("unuse"); len(calls) != 0 {
		t.Errorf("%+v", calls)
	}
	// The wrapper that the desktop calls says it too.
	if _, err := model.UndoPlan(context.Background(), &state.PlanRun{Plan: plan}); err != nil {
		t.Errorf("a run that did nothing has nothing to say: %v", err)
	}
	// A project whose file was not read has no "nothing" in it either: the use in it is not planned.
	unread := state.ComputePlan(input, []state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeProject, Project: "/work/unread"}})
	if len(unread.Uses) != 0 || len(unread.Problems) != 1 || unread.Problems[0].Reason == "" {
		t.Errorf("%+v", unread)
	}
}

func TestTheUndoOfAnInstallationTakesAwayTheVersionThatItAdded(t *testing.T) {
	for _, c := range []struct {
		name, typed string
		resolved    []string
		want        string
	}{
		{"latest is the version that vfox made of it", "latest", []string{"25.1.0"}, "vfox uninstall nodejs@25.1.0"},
		{"a major version is the version that vfox made of it", "22", []string{"22.22.0"}, "vfox uninstall nodejs@22.22.0"},
		{"an exact version is itself", "20.19.0", nil, "vfox uninstall nodejs@20.19.0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := nodeWorld()
			world.installs("nodejs", c.typed, c.resolved...)
			added := cmpOr(c.resolved, []string{c.typed})
			world.uninstalls("nodejs", added[0])
			model := planModel(t, world.runner)
			plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: c.typed}})
			run, err := model.ApplyPlan(plan)
			if err != nil || len(run.Tasks) != 1 {
				t.Fatalf("%v %v", run, err)
			}
			finished(t, run.Tasks...)
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil || len(undo.Skipped) != 0 || !reflect.DeepEqual(commandLines(undo.Tasks), []string{c.want}) {
				t.Fatalf("%q %+v %v", commandLines(undo.Tasks), undo.Skipped, err)
			}
			finished(t, undo.Tasks...)
			// What was installed before stays, and what the installation made is gone: the command that vfox takes the name of.
			if versions, _ := world.versions("nodejs"); !reflect.DeepEqual(versions, []string{"24.11.1", "22.21.0"}) {
				t.Errorf("%v", versions)
			}
			if undo.Tasks[0].Status() != state.TaskSucceeded {
				t.Errorf("%v", undo.Tasks[0].Status())
			}
		})
	}
}

func cmpOr(values, otherwise []string) []string {
	if len(values) > 0 {
		return values
	}
	return otherwise
}

func TestTheUndoOfWhatChangedNothingTakesAwayNothing(t *testing.T) {
	t.Run("a plugin and a version that were there", func(t *testing.T) {
		world := nodeWorld()
		world.adds("nodejs")
		world.installs("nodejs", "24.11.1")
		world.uninstalls("nodejs", "24.11.1")
		world.removes("nodejs")
		model := planModel(t, world.runner)
		// The plan is made of a list that does not have the plugin, as one that was not loaded does not: vfox says that the
		// plugin and the version are there, and exits 0, which makes the tasks succeed all the same.
		input := planInput()
		input.Installed = nil
		plan := state.ComputePlan(input, []state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1"}})
		if got := strings.Join(lines(plan), "|"); got != "vfox add nodejs|vfox install --yes nodejs@24.11.1" {
			t.Fatalf("%s", got)
		}
		run, err := model.ApplyPlan(plan)
		if err != nil {
			t.Fatal(err)
		}
		finished(t, run.Tasks...)
		undo, err := model.UndoPlanRun(context.Background(), run)
		if err != nil || len(undo.Tasks) != 0 || len(undo.Skipped) != 0 || len(undo.Undone) != 2 {
			t.Fatalf("%+v %v", undo, err)
		}
		for _, prefix := range []string{"uninstall", "remove"} {
			if calls := world.runner.Calls(prefix); len(calls) != 0 {
				t.Errorf("%s: %+v", prefix, calls)
			}
		}
		if versions, ok := world.versions("nodejs"); !ok || !reflect.DeepEqual(versions, []string{"24.11.1", "22.21.0"}) {
			t.Errorf("%v %v", versions, ok)
		}
	})
	t.Run("a plugin and a version that the plan made", func(t *testing.T) {
		world := nodeWorld()
		world.adds("java")
		world.installs("java", "21.0.8")
		world.uninstalls("java", "21.0.8")
		world.removes("java")
		model := planModel(t, world.runner)
		plan := state.ComputePlan(planInput(), []state.PlanEntry{{Sdk: "java", Version: "21.0.8"}})
		run, err := model.ApplyPlan(plan)
		if err != nil || len(run.Tasks) != 2 {
			t.Fatalf("%v %v", run, err)
		}
		finished(t, run.Tasks...)
		if _, ok := world.versions("java"); !ok {
			t.Fatal("the plugin is added")
		}
		undo, err := model.UndoPlanRun(context.Background(), run)
		want := []string{"vfox uninstall java@21.0.8", "vfox remove --yes java"}
		if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), want) {
			t.Fatalf("%q %v", commandLines(undo.Tasks), err)
		}
		finished(t, undo.Tasks...)
		if _, ok := world.versions("java"); ok {
			t.Error("the plugin that the plan added is taken away")
		}
		if versions, _ := world.versions("nodejs"); len(versions) != 2 {
			t.Errorf("what was there stays: %v", versions)
		}
	})
}

func TestTheUndoOfAnInstallationThatCannotBeToldIsSaidAndNotMade(t *testing.T) {
	t.Run("it added several versions", func(t *testing.T) {
		world := nodeWorld()
		world.installs("nodejs", "latest", "25.1.0", "25.1.1")
		model := planModel(t, world.runner)
		run, err := model.ApplyPlan(model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "latest"}}))
		if err != nil {
			t.Fatal(err)
		}
		finished(t, run.Tasks...)
		tasks, err := model.UndoPlan(context.Background(), run)
		if len(tasks) != 0 || !errors.Is(err, state.ErrUndoSkipped) || !strings.Contains(err.Error(), "vfox install --yes nodejs@latest") {
			t.Fatalf("%q %v", commandLines(tasks), err)
		}
		if calls := world.runner.Calls("uninstall"); len(calls) != 0 {
			t.Errorf("%+v", calls)
		}
		// It is dealt with: the next undo does not say it again.
		if again, err := model.UndoPlan(context.Background(), run); len(again) != 0 || err != nil {
			t.Errorf("%q %v", commandLines(again), err)
		}
	})
	t.Run("the installed SDKs could not be read after it", func(t *testing.T) {
		world := nodeWorld()
		world.runner.OnDynamic("install --yes nodejs@latest", func() core.ProcessOutput {
			world.mu.Lock()
			defer world.mu.Unlock()
			world.sdks[0].versions = append(world.sdks[0].versions, "25.1.0")
			world.listFails = true
			return core.ProcessOutput{Stdout: "Install nodejs@25.1.0 success!\n"}
		})
		model := planModel(t, world.runner)
		run, err := model.ApplyPlan(model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "latest"}}))
		if err != nil {
			t.Fatal(err)
		}
		finished(t, run.Tasks...)
		undo, err := model.UndoPlanRun(context.Background(), run)
		if err != nil || len(undo.Tasks) != 0 || len(undo.Skipped) != 1 || undo.Skipped[0].Reason != state.UndoUnknown {
			t.Fatalf("%+v %v", undo, err)
		}
	})
}

func TestTheUndoOfAUseInAProjectKeepsTheUnlinkOptionItHad(t *testing.T) {
	world := nodeWorld()
	world.installs("nodejs", "20.19.0")
	world.uninstalls("nodejs", "20.19.0")
	model := planModel(t, world.runner)
	folder := projectFolder(t, "[tools]\nnodejs = { version = \"22.21.0\", unlink = true }\n")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "20.19.0", Scope: core.UseScopeProject, Project: folder}})
	if len(plan.Uses) != 1 || !plan.Uses[0].WasKnown || plan.Uses[0].Was != "22.21.0" || !plan.Uses[0].WasUnlink {
		t.Fatalf("%+v", plan.Uses)
	}
	run, err := model.ApplyPlan(plan)
	if err != nil || len(run.Tasks) != 2 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	// The project asked for the version without a symlink, and it asks for it so again.
	want := []string{"vfox use --project --unlink nodejs@22.21.0", "vfox uninstall nodejs@20.19.0"}
	if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), want) {
		t.Fatalf("%q %v", commandLines(undo.Tasks), err)
	}
	if directory := undo.Tasks[0].Command.WorkingDirectory; directory != folder {
		t.Errorf("%q", directory)
	}
}

func TestAPlanIsTakenBackTaskByTask(t *testing.T) {
	world := nodeWorld()
	world.installs("nodejs", "20.19.0")
	world.uninstalls("nodejs", "20.19.0")
	hold := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	})
	world.runner.OnDynamic("use --global nodejs@24.11.1", func() core.ProcessOutput {
		<-hold
		world.setCurrent("nodejs", "24.11.1")
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	// The plan installs one version and uses another, which the installation is not for.
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "20.19.0"}, {Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeGlobal}})
	run, err := model.ApplyPlan(plan)
	if err != nil || len(run.Tasks) != 2 {
		t.Fatalf("%v %v", run, err)
	}
	install, use := run.Tasks[0], run.Tasks[1]
	finished(t, install)
	if run.TakenBack() {
		t.Fatal("nothing was taken back")
	}
	// The installation succeeded and the use has not ended: the first undo takes back the installation, and the run is not
	// taken back, for the use may yet succeed.
	first, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(first.Tasks), []string{"vfox uninstall nodejs@20.19.0"}) || !reflect.DeepEqual(first.Undone, []*state.VfoxTask{install}) {
		t.Fatalf("%q %+v %v", commandLines(first.Tasks), first.Undone, err)
	}
	if run.TakenBack() {
		t.Error("a task that has not ended is left to a later undo")
	}
	close(hold)
	finished(t, use)
	// The task that ended since is taken back by the next undo, and the first one is not taken back again.
	second, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(second.Tasks), []string{"vfox use --global nodejs@22.21.0"}) || !reflect.DeepEqual(second.Undone, []*state.VfoxTask{use}) {
		t.Fatalf("%q %+v %v", commandLines(second.Tasks), second.Undone, err)
	}
	if !run.TakenBack() {
		t.Error("every task that succeeded is taken back")
	}
	if third, err := model.UndoPlanRun(context.Background(), run); err != nil || len(third.Tasks) != 0 || len(third.Undone) != 0 {
		t.Errorf("%+v %v", third, err)
	}
	finished(t, slices.Concat(first.Tasks, second.Tasks)...)
	if versions, _ := world.versions("nodejs"); !reflect.DeepEqual(versions, []string{"24.11.1", "22.21.0"}) {
		t.Errorf("%v", versions)
	}
}
