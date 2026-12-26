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
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// projectRunner plays a vfox that has Node.js 22 and 24 and Maven 3.9.16, and in
// the project of the test uses that Maven only.
func projectRunner() *testsupport.FakeProcessRunner {
	return testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0 [alias: lts]\n└─┬maven\n  └──3.9.16\n"}).
		On("current", core.ProcessOutput{Stdout: "nodejs -> N/A \nmaven -> 3.9.16\n"})
}

func projectFolder(t *testing.T, content string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "my app")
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

func TestTheStatusOfAProject(t *testing.T) {
	runner := projectRunner()
	store := settings.NewMemorySettingsStore(settings.DefaultSettings())
	workspace := containerWorkspace(t, runner, store)
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	folder := projectFolder(t, "[tools]\nnodejs = \"22\"\nmaven = \"3.9.16\"\ngolang = \"1.27.0\"\njava = \"lts\"\n")
	if added, err := projects.Add(folder + string(os.PathSeparator)); err != nil || added != folder {
		t.Fatalf("%q %v", added, err)
	}
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	want := []state.ProjectRef{{Path: folder, Source: state.ProjectAdded}}
	if got := projects.List(); !reflect.DeepEqual(got, want) || got[0].Name() != "my app" {
		t.Fatalf("%+v", got)
	}
	if saved := store.Load().Projects; !reflect.DeepEqual(saved, []string{folder}) {
		t.Errorf("saved %v", saved)
	}
	status := projects.Status(folder)
	<-status.EnsureLoaded()
	project, ok := status.Value()
	if !ok || !project.File || status.Error() != nil {
		t.Fatalf("%+v %v", project, status.Error())
	}
	wantTools := []state.ProjectTool{
		{Sdk: "golang", Required: "1.27.0"},
		{Sdk: "java", Required: "lts"},
		{Sdk: "maven", Required: "3.9.16", Current: "3.9.16", Plugin: true},
		{Sdk: "nodejs", Required: "22", Plugin: true, Candidates: []string{"22.21.0"}},
	}
	if !reflect.DeepEqual(project.Tools, wantTools) || project.Missing() != 3 {
		t.Fatalf("%+v", project.Tools)
	}
	// The check of vfox has the installed SDKs read meanwhile, which asks what is
	// current outside of the project: only what ran in its folder is of the project.
	inFolder := func() int {
		count := 0
		for _, call := range runner.Calls("current") {
			if call.WorkingDirectory == folder {
				count++
			}
		}
		return count
	}
	asked := inFolder()
	if asked != 1 {
		t.Errorf("%+v", runner.Calls("current"))
	}
	// Only what installing puts right is installed: vfox adds a missing plugin.
	tasks, err := projects.InstallMissing(folder)
	if err != nil || len(tasks) != 2 || tasks[0].Command.CommandLine() != "vfox install --yes golang@1.27.0" ||
		tasks[1].Command.CommandLine() != "vfox install --yes java@lts" {
		t.Fatalf("%v %v", tasks, err)
	}
	// InstallMissing reads the project itself, and a task that finishes has it read again.
	waitFor(t, "the project to be asked about again", func() bool {
		return !tasks[1].Status().IsActive() && inFolder() > asked+1 && !status.IsLoading()
	})
	projects.Remove(folder)
	if len(projects.List()) != 0 || len(store.Load().Projects) != 0 {
		t.Error("the project is listed")
	}
	if _, err := os.Stat(filepath.Join(folder, ".vfox.toml")); err != nil {
		t.Error("removing a project keeps its files")
	}
}

