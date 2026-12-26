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
	"reflect"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The states of the page of a project.
const (
	projectMissing = iota
	projectLoading
	projectUnreadable
	projectNoFile
	projectShown
)

// projectPage is the page of the project in the folder that the page names.
func (r *Root) projectPage(k kit.Ctx, page app.Page) {
	res := r.src.projects.use(k, one{})
	r.projectList(k, res.Get, func(list func() remote.Projects) {
		found := func() (remote.Project, bool) { return list().Find(page.Name) }
		ui.Show(func() bool { _, ok := found(); return !ok }, func() {
			statusView(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "notFound", Title: tr("phoneErrNotFound")} })
		}, func() {
			project := ui.NewMemoFunc(func() remote.Project {
				project, _ := found()
				return project
			}, func(a, b remote.Project) bool { return reflect.DeepEqual(a, b) })
			r.projectShown(k, project.Get)
		})
	})
}

// projectShown is the page of a project that the computer lists, which project gives.
func (r *Root) projectShown(k kit.Ctx, project func() remote.Project) {
	readOnly := r.readOnly(k)
	state := func() int {
		p := project()
		switch {
		case p.Loading:
			return projectLoading
		case p.Error != "":
			return projectUnreadable
		case !asksForTools(p):
			return projectNoFile
		}
		return projectShown
	}
	path := ui.Untrack(project).Path
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(8, 16, 24, 16), s.Gap(12)).Children(func() {
			r.projectHeader(k, project)
			ui.DynamicOn(state, func(state int) {
				switch state {
				case projectLoading:
					kit.Label(k, msg("loading"), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
				case projectUnreadable:
					r.projectError(k, project)
				case projectNoFile:
					kit.StatusMessage(k, func() kit.StatusSpec {
						spec := kit.StatusSpec{Icon: "docs", Title: tr("projectsNoFileTitle")}
						if !readOnly() {
							spec.Actions = []func(){func() { r.addToolButton(k, path) }}
						}
						return spec
					})
				default:
					r.projectTools(k, project, readOnly)
				}
			})
		})
	})
}

// projectHeader is the top of the page: the name of the project, with the mark of the
// project of a development container, its folder, the button that reads it again, and
// the menu that removes a project that was added.
func (r *Root) projectHeader(k kit.Ctx, project func() remote.Project) {
	cs := k.Colors()
	shown := ui.Untrack(project)
	headerRow(k, func() {
		// The tile of the page breathes as the page is shown and while a finger is on it, for the tail of a finger, as the tile of a row does.
		pages.TileTail(k, pages.TileSpec{Name: shown.Name, Size: 44}, kit.PhoneTail)
		headerText(k, shown.Name, func() {
			ui.Row().Style(s.Gap(8), s.GapY(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
				kit.Label(k, func() string { return project().Name }, kit.Type(kit.TitleLarge), cs.OnSurface, kit.Breakable())
				ui.Show(func() bool { return project().Source == remote.ProjectContainer }, func() {
					kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: tr("projectsContainerTag")} })
				})
			})
			kit.Label(k, shown.Path, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
		})
		headerActions(k, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "projectRefresh", Icon: "refresh", Tooltip: tr("actionRefresh"), OnClick: r.service.RefreshProjects,
				}
			})
			ui.Show(func() bool { return project().Source == remote.ProjectAdded }, func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "projectMenu", Icon: "more", Tooltip: tr("phoneActions"),
						Menu: []kit.MenuItem{{
							Label: tr("projectsRemove"), Icon: "close",
							OnClick: func() { r.removeProject(shown.Path) },
						}},
					}
				})
			})
		})
	})
}

// projectError says why the folder of a project cannot be read, and offers to remove
// a project that was added.
func (r *Root) projectError(k kit.Ctx, project func() remote.Project) {
	path := ui.Untrack(project).Path
	kit.StatusMessage(k, func() kit.StatusSpec {
		p := project()
		var actions []func()
		if p.Source == remote.ProjectAdded {
			actions = append(actions, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "projectRemove", Kind: kit.TonalButton, Label: tr("projectsRemove"), Icon: "close",
						OnClick: func() { r.removeProject(path) },
					}
				})
			})
		}
		return kit.StatusSpec{Icon: "error", IsError: true, Title: tr("phoneProjectUnreadable"), Body: p.Error, Actions: actions}
	})
}

