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
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// A global version that is not installed is what a use replaces, and the plan shows it by its name. It is not put back as nothing,
// which would unuse what the computer has set, and the undo says that it cannot write it back. Also where the plan asks for it
// itself.
func TestAGlobalVersionThatIsNotInstalledIsWhatAUseReplaces(t *testing.T) {
	input := planInput()
	input.Installed = []core.InstalledSdk{{Name: "nodejs", Versions: []string{"22.21.0"}, Missing: "20.19.0"}}
	for _, version := range []string{"22.21.0", "20.19.0"} {
		plan := state.ComputePlan(input, []state.PlanEntry{{Sdk: "nodejs", Version: version, Scope: core.UseScopeGlobal}})
		if len(plan.Uses) != 1 || plan.Uses[0].Was != "20.19.0" || !plan.Uses[0].WasKnown || plan.Uses[0].Same {
			t.Errorf("%s: %+v", version, plan.Uses)
		}
	}
}

// The undo of a use over a global version that is not installed leaves the version alone, and says so: nothing is unused.
func TestTheUndoOfAUseOverAGlobalVersionThatIsNotInstalledTakesNothingAway(t *testing.T) {
	world := newPlanWorld(planSdk{name: "nodejs", versions: []string{"22.21.0"}, current: "22.21.0"})
	world.runner.OnDirectory("current", func(string) core.ProcessOutput {
		return core.ProcessOutput{Stdout: "nodejs -> N/A (20.19.0 in global scope, not installed)\n"}
	})
	model := planModel(t, world.runner)
	awaitPlan(t, model)
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "22.21.0", Scope: core.UseScopeGlobal}})
	if len(plan.Uses) != 1 || plan.Uses[0].Was != "20.19.0" {
		t.Fatalf("%+v", plan.Uses)
	}
	run, err := model.ApplyPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if len(undo.Tasks) != 0 || len(undo.Skipped) != 1 || undo.Skipped[0].Reason != state.UndoUnwritable {
		t.Fatalf("%q %+v", commandLines(undo.Tasks), undo.Skipped)
	}
}

// A use that is in effect already changes no environment, so the variables of its SDK are not listed for it. The variables are
// listed for the use that changes them, even where another use of the same SDK changes nothing.
func TestAUseThatIsInEffectAlreadyChangesNoEnvironment(t *testing.T) {
	input := planInput()
	input.Installed = append(input.Installed, core.InstalledSdk{Name: "java", Versions: []string{"21.0.8"}, Current: "21.0.8", HasCurrent: true})
	plan := state.ComputePlan(input, []state.PlanEntry{{Sdk: "java", Version: "21.0.8", Scope: core.UseScopeGlobal}})
	if len(plan.Uses) != 1 || !plan.Uses[0].Same || len(plan.Env) != 0 {
		t.Fatalf("%+v %+v", plan.Uses, plan.Env)
	}
	plan = state.ComputePlan(input, []state.PlanEntry{
		{Sdk: "nodejs", Version: "22.21.0", Scope: core.UseScopeGlobal},
		{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeProject, Project: "/work/app"},
	})
	var variables []string
	for _, e := range plan.Env {
		if e.Sdk == "nodejs" {
			variables = append(variables, e.Variable)
		}
	}
	if !plan.Uses[0].Same || plan.Uses[1].Same || !reflect.DeepEqual(variables, []string{"PATH"}) {
		t.Fatalf("%+v %v", plan.Uses, variables)
	}
}

// What a use replaces is read again before it runs, under the locks: a change of the global version after the plan was made
// is what the undo puts back, not the version that the plan read.
func TestTheUndoOfAUseTakesBackWhatWasInEffectWhenItRan(t *testing.T) {
	world := newPlanWorld(planSdk{name: "nodejs", versions: []string{"20.19.0", "22.21.0", "24.11.1"}, current: "22.21.0"})
	model := planModel(t, world.runner)
	awaitPlan(t, model)
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeGlobal}})
	if len(plan.Uses) != 1 || plan.Uses[0].Was != "22.21.0" {
		t.Fatalf("%+v", plan.Uses)
	}
	// A terminal sets another global version after the plan was made, and before the use runs.
	world.setCurrent("nodejs", "20.19.0")
	run, err := model.ApplyPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if want := []string{"vfox use --global nodejs@20.19.0"}; err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), want) {
		t.Fatalf("%q %v %+v", commandLines(undo.Tasks), err, undo.Skipped)
	}
}

// askingNodeIn is the runner of a plan of Node.js in folder, where the project asks for 22.21.0 as vfox says of it when it is
// installed (see playsNodeProjects), and where a use in the folder writes the project file as vfox does.
func askingNodeIn(folder string) *testsupport.FakeProcessRunner {
	return playsNodeProjects(projectRunner()).OnRun("current --json", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		if options.WorkingDirectory != folder {
			return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
		}
		return core.ProcessOutput{Stdout: `{"sdks":[{"sdk":"nodejs","required":"22.21.0","scope":"project","installed":true,"active":"22.21.0"}]}`}, nil
	})
}

