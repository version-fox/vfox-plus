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
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// key presses the keys, and lets the interface react.
func (ta *testApp) key(mods mui.Modifiers, key mui.Key) {
	ta.t.Helper()
	ta.tester.Key(mods, key)
	ta.settle()
}

// paletteOpen reports whether the command palette is open.
func (ta *testApp) paletteOpen() bool {
	_, ok := ta.find(kit.RoleDialog, "Command palette")
	return ok
}

// ask opens the command palette and types query in it.
func (ta *testApp) ask(query string) {
	ta.t.Helper()
	ta.key(mui.Cmd, mui.KeyK)
	if !ta.paletteOpen() {
		ta.t.Fatalf("the palette did not open: %q", ta.texts())
	}
	ta.fill(ta.dialogField("Command palette"), query, false)
}

// Ctrl+K opens the command palette, whose first entry answers what is typed and which Enter runs; Escape and Ctrl+K close
// it.
func TestTheCommandPaletteRunsWhatTheWordsAskFor(t *testing.T) {
	ta := defaultApp(t)
	ta.ask("use maven 3.8")
	ta.mustText("Use maven 3.8.9")
	ta.key(0, mui.KeyEnter)
	if ta.paletteOpen() {
		t.Error("the palette stays after an entry ran")
	}
	ta.until("the switch", func() bool { return len(ta.runner.Calls("use --global maven@3.8.9")) == 1 })
	ta.key(mui.Cmd, mui.KeyK)
	ta.key(0, mui.KeyEscape)
	if ta.paletteOpen() {
		t.Error("Escape does not close the palette")
	}
	ta.key(mui.Cmd, mui.KeyK)
	ta.key(mui.Cmd, mui.KeyK)
	if ta.paletteOpen() {
		t.Error("the keys that open the palette do not close it")
	}
}

// The arrows choose among the entries while the field keeps the focus.
func TestTheArrowsChooseAmongTheEntriesOfThePalette(t *testing.T) {
	ta := defaultApp(t)
	ta.ask("go to")
	ta.key(0, mui.KeyDown)
	if !ta.tester.Focused("Command palette") {
		t.Error("the field lost the focus")
	}
	ta.key(0, mui.KeyEnter)
	if got := ta.app.shell.destination.Peek(); got != destProjects {
		t.Errorf("the second entry leads to %v", got)
	}
}

// The palette opens a project, finds the version to install in the list of those to download, and installs by name.
func TestThePaletteOpensProjectsAndFindsVersions(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.settle()
	ta.ask("open " + filepath.Base(folder))
	ta.key(0, mui.KeyEnter)
	if ta.app.shell.destination.Peek() != destProjects || ta.app.shell.selectedProject.Peek() != folder {
		t.Errorf("the palette did not open the project: %v %q", ta.app.shell.destination.Peek(), ta.app.shell.selectedProject.Peek())
	}
	ta.ask("install node 24")
	ta.mustText("Install nodejs 24")
	ta.key(0, mui.KeyEnter)
	ta.until("the versions", func() bool {
		d := ta.app.pages.detail
		return d != nil && d.name == "nodejs" && d.browsing.Peek() && d.controller.Query() == "24"
	})
	ta.ask("node 99")
	ta.item("Install nodejs@99 by name")
	ta.settle()
	if got := ta.fieldValue("Version name"); got != "99" {
		t.Errorf("the dialog of installing by name has %q", got)
	}
}

// Ctrl and a digit open the pages, Ctrl+comma the settings, and Escape and Alt+Left go back.
func TestTheKeysOpenThePagesAndGoBack(t *testing.T) {
	ta := defaultApp(t)
	page := func() destination { return ta.app.shell.destination.Peek() }
	for digit, want := range []destination{destOverview, destProjects, destToolchain, destSettings, destTasks} {
		ta.key(mui.Cmd, mui.Key1+mui.Key(digit))
		if got := page(); got != want {
			t.Errorf("Ctrl+%d leads to %v, want %v", digit+1, got, want)
		}
	}
	ta.key(mui.Cmd, mui.KeyComma)
	if page() != destSettings {
		t.Error("Ctrl+, does not open the settings")
	}
	ta.key(mui.Cmd, mui.Key1)
	ta.app.showNotices()
	ta.settle()
	ta.key(0, mui.KeyEscape)
	if page() != destOverview {
		t.Errorf("Escape leaves the notices on %v", page())
	}
	ta.key(mui.Cmd, mui.Key3)
	ta.openRegistry()
	ta.key(mui.Alt, mui.KeyLeft)
	if ta.app.shell.registry.Peek() {
		t.Error("Alt+Left does not leave the registry")
	}
}

