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
	"github.com/version-fox/vfox-plus/mygo/state"
)

// toolVersionsProject is a listed folder without a project file of vfox, whose .tool-versions says content.
func toolVersionsProject(t *testing.T, model *state.EnvModel, content string) string {
	t.Helper()
	folder := projectFolder(t, "")
	if err := os.WriteFile(filepath.Join(folder, ".tool-versions"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	return folder
}

// askedOf is what the project file of folder asks for of each plugin, by its name, or nil where the folder has none.
func askedOf(t *testing.T, folder string) map[string]string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(folder, vfox.ProjectFile)) //nolint:gosec // A folder of a test.
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	requirements, err := vfox.ParseProjectFile(vfox.ProjectFile, content)
	if err != nil {
		t.Fatal(err)
	}
	asked := map[string]string{}
	for _, one := range requirements {
		asked[one.Sdk] = one.Version
	}
	return asked
}

// A folder without a project file asks for its versions in its .tool-versions, which vfox turns into a .vfox.toml as it writes a
// version there and reads no more, so that taking the plugin out of that file would lose what was asked for. The undo of a use in a
// group puts it back where a use writes it as it stands, which is the name of an installed version; where it would not, the project
// is left as it is and said to be one whose version cannot be written back, and not one that was not read, and is never unused. A version of another version file, such as .nvmrc, which no use
// writes, is in effect again once the plugin is taken out, as before.
func TestTheUndoOfAGroupUsePutsBackWhatAToolVersionsAskedFor(t *testing.T) {
	// The folder whose version vfox reads from a version file that no use writes.
	other := projectFolder(t, "")
	runner := playsNodeProjects(projectRunner()).OnRun("current --json", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		if options.WorkingDirectory != other {
			return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
		}
		return core.ProcessOutput{Stdout: `{"sdks":[{"sdk":"nodejs","required":"22.21.0","scope":"project","installed":true,"active":"22.21.0"}]}`}, nil
	})
	model, store := groupModelOn(t, runner)
	if _, err := model.Projects.Add(other); err != nil {
		t.Fatal(err)
	}
	folders := map[string]string{
		"written": toolVersionsProject(t, model, "maven 3.9.16\nnodejs 22.21.0 # as it is installed\n"),
		"part":    toolVersionsProject(t, model, "nodejs 22\n"),
		"alias":   toolVersionsProject(t, model, "nodejs lts\n"),
		"system":  toolVersionsProject(t, model, "nodejs system\n"),
		"ref":     toolVersionsProject(t, model, "nodejs ref:v22\n"),
		"missing": toolVersionsProject(t, model, "nodejs 20.19.0\n"),
		"glob":    toolVersionsProject(t, model, "nodejs 22.*\n"),
		"none":    toolVersionsProject(t, model, "maven 3.9.16\n"),
		"other":   other,
	}
	if err := model.CreateGroup("g"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"written", "part", "alias", "system", "ref", "missing", "glob", "none", "other"} {
		if _, err := model.AddToGroup("g", folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "24.11.1")
	if err != nil || len(use.Tasks) != len(folders) {
		t.Fatalf("%v %+v", err, use)
	}
	unwritable := []string{"part", "alias", "system", "ref", "missing"}
	want := map[string]state.GroupBefore{
		folders["written"]: {Version: "22.21.0", Known: true},
		// No command carries it, so that the undo names it instead.
		folders["glob"]:  {Version: "22.*", Known: true},
		folders["none"]:  {Known: true},
		folders["other"]: {Known: true},
	}
	for _, name := range unwritable {
		want[folders[name]] = state.GroupBefore{Unwritable: true}
	}
	if !reflect.DeepEqual(use.Before, want) {
		t.Errorf("what the projects asked for before: %+v, want %+v", use.Before, want)
	}
	for _, task := range use.Tasks {
		<-task.Done()
		if task.Status() != state.TaskSucceeded {
			t.Fatalf("%q ended as %v", task.Command.CommandLine(), task.Status())
		}
	}

	tasks, err := model.UndoGroupUse(context.Background(), use)
	var notWritten *state.UndoUnwritableError
	var wantUnwritable []string
	for _, name := range unwritable {
		wantUnwritable = append(wantUnwritable, folders[name])
	}
	if !errors.Is(err, state.ErrUndoUnwritable) || !errors.As(err, &notWritten) || !reflect.DeepEqual(notWritten.Folders, wantUnwritable) || !strings.Contains(err.Error(), folders["part"]) {
		t.Errorf("the projects that cannot be written back are named: %v, want %q", err, wantUnwritable)
	}
	if errors.Is(err, state.ErrUndoUnknown) {
		t.Errorf("all of them were read: %v", err)
	}
	var refused *state.UndoRefusedError
	var invalid *state.InvalidVersionError
	if !errors.As(err, &refused) || refused.Folder != folders["glob"] || !errors.As(err, &invalid) || invalid.Version != "22.*" {
		t.Errorf("the version that no command carries is named: %v", err)
	}
	if errors.Is(err, state.ErrUndoChanged) {
		t.Errorf("nothing was changed since: %v", err)
	}
	lines := map[string]string{}
	for _, task := range tasks {
		<-task.Done()
		lines[task.Command.WorkingDirectory] = task.Command.CommandLine()
	}
	wantLines := map[string]string{
		folders["written"]: "vfox use --project nodejs@22.21.0",
		folders["none"]:    "vfox unuse --project nodejs",
		folders["other"]:   "vfox unuse --project nodejs",
	}
	if !reflect.DeepEqual(lines, wantLines) || len(tasks) != len(wantLines) {
		t.Errorf("what is run to put them back: %q, want %q", lines, wantLines)
	}
	for name, asked := range map[string]map[string]string{
		"written": {"maven": "3.9.16", "nodejs": "22.21.0"},
		"part":    {"nodejs": "24.11.1"},
		"none":    {"maven": "3.9.16"},
	} {
		if got := askedOf(t, folders[name]); !reflect.DeepEqual(got, asked) {
			t.Errorf("the project file of %s asks for %v, want %v", name, got, asked)
		}
	}
	if got := remembered(store); got != "" {
		t.Errorf("the group remembers %q: it held none before the change", got)
	}
}

