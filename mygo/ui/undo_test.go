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

package ui

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// Giving up the global version asks nothing, and Undo gives the plugin the version back.
func TestGivingUpTheGlobalVersionIsUndone(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("unuse --global maven", core.ProcessOutput{}).
		On("use --global maven@3.9.16", core.ProcessOutput{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Stop using")
	ta.until("what is said", func() bool { return ta.text("maven has no global version now") })
	ta.button("Undo")
	ta.until("the version back", func() bool { return len(ta.runner.Calls("use --global maven@3.9.16")) == 1 })
}

// Removing an alias asks nothing, and Undo names it again.
func TestRemovingAnAliasIsUndone(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("alias list maven", core.ProcessOutput{Stdout: "maven@lts -> maven@3.8.9\n"}).
		On("alias unset maven lts", core.ProcessOutput{}).
		On("alias set maven lts 3.8.9", core.ProcessOutput{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.button("Options")
	ta.until("the alias", func() bool { return ta.text("lts") })
	ta.button("Remove lts")
	ta.until("what is said", func() bool { return ta.text("Removed alias lts") })
	ta.button("Undo")
	ta.until("the alias back", func() bool { return len(ta.runner.Calls("alias set maven lts 3.8.9")) == 1 })
}

// Taking a tool out of a project asks nothing, and Undo writes it back as the file had it.
func TestRemovingAToolFromAProjectIsUndone(t *testing.T) {
	runner := projectRunner().
		On("unuse --project maven", core.ProcessOutput{}).
		On("use --project maven@3.9.16", core.ProcessOutput{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("maven 3.9.16") })
	ta.button("Actions: maven")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("what is said", func() bool { return ta.shows("Removed maven from ") })
	ta.button("Undo")
	ta.until("the tool back", func() bool { return len(ta.runner.Calls("use --project maven@3.9.16")) == 1 })
}

func TestRemovingAProjectToolKeepsItsUnlinkOptionWhenUndone(t *testing.T) {
	runner := projectRunner().
		On("unuse --project maven", core.ProcessOutput{}).
		On("use --project --unlink maven@3.9.16", core.ProcessOutput{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = { version = \"3.9.16\", unlink = true }\n")
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("maven 3.9.16") })
	ta.button("Actions: maven")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("what is said", func() bool { return ta.shows("Removed maven from ") })
	ta.button("Undo")
	ta.until("the unlink option back", func() bool { return len(ta.runner.Calls("use --project --unlink maven@3.9.16")) == 1 })
}

// A tool whose version is not installed could not be put back, so taking it out of its project is asked first.
func TestRemovingAToolThatIsNotInstalledAsksFirst(t *testing.T) {
	runner := projectRunner().On("unuse --project golang", core.ProcessOutput{}).
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬golang\n  └──1.23.4\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\ngolang = \"1.99.0\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("golang 1.99.0") })
	ta.button("Actions: golang")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.mustText("Remove golang from the project?")
	ta.button("Cancel")
	if calls := ta.runner.Calls("unuse"); len(calls) != 0 {
		t.Fatalf("removed without a yes: %v", calls)
	}
	ta.button("Actions: golang")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.button("Remove from project")
	ta.until("the removal", func() bool { return len(ta.runner.Calls("unuse --project golang")) == 1 })
}

// The questions of uninstalling a version and of removing its plugin name the projects that use what goes.
func TestUninstallingNamesTheProjectsThatUseWhatGoes(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.openPlugin("maven")
	ta.until("the project", func() bool { return ta.text("In my-app") })
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Uninstall")
	ta.mustContain("Projects that use it: my-app")
	ta.button("Cancel")
	ta.click(kit.RoleButton, "More actions")
	ta.click(kit.RoleMenuItem, "Remove plugin")
	ta.mustContain("Projects that use it: my-app")
}

// quiet waits until vfox was asked what starts with prefix more than before times, and no more for a while: what reads
// it has.
func (ta *testApp) quiet(prefix string, before int) {
	ta.t.Helper()
	ta.until("vfox to be asked "+prefix, func() bool { return len(ta.runner.Calls(prefix)) > before })
	for last := 0; last != len(ta.runner.Calls(prefix)); {
		last = len(ta.runner.Calls(prefix))
		time.Sleep(100 * time.Millisecond)
		ta.settle()
	}
}

// notChanged is what an Undo says of item where it was changed since: what it leaves and why.
func notChanged(item string) string { return item + " · Not undone: it was changed since" }

// undoRefused presses Undo and checks that nothing is put back: the value was changed since, which is said of item.
func (ta *testApp) undoRefused(restore, item string) {
	ta.t.Helper()
	ta.button("Undo")
	ta.until("why not", func() bool { return ta.text(notChanged(item)) })
	if calls := ta.runner.Calls(restore); len(calls) != 0 {
		ta.t.Errorf("Undo overwrites what was changed since: %v", calls)
	}
}

// Undo reads the value again before it writes it back: a global version that was set since, as in a terminal or on
// another device, is left as it is.
func TestUndoLeavesAGlobalVersionThatWasSetSince(t *testing.T) {
	var current atomic.Value
	current.Store("maven -> 3.9.16\nnodejs -> 24.11.1\n")
	runner := testsupport.FixtureRunner().
		OnDynamic("current", func() core.ProcessOutput { return core.ProcessOutput{Stdout: current.Load().(string)} }).
		OnDynamic("unuse --global maven", func() core.ProcessOutput {
			current.Store("nodejs -> 24.11.1\n")
			return core.ProcessOutput{}
		})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	before := len(ta.runner.Calls("current"))
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Stop using")
	ta.until("what is said", func() bool { return ta.text("maven has no global version now") })
	ta.quiet("current", before+1)
	current.Store("maven -> 3.8.9\nnodejs -> 24.11.1\n")
	ta.undoRefused("use --global", "Global version of maven")
}

// An alias that was set since it was removed is left as it is.
func TestUndoLeavesAnAliasThatWasSetSince(t *testing.T) {
	var aliases atomic.Value
	aliases.Store("maven@lts -> maven@3.8.9\n")
	runner := testsupport.FixtureRunner().
		OnDynamic("alias list maven", func() core.ProcessOutput { return core.ProcessOutput{Stdout: aliases.Load().(string)} }).
		OnDynamic("alias unset maven lts", func() core.ProcessOutput {
			aliases.Store("")
			return core.ProcessOutput{}
		})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.button("Options")
	ta.until("the alias", func() bool { return ta.text("lts") })
	before := len(ta.runner.Calls("alias list maven"))
	ta.button("Remove lts")
	ta.until("what is said", func() bool { return ta.text("Removed alias lts") })
	ta.quiet("alias list maven", before)
	aliases.Store("maven@lts -> maven@3.9.16\n")
	ta.undoRefused("alias set", "Alias lts of maven")
}

// A tool that its project asks for again since it was removed is left as it is.
func TestUndoLeavesAToolThatTheProjectAsksForAgain(t *testing.T) {
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
			t.Error(err)
		}
	}
	runner := projectRunner().OnDynamic("unuse --project maven", func() core.ProcessOutput {
		write("[tools]\n")
		return core.ProcessOutput{}
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("maven 3.9.16") })
	before := len(ta.runner.Calls("current"))
	ta.button("Actions: maven")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("what is said", func() bool { return ta.shows("Removed maven from ") })
	ta.quiet("current", before)
	write("[tools]\nmaven = \"3.8.9\"\n")
	ta.undoRefused("use --project", "maven in my-app")
}

func TestUndoLeavesAProjectToolWithItsChangedUnlinkOption(t *testing.T) {
	folder := projectFolder(t, "[tools]\nmaven = { version = \"3.9.16\", unlink = true }\n")
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
			t.Error(err)
		}
	}
	runner := projectRunner().OnDynamic("unuse --project maven", func() core.ProcessOutput {
		write("[tools]\n")
		return core.ProcessOutput{}
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("maven 3.9.16") })
	before := len(ta.runner.Calls("current"))
	ta.button("Actions: maven")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("what is said", func() bool { return ta.shows("Removed maven from ") })
	ta.quiet("current", before)
	write("[tools]\nmaven = { version = \"3.9.16\", unlink = false }\n")
	ta.undoRefused("use --project", "maven in my-app")
}

