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

// The projects tab: the folders of the chosen environment whose .vfox.toml names the
// versions they use, with how each stands, and the folders of development containers
// that can be added. The page of a project is in page_project.go, and the dialogs
// that add and remove one are in projects_dialogs.go.

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// projectsTab is the projects tab: its title, with the button that adds a project
// once the projects are read, and the projects under it.
func (r *Root) projectsTab(k kit.Ctx) {
	res := r.src.projects.use(k, one{})
	loaded := func() bool {
		_, loaded := res.Get().Value()
		return loaded
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		kit.PageHeader(k, func() string { return tabTitle(app.TabProjects) }, "", nil, func() { r.paletteButton(k) }, func() {
			ui.Show(loaded, func() { r.addProjectButton(k, kit.TonalButton) })
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			r.projectsBody(k, res.Get)
		})
	})
}

// projectsBody lists the projects once the computer has answered, or says why it
// cannot: a computer with an older vfox+ has no projects to show.
func (r *Root) projectsBody(k kit.Ctx, res func() app.Resource[remote.Projects]) {
	r.projectList(k, res, func(list func() remote.Projects) {
		rows := r.projectRows(k)
		empty := func() bool { return len(list().Projects) == 0 && len(list().Suggestions) == 0 }
		ui.Show(empty, func() {
			// A finger pulls the message down as it does the list: a project may have been added on the computer since.
			pullableStatus(k, r.noProjects(k), func() bool { return res().Loading() }, r.service.RefreshProjects)
		}, func() {
			// A finger pulls the list down to have the computer read the projects again, and the indicator spins while it does.
			refreshable(ui.ScrollView().Style(s.Grow(1), s.Shrink(1)), func() bool { return res().Loading() }, r.service.RefreshProjects).Children(func() {
				ui.Column().Style(s.Padding(0, 16, 24, 16), s.Gap(8)).Children(func() {
					ui.Show(func() bool { return len(list().Projects) == 0 }, func() {
						kit.StatusMessage(k, r.noProjects(k))
					}, func() {
						rows.List(func() []kit.ListItemSpec {
							projects := list().Projects
							items := make([]kit.ListItemSpec, 0, len(projects))
							for _, project := range projects {
								items = append(items, r.projectRow(k, rows, project, itemOf(func() []remote.Project { return list().Projects },
									projectPath, project.Path)))
							}
							return items
						})
					})
					ui.Show(func() bool { return len(list().Suggestions) > 0 }, func() {
						kit.GroupHeader(k, msg("projectsSuggestions"), nil)
						r.suggestions(k, func() []string { return list().Suggestions }, func() {})
					})
				})
			})
		})
	})
}

// projectPath is the key of a project.
func projectPath(project remote.Project) string { return project.Path }

// The states of the list of the projects.
const (
	projectsReady = iota
	projectsOld
	projectsFailed
	projectsLoading
)

// projectList makes what build makes with the projects of the chosen environment, which
// res gives, once they are read, with a function that gives them. Until then it makes
// what the page shows instead: that they load, or why they cannot be read.
func (r *Root) projectList(k kit.Ctx, res func() app.Resource[remote.Projects], build func(list func() remote.Projects)) {
	list := ui.NewMemoFunc(func() remote.Projects {
		list, _ := res().Value()
		return list
	}, func(a, b remote.Projects) bool { return reflect.DeepEqual(a, b) })
	state := func() int {
		res := res()
		_, loaded := res.Value()
		switch {
		case !loaded && app.KindOf(res.Err()) == app.KindNotFound:
			return projectsOld
		case !loaded && res.Err() != nil:
			return projectsFailed
		case !loaded:
			return projectsLoading
		}
		return projectsReady
	}
	ui.DynamicOn(state, func(state int) {
		switch state {
		case projectsOld:
			statusView(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "projects", Title: tr("phoneProjectsOld")} })
		case projectsFailed:
			r.sdkFailed(k, func() string { return sdkErrorText(res().Err()) })
		case projectsLoading:
			sdkLoading(k)
		default:
			build(list.Get)
		}
	})
}

