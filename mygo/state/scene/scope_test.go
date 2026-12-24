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

// The scope of a use and of an unuse, which the picture of the version in use reads in its sky (Parcel.Scope): where the version
// is made the one in use, for the user or for one folder. The parcel takes it from the flag of the command line, and says it for
// those two tasks and for no other.

import (
	"encoding/json"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	pictures "github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/state/scene"
)

// A use and an unuse say where they act, as their command lines do; a task that acts on no scope says none.
func TestAUseAndAnUnuseSayWhereTheyAct(t *testing.T) {
	model := doingWorkspace(t, testsupport.FixtureRunner())
	project := t.TempDir()
	cli := model.Cli
	var tasks []*state.VfoxTask
	run := func(name string) pictures.Parcel {
		t.Helper()
		var task *state.VfoxTask
		switch name {
		case "use global":
			command, err := cli.Use("golang", "1.27.0", core.UseScopeGlobal, "")
			task = ran(t, model, command, err)
		case "use project":
			command, err := cli.Use("golang", "1.26.0", core.UseScopeProject, project)
			task = ran(t, model, command, err)
		case "use project unlinked":
			command, err := cli.UseWithOptions("golang", "1.25.0", core.UseScopeProject, project, true)
			task = ran(t, model, command, err)
		case "unuse global":
			command, err := cli.Unuse("golang", core.UseScopeGlobal, "")
			task = ran(t, model, command, err)
		case "unuse project":
			command, err := cli.Unuse("golang", core.UseScopeProject, project)
			task = ran(t, model, command, err)
		case "uninstall":
			command, err := cli.Uninstall("java", "17")
			task = ran(t, model, command, err)
		case "update":
			command, err := cli.UpdatePlugin("nodejs")
			task = ran(t, model, command, err)
		}
		tasks = append(tasks, task)
		_, doing := scene.NewPipelines(newestFirst(tasks))
		for _, parcel := range doing.Ended {
			if parcel.Task == task.ID {
				return parcel
			}
		}
		t.Fatalf("%s is in no pipeline", name)
		return pictures.Parcel{}
	}
	for _, c := range []struct{ name, scope string }{
		{"use global", pictures.ScopeGlobal},
		{"use project", pictures.ScopeProject},
		// The flag that keeps the value without a link comes after the scope, which is where the scope is read.
		{"use project unlinked", pictures.ScopeProject},
		{"unuse global", pictures.ScopeGlobal},
		{"unuse project", pictures.ScopeProject},
		{"uninstall", ""},
		{"update", ""},
	} {
		if got := run(c.name).Scope; got != c.scope {
			t.Errorf("%s says the scope %q, want %q", c.name, got, c.scope)
		}
	}
}

// Nothing is made up of a command that has no scope flag: an installation, a migration and a command line that is none of the two
// say none, and the scope is left out of their JSON.
func TestNoScopeIsMadeUpForACommandThatHasNone(t *testing.T) {
	model := doingWorkspace(t, testsupport.FixtureRunner())
	command, err := model.Cli.Install("java", "21")
	if err != nil {
		t.Fatal(err)
	}
	task := ran(t, model, command, nil)
	installs, _ := scene.NewPipelines(newestFirst([]*state.VfoxTask{task}))
	if len(installs.Ended) != 1 || installs.Ended[0].Scope != "" {
		t.Fatalf("an installation says a scope: %+v", installs.Ended)
	}
	encoded, err := json.Marshal(installs.Ended[0])
	if err != nil || strings.Contains(string(encoded), "scope") {
		t.Errorf("an installation has a scope in its JSON: %s %v", encoded, err)
	}
}

// The scope is an optional field: the JSON of a parcel that has none is as it was before, and a client that reads one that has
// it gets the scope back, as a computer that is older sends none and a phone that is older ignores it.
func TestTheScopeOfAParcelIsAnOptionalFieldOfItsJSON(t *testing.T) {
	old := `{"task":4,"environment":"local","sdk":"java","version":"21-tem","operation":"use","status":"succeeded"}`
	var parcel pictures.Parcel
	if err := json.Unmarshal([]byte(old), &parcel); err != nil || parcel.Scope != "" || parcel.Operation != "use" {
		t.Fatalf("the old shape reads as %+v (%v)", parcel, err)
	}
	if again, err := json.Marshal(parcel); err != nil || string(again) != old {
		t.Errorf("a parcel without a scope is written as %s, and was %s (%v)", again, old, err)
	}
	parcel.Scope = pictures.ScopeProject
	encoded, err := json.Marshal(parcel)
	if err != nil || !strings.Contains(string(encoded), `"scope":"project"`) {
		t.Fatalf("a parcel with a scope is written as %s (%v)", encoded, err)
	}
	var back pictures.Parcel
	if err := json.Unmarshal(encoded, &back); err != nil || back.Scope != pictures.ScopeProject {
		t.Errorf("the scope reads back as %q (%v)", back.Scope, err)
	}
	// A client that does not know the field (an older phone) reads the rest as it always did.
	var older struct {
		Task      int    `json:"task"`
		Operation string `json:"operation"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal(encoded, &older); err != nil || older.Task != 4 || older.Operation != "use" || older.Status != "succeeded" {
		t.Errorf("a client that does not know the scope reads %+v (%v)", older, err)
	}
}