// A value of the configuration that was set since it was reset is left as it is.
func TestUndoLeavesAValueOfTheConfigurationThatWasSetSince(t *testing.T) {
	var registry atomic.Value
	registry.Store("https://plugins.example")
	list := testsupport.FixtureOutput("config-list", 0)
	runner := testsupport.FixtureRunner().
		OnDynamic("config --list", func() core.ProcessOutput {
			output := list
			output.Stdout = strings.Replace(list.Stdout, "registry.address = ", "registry.address = "+registry.Load().(string), 1)
			return output
		}).
		OnDynamic("config --unset registry.address", func() core.ProcessOutput {
			registry.Store("")
			return core.ProcessOutput{}
		})
	ta := tallSettings(t, runner)
	var reset *kit.Node
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Name == "Reset to default Plugin registry" && n.Scope == "Plugin registry" {
			reset = n
		}
	}
	if reset == nil {
		t.Fatalf("no button that resets the registry: %q", ta.texts())
	}
	before := len(ta.runner.Calls("config --list"))
	ta.pressNode(reset)
	ta.until("what is said", func() bool { return ta.text("registry.address is back to its default") })
	ta.quiet("config --list", before)
	registry.Store("https://other.example")
	ta.undoRefused("config registry.address", "registry.address")
}

// held is the answer of a vfox command that runs until the test lets it end, which it does at the latest as it ends.
func held(t *testing.T, then func()) (respond func() core.ProcessOutput, release func()) {
	t.Helper()
	gate := make(chan struct{})
	release = sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	return func() core.ProcessOutput {
		<-gate
		if then != nil {
			then()
		}
		return core.ProcessOutput{}
	}, release
}

