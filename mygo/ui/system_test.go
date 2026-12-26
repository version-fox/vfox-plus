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
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/installs"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// systemApp is the application against a vfox whose plugins find SDKs of the
// system and whose doctor finds what changed since they were installed.
func systemApp(t *testing.T, runner *testsupport.FakeProcessRunner) *testApp {
	t.Helper()
	ta := newTestApp(t, runner, windowWidth, 900, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	return ta
}

// openSystem goes from the overview to the SDKs of the system once the plugins
// have looked.
func (ta *testApp) openSystem() {
	ta.t.Helper()
	ta.until("what the plugins find", func() bool { return ta.text("5 SDKs not managed by vfox") })
	ta.button("View")
	ta.until("the page", func() bool { return ta.text("Ready to link") && !ta.app.model().System.Snapshot().Scanning })
	ta.settle()
}

// ran reports whether vfox was run with the arguments.
func (ta *testApp) ran(args string) bool {
	return slices.ContainsFunc(ta.runner.Invocations(), func(call testsupport.ProcessCall) bool {
		return strings.Join(call.Arguments, " ") == args
	})
}

// The snack bars keep above the toolbar of a selection, whose buttons they would cover while they show, and come back down
// once it goes: the snack bar of a link that is done is over the list, not over Link 2 selected.
func TestTheSnackBarsKeepAboveTheToolbarOfASelection(t *testing.T) {
	runner := testsupport.SystemRunner()
	runner.On("link flutter@3.38.5 /home/u/development/flutter", core.ProcessOutput{Stdout: "Linked.\n"})
	ta := systemApp(t, runner)
	ta.openSystem()
	ta.item("Select golang 1.26.4")
	ta.item("Select java 21.0.4-ms")
	ta.button("Link")
	ta.until("the link", func() bool { return ta.ran("link flutter@3.38.5 /home/u/development/flutter") })
	// The snack bar says so once the task has ended, which is after vfox ran, and later on a machine that is busy.
	ta.until("the snack bar of the link", func() bool { return ta.text("Link flutter@3.38.5: done") })
	ta.settle()
	text := func(text string) *kit.Node {
		t.Helper()
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleText && n.Text == text && n.Visible() {
				return n
			}
		}
		t.Fatalf("no text %q on screen: %q", text, ta.texts())
		return nil
	}
	// The button says its number as a counter inside its label (ButtonSpec.Count), which is the one text of the button.
	said, bar := text("Link flutter@3.38.5: done"), text("Link 2 selected")
	// A snack bar is at least 48 dp high, around its text.
	if bottom := said.Rect.Y + said.Rect.H + 14; bottom > bar.Rect.Y-gapS {
		t.Errorf("the snack bar goes down to %v, over the toolbar, whose button is at %v", bottom, bar.Rect.Y)
	}
	ta.button("Clear")
	if room := ta.app.env.SnackbarRoom.Peek(); room != 0 {
		t.Errorf("the snack bars keep %v dp for a toolbar that is gone", room)
	}
}

