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

package screens

// The page of a project: its folder, and the versions that its .vfox.toml asks for,
// with what to do about each.

import (
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// projectPage is the page of the project in the folder that the page names.
func (r *Root) projectPage(k kit.Ctx, page app.Page) {
	list, ok := r.projectList(k)
	if !ok {
		return
	}
	project, found := list.Find(page.Name)
	if !found {
		statusView(k, kit.StatusSpec{Icon: "notFound", Title: i18n.Text("phoneErrNotFound")})
		return
	}
	ui.Scroll(k.Context).Grow(1).Shrink(1).Children(func() {
		ui.Column(k.Context).Padding(8, 16, 24, 16).Gap(12).Children(func() {
			r.projectHeader(k, project)
			switch {
			case project.Loading:
				kit.Label(k, i18n.Text("loading"), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
			case project.Error != "":
				r.projectError(k, project)
			case !project.File:
				kit.StatusMessage(k, kit.StatusSpec{
					Icon: "docs", Title: i18n.Text("projectsNoFileTitle"),
					Actions: []func(){func() { r.addToolButton(k, project.Path) }},
				})
			default:
				r.projectTools(k, project)
			}
		})
	})
}

// projectHeader is the top of the page: the name of the project, with the mark of the
// project of a development container, its folder, the button that reads it again, and
// the menu that removes a project that was added.
func (r *Root) projectHeader(k kit.Ctx, project remote.Project) {
	cs := k.Colors()
	headerRow(k, func() {
		projectBadge(k, project.Name, 44)
		headerText(k, project.Name, func() {
			ui.Row(k.Context).Gap(8).GapY(4).Wrap().AlignItems(ui.Center).Children(func() {
				kit.Label(k, project.Name, kit.Type(kit.TitleLarge), cs.OnSurface, kit.Breakable())
				if project.Source == remote.ProjectContainer {
					kit.Tag(k, kit.TagSpec{Label: i18n.Text("projectsContainerTag")})
				}
			})
			kit.Label(k, project.Path, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
		})
		headerActions(k, func() {
			kit.IconButton(k, kit.IconButtonSpec{
				ID: "projectRefresh", Icon: "refresh", Tooltip: i18n.Text("actionRefresh"), OnClick: r.service.RefreshProjects,
			})
			if project.Source == remote.ProjectAdded {
				kit.IconButton(k, kit.IconButtonSpec{
					ID: "projectMenu", Icon: "more", Tooltip: i18n.Text("phoneActions"),
					Menu: []kit.MenuItem{{
						Label: i18n.Text("projectsRemove"), Icon: "close",
						OnClick: func() { r.confirmRemoveProject(project.Path) },
					}},
				})
			}
		})
	})
}

// projectError says why the folder of a project cannot be read, and offers to remove
// a project that was added.
func (r *Root) projectError(k kit.Ctx, project remote.Project) {
	var actions []func()
	if project.Source == remote.ProjectAdded {
		actions = append(actions, func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "projectRemove", Kind: kit.TonalButton, Label: i18n.Text("projectsRemove"), Icon: "close",
				OnClick: func() { r.confirmRemoveProject(project.Path) },
			})
		})
	}
	kit.StatusMessage(k, kit.StatusSpec{
		Icon: "error", IsError: true, Title: i18n.Text("phoneProjectUnreadable"), Body: project.Error, Actions: actions,
	})
}

// projectTools lists the versions that the project asks for: the button that
// installs those that only installing puts right, the versions, as the desktop draws
// them (pages.ToolList), and the button that adds a tool.
func (r *Root) projectTools(k kit.Ctx, project remote.Project) {
	if count, installing := r.installable(project); count > 0 {
		ui.Row(k.Context).Children(func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "installMissing", Kind: kit.FilledButton, Icon: "install", Disabled: installing == count,
				Label:   i18n.Text("projectsInstallMissing", "count", count),
				OnClick: func() { r.installProject(project, "") },
			})
		})
	}
	if len(project.Tools) > 0 {
		pages.ToolList(k, i18n.Text, projectRows{root: r}, project.Path, pageProject(project).Tools, false)
	}
	ui.Row(k.Context).Children(func() {
		r.addToolButton(k, project.Path)
	})
}

// projectRows is the computer of the rows of the tools of a project, in the environment
// that the phone shows (pages.ProjectRows).
type projectRows struct {
	root *Root
}

// Task is the task that the row of tool in the project in folder shows.
func (p projectRows) Task(folder string, tool pages.Tool) (pages.TaskInfo, bool) {
	tasks, _ := p.root.service.Tasks().Value()
	if task, ok := toolTask(tasks, p.root.service.Selected(), folder, tool); ok {
		return taskInfo(task), true
	}
	return pages.TaskInfo{}, false
}

// Cancel has the computer cancel the task of a row.
func (p projectRows) Cancel(task pages.TaskInfo) { p.root.taskCancel(task.ID) }

// Install installs the version that the tool asks for.
func (p projectRows) Install(tool pages.Tool) { p.root.installTool(tool) }

// Use has the project in folder use an installed version of the plugin of the tool.
func (p projectRows) Use(folder string, tool pages.Tool, version string) {
	p.root.useInProject(folder, tool.Sdk, version)
}

// Remove takes the tool out of the .vfox.toml of the project in folder.
func (p projectRows) Remove(folder string, tool pages.Tool) {
	p.root.removeFromProject(folder, tool.Sdk)
}

// Open shows the page of the plugin of the tool.
func (p projectRows) Open(tool pages.Tool) {
	p.root.app.Push(app.Page{Kind: app.PageSDK, Name: tool.Sdk})
}

// toolTask returns the task of the environment that the row of tool in the project in
// folder shows (pages.Tool.Follows), and false when there is none.
func toolTask(tasks []remote.Task, environment, folder string, tool pages.Tool) (remote.Task, bool) {
	for _, task := range tasks {
		work := pages.Work{
			Status: pages.Status(task.Status), Operation: task.Operation, Sdk: task.Sdk, Version: task.Version, Folder: task.Path,
		}
		if taskEnvironment(task) == environment && tool.Follows(work, folder) {
			return task, true
		}
	}
	return remote.Task{}, false
}

// toolState says how vfox answers a version that a project asks for, as the desktop
// says it (pages.Tool.State).
func toolState(tool remote.ProjectTool) string {
	return toolLine(pageTool(tool))
}

// toolLine is the line under the name of a tool.
func toolLine(tool pages.Tool) string {
	return tool.State(i18n.Text)
}

// removeFromProject queues the removal of a tool from the .vfox.toml of the project
// in path.
func (r *Root) removeFromProject(path, sdk string) {
	r.runTask(remote.TaskRequest{Operation: remote.RequestUnuse, Sdk: sdk, Scope: remote.ScopeProject, Path: path})
}

// useInProject queues the use of an installed version in the project in path.
func (r *Root) useInProject(path, sdk, version string) {
	r.runTask(useInProjectRequest(path, sdk, version))
}

// useInProjectRequest is the task that has the project in path use an installed version.
func useInProjectRequest(path, sdk, version string) remote.TaskRequest {
	return remote.TaskRequest{Operation: remote.RequestUse, Sdk: sdk, Version: version, Scope: remote.ScopeProject, Path: path}
}

// addToolButton opens the dialog that adds a tool to the project in path.
func (r *Root) addToolButton(k kit.Ctx, path string) {
	kit.Button(k, kit.ButtonSpec{
		ID: "addTool", Kind: kit.TonalButton, Label: i18n.Text("projectsAddTool"), Icon: "add",
		OnClick: func() { r.openAddTool(path) },
	})
}
