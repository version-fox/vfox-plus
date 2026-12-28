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
	"slices"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// A run is taken back as its tasks end (see UndoPlanRun). What the use of a plan put in effect stands on the version and on the
// plugin that the plan added, so that neither of them is taken away while the use is still to run: a plan that adds a plugin,
// installs a version of it and uses it, taken back while the use still runs, takes back nothing of it yet. The undo that comes
// when the use has ended takes back the use first, then the version and then the plugin.
func TestAPlanTakenBackWhileItsUseRunsTakesAwayNothingThatTheUseStandsOn(t *testing.T) {
	world := nodeWorld()
	world.adds("java")
	world.installs("java", "21.0.8")
	world.uninstalls("java", "21.0.8")
	world.removes("java")
	hold := make(chan struct{})
	world.runner.OnDynamic("use --global java@21.0.8", func() core.ProcessOutput {
		<-hold
		world.setCurrent("java", "21.0.8")
		return core.ProcessOutput{}
	})
	world.runner.OnDynamic("unuse --global java", func() core.ProcessOutput {
		world.setCurrent("java", "")
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	// The use is let go when the test ends, before the model is closed, which waits for the task that runs: a test that fails with the
	// use held would wait for it to time out.
	release := releaseAtEnd(t, hold)
	plan := model.PlanFor([]state.PlanEntry{{Sdk: "java", Version: "21.0.8", Scope: core.UseScopeGlobal}})
	if got := strings.Join(lines(plan), "|"); got != "vfox add java|vfox install --yes java@21.0.8|vfox use --global java@21.0.8" {
		t.Fatalf("%s", got)
	}
	run, err := model.ApplyPlan(plan)
	if err != nil || len(run.Tasks) != 3 {
		t.Fatalf("%v %v", run, err)
	}
	add, install, use := run.Tasks[0], run.Tasks[1], run.Tasks[2]
	finished(t, add, install)
	waitFor(t, "the use to run", func() bool { return use.Status() == state.TaskRunning })

	first, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(first.Skipped) != 0 || len(first.Tasks) != 0 || len(first.Undone) != 0 {
		t.Fatalf("%q %+v %v", commandLines(first.Tasks), first, err)
	}
	if run.TakenBack() {
		t.Error("nothing was taken back yet")
	}

	release()
	finished(t, use)
	second, err := model.UndoPlanRun(context.Background(), run)
	want := []string{"vfox unuse --global java", "vfox uninstall java@21.0.8", "vfox remove --yes java"}
	if err != nil || len(second.Skipped) != 0 || !reflect.DeepEqual(commandLines(second.Tasks), want) {
		t.Fatalf("%q %+v %v, want %q", commandLines(second.Tasks), second.Skipped, err, want)
	}
	if !reflect.DeepEqual(second.Undone, []*state.VfoxTask{add, install, use}) || !run.TakenBack() {
		t.Errorf("%+v, taken back: %v", second.Undone, run.TakenBack())
	}
	finished(t, second.Tasks...)

	// The order in which vfox ran them, which is what the person sees in the list of tasks.
	var ran []string
	for _, call := range world.runner.Invocations() {
		line := strings.Join(call.Arguments, " ")
		if slices.ContainsFunc([]string{"use ", "uninstall ", "remove ", "unuse "}, func(prefix string) bool { return strings.HasPrefix(line, prefix) }) {
			ran = append(ran, line)
		}
	}
	order := []string{"use --global java@21.0.8", "unuse --global java", "uninstall java@21.0.8", "remove --yes java"}
	if !reflect.DeepEqual(ran, order) {
		t.Errorf("%q, want %q", ran, order)
	}
}
