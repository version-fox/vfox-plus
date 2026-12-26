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
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// groupApp is the application with the projects that were made, each in a folder called as it is, all in the environment of the
// computer, and the groups that were asked for, as the names of the group and its projects: the first of each is the name.
func groupApp(t *testing.T, projects []string, groups ...[]string) (*testApp, *state.EnvModel, map[string]string) {
	t.Helper()
	// The runner writes the file of a project where vfox is asked to use a version there, or to take one out, as vfox does, and
	// says that what the file of a project asks for is in effect there where it is installed.
	runner := projectRunner().PlayProjectCurrent(projectCurrent, vfox.ParseInstalledTree(projectList)).
		PlayProjectUse("nodejs", map[string]string{"22.21.0": "22.21.0", "24.11.1": "24.11.1", "20": "20"})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	folders := map[string]string{}
	for _, name := range projects {
		folders[name] = namedProject(t, name, "")
		if _, err := model.Projects.Add(folders[name]); err != nil {
			t.Fatal(err)
		}
	}
	for _, group := range groups {
		if err := model.CreateGroup(group[0]); err != nil {
			t.Fatal(err)
		}
		for _, member := range group[1:] {
			if _, err := model.AddToGroup(group[0], folders[member]); err != nil {
				t.Fatal(err)
			}
		}
	}
	ta.settle()
	return ta, model, folders
}

// undoBeside presses the Undo of the snack bar that says text. A snack bar that has a button stays, and several do at a time, each
// with its own: the button that was asked for is the one on the line of the words that it follows.
func (ta *testApp) undoBeside(text string) {
	ta.t.Helper()
	middle := func(n *kit.Node) float32 { return n.Rect.Y + n.Rect.H/2 }
	apart := func(n, other *kit.Node) float32 { return max(middle(n)-middle(other), middle(other)-middle(n)) }
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) {
		var said, best *kit.Node
		for _, n := range nodes {
			if n.Role == kit.RoleText && n.Text == text {
				said = n
			}
		}
		if said == nil {
			return nil, false
		}
		// The button says Undo in the language of the window.
		undo := ta.app.T("actionUndo")
		for _, n := range nodes {
			if n.Role == kit.RoleButton && n.Name == undo && (best == nil || apart(n, said) < apart(best, said)) {
				best = n
			}
		}
		return best, best != nil
	}) {
		ta.t.Fatalf("no snack bar says %q with a button that undoes it: %q", text, ta.texts())
	}
	ta.settle()
}

func TestAGroupOfProjectsIsMadeFilledAndUsesAVersionInItsProjects(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "[tools]\nnodejs = \"24\"\n")
	if _, err := ta.app.model().Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	ta.button("Projects")
	ta.button("New group")
	field, _ := ta.find(kit.RoleTextField, "Name")
	ta.fill(field, "web", false)
	ta.button("Create")
	ta.until("the group", func() bool { return len(ta.app.model().Groups()) == 1 })
	ta.settle()
	ta.mustText("No projects yet.")
	// The project joins from the menu, and its row says so.
	ta.click(kit.RoleButton, "Add project")
	ta.click(kit.RoleMenuItem, "my-app")
	ta.until("the project in the group", func() bool { return len(ta.app.model().Groups()[0].Projects) == 1 })
	ta.settle()
	ta.mustText(folder)
	ta.button("Set version")
	ta.button("Use in the group")
	ta.until("the task", func() bool { return len(ta.app.model().Tasks.Tasks()) == 1 })
	task := ta.app.model().Tasks.Tasks()[0]
	if line := task.Command.CommandLine(); !strings.HasPrefix(line, "vfox use --project ") || task.Command.WorkingDirectory != folder {
		t.Errorf("%q in %q", line, task.Command.WorkingDirectory)
	}
	if len(ta.app.model().Groups()[0].Versions) != 1 {
		t.Errorf("the group keeps the version: %+v", ta.app.model().Groups())
	}
	<-task.Done()
}

func TestAProjectLeavesItsGroupWithAnUndo(t *testing.T) {
	ta := newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	folder := projectFolder(t, "")
	model := ta.app.model()
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	_ = model.CreateGroup("web")
	_, _ = model.AddToGroup("web", folder)
	ta.button("Projects")
	ta.mustText("1 project")
	ta.click(kit.RoleButton, "More actions")
	ta.click(kit.RoleMenuItem, "Leave group web")
	ta.until("the project out", func() bool { return len(model.Groups()[0].Projects) == 0 })
	ta.settle()
	ta.mustText("my-app left web.")
	ta.button("Undo")
	ta.until("the project back", func() bool { return len(model.Groups()[0].Projects) == 1 })
}
