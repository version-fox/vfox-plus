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
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// A run is taken back as its tasks end (see UndoPlanRun), and what an undo queues stands in the queue behind whatever runs: a plan
// that adds a plugin, installs a version of it and uses it, taken back while the use still runs, queues the removal of the version
// and of the plugin behind the use, and the undo of the use, which a later undo queues, runs after both. It restores a version in a
// plugin that is gone by then, which vfox may refuse (the person may see a task that failed): this is what happens today, and it
// is what the protocol says of the undo of a run, so that the test holds it to what it is and not to what would be better.
func TestAPlanTakenBackWhileItsLastTaskRunsRestoresTheUseOnlyAfterThePluginIsGone(t *testing.T) {
	world := nodeWorld()
	world.adds("java")
	world.installs("java", "21.0.8")
	world.uninstalls("java", "21.0.8")
	world.removes("java")
	hold := make(chan struct{})
	world.runner.OnDynamic("use --global java@21.0.8", func() core.ProcessOutput {
		<-hold
		return core.ProcessOutput{}
	})
	// What the undo of the use does is told where it runs: whether the plugin was still there.
	var restores, restoredWhereThePluginIs atomic.Int32
	world.runner.OnDynamic("unuse --global java", func() core.ProcessOutput {
		restores.Add(1)
		if _, there := world.versions("java"); there {
			restoredWhereThePluginIs.Add(1)
		}
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	// The use is let go when the test ends, before the model is closed, which waits for the task that runs: a test that fails with the
	// use held would wait for it to time out.
	t.Cleanup(func() {
		select {
		case <-hold:
		default:
			close(hold)
		}
	})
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

	// The first undo takes back what ended: the installation, then the addition of the plugin, the last first. They are queued
	// behind the use, which runs, and nothing of them has run when the undo answers.
	first, err := model.UndoPlanRun(run)
	if err != nil || len(first.Skipped) != 0 {
		t.Fatalf("%+v %v", first, err)
	}
	if got, want := commandLines(first.Tasks), []string{"vfox uninstall java@21.0.8", "vfox remove --yes java"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
	if !reflect.DeepEqual(first.Undone, []*state.VfoxTask{add, install}) {
		t.Errorf("%+v", first.Undone)
	}
	if run.TakenBack() {
		t.Error("a task that has not ended is left to a later undo: the run is not taken back")
	}
	for _, task := range first.Tasks {
		if task.Status() != state.TaskQueued {
			t.Errorf("%s is %s, and not queued behind the use that runs", task.Command.CommandLine(), task.Status())
		}
	}
	for _, prefix := range []string{"uninstall", "remove", "unuse"} {
		if calls := world.runner.Calls(prefix); len(calls) != 0 {
			t.Errorf("%s ran before the use ended: %+v", prefix, calls)
		}
	}

	// The use ends, and the next undo takes it back: what it restores is queued after the removal of the plugin that it is of.
	close(hold)
	finished(t, use)
	finished(t, first.Tasks...)
	second, err := model.UndoPlanRun(run)
	if err != nil || len(second.Skipped) != 0 {
		t.Fatalf("%+v %v", second, err)
	}
	if got, want := commandLines(second.Tasks), []string{"vfox unuse --global java"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
	if !reflect.DeepEqual(second.Undone, []*state.VfoxTask{use}) || !run.TakenBack() {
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
	want := []string{"use --global java@21.0.8", "uninstall java@21.0.8", "remove --yes java", "unuse --global java"}
	if !reflect.DeepEqual(ran, want) {
		t.Errorf("vfox ran %q, want %q", ran, want)
	}
	if restores.Load() != 1 || restoredWhereThePluginIs.Load() != 0 {
		t.Errorf("the use was restored %d times, %d of them where the plugin is still there: it is restored after the plugin is gone", restores.Load(), restoredWhereThePluginIs.Load())
	}
	if _, there := world.versions("java"); there {
		t.Error("the plugin that the plan added is taken away")
	}
}