// The overview says how many SDKs of the system vfox does not manage, and their
// page lists them, with the plugins that cannot look and what vfox leaves out.
// One of them is linked by its button, and several once they are selected and the
// person agreed.
func TestTheSDKsOfTheSystemAreLinkedOneOrSeveralAtOnce(t *testing.T) {
	runner := testsupport.SystemRunner()
	for _, link := range []string{
		"link flutter@3.38.5 /home/u/development/flutter", "link golang@1.26.4 /opt/go", "link java@21.0.4-ms /opt/jdk-21",
	} {
		runner.On(link, core.ProcessOutput{Stdout: "Linked.\n"})
	}
	ta := systemApp(t, runner)
	ta.openSystem()
	for _, text := range []string{
		"SDKs on this computer", "flutter 3.38.5", "golang 1.26.4", "nodejs 18.20.4", "Plugins that cannot look", "mvn2",
		"Left out", "flutter 3.47.7",
	} {
		ta.mustText(text)
	}
	ta.snapshot("system")
	ta.button("Link")
	ta.until("the link", func() bool { return ta.ran("link flutter@3.38.5 /home/u/development/flutter") })
	ta.settle()
	ta.item("Select golang 1.26.4")
	ta.item("Select java 21.0.4-ms")
	ta.button("Link 2 selected")
	ta.mustText("Link 2 SDKs?")
	ta.snapshot("system-link-selected")
	ta.button("Link")
	ta.until("the links", func() bool {
		return ta.ran("link golang@1.26.4 /opt/go") && ta.ran("link java@21.0.4-ms /opt/jdk-21")
	})
	ta.settle()
	if _, ok := ta.find(kit.RoleButton, "Link 2 selected"); ok {
		t.Error("the SDKs that were linked stay selected")
	}
	// Selecting all, and nothing.
	ta.button("Select all")
	ta.button("Clear")
	if len(ta.app.selectedFound(found(ta.app.model().System.Snapshot()))) != 0 {
		t.Error("clearing leaves SDKs selected")
	}
	// A plugin that cannot look has its folder linked by hand.
	ta.button("Link a folder")
	ta.mustText("Link mvn2 at a directory")
}

// A name that an alias has cannot be linked: the dialog that asks for another
// one says why.
func TestAFoundSDKWhoseNameIsTakenIsLinkedUnderAnother(t *testing.T) {
	runner := testsupport.SystemRunner()
	runner.On("alias list flutter", core.ProcessOutput{Stdout: "flutter@3.38.5 -> flutter@3.47.7-x64\n"})
	runner.On("link flutter@3.38.5-system /home/u/development/flutter", core.ProcessOutput{Stdout: "Linked.\n"})
	ta := systemApp(t, runner)
	ta.openSystem()
	ta.button("Link")
	ta.until("the question", func() bool {
		return ta.text("3.38.5 is an alias of flutter@3.47.7-x64: remove the alias, or choose another name.")
	})
	ta.mustText("Link flutter at a directory")
	ta.snapshot("system-link-name")
	// The dialog starts with another name and the directory that was found.
	ta.button("Link")
	ta.until("the link", func() bool { return ta.ran("link flutter@3.38.5-system /home/u/development/flutter") })
}

// A plugin may find an SDK whose version is no name that vfox takes, with a space
// or parentheses: it is linked under one that vfox takes, alone and with others,
// where the page ended with an index out of range.
func TestAFoundSDKWhoseVersionIsNoNameIsLinkedUnderAValidOne(t *testing.T) {
	runner := testsupport.SystemRunner()
	detection := testsupport.FixtureOutput("detect-system-flutter", 1)
	detection.Stdout = strings.Replace(detection.Stdout, "flutter@3.38.5  ", "flutter@3.38.5 (beta)  ", 1)
	runner.On("link --detect flutter", detection)
	// The installed flutter is called system already.
	link := "link flutter@system-2 /home/u/development/flutter"
	runner.On(link, core.ProcessOutput{Stdout: "Linked.\n"})
	ta := systemApp(t, runner)
	ta.openSystem()
	ta.mustText("flutter 3.38.5 (beta)")
	ta.button("Link")
	ta.until("the link", func() bool { return ta.ran(link) })
	ta.settle()
	// So it is once it is selected, which the fake vfox did not link.
	ta.item("Select flutter 3.38.5 (beta)")
	ta.button("Link 1 selected")
	ta.mustText("Link 1 SDK?")
	ta.button("Link")
	ta.until("the second link", func() bool { return len(runner.Calls(link)) == 2 })
}

