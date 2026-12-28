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

// The projects of the environment that the pages show: the folders whose
// .vfox.toml names the versions that they use, what vfox says of each, and what
// puts the missing ones right (docs/en/dev/ui-spec.md#projects).

import (
	"context"
	"errors"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// projectView is a project of an environment, with what vfox says of it.
type projectView struct {
	ref     state.ProjectRef
	project state.Project
	// known reports that vfox answered about it, loading that it is asked.
	known, loading bool
	err            error
}

// projectViews are the projects of model, which a binding follows.
func (a *App) projectViews(model *state.EnvModel) []projectView {
	entries := a.mirror.env(model).projects.Get().Projects
	views := make([]projectView, len(entries))
	for i, entry := range entries {
		views[i] = projectView{
			ref: entry.Ref, project: entry.Status.Value, known: entry.Status.Has, loading: entry.Status.Loading, err: entry.Status.Err,
		}
	}
	return views
}

// projectOf is the project in folder of model, which a binding follows.
func (a *App) projectOf(model *state.EnvModel, folder string) projectView {
	for _, view := range a.projectViews(model) {
		if view.ref.Path == folder {
			return view
		}
	}
	return projectView{ref: state.ProjectRef{Path: folder}}
}

// describeProjectError is the message of an error about a project.
func (a *App) describeProjectError(err error) string {
	switch {
	case errors.Is(err, state.ErrNotAbsolute):
		return a.T("projectsPathAbsolute")
	case errors.Is(err, state.ErrNoDirectory):
		return a.T("useProjectInvalid")
	}
	return a.describeError(err)
}

// installMissing has the environment that the pages show install what the project misses
// and that only installing puts right (pages.Action.InstallMissing), which asks vfox about
// the project first, off the main thread. Where the button would install nothing, which
// the pages do not offer, nothing is asked.
func (a *App) installMissing(project pages.Project) {
	model := a.model()
	action := pages.Begin(a.backend())
	go func() {
		if err := action.InstallMissing(context.Background(), project); err != nil && !errors.Is(err, pages.ErrRefused) {
			a.post(func() { a.notifyOf(model, a.actionProblem(err, "")) })
		}
	}()
}

// installTool installs the version that a tool of a project asks for, in the environment
// that the pages show (pages.Action.InstallTool), and says why where it cannot: a tool
// that the pages refuse is not asked for, and the line under its name says why.
func (a *App) installTool(tool pages.Tool) {
	if err := pages.Begin(a.backend()).InstallTool(context.Background(), tool); err != nil {
		a.notifyOf(a.model(), a.actionProblem(err, tool.State(a.T)))
	}
}

// projectsPage lists the projects and shows the one that is selected: beside the
// list on a wide page, and in its place on a narrow one.
func (a *App) projectsPage(k kit.Ctx) {
	model := a.model()
	a.askAboutProjects(model)
	paths := func() []string {
		var paths []string
		for _, view := range a.projectViews(model) {
			paths = append(paths, view.ref.Path)
		}
		return paths
	}
	// The project whose details show: the one chosen, and on a wide page, where there is always one beside the list, else
	// the first.
	selected := func() string {
		list := paths()
		chosen := a.shell.selectedProject.Get()
		switch {
		case slices.Contains(list, chosen):
			return chosen
		case a.twoPanes() && len(list) > 0:
			return list[0]
		}
		return ""
	}
	type layout int
	const (
		empty layout = iota
		wide
		narrow
	)
	mui.DynamicOn(func() layout {
		switch {
		case len(paths()) == 0:
			return empty
		case a.twoPanes():
			return wide
		}
		return narrow
	}, func(now layout) {
		switch now {
		case empty:
			kit.Pane(k, func() { a.noProjects(k, model) }).Style(s.Grow(1))
		case wide:
			mui.Row().Style(s.Grow(1), s.Align(s.Stretch), s.Gap(gapXL)).Children(func() {
				kit.Pane(k, func() { a.projectList(k, model, selected, false) }).Style(s.Width(listPaneWidth), s.NoShrink(true))
				kit.Pane(k, func() {
					kit.SwitchView(k, kit.FadeThrough, nil, selected, func(folder string) { a.projectDetail(k, model, folder, nil) }).
						Style(s.Grow(1))
				}).Style(s.Grow(1), s.Shrink(1))
			})
		default:
			side := func() float32 {
				if selected() != "" {
					return 1
				}
				return -1
			}
			kit.SwitchView(k, kit.SharedAxisX, side, selected, func(folder string) {
				kit.Pane(k, func() {
					if folder == "" {
						a.projectList(k, model, selected, true)
						return
					}
					a.projectDetail(k, model, folder, func() { a.showProject("") })
				}).Style(s.Grow(1))
			}).Style(s.Grow(1))
		}
	})
}

// noProjects says what a project is, and adds one.
func (a *App) noProjects(k kit.Ctx, model *state.EnvModel) {
	mui.ScrollView().Style(s.Grow(1)).Children(func() {
		kit.PageHeader(k, func() string { return a.T("navProjects") }, "", nil)
		kit.StatusMessage(k, func() kit.StatusSpec {
			return kit.StatusSpec{
				Icon: "projects", Shape: shapes.ShapeFlower, Title: a.T("projectsEmptyTitle"),
				Actions: []func(){func() {
					a.keepOpener(openerProject, kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "add-project", Kind: kit.FilledButton, Icon: "addProject", Label: a.T("projectsAdd"),
							OnClick: func() { a.askProject(model) },
						}
					}))
				}},
			}
		}).Style(s.MinHeight(360))
		kit.ContentWidth(k, 720, func() {
			mui.Column().Style(s.Padding(0, gapXL, gapXL, gapXL)).Children(func() { a.suggestionGroup(k, model) })
		})
	})
}