// pullableStatus is statusView that a finger pulls down to have what the view lists read again (refreshable), as it does the list that the
// message stands in for: busy says that it is being read, and refresh asks for it. The message is in a scroll container of its own, which
// the finger pulls: in the middle of the view where the text is small, as statusView has it, and at the top of what scrolls where the text
// is large, so that a message that is larger than the view is reached from its top (a scroll container that centers what overflows it
// cuts it off at both ends).
func pullableStatus[M kit.StatusValue](k kit.Ctx, spec M, busy func() bool, refresh func()) {
	message := func() { kit.StatusMessage(k, spec) }
	ui.DynamicOn(func() bool { return k.TextScale() <= largeText }, func(small bool) {
		if small {
			refreshable(ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.Justify(s.Center)), busy, refresh).Children(message)
			return
		}
		refreshable(ui.ScrollView().Style(s.Grow(1), s.Shrink(1)), busy, refresh).Children(message)
	})
}

// noProjects is the message that there are no projects, which offers to add one, as a
// spec that follows the language.
func (r *Root) noProjects(k kit.Ctx) func() kit.StatusSpec {
	return func() kit.StatusSpec {
		return kit.StatusSpec{
			Icon:    "projects",
			Title:   tr("projectsEmptyTitle"),
			Body:    tr("projectsEmptyBody"),
			Actions: []func(){func() { r.addProjectButton(k, kit.FilledButton) }},
		}
	}
}

// addProjectButton opens the dialog that adds a project.
func (r *Root) addProjectButton(k kit.Ctx, kind kit.ButtonKind) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "addProject", Kind: kind, Label: tr("projectsAdd"), Icon: "addProject", OnClick: r.openAddProject,
		}
	})
}

// projectRows makes the rows of a list of the tab: they come in one after the other, a project that is added drops into the list from
// the button that added it and one that goes collapses out, and the tile of each is alive for the tail of a finger (pages.Rows).
func (r *Root) projectRows(k kit.Ctx) *pages.Rows {
	return pages.NewRows(k, pages.RowsSpec{Tail: kit.PhoneTail, Drop: projectDrops.Take})
}

// projectDrops are where the buttons were that added the projects that are being added, as they were pressed: the button of a suggested
// folder, which goes with its row.
var projectDrops pages.DropPlaces

// projectRow is the item of a project: its name, its folder and how it stands, with
// the mark of the project of a development container. It opens the project. project is
// the project as a binding makes the row, and now gives it as it is, which the parts of
// the row follow. Its tile is that of rows: it breathes while the row is touched, turns while it
// is pressed, and shakes once where the project misses tools.
func (r *Root) projectRow(k kit.Ctx, rows *pages.Rows, project remote.Project, now func() remote.Project) kit.ListItemSpec {
	cs := k.Colors()
	state, _ := projectState(project)
	return kit.ListItemSpec{
		ID:   project.Path,
		Name: sdkJoin(", ", project.Name, state),
		Leading: func(func() kit.Color) {
			rows.Tile(project.Path, pages.TileSpec{Name: project.Name, Size: 40, Missing: func() bool { return now().Missing > 0 }})
		},
		TitleWidget: func(foreground func() kit.Color) {
			ui.Row().Style(s.Gap(8), s.GapY(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
				kit.Label(k, func() string { return now().Name }, kit.Type(kit.BodyLarge), foreground, kit.Breakable())
				ui.Show(func() bool { return now().Source == remote.ProjectContainer }, func() {
					kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: tr("projectsContainerTag")} })
				})
				projectGroupTag(k, now)
			})
		},
		SubtitleWidget: func(foreground func() kit.Color) {
			ui.Column().Style(s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() {
				kit.Label(k, project.Path, kit.Type(kit.BodyMedium), foreground, kit.Lines(1))
				color := func() kit.Color {
					if _, bad := projectState(now()); bad {
						return cs.Error
					}
					return foreground()
				}
				state := func() string {
					text, _ := projectState(now())
					return text
				}
				// Where tools are missing the number rolls as one is installed, in the colour of a problem, as the tile of the desktop's does and the
				// web interface's line does; where none is, the number of the tools that the file names rolls as another computer, or the person,
				// changes the file while the list is watched. The line is named by the whole of it. Every other line is a text: an error, a project that
				// is being read and one that names no tools say no number.
				ui.Show(func() bool { return projectMisses(now()) }, func() {
					kit.Counted(k, state, func() int { return now().Missing }, kit.Type(kit.BodyMedium), cs.Error)
				})
				ui.Show(func() bool { return projectNamesTools(now()) }, func() {
					kit.Counted(k, state, func() int { return len(now().Tools) }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
				})
				ui.Show(func() bool { p := now(); return !projectMisses(p) && !projectNamesTools(p) }, func() {
					kit.Label(k, state, kit.Type(kit.BodyMedium), color, kit.Lines(2), kit.Breakable())
				})
			})
		},
		Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
		OnClick:  r.openProject(project.Path),
	}
}