// What the doctor finds says what the application can do about it, which asks
// before it removes anything, and its details say what changed.
func TestTheFindingsOfTheDoctorSayWhatCanBeDone(t *testing.T) {
	runner := testsupport.SystemRunner()
	runner.On("uninstall java@11-system", core.ProcessOutput{Stdout: "Uninstalled.\n"})
	ta := systemApp(t, runner)
	ta.until("the report", func() bool { return ta.text("java@11-system lost its folder") })
	// Its folder is gone, so there is nothing to put back and nothing to ask: unlinking runs at once.
	ta.button("Unlink")
	ta.until("the unlink", func() bool { return ta.ran("uninstall java@11-system") })
	ta.item("flutter@system changed")
	ta.mustText("What changed")
	ta.mustText("head: 3b62efc2a3da49882f43c9aa3b1d2d3f4a1c0f9e → a1b2c3d4e5f60718293a4b5c6d7e8f9012345678")
	ta.mustText("vfox does not own a linked SDK; this is the owner's change.")
	ta.snapshot("finding-drift")
	if _, ok := ta.find(kit.RoleButton, "Reinstall"); ok {
		t.Error("a linked SDK that changed is offered to be reinstalled, which vfox refuses")
	}
	ta.button("Close")
	ta.button("Reinstall")
	ta.mustText("Reinstall flutter@3.47.7-x64?")
	ta.mustText("vfox removes the copy that is there first: if the download fails, no version is left.")
}

// containing is how many texts on screen hold text.
func (ta *testApp) containing(text string) int {
	count := 0
	for _, shown := range ta.texts() {
		if strings.Contains(shown, text) {
			count++
		}
	}
	return count
}

func (ta *testApp) mustContain(text string) {
	ta.t.Helper()
	if ta.containing(text) == 0 {
		ta.t.Fatalf("no text holding %q on screen; there is %q", text, ta.texts())
	}
}

// openFound opens the SDKs of the system once the plugins have looked and the
// places that other tools install them have been looked in.
func (ta *testApp) openFound() {
	ta.t.Helper()
	ta.app.showSystem()
	ta.until("what is found", func() bool {
		snapshot := ta.app.model().System.Snapshot()
		return ta.text("Ready to link") && !snapshot.Scanning && len(snapshot.Outside) > 0
	})
	ta.settle()
}