// projectList is the list of the projects, under the button that adds one, and
// above the folders that the computer suggests.
func (a *App) projectList(k kit.Ctx, model *state.EnvModel, selected func() string, chevrons bool) {
	rows := a.projectRows(k)
	mui.ScrollView().Style(s.Grow(1)).Children(func() {
		kit.PageHeader(k, func() string { return a.T("navProjects") }, "", nil, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "new-group", Icon: "addGroup", Name: a.T("projectGroupNew"),
					Tooltip: a.T("navShortcut", "label", a.T("projectGroupNew"), "keys", keysText(groupMods, groupKey)),
					OnClick: func() { a.newGroup(model) },
				}
			})
			a.keepOpener(openerProject, kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "add-project", Kind: kit.TonalButton, Icon: "addProject", Label: a.T("projectsAdd"),
					OnClick: func() { a.askProject(model) },
				}
			}))
		})
		mui.Column().Style(s.Padding(0, gapL, gapL, gapL)).Children(func() {
			// A few projects are a list; many are a list that is searched.
			mui.Show(func() bool {
				return len(a.projectViews(model)) >= projectsSearched || a.pages.projectsQuery.Get() != ""
			}, func() {
				kit.SearchBar(k, func() kit.SearchBarSpec {
					return kit.SearchBarSpec{
						ID: "projects-search", Hint: a.T("projectsSearchHint"), Text: a.pages.projectsQuery, ClearTooltip: a.T("actionClose"),
						Ready: func(input mui.Element) { a.keepSearch(&a.pages.listSearch, input) },
					}
				}).Style(s.Margin(0, 0, gapM, 0))
			})
			rows.List(func() []kit.ListItemSpec { return a.projectItems(k, model, selected, chevrons, rows) })
			a.groupSection(k, model)
			a.suggestionGroup(k, model)
		})
	})
}

// projectsSearched is how many projects there have to be for the list to have a search.
const projectsSearched = 4

// needsLook tells whether a project is one to look at: it could not be read, or it misses versions.
func (v projectView) needsLook() bool { return v.err != nil || v.project.Missing() > 0 }

// projectItems are the rows of the list of the projects: those that need a look first, under the search, and those that miss
// nothing after them, folded under one row that counts them while the search is empty. A binding makes them. The tiles of the rows
// are those of rows, which move the list.
func (a *App) projectItems(k kit.Ctx, model *state.EnvModel, selected func() string, chevrons bool, rows *pages.Rows) []kit.ListItemSpec {
	needle := strings.ToLower(strings.TrimSpace(a.pages.projectsQuery.Get()))
	var look, ready []projectView
	for _, view := range a.projectViews(model) {
		if needle != "" && !strings.Contains(strings.ToLower(view.ref.Name()), needle) && !strings.Contains(strings.ToLower(view.ref.Path), needle) {
			continue
		}
		if view.needsLook() {
			look = append(look, view)
		} else {
			ready = append(ready, view)
		}
	}
	var items []kit.ListItemSpec
	for _, view := range look {
		items = append(items, a.projectItem(k, model, view, selected, chevrons, rows))
	}
	// What is ready is folded under a row that says how many, as long as there is something else to look at; the one that is
	// opened, or looked for, is shown.
	folded := len(look) > 0 && needle == "" && len(ready) > 0
	if folded {
		open := a.pages.readyOpen.Get()
		// The number of what is ready rolls as a project comes to miss nothing while the list is watched: the title says the whole text
		// that names the row, and its number is the count of the projects that the list is made of as the binding makes it again, which
		// the row follows without being made again.
		items = append(items, kit.ListItemSpec{
			ID: "projects-ready", OnClick: func() { a.pages.readyOpen.Set(!a.pages.readyOpen.Peek()) },
			Title: a.T("projectsReady", "count", len(ready)), TitleCount: func() int { return len(ready) },
			Leading: icon(k, "current"),
			Trailing: func() {
				kit.Discloses(kit.Icon(k, "expandMore", 24, k.Colors().OnSurfaceVariant, 0), a.pages.readyOpen.Get, nil)
			},
			Selected: false, Name: a.T("projectsReady", "count", len(ready)),
		})
		if !open {
			return items
		}
	}
	for _, view := range ready {
		items = append(items, a.projectItem(k, model, view, selected, chevrons, rows))
	}
	return items
}

