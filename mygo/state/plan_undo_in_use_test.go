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
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// installingNodeWorld is a vfox with Node.js 22.21.0 and 20.19.0, the first of them in effect, that can install 24.11.1.
func installingNodeWorld() *planWorld {
	world := newPlanWorld(planSdk{name: "nodejs", versions: []string{"22.21.0", "20.19.0"}, current: "22.21.0"})
	world.installs("nodejs", "24.11.1")
	world.uninstalls("nodejs", "24.11.1")
	world.usesNodeGlobally(nodeNames)
	world.runner.PlayProjectUse("nodejs", nodeNames)
	return world
}

// leftAs is what an undo does not take back, as it is said: the command, why in words and the reason by its name.
func leftAs(undo state.PlanUndo) []string {
	var left []string
	for _, skip := range undo.Skipped {
		left = append(left, skip.Line+": "+skip.Message()+" ["+string(skip.Reason)+"]")
	}
	return left
}

// writeAsked writes the .vfox.toml of folder, as a person does by hand.
func writeAsked(t *testing.T, folder, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// failLists has `vfox list` fail from now on, or answer again.
func (w *planWorld) failLists(fail bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.listFails = fail
}

const (
	useNodeGlobally = "vfox use --global nodejs@24.11.1"
	installNode     = "vfox install --yes nodejs@24.11.1"
	uninstallNode   = "vfox uninstall nodejs@24.11.1"
	stillInUse      = installNode + ": it is still in use [inUse]"
)

// A version that the plan installed stays where a use of it is not taken back and what the use set may still point at it:
// uninstalling it would leave a project, or the computer, asking for a version that is not there.
func TestAVersionThatAUseOfThePlanStillPointsAtStaysInstalled(t *testing.T) {
	const useInProject = "vfox use --project nodejs@24.11.1"
	globally := func(string) []state.PlanEntry { return []state.PlanEntry{nodeGlobally("24.11.1")} }
	inProject := func(folder string) []state.PlanEntry { return []state.PlanEntry{nodeIn(folder, "24.11.1")} }
	edit := func(content string) func(*testing.T, *planWorld, string) {
		return func(t *testing.T, _ *planWorld, folder string) { writeAsked(t, folder, content) }
	}
	for _, c := range []struct {
		name    string
		file    string
		entries func(folder string) []state.PlanEntry
		since   func(t *testing.T, world *planWorld, folder string)
		tasks   []string
		left    []string
	}{
		{"nothing since", "", globally, nil, []string{"vfox use --global nodejs@22.21.0", uninstallNode}, nil},
		{"what is in effect cannot be read", "", globally, func(_ *testing.T, world *planWorld, _ string) { world.failLists(true) }, nil,
			[]string{useNodeGlobally + ": it could not be checked [unread]", stillInUse}},
		{"the version was used by hand after a later use of the plan", "",
			func(string) []state.PlanEntry {
				return []state.PlanEntry{nodeGlobally("24.11.1"), nodeGlobally("20.19.0")}
			},
			func(_ *testing.T, world *planWorld, _ string) { world.setCurrent("nodejs", "24.11.1") }, nil,
			[]string{"vfox use --global nodejs@20.19.0: it was changed since [changed]", useNodeGlobally + ": it was changed since [changed]", stillInUse}},
		{"another version is in effect since", "", globally,
			func(_ *testing.T, world *planWorld, _ string) { world.setCurrent("nodejs", "20.19.0") }, []string{uninstallNode},
			[]string{useNodeGlobally + ": it was changed since [changed]"}},
		{"the project file cannot be read", "", inProject, edit("[tools\n"), nil,
			[]string{useInProject + ": it could not be checked [unread]", stillInUse}},
		{"the project asks for a part of the version", "", inProject, edit("[tools]\nnodejs = \"24\"\n"), nil,
			[]string{useInProject + ": it was changed since [changed]", stillInUse}},
		{"the project asks for another version since", "", inProject, edit("[tools]\nnodejs = \"20.19.0\"\n"), []string{uninstallNode},
			[]string{useInProject + ": it was changed since [changed]"}},
		{"what the use replaced cannot be written back", "[tools]\nnodejs = \"22\"\n", inProject, nil, nil,
			[]string{useInProject + ": the version used before can't be written back [unwritable]", stillInUse}},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingNodeWorld()
			model := planModel(t, world.runner)
			folder := listedProject(t, model, c.file)
			awaitPlan(t, model, folder)
			run := applied(t, model, c.entries(folder)...)
			if c.since != nil {
				c.since(t, world, folder)
			}
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), c.tasks) || !reflect.DeepEqual(leftAs(undo), c.left) {
				t.Fatalf("%q %q %v, want %q %q", commandLines(undo.Tasks), leftAs(undo), err, c.tasks, c.left)
			}
			if len(undo.Undone) != len(run.Tasks) || !run.TakenBack() {
				t.Errorf("all of the run is dealt with: %d of %d", len(undo.Undone), len(run.Tasks))
			}
			finished(t, undo.Tasks...)
		})
	}
}