// ended waits until no task of the application waits or runs any more.
func (ta *testApp) ended() {
	ta.t.Helper()
	ta.until("the tasks to end", func() bool {
		return !slices.ContainsFunc(ta.app.workspace.Tasks.Tasks(), func(task *state.VfoxTask) bool { return task.Status().IsActive() })
	})
	ta.settle()
}

// globalMaven is a vfox whose global version of Maven can be given up, and what its list says of it.
func globalMaven(current *atomic.Value) *testsupport.FakeProcessRunner {
	current.Store("maven -> 3.9.16\nnodejs -> 24.11.1\n")
	return testsupport.FixtureRunner().
		OnDynamic("current", func() core.ProcessOutput { return core.ProcessOutput{Stdout: current.Load().(string)} }).
		OnDynamic("unuse --global maven", func() core.ProcessOutput {
			current.Store("nodejs -> 24.11.1\n")
			return core.ProcessOutput{}
		})
}

// stopUsingMaven gives up the global version of Maven, and waits for what offers to take that back.
func (ta *testApp) stopUsingMaven() {
	ta.t.Helper()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	before := len(ta.runner.Calls("current"))
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Stop using")
	ta.until("what is said", func() bool { return ta.text("maven has no global version now") })
	ta.quiet("current", before+1)
}

