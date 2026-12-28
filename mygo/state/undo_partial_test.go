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

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// projectFile is what the .vfox.toml of folder holds.
func projectFile(t *testing.T, folder string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(folder, vfox.ProjectFile)) //nolint:gosec // A folder of a test.
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// planned are the command lines that applying the plan queues, in their order.
func planned(plan state.Plan) []string {
	var lines []string
	for _, command := range plan.Commands {
		lines = append(lines, command.Line)
	}
	return lines
}

// A version that a .vfox.toml was given by hand in part (`22`) or as an alias (`lts`) is not in effect, as vfox takes no project in use of it, so that a plan of
// the same name uses it, where it read as in use already and was only installed. A use writes the version that the name stands for, so that neither the undo of
// the plan nor that of a group writes another version in its place: they leave the project as it is and say that it cannot be written back.
func TestAVersionThatAProjectFileWritesInPartIsUsedAndNeverPutBackAsAnother(t *testing.T) {
	for _, name := range []string{"22", "lts"} {
		t.Run(name, func(t *testing.T) {
			world := nodeWorld()
			world.installs("nodejs", name, "22.21.0")
			world.runner.PlayProjectUse("nodejs", map[string]string{name: "22.21.0", "24.11.1": "24.11.1"})
			model := planModel(t, world.runner)
			file := "[tools]\nnodejs = \"" + name + "\"\n"
			folder := listedProject(t, model, file)
			awaitPlan(t, model, folder)

			plan := model.PlanFor([]state.PlanEntry{nodeIn(folder, name)})
			want := []string{"vfox install --yes nodejs@" + name, "vfox use --project nodejs@" + name}
			if len(plan.Uses) != 1 || plan.Uses[0].Same || plan.Uses[0].Was != name || !reflect.DeepEqual(planned(plan), want) {
				t.Fatalf("what is not in effect is used: %+v %q, want %q", plan.Uses, planned(plan), want)
			}
			run := applied(t, model, nodeIn(folder, name))
			written := projectFile(t, folder)
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil || len(undo.Tasks) != 0 || len(undo.Skipped) != 1 || undo.Skipped[0].Reason != state.UndoUnwritable {
				t.Errorf("the use cannot be written back: %q %+v %v", commandLines(undo.Tasks), undo.Skipped, err)
			}
			if got := projectFile(t, folder); got != written {
				t.Errorf("the project file was written by the undo: %q, was %q", got, written)
			}

			editProject(t, folder, file)
			if err := model.CreateGroup("g"); err != nil {
				t.Fatal(err)
			}
			if _, err := model.AddToGroup("g", folder); err != nil {
				t.Fatal(err)
			}
			use, err := model.UseInGroup(context.Background(), "g", "nodejs", "24.11.1")
			if err != nil || !reflect.DeepEqual(use.Before, map[string]state.GroupBefore{folder: {Unwritable: true}}) {
				t.Fatalf("%+v %v", use, err)
			}
			finished(t, use.Tasks...)
			tasks, err := model.UndoGroupUse(context.Background(), use)
			if len(tasks) != 0 || !errors.Is(err, state.ErrUndoUnwritable) {
				t.Errorf("the use of the group cannot be written back: %q %v", commandLines(tasks), err)
			}
			if got := askedOf(t, folder); got["nodejs"] != "24.11.1" {
				t.Errorf("the project file asks for %v after the undo of the group", got)
			}
		})
	}
}

// A version that a .vfox.toml names and that is not installed is none in effect either, so that a plan of it uses it, which writes what the file said already: its
// undo has nothing to put back and says nothing. Where the file also asked for no symlink, which the use leaves out, the undo puts that back, and a use of another
// version than the one that the file named is one that cannot be written back.
func TestTheUndoOfAPlanUseOfAVersionThatWasNotInstalled(t *testing.T) {
	for _, c := range []struct {
		name, file, use string
		restores        []string
		skipped         bool
		after           string
	}{
		{"the same version", "[tools]\nnodejs = \"20.19.0\"\n", "20.19.0", nil, false, "[tools]\nnodejs = \"20.19.0\"\n"},
		{
			"the same version without a symlink", "[tools]\nnodejs = { version = \"20.19.0\", unlink = true }\n", "20.19.0",
			[]string{"vfox use --project --unlink nodejs@20.19.0"}, false, "[tools]\nnodejs = { version = \"20.19.0\", unlink = true }\n",
		},
		{"another version", "[tools]\nnodejs = \"20.19.0\"\n", "24.11.1", nil, true, "[tools]\nnodejs = \"24.11.1\"\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := nodeWorld()
			world.installs("nodejs", "20.19.0")
			world.uninstalls("nodejs", "20.19.0")
			world.runner.PlayProjectUse("nodejs", map[string]string{"20.19.0": "20.19.0", "24.11.1": "24.11.1"})
			model := planModel(t, world.runner)
			folder := listedProject(t, model, c.file)
			awaitPlan(t, model, folder)

			plan := model.PlanFor([]state.PlanEntry{nodeIn(folder, c.use)})
			if len(plan.Uses) != 1 || plan.Uses[0].Same || !slices.Contains(planned(plan), "vfox use --project nodejs@"+c.use) {
				t.Fatalf("what is not in effect is used: %+v %q", plan.Uses, planned(plan))
			}
			run := applied(t, model, nodeIn(folder, c.use))
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil {
				t.Fatal(err)
			}
			var uses []string
			for _, line := range commandLines(undo.Tasks) {
				if line != "vfox uninstall nodejs@20.19.0" {
					uses = append(uses, line)
				}
			}
			if !reflect.DeepEqual(uses, c.restores) {
				t.Errorf("what puts the use back: %q, want %q", uses, c.restores)
			}
			if c.skipped != (len(undo.Skipped) == 1 && undo.Skipped[0].Reason == state.UndoUnwritable) || !c.skipped && len(undo.Skipped) != 0 {
				t.Errorf("what is said not to be taken back: %+v", undo.Skipped)
			}
			finished(t, undo.Tasks...)
			if got := projectFile(t, folder); got != c.after {
				t.Errorf("the project file after the undo: %q, want %q", got, c.after)
			}
		})
	}
}