// machineApp is the application against a vfox whose plugins find SDKs of the
// system, on a machine that other tools installed SDKs on.
func machineApp(t *testing.T, runner *testsupport.FakeProcessRunner) *testApp {
	t.Helper()
	ta := newTestApp(t, runner, windowWidth, 900, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.useMachine("linux")
	ta.start()
	return ta
}

// The SDKs that other tools installed are listed by SDK with their sources, which
// narrow them: one of a plugin that is not added adds it and is linked, and one
// in a folder of other programs offers to install its version with vfox.
func TestTheSDKsOfOtherToolsAreListedBySDKAndLinked(t *testing.T) {
	const gradle = "/home/u/.sdkman/candidates/gradle/8.11.1"
	runner := testsupport.SystemRunner()
	runner.On("add gradle", core.ProcessOutput{Stdout: "Added.\n"})
	runner.On("link gradle@8.11.1 "+gradle, core.ProcessOutput{Stdout: "Linked.\n"})
	runner.On("alias list gradle", core.ProcessOutput{})
	ta := machineApp(t, runner)
	ta.openFound()
	for _, text := range []string{
		"clang · Plugin not added", "/home/u/.sdkman/candidates/gradle/8.11.1 · SDKMAN!", "Gradle Wrapper", "nvm", "System",
		"/usr · apt · Shared folder",
	} {
		ta.mustContain(text)
	}
	ta.snapshot("system-machine")
	// The chip of a source narrows the SDKs to its; those of few are folded away.
	if _, shown := ta.find(kit.RoleButton, "Gradle Wrapper 1"); shown {
		t.Error("every source shows")
	}
	ta.reveal(kit.RoleButton, "SDKMAN! 7")
	ta.button("SDKMAN! 7")
	if ta.containing("nodejs 22.12.0") != 0 || ta.containing("gradle 8.11.1") == 0 {
		t.Errorf("narrowed to SDKMAN!: %q", ta.texts())
	}
	ta.button("15 more")
	ta.button("Gradle Wrapper 1")
	if ta.containing("gradle 8.11.1") != 0 || ta.containing("gradle 8.10.2") == 0 {
		t.Errorf("narrowed to the wrapper of Gradle: %q", ta.texts())
	}
	ta.button("Fewer")
	// The chip chosen stays among those shown.
	ta.button("Gradle Wrapper 1")
	// An SDK of a plugin that is not added adds it first.
	ta.app.pages.systemSelected.Set(nil)
	name := "Select gradle 8.11.1, " + gradle + " · SDKMAN!"
	ta.reveal(kit.RoleListItem, name)
	ta.item(name)
	// The toolbar at the foot of the page links what is selected, however far the
	// list is scrolled.
	ta.button("Link 1 selected")
	ta.mustContain("vfox+ adds these plugins first: gradle.")
	ta.mustContain("gradle@8.11.1 ← " + gradle)
	ta.button("Link")
	ta.until("the plugin and the link", func() bool { return ta.ran("add gradle") && ta.ran("link gradle@8.11.1 "+gradle) })
	ta.settle()
	// The version of an SDK in a folder of other programs is installed with vfox.
	ta.reveal(kit.RoleButton, "Install with vfox")
	ta.button("Install with vfox")
	d := ta.app.pages.detail
	if d == nil || d.name != "nodejs" || !d.browsing.Peek() || d.controller.Query() != "18.19.1" {
		t.Errorf("shows %+v", d)
	}
}

// The page of a plugin lists the SDKs of other tools that the plugin does not
// find itself.
func TestThePageOfAPluginListsTheSDKsOfOtherTools(t *testing.T) {
	const jdk = "/home/u/.sdkman/candidates/java/21.0.5-tem"
	runner := testsupport.SystemRunner()
	runner.On("link java@21.0.5-tem "+jdk, core.ProcessOutput{Stdout: "Linked.\n"})
	runner.On("alias list java", core.ProcessOutput{})
	ta := machineApp(t, runner)
	ta.openPlugin("java")
	ta.addMore("Link one on this computer…")
	ta.until("the SDKs of other tools", func() bool { return ta.text("Installed by other tools") })
	ta.settle()
	ta.mustContain("java 21.0.5-tem")
	ta.mustContain(jdk + " · SDKMAN!")
	// What the plugin finds is not listed twice.
	if count := ta.containing("/opt/jdk-21"); count != 1 {
		t.Errorf("/opt/jdk-21 shows %d times", count)
	}
	ta.snapshot("detected-others")
	ta.reveal(kit.RoleButton, "Link")
}

// countFinds counts from now on the looks in the places that other tools install SDKs in, on the machine of useMachine.
func (ta *testApp) countFinds() *atomic.Int32 {
	ta.t.Helper()
	var finds atomic.Int32
	find := *ta.installs.Load()
	counted := func(id string, rules map[string][]profile.InstallRule) (installs.Machine, []installs.Install, error) {
		finds.Add(1)
		return find(id, rules)
	}
	ta.installs.Store(&counted)
	return &finds
}

// lookAgain has another configuration of vfox answer, through which it stays ready: what the plugins found and what was found
// in the places of the other tools goes, and is looked for again where something asks.
func (ta *testApp) lookAgain() {
	ta.t.Helper()
	ta.app.model().UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.ExtraEnvironment = map[string]string{"VFOX_PLUS_TEST": "1"}
		return current
	})
}