// projectState says how a project is, in the colour of errors when something is
// wrong with it.
func (a *App) projectState(view projectView) (string, bool) {
	switch {
	case view.err != nil:
		return a.describeProjectError(view.err), true
	case !view.known:
		return a.T("projectsChecking"), false
	case !view.project.File && len(view.project.Tools) == 0:
		return a.T("projectsNoFile"), false
	case view.project.Missing() > 0:
		return a.T("projectsMissing", "count", view.project.Missing()), true
	}
	return a.T("projectsTools", "count", len(view.project.Tools)), false
}

// projectItem is a project of the list, highlighted where selected, which a binding follows, says that its details
// show. A binding makes it. Its tile breathes while the pointer or the keyboard is on the row and shakes once where the project misses
// tools (rows.Tile), and the chip after its name counts what it misses (projectTitle).
func (a *App) projectItem(k kit.Ctx, model *state.EnvModel, view projectView, selected func() string, chevron bool, rows *pages.Rows) kit.ListItemSpec {
	cs := k.Colors()
	path := view.ref.Path
	text, _ := a.projectState(view)
	now := func() projectView { return a.projectOf(model, path) }
	id := projectRowID(path)
	item := kit.ListItemSpec{
		ID: id, Title: view.ref.Name(), Name: view.ref.Name() + ", " + text, Selected: selected() == path,
		// The folder is the tip of the row, and what a project misses a chip on its name: the rest is on its page.
		Tip: path,
		Leading: func(func() kit.Color) {
			rows.Tile(id, pages.TileSpec{Name: view.ref.Name(), Size: 40, Missing: func() bool {
				view := now()
				return view.err == nil && view.project.Missing() > 0
			}})
		},
		TitleWidget: a.projectTitle(k, model, path, view.ref.Name(), now),
		// What is chosen in the list is not what was opened from elsewhere.
		OnClick: func() {
			a.shell.origin.Set(destNone)
			a.showProject(path)
		},
	}
	if chevron {
		item.Trailing = func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) }
	}
	return item
}

// suggestionGroup offers the folders of the projects of development containers
// that are not listed.
func (a *App) suggestionGroup(k kit.Ctx, model *state.EnvModel) {
	projects := a.mirror.env(model).projects
	suggestions := func() []string { return projects.Get().Suggestions }
	mui.Show(func() bool { return len(suggestions()) > 0 }, func() {
		rows := a.projectRows(k)
		kit.GroupHeader(k, func() string { return a.T("projectsSuggestions") }, nil)
		rows.List(func() []kit.ListItemSpec {
			list := suggestions()
			items := make([]kit.ListItemSpec, len(list))
			for i, folder := range list {
				name := state.ProjectRef{Path: folder}.Name()
				id := "suggestion:" + folder
				items[i] = kit.ListItemSpec{
					ID: id, Title: name, Subtitle: folder, SubtitleLines: 2, Wrap: a.itemWraps(),
					Leading: func(func() kit.Color) { rows.Tile(id, pages.TileSpec{Name: name, Size: 40}) },
					Trailing: func() {
						// The project that is added drops into the list from the button that added it.
						var add mui.Element
						add = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "add:" + folder, Kind: kit.TonalButton, Label: a.T("projectsAddSuggestion"),
								OnClick: func() {
									dropFrom(folder, add)
									a.addProject(model, folder, nil)
								},
							}
						})
					},
				}
			}
			return items
		})
	})
}