// What was asked for since and has not changed the value yet counts as a change: an Undo that was queued after it would
// undo it.
func TestUndoLeavesAGlobalVersionThatWaitsToBeSet(t *testing.T) {
	var current atomic.Value
	respond, release := held(t, func() { current.Store("maven -> 3.8.9\nnodejs -> 24.11.1\n") })
	runner := globalMaven(&current).OnDynamic("install --yes --use maven@3.8.9", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.stopUsingMaven()
	model := ta.app.model()
	command, err := model.Cli.InstallWithOptions("maven", "3.8.9", vfox.InstallOptions{Use: true})
	ta.app.runIn(model, command, err)
	ta.undoRefused("use --global", "Global version of maven")
	release()
	ta.ended()
	if calls := ta.runner.Calls("use --global"); len(calls) != 0 {
		t.Errorf("Undo overwrites what was asked for since: %v", calls)
	}
}

// What waits to change something else, as the installation or the removal of another version, leaves the Undo, which is
// queued after it.
func TestUndoIsQueuedAfterWhatChangesSomethingElse(t *testing.T) {
	var current atomic.Value
	respond, release := held(t, nil)
	runner := globalMaven(&current).OnDynamic("install --yes maven@3.7.0", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.stopUsingMaven()
	model := ta.app.model()
	command, err := model.Cli.Install("maven", "3.7.0")
	ta.app.runIn(model, command, err)
	command, err = model.Cli.Uninstall("maven", "3.8.9")
	ta.app.runIn(model, command, err)
	ta.button("Undo")
	ta.until("the switch to be queued", func() bool {
		return slices.ContainsFunc(ta.app.workspace.Tasks.Tasks(), func(task *state.VfoxTask) bool {
			return task.Command.Operation == vfox.OperationUse
		})
	})
	release()
	ta.until("the switch", func() bool { return len(ta.runner.Calls("use --global maven@3.9.16")) == 1 })
}

// An alias that waits to be set again, as another dialog asked, is left to that.
func TestUndoLeavesAnAliasThatWaitsToBeSet(t *testing.T) {
	var aliases atomic.Value
	aliases.Store("maven@lts -> maven@3.8.9\n")
	respond, release := held(t, func() { aliases.Store("maven@lts -> maven@3.9.16\n") })
	runner := testsupport.FixtureRunner().
		OnDynamic("alias list maven", func() core.ProcessOutput { return core.ProcessOutput{Stdout: aliases.Load().(string)} }).
		OnDynamic("alias unset maven lts", func() core.ProcessOutput {
			aliases.Store("")
			return core.ProcessOutput{}
		}).
		OnDynamic("alias set maven lts 3.9.16", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.button("Options")
	ta.until("the alias", func() bool { return ta.text("lts") })
	before := len(ta.runner.Calls("alias list maven"))
	ta.button("Remove lts")
	ta.until("what is said", func() bool { return ta.text("Removed alias lts") })
	ta.quiet("alias list maven", before)
	model := ta.app.model()
	command, err := model.Cli.AliasSet("maven", "lts", "3.9.16")
	ta.app.runIn(model, command, err)
	ta.undoRefused("alias set maven lts 3.8.9", "Alias lts of maven")
	release()
	ta.ended()
	if calls := ta.runner.Calls("alias set maven lts 3.8.9"); len(calls) != 0 {
		t.Errorf("Undo overwrites what was asked for since: %v", calls)
	}
}

// A tool that waits to be asked for again by its project is left to that.
func TestUndoLeavesAToolThatWaitsToBeAskedFor(t *testing.T) {
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
			t.Error(err)
		}
	}
	respond, release := held(t, func() { write("[tools]\nmaven = \"3.8.9\"\n") })
	runner := projectRunner().OnDynamic("unuse --project maven", func() core.ProcessOutput {
		write("[tools]\n")
		return core.ProcessOutput{}
	}).OnDynamic("use --project maven@3.8.9", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("maven 3.9.16") })
	before := len(ta.runner.Calls("current"))
	ta.button("Actions: maven")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("what is said", func() bool { return ta.shows("Removed maven from ") })
	ta.quiet("current", before)
	model := ta.app.model()
	command, err := model.Cli.Use("maven", "3.8.9", core.UseScopeProject, folder)
	ta.app.runIn(model, command, err)
	ta.undoRefused("use --project maven@3.9.16", "maven in my-app")
	release()
	ta.ended()
	if calls := ta.runner.Calls("use --project maven@3.9.16"); len(calls) != 0 {
		t.Errorf("Undo overwrites what was asked for since: %v", calls)
	}
}

