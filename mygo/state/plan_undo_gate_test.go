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
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
)

const (
	notRunInUse     = "not run: it is still in use"
	notRunUnchecked = "not run: it could not be checked"
)

// ended waits for the tasks to end, however they do, and says how each of them did: the command, and the error of one that
// failed, or that it was cancelled.
func ended(t *testing.T, tasks []*state.VfoxTask) []string {
	t.Helper()
	var said []string
	for _, task := range tasks {
		line := task.Command.CommandLine()
		waitFor(t, line+" to end", func() bool { return !task.Status().IsActive() })
		switch message, failed := task.ErrorMessage(); {
		case task.Status() == state.TaskCancelled:
			line += ": cancelled"
		case failed:
			line += ": " + message
		}
		said = append(said, line)
	}
	return said
}

func (w *planWorld) keeps(t *testing.T, sdk, version string, want bool) {
	t.Helper()
	if versions, _ := w.versions(sdk); slices.Contains(versions, version) != want {
		t.Errorf("%s@%s installed: %v, want %t", sdk, version, versions, want)
	}
}

var vfoxFails = core.ProcessOutput{ExitCode: 1, Stderr: "no permission"}

// What takes away a version that the plan installed goes behind what puts back the one in effect before. Where that does not
// succeed the version is still in use, and nothing takes it away: not at its turn, and not when it is tried again, until what
// was there before is put back.
func TestAVersionStaysWhereTheUseThatPutsTheOneBeforeBackDoesNotSucceed(t *testing.T) {
	const back = "vfox use --global nodejs@22.21.0"
	for _, c := range []struct {
		name string
		fail func(world *planWorld)
		want []string
	}{
		{"it fails", func(world *planWorld) { world.runner.On("use --global nodejs@22.21.0", vfoxFails) },
			[]string{back + ": no permission", uninstallNode + ": " + notRunInUse}},
		{"nothing can be read once it did", func(world *planWorld) {
			world.runner.OnDynamic("use --global nodejs@22.21.0", func() core.ProcessOutput {
				world.setCurrent("nodejs", "22.21.0")
				world.failLists(true)
				return core.ProcessOutput{}
			})
		}, []string{back, uninstallNode + ": " + notRunUnchecked}},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingNodeWorld()
			model := planModel(t, world.runner)
			run := applied(t, model, nodeGlobally("24.11.1"))
			c.fail(world)
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil {
				t.Fatal(err)
			}
			if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, c.want) {
				t.Fatalf("%q, want %q", said, c.want)
			}
			world.keeps(t, "nodejs", "24.11.1", true)
		})
	}
}

// Retrying what was not run asks again: it runs once what was there before is in effect.
func TestARetryOfWhatWasNotRunAsksAgain(t *testing.T) {
	world := installingNodeWorld()
	model := planModel(t, world.runner)
	run := applied(t, model, nodeGlobally("24.11.1"))
	world.runner.On("use --global nodejs@22.21.0", vfoxFails)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(undo.Tasks) != 2 {
		t.Fatalf("%q %v", commandLines(undo.Tasks), err)
	}
	ended(t, undo.Tasks)
	again := []*state.VfoxTask{model.Tasks.Retry(undo.Tasks[1])}
	if said := ended(t, again); !reflect.DeepEqual(said, []string{uninstallNode + ": " + notRunInUse}) {
		t.Fatalf("%q", said)
	}
	world.keeps(t, "nodejs", "24.11.1", true)

	world.usesNodeGlobally(nodeNames)
	ended(t, []*state.VfoxTask{model.Tasks.Retry(undo.Tasks[0])})
	last := []*state.VfoxTask{model.Tasks.Retry(undo.Tasks[1])}
	if said := ended(t, last); !reflect.DeepEqual(said, []string{uninstallNode}) {
		t.Fatalf("%q", said)
	}
	world.keeps(t, "nodejs", "24.11.1", false)
}

// A person may cancel what puts back the version before, and the version that is in use stays.
func TestAVersionStaysWhereTheUseThatPutsTheOneBeforeBackIsCancelled(t *testing.T) {
	world := installingNodeWorld()
	model := planModel(t, world.runner)
	run := applied(t, model, nodeGlobally("24.11.1"))
	release := holdQueue(t, world, model)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || len(undo.Tasks) != 2 {
		t.Fatalf("%q %v", commandLines(undo.Tasks), err)
	}
	model.Tasks.Cancel(undo.Tasks[0])
	release()
	want := []string{"vfox use --global nodejs@22.21.0: cancelled", uninstallNode + ": " + notRunInUse}
	if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, want) {
		t.Fatalf("%q, want %q", said, want)
	}
	world.keeps(t, "nodejs", "24.11.1", true)
}