// addProject adds folder to the projects of the environment of model, once it is
// found there, and shows it where the pages still show that environment. done, when
// it is not nil, takes the outcome, and reports whether the person still waits for
// it: a dialog that closed meanwhile adds nothing. Without done, a failure is said
// in a snack bar. The folder is looked for off the main thread, which looking into
// another environment would keep waiting.
func (a *App) addProject(model *state.EnvModel, folder string, done func(error) bool) {
	go func() {
		found, err := model.Projects.Find(folder)
		a.post(func() {
			if done != nil && !done(err) {
				return
			}
			switch {
			case err != nil && done == nil:
				a.notifyOf(model, a.describeProjectError(err))
			case err == nil:
				if done != nil {
					// Asked for in the dialog of the page: the project drops from the button that opened it.
					if from, ok := a.pages.opens[openerProject]; ok {
						dropFrom(found, from)
					}
				}
				model.Projects.Keep(found)
				a.settingsSaved()
				if a.model() == model {
					a.showProject(found)
					// What added it may be gone, as the button of the page without projects is: the project takes the keyboard.
					a.openOn(openerDetails(found), nil)
				}
			}
		})
	}()
}

// projectDetail shows what the project in folder asks for, with what puts it right.
// onBack, when it is not nil, adds a button that leaves it.
func (a *App) projectDetail(k kit.Ctx, model *state.EnvModel, folder string, onBack func()) {
	mui.ScrollView().Key("detail:" + folder).Style(s.Grow(1)).Children(func() {
		a.projectHeader(k, model, folder, onBack)
		mui.Column().Style(s.Padding(0, gapXL, gapXL, gapXL)).Children(func() { a.projectTools(k, model, folder) })
	})
}

// copyRoom is the width in dp that the button that copies the folder of a project takes beside it, with the gap before it.
const copyRoom = 48 + gapXS

// projectHeader is the name and the folder of a project, with the buttons that
// read it again and forget it, on a row of their own in a narrow pane, as the
// header of an SDK has them.
func (a *App) projectHeader(k kit.Ctx, model *state.EnvModel, folder string, onBack func()) {
	cs := k.Colors()
	ref := mui.Untrack(func() projectView { return a.projectOf(model, folder) }).ref
	leave, leaving := a.leaveDetails(onBack)
	back := func() {
		mui.Show(leaving, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{ID: "back", Icon: "back", Tooltip: a.T("actionBack"), OnClick: leave}
			})
		})
	}
	name := func() {
		pages.Tile(k, pages.TileSpec{Name: ref.Name(), Size: 56})
		titles := mui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Align(s.Start), s.Gap(gapXS))
		titles.Children(func() {
			kit.Label(k, ref.Name(), kit.Emph(kit.HeadlineMedium), cs.OnSurface, kit.Breakable())
			mui.Row().Style(s.Align(s.Center), s.Gap(gapXS)).Children(func() {
				// The folder is on one line, whose middle gives way to its name, beside the button that copies it whole.
				path := func() string {
					return k.MiddleCut(ref.Path, kit.Type(kit.BodySmall), titles.Size().Get().Width-copyRoom)
				}
				kit.Label(k, path, kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Monospace(), kit.Selectable(), kit.Lines(1)).
					Label(ref.Path).Style(s.Shrink(1), s.MinWidth(0))
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{ID: "copy-folder", Icon: "copy", Tooltip: a.T("actionCopy"), Size: 32, OnClick: func() {
						a.copy(ref.Path)
						a.notify(a.T("actionCopied"))
					}}
				})
			})
			if ref.Source == state.ProjectContainer {
				kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: a.T("projectsContainerTag"), Icon: "envContainer"} })
			}
		})
	}
	actions := func() {
		// The first button of the details takes the keyboard as a project is added (addProject).
		a.keepOpener(openerDetails(folder), a.refreshButton(k, "projectRefresh", func() bool { return a.projectOf(model, folder).loading },
			func() { model.Projects.Status(folder).Load() }))
		if model.Local() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "open-editor", Icon: "editor", Name: a.T("projectOpenEditor"),
					Tooltip: a.T("navShortcut", "label", a.T("projectOpenEditor"), "keys", keysText(editorMods, editorKey)),
					OnClick: func() { a.openInEditor(ref.Path) },
				}
			})
		}
		if ref.Source == state.ProjectAdded {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "projectMenu", Icon: "more", Tooltip: a.T("sdkMoreActions"), MenuAlignEnd: true,
					Menu: a.projectMenu(model, ref),
				}
			})
		}
	}
	mui.DynamicOn(func() bool { return a.detailWidth() < a.narrowHeaderWidth() }, func(narrow bool) {
		if narrow {
			mui.Column().Style(s.Padding(gapXL, gapL, gapL, gapL), s.Gap(gapS)).Children(func() {
				mui.Row().Children(func() {
					back()
					mui.Spacer()
					actions()
				})
				mui.Row().Style(s.Gap(gapM), s.Align(s.Start)).Children(name)
			})
			return
		}
		mui.Row().Style(s.Padding(gapXL, gapL, gapL, gapL), s.Gap(gapM), s.Align(s.Start)).Children(func() {
			back()
			name()
			actions()
		})
	})
}

