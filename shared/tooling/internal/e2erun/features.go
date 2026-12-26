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

package e2erun

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// The features scenario is the application against the fake vfox, on a computer that has projects, doing what the features of
// the desktop that reach beyond the window do: the groups of projects, the plan, the terminal and the editor, the backup of the
// settings and the notes of a new release. What the application asks of vfox is read from the log of the fake (VFOX_PLUS_FAKE_LOG),
// the programs that it starts from the stand-ins that note how they were started (VFOX_PLUS_FAKE_LAUNCH_LOG), what it copies
// from the file that the end-to-end build writes the clipboard to, the files that it asks for are chosen through the files of
// the end-to-end build too, and the release is the one that the scenario serves (see appsession.Stage and the variables
// VFOX_PLUS_E2E_* of mygo/ui/e2e.go). Each part is a file of its own (features_*.go) and builds on the state that the one before
// left, as a person uses the application one thing after another.

// runFeatures runs the features scenario in a session of its own, with the stage around the application and a server of the
// releases that answers as the API of GitHub does.
func runFeatures(command []string, fixtures string, run runner) error {
	releases := newReleaseServer()
	defer releases.Close()
	config := appsession.Config{Command: command, Fixtures: fixtures, Stage: &appsession.Stage{UpdateAPI: releases.URL}}
	return run(config, "features", func(s *appsession.Session) { featuresScenario(s, releases) })
}

// featuresWait is how long the scenario waits for what the application does off its window: a file to be written, a program to be
// started.
const featuresWait = 30 * time.Second

// featuresProjects are the folders of the projects that the scenario adds.
type featuresProjects struct{ alpha, beta string }

// featuresScenario runs the parts of the scenario one after another.
func featuresScenario(s *appsession.Session, releases *releaseServer) {
	s.WaitForText("In use")
	projects := addFeaturesProjects(s)
	s.Step("groups")
	groupsScenario(s, projects)
	s.Step("plan")
	planScenario(s)
	s.Step("exec and terminal")
	execScenario(s)
	s.Step("editor")
	editorScenario(s, projects)
	s.Step("backup")
	backupScenario(s, projects)
	s.Step("notes of a release")
	releaseNotesScenario(s, releases)
	s.CheckNoTaskFailed()
}

// addFeaturesProjects makes two projects and adds them to the application: alpha asks for Node.js 24.11.1, and beta for nothing of
// Node.js, so that a version that is used in both leaves each in another state, which undoing it has to put back.
func addFeaturesProjects(s *appsession.Session) featuresProjects {
	projects := featuresProjects{alpha: filepath.Join(s.Sandbox, "alpha"), beta: filepath.Join(s.Sandbox, "beta")}
	for folder, content := range map[string]string{
		projects.alpha: "[tools]\nnodejs = \"24.11.1\"\n",
		projects.beta:  "[tools]\nmaven = \"3.9.16\"\n",
	} {
		s.Check(os.MkdirAll(folder, 0o755) == nil, "the folder of "+filepath.Base(folder)+" can be made")
		s.Check(os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o644) == nil, "its .vfox.toml can be written")
	}
	s.Navigate(appsession.Projects)
	for _, folder := range []string{projects.alpha, projects.beta} {
		s.ClickButton("Add project")
		s.Fill("Project folder", folder, false)
		s.TapDialog(true)
		s.WaitForKeyGone("confirm")
	}
	s.WaitForText("maven 3.9.16")
	s.ClickItem("alpha")
	s.WaitForText("nodejs 24.11.1")
	return projects
}

// settingsOf reads the settings that the application keeps on the disk.
func settingsOf(s *appsession.Session) map[string]any {
	data, err := os.ReadFile(filepath.Join(appsession.SettingsDir(s.Home), "settings.json"))
	if err != nil {
		s.Fail("read the settings of the application: %v", err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		s.Fail("the settings of the application are no JSON: %v\n%s", err, data)
	}
	return settings
}

// waitForSettings waits until the settings on the disk hold what the condition says, which the application writes a moment after
// the window shows it.
func waitForSettings(s *appsession.Session, description string, condition func(settings map[string]any) bool) map[string]any {
	var settings map[string]any
	s.WaitFor(description, featuresWait, func() bool {
		data, err := os.ReadFile(filepath.Join(appsession.SettingsDir(s.Home), "settings.json"))
		if err != nil {
			return false
		}
		settings = nil
		if json.Unmarshal(data, &settings) != nil {
			return false
		}
		return condition(settings)
	})
	return settings
}

// group is a group of the settings, as the file writes it.
type group struct {
	Name     string
	Projects []string
	Versions map[string]string
}

// groupsOf reads the groups from settings.
func groupsOf(settings map[string]any) []group {
	list, _ := settings["groups"].([]any)
	var groups []group
	for _, item := range list {
		object, _ := item.(map[string]any)
		one := group{Name: fmt.Sprint(object["name"]), Versions: map[string]string{}}
		projects, _ := object["projects"].([]any)
		for _, project := range projects {
			one.Projects = append(one.Projects, fmt.Sprint(project))
		}
		versions, _ := object["versions"].(map[string]any)
		for sdk, version := range versions {
			one.Versions[sdk] = fmt.Sprint(version)
		}
		groups = append(groups, one)
	}
	return groups
}

// groupNamed is the group that is called name in settings.
func groupNamed(settings map[string]any, name string) (group, bool) {
	for _, one := range groupsOf(settings) {
		if one.Name == name {
			return one, true
		}
	}
	return group{}, false
}

// samePath tells whether two paths name the same file, as the system compares them: they are written as the system or the
// application wrote them, which may differ in a link, a short name (Windows) or the case of a letter.
func samePath(a, b string) bool {
	resolve := func(path string) string {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		return filepath.Clean(path)
	}
	a, b = resolve(a), resolve(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// commandsOf are the commands of the calls, as they are typed: `use --project nodejs@22.21.0`.
func commandsOf(calls []fakevfox.Call) []string {
	lines := make([]string, len(calls))
	for i, call := range calls {
		lines[i] = strings.Join(call.Args, " ")
	}
	return lines
}

// changes are the calls that change the machine of vfox, which the application makes of the commands that people ask of it: it
// reads the state of vfox all the time, and those reads are of no interest to what a feature does.
func changes(call fakevfox.Call) bool {
	if len(call.Args) == 0 {
		return false
	}
	switch call.Args[0] {
	case "use", "unuse", "install", "uninstall", "add", "remove":
		return true
	}
	return false
}