// "/" and Ctrl+F go to the search of the page, and open the palette where there is none; a "/" typed into a field is typed.
// mygo beta.12 keeps the focus after an unhandled Escape, so Tab leaves the field before the next slash opens the palette.
func TestSlashSearchesThePageAndIsTypedInAField(t *testing.T) {
	ta := defaultApp(t)
	ta.key(mui.Cmd, mui.Key3)
	ta.key(0, mui.KeySlash)
	if !ta.tester.Focused("Search installed plugins") {
		t.Errorf("the search of the toolchain does not have the keyboard: %q", ta.texts())
	}
	ta.key(mui.Cmd, mui.Key4)
	ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.settle()
	field, ok := ta.find(kit.RoleTextField, "Official registry")
	if !ok {
		t.Fatalf("no field of the registry: %q", ta.texts())
	}
	ta.focusField(field)
	ta.key(0, mui.KeySlash)
	if ta.paletteOpen() {
		t.Fatal("a / that is typed into a field opens the palette")
	}
	ta.key(0, mui.KeyEscape)
	if got := ta.app.shell.destination.Peek(); got != destSettings {
		t.Errorf("Escape in a field leads to %v", got)
	}
	if !ta.app.env.Typing() {
		t.Error("Escape in a field gives up the focus; beta.12 keeps it")
	}
	ta.leave()
	if ta.app.env.Typing() {
		t.Error("Tab leaves the field with the focus")
	}
	ta.key(0, mui.KeySlash)
	if !ta.paletteOpen() {
		t.Errorf("a page without a search opens the palette: %q", ta.texts())
	}
}