// projectMenu is the menu of a project: the groups that it may join or leave, and forgetting it.
func (a *App) projectMenu(model *state.EnvModel, ref state.ProjectRef) []kit.MenuItem {
	var menu []kit.MenuItem
	in := a.groupOfProject(model, ref.Path)
	for _, group := range a.groupsOf(model) {
		name := group.Name
		if name != in {
			menu = append(menu, kit.MenuItem{Label: a.T("projectGroupMenuAdd", "name", name), Icon: "group", OnClick: func() { a.joinGroup(model, name, ref.Path) }})
		}
	}
	if in != "" {
		menu = append(menu, kit.MenuItem{Label: a.T("projectGroupMenuLeave", "name", in), Icon: "removeProject", OnClick: func() { a.leaveGroup(model, ref.Path) }})
	}
	if model.Local() {
		menu = append(menu, kit.MenuItem{Label: a.T("projectOpenEditor"), Icon: "editor", OnClick: func() { a.openInEditor(ref.Path) }})
	}
	return append(menu, kit.MenuItem{Label: a.T("projectsRemove"), Icon: "removeProject", OnClick: func() { a.removeProject(model, ref) }})
}

// removeProject forgets the project of ref, whose files stay, and says so with the button that puts it back: removing it asks nothing, as
// one press undoes it (the computer remembers it for a while, so that another device may put it back too).
func (a *App) removeProject(model *state.EnvModel, ref state.ProjectRef) {
	// The project comes back by an undo and rises from below: it leaves no button that added it before.
	dropPlaces.Forget(projectRowID(ref.Path))
	model.Projects.Remove(ref.Path)
	a.showProject("")
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("projectsRemoved", "name", ref.Name()), Action: a.T("actionUndo"), Where: a.elsewhere(model),
		// The computer remembers where it was, and puts it back there.
		OnAction: func() { a.addProject(model, ref.Path, nil) },
	})
	// A change that was not kept says so after the removal does, and in its place: a newer snack bar replaces the older, and that the
	// list will be as it was before the next start is what the person has to read.
	a.settingsSaved()
}

// projectTools are the versions that the project in folder asks for.
func (a *App) projectTools(k kit.Ctx, model *state.EnvModel, folder string) {
	view := func() projectView { return a.projectOf(model, folder) }
	addTool := func(kind kit.ButtonKind) {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "addTool", Kind: kind, Icon: "add", Label: a.T("projectsAddTool"), Disabled: a.readOnly(model),
				OnClick: func() { a.askProjectTool(model, mui.Untrack(view).ref) },
			}
		})
	}
	type shape int
	const (
		failed shape = iota
		checking
		noFile
		tools
	)
	mui.DynamicOn(func() shape {
		now := view()
		switch {
		case now.err != nil:
			return failed
		case !now.known:
			return checking
		case len(now.project.Tools) == 0:
			return noFile
		}
		return tools
	}, func(now shape) {
		switch now {
		case failed:
			a.errorView(k, func() string { return a.T("projectsError") }, func() error {
				if err := view().err; err != nil {
					return errors.New(a.describeProjectError(err))
				}
				return nil
			}, func() { model.Projects.Status(folder).Load() })
		case checking:
			mui.Column().Style(s.Height(240)).Children(func() { a.loadingView(k, func() string { return a.T("projectsChecking") }) })
		case noFile:
			kit.StatusMessage(k, func() kit.StatusSpec {
				return kit.StatusSpec{
					Icon: "toolchain", Shape: shapes.ShapePill, Title: a.T("projectsNoFileTitle"),
					Actions: []func(){func() { addTool(kit.FilledButton) }},
				}
			}).Style(s.MinHeight(320))
		default:
			project := func() pages.Project { return pageProject(view().project) }
			// How the button stands is decided where the phone decides it (pages.Project.InstallStateOf): it is there while something is to
			// be installed, and idle while every installation of it waits or runs, so that a second press does not queue them again.
			installing := func() pages.InstallState {
				return project().InstallStateOf(func(tool pages.Tool) bool { return a.installs(model, tool) })
			}
			mui.Show(func() bool { return installing().Offered() }, func() {
				mui.Row().Style(s.Margin(0, 0, gapL, 0)).Children(func() {
					kit.Button(k, func() kit.ButtonSpec {
						state := installing()
						return kit.ButtonSpec{
							ID: "installMissing", Kind: kit.FilledButton, Icon: "install", Disabled: state.Idle() || a.readOnly(model),
							Label: a.T("projectsInstallMissing", "count", state.Count), Count: func() int { return state.Count },
							OnClick: func() { a.installMissing(mui.Untrack(project)) },
						}
					})
				})
			})
			// The rows are drawn as the phone draws them (pages.ToolList); the buttons of a row go
			// under its text in a pane that is too narrow for both.
			pages.ToolList(k, a.T, projectRows{app: a, model: model}, folder, func() []pages.Tool { return project().Tools }, a.itemWraps, pages.Quiet())
			mui.Row().Style(s.Margin(gapM, 0, 0, 0)).Children(func() { addTool(kit.TonalButton) })
		}
	})
}