// A value of the configuration that is being saved is left to that.
func TestUndoLeavesAValueOfTheConfigurationThatIsBeingSaved(t *testing.T) {
	var registry atomic.Value
	registry.Store("https://plugins.example")
	list := testsupport.FixtureOutput("config-list", 0)
	respond, release := held(t, func() { registry.Store("https://other.example") })
	runner := testsupport.FixtureRunner().
		OnDynamic("config --list", func() core.ProcessOutput {
			output := list
			output.Stdout = strings.Replace(list.Stdout, "registry.address = ", "registry.address = "+registry.Load().(string), 1)
			return output
		}).
		OnDynamic("config --unset registry.address", func() core.ProcessOutput {
			registry.Store("")
			return core.ProcessOutput{}
		}).
		OnDynamic("config registry.address https://other.example", respond)
	ta := tallSettings(t, runner)
	var reset *kit.Node
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Name == "Reset to default Plugin registry" && n.Scope == "Plugin registry" {
			reset = n
		}
	}
	if reset == nil {
		t.Fatalf("no button that resets the registry: %q", ta.texts())
	}
	before := len(ta.runner.Calls("config --list"))
	ta.pressNode(reset)
	ta.until("what is said", func() bool { return ta.text("registry.address is back to its default") })
	ta.quiet("config --list", before)
	config := ta.app.model().VfoxConfig
	ta.app.saveConfig(ta.app.model(), func() error { return config.Set("registry.address", "https://other.example") }, nil)
	ta.until("the value to be saved", func() bool { return config.IsSaving("registry.address") })
	ta.undoRefused("config registry.address https://plugins.example", "registry.address")
	release()
	ta.until("the value", func() bool { return !config.IsSaving("registry.address") })
	if calls := ta.runner.Calls("config registry.address https://plugins.example"); len(calls) != 0 {
		t.Errorf("Undo overwrites what was asked for since: %v", calls)
	}
}

