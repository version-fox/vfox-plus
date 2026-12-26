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
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// The files of the two projects as vfox leaves them: after it used Node.js 22.21.0 in them, and after it put each back on what it asked
// for before (alpha on Node.js 24.11.1, beta, which asked for none, on none), which is how addFeaturesProjects made them.
const (
	alphaUsed, alphaBack = "[tools]\nnodejs = \"22.21.0\"\n", "[tools]\nnodejs = \"24.11.1\"\n"
	betaUsed, betaBack   = "[tools]\nmaven = \"3.9.16\"\nnodejs = \"22.21.0\"\n", "[tools]\nmaven = \"3.9.16\"\n"
)

// vfoxWrites plays what vfox does to the .vfox.toml of a project that it uses a version in, or takes one out of, which the fake vfox does
// not of itself: it keeps no state (vfoxWillWrite has it do so as a use runs). The undo of the application puts a project back only while
// its file still asks for the version that the change set, so the files have to say what vfox would have made of them.
func vfoxWrites(s *appsession.Session, folder, content string) {
	s.Check(os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o644) == nil, "the .vfox.toml of "+filepath.Base(folder)+" can be written")
}

// vfoxWillWrite is what the next `vfox use --project` in the folder leaves in its .vfox.toml (fakevfox.ProjectFileNext). vfox writes it
// before it ends, and the application reads it there at once, which its undo compares the file with: writing it after the use would be late.
func vfoxWillWrite(s *appsession.Session, folder, content string) {
	s.Check(os.WriteFile(filepath.Join(folder, fakevfox.ProjectFileNext), []byte(content), 0o644) == nil,
		"what vfox writes in "+filepath.Base(folder)+" can be said")
}