// pageTool is what the decisions of the pages read of a tool of a project. Its refusal
// is the one that the application decides itself (vfox.Requirement.Refusal), which the
// server says to other devices too.
func pageTool(tool state.ProjectTool) pages.Tool {
	return pages.Tool{
		Sdk: tool.Sdk, Required: tool.Required, Current: tool.Current, Plugin: tool.Plugin,
		Candidates: tool.Candidates, Refused: pages.Refusal(tool.Refusal()), Fallback: tool.Fallback, Legacy: tool.Legacy,
	}
}

// pageProject is what the decisions of the pages read of a project.
func pageProject(project state.Project) pages.Project {
	tools := make([]pages.Tool, len(project.Tools))
	for i, tool := range project.Tools {
		tools[i] = pageTool(tool)
	}
	return pages.Project{Path: project.Path, Tools: tools}
}

// projectRows is the computer of the rows of the tools of a project of the environment of
// model (pages.ProjectRows): its state.
type projectRows struct {
	app   *App
	model *state.EnvModel
}

// Task is the task of the environment that the row of tool in the project in folder shows
// (pages.Tool.Follows). A binding follows it.
func (r projectRows) Task(folder string, tool pages.Tool) (pages.TaskInfo, bool) {
	for _, task := range r.app.mirror.tasks.Get() {
		if sameEnvironment(task.Environment, r.model.ID()) && tool.Follows(workOf(task), folder) {
			return r.app.taskInfo(task), true
		}
	}
	return pages.TaskInfo{}, false
}

// workOf is what the pages read of a task of the queue, to tell which row follows it.
func workOf(task taskView) pages.Work {
	command := task.Command
	return pages.Work{
		Status: pages.Status(task.Status), Operation: string(command.Operation), Sdk: command.Sdk, Version: command.Version,
		Folder: command.WorkingDirectory,
	}
}

// installs reports whether a task of the environment of model installs the version that tool asks for (pages.Tool.Installs). A binding
// follows it.
func (a *App) installs(model *state.EnvModel, tool pages.Tool) bool {
	return slices.ContainsFunc(a.mirror.tasks.Get(), func(task taskView) bool {
		return sameEnvironment(task.Environment, model.ID()) && tool.Installs(workOf(task))
	})
}

// Cancel cancels the task of a row, which the queue numbers.
func (r projectRows) Cancel(task pages.TaskInfo) {
	for _, each := range r.model.Tasks.Tasks() {
		if each.ID == task.ID {
			r.app.workspace.Tasks.Cancel(each)
			return
		}
	}
}

// ReadOnly reports whether vfox of the environment is only read (pages.ReadOnlyRows).
func (r projectRows) ReadOnly() bool { return r.app.readOnly(r.model) }

// Install installs the version that the tool asks for.
func (r projectRows) Install(tool pages.Tool) { r.app.installTool(tool) }

// Use has the project in folder use an installed version of the plugin of the tool.
func (r projectRows) Use(folder string, tool pages.Tool, version string) {
	command, err := r.model.Cli.Use(tool.Sdk, version, core.UseScopeProject, folder)
	r.app.runIn(r.model, command, err)
}