// Where what was in effect before the use was not known, the use is not taken back, and the version that it put in effect stays.
func TestAVersionThatWasUsedOverWhatWasNotKnownStaysInstalled(t *testing.T) {
	world := installingNodeWorld()
	model := planModel(t, world.runner)
	input := planInput()
	input.Installed = []core.InstalledSdk{{Name: "nodejs", Versions: []string{"22.21.0", "20.19.0"}}}
	input.InstalledKnown = false
	run, err := model.ApplyPlan(state.ComputePlan(input, []state.PlanEntry{nodeGlobally("24.11.1")}))
	if err != nil || len(run.Tasks) != 2 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	want := []string{useNodeGlobally + ": what was there before is not known [unknown]", stillInUse}
	if err != nil || len(undo.Tasks) != 0 || !reflect.DeepEqual(leftAs(undo), want) {
		t.Fatalf("%q %q %v, want %q", commandLines(undo.Tasks), leftAs(undo), err, want)
	}
}

// A plugin that the plan added is not removed while a version that it installed may be in use, as removing it takes its
// versions with it.
func TestAPluginThatHoldsAVersionInUseStaysAdded(t *testing.T) {
	world := nodeWorld()
	world.adds("java")
	world.installs("java", "21.0.8")
	world.uninstalls("java", "21.0.8")
	world.removes("java")
	world.runner.OnDynamic("use --global java@21.0.8", func() core.ProcessOutput {
		world.setCurrent("java", "21.0.8")
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	run := applied(t, model, state.PlanEntry{Sdk: "java", Version: "21.0.8", Scope: core.UseScopeGlobal})
	world.failLists(true)
	undo, err := model.UndoPlanRun(context.Background(), run)
	want := []string{
		"vfox use --global java@21.0.8: it could not be checked [unread]",
		"vfox install --yes java@21.0.8: it is still in use [inUse]",
		"vfox add java: it is still in use [inUse]",
	}
	if err != nil || len(undo.Tasks) != 0 || !reflect.DeepEqual(leftAs(undo), want) {
		t.Fatalf("%q %q %v, want %q", commandLines(undo.Tasks), leftAs(undo), err, want)
	}
}

// The installation waits for the use of its version that is still to run: it is for the undo that takes the use back, after it.
func TestAVersionIsNotUninstalledWhileAUseOfItIsStillToRun(t *testing.T) {
	world := installingNodeWorld()
	hold := make(chan struct{})
	world.runner.OnDynamic("use --global nodejs@24.11.1", func() core.ProcessOutput {
		<-hold
		world.setCurrent("nodejs", "24.11.1")
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	release := releaseAtEnd(t, hold)
	run, err := model.ApplyPlan(model.PlanFor([]state.PlanEntry{nodeGlobally("24.11.1")}))
	if err != nil || len(run.Tasks) != 2 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks[0])
	waitFor(t, "the use to run", func() bool { return run.Tasks[1].Status() == state.TaskRunning })
	early, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(early.Tasks)+len(early.Undone)+len(early.Skipped) != 0 || run.TakenBack() {
		t.Fatalf("%q %+v %v", commandLines(early.Tasks), early, err)
	}
	release()
	finished(t, run.Tasks[1])
	undo, err := model.UndoPlanRun(context.Background(), run)
	want := []string{"vfox use --global nodejs@22.21.0", uninstallNode}
	if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), want) || len(undo.Skipped) != 0 || !run.TakenBack() {
		t.Fatalf("%q %q %v, want %q", commandLines(undo.Tasks), leftAs(undo), err, want)
	}
	finished(t, undo.Tasks...)
	if versions, _ := world.versions("nodejs"); !reflect.DeepEqual(versions, []string{"22.21.0", "20.19.0"}) {
		t.Errorf("%v", versions)
	}
}

// A use that an earlier undo could not take back still points at the version at a later one, which leaves it installed.
func TestWhatAnEarlierUndoCouldNotTakeBackKeepsTheVersionForALaterOne(t *testing.T) {
	world := installingNodeWorld()
	hold := make(chan struct{})
	world.runner.OnDirectory("use --project nodejs@24.11.1", func(folder string) core.ProcessOutput {
		<-hold
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte("[tools]\nnodejs = \"24.11.1\"\n"), 0o600); err != nil {
			return core.ProcessOutput{ExitCode: 1, Stderr: err.Error()}
		}
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	folder := listedProject(t, model, "")
	awaitPlan(t, model, folder)
	release := releaseAtEnd(t, hold)
	run, err := model.ApplyPlan(model.PlanFor([]state.PlanEntry{nodeGlobally("24.11.1"), nodeIn(folder, "24.11.1")}))
	if err != nil || len(run.Tasks) != 3 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks[0], run.Tasks[1])
	waitFor(t, "the use in the project to run", func() bool { return run.Tasks[2].Status() == state.TaskRunning })
	world.failLists(true)
	first, err := model.UndoPlanRun(context.Background(), run)
	want := []string{useNodeGlobally + ": it could not be checked [unread]", stillInUse}
	if err != nil || len(first.Tasks) != 0 || !reflect.DeepEqual(leftAs(first), want) {
		t.Fatalf("%q %q %v, want %q", commandLines(first.Tasks), leftAs(first), err, want)
	}
	world.failLists(false)
	release()
	finished(t, run.Tasks[2])
	second, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(second.Tasks), []string{"vfox unuse --project nodejs"}) || len(second.Skipped) != 0 || !run.TakenBack() {
		t.Fatalf("%q %q %v", commandLines(second.Tasks), leftAs(second), err)
	}
}