// A .vfox.toml may come from anyone. vfox joins a version into the paths of its
// folders unchecked and removes one of them before it installs
// (version-fox/vfox#899), so that nothing that is a path may reach it.
func TestNothingOfAProjectThatIsAPathReachesVfox(t *testing.T) {
	runner := projectRunner()
	workspace := containerWorkspace(t, runner, nil)
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	folder := projectFolder(t, `[tools]
gradle = "x?/../../../../Documents"
testsdk = "x/../../../../Documents"
nodejs = ".."
golang = "1.27.0"
java = { version = "21\\..\\.." }
"../../x" = "1.0.0"
`)
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	status := projects.Status(folder)
	<-status.EnsureLoaded()
	project, ok := status.Value()
	if !ok || status.Error() != nil || len(project.Tools) != 6 {
		t.Fatalf("%+v %v", project, status.Error())
	}
	for _, tool := range project.Tools {
		want := vfox.RefusedPath
		if tool.Sdk == "golang" {
			want = ""
		}
		if tool.Refusal() != want || tool.Installable() != (want == "") || !tool.Missing() {
			t.Errorf("%+v: refusal %q, installable %v", tool, tool.Refusal(), tool.Installable())
		}
	}
	tasks, err := projects.InstallMissing(folder)
	if len(tasks) != 1 || tasks[0].Command.CommandLine() != "vfox install --yes golang@1.27.0" {
		t.Fatalf("%v %v", tasks, err)
	}
	for _, refused := range []string{
		"gradle@x?/../../../../Documents: Not a valid version, as it is a path", "testsdk@x/../../../../Documents: ",
		"nodejs@..: ", `java@21\..\..: `, "../../x@1.0.0: Not a valid plugin name",
	} {
		if err == nil || !strings.Contains(err.Error(), refused) {
			t.Errorf("no %q in %v", refused, err)
		}
	}
	<-tasks[0].Done()
	for _, call := range runner.Invocations() {
		for _, argument := range call.Arguments {
			if strings.Contains(argument, "..") {
				t.Errorf("vfox ran %q", call.Arguments)
			}
		}
	}
}

// A version with a no-break space, a vertical tab or NUL looks like one in a
// project and is none that vfox takes: "Install missing" does not queue it.
func TestAVersionWithABlankOrAControlCharacterIsNotInstalledForAProject(t *testing.T) {
	runner := projectRunner()
	workspace := containerWorkspace(t, runner, nil)
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	folder := projectFolder(t, `[tools]
gradle = "1.0.0 x"
zig = "1.0.0\u0000x"
scala = { version = "3.9.0\u000bx" }
golang = "1.27.0"
`)
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	status := projects.Status(folder)
	<-status.EnsureLoaded()
	project, ok := status.Value()
	if !ok || status.Error() != nil || len(project.Tools) != 4 {
		t.Fatalf("%+v %v", project, status.Error())
	}
	for _, tool := range project.Tools {
		want := vfox.RefusedName
		if tool.Sdk == "golang" {
			want = ""
		}
		if tool.Refusal() != want || tool.Installable() != (want == "") {
			t.Errorf("%+v: refusal %q, installable %v", tool, tool.Refusal(), tool.Installable())
		}
	}
	tasks, err := projects.InstallMissing(folder)
	if len(tasks) != 1 || tasks[0].Command.CommandLine() != "vfox install --yes golang@1.27.0" {
		t.Fatalf("%v %v", tasks, err)
	}
	if err == nil || strings.Count(err.Error(), "Not a valid version") != 3 {
		t.Errorf("the versions are not refused: %v", err)
	}
	<-tasks[0].Done()
	for _, call := range runner.Invocations() {
		for _, argument := range call.Arguments {
			if strings.ContainsAny(argument, " \u0000\u000b") {
				t.Errorf("vfox ran %q", call.Arguments)
			}
		}
	}
}

// vfox 1.1.0 prints the stored name of a version, so that a linked version that is
// called v9.9.9 is the current one, among the installed versions and in the
// project that asks for it: the pages mark it by comparing the names.
func TestALinkedVersionThatStartsWithAVIsTheCurrentOne(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬testsdk\n  ├──v9.9.9 (linked → /opt/sdk)\n  └──1.0.0\n"}).
		On("current", core.ProcessOutput{Stdout: "testsdk -> v9.9.9\n"})
	workspace := containerWorkspace(t, runner, nil)
	local := workspace.Local
	local.Vfox.Check()
	<-local.Installed.EnsureLoaded()
	installed, ok := local.Installed.Value()
	if !ok || len(installed) != 1 || !installed[0].HasCurrent || installed[0].Current != "v9.9.9" ||
		!slices.Contains(installed[0].Versions, installed[0].Current) {
		t.Fatalf("%+v", installed)
	}
	folder := projectFolder(t, "[tools]\ntestsdk = \"v9.9.9\"\n")
	if _, err := local.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	status := local.Projects.Status(folder)
	<-status.EnsureLoaded()
	project, ok := status.Value()
	if !ok || status.Error() != nil || len(project.Tools) != 1 || project.Tools[0].Current != "v9.9.9" || project.Missing() != 0 {
		t.Fatalf("%+v %v", project, status.Error())
	}
}

