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
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// threeNodeWorld is a vfox with Node.js 24.11.1, 22.21.0 and 20.19.0, the second of them in effect.
func threeNodeWorld() *planWorld {
	return newPlanWorld(planSdk{name: "nodejs", versions: []string{"24.11.1", "22.21.0", "20.19.0"}, current: "22.21.0"})
}

// usesNodeGlobally plays `vfox use --global nodejs` for each name, which puts written in effect, and `vfox unuse --global nodejs`.
func (w *planWorld) usesNodeGlobally(written map[string]string) {
	for name, version := range written {
		w.runner.OnDynamic("use --global nodejs@"+name, func() core.ProcessOutput {
			w.setCurrent("nodejs", version)
			return core.ProcessOutput{}
		})
	}
	w.runner.OnDynamic("unuse --global nodejs", func() core.ProcessOutput {
		w.setCurrent("nodejs", "")
		return core.ProcessOutput{}
	})
}

var nodeNames = map[string]string{"24.11.1": "24.11.1", "22.21.0": "22.21.0", "20.19.0": "20.19.0", "20": "20.19.0"}

// applied applies the entries and waits for the tasks to end.
func applied(t *testing.T, model *state.EnvModel, entries ...state.PlanEntry) *state.PlanRun {
	t.Helper()
	run, err := model.ApplyPlan(model.PlanFor(entries))
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	return run
}

func nodeGlobally(version string) state.PlanEntry {
	return state.PlanEntry{Sdk: "nodejs", Version: version, Scope: core.UseScopeGlobal}
}

func nodeIn(folder, version string) state.PlanEntry {
	return state.PlanEntry{Sdk: "nodejs", Version: version, Scope: core.UseScopeProject, Project: folder}
}

// wantSkipped checks that the undo dealt with its one task without running anything, for the reason, which it says in words, or
// that it says nothing where there is none.
func wantSkipped(t *testing.T, undo state.PlanUndo, reason state.UndoReason) {
	t.Helper()
	if reason == "" {
		if len(undo.Skipped) != 0 {
			t.Errorf("nothing was changed over, and the undo leaves %+v", undo.Skipped)
		}
		return
	}
	said := map[state.UndoReason]string{state.UndoChanged: "it was changed since", state.UndoUnread: "it could not be checked"}[reason]
	if len(undo.Skipped) != 1 || undo.Skipped[0].Reason != reason || undo.Skipped[0].Message() != said {
		t.Errorf("what was not taken back is left, with why (%s): %+v", reason, undo.Skipped)
	}
}

// A use is taken back only where what it set is still there: what was set since, by hand or by another use, is not written over
// with what was there before the plan.
func TestTheUndoOfAGlobalUseDoesNotWriteOverWhatCameAfterIt(t *testing.T) {
	restore := []string{"vfox use --global nodejs@22.21.0"}
	for _, c := range []struct {
		name, typed string
		since       func(w *planWorld)
		restores    []string
		left        state.UndoReason
	}{
		{"nothing since", "24.11.1", nil, restore, ""},
		// What the plan set is what vfox put in effect for the name, not the name.
		{"a name that vfox resolves", "20", nil, restore, ""},
		{"another version was used", "24.11.1", func(w *planWorld) { w.setCurrent("nodejs", "20.19.0") }, nil, state.UndoChanged},
		{"it was unused", "24.11.1", func(w *planWorld) { w.setCurrent("nodejs", "") }, nil, state.UndoChanged},
		{"what was there before is there again", "24.11.1", func(w *planWorld) { w.setCurrent("nodejs", "22.21.0") }, nil, ""},
		{"what is in effect cannot be read", "24.11.1", func(w *planWorld) { w.failLists(true) }, nil, state.UndoUnread},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := threeNodeWorld()
			world.usesNodeGlobally(nodeNames)
			model := planModel(t, world.runner)
			run := applied(t, model, nodeGlobally(c.typed))
			if c.since != nil {
				c.since(world)
			}
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), c.restores) {
				t.Fatalf("%q %+v %v, want %q", commandLines(undo.Tasks), undo.Skipped, err, c.restores)
			}
			wantSkipped(t, undo, c.left)
			if !slices.Contains(undo.Undone, run.Tasks[len(run.Tasks)-1]) || !run.TakenBack() {
				t.Errorf("the use is dealt with all the same: %+v", undo.Undone)
			}
			finished(t, undo.Tasks...)
			if calls := world.runner.Calls("use --global"); len(calls) != 1+len(c.restores) {
				t.Errorf("%+v", calls)
			}
		})
	}
}

