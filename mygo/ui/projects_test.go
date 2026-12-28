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
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// projectRunner plays a vfox that has Node.js 22 and 24 and Maven 3.9.16, and in
// the project of the test uses that Maven only.
func projectRunner() *testsupport.FakeProcessRunner {
	return testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: projectList}).
		On("current", core.ProcessOutput{Stdout: projectCurrent})
}

// What `vfox list` says on the computer of the tests of the projects, and `vfox current` outside of a project.
const (
	projectList    = "All installed sdk versions\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0\n└─┬maven\n  └──3.9.16\n"
	projectCurrent = "nodejs -> N/A \nmaven -> 3.9.16\n"
)

// projectFolder is a folder of a project called my-app, whose .vfox.toml holds
// content.
func projectFolder(t *testing.T, content string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "my-app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

// addProject adds the project in folder in the dialog of the projects, and waits
// for what vfox says of it.
func (ta *testApp) addProject(folder string) {
	ta.t.Helper()
	ta.button("Add project")
	field, ok := ta.find(kit.RoleTextField, "Project folder")
	if !ok {
		ta.t.Fatalf("no field of the folder: %q", ta.texts())
	}
	ta.fill(field, folder, true)
	ta.until("the project", func() bool { return ta.app.shell.selectedProject.Peek() == folder })
	ta.until("what vfox says of the project", func() bool {
		resource := ta.app.model().Projects.Status(folder)
		return resource.HasValue() && !resource.IsLoading()
	})
	ta.settle()
}

func TestAProjectShowsWhatItAsksForAndPutsItRight(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\nmaven = \"3.9.16\"\ngolang = \"1.27.0\"\n")
	ta.button("Projects")
	ta.mustText("No projects yet")
	ta.snapshot("projects-empty")
	// A path that is not the folder of the machine is refused in the dialog.
	ta.button("Add project")
	field, _ := ta.find(kit.RoleTextField, "Project folder")
	ta.fill(field, "relative/app", true)
	ta.until("the reason", func() bool { return ta.text("Enter the full path of a folder.") })
	ta.button("Cancel")

	ta.addProject(folder)
	for _, text := range []string{
		"my-app", "golang 1.27.0", "Plugin not added", "maven 3.9.16", "nodejs 22", "Installed: 22.21.0",
	} {
		ta.mustText(text)
	}
	ta.snapshot("project")
	// Only what installing puts right is installed.
	ta.button("Install missing (1)")
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes golang@1.27.0")) == 1 })
	ta.until("it to end", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	// An installed version that the name stands for is used in the project.
	ta.buttonNear("nodejs 22", "Use 22.21.0")
	ta.until("the use", func() bool { return len(ta.runner.Calls("use --project nodejs@22.21.0")) == 1 })
	if call := ta.runner.Calls("use --project")[0]; call.WorkingDirectory != folder {
		t.Errorf("used in %q", call.WorkingDirectory)
	}
	ta.until("it to end", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	// vfox takes a tool of an added plugin out of the file; one of a plugin that is
	// not added has no menu.
	ta.buttonNear("maven 3.9.16", "Actions: maven")
	ta.snapshot("project-tool-menu")
	ta.click(kit.RoleMenuItem, "Remove from project")
	ta.until("the removal", func() bool { return len(ta.runner.Calls("unuse --project maven")) == 1 })
	if call := ta.runner.Calls("unuse --project")[0]; call.WorkingDirectory != folder {
		t.Errorf("removed in %q", call.WorkingDirectory)
	}
	ta.until("it to end", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Name == "Actions: golang" && n.Scope == "golang 1.27.0" {
			t.Error("a plugin that is not added has a menu")
		}
	}

	// The overview says what is missing and what the project uses.
	ta.button("Overview")
	ta.until("the project", func() bool { return ta.text("my-app: 2 versions are missing") })
	ta.mustText("golang 1.27.0, nodejs 22")
	ta.button("List")
	ta.mustText("golang 1.27.0 ✕ · nodejs 22 ✕ · maven 3.9.16")
	ta.snapshot("overview-project")
	ta.item("my-app: 2 versions are missing")
	if ta.app.shell.destination.Peek() != destProjects || ta.app.shell.selectedProject.Peek() != folder {
		t.Errorf("the project is open: %v %q", ta.app.shell.destination.Peek(), ta.app.shell.selectedProject.Peek())
	}

	// The version that the project uses says so where the versions are listed.
	ta.openPlugin("maven")
	ta.mustText("In my-app")

	// Removing it keeps its files.
	ta.button("Projects")
	ta.button("More actions")
	ta.click(kit.RoleMenuItem, "Remove from list")
	ta.mustText("No projects yet")
	if _, err := os.Stat(filepath.Join(folder, ".vfox.toml")); err != nil {
		t.Errorf("the file is gone: %v", err)
	}
	// It asked nothing: a snack bar says that the project is gone, and Undo puts it back, where it was.
	ta.mustText("Removed my-app")
	ta.button("Undo")
	ta.until("the project to be back", func() bool { return len(ta.app.model().Projects.List()) == 1 })
	ta.mustText("my-app")
	if ta.app.shell.destination.Peek() != destProjects || ta.app.shell.selectedProject.Peek() != folder {
		t.Errorf("the project is not open again: %v %q", ta.app.shell.destination.Peek(), ta.app.shell.selectedProject.Peek())
	}
}

// A .vfox.toml may come from anyone, and vfox would take a version that is a path
// into the paths of its folders (version-fox/vfox#899): the page says why such a
// tool is not installed, and offers nothing that would hand it to vfox.
func TestAProjectThatAsksForAPathOffersNoInstallOfIt(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\ngradle = \"x?/../../../../Documents\"\nnodejs = \"-x\"\ngolang = \"1.27.0\"\n")
	ta.button("Projects")
	ta.addProject(folder)
	ta.mustText("gradle x?/../../../../Documents")
	ta.mustText("Refused: with a path as a name or version, vfox could delete other folders")
	ta.mustText("Refused: vfox takes no such plugin name or version")
	ta.mustSay("Install missing (1)")
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Name == "Install" && (n.Scope == "gradle x?/../../../../Documents" || n.Scope == "nodejs -x") {
			t.Errorf("%s offers Install", n.Scope)
		}
	}
	ta.snapshot("project-refused")
	ta.button("Install missing (1)")
	ta.until("the installation", func() bool { return len(ta.runner.Calls("install --yes golang@1.27.0")) == 1 })
	ta.until("it to end", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	for _, call := range ta.runner.Calls("install") {
		if strings.Contains(strings.Join(call.Arguments, " "), "Documents") {
			t.Errorf("vfox was asked for %v", call.Arguments)
		}
	}
}

func TestAToolIsAddedToAProject(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "")
	ta.button("Projects")
	ta.addProject(folder)
	ta.mustText("No .vfox.toml yet")
	ta.snapshot("project-without-file")
	ta.button("Add tool")
	ta.mustText("Add a tool to my-app")
	ta.snapshot("project-add-tool")
	// The dialog starts at a version of a plugin, which another one replaces.
	ta.click(kit.RoleButton, "nodejs")
	ta.click(kit.RoleMenuItem, "maven")
	ta.button("Use in project")
	ta.until("the use", func() bool { return len(ta.runner.Calls("use --project maven@3.9.16")) == 1 })
}