// vfox writes the version that it resolves a name to (`lts` as `22.21.0`), not the name, and the undo compares the file of a project
// with what vfox wrote there: a project that nothing changed since is put back, and one that was changed since is not, one that asks
// for the name by now among them.
func TestTheUndoOfAGroupUseOfANameComparesWithWhatVfoxWrote(t *testing.T) {
	runner := playsNodeProjects(projectRunner()).PlayProjectUse("nodejs", map[string]string{"lts": "22.21.0"})
	model, store := groupModelOn(t, runner)
	if err := model.CreateGroup("g"); err != nil {
		t.Fatal(err)
	}
	asked := listedProject(t, model, "[tools]\nnodejs = \"16.20.2\"\n")
	nothing := listedProject(t, model, "")
	edited := listedProject(t, model, "")
	for _, folder := range []string{asked, nothing, edited} {
		if _, err := model.AddToGroup("g", folder); err != nil {
			t.Fatal(err)
		}
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "lts")
	if err != nil || len(use.Tasks) != 3 {
		t.Fatalf("%v %+v", err, use)
	}
	for _, task := range use.Tasks {
		<-task.Done()
		if task.Wrote() != "22.21.0" {
			t.Errorf("what vfox wrote in %s: %q", task.Command.WorkingDirectory, task.Wrote())
		}
	}
	editProject(t, edited, "[tools]\nnodejs = \"lts\"\n")
	tasks, err := model.UndoGroupUse(context.Background(), use)
	var changed *state.UndoChangedError
	if !errors.As(err, &changed) || !reflect.DeepEqual(changed.Folders, []string{edited}) || errors.Is(err, state.ErrUndoUnknown) {
		t.Errorf("only the project that was changed since is left as it is: %v", err)
	}
	lines := map[string]string{}
	for _, task := range tasks {
		<-task.Done()
		lines[task.Command.WorkingDirectory] = task.Command.CommandLine()
	}
	want := map[string]string{asked: "vfox use --project nodejs@16.20.2", nothing: "vfox unuse --project nodejs"}
	if !reflect.DeepEqual(lines, want) || len(tasks) != len(want) {
		t.Errorf("what is run to put them back: %q, want %q", lines, want)
	}
	if got := remembered(store); got != "" {
		t.Errorf("the group remembers %q: it held none before the change", got)
	}
}