// A .vfox.toml that nests too deep is not parsed, and vfox is not asked about it:
// the real vfox reads the file with the same parser, in the folder of the project,
// and a file of 16 KB keeps it busy for 17 seconds (version-fox/vfox#907).
func TestAProjectFileThatNestsTooDeepIsUnreadableAndVfoxIsNotAskedAboutIt(t *testing.T) {
	runner := projectRunner()
	workspace := containerWorkspace(t, runner, nil)
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	for name, content := range map[string]string{
		"inline tables": "[tools]\nx = " + strings.Repeat("{a=", 4000) + "1" + strings.Repeat("}", 4000) + "\n",
		"a long key":    "[tools]\nmaven = \"3.9.16\"\n" + strings.Repeat("a.", 4000) + "a = 1\n",
	} {
		folder := projectFolder(t, content)
		if _, err := projects.Add(folder); err != nil {
			t.Fatal(err)
		}
		status := projects.Status(folder)
		<-status.EnsureLoaded()
		if _, ok := status.Value(); ok || !errors.Is(status.Error(), vfox.ErrProjectTooDeep) {
			t.Errorf("%s: %v", name, status.Error())
		}
		if _, err := projects.InstallMissing(folder); !errors.Is(err, vfox.ErrProjectTooDeep) {
			t.Errorf("%s: installing: %v", name, err)
		}
		for _, call := range runner.Calls("current") {
			if call.WorkingDirectory == folder {
				t.Errorf("%s: vfox ran in the folder of the project: %+v", name, call)
			}
		}
	}
}

// A project is read again after every task that finishes. A vfox that does not
// answer in its folder, as one that a project file keeps busy, is ended when the
// next read replaces it, and when the project is removed: one at most runs,
// where each read started one more before.
func TestAReadOfAProjectThatIsReplacedEndsItsVfox(t *testing.T) {
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	var running, ended atomic.Int32
	started := make(chan struct{}, 16)
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	runner := projectRunner().OnRun("current --json", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		if options.WorkingDirectory != folder {
			return core.ProcessOutput{Stdout: `{"sdks":[]}`}, nil
		}
		running.Add(1)
		defer running.Add(-1)
		started <- struct{}{}
		var done <-chan struct{}
		if options.Context != nil {
			done = options.Context.Done()
		}
		select {
		case <-done:
			ended.Add(1)
			return core.ProcessOutput{}, options.Context.Err()
		case <-stop:
			return core.ProcessOutput{}, errors.New("the test ended")
		}
	})
	workspace := containerWorkspace(t, runner, nil)
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	status := projects.Status(folder)
	for range 5 {
		status.Load()
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("vfox was not asked")
		}
	}
	waitFor(t, "the replaced reads to end", func() bool { return running.Load() == 1 && ended.Load() == 4 })
	projects.Remove(folder)
	waitFor(t, "the last read to end", func() bool { return running.Load() == 0 && ended.Load() == 5 })
}

func TestProjectsThatCannotBeRead(t *testing.T) {
	workspace := containerWorkspace(t, projectRunner(), nil)
	projects := workspace.Local.Projects
	if _, err := projects.Add("relative/app"); !errors.Is(err, state.ErrNotAbsolute) {
		t.Errorf("%v", err)
	}
	if _, err := projects.Add(filepath.Join(t.TempDir(), "gone")); !errors.Is(err, state.ErrNoDirectory) {
		t.Errorf("%v", err)
	}
	for content, check := range map[string]func(state.Project, error) bool{
		"": func(p state.Project, err error) bool { return err == nil && !p.File },
		"[tools": func(_ state.Project, err error) bool {
			return err != nil && strings.HasPrefix(err.Error(), ".vfox.toml")
		},
		"[tools]\n":     func(p state.Project, err error) bool { return err == nil && p.File && len(p.Tools) == 0 },
		"missing-after": func(_ state.Project, err error) bool { return errors.Is(err, state.ErrNoDirectory) },
	} {
		folder := projectFolder(t, content)
		if content == "missing-after" {
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
		}
		status := projects.Status(folder)
		<-status.EnsureLoaded()
		project, _ := status.Value()
		if !check(project, status.Error()) {
			t.Errorf("%q: %+v %v", content, project, status.Error())
		}
	}
}