func TestTheUndoOfAProjectUseDoesNotWriteOverWhatCameAfterIt(t *testing.T) {
	const before = "[tools]\nnodejs = \"22.21.0\"\n"
	restore := []string{"vfox use --project nodejs@22.21.0"}
	write := func(content string) func(t *testing.T, folder string) {
		return func(t *testing.T, folder string) {
			if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name, typed string
		since       func(t *testing.T, folder string)
		restores    []string
		left        state.UndoReason
		asks        string
	}{
		{"nothing since", "24.11.1", nil, restore, "", "22.21.0"},
		{"a name that vfox resolves", "20", nil, restore, "", "22.21.0"},
		{"the file was edited", "24.11.1", write("[tools]\nnodejs = \"20.19.0\"\n"), nil, state.UndoChanged, "20.19.0"},
		{"the plugin was taken out of the file", "24.11.1", write("[tools]\n"), nil, state.UndoChanged, ""},
		{"what was there before is there again", "24.11.1", write(before), nil, "", "22.21.0"},
		{"the file cannot be read", "24.11.1", write("[tools\n"), nil, state.UndoUnread, "-"},
		{"the folder is gone", "24.11.1", func(t *testing.T, folder string) {
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
		}, nil, state.UndoUnread, "-"},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := threeNodeWorld()
			world.runner.PlayProjectUse("nodejs", nodeNames)
			model := planModel(t, world.runner)
			folder := listedProject(t, model, before)
			awaitPlan(t, model, folder)
			run := applied(t, model, nodeIn(folder, c.typed))
			if c.since != nil {
				c.since(t, folder)
			}
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), c.restores) {
				t.Fatalf("%q %+v %v, want %q", commandLines(undo.Tasks), undo.Skipped, err, c.restores)
			}
			wantSkipped(t, undo, c.left)
			finished(t, undo.Tasks...)
			if c.asks != "-" {
				if got := askedOf(t, folder)["nodejs"]; got != c.asks {
					t.Errorf("the project asks for %q after the undo, want %q", got, c.asks)
				}
			}
		})
	}
}

// Two entries of a plan may set the same thing, one after the other. What was there before both is put back once, where what the
// last of them set is still there, and neither is reported as changed by the other.
func TestTheUsesOfAPlanThatSetTheSameThingAreTakenBackByOneCommand(t *testing.T) {
	world := threeNodeWorld()
	world.usesNodeGlobally(nodeNames)
	world.runner.PlayProjectUse("nodejs", nodeNames)
	model := planModel(t, world.runner)
	folder := listedProject(t, model, "")
	awaitPlan(t, model, folder)
	run := applied(t, model, nodeGlobally("24.11.1"), nodeGlobally("20.19.0"), nodeIn(folder, "24.11.1"), nodeIn(folder, "20.19.0"))
	if len(run.Tasks) != 4 {
		t.Fatalf("%q", commandLines(run.Tasks))
	}
	undo, err := model.UndoPlanRun(context.Background(), run)
	want := []string{"vfox unuse --project nodejs", "vfox use --global nodejs@22.21.0"}
	if err != nil || len(undo.Skipped) != 0 || !reflect.DeepEqual(commandLines(undo.Tasks), want) {
		t.Fatalf("%q %+v %v, want %q", commandLines(undo.Tasks), undo.Skipped, err, want)
	}
	if !reflect.DeepEqual(undo.Undone, run.Tasks) || !run.TakenBack() {
		t.Errorf("%+v", undo.Undone)
	}
}

// A use of the plan that failed set nothing, so that what is there is what the one before it set.
func TestAFailedUseOfAPlanIsNotWhatItsTargetIsComparedWith(t *testing.T) {
	world := threeNodeWorld()
	world.usesNodeGlobally(nodeNames)
	world.runner.On("use --global nodejs@20.19.0", core.ProcessOutput{ExitCode: 1, Stderr: "no\n"})
	model := planModel(t, world.runner)
	run := applied(t, model, nodeGlobally("24.11.1"), nodeGlobally("20.19.0"))
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(undo.Skipped) != 0 || !reflect.DeepEqual(commandLines(undo.Tasks), []string{"vfox use --global nodejs@22.21.0"}) {
		t.Fatalf("%q %+v %v", commandLines(undo.Tasks), undo.Skipped, err)
	}
}

// The uses that set the same thing are taken back together, once none of them is still to run.
func TestTheUsesOfAPlanWaitForTheOnesThatStillRunToBeTakenBack(t *testing.T) {
	world := threeNodeWorld()
	world.usesNodeGlobally(nodeNames)
	hold := make(chan struct{})
	world.runner.OnDynamic("use --global nodejs@20.19.0", func() core.ProcessOutput {
		<-hold
		world.setCurrent("nodejs", "20.19.0")
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	release := releaseAtEnd(t, hold)
	run, err := model.ApplyPlan(model.PlanFor([]state.PlanEntry{nodeGlobally("24.11.1"), nodeGlobally("20.19.0")}))
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks[0])
	waitFor(t, "the second use to run", func() bool { return run.Tasks[1].Status() == state.TaskRunning })
	early, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(early.Tasks)+len(early.Undone)+len(early.Skipped) != 0 || run.TakenBack() {
		t.Fatalf("nothing is for this undo: %+v %v", early, err)
	}
	release()
	finished(t, run.Tasks[1])
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), []string{"vfox use --global nodejs@22.21.0"}) || len(undo.Undone) != 2 {
		t.Fatalf("%q %+v %v", commandLines(undo.Tasks), undo, err)
	}
}

