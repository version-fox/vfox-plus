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
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The icon buttons that every row of a list has are alike, so the tooltip of each says what it does, and its name which row it is
// of: assistive technology reads the name, and a person who hears "Change" for each row cannot tell which of them the button changes.

// mustBeNamedApart fails unless the screen has a button of each name, with the tooltip that says what it does, and none that is
// named by the tooltip alone, as the rows would all be.
func (ta *testApp) mustBeNamedApart(tooltip string, names ...string) {
	ta.t.Helper()
	for _, name := range names {
		button, ok := ta.find(kit.RoleButton, name)
		if !ok {
			ta.t.Errorf("no button is named %q: %q", name, ta.texts())
			continue
		}
		if button.Tooltip != tooltip {
			ta.t.Errorf("the tooltip of %q is %q, and says what the button does: %q", name, button.Tooltip, tooltip)
		}
	}
	// The tooltip alone is the name of none: a button that starts with it, as "Change Download mirror" does, is named apart.
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Name == tooltip {
			ta.t.Errorf("a button is named by its tooltip, %q, which every row has", tooltip)
		}
	}
}

// The variables of a plugin are changed, and its aliases removed, by a button in each row.
func TestTheButtonsOfTheRowsOfTheOptionsOfAPluginAreNamedByTheRow(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("alias list nodejs", core.ProcessOutput{Stdout: "nodejs@lts -> nodejs@22.21.0\nnodejs@stable -> nodejs@24.11.1\n"})
	// Tall enough for all the rows to be drawn, which the buttons of the rows that are out of view are not.
	ta := newTestApp(t, runner, windowWidth, 2400, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("nodejs")
	ta.openOptionsTab()
	ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.until("the aliases", func() bool { return ta.text("lts") && ta.text("stable") })
	ta.loaded()
	ta.mustBeNamedApart("Change", "Change Download mirror", "Change C library")
	ta.mustBeNamedApart("Remove", "Remove lts", "Remove stable")
}

// Every row of the list of the tasks can show its output, and copy it.
func TestTheButtonThatCopiesTheOutputOfATaskIsNamedByTheTask(t *testing.T) {
	runner := testsupport.FixtureRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	runner.On("update java", core.ProcessOutput{ExitCode: 1, Stderr: "java plugin not installed\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	t.Cleanup(func() { process.Exit(0) })
	command, err := ta.app.model().Cli.Install("maven", "3.9.16")
	if err != nil {
		t.Fatal(err)
	}
	ta.app.model().Run(command)
	update, err := ta.app.model().Cli.UpdatePlugin("java")
	if err != nil {
		t.Fatal(err)
	}
	ta.app.model().Run(update)
	ta.openTasks()
	ta.buttonNear("Install maven@3.9.16", "Show output")
	ta.buttonNear("Update plugin java", "Show output")
	ta.mustBeNamedApart("Copy output", "Copy output Install maven@3.9.16", "Copy output Update plugin java")
}

// Every card of the registry has the buttons that open the homepage of its plugin, and that add it, or say that it is added and open it.
func TestTheButtonsOfTheCardsOfThePluginsAreNamedByThePlugin(t *testing.T) {
	ta := defaultApp(t)
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	// One card at a time, as the search narrows the grid to it.
	for _, c := range []struct{ query, tooltip, name string }{
		{"clang", "Add", "Add clang"},
		{"dotnet", "Add", "Add dotnet"},
		{"maven", "Added", "Added maven"},
	} {
		ta.app.pages.pluginsQuery.Set(c.query)
		ta.settle()
		ta.mustBeNamedApart(c.tooltip, c.name)
		if c.tooltip == "Add" {
			ta.mustBeNamedApart("Open homepage", "Open homepage "+c.query)
		}
	}
	if strings.Contains(strings.Join(ta.texts(), "\n"), "No plugin matches") {
		t.Error("the search that was made last finds no plugin")
	}
}