// What is opened from another page leads back to it, in a wide window too.
func TestAProjectOpenedFromTheOverviewLeadsBackToIt(t *testing.T) {
	ta := newTestApp(t, projectRunner(), 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.until("the notice", func() bool { _, ok := ta.listItem(filepath.Base(folder)); return ok || ta.text("1 missing") })
	ta.app.showProject(folder)
	ta.settle()
	ta.button("Back")
	if got := ta.app.shell.destination.Peek(); got != destOverview {
		t.Errorf("the way back leads to %v", got)
	}
	ta.key(mui.Cmd, mui.Key2)
	if _, ok := ta.find(kit.RoleButton, "Back"); ok {
		t.Errorf("a page that the navigation opened offers to go back: %q", ta.texts())
	}
}

// The destinations of the navigation say their keys, and a narrow window has the button of the palette in the header.
func TestTheNavigationSaysTheKeysAndANarrowWindowHasTheButton(t *testing.T) {
	ta := defaultApp(t)
	info, ok := ta.tester.AccessByRole(mui.RoleButton, "Projects")
	if !ok || info.KeyShortcuts == "" || info.Description != "" {
		t.Errorf("the destination does not say its keys alone: %+v", info)
	}
	// The pointer that rests on it sees them.
	item, _ := ta.find(kit.RoleButton, "Projects")
	ta.tester.MoveTo(mui.Point{X: item.Rect.X + item.Rect.W/2, Y: item.Rect.Y + item.Rect.H/2})
	ta.until("the tooltip", func() bool { return ta.text("Projects (Ctrl+2)") })
	ta.button("Search")
	if !ta.paletteOpen() {
		t.Errorf("the button of the rail did not open the palette: %q", ta.texts())
	}
	narrow := newTestApp(t, projectRunner(), 500, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	narrow.start()
	narrow.button("Search")
	if !narrow.paletteOpen() {
		t.Errorf("the button of the header did not open the palette: %q", narrow.texts())
	}
}

// The palette reads "go 1.24" as Go, offers to install a version before the installed ones that only hold what was typed,
// and, where vfox is read only, opens what the words name instead.
func TestThePaletteAsksForWhatTheWordsMean(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n├─┬golang\n│ └──1.23.4\n└─┬nodejs\n  └──20.18.1\n"}).
		On("current", core.ProcessOutput{Stdout: "golang -> 1.23.4\n"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.ask("go 1.24")
	ta.mustText("Install golang 1.24")
	ta.key(0, mui.KeyEscape)
	ta.ask("node 18")
	var titles []string
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleListItem && n.Modal && n.Visible() {
			titles = append(titles, n.Name)
		}
	}
	if len(titles) == 0 || !strings.HasPrefix(titles[0], "Install nodejs 18") || !slices.ContainsFunc(titles, func(name string) bool {
		return strings.HasPrefix(name, "Use nodejs 20.18.1")
	}) {
		t.Errorf("the entries of node 18 are %q", titles)
	}

	readOnly := newTestApp(t, testsupport.FixtureRunner().On("--version", core.ProcessOutput{Stdout: "vfox version 1.0.13\n"}),
		windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	readOnly.start()
	for _, query := range []string{"use maven 3.8", "install maven 3.9", "maven 3.8"} {
		readOnly.ask(query)
		readOnly.mustText("Open maven")
		for _, offered := range []string{"Use maven 3.8.9", "Install maven 3.9", "Install maven@3.9 by name"} {
			if readOnly.text(offered) {
				t.Errorf("%q: a read-only vfox offers %q", query, offered)
			}
		}
		readOnly.key(0, mui.KeyEscape)
	}
}

// The palette marks every notice as read, and switches the environment where there is more than one.
func TestThePaletteMarksNoticesAndSwitchesTheEnvironment(t *testing.T) {
	ta, _ := environmentsApp(t, windowWidth, windowHeight)
	<-ta.app.workspace.Discover()
	ta.settle()
	ta.ask("switch environment")
	ta.mustText("Switch environment")
	ta.key(0, mui.KeyEnter)
	ta.mustText("payments-api")
	ta.key(0, mui.KeyEscape)

	missing := globalMissingApp(t)
	missing.until("the notice", func() bool { return missing.text("A global version is not installed") })
	missing.ask("mark all")
	missing.key(0, mui.KeyEnter)
	if got := missing.app.model().Notices.Snapshot().Unread; got != 0 {
		t.Errorf("%d notices are unread", got)
	}
}

// The palette closes as the page that it is over is left or another environment is shown, whose entries it does not list.
func TestThePaletteClosesAsWhatItIsOverIsLeft(t *testing.T) {
	ta := defaultApp(t)
	ta.key(mui.Cmd, mui.KeyK)
	if !ta.paletteOpen() {
		t.Fatalf("the palette did not open: %q", ta.texts())
	}
	// As by the way back of the window, or the buttons of a pointer that go back.
	ta.app.navigate(destSettings)
	ta.until("the palette to close", func() bool { return !ta.paletteOpen() })

	ta, e := environmentsApp(t, windowWidth, windowHeight)
	e.box.Change(func(info *env.Info) { info.Running = true })
	<-ta.app.workspace.Discover()
	ta.settle()
	ta.key(mui.Cmd, mui.KeyK)
	ta.app.selectEnvironment(boxID)
	ta.until("the palette to close", func() bool { return !ta.paletteOpen() })
}

// A narrow window shows a list or its details: where the details have no search, "/" and Ctrl+F open the palette, and
// give the keyboard to no field that is not there.
func TestSlashOnTheDetailsOfANarrowWindowOpensThePalette(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), 412, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("maven")
	ta.until("the versions", func() bool { return ta.text("3.9.16") })
	ta.settle()
	for _, key := range []struct {
		mods mui.Modifiers
		key  mui.Key
	}{{0, mui.KeySlash}, {mui.Cmd, mui.KeyF}} {
		ta.key(key.mods, key.key)
		if !ta.paletteOpen() {
			t.Fatalf("%v: no palette: %q", key.key, ta.texts())
		}
		ta.key(0, mui.KeyEscape)
		ta.until("the palette to close", func() bool { return !ta.paletteOpen() })
		ta.settle()
	}
	// The versions to download are searched where they show. They are read off the main thread, and the page has its search field only
	// once they are listed (until then "/" opens the palette, as on any page without a search), so that the key waits for the field,
	// as it is pressed by a person who sees it.
	ta.showAvailable("maven")
	ta.until("the search of the versions to download", func() bool {
		_, ok := ta.find(kit.RoleTextField, "Filter versions")
		return ok
	})
	ta.key(0, mui.KeySlash)
	if ta.paletteOpen() {
		t.Errorf("the versions to download have a search, and the palette opens: %q", ta.texts())
	}
}

// A dialog that a command of the palette opens, on a page that it goes to first, gives the keyboard back to the button of
// that page which opens the dialog too, and not to nothing.
func TestADialogOfThePaletteGivesTheKeyboardBackToTheButtonOfItsPage(t *testing.T) {
	for command, c := range map[string]struct{ field, button string }{
		"add project":     {field: "Project folder", button: "Add project"},
		"add from source": {field: "Source", button: "Add from source…"},
	} {
		t.Run(command, func(t *testing.T) {
			ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.ask(command)
			ta.key(0, mui.KeyEnter)
			ta.until("the dialog", func() bool { return ta.tester.Focused(c.field) })
			ta.button("Cancel")
			ta.until("the keyboard on "+c.button, func() bool { return ta.tester.Focused(c.button) })
		})
	}
}

// "Add plugin" of the palette opens the registry with the keyboard on its search.
func TestAddingAPluginFromThePaletteSearchesTheRegistry(t *testing.T) {
	ta := defaultApp(t)
	ta.ask("add plugin")
	ta.key(0, mui.KeyEnter)
	ta.until("the keyboard on the search", func() bool { return ta.tester.Focused("Search plugins") })
}

// While an input method composes in a field, Enter and Escape are its own: they neither run the entry of the palette nor
// close it.
func TestEnterAndEscapeOfAnInputMethodAreItsOwn(t *testing.T) {
	ta := defaultApp(t)
	ta.ask("use maven 3.8")
	ta.tester.Compose("m", 1)
	ta.key(0, mui.KeyEnter)
	ta.key(0, mui.KeyEscape)
	ta.settle()
	if !ta.paletteOpen() {
		t.Fatalf("a key of the input method closed the palette: %q", ta.texts())
	}
	if calls := ta.runner.Calls("use"); len(calls) != 0 {
		t.Errorf("a key of the input method ran %v", calls)
	}
}

// What the palette does for another plugin without opening it, as installing by name, keeps the page as it is, with what
// was typed to filter its versions.
func TestInstallingAnotherPluginByNameKeepsThePageAsItIs(t *testing.T) {
	ta := defaultApp(t)
	ta.openAvailable("nodejs")
	field, ok := ta.find(kit.RoleTextField, "Filter versions")
	if !ok {
		t.Fatalf("no filter: %q", ta.texts())
	}
	ta.fill(field, "26.1", false)
	ta.settle()
	ta.ask("install maven 3.9")
	ta.item("Install maven@3.9 by name")
	ta.mustText("Install maven by name")
	ta.key(0, mui.KeyEscape)
	ta.settle()
	field, ok = ta.find(kit.RoleTextField, "Filter versions")
	if !ok || field.Text != "26.1" {
		t.Errorf("the versions to download are filtered by %q: %q", field.Text, ta.texts())
	}
}

// The tabs of a plugin, and the projects that one may be chosen from, are one stop of Tab each, which the arrow keys,
// Home and End move in.
func TestTheTabsOfAPluginAndTheProjectsToChooseAreOneStopOfTab(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openPlugin("nodejs")
	ta.settle()
	if err := ta.tester.Focus("Versions (2)"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		key  mui.Key
		want string
	}{{mui.KeyRight, "Options"}, {mui.KeyHome, "Versions (2)"}, {mui.KeyEnd, "Options"}, {mui.KeyLeft, "Versions (2)"}} {
		ta.key(0, step.key)
		if !ta.tester.Focused(step.want) {
			t.Fatalf("after %v the keyboard is not on %q", step.key, step.want)
		}
	}
	ta.key(0, mui.KeyTab)
	if ta.tester.Focused("Options") || ta.tester.Focused("Versions (2)") {
		t.Error("Tab goes from one tab to the other")
	}

	first := projectFolder(t, "[tools]\nnodejs = \"22.21.0\"\n")
	second := projectFolder(t, "[tools]\nnodejs = \"24.11.1\"\n")
	ta.app.model().Projects.Keep(first)
	ta.app.model().Projects.Keep(second)
	ta.settle()
	ta.click(kit.RoleButton, "More ways to use this version")
	ta.click(kit.RoleMenuItem, "Use in a project…")
	on := func(folder string) bool {
		for _, n := range ta.nodes() {
			if n.El.Valid() && n.El.Focused() {
				return strings.Contains(n.Name, folder+",")
			}
		}
		return false
	}
	for range 8 {
		if on(first) {
			break
		}
		ta.key(0, mui.KeyTab)
	}
	if !on(first) {
		t.Fatalf("Tab does not reach the projects: %q", ta.texts())
	}
	for _, step := range []struct {
		key  mui.Key
		want string
	}{{mui.KeyDown, second}, {mui.KeyHome, first}, {mui.KeyEnd, second}, {mui.KeyUp, first}} {
		ta.key(0, step.key)
		if !on(step.want) {
			t.Fatalf("after %v the keyboard is not on %q", step.key, step.want)
		}
	}
	ta.key(0, mui.KeyTab)
	if on(first) || on(second) {
		t.Error("Tab goes from one project to the other")
	}
}

// Without vfox there is no page of the projects: the palette offers to add none.
func TestThePaletteOffersNoProjectToAddWithoutVfox(t *testing.T) {
	ta := missingApp(t, nil)
	ta.ask("project")
	if ta.text("Add project") {
		t.Errorf("the palette offers a project to add: %q", ta.texts())
	}
	ta.key(0, mui.KeyEscape)
	ta = defaultApp(t)
	ta.ask("add project")
	ta.mustText("Add project")
}

// A project that is added gets the keyboard, on the first button of its details, though the button that added it is gone,
// as that of the page without projects is.
func TestAProjectThatIsAddedGetsTheKeyboard(t *testing.T) {
	for name, width := range map[string]int{"wide": windowWidth, "narrow": 412} {
		t.Run(name, func(t *testing.T) {
			ta := newTestApp(t, projectRunner(), width, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.start()
			ta.button("Projects")
			ta.button("Add project")
			ta.until("the dialog", func() bool { return ta.tester.Focused("Project folder") })
			ta.tester.Type(projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n"))
			ta.key(0, mui.KeyEnter)
			ta.until("the keyboard on the project", func() bool { return ta.tester.Focused("Refresh") })
		})
	}
}

// The palette that is opened while vfox is looked for stays open once it is found: the page is the same one.
func TestThePaletteStaysOpenAsVfoxIsFound(t *testing.T) {
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	version := testsupport.FixtureOutput("version", 0)
	runner := testsupport.FixtureRunner().OnDynamic("--version", func() core.ProcessOutput {
		<-gate
		return version
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	t.Cleanup(release)
	ta.app.workspace.Start()
	ta.settle()
	ta.key(mui.Cmd, mui.KeyK)
	if !ta.paletteOpen() {
		t.Fatalf("the palette did not open: %q", ta.texts())
	}
	release()
	ta.until("vfox", func() bool { return ta.app.model().Vfox.Availability() == state.VfoxReady })
	ta.settle()
	if !ta.paletteOpen() {
		t.Errorf("the palette closed as vfox was found: %q", ta.texts())
	}
}

// A field that goes with its page while it has the keyboard, as a shortcut or the palette leaves the page, holds the keys no
// longer: Escape goes back.
func TestEscapeGoesBackAfterAFieldWithTheKeyboardWentWithItsPage(t *testing.T) {
	for _, way := range []struct {
		name  string
		leave func(ta *testApp)
	}{
		{"by a shortcut", func(ta *testApp) { ta.key(mui.Cmd, mui.Key3) }},
		{"by the palette", func(ta *testApp) {
			ta.ask("go to toolchain")
			ta.key(0, mui.KeyEnter)
		}},
	} {
		t.Run(way.name, func(t *testing.T) {
			ta := defaultApp(t)
			ta.key(mui.Cmd, mui.Key4)
			ta.until("the configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
			ta.settle()
			field, ok := ta.find(kit.RoleTextField, "Official registry")
			if !ok {
				t.Fatalf("no field of the registry: %q", ta.texts())
			}
			ta.focusField(field)
			way.leave(ta)
			ta.button("Add plugin")
			ta.key(0, mui.KeyEscape)
			if ta.app.shell.registry.Peek() {
				t.Errorf("Escape does not leave the registry of the plugins: %q", ta.texts())
			}
		})
	}
}

// Escape and Alt+Left go where the back button of a page goes: from the SDKs of the system and from the registry of the
// plugins to the toolchain, also where they were opened from the overview.
func TestTheKeysGoBackWhereTheBackButtonLeads(t *testing.T) {
	for _, page := range []struct {
		name string
		open func(ta *testApp)
	}{
		{"the SDKs of the system", func(ta *testApp) {
			ta.app.showSystem()
			ta.settle()
		}},
		{"the registry of the plugins", func(ta *testApp) {
			ta.app.showSdk("maven")
			ta.settle()
			ta.button("Add plugin")
		}},
	} {
		t.Run(page.name, func(t *testing.T) {
			ta := defaultApp(t)
			type place struct {
				destination      destination
				registry, system bool
				sdk              string
			}
			here := func() place {
				sh := ta.app.shell
				return place{sh.destination.Peek(), sh.registry.Peek(), sh.system.Peek(), sh.selectedSdk.Peek()}
			}
			page.open(ta)
			ta.button("Back")
			byButton := here()
			for _, key := range []struct {
				mods mui.Modifiers
				key  mui.Key
			}{{0, mui.KeyEscape}, {mui.Alt, mui.KeyLeft}} {
				ta.button("Overview")
				page.open(ta)
				ta.key(key.mods, key.key)
				if got := here(); got != byButton {
					t.Errorf("%v leads to %+v, the back button to %+v", key.key, got, byButton)
				}
			}
		})
	}
}

// A version that is installed and in use is not offered for download: the palette opens its plugin instead.
func TestThePaletteOffersNoInstallationOfTheVersionInUse(t *testing.T) {
	ta := defaultApp(t)
	for query, plugin := range map[string]string{"use nodejs 24.11.1": "nodejs", "node 24": "nodejs", "use maven 3.9.16": "maven"} {
		ta.ask(query)
		for _, text := range ta.texts() {
			if strings.HasPrefix(text, "Install "+plugin) {
				t.Errorf("%q offers %q", query, text)
			}
		}
		ta.mustText("Open " + plugin)
		ta.key(0, mui.KeyEscape)
	}
}

// A page without a search, as the toolchain without any plugin, or one whose lists could not be read, opens the palette for
// "/" and Ctrl+F, and keeps no wish for a search that would take the keyboard on another page.
func TestSlashOnAPageWithoutASearchOpensThePaletteAndTakesNoKeyboardLater(t *testing.T) {
	none := core.ProcessOutput{Stdout: "All installed sdk versions\n"}
	for _, page := range []struct {
		name   string
		runner *testsupport.FakeProcessRunner
		width  int
		open   func(ta *testApp)
	}{
		{"no plugin", testsupport.FixtureRunner().On("list", none).On("current", core.ProcessOutput{}), windowWidth,
			func(ta *testApp) { ta.key(mui.Cmd, mui.Key3) }},
		{"a list that failed", testsupport.FixtureRunner().On("list", core.ProcessOutput{ExitCode: 1, Stderr: "no list"}), windowWidth,
			func(ta *testApp) { ta.key(mui.Cmd, mui.Key3) }},
		// A narrow window shows the details of a plugin alone, without the list of them and its search.
		{"versions that failed", testsupport.FixtureRunner().On("search maven", core.ProcessOutput{ExitCode: 1, Stderr: "no versions"}), 412,
			func(ta *testApp) {
				ta.openPlugin("maven")
				ta.button("Add version")
				ta.until("the failure", func() bool { return ta.shows("no versions") })
			}},
	} {
		t.Run(page.name, func(t *testing.T) {
			ta := newTestApp(t, page.runner, page.width, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.app.workspace.Start()
			ta.until("the installed SDKs", func() bool {
				installed := ta.app.model().Installed
				return installed.HasValue() || installed.Error() != nil
			})
			ta.settle()
			page.open(ta)
			for _, key := range []struct {
				mods mui.Modifiers
				key  mui.Key
			}{{0, mui.KeySlash}, {mui.Cmd, mui.KeyF}} {
				ta.key(key.mods, key.key)
				if !ta.paletteOpen() {
					t.Fatalf("%v: no palette: %q", key.key, ta.texts())
				}
				ta.key(0, mui.KeyEscape)
				ta.until("the palette to close", func() bool { return !ta.paletteOpen() })
				ta.settle()
			}
			ta.app.showRegistry()
			ta.settle()
			if ta.app.env.Typing() {
				t.Errorf("a field of the registry took the keyboard by itself: %q", ta.texts())
			}
		})
	}
}

// The page of the notices keeps the destination of the navigation of the page that it was opened from, and leads back to
// that page, also after one that it opened led back to it.
func TestThePageOfTheNoticesKeepsTheNavigationAndLeadsBack(t *testing.T) {
	ta := defaultApp(t)
	selected := func(name string) bool {
		info, ok := ta.tester.AccessByRole(mui.RoleButton, name)
		return ok && info.Selected
	}
	for _, from := range []struct {
		destination string
		open        func()
		there       func() bool
	}{
		{"Toolchain", func() {
			ta.app.showRegistry()
			ta.settle()
		}, func() bool { return ta.app.shell.destination.Peek() == destToolchain && ta.app.shell.registry.Peek() }},
		{"Settings", func() { ta.button("Settings") }, func() bool { return ta.app.shell.destination.Peek() == destSettings }},
		{"Projects", func() { ta.button("Projects") }, func() bool { return ta.app.shell.destination.Peek() == destProjects }},
	} {
		from.open()
		ta.ask("go to notices")
		ta.key(0, mui.KeyEnter)
		if !selected(from.destination) || selected("Overview") {
			t.Errorf("the notices opened from %s change the navigation", from.destination)
		}
		ta.button("Back")
		if !from.there() {
			t.Errorf("the notices do not lead back to %s: %q", from.destination, ta.texts())
		}
	}
	// A page that the notices open leads back to them, and they to where they were opened from.
	ta.button("Settings")
	ta.app.navigate(destNotices)
	ta.settle()
	ta.app.showSdk("maven")
	ta.settle()
	ta.key(0, mui.KeyEscape)
	if got := ta.app.shell.destination.Peek(); got != destNotices {
		t.Fatalf("the page that the notices opened leads back to %v", got)
	}
	ta.key(0, mui.KeyEscape)
	if got := ta.app.shell.destination.Peek(); got != destSettings {
		t.Errorf("the notices then lead back to %v", got)
	}
	// The list of the tasks and the page of the notices, opened over each other, do not lead back and forth.
	for _, chain := range [][]destination{{destNotices, destTasks, destNotices}, {destTasks, destNotices, destTasks}} {
		ta.button("Projects")
		for _, page := range chain {
			ta.app.navigate(page)
			ta.settle()
		}
		ta.key(0, mui.KeyEscape)
		if got := ta.app.shell.destination.Peek(); got != destProjects {
			t.Errorf("%v leads back to %v", chain, got)
		}
	}
}

// The words that open take the pages by their names as well, in the language of the window or in English.
func TestThePaletteOpensThePagesByTheirNames(t *testing.T) {
	chinese := settings.DefaultSettings()
	chinese.Language = settings.LanguageSimplifiedChinese
	for _, run := range []struct {
		settings settings.AppSettings
		query    string
		page     destination
	}{
		{settings.DefaultSettings(), "open settings", destSettings},
		{settings.DefaultSettings(), "open tasks", destTasks},
		{settings.DefaultSettings(), "show projects", destProjects},
		{chinese, "打开设置", destSettings},
		{chinese, "打开任务", destTasks},
		{chinese, "open settings", destSettings},
	} {
		ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(run.settings))
		ta.start()
		ta.key(mui.Cmd, mui.KeyK)
		ta.fill(ta.dialogField(ta.app.T("paletteTitle")), run.query, false)
		ta.key(0, mui.KeyEnter)
		if got := ta.app.shell.destination.Peek(); got != run.page {
			t.Errorf("%q opens %v: %q", run.query, got, ta.texts())
		}
	}
}