// projectGroupTag is the tag of the group that holds the project, after its name, as the desktop and the web interface have it: it grows
// into the row as the project joins the group and collapses out of it as the project leaves, and it is the tag of the group's name. A
// project in no group, or one that a computer from before the groups reads as in none, has no tag.
func projectGroupTag(k kit.Ctx, now func() remote.Project) {
	ui.DynamicOn(func() string { return now().Group }, func(group string) {
		if group == "" {
			return
		}
		ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Align(s.Center), kit.CollapseRoom(k)).Children(func() {
			kit.Tag(k, kit.TagSpec{Label: group, Icon: "group"})
		})
	})
}

// projectState says in a few words how a project stands, and whether that is a
// problem.
func projectState(project remote.Project) (text string, bad bool) {
	switch {
	case project.Error != "":
		return project.Error, true
	case project.Loading:
		return tr("loading"), false
	case !asksForTools(project):
		return tr("projectsNoFile"), false
	case projectMisses(project):
		return tr("projectsMissing", "count", project.Missing), true
	}
	return tr("projectsTools", "count", len(project.Tools)), false
}

// projectMisses reports whether the state of a project is that it misses tools: it has no error, is not being read, names versions to
// use, and some of them are not installed.
func projectMisses(project remote.Project) bool {
	return project.Error == "" && !project.Loading && asksForTools(project) && project.Missing > 0
}

// projectNamesTools reports whether the state of a project is how many tools it names: it has no error, is not being read, names versions to
// use, and none of them is missing.
func projectNamesTools(project remote.Project) bool {
	return project.Error == "" && !project.Loading && asksForTools(project) && project.Missing <= 0
}

// asksForTools reports whether the project names versions to use: in its .vfox.toml, or in the version files such as
// .tool-versions that vfox reads, which a project may have without it.
func asksForTools(project remote.Project) bool { return project.File || len(project.Tools) > 0 }

// projectBadge is the tile of a project, as on the desktop: the first letters of
// its name (core.ProjectMonogram) on a rounded square of size, in one of the colour
// pairs of the avatars, which tells projects apart from one another and from
// plugins.
func projectBadge(k kit.Ctx, name string, size float32) {
	background, foreground := kit.AvatarColors(name)
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size*0.3), k.Background(background), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		style := kit.Emph(kit.TitleMedium).WithSize(kit.ScaleSize(size * 0.36)).WithWeight(700)
		kit.Line(k, core.ProjectMonogram(name), style, foreground, kit.InitialText())
	})
}

// folderName is the name of a folder of any system: the last element of its path.
func folderName(path string) string { return core.FolderName(path) }

// projectNamed is the name of the project in folder where what is said of it has to tell it from the others of list, as two
// folders of one name are (core.NamesApart).
func projectNamed(list remote.Projects, folder string) string {
	paths := make([]string, len(list.Projects))
	at := -1
	for i, project := range list.Projects {
		paths[i] = project.Path
		if project.Path == folder {
			at = i
		}
	}
	if at < 0 {
		return folderName(folder)
	}
	return core.NamesApart(paths)[at]
}

// openProject returns the click that shows the page of the project in a folder.
func (r *Root) openProject(path string) func() {
	return func() { r.app.Push(app.Page{Kind: app.PageProject, Name: path}) }
}

// installingTask returns the task that installs the version of the plugin sdk in the
// environment, and false when none waits or runs.
func installingTask(tasks []remote.Task, environment, sdk, version string) (remote.Task, bool) {
	for _, task := range tasks {
		if taskActive(task.Status) && taskEnvironment(task) == environment && task.Sdk == sdk && task.Version == version &&
			(task.Operation == remote.OperationInstall || task.Operation == remote.OperationInstallUse) {
			return task, true
		}
	}
	return remote.Task{}, false
}

// projectsUsing are the names of the projects of list that use version of the plugin sdk, or any version of it where
// version is "".
func projectsUsing(list remote.Projects, sdk, version string) []string {
	var names []string
	for _, project := range list.Projects {
		if slices.ContainsFunc(project.Tools, func(t remote.ProjectTool) bool {
			return strings.EqualFold(t.Sdk, sdk) && t.Current != "" && (version == "" || t.Current == version)
		}) {
			names = append(names, project.Name)
		}
	}
	return names
}

