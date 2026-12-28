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
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakeshells"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

func (ta *testApp) item(name string) { ta.t.Helper(); ta.click(kit.RoleListItem, name) }

// openRegistry goes to the registry of the plugins, in the toolchain.
func (ta *testApp) openRegistry() {
	ta.t.Helper()
	ta.button("Toolchain")
	ta.button("Add plugin")
}

// openTasks shows the list of the tasks, as the dock and the overview do.
func (ta *testApp) openTasks() {
	ta.t.Helper()
	ta.app.showTasks()
	ta.settle()
}

// buttonNear clicks the button in the list item that is called row.
func (ta *testApp) buttonNear(row, name string) {
	ta.t.Helper()
	// A button of a row says which row it is of ("Show output Install maven@3.9.16"): the name it is found by is its start,
	// where no button in the row has the name exactly.
	named := func(n *kit.Node, exact bool) bool {
		if n.Role != kit.RoleButton {
			return false
		}
		if exact {
			return n.Name == name
		}
		return strings.HasPrefix(n.Name, name+" ")
	}
	if _, ok := ta.inRow(row, func(n *kit.Node) bool { return named(n, true) || named(n, false) }); !ok {
		ta.t.Fatalf("no button %q next to %q: %q", name, row, ta.texts())
	}
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) {
		for _, exact := range []bool{true, false} {
			for _, n := range nodes {
				if named(n, exact) && n.Scope == row {
					return n, true
				}
			}
		}
		return nil, false
	}) {
		ta.t.Fatalf("no button %q next to %q: %q", name, row, ta.texts())
	}
	ta.settle()
}

// fieldIn finds the text field of the list item with the name.
func (ta *testApp) fieldIn(name string) (*kit.Node, bool) {
	return ta.inRow(name, func(n *kit.Node) bool { return n.Role == kit.RoleTextField })
}

// inRow finds a widget in the list item called row, the first that is reports. What a row that is scrolled out of view
// holds is not drawn, and not known to be in it: a person scrolls to the row first, as inRow does.
func (ta *testApp) inRow(row string, is func(*kit.Node) bool) (*kit.Node, bool) {
	look := func() (*kit.Node, bool) {
		for _, n := range ta.nodes() {
			if n.Scope == row && is(n) {
				return n, true
			}
		}
		return nil, false
	}
	if n, ok := look(); ok {
		return n, true
	}
	item, ok := ta.find(kit.RoleListItem, row)
	if !ok || item.Visible() || !item.El.Valid() {
		return nil, false
	}
	item.El.ScrollIntoView(mui.ScrollIntoViewOptions{Align: s.Center})
	ta.tester.Frame()
	ta.tester.Frame()
	return look()
}

// fill puts text into a field, as a person does who clicks into it, selects what it holds and types, and lets the
// interface react; submit presses Enter after.
func (ta *testApp) fill(n *kit.Node, text string, submit bool) {
	ta.t.Helper()
	if n == nil {
		ta.t.Fatalf("nothing to fill in (%q)", ta.texts())
	}
	ta.focusField(n)
	ta.tester.Command("selectAll")
	if text == "" {
		ta.tester.Key(0, mui.KeyBackspace)
	} else {
		ta.tester.Type(text)
	}
	if submit {
		ta.tester.Key(0, mui.KeyEnter)
	}
	ta.settle()
}

// focusField gives the field of n the focus, as a click into it does.
func (ta *testApp) focusField(n *kit.Node) {
	ta.t.Helper()
	role, name, scope := n.Role, n.Name, n.Scope
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) {
		for _, other := range nodes {
			if sameWidget(n, other) || other.Role == role && other.Name == name && other.Scope == scope {
				return other, true
			}
		}
		return nil, false
	}) {
		ta.t.Fatalf("no field %q in %q to click into: %q", name, scope, ta.texts())
	}
	ta.tester.Frame()
}

func TestTheOverviewShowsWhatIsInUseAndItsShells(t *testing.T) {
	ta := defaultApp(t)
	ta.button("List")
	ta.until("the shells", func() bool { return ta.text("Terminals") && ta.text("Bash 5.2.37") })
	for _, text := range []string{"Overview", "In use", "maven", "nodejs"} {
		ta.mustText(text)
	}
	if ta.text("vfox 1.1.1 · /usr/bin/vfox") {
		t.Errorf("the page has no subtitle that names the version and the executable: %q", ta.texts())
	}
	// The counts of what the lists hold, and the shortcuts to what the navigation reaches, are not on the page.
	for _, text := range []string{"Installed versions", "Add more SDKs", "vfox documentation"} {
		if ta.text(text) {
			t.Errorf("the overview says %q", text)
		}
	}
	// A shell shows how it is activated once it is opened.
	if ta.text(`eval "$(vfox activate bash)"`) {
		t.Error("a shell that is not open shows its activation")
	}
	ta.button("How to activate Bash")
	ta.mustText("Add this line to /home/u/.bashrc so that new shells use the versions chosen here.")
	ta.mustText(`eval "$(vfox activate bash)"`)
	ta.button("Copy")
	if len(ta.desktop.copied) != 1 || ta.desktop.copied[0] != `eval "$(vfox activate bash)"` {
		t.Errorf("the activation command is copied, got %q", ta.desktop.copied)
	}
	ta.mustText("Copied to the clipboard")
	ta.snapshot("overview")
	// The other shells say where they are activated, and close the one open.
	ta.button("How to activate Zsh")
	ta.mustText("Activated in /home/u/.zshrc")
	if ta.text(`eval "$(vfox activate bash)"`) {
		t.Error("two shells are open")
	}
	// The refresh of the page is in its header, which the shells scrolled out of view: the shells have a refresh of their own,
	// which a person who scrolls back up passes.
	ta.tester.Scroll(mui.Point{X: windowWidth / 2, Y: windowHeight / 2}, 0, -10*windowHeight)
	ta.settle()
	ta.button("Refresh")
	ta.until("the SDKs to be listed again", func() bool { return len(ta.runner.Calls("list")) >= 2 })
}

// Activating a shell asks first, saying which file changes, writes it, and the
// shell then says that vfox is activated.
func TestTheOverviewActivatesAShellOnceAsked(t *testing.T) {
	ta := defaultApp(t)
	ta.until("the shells", func() bool { return ta.text("Bash 5.2.37") })
	ta.button("Activate")
	ta.mustText("Activate vfox in Bash?")
	ta.mustText("vfox+ adds this line to the end of /home/u/.bashrc. Nothing else in it changes.")
	ta.mustText(`eval "$(vfox activate bash)"`)
	ta.snapshot("shell-activate")
	finder, ok := ta.shells(env.LocalID).(*fakeshells.Finder)
	if !ok || len(finder.Activated()) != 0 {
		t.Fatalf("the shell was activated before the question was answered: %v", finder)
	}
	ta.button("Activate")
	ta.until("the activation", func() bool { return ta.text("Activated: new windows of Bash use the versions chosen here.") })
	if got := finder.Activated(); !reflect.DeepEqual(got, []string{"bash:/usr/bin/bash"}) {
		t.Errorf("activated %q", got)
	}
	ta.until("the shells after it", func() bool { _, again := ta.find(kit.RoleListItem, "Bash 5.2.37, Activated"); return again })
	// A failure says why.
	finder.Fail(errors.New("the file is read only"))
	ta.button("Activate")
	ta.button("Activate")
	ta.until("the failure", func() bool {
		return ta.text("Cannot activate vfox in Nushell 0.109.1: the file is read only") || ta.text("Cannot activate vfox in Nushell: the file is read only")
	})
}