// Remove takes the tool out of the .vfox.toml of the project in folder.
func (r projectRows) Remove(folder string, tool pages.Tool) {
	model := r.model
	command, err := model.Cli.Unuse(tool.Sdk, core.UseScopeProject, folder)
	// vfox puts a version back in a project once it is installed, as the file writes it; one that is missing could not
	// be, so it is asked about first.
	if tool.Missing() {
		r.app.confirm("remove-tool", confirmation{
			Title: r.app.says("projectsRemoveToolTitle", "name", tool.Sdk), Body: r.app.says("projectsRemoveToolBody"),
			ConfirmLabel: r.app.says("projectsRemoveTool"), Icon: "removeProject", Destructive: true,
			OnConfirm: func() { r.app.runIn(model, command, err) },
		})
		return
	}
	said := r.app.T("projectsToolRemoved", "name", tool.Sdk, "project", state.ProjectRef{Path: folder}.Name())
	// Named as the projects are listed now, two folders of one name told apart: by the time that the Undo says it, others may be listed.
	var listed []string
	for _, ref := range model.Projects.List() {
		listed = append(listed, ref.Path)
	}
	item := r.app.T("undoItemProject", "name", tool.Sdk, "project", nameAmong(listed, folder))
	r.app.runUndoably(model, command, err, said, tool.Required, item, requiredVersion(model, folder, tool.Sdk))
}

// Open shows the plugin of the tool in the toolchain.
func (r projectRows) Open(tool pages.Tool) { r.app.showSdk(tool.Sdk) }

// askProject asks for the folder of a project of the environment of model, which
// the computer suggests among the folders of its development containers.
func (a *App) askProject(model *state.EnvModel) {
	suggestions := model.Projects.Suggestions()
	a.env.ShowDialog("add-project", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		folder, problem := mui.NewSignal(""), mui.NewSignal("")
		// checking says that the folder is looked for, and closed that the dialog
		// is gone, so that what is found comes too late.
		checking := mui.NewSignal(false)
		closed := false
		submit := func() {
			value := strings.TrimSpace(folder.Peek())
			switch {
			case checking.Peek():
				return
			case value == "":
				problem.Set(a.T("projectsPathAbsolute"))
				return
			}
			checking.Set(true)
			a.addProject(model, value, func(err error) bool {
				if closed {
					return false
				}
				checking.Set(false)
				if err != nil {
					problem.Set(a.describeProjectError(err))
					return false
				}
				closeDialog()
				return true
			})
		}
		browse := func() {
			a.choosePath(model, chooseOptions{Title: a.T("projectsPath"), Initial: a.home(), Directory: true},
				func(chosen string) {
					folder.Set(chosen)
					problem.Set("")
				},
				func() { problem.Set(a.T("environmentPathHidden", "name", a.modelName(model))) })
		}
		return kit.DialogSpec{
			Icon: "addProject", TitleFunc: func() string { return a.T("projectsAddTitle") }, MaxWidth: 560, OnClose: func() { closed = true },
			Content: func() {
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.Align(s.Start)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						helper := ""
						if !model.Local() {
							helper = a.T("environmentPathInside", "name", a.environmentName(a.environmentInfo(model.ID(), a.mirror.env(model).vfox.Get())))
						}
						return kit.TextFieldSpec{
							ID: "path", Label: a.T("projectsPath"), Helper: helper, Error: problem.Get(), AutoFocus: true, Text: folder, Monospace: true,
							OnSubmit: func(string) { submit() }, OnChange: func(string) { problem.Set("") },
						}
					}).Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return scaled(k, 200) }))
					if canBrowse(model) {
						a.browseButton(k, browse).Style(s.Margin(gapS, 0, 0, 0))
					}
				})
				a.looking(k, checking.Get)
				if len(suggestions) == 0 {
					return
				}
				kit.Label(k, func() string { return a.T("projectsSuggestions") }, kit.Type(kit.LabelLarge), k.Colors().OnSurfaceVariant).
					Style(s.Margin(gapL, 0, gapS, 0))
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS)).Children(func() {
					for _, suggestion := range suggestions {
						kit.FilterChip(k, func() kit.ChipSpec {
							return kit.ChipSpec{
								ID: "suggestion:" + suggestion, Label: suggestion, Selected: folder.Get() == suggestion,
								OnClick: func() {
									folder.Set(suggestion)
									problem.Set("")
								},
							}
						})
					}
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Icon: "addProject", Label: a.T("projectsAddSuggestion"), Disabled: checking.Get(),
							OnClick: submit,
						}
					})
				},
			},
		}
	})
}