// A development container lists the project that it has mounted, and the computer
// suggests the folders of the containers that it made.
func TestProjectsOfDevelopmentContainers(t *testing.T) {
	info := box("container:p", true)
	info.Project = "/home/u/app"
	container := testsupport.NewFakeEnvironment(info, projectRunner(), t.TempDir())
	container.SetWorkspace("/workspaces/app")
	inDistribution := box("container:q", true)
	inDistribution.Via, inDistribution.Project = "Ubuntu", "/home/me/own"
	distribution := testsupport.NewFakeEnvironment(env.Info{ID: "wsl:Ubuntu", Kind: env.KindWSL, Name: "Ubuntu", Running: true}, projectRunner(), "/home/me")
	workspace := containerWorkspace(t, testsupport.FixtureRunner(), nil, distribution, container,
		testsupport.NewFakeEnvironment(inDistribution, projectRunner(), "/root"))
	if got := workspace.Local.Projects.Suggestions(); !reflect.DeepEqual(got, []string{"/home/u/app"}) {
		t.Errorf("the computer suggests %v", got)
	}
	if got := model(t, workspace, "wsl:Ubuntu").Projects.Suggestions(); !reflect.DeepEqual(got, []string{"/home/me/own"}) {
		t.Errorf("the distribution suggests %v", got)
	}
	m := model(t, workspace, "container:p")
	if len(m.Projects.List()) != 0 || m.Projects.Suggestions() != nil {
		t.Errorf("before it is connected to: %v", m.Projects.List())
	}
	m.Vfox.Check()
	want := []state.ProjectRef{{Path: "/workspaces/app", Source: state.ProjectContainer}}
	if got := m.Projects.List(); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

// A project that was removed can be added again for a while, which is how a device undoes a removal without being asked to
// confirm it: only what was a project of the person's own, and only lately.
func TestAProjectThatWasRemovedIsForgottenForAWhileOnly(t *testing.T) {
	clock := newNoticeClock()
	runner := projectRunner()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: runner, SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()), Environment: map[string]string{"HOME": "/home/u"},
		Locator:      vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		FindInstalls: fakemachine.None, Clock: clock.Now,
	})
	t.Cleanup(workspace.Dispose)
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()

	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	if _, ok := projects.Forgotten(folder); ok {
		t.Fatal("a project that was never removed is forgotten")
	}
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	projects.Remove(folder)
	if got, ok := projects.Forgotten(folder); !ok || got != folder {
		t.Fatalf("a project that was removed a moment ago is not forgotten: %q %v", got, ok)
	}
	if _, ok := projects.Forgotten(folder + "/other"); ok {
		t.Error("a folder that was never a project is forgotten")
	}
	// Added again, it is listed, and no more forgotten.
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	if _, ok := projects.Forgotten(folder); ok {
		t.Error("a project that is listed again is forgotten")
	}
	// What is not a project of the person's own is not remembered when it goes: a folder that was never added.
	projects.Remove(filepath.Join(folder, "never-added"))
	if _, ok := projects.Forgotten(filepath.Join(folder, "never-added")); ok {
		t.Error("a folder that was never added is forgotten")
	}
	// A removal is forgotten after ten minutes.
	projects.Remove(folder)
	if _, ok := projects.Forgotten(folder); !ok {
		t.Fatal("the removal is not remembered")
	}
	for range 11 {
		clock.Now() // Each reading of this clock is a minute later.
	}
	if _, ok := projects.Forgotten(folder); ok {
		t.Error("a removal is remembered for longer than ten minutes")
	}
}

// A removal is remembered by the wall clock: its time carries no reading of the monotonic clock, which Go compares two
// times by where both have one, and which stops while the computer sleeps on Linux and macOS, so that the ten minutes
// would last as long again as the computer slept.
func TestTheTimeOfARemovalIsThatOfTheWallClock(t *testing.T) {
	workspace := newTestWorkspace(projectRunner(), "/home/u")
	t.Cleanup(workspace.Dispose)
	projects := workspace.Local.Projects
	folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
	if _, err := projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	projects.Remove(folder)
	// The String of a time that has the reading ends with it, as "m=+0.1".
	if times := state.RemovalTimes(projects); len(times) != 1 || strings.Contains(times[0].String(), " m=") {
		t.Errorf("the removals are remembered at %v", times)
	}
}