func TestTheOverviewOfWindowsListsItsShells(t *testing.T) {
	ta := newTestAppOn(t, "windows", testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.until("the shells", func() bool { return ta.text("Ubuntu (WSL)") })
	for _, text := range []string{"PowerShell 7 7.5.4", "Windows PowerShell 5.1", "Command Prompt", "Git Bash 2.51.0"} {
		ta.mustText(text)
	}
	ta.snapshot("overview-windows-shells")
	// cmd needs no activation for the global versions, and says how Clink activates it.
	ta.button("How to activate Command Prompt")
	ta.mustText("Only global versions reach cmd; project and session versions need Clink.")
	ta.mustText("Run this to find the scripts folder, put clink_vfox.lua into it and restart Clink.")
	ta.mustText("clink info | findstr scripts")
	ta.button("Get clink_vfox.lua")
	if want := []string{"https://github.com/version-fox/vfox/blob/main/internal/shell/clink_vfox.lua"}; !reflect.DeepEqual(ta.desktop.opened, want) {
		t.Errorf("the script of vfox for Clink is opened, got %q", ta.desktop.opened)
	}
	// Git Bash says what login shells and its window need.
	ta.button("How to activate Git Bash")
	ta.mustText(`Login shells do not read ~/.bashrc. Add this line to C:\Users\u\.bash_profile:`)
	ta.mustText(`test -f ~/.bashrc && . ~/.bashrc`)
}

// The shells that are not there are offered after those that are, folded away, with
// their official pages and the commands that install them.
func TestTheOverviewOffersTheShellsThatAreNotThere(t *testing.T) {
	ta := defaultApp(t)
	ta.until("the shells", func() bool { return ta.text("More shells") })
	ta.mustText("fish, PowerShell")
	if ta.text("sudo apt install fish") {
		t.Error("the shells that are not there are shown before a person asks")
	}
	ta.item("More shells, fish, PowerShell")
	ta.mustText("sudo apt install fish")
	ta.mustText("Installed from Microsoft's package repository")
	ta.reveal(kit.RoleButton, "More shells")
	ta.reveal(kit.RoleButton, "Download")
	ta.snapshot("overview-more-shells")
	ta.buttonNear("fish", "Download")
	ta.buttonNear("PowerShell", "Download")
	if want := []string{
		"https://fishshell.com/", "https://learn.microsoft.com/powershell/scripting/install/install-ubuntu",
	}; !reflect.DeepEqual(ta.desktop.opened, want) {
		t.Errorf("the official pages are opened, got %q", ta.desktop.opened)
	}
	ta.buttonNear("fish", "Copy")
	if !reflect.DeepEqual(ta.desktop.copied, []string{"sudo apt install fish"}) {
		t.Errorf("the command is copied, got %q", ta.desktop.copied)
	}
	ta.mustText("Copied to the clipboard")
	// A press folds them away again.
	ta.button("More shells")
	if ta.text("sudo apt install fish") {
		t.Error("the shells stay open")
	}
}

// Windows offers Nushell, and Clink for the Command Prompt that is without it,
// with what vfox needs of them.
func TestTheOverviewOfWindowsOffersTheShellsThatAreNotThere(t *testing.T) {
	ta := newTestAppOn(t, "windows", testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.until("the shells", func() bool { return ta.text("More shells") })
	ta.button("More shells")
	for _, text := range []string{
		"Nushell, Clink", "winget install Nushell.Nushell", "Version 0.106.0 or newer",
		"For Command Prompt · Version 1.3.10 or newer", "winget install --id chrisant996.Clink -e",
	} {
		ta.mustText(text)
	}
	ta.reveal(kit.RoleButton, "Download")
	ta.snapshot("overview-windows-more-shells")
	ta.buttonNear("Clink", "Download")
	if want := []string{"https://chrisant996.github.io/clink/"}; !reflect.DeepEqual(ta.desktop.opened, want) {
		t.Errorf("the page of Clink is opened, got %q", ta.desktop.opened)
	}
}

// The tester draws in memory, as a window does where no GPU works, and the transitions
// that scale then only fade (kit.Env.Software).
func TestAWindowDrawnByTheCPUTellsItsTransitionsToOnlyFade(t *testing.T) {
	ta := defaultApp(t)
	if !ta.app.env.Software.Peek() {
		t.Error("the painter says that nothing accelerates the frame, and the environment follows it")
	}
}

func TestTheDefaultSdkIsTheFirstInUseOrElseTheFirst(t *testing.T) {
	sdks := []core.InstalledSdk{{Name: "a"}, {Name: "b", HasCurrent: true}, {Name: "c", HasCurrent: true}}
	if got := defaultSdk(sdks); got != "b" {
		t.Errorf("the plugin in use is open: %q", got)
	}
	if got := defaultSdk(sdks[:1]); got != "a" {
		t.Errorf("with none in use, the first is open: %q", got)
	}
}

func TestTheToolchainOpensAPluginNextToTheListAndTheChoiceOfTheUserWins(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	// Nothing was chosen: the first plugin that has a version in use is open, and is the one that the list marks.
	ta.mustSay("Versions (2)")
	ta.until("the details of maven", func() bool { return ta.app.pages.detail != nil && ta.app.pages.detail.name == "maven" })
	if ta.app.shell.selectedSdk.Peek() != "" {
		t.Errorf("the page opens a plugin without making it the choice: %q", ta.app.shell.selectedSdk.Peek())
	}
	ta.item("nodejs")
	ta.until("the details of nodejs", func() bool { return ta.app.pages.detail != nil && ta.app.pages.detail.name == "nodejs" })
	if ta.app.shell.selectedSdk.Peek() != "nodejs" {
		t.Errorf("the choice is kept: %q", ta.app.shell.selectedSdk.Peek())
	}
}

func TestTheRailNavigatesBetweenThePages(t *testing.T) {
	ta := defaultApp(t)
	for _, page := range [][2]string{
		{"Projects", "No projects yet"}, {"Toolchain", "Versions (2)"}, {"Settings", "Appearance"}, {"Overview", "In use"},
	} {
		ta.button(page[0])
		ta.mustSay(page[1])
	}
	// The registry of the plugins is a page of the toolchain, which its back button returns to.
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	ta.mustText("Add from source…")
	ta.button("Back")
	ta.mustSay("Versions (2)")
	// So does choosing the toolchain in the rail.
	ta.openRegistry()
	ta.button("Toolchain")
	ta.mustSay("Versions (2)")
	// The list of the tasks is over the page that it was opened from.
	ta.openTasks()
	ta.mustText("Nothing is running")
	ta.button("Back")
	ta.mustSay("Versions (2)")
	// The menu button shows the labels.
	ta.button("Show labels")
	if !ta.app.workspace.Settings.Settings().RailExpanded {
		t.Error("the rail is expanded")
	}
	ta.snapshot("rail-expanded")
	ta.button("Hide labels")
	if ta.app.workspace.Settings.Settings().RailExpanded {
		t.Error("the rail is collapsed again")
	}
}

func TestTheDockShowsTheWorkUntilAFailureIsSeen(t *testing.T) {
	runner := testsupport.FixtureRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	command, err := ta.app.model().Cli.Install("maven", "3.9.16")
	if err != nil {
		t.Fatal(err)
	}
	running := ta.app.model().Run(command)
	ta.settle()
	// The overview shows the work itself.
	ta.mustText("Activity")
	if _, ok := ta.find(kit.RoleButton, "View"); ok {
		t.Errorf("the overview has a dock: %q", ta.texts())
	}
	ta.button("Toolchain")
	process.WriteStderr("\rDownloading...  42% [===>  ]\r")
	ta.until("the progress", func() bool { progress, ok := running.Progress(); return ok && progress == 0.42 })
	ta.settle()
	ta.mustText("Install maven@3.9.16")
	ta.mustText("Downloading 42%")
	ta.snapshot("dock")
	ta.button("View")
	// The list says how far it has come as the web interface and the phone say it (pages.TaskInfo.StatusLine), the dock as they do.
	ta.mustText("Running · 42%")
	ta.button("Back")
	ta.mustSay("Versions (2)")
	process.Exit(1)
	ta.until("the failure", func() bool { return running.Status() == state.TaskFailed })
	ta.settle()
	ta.mustText("Install maven@3.9.16 failed")
	ta.snapshot("dock-failed")
	// The dock closes on its spring, and goes on saying the failure meanwhile.
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.settle()
	ta.click(kit.RoleButton, "Dismiss")
	if _, shown := ta.app.news(); shown {
		t.Error("a failure that was dismissed is still news")
	}
	ta.settle()
	if ta.text("Install maven@3.9.16 failed") {
		t.Errorf("the dock stays: %q", ta.texts())
	}
}

func TestTheSdkPageSearchesAndShowsTheVersionsOfThePluginThatWasChosen(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	for _, text := range []string{"maven", "mvn2", "nodejs", "24.11.1", "—"} {
		ta.mustText(text)
	}
	ta.snapshot("toolchain-list")
	ta.item("nodejs")
	ta.until("the plugin information", func() bool { _, ok := ta.app.detailFor("nodejs").controller.Info.Value(); return ok })
	ta.settle()
	ta.mustSay("Versions (2)")
	for _, text := range []string{"24.11.1", "22.21.0"} {
		ta.mustText(text)
	}
	// What the plugin says of itself is not repeated under its name, and the global version is a mark, named by its tip.
	for _, text := range []string{"Node.js runtime environment.", "Global", "Plugin 0.5.6"} {
		if ta.text(text) {
			t.Errorf("the header of the plugin says %q", text)
		}
	}
	ta.snapshot("toolchain")
	// The search narrows the list of plugins.
	ta.app.pages.sdksQuery.Set("mvn")
	ta.settle()
	if ta.text("24.11.1") && ta.app.shell.selectedSdk.Peek() == "" {
		t.Error("the search hides the other plugins")
	}
	ta.app.pages.sdksQuery.Set("zzz")
	ta.settle()
	ta.mustText("No plugin matches “zzz”.")
	ta.app.pages.sdksQuery.Set("")
	ta.settle()
	// Using another version.
	ta.button("Use")
	ta.until("the use task", func() bool { return len(ta.app.model().Tasks.Tasks()) == 1 })
	if got := ta.app.model().Tasks.Tasks()[0].Command.Operation; got != vfox.OperationUse {
		t.Errorf("got %v", got)
	}
	ta.until("the task to finish", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	if got := ta.app.model().Tasks.Tasks()[0].Status(); got != state.TaskSucceeded {
		t.Errorf("got %v", got)
	}
}

func TestTheVersionsThatCanBeInstalledAreFilteredAndInstalled(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.button("Add version")
	ta.until("the versions", func() bool { return ta.app.detailFor("nodejs").controller.Versions.HasValue() })
	ta.settle()
	ta.mustText("26.15.0")
	ta.snapshot("available")
	d := ta.app.detailFor("nodejs")
	d.controller.SetQuery("24.11.0")
	ta.settle()
	ta.mustText("24.11.0")
	ta.button("Installed")
	if d.controller.Filter() != state.VersionFilterInstalled {
		t.Errorf("got %v", d.controller.Filter())
	}
	d.controller.SetFilter(state.VersionFilterAll)
	ta.settle()
	node, ok := ta.find(kit.RoleButton, "Install")
	if !ok {
		t.Fatalf("no Install button: %q", ta.texts())
	}
	ta.pressNode(node)
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes nodejs@24.11.0")) == 1 })
	ta.until("the task to finish", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
}

func TestTheFilterFieldOfTheVersionsTakesTheTextTheUserTypes(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.button("Add version")
	ta.until("the versions", func() bool { return ta.app.detailFor("nodejs").controller.Versions.HasValue() })
	ta.settle()
	field, ok := ta.find(kit.RoleTextField, "Filter versions")
	if !ok {
		t.Fatalf("no filter field: %q", ta.texts())
	}
	ta.fill(field, "22.21.0", false)
	ta.mustText("22.21.0")
	if got := ta.app.detailFor("nodejs").controller.Query(); got != "22.21.0" {
		t.Errorf("got %q", got)
	}
	// The filter that the user typed in stays while the page is built again.
	ta.settle()
	if field, _ = ta.find(kit.RoleTextField, "Filter versions"); field.Text != "22.21.0" {
		t.Errorf("the field holds %q", field.Text)
	}
}

func TestRemovingAPluginAsksForConfirmationFirst(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	ta.item("maven")
	ta.settle()
	ta.click(kit.RoleButton, "More actions")
	ta.click(kit.RoleMenuItem, "Remove plugin")
	ta.mustText("Remove maven?")
	ta.mustText("The plugin and its 2 installed versions will be deleted.")
	ta.snapshot("dialog-remove")
	if n := len(ta.runner.Calls("remove")); n != 0 {
		t.Fatalf("nothing is removed before the user confirms: %d", n)
	}
	ta.button("Cancel")
	ta.settle()
	if ta.app.env.HasDialog() {
		t.Error("the dialog closes")
	}
	ta.click(kit.RoleButton, "More actions")
	ta.click(kit.RoleMenuItem, "Remove plugin")
	ta.button("Remove")
	ta.until("the removal", func() bool { return len(ta.runner.Calls("remove --yes maven")) == 1 })
	if ta.app.shell.selectedSdk.Peek() != "" {
		t.Error("the page leaves the plugin that is removed")
	}
}

func TestVersionsAreUninstalledAfterAConfirmation(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More actions for 22.21.0")
	ta.click(kit.RoleMenuItem, "Uninstall")
	ta.mustText("Uninstall nodejs 22.21.0?")
	ta.mustText("The files of this version will be deleted.")
	ta.button("Uninstall")
	ta.until("the uninstallation", func() bool { return len(ta.runner.Calls("uninstall")) == 1 })
	// The version that is in use warns that vfox switches to another.
	ta.click(kit.RoleButton, "More actions for 24.11.1")
	ta.click(kit.RoleMenuItem, "Uninstall")
	ta.mustText("This version is in use. After it is deleted, vfox switches to another installed version, if there is one.")
	ta.button("Cancel")
	ta.settle()
}

func TestUsingAVersionInAProjectAsksForTheDirectory(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More ways to use this version")
	ta.click(kit.RoleMenuItem, "Use in a project…")
	ta.mustText("Use nodejs 22.21.0 in a project")
	field, ok := ta.find(kit.RoleTextField, "Project directory")
	if !ok {
		t.Fatalf("no field: %q", ta.texts())
	}
	ta.fill(field, "/does/not/exist", true)
	ta.mustText("Choose an existing directory.")
	directory := t.TempDir()
	field, _ = ta.find(kit.RoleTextField, "Project directory")
	ta.fill(field, directory, true)
	ta.until("vfox to be told", func() bool { return len(ta.runner.Calls("use")) >= 1 })
	for _, call := range ta.runner.Calls("use") {
		if call.WorkingDirectory == directory && strings.Contains(strings.Join(call.Arguments, " "), "--project") {
			return
		}
	}
	t.Errorf("the version is used in the project: %v", ta.runner.Calls("use"))
}

func TestTheProjectDirectoryCanBeChosenWithTheChooser(t *testing.T) {
	ta := defaultApp(t)
	ta.desktop.choose(t.TempDir())
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More ways to use this version")
	ta.click(kit.RoleMenuItem, "Use in a project…")
	ta.button("Browse…")
	ta.until("the chooser", func() bool { return len(ta.desktop.choices()) == 1 })
	if options := ta.desktop.choices()[0]; !options.Directory {
		t.Errorf("the chooser asks for a directory: %+v", options)
	}
	ta.until("the directory in the field", func() bool {
		field, ok := ta.find(kit.RoleTextField, "Project directory")
		return ok && field.Text == ta.desktop.chosen()
	})
}

func TestThePluginRegistryListsAndAddsPlugins(t *testing.T) {
	ta := defaultApp(t)
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	ta.mustText("dotnet")
	// The repository is said of a plugin of the community only: the official ones say it by their mark.
	if ta.text("version-fox/vfox-dotnet") {
		t.Errorf("an official plugin says its repository: %q", ta.texts())
	}
	ta.mustText("yanecc/vfox-crystal")
	ta.snapshot("plugins")
	// The filter and the search narrow the grid.
	ta.button("Community")
	if ta.app.pages.pluginsFilter.Peek() != filterCommunity {
		t.Errorf("got %q", ta.app.pages.pluginsFilter.Peek())
	}
	ta.app.pages.pluginsFilter.Set(filterAll)
	ta.app.pages.pluginsQuery.Set("nothing like this")
	ta.settle()
	ta.mustText("No plugin matches your search.")
	ta.app.pages.pluginsQuery.Set("")
	ta.settle()
	// Every card has the button, so its name says which plugin it adds.
	add, ok := ta.find(kit.RoleButton, "Add dotnet")
	if !ok {
		t.Fatalf("no Add button of dotnet: %q", ta.texts())
	}
	ta.pressNode(add)
	ta.until("the plugin to be added", func() bool { return len(ta.runner.Calls("add ")) >= 1 })
	ta.settle()
	// Adding from a source takes a dialog, which refuses an empty source and a
	// name that is not valid.
	ta.button("Add from source…")
	ta.mustText("Add a plugin from source")
	ta.snapshot("dialog-source")
	ta.button("Add plugin")
	ta.mustText("Enter a URL or a path.")
	source, _ := ta.find(kit.RoleTextField, "Source")
	ta.fill(source, "https://example.com/p.zip", false)
	alias, _ := ta.find(kit.RoleTextField, "Name (optional)")
	ta.fill(alias, "-bad name", false)
	ta.button("Add plugin")
	ta.mustText("Start with a lowercase letter, and use only lowercase letters, digits, dashes and underscores, up to 64 characters.")
	alias, _ = ta.find(kit.RoleTextField, "Name (optional)")
	ta.fill(alias, "mine", false)
	ta.button("Add plugin")
	ta.until("the plugin to be added from the source", func() bool {
		for _, call := range ta.runner.Calls("add --source https://example.com/p.zip") {
			if strings.HasSuffix(strings.Join(call.Arguments, " "), "--alias mine") {
				return true
			}
		}
		return false
	})
	// The dialog stays until vfox has added the plugin.
	ta.until("the dialog to close", func() bool {
		_, open := ta.find(kit.RoleDialog, "Add a plugin from source")
		return !open
	})
	ta.button("Back")
	ta.button("Update all plugins")
	ta.until("the update", func() bool { return len(ta.runner.Calls("update --all")) == 1 })
}

// The search of the registry takes letters in either case, in the names of the plugins and in
// their homepages, whose owners are often written with capitals.
func TestTheSearchOfPluginsFindsTheOwnerOfAHomepageInEitherCase(t *testing.T) {
	ta := defaultApp(t)
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	for query, plugin := range map[string]string{"GuilleX7": "typst", "guillex7": "typst", "PENG-IO": "jdtls", "Peng-io": "jdtls", "TYPST": "typst"} {
		ta.app.pages.pluginsQuery.Set(query)
		ta.settle()
		if !ta.text(plugin) {
			t.Errorf("%q does not find %s: %q", query, plugin, ta.texts())
		}
	}
}

func TestTasksShowTheirStateAndOutput(t *testing.T) {
	runner := testsupport.FixtureRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	runner.On("update java", core.ProcessOutput{ExitCode: 1, Stderr: "java plugin not installed\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	command, err := ta.app.model().Cli.Install("maven", "3.9.16")
	if err != nil {
		t.Fatal(err)
	}
	running := ta.app.model().Run(command)
	update, err := ta.app.model().Cli.UpdatePlugin("java")
	if err != nil {
		t.Fatal(err)
	}
	queued := ta.app.model().Run(update)
	ta.openTasks()
	ta.mustText("Install maven@3.9.16")
	ta.mustText("Update plugin java")
	ta.mustText("Queued")
	process.WriteStderr("\rDownloading...  42% [===>  ]\r")
	process.WriteStdout("Preinstalling maven@3.9.16...\n")
	ta.until("the progress", func() bool { progress, ok := running.Progress(); return ok && progress == 0.42 })
	ta.settle()
	ta.mustText("Running · 42%")
	ta.buttonNear("Install maven@3.9.16", "Show output")
	// The output is a list of lines: the command, and each line that vfox printed.
	ta.mustText("$ vfox install --yes maven@3.9.16")
	ta.mustText("Preinstalling maven@3.9.16...")
	ta.snapshot("tasks")
	ta.button("Copy output Install maven@3.9.16")
	if len(ta.desktop.copied) != 1 || ta.desktop.copied[0] != "$ vfox install --yes maven@3.9.16\nPreinstalling maven@3.9.16..." {
		t.Errorf("got %q", ta.desktop.copied)
	}
	process.Exit(0)
	ta.until("the tasks", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	ta.mustText("Done")
	if queued.Status() != state.TaskFailed {
		t.Fatalf("got %v", queued.Status())
	}
	ta.mustText("Failed · java plugin not installed")
	// A failure can be tried again, and finished tasks cleared.
	ta.button("Retry")
	ta.until("the retry", func() bool { return len(ta.runner.Calls("update java")) == 2 })
	ta.until("the retry to finish", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.button("Clear finished")
	ta.settle()
	ta.mustText("Nothing is running")
}

func TestSnackbarsAnnounceFinishedTasksAndFailuresStay(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.On("update java", core.ProcessOutput{ExitCode: 1, Stderr: "java plugin not installed\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	update, _ := ta.app.model().Cli.UpdatePlugin("java")
	ta.app.model().Run(update)
	ta.until("the announcement", func() bool { return ta.text("Update plugin java failed\njava plugin not installed") })
	ta.settle()
	ta.snapshot("snackbar")
	ta.button("View")
	if ta.app.shell.destination.Peek() != destTasks {
		t.Error("the action of the snack bar leads to the tasks")
	}
	ta.mustText("Failed · java plugin not installed")
}

// The field of the environment variables was as wide as the line of help above it, and was narrower when the line was shorter, which
// no census counts: the example in it broke after "https:".
func TestTheFieldOfTheEnvironmentHasAWidthOfItsOwnAndNotTheOneOfTheHelpAboveIt(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), 1280, 1600, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Settings")
	ta.until("the vfox configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.settle()
	width := func() float32 {
		field, ok := ta.find(kit.RoleTextField, "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node")
		if !ok {
			t.Fatal("the field of the environment variables is not on the screen")
		}
		return field.Rect.W
	}
	if got := width(); got != environmentWidth {
		t.Errorf("the field is %v dp wide, want %v", got, float32(environmentWidth))
	}
	// The help above it is a different line in Chinese.
	ta.button("简体中文")
	ta.mustText("外观")
	ta.settle()
	if got := width(); got != environmentWidth {
		t.Errorf("in Chinese the field is %v dp wide, want %v", got, float32(environmentWidth))
	}
}

func TestSettingsChangeTheAppearanceTheLanguageAndTheEnvironment(t *testing.T) {
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, store)
	ta.start()
	ta.button("Settings")
	ta.until("the vfox configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.settle()
	for _, text := range []string{"Appearance", "vfox", "vfox configuration", "Plugin registry", "About"} {
		ta.mustText(text)
	}
	// What the About row leads to is its icons, named by their tips.
	for _, name := range []string{"Source code", "Open-source licenses"} {
		ta.mustButton(name)
	}
	ta.snapshot("settings")
	ta.button("Dark")
	if got := ta.app.workspace.Settings.Settings().Theme; got != settings.ThemeDark {
		t.Errorf("got %v", got)
	}
	if !ta.app.env.Theme().Dark {
		t.Error("the colours follow the theme")
	}
	ta.snapshot("settings-dark")
	ta.updateSettings(func(s *settings.AppSettings) { s.UseSystemColor = false })
	ta.settle()
	ta.button("Pink")
	current := ta.app.workspace.Settings.Settings()
	if current.UseSystemColor || current.SeedColor != seedColors[2] {
		t.Errorf("a colour was chosen: %#v", current)
	}
	ta.click(kit.RoleSwitch, "Use the desktop accent color")
	if !ta.app.workspace.Settings.Settings().UseSystemColor {
		t.Error("the switch turns the desktop colour back on")
	}
	ta.button("简体中文")
	ta.mustText("外观")
	ta.snapshot("settings-zh")
	ta.button("English")
	ta.mustText("Appearance")
	// Environment variables are validated before they are stored.
	field, _ := ta.find(kit.RoleTextField, "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node")
	ta.fill(field, "A=1\nnot valid\nB=2", false)
	ta.button("Save")
	ta.mustText("Line 2 is not KEY=VALUE.")
	field, _ = ta.find(kit.RoleTextField, "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node")
	ta.fill(field, "A=1\nB=2", false)
	ta.button("Save")
	if got := ta.app.workspace.Settings.Settings().ExtraEnvironment; got["A"] != "1" || got["B"] != "2" {
		t.Errorf("got %v", got)
	}
	ta.mustText("Saved")
	// The configuration of vfox is edited key by key.
	registry, ok := ta.fieldIn("Plugin registry")
	if !ok {
		t.Fatalf("no field for the registry: %q", ta.texts())
	}
	ta.fill(registry, "https://registry.example/", true)
	ta.until("the key to be set", func() bool { return len(ta.runner.Calls("config registry.address https://registry.example/")) == 1 })
	ta.click(kit.RoleSwitch, "Download through a proxy")
	ta.until("the switch to be saved", func() bool { return len(ta.runner.Calls("config proxy.enable")) >= 1 })
	// The licenses open in a dialog.
	ta.button("Open-source licenses")
	ta.mustText("Open-source licenses")
	ta.button("Close")
	ta.settle()
	ta.button("Source code")
	if len(ta.desktop.opened) != 1 || ta.desktop.opened[0] != linkRepository {
		t.Errorf("got %q", ta.desktop.opened)
	}
}

// untilVfoxChecked waits for the check of the vfox that was chosen to end: the button that detects vfox again comes in place of
// its progress, once vfox answers, which takes as long as the machine makes it.
func (ta *testApp) untilVfoxChecked() {
	ta.t.Helper()
	ta.until("vfox to be checked", func() bool {
		_, ok := ta.find(kit.RoleButton, "Detect automatically")
		return ok
	})
}

// The window opens with pages of 1280 by 820 dp, and of 360 by 480 dp at the least, under its title bar, which the census of
// the screens holds them to: the sizes are those of the pages, and not of the window with its title bar.
func TestTheWindowOpensAtTheSizeOfTheSpecification(t *testing.T) {
	ta := defaultApp(t)
	ta.app.showWindow()
	options := ta.desktop.windows[len(ta.desktop.windows)-1].options
	if options.Width != 1280 || options.Height != 820 || options.MinWidth != 360 || options.MinHeight != 480 {
		t.Errorf("the window opens %dx%d, at least %dx%d", options.Width, options.Height, options.MinWidth, options.MinHeight)
	}
	if !options.UseContentSize {
		t.Error("the sizes are those of the window with its title bar")
	}
}

func TestTheVfoxExecutableCanBeChosenAndDetectedAgain(t *testing.T) {
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, store)
	ta.desktop.choose("/usr/local/bin/vfox")
	ta.start()
	ta.button("Settings")
	ta.settle()
	ta.button("Browse…")
	ta.until("the executable", func() bool {
		return ta.app.workspace.Settings.Settings().VfoxExecutable == "/usr/local/bin/vfox"
	})
	ta.settle()
	ta.untilVfoxChecked()
	ta.button("Detect automatically")
	ta.until("the choice to be forgotten", func() bool { return ta.app.workspace.Settings.Settings().VfoxExecutable == "" })
}

func TestCompactWindowsGetTheBottomBarAndOnePaneAtATime(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), 412, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.settle()
	ta.mustText("In use")
	ta.snapshot("compact-overview")
	ta.button("Toolchain")
	ta.mustText("nodejs")
	ta.item("nodejs")
	ta.settle()
	ta.mustSay("Versions (2)")
	ta.snapshot("compact-detail")
	// The back button leads to the list again.
	ta.button("Back")
	ta.mustText("24.11.1")
	if !ta.app.env.Compact.Peek() {
		t.Error("snack bars stay above the navigation bar")
	}
	// A wide window has the rail and two panes.
	ta.tester.Resize(float32(1400), float32(windowHeight))
	ta.settle()
	if ta.app.env.Compact.Peek() {
		t.Error("wide windows have a rail")
	}
}

func TestUnavailableVfoxShowsHowToFixIt(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.SetMissingExecutable(true)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.app.workspace.Start()
	ta.until("vfox to be missing", func() bool { return ta.app.model().Vfox.Availability() == state.VfoxNotFound })
	ta.settle()
	ta.mustText("vfox is not installed")
	ta.snapshot("vfox-missing")
	ta.button("Installation guide")
	if len(ta.desktop.opened) != 1 || ta.desktop.opened[0] != linkVfoxInstall {
		t.Errorf("got %q", ta.desktop.opened)
	}
	ta.button("Retry")
	// Settings stay reachable, so that the executable can be chosen.
	ta.button("Settings")
	ta.mustText("Appearance")
	runner.SetMissingExecutable(false)
	runner.On("--version", core.ProcessOutput{Stdout: "hello"})
	ta.button("Overview")
	ta.button("Retry")
	ta.until("vfox to be broken", func() bool { return ta.app.model().Vfox.Availability() == state.VfoxBroken })
	ta.settle()
	ta.mustText("vfox does not respond")
}

func TestLoadingAndFailedListsOfSdks(t *testing.T) {
	runner := testsupport.FixtureRunner()
	gate := make(chan struct{})
	runner.OnDynamic("list", func() core.ProcessOutput {
		<-gate
		return core.ProcessOutput{ExitCode: 1, Stderr: "boom\n"}
	})
	runner.On("current", core.ProcessOutput{ExitCode: 1, Stderr: "boom\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.app.workspace.Start()
	ta.until("vfox to be ready", func() bool { return ta.app.model().Vfox.Availability() == state.VfoxReady })
	ta.settle()
	if !ta.app.model().Installed.IsLoading() {
		t.Fatal("the SDKs are loading")
	}
	close(gate)
	ta.until("the failure", func() bool { return ta.app.model().Installed.Error() != nil })
	ta.settle()
	ta.mustText("Could not list the installed SDKs.")
	ta.button("Toolchain")
	ta.mustText("Could not list the installed SDKs.")
	ta.button("Retry")
}

func TestTheLanguageFollowsTheDesktopLocale(t *testing.T) {
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	ta := newTestAppIn(t, t.TempDir(), "linux", "zh_CN.UTF-8", testsupport.FixtureRunner(), windowWidth, windowHeight, store)
	ta.start()
	ta.settle()
	ta.mustText("在用版本")
	if got := ta.app.T("projectGroupProjects", "count", 1); got != "1 个项目" {
		t.Errorf("got %q", got)
	}
}

// Windows sets none of the variables of the locale: mygo tells the display languages
// of the user once the application is ready, and they come before the environment.
func TestTheLanguageFollowsTheDisplayLanguagesOfTheSystem(t *testing.T) {
	cases := map[string]struct {
		preference  settings.LanguagePreference
		environment []string
		system      []string
		want        i18n.SupportedLanguage
	}{
		"Chinese Windows, no variable":              {settings.LanguageSystem, nil, []string{"zh-Hans-CN", "en-US"}, i18n.SimplifiedChinese},
		"Traditional Chinese has the one catalogue": {settings.LanguageSystem, nil, []string{"zh-Hant-TW"}, i18n.SimplifiedChinese},
		"English Windows":                           {settings.LanguageSystem, nil, []string{"en-US"}, i18n.English},
		"the first language that has a catalogue":   {settings.LanguageSystem, nil, []string{"de-DE", "zh-Hans-CN", "en-US"}, i18n.SimplifiedChinese},
		"none of them has one":                      {settings.LanguageSystem, nil, []string{"de-DE", "fr-FR"}, i18n.English},
		"the system lists none":                     {settings.LanguageSystem, []string{"zh_CN.UTF-8"}, nil, i18n.SimplifiedChinese},
		"the system comes first":                    {settings.LanguageSystem, []string{"en_US.UTF-8"}, []string{"zh-Hans-CN"}, i18n.SimplifiedChinese},
		"a language of the settings wins":           {settings.LanguageEnglish, nil, []string{"zh-Hans-CN"}, i18n.English},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			defaults := settings.DefaultSettings()
			defaults.Language = c.preference
			ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(defaults))
			ta.app.locales = c.environment
			ta.app.useSystemLanguages(c.system)
			// The settings of the user are read when the model starts.
			ta.start()
			ta.settle()
			if got := ta.app.l10n.Load().Language; got != c.want {
				t.Fatalf("the language is %q, want %q", got, c.want)
			}
			if c.want == i18n.SimplifiedChinese {
				ta.mustText("在用版本")
			} else {
				ta.mustText("In use")
			}
		})
	}
}

func TestTheAccentColourOfTheDesktopIsTheSeedOfTheScheme(t *testing.T) {
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, store)
	ta.start()
	before := ta.app.env.Theme().Colors.Primary
	ta.tester.SetPreferences(mui.Preferences{Accent: s.RGB(0x1B, 0x8C, 0xF2), TextScale: 1.25})
	ta.settle()
	if ta.app.env.Theme().Colors.Primary == before {
		t.Error("the scheme follows the accent colour of the desktop")
	}
	if ta.app.env.Theme().TextScale != 1.25 {
		t.Errorf("the text follows the scale of the desktop: %v", ta.app.env.Theme().TextScale)
	}
	ta.tester.SetDark(true)
	ta.settle()
	if !ta.app.env.Theme().Dark {
		t.Error("the scheme follows the dark appearance of the desktop")
	}
}

// The theme is light or dark as the settings say, whatever the desktop shows, and as the desktop shows its applications
// where the settings leave it to the desktop, also as that changes and when the settings give it back to the desktop.
func TestTheThemeIsThatOfTheSettingsOrOfTheDesktop(t *testing.T) {
	ta := defaultApp(t)
	dark := func(want bool, when string) {
		t.Helper()
		ta.settle()
		if got := ta.app.env.Theme().Dark; got != want {
			t.Errorf("%s: the theme is dark %t, want %t", when, got, want)
		}
	}
	dark(false, "a light desktop")
	ta.tester.SetDark(true)
	dark(true, "a dark desktop")
	ta.updateSettings(func(s *settings.AppSettings) { s.Theme = settings.ThemeLight })
	dark(false, "the light theme on a dark desktop")
	ta.tester.SetDark(false)
	ta.updateSettings(func(s *settings.AppSettings) { s.Theme = settings.ThemeDark })
	dark(true, "the dark theme on a light desktop")
	ta.tester.SetDark(true)
	ta.updateSettings(func(s *settings.AppSettings) { s.Theme = settings.ThemeSystem })
	dark(true, "the desktop's again, which is dark")
	ta.tester.SetDark(false)
	dark(false, "the desktop's, which turned light")
}

// The desktop moves as the settings say: as the desktop asks unless it is told to move in full, or not
// at all.
func TestSettingsSayHowMuchTheInterfaceMoves(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Settings")
	if theme := ta.app.env.Theme(); theme.ReducedMotion || theme.Setting != mui.MotionSystem {
		t.Errorf("the interface follows the desktop at the start: %+v", theme)
	}
	ta.click(kit.RoleButton, "Full")
	ta.settle()
	if theme := ta.app.env.Theme(); theme.Setting != mui.MotionFull || theme.ReducedMotion {
		t.Errorf("the interface moves in full: %+v", theme)
	}
	if got := ta.app.workspace.Settings.Settings().Motion; got != settings.MotionFull {
		t.Errorf("the choice is kept, got %q", got)
	}
	ta.click(kit.RoleButton, "Reduced")
	ta.settle()
	if theme := ta.app.env.Theme(); !theme.ReducedMotion || theme.Setting != mui.MotionReduced {
		t.Errorf("nothing moves: %+v", theme)
	}
}

// The memory that frames leave in the heap is freed once the window has built none for a while,
// and not while it builds them. A window builds a frame where something in it changes: here its
// size, as a person who resizes it changes it; a frame that changes nothing draws nothing.
func TestTheMemoryOfTheFramesIsFreedOnceTheWindowRests(t *testing.T) {
	// Long, so that a frame that a loaded machine takes long to build does not pass for a rest.
	previous := restDelay
	restDelay = time.Second
	t.Cleanup(func() { restDelay = previous })
	ta := defaultApp(t)
	ta.frame()
	freed := ta.desktop.freed.Load()
	for i := range 8 {
		time.Sleep(restDelay / 6)
		ta.tester.Resize(ta.width-float32(i%2+1), ta.height)
		ta.frame()
	}
	if got := ta.desktop.freed.Load(); got != freed {
		t.Fatalf("freed %d times while frames were built", got-freed)
	}
	deadline := time.Now().Add(5 * time.Second)
	for ta.desktop.freed.Load() == freed && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(2 * restDelay)
	if got := ta.desktop.freed.Load(); got != freed+1 {
		t.Errorf("freed %d times once the window rested, want once", got-freed)
	}
}

// The files are unmapped once the window has had settleDelay to start up, where the frames of the overview go on, and
// again where the window rests: what it ran when it started is not run again, and what it runs later is mapped again.
func TestTheFilesAreUnmappedOnceTheWindowHasStartedUpAndWhereItRests(t *testing.T) {
	previous, previousRest := settleDelay, restDelay
	settleDelay, restDelay = 300*time.Millisecond, time.Hour
	t.Cleanup(func() { settleDelay, restDelay = previous, previousRest })
	ta := defaultApp(t)
	ta.frame()
	if got := ta.desktop.unmapped.Load(); got != 0 {
		t.Fatalf("unmapped %d times in the first frame: the window has not started up", got)
	}
	// Frames that come on and on, as the water of the map draws them, do not put it off or make it more.
	for i := range 10 {
		time.Sleep(settleDelay / 4)
		ta.tester.Resize(ta.width-float32(i%2+1), ta.height)
		ta.frame()
	}
	deadline := time.Now().Add(5 * time.Second)
	for ta.desktop.unmapped.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(2 * settleDelay)
	if got := ta.desktop.unmapped.Load(); got != 1 {
		t.Fatalf("unmapped %d times while the window drew frames, want once", got)
	}
	if got := ta.desktop.freed.Load(); got != 0 {
		t.Errorf("freed the heaps %d times while the window drew frames", got)
	}

	// Where it rests, the files that the frames ran go with the heaps.
	ta.app.rested()
	if unmapped, freed := ta.desktop.unmapped.Load(), ta.desktop.freed.Load(); unmapped != 2 || freed != 1 {
		t.Errorf("a window at rest unmapped %d times and freed %d, want 2 and 1", unmapped, freed)
	}
}

// A window that opens after the one before went, in the lightweight mode, starts up and unmaps the files as well.
func TestTheFilesAreUnmappedOnceAgainForAWindowThatOpensAgain(t *testing.T) {
	previous, previousRest, previousPageOut := settleDelay, restDelay, pageOutDelay
	settleDelay, restDelay, pageOutDelay = 200*time.Millisecond, time.Hour, time.Hour
	t.Cleanup(func() { settleDelay, restDelay, pageOutDelay = previous, previousRest, previousPageOut })
	ta := lightweightApp(t)
	waitFor := func(count int32) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for ta.desktop.unmapped.Load() < count && time.Now().Before(deadline) {
			ta.frame()
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(2 * settleDelay)
		if got := ta.desktop.unmapped.Load(); got != count {
			t.Fatalf("unmapped %d times, want %d", got, count)
		}
	}
	waitFor(1)
	ta.app.windowsClosed()
	if got := ta.desktop.unmapped.Load(); got != 1 {
		t.Fatalf("unmapped %d times as the window closed, want no more", got)
	}
	ta.app.showWindow()
	waitFor(2)
}

func TestTheVersionOfTheApplicationIsTheOneInTheVersionFile(t *testing.T) {
	content, err := os.ReadFile("../VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(content)); got != Version {
		t.Errorf("VERSION says %q, the application %q", got, Version)
	}
}

func TestTheOverviewShowsHealthAndChecksAgain(t *testing.T) {
	ta := defaultApp(t)
	ta.mustText("Needs attention")
	ta.until("the doctor", func() bool { return len(ta.runner.Calls("doctor --json")) >= 1 })
	ta.settle()
	ta.mustNamed("Nothing needs attention.")
	ta.button("Check health")
	ta.until("the doctor again", func() bool { return len(ta.runner.Calls("doctor --json")) >= 2 })
}

// The health check asks for a frame when it ends, which the window needs to show it: a check that
// ended after everything else had loaded left the overview saying that it was still checking.
func TestTheHealthCheckAsksForAFrameWhenItEnds(t *testing.T) {
	ta := defaultApp(t)
	ta.runner.SlowDown("doctor --json", 100*time.Millisecond)
	done := ta.app.model().Doctor.Load()
	time.Sleep(20 * time.Millisecond)
	ta.frame()
	ta.tester.Advance(time.Second)
	if ta.tester.FrameRequested() {
		t.Fatal("the window asks for frames while the check runs, which would hide whether its end asks for one")
	}
	<-done
	deadline := time.Now().Add(5 * time.Second)
	for !ta.tester.FrameRequested() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !ta.tester.FrameRequested() {
		t.Fatal("the check ended without asking for a frame")
	}
	ta.tester.Frame()
	ta.mustNamed("Nothing needs attention.")
}

func TestALinkedVersionIsNotOfferedAReinstall(t *testing.T) {
	runner := testsupport.FixtureRunner().On("list", core.ProcessOutput{
		Stdout: "All installed sdk versions\n└─┬nodejs\n  ├──24.11.1\n  └──system (linked → /opt/node)\n",
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More actions for system")
	if _, ok := ta.find(kit.RoleMenuItem, "Reinstall"); ok {
		t.Errorf("a linked version is offered a reinstall: %q", ta.texts())
	}
	if _, ok := ta.find(kit.RoleMenuItem, "Uninstall"); !ok {
		t.Errorf("the menu has no uninstall: %q", ta.texts())
	}
}

func TestInstalledVersionsOfferReinstallAndAlias(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More actions for 22.21.0")
	ta.click(kit.RoleMenuItem, "Reinstall")
	// vfox removes the copy first, which is asked about.
	ta.mustText("Reinstall nodejs@22.21.0?")
	if calls := ta.runner.Calls("install --yes --reinstall"); len(calls) != 0 {
		t.Fatalf("reinstalled before the person agreed: %v", calls)
	}
	ta.button("Reinstall")
	ta.until("the reinstall", func() bool { return len(ta.runner.Calls("install --yes --reinstall nodejs@22.21.0")) == 1 })
	// While a task runs for a version its actions are a loading indicator: wait until it is over.
	ta.until("the reinstall to end", func() bool { return ta.app.model().Tasks.ActiveTask("", "nodejs", "22.21.0") == nil })
	ta.settle()
	ta.click(kit.RoleButton, "More actions for 22.21.0")
	ta.click(kit.RoleMenuItem, "Name alias…")
	ta.mustText("Alias")
	field, ok := ta.find(kit.RoleTextField, "Alias")
	if !ok {
		t.Fatalf("no alias field: %q", ta.texts())
	}
	ta.fill(field, "lts", false)
	ver, ok := ta.find(kit.RoleTextField, "Version name")
	if !ok {
		t.Fatalf("no version field: %q", ta.texts())
	}
	if ver.Text != "22.21.0" {
		t.Errorf("the version is prefilled: %q", ver.Text)
	}
	ta.fill(ver, "22.21.0", true)
	ta.until("the alias", func() bool { return len(ta.runner.Calls("alias set")) == 1 })
	// The task says which alias it names, and for what.
	ta.openTasks()
	ta.mustText("Name alias lts for nodejs@22.21.0")
}

// The heap of C is trimmed while the window draws frames, once in trimEvery at the most, and not where it draws none.
func TestTheHeapOfCIsTrimmedWhileTheWindowDrawsFramesAndNotElse(t *testing.T) {
	previous, previousRest := trimEvery, restDelay
	trimEvery, restDelay = 200*time.Millisecond, time.Hour
	t.Cleanup(func() { trimEvery, restDelay = previous, previousRest })
	ta := defaultApp(t)
	ta.frame()
	time.Sleep(2 * trimEvery)
	before := ta.desktop.trimmed.Load()
	started := time.Now()
	for i := 0; time.Since(started) < 5*trimEvery+trimEvery/2; i++ {
		ta.tester.Resize(ta.width-float32(i%2+1), ta.height)
		ta.frame()
		time.Sleep(trimEvery / 10)
	}
	time.Sleep(trimEvery / 2)
	got := ta.desktop.trimmed.Load() - before
	if got < 3 || got > 6 {
		t.Errorf("trimmed %d times in 5.5 intervals of frames, want 3 to 6", got)
	}
	idle := ta.desktop.trimmed.Load()
	time.Sleep(3 * trimEvery)
	if again := ta.desktop.trimmed.Load(); again != idle {
		t.Errorf("trimmed %d times more while the window drew nothing", again-idle)
	}
}

// The cards of the registry are as wide in a window that was resized as in one that opens at that width, also where a row
// holds the same plugins before and after, as one that a search narrows to a single plugin.
func TestTheCardsOfTheRegistryFollowAWindowThatIsResized(t *testing.T) {
	open := func(width int) *testApp {
		ta := newTestApp(t, testsupport.FixtureRunner(), width, 700, settings.NewMemorySettingsStore(settings.DefaultSettings()))
		ta.start()
		ta.app.showRegistry()
		ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
		ta.app.pages.pluginsQuery.Set("clang")
		ta.settle()
		return ta
	}
	// The two buttons of a card are at its ends: how far apart they are says how wide it is.
	width := func(ta *testApp) float32 {
		t.Helper()
		var add, home *kit.Node
		for _, n := range ta.nodes() {
			switch {
			case n.Role == kit.RoleButton && n.Name == "Add clang":
				add = n
			case n.Role == kit.RoleButton && n.Name == "Open homepage clang":
				home = n
			}
		}
		if add == nil || home == nil {
			t.Fatalf("no card: %q", ta.texts())
		}
		return add.Rect.X + add.Rect.W - home.Rect.X
	}
	for _, c := range []struct{ from, to int }{{1280, 700}, {700, 1280}} {
		want := width(open(c.to))
		ta := open(c.from)
		ta.tester.Resize(float32(c.to), 700)
		ta.settle()
		if got := width(ta); got-want > 2 || want-got > 2 {
			t.Errorf("resized from %d to %d, the card is %.0f dp wide; opened at %d, it is %.0f", c.from, c.to, got, c.to, want)
		}
	}
}

// Copying the folder of a version that vfox knows no more, as one uninstalled elsewhere, says so.
func TestCopyingThePathOfAVersionThatIsGoneSaysSo(t *testing.T) {
	runner := testsupport.FixtureRunner().On("info maven@3.9.16", core.ProcessOutput{Stdout: "notfound\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	ta.button("More actions for 3.9.16")
	ta.click(kit.RoleMenuItem, "Copy installation path")
	ta.until("what is said", func() bool { return ta.text("maven@3.9.16 is not installed any more.") })
	if len(ta.desktop.copied) != 0 {
		t.Errorf("copied %q", ta.desktop.copied)
	}
}

// A vfox that is read only queues nothing, and what was to queue leaves the person where they are.
func TestARefusedInstallationLeavesThePersonWhereTheyAre(t *testing.T) {
	runner := testsupport.FixtureRunner().On("--version", core.ProcessOutput{Stdout: "vfox version 1.0.13\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.8.9") })
	d := ta.app.detailFor("maven")
	known, has := d.controller.Profile()
	ta.app.askInstallName("maven", known, has, "3.9.9")
	ta.settle()
	ta.button("Install")
	if got := ta.app.shell.destination.Peek(); got != destToolchain {
		t.Errorf("a refused installation moved the person to %v", got)
	}
}

// A window that gets the focus again reads what is old: what was changed meanwhile in a terminal shows.
func TestAWindowThatIsFocusedAgainReadsWhatIsOld(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	model := ta.app.model()
	model.Projects.Keep(folder)
	ta.settle()
	ta.until("the project", func() bool { return model.Projects.Status(folder).HasValue() })
	lists, currents := len(ta.runner.Calls("list")), len(ta.runner.Calls("current"))
	// What was just read stays.
	ta.app.refreshStale(model, time.Minute)
	ta.settle()
	if got := len(ta.runner.Calls("list")); got != lists {
		t.Fatalf("what is new is read again: %d lists, %d before", got, lists)
	}
	ta.app.refreshStale(model, 0)
	ta.until("what is installed to be read again", func() bool {
		return len(ta.runner.Calls("list")) > lists && len(ta.runner.Calls("current")) > currents
	})
}

// The swatches of the accent colour are named by their colours, which says what each is without seeing it.
func TestTheAccentColoursAreNamed(t *testing.T) {
	ta := defaultApp(t)
	// The swatches are there while the colour of the desktop is not the one in use.
	ta.updateSettings(func(s *settings.AppSettings) { s.UseSystemColor = false })
	ta.openSettings()
	for _, name := range []string{"Orange", "Red", "Pink", "Purple", "Blue", "Teal", "Green", "Olive"} {
		if _, ok := ta.tester.AccessNamed(name); !ok {
			t.Errorf("no swatch %q", name)
		}
	}
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	if _, ok := ta.tester.AccessNamed("蓝色"); !ok {
		t.Errorf("the swatches are not named in Chinese: %q", ta.texts())
	}
}

// A version to download that a project misses says which project needs it.
func TestAVersionThatAProjectMissesSaysWhichNeedsIt(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"26.15.0\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.openAvailable("nodejs")
	ta.until("the tag", func() bool { return ta.text("my-app needs it") })
}

// The dialog that uses a version in a project lists the projects with what each uses of the plugin, and chooses the one
// that the plugin was opened from.
func TestTheDialogThatUsesAVersionInAProjectListsTheProjects(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	first := projectFolder(t, "[tools]\nnodejs = \"22.21.0\"\n")
	second := projectFolder(t, "[tools]\nnodejs = \"24.11.1\"\n")
	ta.app.model().Projects.Keep(first)
	ta.app.model().Projects.Keep(second)
	ta.app.showProject(second)
	ta.until("the project", func() bool { return ta.text("nodejs 24.11.1") })
	ta.app.showSdk("nodejs")
	ta.settle()
	ta.click(kit.RoleButton, "More ways to use this version")
	ta.click(kit.RoleMenuItem, "Use in a project…")
	field, ok := ta.find(kit.RoleTextField, "Project directory")
	if !ok || field.Text != second {
		t.Fatalf("the field says %q, not the project that the plugin was opened from", field.Text)
	}
	ta.mustText("Projects")
	ta.mustContain("Installed: 22.21.0")
	ta.mustContain("Installed: 24.11.1")
	// Pressing a project chooses it.
	for _, n := range ta.nodes() {
		if strings.Contains(n.Name, first+",") {
			ta.pressNode(n)
			break
		}
	}
	ta.until("the project in the field", func() bool {
		field, ok := ta.find(kit.RoleTextField, "Project directory")
		return ok && field.Text == first
	})
}

// A refresh button shows a loading indicator in place of its icon while what it reads is being read.
func TestARefreshButtonShowsThatItReads(t *testing.T) {
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	var held atomic.Bool
	list := testsupport.FixtureOutput("list", 0)
	runner := testsupport.FixtureRunner().OnDynamic("list", func() core.ProcessOutput {
		if held.Load() {
			<-gate
		}
		return list
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	t.Cleanup(release)
	ta.start()
	ta.button("Toolchain")
	ta.settle()
	reading := func() bool {
		_, ok := ta.find(kit.RoleText, "Loading…")
		return ok
	}
	if reading() {
		t.Fatalf("the page reads before it is asked to: %q", ta.texts())
	}
	held.Store(true)
	ta.button("Refresh")
	ta.until("the indicator of the button", reading)
	release()
	ta.until("it to go", func() bool { return !reading() })
}
