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
	"reflect"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

func planInput() state.PlanInput {
	return state.PlanInput{
		Cli: vfox.NewClient(testsupport.FixtureRunner(), vfox.DefaultLaunchConfig()),
		Installed: []core.InstalledSdk{
			{Name: "nodejs", Versions: []string{"24.11.1", "22.21.0"}, Current: "22.21.0", HasCurrent: true,
				Marks: map[string]core.VersionMarks{"22.21.0": {Aliases: []string{"lts"}}, "24.11.1": {LinkedTo: "/opt/node"}}},
		},
		InstalledKnown: true,
		Registry:       []core.AvailablePlugin{{Name: "nodejs", Official: true}, {Name: "java", Homepage: "https://github.com/version-fox/vfox-java", Official: true}},
		RegistryKnown:  true,
		Shadows:        map[string]vfox.Shadow{"nodejs": {Version: "22.21.0", Winner: "/usr/bin/node"}},
		Outside:        []state.OutsideSDK{{Plugin: "java", Commands: []vfox.CommandPath{{Name: "java", Path: "/usr/bin/java"}}}},
		Projects: []state.Project{
			{Path: "/work/app", Tools: []state.ProjectTool{{Sdk: "nodejs", Required: "lts"}}},
			{Path: "/work/same", Tools: []state.ProjectTool{{Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0"}}},
		},
	}
}

func lines(plan state.Plan) []string {
	var out []string
	for _, command := range plan.Commands {
		out = append(out, command.Line)
	}
	return out
}

func TestAPlanListsWhatItWouldDoAndRunsNothing(t *testing.T) {
	plan := state.ComputePlan(planInput(), []state.PlanEntry{
		{Sdk: "java", Version: "21.0.8", Scope: core.UseScopeGlobal},
		{Sdk: "nodejs", Version: "lts", Scope: core.UseScopeProject, Project: "/work/app"},
		{Sdk: "nodejs", Version: "20.19.0"},
		{Sdk: "nodejs", Version: "22.21.0", Scope: core.UseScopeProject, Project: "/work/same"},
	})
	want := "vfox add java|vfox install --yes java@21.0.8|vfox install --yes nodejs@20.19.0|vfox use --global java@21.0.8|vfox use --project nodejs@lts"
	if got := strings.Join(lines(plan), "|"); got != want {
		t.Errorf("%s", got)
	}
	if len(plan.Plugins) != 2 || plan.Plugins[0].Added || plan.Plugins[0].Source != "https://github.com/version-fox/vfox-java" || !plan.Plugins[1].Added {
		t.Errorf("%+v", plan.Plugins)
	}
	// An alias of an installed version is installed, and the projects that ask for it, by either name, are named.
	if v := plan.Versions[1]; !v.Installed || v.Alias != "22.21.0" || !reflect.DeepEqual(v.UsedBy, []string{"/work/app", "/work/same"}) || v.Command != "" {
		t.Errorf("%+v", v)
	}
	// A project that asks for it by its alias has nothing in effect, as vfox takes no project in use of an alias: the use is made. One that
	// has it in effect already takes nothing.
	if use := plan.Uses[1]; use.Same || use.Was != "lts" || use.Command == "" {
		t.Errorf("%+v", use)
	}
	if use := plan.Uses[2]; !use.Same || use.Was != "22.21.0" || use.Command == "" {
		t.Errorf("%+v", use)
	}
	if use := plan.Uses[0]; use.Same || use.Was != "" || use.Scope != core.UseScopeGlobal {
		t.Errorf("%+v", use)
	}
	kinds := map[string]string{}
	for _, c := range plan.Conflicts {
		kinds[c.Sdk+":"+c.Kind] = c.Path
	}
	if kinds["nodejs:shadowed"] != "/usr/bin/node" || kinds["java:system"] != "/usr/bin/java" {
		t.Errorf("%+v", plan.Conflicts)
	}
	env := map[string]bool{}
	for _, e := range plan.Env {
		env[e.Sdk+":"+e.Variable] = true
	}
	if !env["java:PATH"] || !env["java:JAVA_HOME"] || !env["nodejs:PATH"] || env["nodejs:JAVA_HOME"] {
		t.Errorf("%+v", plan.Env)
	}
}

func TestAPlanRefusesWhatVfoxWouldAndWhatNoRegistryKnows(t *testing.T) {
	input := planInput()
	plan := state.ComputePlan(input, []state.PlanEntry{
		{Sdk: "nothing-like-it", Version: "1"}, {Sdk: "java", Version: "../../x"}, {Sdk: "Bad Name"}, {Sdk: "own", Source: "https://example.com/own.zip"},
	})
	if len(plan.Problems) != 3 || !plan.Problems[0].Unknown || plan.Problems[1].Reason == "" || plan.Problems[2].Reason == "" {
		t.Errorf("%+v", plan.Problems)
	}
	if got := strings.Join(lines(plan), "|"); !strings.Contains(got, "vfox add java") || !strings.Contains(got, "own") {
		t.Errorf("a plugin from a source is added, and so is one of the registry: %s", got)
	}
	// Where the registry was not read, a plugin is not said to be unknown.
	input.RegistryKnown = false
	if plan := state.ComputePlan(input, []state.PlanEntry{{Sdk: "nothing-like-it"}}); len(plan.Problems) != 0 || len(plan.Commands) != 1 {
		t.Errorf("%+v", plan)
	}
}

func TestAPlanThatIsAppliedCanBeCancelledAndUndone(t *testing.T) {
	// The installation adds the version, as vfox does, which the queue reads around it: that is what its undo takes away.
	world := newPlanWorld(planSdk{name: "nodejs", versions: []string{"24.11.1", "22.21.0"}, current: "22.21.0"})
	world.installs("nodejs", "20.19.0")
	world.uninstalls("nodejs", "20.19.0")
	model := planModel(t, world.runner)
	plan := state.ComputePlan(planInput(), []state.PlanEntry{{Sdk: "nodejs", Version: "20.19.0", Scope: core.UseScopeGlobal}})
	run, err := model.ApplyPlan(plan)
	if err != nil || len(run.Tasks) != 2 {
		t.Fatalf("%v %v", run, err)
	}
	for _, task := range run.Tasks {
		<-task.Done()
	}
	undo, err := model.UndoPlan(context.Background(), run)
	if err != nil || len(undo) != 2 {
		t.Fatalf("%v %v", undo, err)
	}
	// The last goes first: the version in effect goes back, then what was installed goes.
	if got := undo[0].Command.CommandLine(); got != "vfox use --global nodejs@22.21.0" {
		t.Errorf("%q", got)
	}
	if got := undo[1].Command.CommandLine(); got != "vfox uninstall nodejs@20.19.0" {
		t.Errorf("%q", got)
	}
	if _, err := model.ApplyPlan(state.Plan{}); err == nil {
		t.Error("nothing to apply")
	}
}
