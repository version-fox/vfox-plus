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
	"os"
	"path/filepath"
	"slices"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// openCopy asks, from the menu of the version of Maven, for a copy of it.
func openCopy(ta *testApp, version string) {
	ta.t.Helper()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text(version) })
	ta.button("More actions for " + version)
	ta.click(kit.RoleMenuItem, "Install a copy…")
}

// fieldValue is what the text field of the name holds, as assistive technology reads it.
func (ta *testApp) fieldValue(name string) string {
	ta.t.Helper()
	info, ok := ta.tester.AccessByRole(mui.RoleTextField, name)
	if !ok {
		ta.t.Fatalf("no field %q: %q", name, ta.texts())
	}
	return info.Value
}

// dialogField is the text field of the dialog that is named name.
func (ta *testApp) dialogField(name string) *kit.Node {
	ta.t.Helper()
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleTextField && n.Modal && n.Name == name {
			return n
		}
	}
	ta.t.Fatalf("no field %q: %q", name, ta.texts())
	return nil
}

// A version is installed again under a name of its own, which a task says, with a name suggested that no version has.
func TestACopyOfAVersionIsInstalledUnderANameOfItsOwn(t *testing.T) {
	ta := defaultApp(t)
	openCopy(ta, "3.8.9")
	ta.mustText("Install a copy of maven 3.8.9")
	if got := ta.fieldValue("Name of the copy"); got != "3.8.9-copy" {
		t.Errorf("the name that is suggested is %q", got)
	}
	ta.button("Install copy")
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes --as 3.8.9-copy maven@3.8.9")) == 1 })
	ta.mustText("Install a copy of maven 3.8.9 as 3.8.9-copy")
	if got := ta.app.shell.destination.Peek(); got != destTasks {
		t.Errorf("the tasks show the installation, not %v", got)
	}
}

// What is typed is checked as it is typed: a name that is only a version number or that vfox takes for no folder says so,
// and nothing is installed.
func TestTheNameOfACopyIsCheckedAsItIsTyped(t *testing.T) {
	ta := defaultApp(t)
	openCopy(ta, "3.9.16")
	ta.fill(ta.dialogField("Name of the copy"), "3.9", false)
	ta.mustText("3.9 is only a version number: add letters, such as 3.9-copy.")
	ta.fill(ta.dialogField("Name of the copy"), "my copy", false)
	ta.mustContain("A version name has no spaces")
	ta.fill(ta.dialogField("Name of the copy"), "3.8.9", false)
	ta.mustText("3.8.9 is only a version number: add letters, such as 3.8.9-copy.")
	ta.button("Install copy")
	if calls := ta.runner.Calls("install"); len(calls) != 0 {
		t.Errorf("a name that vfox refuses is installed: %v", calls)
	}
}

// Installing by name takes the name of a copy too, folded until it is asked for.
func TestInstallingByNameCanNameACopy(t *testing.T) {
	ta := defaultApp(t)
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	d := ta.app.detailFor("maven")
	known, has := d.controller.Profile()
	ta.app.askInstallName("maven", known, has, "3.9.9")
	ta.settle()
	ta.button("Install as a copy…")
	if got := ta.fieldValue("Name of the copy"); got != "3.9.9-copy" {
		t.Errorf("the name that is suggested is %q", got)
	}
	ta.button("Install")
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes --as 3.9.9-copy maven@3.9.9")) == 1 })
}

// A vfox that is read only offers no copy.
func TestAVfoxThatIsReadOnlyOffersNoCopy(t *testing.T) {
	runner := testsupport.FixtureRunner().On("--version", core.ProcessOutput{Stdout: "vfox version 1.0.13\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.8.9") })
	ta.button("More actions for 3.8.9")
	if _, ok := ta.find(kit.RoleMenuItem, "Install a copy…"); ok {
		t.Errorf("a read-only vfox offers a copy: %q", ta.texts())
	}
}

// Where the plugin says where the headers and the libraries of a version are, each folder is copied from the menu of the
// version, and one that it reports none of says so; a plugin without the hook offers neither.
func TestTheIncludeAndLibFoldersOfAVersionAreCopied(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("include-path maven@3.9.16", core.ProcessOutput{Stdout: "/home/u/.vfox/sdks/maven/include\n"}).
		On("lib-path maven@3.9.16", core.ProcessOutput{ExitCode: 1, Stderr: "the plugin does not report one\n"})
	home := t.TempDir()
	hook := filepath.Join(home, ".vfox", "plugin", "maven", "hooks", "paths.lua")
	if err := os.MkdirAll(filepath.Dir(hook), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("function PLUGIN:Paths(ctx) return {} end\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ta := newTestAppAt(t, home, "linux", runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the files of the plugin", func() bool { return ta.app.detailFor("maven").controller.Files.HasValue() })
	ta.settle()
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Copy include folder")
	ta.until("the folder", func() bool { return slices.Contains(ta.desktop.copied, "/home/u/.vfox/sdks/maven/include") })
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Copy lib folder")
	ta.until("what is said", func() bool { return ta.text("The plugin reports no such folder for this version.") })

	without := defaultApp(t)
	without.openPlugin("maven")
	without.until("the files of the plugin", func() bool { return without.app.detailFor("maven").controller.Files.HasValue() })
	without.settle()
	without.button("More actions for 3.9.16")
	if _, ok := without.find(kit.RoleMenuItem, "Copy include folder"); ok {
		t.Errorf("a plugin without the Paths hook offers its folders: %q", without.texts())
	}
}

// A version of the list of those to download that is installed offers a copy of it.
func TestAnInstalledVersionOfTheListToDownloadOffersACopy(t *testing.T) {
	ta := defaultApp(t)
	ta.openAvailable("maven")
	ta.button("Install a copy of maven 3.9.16")
	ta.mustText("Install a copy of maven 3.9.16")
	if got := ta.fieldValue("Name of the copy"); got != "3.9.16-copy" {
		t.Errorf("the name that is suggested is %q", got)
	}
}