// releaseAtEnd lets go of what is held by hold, once, when the test ends where the test did not.
func releaseAtEnd(t *testing.T, hold chan struct{}) func() {
	t.Helper()
	released := false
	release := func() {
		if !released {
			released = true
			close(hold)
		}
	}
	t.Cleanup(release)
	return release
}

// A use that is still to run sets what is there after the plan did, whatever it reads as now.
func TestTheUndoOfAUseIsNotMadeOverOneThatIsStillToRun(t *testing.T) {
	world := threeNodeWorld()
	world.usesNodeGlobally(nodeNames)
	hold := make(chan struct{})
	world.runner.OnDynamic("use --global nodejs@20.19.0", func() core.ProcessOutput {
		<-hold
		world.setCurrent("nodejs", "20.19.0")
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	release := releaseAtEnd(t, hold)
	run := applied(t, model, nodeGlobally("24.11.1"))
	command, err := model.Cli.Use("nodejs", "20.19.0", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	later := model.Run(command)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(undo.Tasks) != 0 {
		t.Fatalf("%q %v", commandLines(undo.Tasks), err)
	}
	wantSkipped(t, undo, state.UndoChanged)
	release()
	finished(t, later)
}

func TestAnUndoThatIsCancelledBeforeItReadsWhatIsThereTakesNothingBack(t *testing.T) {
	world := threeNodeWorld()
	world.usesNodeGlobally(nodeNames)
	model := planModel(t, world.runner)
	run := applied(t, model, nodeGlobally("24.11.1"))
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	undo, err := model.UndoPlanRun(cancelled, run)
	if !errors.Is(err, context.Canceled) || len(undo.Tasks)+len(undo.Undone)+len(undo.Skipped) != 0 || run.TakenBack() {
		t.Fatalf("%+v %v", undo, err)
	}
	undo, err = model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), []string{"vfox use --global nodejs@22.21.0"}) {
		t.Errorf("the next undo takes it back: %q %v", commandLines(undo.Tasks), err)
	}
}

// Undo pressed twice reads what is there once at a time, and the second finds the run dealt with.
func TestTwoUndosAtOnceTakeARunBackOnce(t *testing.T) {
	world := threeNodeWorld()
	world.usesNodeGlobally(nodeNames)
	model := planModel(t, world.runner)
	run := applied(t, model, nodeGlobally("24.11.1"))
	release := world.holdLists(t)
	reads := len(world.runner.Calls("list"))
	queued := make(chan []*state.VfoxTask, 2)
	for range 2 {
		go func() {
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil {
				t.Error(err)
			}
			queued <- undo.Tasks
		}()
	}
	waitFor(t, "an undo to read what is there", func() bool { return len(world.runner.Calls("list")) > reads })
	release()
	if count := len(<-queued) + len(<-queued); count != 1 {
		t.Errorf("%d tasks take the run back", count)
	}
}

// A change of a project that is queued and has not run yet writes its file, whatever it says now, so that the undo of a change of a
// group leaves the project to it.
func TestTheUndoOfAGroupUseLeavesAProjectThatAUseIsStillToWrite(t *testing.T) {
	hold := make(chan struct{})
	runner := playsNodeProjects(projectRunner()).OnDirectory("use --project nodejs@24.11.1", func(string) core.ProcessOutput {
		<-hold
		return core.ProcessOutput{}
	})
	model, _ := groupModelOn(t, runner)
	release := releaseAtEnd(t, hold)
	if err := model.CreateGroup("g"); err != nil {
		t.Fatal(err)
	}
	folder := listedProject(t, model, "[tools]\nnodejs = \"16.20.2\"\n")
	if _, err := model.AddToGroup("g", folder); err != nil {
		t.Fatal(err)
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "22.21.0")
	if err != nil || len(use.Tasks) != 1 {
		t.Fatalf("%v %+v", err, use)
	}
	finished(t, use.Tasks...)
	command, err := model.Cli.Use("nodejs", "24.11.1", core.UseScopeProject, folder)
	if err != nil {
		t.Fatal(err)
	}
	later := model.Run(command)
	tasks, err := model.UndoGroupUse(context.Background(), use)
	var changed *state.UndoChangedError
	if len(tasks) != 0 || !errors.As(err, &changed) || !reflect.DeepEqual(changed.Folders, []string{folder}) {
		t.Errorf("%q %v", commandLines(tasks), err)
	}
	release()
	finished(t, later)
}
