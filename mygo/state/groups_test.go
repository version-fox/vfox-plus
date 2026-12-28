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
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

func groupModel(t *testing.T) (*state.EnvModel, settings.SettingsStore) {
	t.Helper()
	return groupModelOn(t, playsNodeProjects(projectRunner()))
}

// nodeProjectList is what `vfox list` says on the computer of the tests of the groups.
const nodeProjectList = "All installed sdk versions\n├─┬nodejs\n│ ├──24.11.1\n│ ├──22.21.0 [alias: lts]\n│ └──16.20.2\n└─┬maven\n  └──3.9.16\n"

// playsNodeProjects has runner write the file of a project where vfox is asked to use a version of Node.js there, or to take
// it out, as vfox does before it ends, and put in effect in a project what its file asks for where that is installed.
func playsNodeProjects(runner *testsupport.FakeProcessRunner) *testsupport.FakeProcessRunner {
	return runner.On("list", core.ProcessOutput{Stdout: nodeProjectList}).
		PlayProjectCurrent("nodejs -> N/A \nmaven -> 3.9.16\n", vfox.ParseInstalledTree(nodeProjectList)).
		PlayProjectUse("nodejs", map[string]string{"16.20.2": "16.20.2", "22.21.0": "22.21.0", "24.11.1": "24.11.1"})
}

// groupModelOn is groupModel for a vfox that the test plays.
func groupModelOn(t *testing.T, runner *testsupport.FakeProcessRunner) (*state.EnvModel, settings.SettingsStore) {
	t.Helper()
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	workspace := containerWorkspace(t, runner, store)
	workspace.Local.Vfox.Check()
	return workspace.Local, store
}

func TestTheNamesOfGroupsAreChecked(t *testing.T) {
	model, store := groupModel(t)
	if err := model.CreateGroup("  web  "); err != nil {
		t.Fatal(err)
	}
	if got := store.Load().Groups; len(got) != 1 || got[0].Name != "web" {
		t.Fatalf("saved %+v", got)
	}
	for name, want := range map[string]error{
		"": state.ErrGroupNameEmpty, "   ": state.ErrGroupNameEmpty, "WEB": state.ErrGroupNameTaken,
		strings.Repeat("x", state.MaxGroupName+1): state.ErrGroupNameLong,
	} {
		if err := model.CreateGroup(name); !errors.Is(err, want) {
			t.Errorf("%q: %v", name, err)
		}
	}
	if err := model.RenameGroup("web", "Web"); err != nil {
		t.Errorf("a group keeps its own name: %v", err)
	}
	if err := model.RenameGroup("nothing", "x"); !errors.Is(err, state.ErrNoGroup) {
		t.Errorf("%v", err)
	}
}

func TestAProjectIsInOneGroupAndLeavesItWhenForgotten(t *testing.T) {
	model, store := groupModel(t)
	folder := projectFolder(t, "")
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	_ = model.CreateGroup("a")
	_ = model.CreateGroup("b")
	if from, err := model.AddToGroup("a", folder); err != nil || from != "" {
		t.Fatalf("%q %v", from, err)
	}
	if from, err := model.AddToGroup("b", folder); err != nil || from != "a" {
		t.Fatalf("it moves from the group that had it: %q %v", from, err)
	}
	groups := store.Load().Groups
	if len(groups[0].Projects) != 0 || !reflect.DeepEqual(groups[1].Projects, []string{folder}) {
		t.Fatalf("%+v", groups)
	}
	model.Projects.Remove(folder)
	if got := store.Load().Groups; len(got[1].Projects) != 0 {
		t.Errorf("a project that is forgotten leaves its group: %+v", got)
	}
}

// listedProject is a folder that the model lists as a project, which what a group holds has to be.
func listedProject(t *testing.T, model *state.EnvModel, content string) string {
	t.Helper()
	folder := projectFolder(t, content)
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	// A task of the folder that still runs writes into it while it is removed. This runs before the removal, which was
	// registered earlier.
	t.Cleanup(func() { finished(t, model.Tasks.Tasks()...) })
	return folder
}

