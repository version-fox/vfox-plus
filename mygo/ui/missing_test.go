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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// globalMissingApp is the application of a computer whose global settings ask for a Maven that is not installed.
func globalMissingApp(t *testing.T) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner().On("current", testsupport.FixtureOutput("current-missing", 0))
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	return ta
}

// A version that the global settings ask for and that is not installed is marked on the row of its plugin, and the
// header of the plugin says so and installs it.
func TestAGlobalVersionThatIsMissingIsTaggedAndInstalledFromItsPage(t *testing.T) {
	ta := globalMissingApp(t)
	ta.button("Toolchain")
	ta.until("the tag on the row", func() bool { return ta.text("Missing 9.9.9") })
	if _, ok := ta.listItem("maven, Missing 9.9.9"); !ok {
		t.Errorf("assistive technology is told of the missing version: %q", ta.texts())
	}
	ta.item("maven, Missing 9.9.9")
	ta.settle()
	ta.mustText("9.9.9 is set globally but not installed")
	ta.button("Install")
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes maven@9.9.9")) == 1 })
}

// The overview lists the global versions that are not installed among what needs attention, and installs them.
func TestTheOverviewInstallsTheGlobalVersionsThatAreMissing(t *testing.T) {
	ta := globalMissingApp(t)
	ta.until("the notice", func() bool { return ta.text("A global version is not installed") })
	ta.mustText("maven 9.9.9\nNew terminals have no version of these SDKs.")
	if _, ok := ta.listItem("A global version is not installed, maven 9.9.9"); !ok {
		t.Fatalf("no row of the notice: %q", ta.texts())
	}
	ta.button("Install")
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes maven@9.9.9")) == 1 })
}

// A press on the notice of a missing version opens the page of its plugin.
func TestTheNoticeOfAMissingVersionOpensItsPlugin(t *testing.T) {
	ta := globalMissingApp(t)
	ta.until("the notice", func() bool { return ta.text("A global version is not installed") })
	ta.item("A global version is not installed, maven 9.9.9")
	ta.settle()
	if got := ta.app.shell.selectedSdk.Peek(); ta.app.shell.destination.Peek() != destToolchain || got != "maven" {
		t.Errorf("the notice opens %v, %q", ta.app.shell.destination.Peek(), got)
	}
	if _, ok := ta.find(kit.RoleButton, "Install"); !ok {
		t.Errorf("the header installs the version: %q", ta.texts())
	}
}

// While the installation that also switches to the missing version runs, it is neither offered nor queued again.
func TestAMissingVersionBeingInstalledAndUsedIsNotInstalledAgain(t *testing.T) {
	respond, _ := held(t, nil)
	runner := testsupport.FixtureRunner().On("current", testsupport.FixtureOutput("current-missing", 0)).
		OnDynamic("install --yes --use maven@9.9.9", respond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	command, err := model.Cli.InstallWithOptions("maven", "9.9.9", vfox.InstallOptions{Use: true})
	ta.app.runIn(model, command, err)
	ta.until("the installation to run", func() bool { return len(ta.runner.Calls("install --yes --use maven@9.9.9")) == 1 })
	ta.until("the notice", func() bool { return ta.text("A global version is not installed") })
	if button, ok := ta.find(kit.RoleButton, "Install"); ok && button.Enabled {
		t.Errorf("the overview installs it again: %q", ta.texts())
	}
	ta.button("Toolchain")
	ta.item("maven, Missing 9.9.9")
	ta.settle()
	if _, ok := ta.find(kit.RoleButton, "Install"); ok {
		t.Errorf("the header installs it again: %q", ta.texts())
	}
}