func TestANarrowWindowShowsOneProjectAtATime(t *testing.T) {
	ta := newTestApp(t, projectRunner(), 412, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	ta.button("Projects")
	ta.addProject(folder)
	ta.mustText("maven 3.9.16")
	ta.button("Back")
	ta.mustText("my-app")
	ta.item("my-app")
	ta.mustText("maven 3.9.16")
}

func TestTheFoldersOfDevelopmentContainersAreSuggested(t *testing.T) {
	folder := projectFolder(t, "")
	box := testsupport.NewFakeEnvironment(env.Info{
		ID: boxID, Kind: env.KindContainer, Name: "payments-api", Project: folder, Instance: "1",
	}, testsupport.FixtureRunner(), t.TempDir())
	ta := newTestAppOn(t, "linux", projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()), box)
	ta.start()
	<-ta.app.workspace.Discover()
	ta.button("Projects")
	ta.mustText("Found in development containers")
	ta.snapshot("projects-suggested")
	ta.button("Add")
	ta.until("the project", func() bool { return ta.app.shell.selectedProject.Peek() == folder })
	if text := ta.text("Found in development containers"); text {
		t.Errorf("a listed folder is suggested: %q", ta.texts())
	}
	for _, text := range []string{"my-app"} {
		if !strings.Contains(strings.Join(ta.texts(), "\n"), text) {
			t.Errorf("no %q: %q", text, ta.texts())
		}
	}
}