// What was found goes when another configuration of vfox answers, through which vfox stays ready, and the page of the SDKs of
// the system that shows it has the plugins and the places of the other tools looked in again, as the overview does: the page
// said that nothing was found until the person went to another page and back.
func TestThePageOfTheSystemLooksAgainOnceWhatWasFoundWent(t *testing.T) {
	runner := testsupport.SystemRunner()
	ta := machineApp(t, runner)
	ta.openFound()
	finds := ta.countFinds()
	looked := len(runner.Calls("link --detect golang"))
	ta.lookAgain()
	ta.until("the plugins and the places of the other tools to be looked in again", func() bool {
		return len(runner.Calls("link --detect golang")) > looked && finds.Load() > 0
	})
	ta.openFound()
	ta.mustContain("/home/u/.sdkman/candidates/gradle/8.11.1 · SDKMAN!")
}

// The dialog that links an SDK of the computer to a plugin looks again in the places of the other tools once what was found
// there went, as when another configuration of vfox answered as the window opened: it listed only what the plugin finds, as
// it lists what an overview or a page looked for before.
func TestTheDialogThatLinksAnSDKOfTheComputerLooksAgainForTheSDKsOfOtherTools(t *testing.T) {
	runner := testsupport.SystemRunner()
	runner.On("alias list java", core.ProcessOutput{})
	ta := machineApp(t, runner)
	ta.openPlugin("java")
	ta.addMore("Link one on this computer…")
	ta.until("the SDKs of other tools", func() bool { return ta.text("Installed by other tools") })
	finds := ta.countFinds()
	ta.lookAgain()
	ta.until("the places of the other tools to be looked in again", func() bool { return finds.Load() > 0 })
	ta.until("the SDKs of other tools again", func() bool {
		return ta.text("Installed by other tools") && !ta.app.model().System.Snapshot().Scanning
	})
	ta.settle()
	ta.mustContain("/home/u/.sdkman/candidates/java/21.0.5-tem · SDKMAN!")
}

// The page of a plugin that has no version installed, which lists what the plugin and the places of the other tools find for
// it, looks in those places again once what was found there went: it looked in them only as it opened.
func TestThePageOfAPluginWithoutVersionsLooksAgainInThePlacesOfOtherTools(t *testing.T) {
	ta := machineApp(t, testsupport.SystemRunner())
	ta.openPlugin("mvn2")
	ta.until("what is found for it", func() bool { return ta.text("Found on this computer") })
	finds := ta.countFinds()
	ta.lookAgain()
	ta.until("the places of the other tools to be looked in again", func() bool { return finds.Load() > 0 })
}

// A machine without SDKs besides those of vfox says where it looks.
func TestAMachineWithoutOtherSDKsSaysWhereItLooks(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner().
		On("--version", testsupport.FixtureOutput("version", 0)).On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n"}).
		On("current", core.ProcessOutput{})
	ta := systemApp(t, runner)
	ta.app.showSystem()
	ta.until("what is found", func() bool { return !ta.app.model().System.Snapshot().Scanning && ta.text("No other SDKs found") })

	ta.mustText("Add plugin")
}

// What the plugins found goes when another configuration of vfox answers, through which vfox stays ready, and the overview
// that shows it has them look again: the overview said nothing of the SDKs of the system, else, until the person went to
// another page and back.
func TestTheOverviewLooksAgainOnceWhatThePluginsFoundWent(t *testing.T) {
	runner := testsupport.SystemRunner()
	ta := systemApp(t, runner)
	ta.until("what the plugins find", func() bool { return ta.text("5 SDKs not managed by vfox") })
	looked := len(runner.Calls("link --detect golang"))
	model := ta.app.model()
	model.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.ExtraEnvironment = map[string]string{"VFOX_PLUS_TEST": "1"}
		return current
	})
	ta.until("the plugins to look again", func() bool { return len(runner.Calls("link --detect golang")) > looked })
	ta.until("what they find", func() bool {
		return ta.text("5 SDKs not managed by vfox") && !model.System.Snapshot().Scanning
	})
	for _, call := range runner.Calls("link --detect golang")[looked:] {
		if call.Environment["VFOX_PLUS_TEST"] != "1" {
			t.Errorf("a plugin looked with the configuration before: %+v", call)
		}
	}
}