// Only the last twenty removals are remembered.
func TestOnlyTheLastRemovedProjectsAreForgotten(t *testing.T) {
	workspace := containerWorkspace(t, projectRunner(), settings.NewMemorySettingsStore(settings.DefaultSettings()))
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	var folders []string
	for range 22 {
		folder := projectFolder(t, "")
		if _, err := projects.Add(folder); err != nil {
			t.Fatal(err)
		}
		folders = append(folders, folder)
	}
	for _, folder := range folders {
		projects.Remove(folder)
	}
	for i, folder := range folders {
		if _, ok := projects.Forgotten(folder); ok != (i >= 2) {
			t.Errorf("removal %d of 22 is remembered: %v", i, ok)
		}
	}
}

// Looking at a project changes nothing in its folder: vfox would write a .vfox.toml beside a .tool-versions that it
// reads, so the application reads that file itself and runs no vfox in the folder. A vfox.toml is a project file as a
// .vfox.toml is.
func TestAProjectOfOtherFilesOfVersions(t *testing.T) {
	runner := projectRunner()
	workspace := containerWorkspace(t, runner, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	projects := workspace.Local.Projects
	workspace.Local.Vfox.Check()
	status := func(name, content string) (state.Project, string) {
		t.Helper()
		folder := projectFolder(t, "")
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := projects.Add(folder); err != nil {
			t.Fatal(err)
		}
		resource := projects.Status(folder)
		<-resource.EnsureLoaded()
		project, ok := resource.Value()
		if !ok || resource.Error() != nil {
			t.Fatalf("%+v %v", project, resource.Error())
		}
		return project, folder
	}
	asdf, folder := status(".tool-versions", "nodejs 22.21.0\nmaven 3.9.9 # not installed\ngolang 1.27.0\nnodejs lts/iron 22\n")
	want := []state.ProjectTool{
		{Sdk: "golang", Required: "1.27.0", Legacy: true, FromToolVersions: true},
		{Sdk: "maven", Required: "3.9.9", Fallback: "3.9.16", Legacy: true, FromToolVersions: true, Plugin: true},
		{Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0", Legacy: true, FromToolVersions: true, Plugin: true},
	}
	if asdf.File || !reflect.DeepEqual(asdf.Tools, want) {
		t.Errorf("%+v", asdf)
	}
	for _, call := range runner.Calls("") {
		if call.WorkingDirectory == folder {
			t.Errorf("vfox ran in the folder of a .tool-versions: %v", call.Arguments)
		}
	}
	// A .tool-versions that names no tool is left to vfox, which writes nothing of it, and reads the version files beside it.
	_, empty := status(".tool-versions", "java 21 17\n")
	if !slices.ContainsFunc(runner.Calls("current"), func(call testsupport.ProcessCall) bool { return call.WorkingDirectory == empty }) {
		t.Error("vfox did not run in the folder of a .tool-versions that names no tool")
	}
	toml, _ := status("vfox.toml", "[tools]\nmaven = \"3.9.16\"\n")
	want = []state.ProjectTool{{Sdk: "maven", Required: "3.9.16", Current: "3.9.16", Plugin: true}}
	if !toml.File || !reflect.DeepEqual(toml.Tools, want) {
		t.Errorf("%+v", toml)
	}
}

// A version file may name a release line of Node.js, which is no path to a folder, although vfox installs nothing of that
// name.
func TestAReleaseLineOfAVersionFileIsNotRefusedAsAPath(t *testing.T) {
	for required, want := range map[string]vfox.Refusal{"lts/iron": vfox.RefusedName, "lts/../../x": vfox.RefusedPath, "x/y": vfox.RefusedPath} {
		if got := (state.ProjectTool{Sdk: "nodejs", Required: required, Legacy: true}).Refusal(); got != want {
			t.Errorf("%s of a version file: %q", required, got)
		}
	}
	if got := (state.ProjectTool{Sdk: "nodejs", Required: "lts/iron"}).Refusal(); got != vfox.RefusedPath {
		t.Errorf("lts/iron of a .vfox.toml: %q", got)
	}
}