// busy is whether the row of the project shows the progress of a task, and its Cancel.
func (ta *testApp) busy(row string) bool {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && (n.Name == "Cancel" || strings.HasPrefix(n.Name, "Cancel ")) && n.Scope == row {
			return true
		}
	}
	return false
}

// has is whether the row has the button.
func (ta *testApp) has(row, button string) bool {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && (n.Name == button || strings.HasPrefix(n.Name, button+" ")) && n.Scope == row {
			return true
		}
	}
	return false
}

// The row of a project follows only a task that is about it: one that installs the version that
// the file asks for, or that has the project use a version of the plugin or stop using it. The
// removal of another version, or a use in another folder, is not its business, and its buttons
// stay: a Cancel there would cancel that task.
func TestARowOfAProjectFollowsOnlyItsOwnTasks(t *testing.T) {
	processes := map[string]*testsupport.FakeRunningProcess{}
	var mu sync.Mutex
	runner := projectRunner()
	for _, command := range []string{
		"uninstall nodejs@24.11.1", "install --yes nodejs@23.0.0", "install --yes nodejs@24.11.1",
		"use --project nodejs@22.21.0", "unuse --project nodejs",
	} {
		runner.OnStart(command, func() *testsupport.FakeRunningProcess {
			process := testsupport.NewFakeRunningProcess()
			mu.Lock()
			defer mu.Unlock()
			processes[command] = process
			return process
		})
	}
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"23.0.0\"\n")
	ta.button("Projects")
	ta.addProject(folder)
	const row = "nodejs 23.0.0"
	model := ta.app.model()
	cli := model.Cli
	other := t.TempDir()
	for _, c := range []struct {
		name    string
		command func() (vfox.VfoxCommand, error)
		args    string
		busy    bool
	}{
		{"the removal of another version", func() (vfox.VfoxCommand, error) { return cli.Uninstall("nodejs", "24.11.1") }, "uninstall nodejs@24.11.1", false},
		{"the installation of another version", func() (vfox.VfoxCommand, error) { return cli.Install("nodejs", "24.11.1") }, "install --yes nodejs@24.11.1", false},
		{"a use in another folder", func() (vfox.VfoxCommand, error) {
			return cli.Use("nodejs", "22.21.0", core.UseScopeProject, other)
		}, "use --project nodejs@22.21.0", false},
		{"the installation of the version", func() (vfox.VfoxCommand, error) { return cli.Install("nodejs", "23.0.0") }, "install --yes nodejs@23.0.0", true},
		{"a use in the project", func() (vfox.VfoxCommand, error) {
			return cli.Use("nodejs", "22.21.0", core.UseScopeProject, folder)
		}, "use --project nodejs@22.21.0", true},
		{"an unuse in the project", func() (vfox.VfoxCommand, error) {
			return cli.Unuse("nodejs", core.UseScopeProject, folder)
		}, "unuse --project nodejs", true},
	} {
		command, err := c.command()
		if err != nil {
			t.Fatal(err)
		}
		task := model.Run(command)
		var process *testsupport.FakeRunningProcess
		ta.until("the task to run, "+c.name, func() bool {
			mu.Lock()
			defer mu.Unlock()
			process = processes[c.args]
			delete(processes, c.args)
			return process != nil
		})
		ta.settle()
		if got := ta.busy(row); got != c.busy {
			t.Errorf("%s: the row shows progress: %t, want %t (%q)", c.name, got, c.busy, ta.texts())
		}
		if !c.busy && (!ta.has(row, "Install") || !ta.has(row, "Actions: nodejs")) {
			t.Errorf("%s: the buttons of the row are gone (%q)", c.name, ta.texts())
		}
		process.Exit(0)
		ta.until("it to end, "+c.name, func() bool { return !task.Status().IsActive() })
		ta.settle()
	}
}