// holdQueue puts a task at the head of the queue that runs until the returned function is called, so that what is queued after
// it waits. The function is called when the test ends where the test did not.
func holdQueue(t *testing.T, world *planWorld, model *state.EnvModel) (release func()) {
	t.Helper()
	hold := make(chan struct{})
	world.runner.OnDynamic("install --yes nodejs@23.0.0", func() core.ProcessOutput {
		<-hold
		return core.ProcessOutput{}
	})
	command, err := model.Cli.Install("nodejs", "23.0.0")
	if err != nil {
		t.Fatal(err)
	}
	release = releaseAtEnd(t, hold)
	task := model.Run(command)
	waitFor(t, "the task that holds the queue to run", func() bool { return task.Status() == state.TaskRunning })
	return release
}

// Two plans are taken back one after the other, the first of them while the use that takes back the second still waits: what that
// use is to write is what the use of the first set, so that the first is put back behind it, and not left as changed since.
func TestTheUndoOfAUseGoesBehindTheOneThatWritesWhatThePlanSet(t *testing.T) {
	for _, c := range []struct {
		name, want string
		scope      core.UseScope
	}{
		{"globally", "vfox use --global nodejs@22.21.0", core.UseScopeGlobal},
		{"in a project", "vfox use --project nodejs@22.21.0", core.UseScopeProject},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := threeNodeWorld()
			world.usesNodeGlobally(nodeNames)
			world.runner.PlayProjectUse("nodejs", nodeNames)
			model := planModel(t, world.runner)
			folder := listedProject(t, model, "[tools]\nnodejs = \"22.21.0\"\n")
			awaitPlan(t, model, folder)
			entry := func(version string) state.PlanEntry {
				if c.scope == core.UseScopeProject {
					return nodeIn(folder, version)
				}
				return nodeGlobally(version)
			}
			first := applied(t, model, entry("24.11.1"))
			// The second plan is made of what the first left.
			awaitPlan(t, model, folder)
			second := applied(t, model, entry("20.19.0"))
			release := holdQueue(t, world, model)
			back, err := model.UndoPlanRun(context.Background(), second)
			if err != nil || !reflect.DeepEqual(commandLines(back.Tasks), []string{strings.Replace(c.want, "22.21.0", "24.11.1", 1)}) {
				t.Fatalf("%q %q %v", commandLines(back.Tasks), leftAs(back), err)
			}
			undo, err := model.UndoPlanRun(context.Background(), first)
			if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), []string{c.want}) || len(undo.Skipped) != 0 {
				t.Fatalf("%q %q %v, want %q", commandLines(undo.Tasks), leftAs(undo), err, c.want)
			}
			release()
			finished(t, back.Tasks...)
			finished(t, undo.Tasks...)
			got := askedOf(t, folder)["nodejs"]
			if c.scope == core.UseScopeGlobal {
				sdks, err := model.Cli.InstalledSdks()
				if err != nil {
					t.Fatal(err)
				}
				got = sdks[0].Current
			}
			if got != "22.21.0" {
				t.Errorf("what was there before both plans is %q", got)
			}
		})
	}
}

// Of the uses that wait, the last one says what is there once they have run.
func TestTheLastUseThatWaitsIsWhatTheUndoOfAPlanComparesWith(t *testing.T) {
	for _, c := range []struct {
		name   string
		queued []string
		tasks  []string
		left   []string
	}{
		{"what the plan set last", []string{"20.19.0", "24.11.1"}, []string{"vfox use --global nodejs@22.21.0", uninstallNode}, nil},
		{"something else last", []string{"24.11.1", "20.19.0"}, []string{uninstallNode}, []string{useNodeGlobally + ": it was changed since [changed]"}},
		{"a part of the version last", []string{"24"}, nil, []string{useNodeGlobally + ": it was changed since [changed]", stillInUse}},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingNodeWorld()
			model := planModel(t, world.runner)
			run := applied(t, model, nodeGlobally("24.11.1"))
			release := holdQueue(t, world, model)
			var queued []*state.VfoxTask
			for _, version := range c.queued {
				command, err := model.Cli.Use("nodejs", version, core.UseScopeGlobal, "")
				if err != nil {
					t.Fatal(err)
				}
				queued = append(queued, model.Run(command))
			}
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), c.tasks) || !reflect.DeepEqual(leftAs(undo), c.left) {
				t.Fatalf("%q %q %v, want %q %q", commandLines(undo.Tasks), leftAs(undo), err, c.tasks, c.left)
			}
			release()
			finished(t, queued...)
			finished(t, undo.Tasks...)
		})
	}
}
