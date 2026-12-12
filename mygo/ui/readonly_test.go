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
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// A vfox that is too old is only read: what would change something with it is inert, or not offered, and the banner says
// why and offers to upgrade, instead of refusing once pressed.
func TestAVfoxThatIsReadOnlyOffersNoChange(t *testing.T) {
	runner := testsupport.FixtureRunner().On("--version", core.ProcessOutput{Stdout: "vfox version 1.0.13\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	disabled := func(role mui.AccessRole, name string) {
		t.Helper()
		info, ok := ta.tester.AccessByRole(role, name)
		switch {
		case !ok:
			t.Errorf("no %q: %q", name, ta.texts())
		case !info.Disabled:
			t.Errorf("%q can be pressed", name)
		}
	}
	ta.button("Toolchain")
	disabled(mui.RoleButton, "Update all plugins")
	ta.item("maven")
	ta.until("the versions", func() bool { return ta.text("3.8.9") })
	disabled(mui.RoleButton, "Update plugin")
	ta.mustText("Browse versions")
	if ta.text("Add version") {
		t.Error("a read-only vfox offers to add a version")
	}
	disabled(mui.RoleButton, "Use")
	ta.button("More actions for 3.8.9")
	for _, entry := range []string{"Install a copy…", "Reinstall", "Name alias…", "Uninstall"} {
		if _, ok := ta.find(kit.RoleMenuItem, entry); ok {
			t.Errorf("the menu of a version offers %q", entry)
		}
	}
	ta.tester.Key(0, mui.KeyEscape)
	ta.settle()
	ta.button("Options")
	ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.settle()
	if ta.text("Aliases") {
		t.Errorf("aliases that vfox does not list show: %q", ta.texts())
	}
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	disabled(mui.RoleButton, "Add from source…")
	ta.openSettings()
	ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.settle()
	disabled(mui.RoleSwitch, "Download through a proxy")
}

// A task is not run again where vfox is only read: what the person is told is why, instead.
func TestATaskIsNotRetriedWhereVfoxIsReadOnly(t *testing.T) {
	var version atomic.Value
	version.Store(testsupport.FixtureOutput("version", 0))
	runner := testsupport.FixtureRunner().
		OnDynamic("--version", func() core.ProcessOutput { return version.Load().(core.ProcessOutput) }).
		On("install --yes maven@3.7.0", core.ProcessOutput{ExitCode: 1, Stderr: "no such version"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	command, err := model.Cli.Install("maven", "3.7.0")
	ta.app.runIn(model, command, err)
	ta.ended()
	version.Store(core.ProcessOutput{Stdout: "vfox version 1.0.13\n"})
	go model.Vfox.Check()
	ta.until("the older vfox", func() bool { return model.Vfox.Availability() == state.VfoxOutdated })
	ta.app.showTasks()
	ta.settle()
	ta.button("Retry")
	ta.until("why not", func() bool { return ta.text(ta.app.T("environmentReadOnly")) })
	for range 20 {
		time.Sleep(5 * time.Millisecond)
		ta.settle()
	}
	if tasks := ta.app.workspace.Tasks.Tasks(); len(tasks) != 1 {
		t.Errorf("%d tasks: a read-only vfox took the task again", len(tasks))
	}
}