// The decisions of the pages read a tool of a project as the state says it, with the
// refusal that the application decides itself: of a path, and of a name that vfox does
// not take, which the phone leaves to the computer.
func TestThePagesReadTheToolsOfTheStateAsTheyAre(t *testing.T) {
	tool := state.ProjectTool{Sdk: "java", Required: "21", Current: "21.0.8", Plugin: true, Candidates: []string{"21.0.8-tem"}}
	want := pages.Tool{Sdk: "java", Required: "21", Current: "21.0.8", Plugin: true, Candidates: []string{"21.0.8-tem"}}
	if got := pageTool(tool); !reflect.DeepEqual(got, want) {
		t.Errorf("the pages read %+v as %+v, want %+v", tool, got, want)
	}
	for required, refused := range map[string]pages.Refusal{
		"x?/../../../../Documents": pages.RefusedPath, "-x": pages.RefusedName, "22.21.0": "",
	} {
		if got := pageTool(state.ProjectTool{Sdk: "nodejs", Required: required}).Refused; got != refused {
			t.Errorf("the pages read the refusal of nodejs %s as %q, want %q", required, got, refused)
		}
	}
	project := pageProject(state.Project{Path: "/work/app", File: true, Tools: []state.ProjectTool{tool}})
	if project.Path != "/work/app" || len(project.Tools) != 1 || !reflect.DeepEqual(project.Tools[0], want) {
		t.Errorf("the pages read the project as %+v", project)
	}
}

// The dialog that adds a tool follows what is installed: where the last version goes while it is open, as a task or
// another device uninstalls it, it says that there is none, and offers nothing to confirm.
func TestTheDialogThatAddsAToolSaysWhenNoVersionIsLeft(t *testing.T) {
	runner := projectRunner()
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Projects")
	ta.addProject(projectFolder(t, ""))
	ta.button("Add tool")
	ta.mustText("Add a tool to my-app")
	runner.On("list", core.ProcessOutput{}).On("current", core.ProcessOutput{})
	ta.app.model().Installed.Load()
	ta.until("the versions to go", func() bool {
		installed, ok := ta.app.model().Installed.Value()
		return ok && !ta.app.model().Installed.IsLoading() && len(installed) == 0
	})
	ta.settle()
	ta.mustText(ta.app.T("projectsAddToolEmpty"))
	if _, ok := ta.find(kit.RoleButton, "Use in project"); ok {
		t.Errorf("there is still something to confirm: %q", ta.texts())
	}
}

// Two projects of one name that use one version are two tags of that version.
func TestTwoProjectsOfOneNameAreTwoTagsOfTheVersionThatTheyUse(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, 2000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Projects")
	for range 2 {
		ta.addProject(projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n"))
	}
	ta.app.showSdk("maven")
	ta.until("the versions", func() bool { return ta.text(ta.app.T("versionInProject", "name", "my-app")) })
	ta.settle()
	count := 0
	for _, text := range ta.texts() {
		if text == ta.app.T("versionInProject", "name", "my-app") {
			count++
		}
	}
	if count != 2 {
		t.Errorf("%d tags of my-app: %q", count, ta.texts())
	}
}

// slowFiles stands for the files of a distribution or an SSH host, where every look takes as long as delay says.
type slowFiles struct {
	core.LocalFiles
	delay *atomic.Int64
}

func (f slowFiles) IsDir(path string) bool {
	time.Sleep(time.Duration(f.delay.Load()))
	return f.LocalFiles.IsDir(path)
}

// The undo of a removal looks for the folder in the environment, which takes a while in another one than the computer:
// the window does not wait for it, and the project comes back where it was.
func TestTheUndoOfARemovalDoesNotKeepTheWindowWaiting(t *testing.T) {
	const id = "wsl:Ubuntu"
	var delay atomic.Int64
	ubuntu := testsupport.NewFakeEnvironment(env.Info{ID: id, Kind: env.KindWSL, Name: "Ubuntu", Running: true},
		testsupport.FixtureRunner(), t.TempDir())
	ubuntu.SetFiles(slowFiles{delay: &delay})
	ta := newTestAppOn(t, "linux", testsupport.FixtureRunner(), windowWidth, windowHeight,
		settings.NewMemorySettingsStore(settings.DefaultSettings()), ubuntu)
	ta.start()
	<-ta.app.workspace.Discover()
	ta.settle()
	ta.app.selectEnvironment(id)
	ta.settle()
	model := ta.app.model()
	ta.until("vfox of the distribution", func() bool { return model.Vfox.Availability().Usable() })
	first, second := projectFolder(t, ""), projectFolder(t, "")
	model.Projects.Keep(first)
	model.Projects.Keep(second)
	ta.app.showProject(first)
	ta.settle()
	ta.button("More actions")
	ta.click(kit.RoleMenuItem, "Remove from list")
	// From now on a look into the distribution takes three seconds, as one over a slow connection does.
	delay.Store(int64(3 * time.Second))
	started := time.Now()
	ta.button("Undo")
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("pressing Undo kept the window waiting for %v", took.Round(100*time.Millisecond))
	}
	ta.until("the project to be back where it was", func() bool {
		list := model.Projects.List()
		return len(list) == 2 && list[0].Path == first && ta.app.shell.selectedProject.Peek() == first
	})
}