// askProjectTool picks a plugin and one of its installed versions for the project
// to use.
func (a *App) askProjectTool(model *state.EnvModel, ref state.ProjectRef) {
	installed := a.mirror.env(model).installed
	a.env.ShowDialog("addTool", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		sdkName, version := mui.NewSignal(""), mui.NewSignal("")
		sdks := func() []core.InstalledSdk {
			var list []core.InstalledSdk
			for _, sdk := range installed.Get().Value {
				if len(sdk.Versions) > 0 {
					list = append(list, sdk)
				}
			}
			return list
		}
		// The plugin chosen, the first where none is, and the version chosen of it, the one in use, or else its first; neither
		// where no plugin has a version, as one can come to have none while the dialog is open.
		chosen := func() (core.InstalledSdk, string) {
			list := sdks()
			if len(list) == 0 {
				return core.InstalledSdk{}, ""
			}
			sdk := list[max(slices.IndexFunc(list, func(s core.InstalledSdk) bool { return s.Name == sdkName.Get() }), 0)]
			v := version.Get()
			if !slices.Contains(sdk.Versions, v) {
				v = sdk.Versions[0]
				if sdk.HasCurrent {
					v = sdk.Current
				}
			}
			return sdk, v
		}
		cancel := func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
			})
		}
		spec := kit.DialogSpec{Icon: "projects", TitleFunc: func() string { return a.T("projectsAddToolTitle", "name", ref.Name()) }, MaxWidth: 560}
		// What there is to choose from follows what is installed, which tasks and other devices change.
		empty := mui.NewMemo(func() bool { return len(sdks()) == 0 })
		pick := func() {
			mui.Column().Style(s.Gap(gapM), s.Align(s.Start)).Children(func() {
				kit.Label(k, func() string { return a.T("projectsAddToolPlugin") }, kit.Type(kit.LabelLarge), k.Colors().OnSurfaceVariant)
				kit.Dropdown(k, func() kit.DropdownSpec {
					list := sdks()
					plugins := make([]kit.Choice, len(list))
					for i, one := range list {
						plugins[i] = kit.Choice{Value: one.Name, Label: one.Name}
					}
					sdk, _ := chosen()
					return kit.DropdownSpec{
						ID: "tool-plugin", Value: sdk.Name, Choices: plugins, OnSelect: func(value string) {
							sdkName.Set(value)
							version.Set("")
						},
					}
				})
				kit.Label(k, func() string { return a.T("projectsAddToolVersion") }, kit.Type(kit.LabelLarge), k.Colors().OnSurfaceVariant)
				kit.Dropdown(k, func() kit.DropdownSpec {
					sdk, v := chosen()
					versions := make([]kit.Choice, len(sdk.Versions))
					for i, one := range sdk.Versions {
						versions[i] = kit.Choice{Value: one, Label: one}
					}
					return kit.DropdownSpec{ID: "tool-version", Value: v, Choices: versions, OnSelect: version.Set}
				})
			})
		}
		spec.Content = func() {
			mui.Show(empty.Get, func() {
				kit.Label(k, func() string { return a.T("projectsAddToolEmpty") }, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant, kit.Breakable())
			})
			mui.Show(func() bool { return !empty.Get() }, pick)
		}
		spec.Actions = []func(){cancel, func() {
			mui.Show(func() bool { return !empty.Get() }, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Icon: "check", Label: a.T("useProjectConfirm"), OnClick: func() {
						sdk, v := chosen()
						if sdk.Name == "" {
							return
						}
						closeDialog()
						command, err := model.Cli.Use(sdk.Name, v, core.UseScopeProject, ref.Path)
						a.runIn(model, command, err)
					}}
				})
			})
		}}
		return spec
	})
}

// projectsUsing are the names of the projects of model that use version of sdk, which a binding follows.
func (a *App) projectsUsing(model *state.EnvModel, sdk, version string) []string {
	var names []string
	for _, view := range a.projectViews(model) {
		if slices.ContainsFunc(view.project.Tools, func(t state.ProjectTool) bool {
			return strings.EqualFold(t.Sdk, sdk) && t.Current != "" && (version == "" || t.Current == version)
		}) {
			names = append(names, view.ref.Name())
		}
	}
	return names
}

// projectsMissing are the names of the projects of model that ask for version of sdk and miss it, which a binding
// follows.
func (a *App) projectsMissing(model *state.EnvModel, sdk, version string) []string {
	var names []string
	for _, view := range a.projectViews(model) {
		if slices.ContainsFunc(view.project.Tools, func(t state.ProjectTool) bool {
			return strings.EqualFold(t.Sdk, sdk) && t.Required == version && t.Missing()
		}) {
			names = append(names, view.ref.Name())
		}
	}
	return names
}

// usedBy is body with the projects of names under it, where there are any: what is to go is used by them.
func (a *App) usedBy(body func() string, names []string) func() string {
	if len(names) == 0 {
		return body
	}
	return func() string {
		return body() + "\n" + a.T("versionUsedByProjects", "projects", strings.Join(names, a.T("listSeparator")))
	}
}

// vfoxDetectError is the message of a detection that failed.
func (a *App) vfoxDetectError(err error) string {
	switch {
	case errors.Is(err, vfox.ErrDetectUnsupported):
		return a.T("detectUnsupported")
	}
	return a.describeError(err)
}