// In a folder without a project file, what its .tool-versions asks for is what a use of a plan replaces: the plan shows it and takes
// a use of it for no change, and its undo puts it back, or leaves the use and says that it cannot be written back where a use would
// not write it back, as it does for a version that no command carries, which vfox reads in a project file. It never takes the plugin
// out.
func TestTheUndoOfAPlanUsePutsBackWhatAToolVersionsAskedFor(t *testing.T) {
	world := nodeWorld()
	world.runner.PlayProjectUse("nodejs", map[string]string{"22.21.0": "22.21.0", "24.11.1": "24.11.1"})
	model := planModel(t, world.runner)
	written := toolVersionsProject(t, model, "nodejs 22.21.0\n")
	part := toolVersionsProject(t, model, "nodejs 22\n")
	same := toolVersionsProject(t, model, "nodejs 24.11.1\n")
	glob := listedProject(t, model, "[tools]\nnodejs = \"22.*\"\n")
	awaitPlan(t, model, written, part, same, glob)
	var entries []state.PlanEntry
	for _, folder := range []string{written, part, same, glob} {
		entries = append(entries, state.PlanEntry{Sdk: "nodejs", Version: "24.11.1", Scope: core.UseScopeProject, Project: folder})
	}
	plan := model.PlanFor(entries)
	if len(plan.Uses) != 4 || len(plan.Commands) != 3 {
		t.Fatalf("%+v", plan)
	}
	for i, want := range []struct {
		was  string
		same bool
	}{{"22.21.0", false}, {"22", false}, {"24.11.1", true}, {"22.*", false}} {
		if use := plan.Uses[i]; !use.WasKnown || use.Was != want.was || use.Same != want.same {
			t.Errorf("%s asked for %q: %+v", use.Project, want.was, use)
		}
	}
	run, err := model.ApplyPlan(plan)
	if err != nil || len(run.Tasks) != 3 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks...)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), []string{"vfox use --project nodejs@22.21.0"}) || undo.Tasks[0].Command.WorkingDirectory != written {
		t.Fatalf("what is run to put them back: %q %v", commandLines(undo.Tasks), err)
	}
	// The last task first, as the undo takes them back.
	var left []string
	for _, skip := range undo.Skipped {
		if skip.Reason != state.UndoUnwritable || skip.Message() != "the version used before can't be written back" {
			t.Errorf("why %s is left: %v %q", skip.Task.Command.WorkingDirectory, skip.Reason, skip.Message())
		}
		left = append(left, skip.Task.Command.WorkingDirectory)
	}
	if !reflect.DeepEqual(left, []string{glob, part}) {
		t.Errorf("the uses whose version before them cannot be written back are left: %q, want %q", left, []string{glob, part})
	}
	finished(t, undo.Tasks...)
	if calls := world.runner.Calls("unuse"); len(calls) != 0 {
		t.Errorf("%+v", calls)
	}
	if got := askedOf(t, written); got["nodejs"] != "22.21.0" {
		t.Errorf("the project file asks for %v after the undo", got)
	}
}

// A .tool-versions that names something that is no installed version, such as a partial version or an alias, does not put what
// it names in effect: vfox writes the installed version that the name stands for when it uses it, so the plan uses it even where
// the name that is asked for is the one that the file says. Only the name of an installed version is in effect already.
func TestThePlanUsesWhatAToolVersionsNamesWhereNoInstalledVersionIsCalledThat(t *testing.T) {
	world := nodeWorld()
	model := planModel(t, world.runner)
	names := []string{"22", "lts", "latest", "24.11.1"}
	var folders []string
	var entries []state.PlanEntry
	for _, name := range names {
		folder := toolVersionsProject(t, model, "nodejs "+name+"\n")
		folders = append(folders, folder)
		entries = append(entries, state.PlanEntry{Sdk: "nodejs", Version: name, Scope: core.UseScopeProject, Project: folder})
	}
	awaitPlan(t, model, folders...)
	plan := model.PlanFor(entries)
	if len(plan.Uses) != len(names) {
		t.Fatalf("%+v", plan)
	}
	var used []string
	for _, command := range plan.Commands {
		if command.Operation == vfox.OperationUse {
			used = append(used, command.Line)
		}
	}
	for i, name := range names {
		installed := name == "24.11.1"
		if use := plan.Uses[i]; use.Was != name || !use.WasKnown || use.Same != installed {
			t.Errorf("nodejs %s, of which an installed version has the name: %v: %+v", name, installed, use)
		}
	}
	want := []string{"vfox use --project nodejs@22", "vfox use --project nodejs@lts", "vfox use --project nodejs@latest"}
	if !reflect.DeepEqual(used, want) {
		t.Errorf("what is used: %q, want %q", used, want)
	}
}
