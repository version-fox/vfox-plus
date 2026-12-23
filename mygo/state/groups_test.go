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
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
)

func groupModel(t *testing.T) (*state.EnvModel, settings.SettingsStore) {
	t.Helper()
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	workspace := containerWorkspace(t, projectRunner(), store)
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

func TestDeletingAGroupCanBeUndone(t *testing.T) {
	model, store := groupModel(t)
	_ = model.CreateGroup("a")
	_ = model.CreateGroup("b")
	_, _ = model.AddToGroup("a", "/x")
	restore, err := model.DeleteGroup("a")
	if err != nil || len(store.Load().Groups) != 1 {
		t.Fatalf("%v %+v", err, store.Load().Groups)
	}
	restore()
	got := store.Load().Groups
	if len(got) != 2 || got[0].Name != "a" || !reflect.DeepEqual(got[0].Projects, []string{"/x"}) {
		t.Errorf("it comes back where it was: %+v", got)
	}
}

func TestRestoringAGroupKeepsItsVersionsOrderAndPlace(t *testing.T) {
	model, store := groupModel(t)
	for _, name := range []string{"a", "b", "c"} {
		_ = model.CreateGroup(name)
	}
	_, _ = model.AddToGroup("b", "/y")
	_, _ = model.AddToGroup("b", "/x")
	_, _ = model.AddToGroup("b", "/z")
	model.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.Groups[1].Versions = map[string]string{"nodejs": "20.19.0"}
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
	first := projectFolder(t, "[tools]\nnodejs = \"20\"\n")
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
	if use.Before[first].Version != "20" || use.Before[second].Version != "" {
		t.Errorf("what they asked for before: %+v", use.Before)
	}
	if got := store.Load().Groups[0].Versions["nodejs"]; got != "22.21.0" {
		t.Errorf("the group remembers it: %q", got)
	}
	for _, task := range use.Tasks {
		<-task.Done()
	}
	undo, err := model.UndoGroupUse(use)
	if err != nil || len(undo) != len(use.Succeeded()) {
		t.Fatalf("%v %v", undo, err)
	}
	for _, task := range undo {
		<-task.Done()
		want := "vfox use --project nodejs@20"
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