// rewriteIn writes content to the file name of folder, as a terminal or a person does after a plan was made.
func rewriteIn(t *testing.T, folder, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The undo of a use in a project puts back what the project file asked for as the use found it before it ran, not as the plan read
// it: a terminal may have changed it since the plan was made.
func TestTheUndoOfAProjectUseWritesBackWhatTheProjectFileAskedForBeforeItRan(t *testing.T) {
	folder := projectFolder(t, "[tools]\nnodejs = \"22.21.0\"\n")
	model := planModel(t, askingNodeIn(folder))
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	plan := model.PlanFor([]state.PlanEntry{nodeIn(folder, "24.11.1")})
	if len(plan.Uses) != 1 || plan.Uses[0].Was != "22.21.0" {
		t.Fatalf("%+v", plan.Uses)
	}
	rewriteIn(t, folder, ".vfox.toml", "[tools]\nnodejs = \"16.20.2\"\n")
	run, err := model.ApplyPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if want := []string{"vfox use --project nodejs@16.20.2"}; err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), want) {
		t.Fatalf("%q %v %+v", commandLines(undo.Tasks), err, undo.Skipped)
	}
	finished(t, undo.Tasks...)
}

// A folder whose only version file is a .tool-versions is read as vfox reads it before the use runs: the undo puts back the version
// that the .tool-versions asked for then, which the use replaces as it writes the project file.
func TestTheUndoOfAProjectUseWithOnlyAToolVersionsWritesBackWhatItAskedForBeforeItRan(t *testing.T) {
	folder := projectFolder(t, "")
	model := planModel(t, askingNodeIn(folder))
	rewriteIn(t, folder, ".tool-versions", "nodejs 22.21.0\n")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	plan := model.PlanFor([]state.PlanEntry{nodeIn(folder, "24.11.1")})
	if len(plan.Uses) != 1 || plan.Uses[0].Was != "22.21.0" {
		t.Fatalf("%+v", plan.Uses)
	}
	rewriteIn(t, folder, ".tool-versions", "nodejs 16.20.2\n")
	run, err := model.ApplyPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if want := []string{"vfox use --project nodejs@16.20.2"}; err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), want) || len(undo.Skipped) != 0 {
		t.Fatalf("%q %v %+v", commandLines(undo.Tasks), err, undo.Skipped)
	}
	finished(t, undo.Tasks...)
}

// What a project asks for is put back as it stands only where it is the name of an installed version, as a plan of it is (see
// ProjectTool.comesBack). A .tool-versions that a terminal changed to a part of a name before the use ran asks for 22, which vfox
// writes as 22.21.0 and so pins: the undo does not write it back, and says why.
func TestTheUndoOfAProjectUseDoesNotWriteBackAPartVersionThatWasThereBeforeItRan(t *testing.T) {
	folder := projectFolder(t, "")
	model := planModel(t, askingNodeIn(folder))
	rewriteIn(t, folder, ".tool-versions", "nodejs 22.21.0\n")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	plan := model.PlanFor([]state.PlanEntry{nodeIn(folder, "24.11.1")})
	if len(plan.Uses) != 1 || plan.Uses[0].Was != "22.21.0" || plan.Uses[0].Same {
		t.Fatalf("%+v", plan.Uses)
	}
	rewriteIn(t, folder, ".tool-versions", "nodejs 22\n")
	run, err := model.ApplyPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, undo.Tasks...)
	if len(undo.Tasks) != 0 || len(undo.Skipped) != 1 || undo.Skipped[0].Reason != state.UndoUnwritable {
		t.Fatalf("writes %q, skipped %+v", commandLines(undo.Tasks), undo.Skipped)
	}
}

// A project file that could not be read before the use ran is said to be one that cannot be parsed, not one that vfox cannot be
// asked about: the reason of the undo carries what the read said.
func TestTheUndoSaysWhyAProjectFileThatCannotBeReadBeforeTheUseIsNotPutBack(t *testing.T) {
	folder := projectFolder(t, "[tools]\nnodejs = \"22.21.0\"\n")
	model := planModel(t, askingNodeIn(folder))
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	awaitPlan(t, model, folder)
	plan := model.PlanFor([]state.PlanEntry{nodeIn(folder, "24.11.1")})
	rewriteIn(t, folder, ".vfox.toml", "[tools\n")
	run, err := model.ApplyPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, undo.Tasks...)
	if len(undo.Tasks) != 0 || len(undo.Skipped) != 1 || undo.Skipped[0].Reason != state.UndoUnknown {
		t.Fatalf("writes %q, skipped %+v", commandLines(undo.Tasks), undo.Skipped)
	}
	if skip := undo.Skipped[0]; skip.Err == nil || !strings.Contains(skip.Message(), ".vfox.toml") {
		t.Errorf("the reason does not say what could not be read: %q (%v)", skip.Message(), skip.Err)
	}
}

// A use in a project whose queueing fails still has nothing read before it started: the value that it would take away is not known,
// so the undo of it does not take a value as known that was never read.
func TestAProjectUseThatCannotBeQueuedAgainHasNoTakenValueKnownToItsUndo(t *testing.T) {
	folder := projectFolder(t, "[tools]\nnodejs = \"22.21.0\"\n")
	model := planModel(t, askingNodeIn(folder))
	command, err := model.Cli.Use("nodejs", "24.11.1", core.UseScopeProject, folder)
	if err != nil {
		t.Fatal(err)
	}
	task := model.Tasks.EnqueueWithRemake(command, nil, func() (vfox.VfoxCommand, func(), error) {
		return vfox.VfoxCommand{}, nil, errors.New("the command cannot be made again")
	})
	finished(t, task)
	retry := model.Tasks.Retry(task)
	finished(t, retry)
	value, ready, known := retry.Taken()
	if retry == task || retry.Status() != state.TaskFailed || !ready || known || value != (state.TakenValue{}) {
		t.Errorf("status %v, taken %+v ready %v known %v", retry.Status(), value, ready, known)
	}
}