// projectsMissing are the names of the projects of list that ask for a version of the plugin sdk and miss it, by version.
func projectsMissing(list remote.Projects, sdk string) map[string][]string {
	missing := map[string][]string{}
	for _, project := range list.Projects {
		for _, t := range project.Tools {
			if strings.EqualFold(t.Sdk, sdk) && t.Current == "" && !slices.Contains(missing[t.Required], project.Name) {
				missing[t.Required] = append(missing[t.Required], project.Name)
			}
		}
	}
	return missing
}

// usedBy is body with the projects of names under it, where there are any: what is to go is used by them.
func usedBy(body string, names []string) string {
	if len(names) == 0 {
		return body
	}
	return body + "\n" + tr("versionUsedByProjects", "projects", strings.Join(names, tr("listSeparator")))
}

// installingVersions are the versions of sdk that a task installs in the environment (see installingTask).
func installingVersions(tasks []remote.Task, environment, sdk string) map[string]bool {
	versions := map[string]bool{}
	for _, task := range tasks {
		if _, installing := installingTask([]remote.Task{task}, environment, sdk, task.Version); installing {
			versions[task.Version] = true
		}
	}
	return versions
}

// taskEnvironment is the environment of a task, which a computer from before the
// environments leaves out for its own.
func taskEnvironment(task remote.Task) string {
	if task.Environment == "" {
		return remote.LocalEnvironment
	}
	return task.Environment
}

// installState is how the button that installs what a project misses stands: how many versions it installs, as the desktop counts
// them (pages.Project.Installable), and how many of those a task installs now (pages.Project.InstallStateOf), which is the same rule on the
// desktop and on the phone: the button is offered while there is something to install, and is idle while every installation of it waits or
// runs. It counts none for a project whose tools the computer does not guard as the pages do (pages.Project.Guarded): what asks the computer to
// install what the project misses would have it install the tools that the pages refuse too, and each tool that may be installed has its own
// button instead. A binding that calls it follows the tasks and the place.
func (r *Root) installState(project remote.Project) pages.InstallState {
	tasks := r.tasks.Get().Tasks
	environment := r.place.Get().Environment
	return pageProject(project).InstallStateOf(func(tool pages.Tool) bool {
		return slices.ContainsFunc(tasks, func(task remote.Task) bool {
			return taskEnvironment(task) == environment && tool.Installs(pages.Work{
				Status: pages.Status(task.Status), Operation: task.Operation, Sdk: task.Sdk, Version: task.Version, Folder: task.Path,
			})
		})
	})
}

// pageTool is what the decisions of the pages read of a tool of a project: the refusal
// is the computer's, which one from before it said so leaves out.
func pageTool(tool remote.ProjectTool) pages.Tool {
	return pages.Tool{
		Sdk: tool.Sdk, Required: tool.Required, Current: tool.Current, Plugin: tool.Plugin,
		Candidates: tool.Candidates, Refused: pages.Refusal(tool.Refused), Fallback: tool.Fallback, Legacy: tool.Legacy,
	}
}

// pageProject is what the decisions of the pages read of a project.
func pageProject(project remote.Project) pages.Project {
	tools := make([]pages.Tool, len(project.Tools))
	for i, tool := range project.Tools {
		tools[i] = pageTool(tool)
	}
	return pages.Project{Path: project.Path, Tools: tools}
}

// installProject has the computer install the versions that the project misses and that
// only installing puts right, in the background, at the place where the person pressed
// (pages.Action.InstallMissing), and says done when they are queued, unless done is "".
// Where the button would install nothing, which the pages do not offer, as for a project
// whose computer would install a version that is a path itself, nothing is sent.
func (r *Root) installProject(project remote.Project, done string) {
	action := pages.Begin(r.backend())
	about, place := pageProject(project), r.service.Place()
	r.Do(func(ctx context.Context) error {
		err := action.InstallMissing(ctx, about)
		switch {
		case errors.Is(err, pages.ErrRefused):
			return nil
		case err == nil && done != "":
			r.confirm(place, once(done))
		}
		return err
	}, "")
}

// installTool installs the version that a tool of a project asks for, in the background,
// at the place where the person pressed (pages.Action.InstallTool). A tool that the
// pages refuse is not sent, and the line under its name says why; a tool that the
// computer refuses is said in its words.
func (r *Root) installTool(tool pages.Tool) {
	action := pages.Begin(r.backend())
	place := r.service.Place()
	r.Do(func(ctx context.Context) error {
		err := action.InstallTool(ctx, tool)
		if errors.Is(err, pages.ErrRefused) {
			r.sayAt(place, toolLine(once, tool))
			return nil
		}
		return r.sayRefusal(err)
	}, "")
}