// groupsScenario is a group of projects, from its making to its undoing: it is named, the two projects join it, a version is set
// for the group, which runs `vfox use --project` in the folder of each of them (the fake vfox says where each ran), and undoing
// that puts each project back on what it asked for before, a project that asked for nothing of the plugin on none. A project leaves
// its group and comes back, and a group that is deleted comes back whole.
func groupsScenario(s *appsession.Session, projects featuresProjects) {
	s.Navigate(appsession.Projects)

	s.Step("a group is made, and opens")
	s.PressKey("new-group")
	s.Fill("Name", "backend", true)
	s.WaitForText("backend")
	s.WaitForText("No projects yet.")
	waitForSettings(s, "the group in the settings", func(settings map[string]any) bool {
		_, found := groupNamed(settings, "backend")
		return found
	})

	s.Step("the projects join it")
	s.ChooseMenuItemOf("group-add-project", "alpha")
	s.WaitForSnack("alpha joined backend.")
	s.ChooseMenuItemOf("group-add-project", "beta")
	s.WaitForSnack("beta joined backend.")
	tree := s.WaitUntilKeys("the two projects in the group", "member:", 2)
	s.Check(!tree.ShowsContaining("No projects yet."), "a group with projects does not say that it has none")
	settings := waitForSettings(s, "the projects of the group in the settings", func(settings map[string]any) bool {
		one, found := groupNamed(settings, "backend")
		return found && len(one.Projects) == 2
	})
	backend, _ := groupNamed(settings, "backend")
	s.Check(samePath(backend.Projects[0], projects.alpha) && samePath(backend.Projects[1], projects.beta),
		fmt.Sprintf("the group holds alpha and beta, in the order that they joined: %v", backend.Projects))

	s.Step("a version is set for the group")
	vfoxWillWrite(s, projects.alpha, alphaUsed)
	vfoxWillWrite(s, projects.beta, betaUsed)
	before := len(s.Calls())
	setGroupVersion(s, "backend", "nodejs", "22.21.0")
	s.WaitForSnack("Using nodejs@22.21.0 in 2 projects.")
	used := s.WaitForCalls("vfox use in both projects", before, 2, func(call fakevfox.Call) bool { return call.Is("use", "--project", "nodejs@22.21.0") })
	s.Check(len(used) == 2 && samePath(used[0].Dir, projects.alpha) && samePath(used[1].Dir, projects.beta),
		fmt.Sprintf("`vfox use --project nodejs@22.21.0` ran once in each project, in the order of the group: %+v", used))
	s.WaitForSnack("nodejs@22.21.0 is used in 2 projects.")
	s.WaitForKey("version:nodejs")
	s.Check(s.Tree().ShowsContaining("22.21.0"), "the group says which version it keeps")
	settings = waitForSettings(s, "the version of the group in the settings", func(settings map[string]any) bool {
		one, _ := groupNamed(settings, "backend")
		return one.Versions["nodejs"] == "22.21.0"
	})
	s.Check(len(changesOf(s.CallsAfter(before))) == 2, fmt.Sprintf("nothing else was changed: %v", commandsOf(changesOf(s.CallsAfter(before)))))

	s.Step("undoing it puts each project back on what it asked for")
	s.PressDialogKey("close")
	s.WaitForKeyGone("group-set-version")
	before = len(s.Calls())
	s.ClickSnackAction("nodejs@22.21.0 is used in 2 projects.", "Undo")
	undone := s.WaitForCalls("the projects put back", before, 2, func(call fakevfox.Call) bool {
		return call.Is("use", "--project", "nodejs@24.11.1") || call.Is("unuse", "--project", "nodejs")
	})
	s.Check(len(undone) == 2 && undone[0].Is("use", "--project", "nodejs@24.11.1") && samePath(undone[0].Dir, projects.alpha) &&
		undone[1].Is("unuse", "--project", "nodejs") && samePath(undone[1].Dir, projects.beta),
		fmt.Sprintf("alpha is put back on Node.js 24.11.1, and beta, which asked for none, on none: %+v", undone))
	// And the files are as vfox leaves them once it did, which is how the projects were made for the rest of the scenario.
	vfoxWrites(s, projects.alpha, alphaBack)
	vfoxWrites(s, projects.beta, betaBack)
	waitForSettings(s, "the group without the version in the settings", func(settings map[string]any) bool {
		one, found := groupNamed(settings, "backend")
		return found && len(one.Versions) == 0
	})

	s.Step("a project leaves its group and comes back")
	s.Navigate(appsession.Projects)
	s.ClickItem("beta")
	s.ChooseMenuItemOf("projectMenu", "Leave group backend")
	s.WaitForSnack("beta left backend.")
	waitForSettings(s, "beta out of the group", func(settings map[string]any) bool {
		one, _ := groupNamed(settings, "backend")
		return len(one.Projects) == 1
	})
	s.ClickSnackAction("beta left backend.", "Undo")
	waitForSettings(s, "beta back in the group", func(settings map[string]any) bool {
		one, _ := groupNamed(settings, "backend")
		return len(one.Projects) == 2
	})
	s.Check(slices.Contains(s.Tree().Texts(), "backend") || s.Tree().ShowsContaining("backend"), "the page of the projects lists the group")

	s.Step("a group that is deleted comes back whole")
	s.ClickItem("backend")
	s.WaitForKey("group-delete")
	s.PressDialogKey("group-delete")
	s.WaitForSnack("Deleted group backend.")
	waitForSettings(s, "the group gone from the settings", func(settings map[string]any) bool {
		_, found := groupNamed(settings, "backend")
		return !found
	})
	s.ClickSnackAction("Deleted group backend.", "Undo")
	settings = waitForSettings(s, "the group back in the settings", func(settings map[string]any) bool {
		one, found := groupNamed(settings, "backend")
		return found && len(one.Projects) == 2
	})

	s.Step("the version is set again, and stays")
	s.ClickItem("backend")
	s.WaitForKey("group-set-version")
	before = len(s.Calls())
	setGroupVersion(s, "backend", "nodejs", "22.21.0")
	s.WaitForCalls("vfox use in both projects again", before, 2, func(call fakevfox.Call) bool { return call.Is("use", "--project", "nodejs@22.21.0") })
	s.WaitForSnack("nodejs@22.21.0 is used in 2 projects.")
	waitForSettings(s, "the version of the group in the settings again", func(settings map[string]any) bool {
		one, _ := groupNamed(settings, "backend")
		return one.Versions["nodejs"] == "22.21.0"
	})
	s.PressDialogKey("close")
	s.WaitForKeyGone("group-set-version")
}

// setGroupVersion sets the version of the plugin for the group that is open, in the dialog that asks for it.
func setGroupVersion(s *appsession.Session, name, sdk, version string) {
	s.PressKey("group-set-version")
	s.WaitForText("Set a version for " + name)
	s.ChooseMenuItemOf("group-plugin", sdk)
	s.ChooseMenuItemOf("group-version", version)
	s.TapDialog(true)
	s.WaitForTextGone("Set a version for " + name)
}

// changesOf are the calls that change the machine of vfox.
func changesOf(calls []fakevfox.Call) []fakevfox.Call {
	var found []fakevfox.Call
	for _, call := range calls {
		if changes(call) {
			found = append(found, call)
		}
	}
	return found
}