// A plugin that is added while the page shows it, as by the button of one of its installs, is one that the others link
// with: their button said "Add and link" still, and added the plugin again, which fails, and linked nothing.
func TestAnInstallOfAPluginThatWasAddedMeanwhileIsLinkedOnTheDesktop(t *testing.T) {
	runner := testsupport.SystemRunner()
	var added atomic.Bool
	list := testsupport.FixtureOutput("list-system", 0)
	runner.OnDynamic("list", func() core.ProcessOutput {
		out := list
		if added.Load() {
			out.Stdout = strings.Replace(out.Stdout, "├──mvn2", "├──mvn2\n├──gradle", 1)
		}
		return out
	})
	runner.OnDynamic("add gradle", func() core.ProcessOutput {
		added.Store(true)
		return core.ProcessOutput{Stdout: "Added.\n"}
	})
	runner.On("link gradle@8.11.1 /home/u/.sdkman/candidates/gradle/8.11.1", core.ProcessOutput{Stdout: "Linked.\n"})
	runner.On("alias list gradle", core.ProcessOutput{})
	ta := machineApp(t, runner)
	ta.openFound()
	buttons := func() map[string]*kit.Node {
		out := map[string]*kit.Node{}
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleButton && (n.Name == "Add and link" || n.Name == "Link") && strings.Contains(n.Scope, "gradle ") {
				out[n.Scope+": "+n.Name] = n
			}
		}
		return out
	}
	ta.reveal(kit.RoleListItem, "Select gradle 8.11.1")
	ta.settle()
	ta.pressNode(buttons()["gradle 8.11.1: Add and link"])
	ta.until("the link", func() bool { return ta.ran("link gradle@8.11.1 /home/u/.sdkman/candidates/gradle/8.11.1") })
	ta.until("the tasks to end", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	ta.reveal(kit.RoleListItem, "Select gradle 8.10.2")
	ta.settle()
	if got := buttons(); got["gradle 8.10.2: Link"] == nil {
		var shown []string
		for name := range got {
			shown = append(shown, name)
		}
		t.Fatalf("the other install offers %q", shown)
	}
}

// findsInstall has the machine of the application find one install more than it found until now, and has the application scan it again.
func (ta *testApp) findsInstall(more installs.Install) {
	ta.t.Helper()
	found := *ta.installs.Load()
	with := func(root string, rules map[string][]profile.InstallRule) (installs.Machine, []installs.Install, error) {
		machine, all, err := found(root, rules)
		return machine, append(slices.Clone(all), more), err
	}
	ta.installs.Store(&with)
	ta.app.model().System.RescanInstalls()
}

// What installed an SDK, where more than one place says so, is a list, which the language writes with its own separator, as the other
// lists of the window.
func TestTheSourcesOfAnInstallAreListedWithTheSeparatorOfTheLanguage(t *testing.T) {
	for _, c := range []struct {
		language settings.LanguagePreference
		sources  string
	}{
		{settings.LanguageEnglish, "SDKMAN!, Homebrew"},
		{settings.LanguageSimplifiedChinese, "SDKMAN!、Homebrew"},
	} {
		t.Run(string(c.language), func(t *testing.T) {
			ta := machineApp(t, testsupport.SystemRunner())
			// openFound waits for what the page says in English, so that the language is chosen after it.
			ta.openFound()
			ta.inLanguage(c.language)
			ta.settle()
			// The plugin of this install is the first by name, so that its row is at the top of the list.
			ta.findsInstall(installs.Install{
				Plugin: "aaa", Sources: []string{"sdkman", "homebrew"}, Version: "1.0", Path: "/opt/aaa/1.0", Resolved: "/opt/aaa/1.0",
			})
			want := "/opt/aaa/1.0 · " + c.sources
			ta.until("the install of two sources", func() bool { return ta.containing(want) > 0 })
		})
	}
}