// The same holds where the undo found the one before about to be put in effect by a use that is queued already, and left it to
// that use, which then does not.
func TestAVersionStaysWhereTheUseThatWaitsToPutTheOneBeforeBackIsCancelled(t *testing.T) {
	world := installingNodeWorld()
	model := planModel(t, world.runner)
	run := applied(t, model, nodeGlobally("24.11.1"))
	release := holdQueue(t, world, model)
	command, err := model.Cli.Use("nodejs", "22.21.0", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	typed := model.Run(command)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(undo.Tasks), []string{uninstallNode}) {
		t.Fatalf("%q %q %v", commandLines(undo.Tasks), leftAs(undo), err)
	}
	model.Tasks.Cancel(typed)
	release()
	if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, []string{uninstallNode + ": " + notRunInUse}) {
		t.Fatalf("%q", said)
	}
	world.keeps(t, "nodejs", "24.11.1", true)
}

// A project that goes on asking for the version keeps it too.
func TestAVersionStaysWhereAProjectIsNotPutBack(t *testing.T) {
	for _, c := range []struct {
		name, file, args, back string
	}{
		{"it asked for another", "[tools]\nnodejs = \"22.21.0\"\n", "use --project nodejs@22.21.0", "vfox use --project nodejs@22.21.0"},
		{"it asked for none", "", "unuse --project nodejs", "vfox unuse --project nodejs"},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingNodeWorld()
			model := planModel(t, world.runner)
			folder := listedProject(t, model, c.file)
			awaitPlan(t, model, folder)
			run := applied(t, model, nodeIn(folder, "24.11.1"))
			world.runner.OnDirectory(c.args, func(string) core.ProcessOutput { return vfoxFails })
			undo, err := model.UndoPlanRun(context.Background(), run)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{c.back + ": no permission", uninstallNode + ": " + notRunInUse}
			if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, want) {
				t.Fatalf("%q, want %q", said, want)
			}
			world.keeps(t, "nodejs", "24.11.1", true)
		})
	}
}

// What an earlier undo of the run was to put back and did not is read again by a later one, which takes the installation away.
func TestWhatAnEarlierUndoDidNotPutBackKeepsTheVersionForALaterOne(t *testing.T) {
	world := installingNodeWorld()
	hold := make(chan struct{})
	world.runner.OnDirectory("use --project nodejs@24.11.1", func(folder string) core.ProcessOutput {
		<-hold
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte("[tools]\nnodejs = \"24.11.1\"\n"), 0o600); err != nil {
			return core.ProcessOutput{ExitCode: 1, Stderr: err.Error()}
		}
		return core.ProcessOutput{}
	})
	model := planModel(t, world.runner)
	folder := listedProject(t, model, "")
	awaitPlan(t, model, folder)
	release := releaseAtEnd(t, hold)
	run, err := model.ApplyPlan(model.PlanFor([]state.PlanEntry{nodeGlobally("24.11.1"), nodeIn(folder, "24.11.1")}))
	if err != nil || len(run.Tasks) != 3 {
		t.Fatalf("%v %v", run, err)
	}
	finished(t, run.Tasks[0], run.Tasks[1])
	waitFor(t, "the use in the project to run", func() bool { return run.Tasks[2].Status() == state.TaskRunning })
	world.runner.On("use --global nodejs@22.21.0", vfoxFails)
	first, err := model.UndoPlanRun(context.Background(), run)
	if err != nil || !reflect.DeepEqual(commandLines(first.Tasks), []string{"vfox use --global nodejs@22.21.0"}) {
		t.Fatalf("%q %q %v", commandLines(first.Tasks), leftAs(first), err)
	}
	release()
	finished(t, run.Tasks[2])
	ended(t, first.Tasks)
	second, err := model.UndoPlanRun(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"vfox unuse --project nodejs", uninstallNode + ": " + notRunInUse}
	if said := ended(t, second.Tasks); !reflect.DeepEqual(said, want) {
		t.Fatalf("%q, want %q", said, want)
	}
	world.keeps(t, "nodejs", "24.11.1", true)
}

// A plugin that the plan added is not removed either, as removing it takes its versions with it.
func TestAPluginStaysAddedWhereItsVersionIsNotPutOutOfUse(t *testing.T) {
	world := nodeWorld()
	world.adds("java")
	world.installs("java", "21.0.8")
	world.uninstalls("java", "21.0.8")
	world.removes("java")
	world.runner.OnDynamic("use --global java@21.0.8", func() core.ProcessOutput {
		world.setCurrent("java", "21.0.8")
		return core.ProcessOutput{}
	})
	world.runner.On("unuse --global java", vfoxFails)
	model := planModel(t, world.runner)
	run := applied(t, model, state.PlanEntry{Sdk: "java", Version: "21.0.8", Scope: core.UseScopeGlobal})
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"vfox unuse --global java: no permission",
		"vfox uninstall java@21.0.8: " + notRunInUse,
		"vfox remove --yes java: " + notRunInUse,
	}
	if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, want) {
		t.Fatalf("%q, want %q", said, want)
	}
	world.keeps(t, "java", "21.0.8", true)
}

// gains is what an installation outside the application, or one that the person asks of it, adds to the plugin.
func (w *planWorld) gains(sdk, version string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i := w.find(sdk); i >= 0 {
		w.sdks[i].versions = append(w.sdks[i].versions, version)
	}
}