// On a wide page the first project shows beside the list although none was chosen, and its row looks as it does once it
// is chosen: what is wrong with it is not drawn in a colour of its own on the highlight.
func TestTheProjectBesideTheListLooksTheSameChosenOrNot(t *testing.T) {
	ta := newTestApp(t, projectRunner(), 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.app.navigate(destProjects)
	ta.settle()
	colour := func() (string, bool) {
		for _, n := range ta.nodes() {
			if n.Role == kit.RoleText && n.Text == "my-app" {
				return fmt.Sprintf("%+v", n.Color), true
			}
		}
		return "", false
	}
	ta.until("the state of the project", func() bool { _, ok := colour(); return ok })
	before, _ := colour()
	ta.app.showProject(folder)
	ta.settle()
	if after, _ := colour(); before != after {
		t.Errorf("the highlighted project draws its state in %s before it is chosen and in %s after", before, after)
	}
}

// The overview marks a missing version with a cross; assistive technology is told in words that it is missing.
func TestTheOverviewSaysInWordsWhatAProjectMisses(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.settle()
	ta.app.updateSettings(func(s *settings.AppSettings) { s.OverviewList = true })
	ta.until("the project to be listed", func() bool {
		_, ok := ta.find(kit.RoleListItem, "my-app, ")
		return ok
	})
	item, _ := ta.find(kit.RoleListItem, "my-app, ")
	if strings.Contains(item.Name, "✕") || !strings.Contains(item.Name, "nodejs 22 Not installed") {
		t.Errorf("assistive technology reads %q", item.Name)
	}
}

// A project whose versions only a version file such as .tool-versions names has them listed, with what they miss, on the
// page of the projects and on the overview, and none of them can be taken out of a project file that does not name them.
func TestAProjectOfVersionFilesAloneListsItsTools(t *testing.T) {
	ta := newTestApp(t, projectRunner(), 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "")
	if err := os.WriteFile(filepath.Join(folder, ".tool-versions"), []byte("maven 3.9.16\nnodejs 99.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the tools", func() bool { return ta.text("maven 3.9.16") })
	ta.mustText("nodejs 99.0.0")
	ta.mustText("Not installed\nFrom a version file such as .nvmrc")
	if ta.text("No .vfox.toml yet") || ta.text("This folder has no .vfox.toml yet") {
		t.Errorf("the project is said to have no file: %q", ta.texts())
	}
	for _, name := range []string{"Actions: maven", "Actions: nodejs"} {
		if _, ok := ta.find(kit.RoleButton, name); ok {
			t.Errorf("a tool of a version file is offered to be removed: %q", name)
		}
	}
	ta.app.navigate(destOverview)
	ta.app.updateSettings(func(s *settings.AppSettings) { s.OverviewList = true })
	ta.until("the project among what is in use", func() bool {
		_, ok := ta.find(kit.RoleListItem, "my-app, ")
		return ok
	})
}

// The folder of a project is copied from its header.
func TestTheFolderOfAProjectIsCopied(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the project", func() bool { return ta.text("maven 3.9.16") })
	ta.button("Copy")
	if !slices.Contains(ta.desktop.copied, folder) {
		t.Errorf("copied %q", ta.desktop.copied)
	}
}

// The folder of a project is on one line, whose middle gives way where the window is too narrow for it: the name stays,
// and assistive technology reads the whole folder.
func TestTheFolderOfAProjectGivesUpItsMiddle(t *testing.T) {
	ta := newTestApp(t, projectRunner(), 412, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	ta.app.model().Projects.Keep(folder)
	ta.app.showProject(folder)
	ta.until("the project", func() bool { return ta.text("maven 3.9.16") })
	ta.settle()
	var shown []string
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Mono && strings.Contains(n.Text, "…") {
			shown = append(shown, n.Text)
		}
	}
	if len(shown) != 1 || !strings.HasSuffix(shown[0], "…/my-app") {
		t.Errorf("the folder shows %q", shown)
	}
	if _, ok := ta.tester.AccessByRole(mui.RoleText, folder); !ok {
		t.Errorf("assistive technology does not read the folder whole")
	}
}