func TestDeletingAGroupCanBeUndone(t *testing.T) {
	model, store := groupModel(t)
	folder := listedProject(t, model, "")
	_ = model.CreateGroup("a")
	_ = model.CreateGroup("b")
	_, _ = model.AddToGroup("a", folder)
	restore, err := model.DeleteGroup("a")
	if err != nil || len(store.Load().Groups) != 1 {
		t.Fatalf("%v %+v", err, store.Load().Groups)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	got := store.Load().Groups
	if len(got) != 2 || got[0].Name != "a" || !reflect.DeepEqual(got[0].Projects, []string{folder}) {
		t.Errorf("it comes back where it was: %+v", got)
	}
}

func TestTheUndoOfDeletingAGroupSaysWhyItCannotPutItBack(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("a")
	restore, err := model.DeleteGroup("a")
	if err != nil {
		t.Fatal(err)
	}
	// The name was taken since: the group is not given twice, and the person is told, which a restore without a result hid.
	_ = model.CreateGroup("A")
	if err := restore(); !errors.Is(err, state.ErrGroupNameTaken) {
		t.Errorf("%v", err)
	}
	if got := store.Load().Groups; len(got) != 1 || got[0].Name != "A" {
		t.Errorf("%+v", got)
	}
	if _, err := model.DeleteGroup("nothing"); !errors.Is(err, state.ErrNoGroup) {
		t.Errorf("%v", err)
	}
}

func TestRestoringAGroupKeepsItsVersionsOrderAndPlace(t *testing.T) {
	model, store := groupModel(t)
	for _, name := range []string{"a", "b", "c"} {
		_ = model.CreateGroup(name)
	}
	y, x, z := listedProject(t, model, ""), listedProject(t, model, ""), listedProject(t, model, "")
	_, _ = model.AddToGroup("b", y)
	_, _ = model.AddToGroup("b", x)
	_, _ = model.AddToGroup("b", z)
	model.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.Groups[1].Versions = map[string]string{"nodejs": "16.20.2"}
		return current
	})
	want := store.Load().Groups[1]
	if _, err := model.DeleteGroup("b"); err != nil {
		t.Fatal(err)
	}
	if err := model.RestoreGroup(want, 1); err != nil {
		t.Fatal(err)
	}
	got := store.Load().Groups
	if len(got) != 3 || !got[1].Equal(want) || got[0].Name != "a" || got[2].Name != "c" {
		t.Errorf("it comes back whole: %+v", got)
	}
	if err := model.RestoreGroup(want, 0); !errors.Is(err, state.ErrGroupNameTaken) {
		t.Errorf("a name is not given twice: %v", err)
	}
}

func TestARestoredGroupHoldsEachListedProjectOnceAndOnlyValidVersions(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("other")
	first, second, taken := listedProject(t, model, ""), listedProject(t, model, ""), listedProject(t, model, "")
	_, _ = model.AddToGroup("other", taken)
	back := settings.ProjectGroup{
		Name: "web",
		// A folder that is named again later, not next to itself, is one project; the folder that is not listed is none of
		// the projects of the person, and the one that another group has stays in that group.
		Projects: []string{first, second, first, "/etc", taken, second},
		Versions: map[string]string{"nodejs": "16.20.2", "--evil\nflag": "1", "java": "1 2;rm -rf /", "": "1", "maven": ""},
	}
	if err := model.RestoreGroup(back, 0); err != nil {
		t.Fatal(err)
	}
	got := store.Load().Groups
	if len(got) != 2 || got[0].Name != "web" || !reflect.DeepEqual(got[0].Projects, []string{first, second}) || !reflect.DeepEqual(got[1].Projects, []string{taken}) {
		t.Fatalf("%+v", got)
	}
	if !reflect.DeepEqual(got[0].Versions, map[string]string{"nodejs": "16.20.2"}) {
		t.Errorf("what a group holds is what a command can be made of: %v", got[0].Versions)
	}
}

func TestRequestsThatComeAtOnceForTheSameNameOfAGroupMakeOneGroup(t *testing.T) {
	t.Run("two groups are made", func(t *testing.T) {
		model, store := groupModel(t)
		const rounds, requests = 40, 8
		for round := 0; round < rounds; round++ {
			name := "web" + strings.Repeat("f", round)
			var start sync.WaitGroup
			start.Add(1)
			results := make(chan error, requests)
			for i := 0; i < requests; i++ {
				go func() {
					start.Wait()
					results <- model.CreateGroup(name)
				}()
			}
			start.Done()
			made, taken := 0, 0
			for i := 0; i < requests; i++ {
				switch err := <-results; {
				case err == nil:
					made++
				case errors.Is(err, state.ErrGroupNameTaken):
					taken++
				default:
					t.Fatalf("%v", err)
				}
			}
			if made != 1 || taken != requests-1 {
				t.Fatalf("round %d: %d made it and %d were told that the name is taken", round, made, taken)
			}
		}
		names := map[string]bool{}
		for _, group := range store.Load().Groups {
			if names[strings.ToLower(group.Name)] {
				t.Fatalf("two groups are called %q: %+v", group.Name, store.Load().Groups)
			}
			names[strings.ToLower(group.Name)] = true
		}
		if len(names) != rounds {
			t.Errorf("%d groups, want %d", len(names), rounds)
		}
	})
	t.Run("two groups are renamed", func(t *testing.T) {
		model, store := groupModel(t)
		for round := 0; round < 40; round++ {
			from, other, to := "a"+strings.Repeat("x", round), "b"+strings.Repeat("x", round), "c"+strings.Repeat("x", round)
			_ = model.CreateGroup(from)
			_ = model.CreateGroup(other)
			var start sync.WaitGroup
			start.Add(1)
			results := make(chan error, 2)
			for _, one := range []string{from, other} {
				go func() {
					start.Wait()
					results <- model.RenameGroup(one, to)
				}()
			}
			start.Done()
			first, second := <-results, <-results
			if (first == nil) == (second == nil) || (first != nil && !errors.Is(first, state.ErrGroupNameTaken)) || (second != nil && !errors.Is(second, state.ErrGroupNameTaken)) {
				t.Fatalf("round %d: %v and %v", round, first, second)
			}
		}
		names := map[string]bool{}
		for _, group := range store.Load().Groups {
			if names[strings.ToLower(group.Name)] {
				t.Fatalf("two groups are called %q", group.Name)
			}
			names[strings.ToLower(group.Name)] = true
		}
	})
}