// waitingUndo applies the plan of entry, and takes it back while another task holds the queue, so that what takes back has not had
// its turn yet until release is called.
func waitingUndo(t *testing.T, world *planWorld, entry state.PlanEntry) (model *state.EnvModel, undo state.PlanUndo, release func()) {
	t.Helper()
	model = planModel(t, world.runner)
	run := applied(t, model, entry)
	release = holdQueue(t, world, model)
	undo, err := model.UndoPlanRun(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	return model, undo, release
}

func installingJavaWorld() *planWorld {
	world := nodeWorld()
	world.adds("java")
	world.installs("java", "21.0.8")
	world.uninstalls("java", "21.0.8")
	world.removes("java")
	return world
}

// A version that the plan installed, and did not use, is not uninstalled where it is the global one once the turn of that comes,
// as where the person has used it since, nor where that cannot be read then.
func TestAnUninstallationAsksAtItsTurnWhetherTheVersionIsTheGlobalOne(t *testing.T) {
	for _, c := range []struct {
		name, want string
		since      func(world *planWorld)
	}{
		{"it is used since", notRunInUse, func(world *planWorld) { world.setCurrent("nodejs", "24.11.1") }},
		{"nothing can be read", notRunUnchecked, func(world *planWorld) { world.failLists(true) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingNodeWorld()
			_, undo, release := waitingUndo(t, world, state.PlanEntry{Sdk: "nodejs", Version: "24.11.1"})
			c.since(world)
			release()
			if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, []string{uninstallNode + ": " + c.want}) {
				t.Fatalf("%q, want %q", said, c.want)
			}
			world.failLists(false)
			world.keeps(t, "nodejs", "24.11.1", true)
		})
	}
}

// What is not run says why in a code as well as in English, so that a client that has the words of the reason says them in its
// own language; the English message stays for a client that does not know the code.
func TestAnUninstallationThatIsNotRunNamesItsReasonByCode(t *testing.T) {
	for _, c := range []struct {
		name, code string
		since      func(world *planWorld)
	}{
		{"it is used since", "planUndoRunInUse", func(world *planWorld) { world.setCurrent("nodejs", "24.11.1") }},
		{"nothing can be read", "planUndoRunUnread", func(world *planWorld) { world.failLists(true) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingNodeWorld()
			_, undo, release := waitingUndo(t, world, state.PlanEntry{Sdk: "nodejs", Version: "24.11.1"})
			c.since(world)
			release()
			ended(t, undo.Tasks)
			if got := undo.Tasks[0].ErrorCode(); got != c.code {
				t.Errorf("code %q, want %q", got, c.code)
			}
			world.failLists(false)
		})
	}
}

// A plugin that the plan added is not removed while it has a version installed once the turn of that comes, such as one that the
// person installed since: `vfox remove` takes every version with it.
func TestARemovalAsksAtItsTurnWhetherThePluginHasAVersion(t *testing.T) {
	const removal = "vfox remove --yes java"
	for _, c := range []struct {
		name  string
		entry state.PlanEntry
		want  []string
	}{
		{"the plan added the plugin only", state.PlanEntry{Sdk: "java"}, []string{removal + ": " + notRunInUse}},
		{"the plan installed a version too", state.PlanEntry{Sdk: "java", Version: "21.0.8"},
			[]string{"vfox uninstall java@21.0.8", removal + ": " + notRunInUse}},
	} {
		t.Run(c.name, func(t *testing.T) {
			world := installingJavaWorld()
			_, undo, release := waitingUndo(t, world, c.entry)
			world.gains("java", "17.0.16")
			release()
			if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, c.want) {
				t.Fatalf("%q, want %q", said, c.want)
			}
			world.keeps(t, "java", "17.0.16", true)
		})
	}
	t.Run("nothing can be read", func(t *testing.T) {
		world := installingJavaWorld()
		_, undo, release := waitingUndo(t, world, state.PlanEntry{Sdk: "java"})
		world.failLists(true)
		release()
		if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, []string{removal + ": " + notRunUnchecked}) {
			t.Fatalf("%q", said)
		}
		world.failLists(false)
		if _, ok := world.versions("java"); !ok {
			t.Error("the plugin was removed without a look at its versions")
		}
	})
}

// A person who asks for what an undo has queued has it run as they asked, without what the undo asks first.
func TestWhatAPersonAsksForIsNotHeldBackByTheGateOfAnUndo(t *testing.T) {
	world := installingNodeWorld()
	model, undo, release := waitingUndo(t, world, state.PlanEntry{Sdk: "nodejs", Version: "24.11.1"})
	command, err := model.Cli.Uninstall("nodejs", "24.11.1")
	if err != nil {
		t.Fatal(err)
	}
	if own := model.Run(command); len(undo.Tasks) != 1 || own != undo.Tasks[0] {
		t.Fatalf("%q: the request is not the task that is queued already", commandLines(undo.Tasks))
	}
	world.setCurrent("nodejs", "24.11.1")
	release()
	if said := ended(t, undo.Tasks); !reflect.DeepEqual(said, []string{uninstallNode}) {
		t.Fatalf("%q", said)
	}
	world.keeps(t, "nodejs", "24.11.1", false)
}