// An Undo reads the value as it is once nothing newer reads it: the Undo of the first of two removals from a project,
// whose read the second removal replaced, is not refused though nothing changed its tool since.
func TestTheUndoOfTheFirstOfTwoRemovalsPutsItsToolBack(t *testing.T) {
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\nnodejs = \"24.11.1\"\n")
	var mu sync.Mutex
	var gates []chan struct{}
	slow := false
	runner := projectRunner().OnDirectory("current --json", func(directory string) core.ProcessOutput {
		mu.Lock()
		var gate chan struct{}
		if slow {
			gate = make(chan struct{})
			gates = append(gates, gate)
		}
		mu.Unlock()
		if gate != nil {
			<-gate
		}
		content, _ := os.ReadFile(filepath.Join(directory, ".vfox.toml")) //nolint:gosec // The file of the test.
		var tools []string
		if strings.Contains(string(content), "maven") {
			tools = append(tools, `{"sdk":"maven","required":"3.9.16","scope":"project","installed":true,"active":"3.9.16"}`)
		}
		if strings.Contains(string(content), "nodejs") {
			tools = append(tools, `{"sdk":"nodejs","required":"24.11.1","scope":"project","installed":true,"active":"24.11.1"}`)
		}
		return core.ProcessOutput{Stdout: `{"sdks":[` + strings.Join(tools, ",") + `]}`}
	})
	write := func(content string) func() core.ProcessOutput {
		return func() core.ProcessOutput {
			if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
				t.Error(err)
			}
			return core.ProcessOutput{}
		}
	}
	runner.OnDynamic("unuse --project maven", write("[tools]\nnodejs = \"24.11.1\"\n"))
	runner.OnDynamic("unuse --project nodejs", write("[tools]\n"))
	asked := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(gates)
	}
	released := 0
	// release answers what was asked, in the order that it was asked in.
	release := func() {
		for ; released < asked(); released++ {
			mu.Lock()
			gate := gates[released]
			mu.Unlock()
			close(gate)
			time.Sleep(50 * time.Millisecond)
		}
	}
	t.Cleanup(func() {
		mu.Lock()
		slow = false
		mu.Unlock()
		release()
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tools", func() bool { return ta.text("maven 3.9.16") && ta.text("nodejs 24.11.1") })
	mu.Lock()
	slow = true
	mu.Unlock()
	ta.button("Actions: maven")
	ta.click(kit.RoleMenuItem, "Remove from project")
	// The project is read again for the page and for what the Undo compares with.
	ta.until("the first removal to be said", func() bool { return ta.shows("Removed maven from ") && asked() >= 2 })
	before := asked()
	ta.button("Actions: nodejs")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("the second removal to be said", func() bool { return ta.shows("Removed nodejs from ") && asked() >= before+2 })
	release()
	ta.settle()
	var undo *kit.Node
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && strings.HasPrefix(n.Text, "Removed maven from ") {
			for _, other := range ta.nodes() {
				near := func(node *kit.Node) float64 { return math.Abs(float64(node.Rect.Y - n.Rect.Y)) }
				if other.Role == kit.RoleButton && other.Name == "Undo" && (undo == nil || near(other) < near(undo)) {
					undo = other
				}
			}
		}
	}
	if undo == nil {
		t.Fatalf("no Undo of the first removal: %q", ta.texts())
	}
	mu.Lock()
	slow = false
	mu.Unlock()
	ta.pressNode(undo)
	ta.until("the outcome", func() bool {
		return ta.shows("Not undone: it was changed since") || len(ta.runner.Calls("use --project maven@3.9.16")) == 1
	})
	if ta.shows("Not undone: it was changed since") {
		t.Errorf("the first Undo is refused though nothing changed maven since")
	}
}

// What was asked for before the action and had not run yet is what the action took away: Undo writes that back, and not
// what was shown, which would drop the person's last choice. Where it failed, what was shown is what was there.
func TestUndoPutsBackTheGlobalVersionThatWasAskedForBefore(t *testing.T) {
	// The command that puts the version back, and how many times it has been run then: the one that was asked for before
	// has run once already.
	for _, run := range []struct {
		name  string
		fails bool
		back  string
		times int
	}{{"done", false, "3.8.9", 2}, {"failed", true, "3.9.16", 1}} {
		t.Run(run.name, func(t *testing.T) {
			var current atomic.Value
			gate := make(chan struct{})
			release := sync.OnceFunc(func() { close(gate) })
			t.Cleanup(release)
			runner := globalMaven(&current).OnDynamic("use --global maven@3.8.9", func() core.ProcessOutput {
				<-gate
				if run.fails {
					return core.ProcessOutput{ExitCode: 1, Stderr: "version not found\n"}
				}
				current.Store("maven -> 3.8.9\nnodejs -> 24.11.1\n")
				return core.ProcessOutput{}
			}).On("use --global maven@3.9.16", core.ProcessOutput{})
			ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.openPlugin("maven")
			ta.until("the versions", func() bool { return ta.text("3.9.16") })
			model := ta.app.model()
			command, err := model.Cli.Use("maven", "3.8.9", core.UseScopeGlobal, "")
			ta.app.runIn(model, command, err)
			ta.settle()
			ta.button("More actions for 3.9.16")
			ta.click(kit.RoleMenuItem, "Stop using")
			before := len(ta.runner.Calls("current"))
			release()
			ta.until("what is said", func() bool { return ta.text("maven has no global version now") })
			ta.quiet("current", before+1)
			ta.button("Undo")
			ta.until("the version back", func() bool { return len(ta.runner.Calls("use --global maven@"+run.back)) == run.times })
		})
	}
}

