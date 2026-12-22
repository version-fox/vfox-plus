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
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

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