func TestAMemberWithoutAFolderOrAWritableOneIsSaid(t *testing.T) {
	model, _ := groupModel(t)
	_ = model.CreateGroup("g")
	good := projectFolder(t, "")
	gone := good + "-gone"
	locked := projectFolder(t, "")
	for _, folder := range []string{good, gone, locked} {
		if _, err := model.AddToGroup("g", folder); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a folder that is not writable, for the test
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // put back so that the folder can be removed
	}
	got := map[string]state.GroupProblem{}
	for _, member := range model.Members("g") {
		got[member.Path] = member.Problem
	}
	if got[good] != state.GroupMemberOK || got[gone] != state.GroupMemberMissing {
		t.Errorf("%+v", got)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 && got[locked] != state.GroupMemberReadOnly {
		t.Errorf("a folder that cannot be written is said so: %+v", got)
	}
}

func TestAVersionOfAGroupIsUsedInItsProjectsAndCanBeUndone(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("g")
	first := projectFolder(t, "[tools]\nnodejs = \"16.20.2\"\n")
	second := projectFolder(t, "")
	gone := first + "-gone"
	for _, folder := range []string{first, second, gone} {
		_, _ = model.AddToGroup("g", folder)
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "22.21.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(use.Tasks) != 2 || len(use.Skipped) != 1 || use.Skipped[0].Path != gone || use.Skipped[0].Problem != state.GroupMemberMissing {
		t.Fatalf("%+v", use)
	}
	for i, folder := range []string{first, second} {
		if line := use.Tasks[i].Command.CommandLine(); line != "vfox use --project nodejs@22.21.0" || use.Tasks[i].Command.WorkingDirectory != folder {
			t.Errorf("%d: %q in %q", i, line, use.Tasks[i].Command.WorkingDirectory)
		}
	}
	if use.Before[first].Version != "16.20.2" || use.Before[second].Version != "" {
		t.Errorf("what they asked for before: %+v", use.Before)
	}
	if got := store.Load().Groups[0].Versions["nodejs"]; got != "22.21.0" {
		t.Errorf("the group remembers it: %q", got)
	}
	for _, task := range use.Tasks {
		<-task.Done()
		vfoxUses(t, task.Command.WorkingDirectory, "22.21.0")
	}
	undo, err := model.UndoGroupUse(context.Background(), use)
	if err != nil || len(undo) != len(use.Succeeded()) {
		t.Fatalf("%v %v", undo, err)
	}
	for _, task := range undo {
		<-task.Done()
		want := "vfox use --project nodejs@16.20.2"
		if task.Command.WorkingDirectory == second {
			want = "vfox unuse --project nodejs"
		}
		if task.Command.CommandLine() != want {
			t.Errorf("%q, want %q", task.Command.CommandLine(), want)
		}
	}
	if got := store.Load().Groups[0].Versions; len(got) != 0 {
		t.Errorf("the group forgets it again: %v", got)
	}
}

func TestAProjectWhoseVersionWasNotReadIsLeftAsItIsByTheUndoOfAGroupUse(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("g")
	read := listedProject(t, model, "[tools]\nnodejs = { version = \"16.20.2\", unlink = true }\n")
	empty := listedProject(t, model, "")
	// The file cannot be read, so that what it asks for is not known: it asks for 16.20.2, and an undo that took it for "nothing"
	// would unuse it.
	unread := listedProject(t, model, "[tools\nnodejs = \"16.20.2\"\n")
	for _, folder := range []string{read, empty, unread} {
		if _, err := model.AddToGroup("g", folder); err != nil {
			t.Fatal(err)
		}
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "22.21.0")
	if err != nil || len(use.Tasks) != 3 {
		t.Fatalf("%v %+v", err, use)
	}
	want := map[string]state.GroupBefore{read: {Version: "16.20.2", Unlink: true, Known: true}, empty: {Known: true}, unread: {}}
	if !reflect.DeepEqual(use.Before, want) {
		t.Fatalf("%+v", use.Before)
	}
	for _, task := range use.Tasks {
		<-task.Done()
		// The file that cannot be read stays as it is: what vfox would write there is no matter to an undo that does not read it.
		if task.Command.WorkingDirectory != unread {
			vfoxUses(t, task.Command.WorkingDirectory, "22.21.0")
		}
	}
	undo, err := model.UndoGroupUse(context.Background(), use)
	var unknown *state.UndoUnknownError
	if !errors.Is(err, state.ErrUndoUnknown) || !errors.As(err, &unknown) || !reflect.DeepEqual(unknown.Folders, []string{unread}) || !strings.Contains(err.Error(), unread) {
		t.Fatalf("the project that was not read is named: %v", err)
	}
	if errors.Is(err, state.ErrUndoChanged) {
		t.Errorf("a project that was not read is not one that was changed since: %v", err)
	}
	// The tasks write in the folders of the projects, which the test removes: they end first.
	finished(t, undo...)
	lines := map[string]string{}
	for _, task := range undo {
		lines[task.Command.WorkingDirectory] = task.Command.CommandLine()
	}
	if len(undo) != 2 || lines[read] != "vfox use --project --unlink nodejs@16.20.2" || lines[empty] != "vfox unuse --project nodejs" {
		t.Errorf("only the projects that were read are put back: %q", lines)
	}
	if got := store.Load().Groups[0].Versions; len(got) != 0 {
		t.Errorf("the group forgets the version again: %v", got)
	}
	// A project that is not in what the change remembered is not known either.
	use.Before = map[string]state.GroupBefore{}
	if _, err := model.UndoGroupUse(context.Background(), use); !errors.Is(err, state.ErrUndoUnknown) {
		t.Errorf("%v", err)
	}
}

// editProject has the file of the project in folder say content, as a person, or another run of vfox, does.
func editProject(t *testing.T, folder, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// vfoxUses plays what `vfox use --project nodejs@<version>` does in the folder of a project, which the runner of the tests does not:
// from then on, the file of the project asks for the version.
func vfoxUses(t *testing.T, folder, version string) {
	t.Helper()
	editProject(t, folder, "[tools]\nnodejs = \""+version+"\"\n")
}

// usedInGroup uses the version of nodejs in the group g, which has two projects, and waits for the tasks, in whose folders vfox
// wrote the version (see playsNodeProjects).
func usedInGroup(t *testing.T, model *state.EnvModel, version string) *state.GroupUse {
	t.Helper()
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", version)
	if err != nil || len(use.Tasks) != 2 {
		t.Fatalf("%v %+v", err, use)
	}
	for _, task := range use.Tasks {
		<-task.Done()
		if task.Status() != state.TaskSucceeded {
			t.Fatalf("%q ended as %v", task.Command.CommandLine(), task.Status())
		}
	}
	return use
}

// usedGroupOn is a group g that remembers nodejs 16.20.2, with two projects, a that asks for 16.20.2 and b that asks for nothing, in which
// 22.21.0 of nodejs was used just now: what the undo of that is to put back.
func usedGroupOn(t *testing.T, runner *testsupport.FakeProcessRunner) (model *state.EnvModel, store settings.SettingsStore, a, b string, use *state.GroupUse) {
	t.Helper()
	model, store = groupModelOn(t, playsNodeProjects(runner))
	if err := model.CreateGroup("g"); err != nil {
		t.Fatal(err)
	}
	a, b = listedProject(t, model, "[tools]\nnodejs = \"16.20.2\"\n"), listedProject(t, model, "")
	for _, folder := range []string{a, b} {
		if _, err := model.AddToGroup("g", folder); err != nil {
			t.Fatal(err)
		}
	}
	if err := model.SetGroupVersions("g", map[string]string{"nodejs": "16.20.2"}); err != nil {
		t.Fatal(err)
	}
	use = usedInGroup(t, model, "22.21.0")
	if use.Remembered != "16.20.2" || use.Before[a] != (state.GroupBefore{Version: "16.20.2", Known: true}) || use.Before[b] != (state.GroupBefore{Known: true}) {
		t.Fatalf("what the change keeps to undo it with: %+v", use)
	}
	return model, store, a, b, use
}

// remembered is the version of nodejs that the first group remembers, empty for none.
func remembered(store settings.SettingsStore) string {
	if groups := store.Load().Groups; len(groups) > 0 {
		return groups[0].Versions["nodejs"]
	}
	return ""
}

// The undo of the use of a version in a group takes back what that did, and nothing that came after it: the web interface does the same
// of the projects that it asks to put back. A project whose file asks for another version by now, or for none, or cannot be read, was
// changed since, here, on another device or by hand, and putting back what it asked for before would overwrite that; it is left as it is,
// and the error says which. The group remembers its former version again only while it remembers the one that the change gave it.
func TestTheUndoOfAGroupUseTakesBackWhatTheChangeDidAndNothingThatCameAfterIt(t *testing.T) {
	remember := func(version string) func(*testing.T, *state.EnvModel, string, string) {
		return func(t *testing.T, model *state.EnvModel, _, _ string) {
			t.Helper()
			versions := map[string]string{}
			if version != "" {
				versions["nodejs"] = version
			}
			if err := model.SetGroupVersions("g", versions); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name string
		// since is what comes between the change and its undo; a and b are the folders of the two projects.
		since func(t *testing.T, model *state.EnvModel, a, b string)
		// putBack are the projects that the undo puts back, and changed those that it leaves as they are as they were changed since,
		// each as "a" or "b". group is what the group remembers of nodejs afterwards, empty for none, and gone says that there is no
		// group left to remember it.
		putBack, changed []string
		group            string
		gone             bool
	}{
		{name: "nothing came after it", since: func(*testing.T, *state.EnvModel, string, string) {}, putBack: []string{"a", "b"}, group: "16.20.2"},
		{
			name:    "another run used another version in a project",
			since:   func(t *testing.T, _ *state.EnvModel, a, _ string) { vfoxUses(t, a, "24.11.1") },
			putBack: []string{"b"}, changed: []string{"a"}, group: "16.20.2",
		},
		{
			name:    "a project asks for nothing of the plugin by now",
			since:   func(t *testing.T, _ *state.EnvModel, _, b string) { editProject(t, b, "[tools]\nmaven = \"3.9.16\"\n") },
			putBack: []string{"a"}, changed: []string{"b"}, group: "16.20.2",
		},
		{
			name:    "a project file that was read cannot be read now",
			since:   func(t *testing.T, _ *state.EnvModel, a, _ string) { editProject(t, a, "[tools\n") },
			putBack: []string{"b"}, changed: []string{"a"}, group: "16.20.2",
		},
		{name: "the group remembers another version", since: remember("24.11.1"), putBack: []string{"a", "b"}, group: "24.11.1"},
		{name: "the group remembers none", since: remember(""), putBack: []string{"a", "b"}},
		{
			name: "both a project and the group were changed",
			since: func(t *testing.T, model *state.EnvModel, a, b string) {
				vfoxUses(t, a, "24.11.1")
				remember("24.11.1")(t, model, a, b)
			},
			putBack: []string{"b"}, changed: []string{"a"}, group: "24.11.1",
		},
		{
			name: "the group is gone",
			since: func(t *testing.T, model *state.EnvModel, _, _ string) {
				if _, err := model.DeleteGroup("g"); err != nil {
					t.Fatal(err)
				}
			},
			putBack: []string{"a", "b"}, gone: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			model, store, a, b, use := usedGroupOn(t, projectRunner())
			folders := map[string]string{"a": a, "b": b}
			c.since(t, model, a, b)
			tasks, err := model.UndoGroupUse(context.Background(), use)
			lines := map[string]string{}
			for _, task := range tasks {
				<-task.Done()
				lines[task.Command.WorkingDirectory] = task.Command.CommandLine()
			}
			wantLines := map[string]string{}
			for _, name := range c.putBack {
				wantLines[folders[name]] = map[string]string{"a": "vfox use --project nodejs@16.20.2", "b": "vfox unuse --project nodejs"}[name]
			}
			if !reflect.DeepEqual(lines, wantLines) || len(tasks) != len(wantLines) {
				t.Errorf("the projects that are put back, by what is run in them: %q, want %q", lines, wantLines)
			}
			var changed *state.UndoChangedError
			var wantChanged []string
			for _, name := range c.changed {
				wantChanged = append(wantChanged, folders[name])
			}
			if len(wantChanged) == 0 {
				if err != nil {
					t.Errorf("nothing was changed since, and the undo says %v", err)
				}
			} else if !errors.Is(err, state.ErrUndoChanged) || !errors.As(err, &changed) || !reflect.DeepEqual(changed.Folders, wantChanged) {
				t.Errorf("the projects that were changed since are %q: %v", wantChanged, err)
			} else if errors.Is(err, state.ErrUndoUnknown) {
				t.Errorf("a project that was read before the change is not one that was not read: %v", err)
			}
			if got := remembered(store); got != c.group || (c.gone && len(store.Load().Groups) != 0) {
				t.Errorf("the group remembers %q of nodejs, want %q (gone: %v): %+v", got, c.group, c.gone, store.Load().Groups)
			}
		})
	}
}

// A change is not undone over the change that came after it, as the person may press the Undo of the first one when the second is on the
// screen: the projects that it used a version in, and the group, keep what the second gave them. The second is undone first, and then the
// first can be, as the stack of changes unwinds.
func TestTheUndoOfAnOlderUseOfAGroupDoesNotOverwriteANewerOne(t *testing.T) {
	model, store, a, b, first := usedGroupOn(t, projectRunner())
	second := usedInGroup(t, model, "24.11.1")
	if second.Remembered != "22.21.0" || second.Before[a].Version != "22.21.0" || second.Before[b].Version != "22.21.0" {
		t.Fatalf("what the second change keeps to undo it with: %+v", second)
	}
	tasks, err := model.UndoGroupUse(context.Background(), first)
	var changed *state.UndoChangedError
	if len(tasks) != 0 || !errors.Is(err, state.ErrUndoChanged) || !errors.As(err, &changed) || !reflect.DeepEqual(changed.Folders, []string{a, b}) {
		t.Fatalf("the projects that the second change used a version in are left as they are: %v %v", tasks, err)
	}
	if got := remembered(store); got != "24.11.1" {
		t.Errorf("the group remembers %q, and the second change gave it 24.11.1", got)
	}
	// The second one is undone: each project uses what it used before it, the group remembers that version again.
	tasks, err = model.UndoGroupUse(context.Background(), second)
	if err != nil || len(tasks) != 2 {
		t.Fatalf("%v %v", tasks, err)
	}
	for _, task := range tasks {
		<-task.Done()
		if line := task.Command.CommandLine(); line != "vfox use --project nodejs@22.21.0" {
			t.Errorf("%q", line)
		}
		vfoxUses(t, task.Command.WorkingDirectory, "22.21.0")
	}
	if got := remembered(store); got != "22.21.0" {
		t.Errorf("the group remembers %q after the second change was undone, want 22.21.0", got)
	}
	// And now the first is the last change that is on the projects.
	tasks, err = model.UndoGroupUse(context.Background(), first)
	if err != nil || len(tasks) != 2 {
		t.Fatalf("%v %v", tasks, err)
	}
	for _, task := range tasks {
		<-task.Done()
	}
	if got := remembered(store); got != "16.20.2" {
		t.Errorf("the group remembers %q after both changes were undone, want 16.20.2", got)
	}
}

// A project that was not read before the change, and one that was changed since, are both left as they are, each for its own reason,
// which the error says apart: the first is not known, the second was seen to be changed, and what is said of one is none of the other.
func TestTheUndoOfAGroupUseSaysEachProjectItLeftAsItIsForItsOwnReason(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("g")
	put := listedProject(t, model, "[tools]\nnodejs = \"16.20.2\"\n")
	unread := listedProject(t, model, "[tools\nnodejs = \"16.20.2\"\n")
	changed := listedProject(t, model, "[tools]\nnodejs = \"16.20.2\"\n")
	for _, folder := range []string{put, unread, changed} {
		if _, err := model.AddToGroup("g", folder); err != nil {
			t.Fatal(err)
		}
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "22.21.0")
	if err != nil || len(use.Tasks) != 3 {
		t.Fatalf("%v %+v", err, use)
	}
	for _, task := range use.Tasks {
		<-task.Done()
	}
	vfoxUses(t, put, "22.21.0")
	vfoxUses(t, changed, "24.11.1")
	tasks, err := model.UndoGroupUse(context.Background(), use)
	var notRead *state.UndoUnknownError
	var notSame *state.UndoChangedError
	if !errors.As(err, &notRead) || !reflect.DeepEqual(notRead.Folders, []string{unread}) || !errors.As(err, &notSame) || !reflect.DeepEqual(notSame.Folders, []string{changed}) {
		t.Fatalf("the project that was not read and the one that was changed since are named, each by itself: %v", err)
	}
	// The tasks write in the folders of the projects, which the test removes: they end first.
	finished(t, tasks...)
	if len(tasks) != 1 || tasks[0].Command.WorkingDirectory != put {
		t.Errorf("only the project that was read and was not changed since is put back: %v", tasks)
	}
	if got := remembered(store); got != "" {
		t.Errorf("the group remembers %q: it held none before the change, and still holds what the change gave it", got)
	}
}

// A project whose file asked for a version that vfox does not take before the change cannot be put back, as no command is made of
// it (the file may hold `22.*`, which vfox reads and the application does not hand back): the error says which project (an
// *UndoRefusedError) and which version, as the others of a group do (an *InvalidVersionError), beside the projects that it leaves as
// they are, and the projects that can be put back are put back all the same. The words of the client of vfox are kept in it.
func TestTheUndoOfAGroupUseSaysAVersionThatVfoxDoesNotTakeBesideTheProjectsItLeftAsTheyAre(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("g")
	refused := listedProject(t, model, "[tools]\nnodejs = \"22.*\"\n")
	changed := listedProject(t, model, "[tools]\nnodejs = \"16.20.2\"\n")
	put := listedProject(t, model, "")
	for _, folder := range []string{refused, changed, put} {
		if _, err := model.AddToGroup("g", folder); err != nil {
			t.Fatal(err)
		}
	}
	use, err := model.UseInGroup(context.Background(), "g", "nodejs", "22.21.0")
	if err != nil || len(use.Tasks) != 3 {
		t.Fatalf("%v %+v", err, use)
	}
	for _, task := range use.Tasks {
		<-task.Done()
	}
	vfoxUses(t, refused, "22.21.0")
	vfoxUses(t, put, "22.21.0")
	vfoxUses(t, changed, "24.11.1")
	tasks, err := model.UndoGroupUse(context.Background(), use)
	var invalid *state.InvalidVersionError
	var notMade *state.UndoRefusedError
	var notSame *state.UndoChangedError
	if !errors.As(err, &invalid) || invalid.Sdk != "nodejs" || invalid.Version != "22.*" {
		t.Fatalf("the version that vfox does not take is named as one: %v", err)
	}
	if !errors.As(err, &notMade) || notMade.Folder != refused {
		t.Fatalf("the project that no command puts back is named: %v", err)
	}
	if !errors.As(err, &notSame) || !reflect.DeepEqual(notSame.Folders, []string{changed}) {
		t.Errorf("the project that was changed since is named beside it: %v", err)
	}
	if !strings.Contains(err.Error(), "Not a valid version: 22.*") {
		t.Errorf("the words of the client of vfox are kept: %q", err.Error())
	}
	// The tasks write in the folders of the projects, which the test removes: they end first.
	finished(t, tasks...)
	if len(tasks) != 1 || tasks[0].Command.WorkingDirectory != put {
		t.Errorf("only the project that can be put back is put back: %v", tasks)
	}
	if got := remembered(store); got != "" {
		t.Errorf("the group remembers %q: it held none before the change", got)
	}
}

// An undo that is stopped before the projects are read queues nothing and changes nothing: a project that could not be read for that
// is no project that was changed since, and the group is as the change left it. The same undo, not stopped, then does what it does.
func TestAnUndoOfAGroupUseThatIsStoppedQueuesNothingAndLeavesTheGroup(t *testing.T) {
	runner := projectRunner().OnRun("current --json", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		if options.Context != nil {
			if err := options.Context.Err(); err != nil {
				return core.ProcessOutput{}, err
			}
		}
		asked := askedOf(t, options.WorkingDirectory)["nodejs"]
		if asked == "" {
			return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
		}
		return core.ProcessOutput{Stdout: fmt.Sprintf(`{"sdks":[{"sdk":"nodejs","required":%q,"scope":"project","installed":true,"active":%q}]}`, asked, asked)}, nil
	})
	model, store, _, _, use := usedGroupOn(t, runner)
	ctx, stop := context.WithCancel(context.Background())
	stop()
	tasks, err := model.UndoGroupUse(ctx, use)
	if !errors.Is(err, context.Canceled) || errors.Is(err, state.ErrUndoChanged) || len(tasks) != 0 {
		t.Errorf("a stopped undo says that it was stopped, and queues nothing: %v %v", tasks, err)
	}
	if got := remembered(store); got != "22.21.0" {
		t.Errorf("the group remembers %q: a stopped undo leaves what the change gave it", got)
	}
	if tasks, err = model.UndoGroupUse(context.Background(), use); err != nil || len(tasks) != 2 {
		t.Errorf("the undo that is not stopped puts both back: %v %v", tasks, err)
	}
	// The tasks write in the folders of the projects, which the test removes: they end first.
	finished(t, tasks...)
	if got := remembered(store); got != "16.20.2" {
		t.Errorf("the group remembers %q, want 16.20.2", got)
	}
}

func TestAGroupHoldsOnlyVersionsThatVfoxTakesAndNoMoreThanAHundred(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("g")
	for _, c := range []struct{ sdk, version string }{
		{"--evil\nflag", "1"}, {"nodejs", "1 2;rm -rf /"}, {"nodejs", "1.0$(curl${IFS}x|sh)"}, {"no de", "1"}, {"nodejs", "-1"},
	} {
		var invalid *state.InvalidVersionError
		if _, err := model.UseInGroup(context.Background(), "g", c.sdk, c.version); !errors.As(err, &invalid) {
			t.Errorf("%q %q: %v", c.sdk, c.version, err)
		}
	}
	if got := store.Load().Groups[0].Versions; len(got) != 0 {
		t.Fatalf("what vfox would refuse is not remembered: %v", got)
	}
	// The group has no project to use a version in, and what it holds is bound all the same.
	full := map[string]string{}
	for i := 0; i < state.MaxGroupVersions; i++ {
		full["plugin"+strings.Repeat("x", i%5)+string(rune('a'+i/5))] = "1"
	}
	if len(full) != state.MaxGroupVersions {
		t.Fatalf("%d", len(full))
	}
	if err := model.SetGroupVersions("g", full); err != nil {
		t.Fatal(err)
	}
	if _, err := model.UseInGroup(context.Background(), "g", "one-more", "1"); !errors.Is(err, state.ErrGroupFull) {
		t.Errorf("%v", err)
	}
	var held string
	for sdk := range full {
		held = sdk
		break
	}
	if _, err := model.UseInGroup(context.Background(), "g", held, "2"); err != nil {
		t.Errorf("a version that the group holds is replaced where it is full: %v", err)
	}
	if got := store.Load().Groups[0].Versions; len(got) != state.MaxGroupVersions || got[held] != "2" {
		t.Errorf("%d %q", len(got), got[held])
	}
}

// What is said of a group that is full is the number that bounds it, whatever that number is.
func TestTheMessageOfAGroupThatIsFullSaysHowManyVersionsItHolds(t *testing.T) {
	if want := "a group holds at most " + strconv.Itoa(state.MaxGroupVersions) + " versions"; state.ErrGroupFull.Error() != want {
		t.Errorf("%q, want %q", state.ErrGroupFull.Error(), want)
	}
}

func TestTheVersionsOfAGroupArePutBackAsTheyWere(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("g")
	if err := model.SetGroupVersions("g", map[string]string{"nodejs": "16.20.2", "java": "21.0.8-tem", "maven": ""}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"nodejs": "16.20.2", "java": "21.0.8-tem"}
	if got := store.Load().Groups[0].Versions; !reflect.DeepEqual(got, want) {
		t.Fatalf("a plugin with no version is one that the group holds none of: %v", got)
	}
	var invalid *state.InvalidVersionError
	if err := model.SetGroupVersions("g", map[string]string{"nodejs": "22", "java": "x y"}); !errors.As(err, &invalid) {
		t.Errorf("%v", err)
	}
	if err := model.SetGroupVersions("g", map[string]string{"--evil": "1"}); !errors.As(err, &invalid) {
		t.Errorf("%v", err)
	}
	if got := store.Load().Groups[0].Versions; !reflect.DeepEqual(got, want) {
		t.Errorf("one that vfox does not take changes none: %v", got)
	}
	if err := model.SetGroupVersions("nothing", map[string]string{"nodejs": "1"}); !errors.Is(err, state.ErrNoGroup) {
		t.Errorf("%v", err)
	}
	tooMany := map[string]string{}
	for i := 0; i <= state.MaxGroupVersions; i++ {
		tooMany["plugin"+strings.Repeat("x", i%5)+string(rune('a'+i/5))] = "1"
	}
	if err := model.SetGroupVersions("g", tooMany); !errors.Is(err, state.ErrGroupFull) {
		t.Errorf("%v", err)
	}
	if err := model.SetGroupVersions("g", map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if got := store.Load().Groups[0].Versions; len(got) != 0 {
		t.Errorf("a group that holds none holds none: %v", got)
	}
}

func TestAProjectThatIsRemovedAndKeptAgainIsBackInItsGroup(t *testing.T) {
	model, _ := groupModel(t)
	_ = model.CreateGroup("g")
	_ = model.CreateGroup("h")
	other := listedProject(t, model, "")
	folder := listedProject(t, model, "")
	_, _ = model.AddToGroup("h", other)
	_, _ = model.AddToGroup("g", folder)
	model.Projects.Remove(folder)
	if _, in := model.GroupOf(folder); in {
		t.Fatal("a project that is forgotten leaves its group")
	}
	// The undo of the removal of the desktop.
	model.Projects.Keep(folder)
	if group, in := model.GroupOf(folder); !in || group.Name != "g" {
		t.Errorf("%+v %v", group, in)
	}
	if group, in := model.GroupOf(other); !in || group.Name != "h" {
		t.Errorf("another project is where it was: %+v %v", group, in)
	}
}

func TestAProjectThatIsKeptAgainWhereItsGroupIsGoneIsBackInNone(t *testing.T) {
	model, _ := groupModel(t)
	_ = model.CreateGroup("g")
	folder := listedProject(t, model, "")
	_, _ = model.AddToGroup("g", folder)
	model.Projects.Remove(folder)
	if _, err := model.DeleteGroup("g"); err != nil {
		t.Fatal(err)
	}
	model.Projects.Keep(folder)
	if !slices.ContainsFunc(model.Projects.List(), func(ref state.ProjectRef) bool { return ref.Path == folder }) {
		t.Error("the project is back")
	}
	if group, in := model.GroupOf(folder); in {
		t.Errorf("the group is gone: %+v", group)
	}
}

func TestAProjectThatAnotherDeviceAddsAgainIsBackInItsGroup(t *testing.T) {
	model, _ := groupModel(t)
	_ = model.CreateGroup("g")
	folder := listedProject(t, model, "")
	_, _ = model.AddToGroup("g", folder)
	model.Projects.Remove(folder)
	// A browser asks to add the folder that was removed a moment ago, which is the undo that it has.
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	if group, in := model.GroupOf(folder); !in || group.Name != "g" {
		t.Errorf("%+v %v", group, in)
	}
	// A project that was never removed is put in no group by adding it.
	fresh := projectFolder(t, "")
	if _, err := model.Projects.Add(fresh); err != nil {
		t.Fatal(err)
	}
	if _, in := model.GroupOf(fresh); in {
		t.Error("a project that was added is in no group")
	}
}