// projectTools lists the versions that the project asks for: the button that
// installs those that only installing puts right, the versions, as the desktop draws
// them (pages.ToolList), and the button that adds a tool.
func (r *Root) projectTools(k kit.Ctx, project func() remote.Project, readOnly func() bool) {
	path := ui.Untrack(project).Path
	ui.Show(func() bool { return !readOnly() && r.installState(project()).Offered() }, func() {
		ui.Row().Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				state := r.installState(project())
				return kit.ButtonSpec{
					ID: "installMissing", Kind: kit.FilledButton, Icon: "install", Disabled: state.Idle(),
					// The number rolls as a tool is queued for its install, or installed.
					Label: tr("projectsInstallMissing", "count", state.Count), Count: func() int { return state.Count },
					OnClick: func() { r.installProject(ui.Untrack(project), "") },
				}
			})
		})
	})
	ui.Show(func() bool { return len(project().Tools) > 0 }, func() {
		rows := projectRows{root: r, readOnly: readOnly}
		// The end of a row is under its text while its task works and beside it once it ended, in a window as narrow as a phone's, so that the box
		// that holds the end of the row moves as it changes: the bar goes in the frame in which the task ends and what takes its place pops in
		// (pages.EndsAtOnce), where a bar that shrank on the spring would be drawn at the old place of a box that is no longer there, and the
		// row would drop for the frames that it takes.
		pages.ToolList(k, tr, rows, path, func() []pages.Tool { return pageProject(project()).Tools }, false, pages.EndsAtOnce())
	})
	ui.Show(func() bool { return !readOnly() }, func() {
		ui.Row().Children(func() {
			r.addToolButton(k, path)
		})
	})
}

// projectRows is the computer of the rows of the tools of a project, in the environment
// that the phone shows (pages.ProjectRows).
type projectRows struct {
	root *Root
	// readOnly says that vfox is too old to change anything (pages.ReadOnlyRows).
	readOnly func() bool
}

// ReadOnly reports whether nothing may be changed, which a binding follows.
func (p projectRows) ReadOnly() bool { return p.readOnly() }

// Task is the task that the row of tool in the project in folder shows, which a binding
// that asks follows.
func (p projectRows) Task(folder string, tool pages.Tool) (pages.TaskInfo, bool) {
	if task, ok := toolTask(p.root.tasks.Get().Tasks, p.root.place.Get().Environment, folder, tool); ok {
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
	p.root.removeFromProject(folder, tool)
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
	return toolLine(tr, pageTool(tool))
}

// toolLine is the line under the name of a tool.
func toolLine(say sayer, tool pages.Tool) string {
	return tool.State(say)
}

// removeFromProject takes the tool out of the .vfox.toml of the project in path: at once where a version of it is in effect
// there, which Undo then puts back as the file wrote it, and after a question where none is, which could not be undone.
func (r *Root) removeFromProject(path string, tool pages.Tool) {
	request := remote.TaskRequest{Operation: remote.RequestUnuse, Sdk: tool.Sdk, Scope: remote.ScopeProject, Path: path}
	if tool.Current != "" {
		list, _ := r.service.Projects().Value()
		project, _ := list.Find(path)
		r.queueUndoable(request, useInProjectRequest(path, tool.Sdk, tool.Required), r.noTool(path, tool.Sdk),
			once("projectsToolRemoved", "name", tool.Sdk, "project", project.Name),
			once("undoItemProject", "name", tool.Sdk, "project", projectNamed(list, path)), "tool", path, tool.Sdk)
		return
	}
	r.confirmDialog(r.env, "removeTool/"+path+"/"+tool.Sdk, "removeProject", msg("projectsRemoveToolTitle", "name", tool.Sdk),
		msg("projectsRemoveToolBody"), msg("projectsRemoveTool"), true, func() { r.runTask(request) })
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
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "addTool", Kind: kit.TonalButton, Label: tr("projectsAddTool"), Icon: "add",
			OnClick: func() { r.openAddTool(path) },
		}
	})
}