// A terminal changed the global version before the action, and the page has not heard of it: the person gives up the
// version that the page shows, and Undo writes back the one that the command actually took.
func TestUndoPutsBackTheGlobalVersionTheComputerHad(t *testing.T) {
	var current atomic.Value
	runner := globalMaven(&current).On("use --global maven@30", core.ProcessOutput{})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	// A terminal chose 30, while the page still shows 3.9.16.
	current.Store("maven -> 30\nnodejs -> 24.11.1\n")
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Stop using")
	ta.until("what is said", func() bool { return ta.text("maven has no global version now") })
	ta.button("Undo")
	ta.until("the version back", func() bool { return len(ta.runner.Calls("use --global maven@30")) == 1 })
	if calls := ta.runner.Calls("use --global maven@3.9.16"); len(calls) != 0 {
		t.Errorf("Undo wrote back the version that the page showed: %v", calls)
	}
}

// The same of an alias: one that waits to be set to another version is put back as that one.
func TestUndoPutsBackTheAliasTargetThatWasAskedForBefore(t *testing.T) {
	var aliases atomic.Value
	aliases.Store("maven@lts -> maven@3.8.9\n")
	respond, release := held(t, func() { aliases.Store("maven@lts -> maven@3.9.16\n") })
	runner := testsupport.FixtureRunner().
		OnDynamic("alias list maven", func() core.ProcessOutput { return core.ProcessOutput{Stdout: aliases.Load().(string)} }).
		OnDynamic("alias unset maven lts", func() core.ProcessOutput {
			aliases.Store("")
			return core.ProcessOutput{}
		}).
		OnDynamic("alias set maven lts 3.9.16", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.button("Options")
	ta.until("the alias", func() bool { return ta.text("lts") })
	model := ta.app.model()
	command, err := model.Cli.AliasSet("maven", "lts", "3.9.16")
	ta.app.runIn(model, command, err)
	ta.settle()
	ta.button("Remove lts")
	before := len(ta.runner.Calls("alias list maven"))
	release()
	ta.until("what is said", func() bool { return ta.text("Removed alias lts") })
	ta.quiet("alias list maven", before)
	ta.button("Undo")
	ta.until("the alias back", func() bool { return len(ta.runner.Calls("alias set maven lts 3.9.16")) == 2 })
}

// The same of the tool of a project. Its row offers no removal while it follows a task, which a menu that was open as
// the task was queued, by another device, does all the same.
func TestUndoPutsBackTheToolThatWasAskedForBefore(t *testing.T) {
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
			t.Error(err)
		}
	}
	respond, release := held(t, func() { write("[tools]\nmaven = \"3.8.9\"\n") })
	runner := projectRunner().OnDynamic("unuse --project maven", func() core.ProcessOutput {
		write("[tools]\n")
		return core.ProcessOutput{}
	}).OnDynamic("use --project maven@3.8.9", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tool", func() bool { return ta.text("maven 3.9.16") })
	model := ta.app.model()
	command, err := model.Cli.Use("maven", "3.8.9", core.UseScopeProject, folder)
	ta.app.runIn(model, command, err)
	ta.settle()
	projectRows{app: ta.app, model: model}.Remove(folder, pages.Tool{Sdk: "maven", Required: "3.9.16", Current: "3.9.16", Plugin: true})
	before := len(ta.runner.Calls("current"))
	release()
	ta.until("what is said", func() bool { return ta.shows("Removed maven from ") })
	ta.quiet("current", before)
	ta.button("Undo")
	ta.until("the tool back", func() bool { return len(ta.runner.Calls("use --project maven@3.8.9")) == 2 })
}
