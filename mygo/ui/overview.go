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
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The links that the user interface opens.
const (
	linkVfoxInstall = "https://vfox.dev/guides/quick-start.html"
	linkVfoxDocs    = "https://vfox.dev/"
	linkRepository  = "https://github.com/version-fox/vfox-plus"
)

// overviewTasks is how many finished tasks the overview shows when none runs.
const overviewTasks = 3

// doctorShown is how many findings of vfox the overview shows.
const doctorShown = 5

// overviewPage is what the environment does and uses, drawn and in words, what
// needs attention, and its shells with what activates vfox in them.
func (a *App) overviewPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	a.askAboutProjects(model)
	has := em.installed.Select(func(r *resource[[]core.InstalledSdk]) bool { return r.Has })
	kit.Pane(k, func() {
		mui.Show(has, func() {
			mui.ScrollView().Style(s.Grow(1)).Children(func() {
				subtitle := func() string {
					v := em.vfox.Get()
					text := a.T("homeSubtitle", "version", orQuestionMark(v.Version, v.HasVersion))
					if v.HasExecutable {
						text += " · " + v.Executable
					}
					return text
				}
				kit.PageHeader(k, func() string { return a.T("navOverview") }, subtitle, nil, func() {
					a.refreshButton(k, "refresh", func() bool { return em.installed.Get().Loading }, func() {
						model.Installed.Load()
						model.RefreshDoctor()
						model.RefreshShells()
						for _, project := range model.Projects.List() {
							model.Projects.Status(project.Path).Load()
						}
					})
				})
				kit.ContentWidth(k, 1080, func() {
					mui.Column().Style(s.Padding(0, gapXL, gapXL, gapXL)).Children(func() {
						a.activitySection(k)
						a.attentionSection(k, model)
						a.inUseSection(k, model)
						a.terminalsSection(k, model)
						mui.Show(func() bool { return len(a.activeTasks()) == 0 }, func() {
							a.taskSection(k, "recent", func() string { return a.T("overviewRecent") }, a.recentTasks)
						})
					})
				})
			})
		}, func() {
			a.loadingOrError(k, func() string { return a.T("sdksLoadError") }, func() error { return em.installed.Get().Err },
				func() { model.Installed.Load() })
		})
	}).Style(s.Grow(1))
}

// askAboutProjects has vfox asked about each project of the environment of model, the first time that a page shows it.
func (a *App) askAboutProjects(model *state.EnvModel) {
	projects := a.mirror.env(model).projects
	mui.WatchFunc(func() []string {
		var paths []string
		for _, project := range projects.Get().Projects {
			paths = append(paths, project.Ref.Path)
		}
		return paths
	}, func(paths, _ []string) {
		for _, path := range paths {
			model.Projects.Ensure(path)
		}
	}, sameStrings)
}

// activeTasks are the tasks that run and wait, which a binding follows.
func (a *App) activeTasks() []taskView {
	var active []taskView
	for _, task := range a.mirror.tasks.Get() {
		if task.Status.IsActive() {
			active = append(active, task)
		}
	}
	return active
}

// recentTasks are the newest of the tasks that ended, which a binding follows.
func (a *App) recentTasks() []taskView {
	var finished []taskView
	for _, task := range a.mirror.tasks.Get() {
		if !task.Status.IsActive() && len(finished) < overviewTasks {
			finished = append(finished, task)
		}
	}
	return finished
}

// activitySection is what installs, in its picture, and the tasks that run and
// wait; none without either.
func (a *App) activitySection(k kit.Ctx) {
	type shape struct{ picture, active bool }
	mui.DynamicOn(func() shape {
		return shape{picture: !a.pipeline().IsEmpty(), active: len(a.activeTasks()) > 0}
	}, func(now shape) {
		switch {
		case now.picture:
			mui.Column().Key("activity").Children(func() {
				a.activityHeader(k)
				a.activityCard(k)
				if now.active {
					a.atWork(k).Style(s.Margin(gapM, 0, 0, 0))
				}
			})
		case now.active:
			mui.Column().Key("activity").Children(func() {
				a.tasksHeader(k, func() string { return a.T("overviewActivity") })
				a.atWork(k)
			})
		}
	})
}

// atWork is the list of the tasks that run and the first of those that wait, with
// how many more wait (core.AtWork).
func (a *App) atWork(k kit.Ctx) mui.Element {
	return a.taskListAndMore(k, func() ([]taskView, int) { return core.AtWork(a.activeTasks(), viewStatus) })
}

// taskSection is a group of tasks of the overview, under the way to all of them;
// none without a task.
func (a *App) taskSection(k kit.Ctx, id string, title func() string, tasks func() []taskView) {
	mui.Show(func() bool { return len(tasks()) > 0 }, func() {
		mui.Column().Key(id).Children(func() {
			a.tasksHeader(k, title)
			a.taskList(k, tasks)
		})
	})
}

// tasksHeader is the title of a group of tasks, with the way to all of them.
func (a *App) tasksHeader(k kit.Ctx, title func() string) {
	kit.SectionHeader(k, title, func() { a.allTasksButton(k) })
}

// allTasksButton is the way to all tasks.
func (a *App) allTasksButton(k kit.Ctx) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{ID: "all-tasks", Kind: kit.TextButton, Label: a.T("tasksAll"), OnClick: a.showTasks}
	})
}

// taskList is the segmented list of tasks.
func (a *App) taskList(k kit.Ctx, tasks func() []taskView) mui.Element {
	return a.taskListAndMore(k, func() ([]taskView, int) { return tasks(), 0 })
}

// taskEntry is a row of a list of tasks: a task, or the row that counts those that wait besides.
type taskEntry struct {
	id   int
	more bool
}

// taskListAndMore is the segmented list of tasks, with the places of those that
// wait, and at its end how many more are queued than it lists, which leads to all
// of them; none for 0.
func (a *App) taskListAndMore(k kit.Ctx, list func() ([]taskView, int)) mui.Element {
	listed := mui.NewMemoFunc(func() []taskView { tasks, _ := list(); return tasks }, nil)
	more := mui.NewMemo(func() int { _, n := list(); return n })
	entries := mui.NewMemoFunc(func() []taskEntry {
		tasks := listed.Get()
		rows := make([]taskEntry, 0, len(tasks)+1)
		for _, task := range tasks {
			rows = append(rows, taskEntry{id: task.ID})
		}
		if more.Get() > 0 {
			rows = append(rows, taskEntry{more: true})
		}
		return rows
	}, sameEntries)
	position := func(entry taskEntry) kit.Position {
		rows := entries.Get()
		return kit.PositionOf(slices.Index(rows, entry), len(rows))
	}
	return mui.Column().Style(s.Gap(hairline)).Children(func() {
		mui.For(entries, func(entry taskEntry) taskEntry { return entry }, func(entry taskEntry) {
			if !entry.more {
				a.taskRow(k, entry.id, func() kit.Position { return position(entry) })
				return
			}
			cs := k.Colors()
			kit.ListItem(k, func() kit.ListItemSpec {
				return kit.ListItemSpec{
					ID: "queued-more", Position: position(entry), Title: a.T("tasksMoreQueued", "count", more.Get()),
					Leading: func(func() kit.Color) {
						mui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							kit.Icon(k, "queued", 24, cs.OnSurfaceVariant, 0)
						})
					},
					Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
					OnClick:  a.showTasks,
				}
			})
		})
	})
}

func sameEntries(a, b []taskEntry) bool { return slices.Equal(a, b) }

// activeItems are the items of the plugins that have a version in use, which a binding makes.
func (a *App) activeItems(k kit.Ctx, sdks []core.InstalledSdk) []kit.ListItemSpec {
	cs := k.Colors()
	var items []kit.ListItemSpec
	for _, sdk := range sdks {
		if !sdk.HasCurrent {
			continue
		}
		name := sdk.Name
		items = append(items, kit.ListItemSpec{
			ID: "sdk:" + name, Title: name, Subtitle: sdk.Current,
			Leading:  func(func() kit.Color) { avatar(k, name, 40) },
			Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
			OnClick:  func() { a.showSdk(name) },
		})
	}
	if len(items) == 0 {
		items = append(items, kit.ListItemSpec{
			ID: "empty", Title: a.T("homeActiveEmpty"), OnClick: func() { a.showSdk("") },
			Leading: func(foreground func() kit.Color) { kit.Icon(k, "info", 24, foreground, 0) },
		})
	}
	return items
}

// inUseList lists what is in use: the global version of each plugin, and the
// versions that each project uses.
func (a *App) inUseList(k kit.Ctx, model *state.EnvModel) {
	cs := k.Colors()
	em := a.mirror.env(model)
	kit.ListGroup(k, func() []kit.ListItemSpec { return a.activeItems(k, em.installed.Get().Value) })
	projectItems := func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for _, entry := range em.projects.Get().Projects {
			project := entry.Status.Value
			if !project.File || len(project.Tools) == 0 {
				continue
			}
			// What is missing comes first, as a row of many tools names only the first
			// of them.
			var missing, there []string
			for _, tool := range project.Tools {
				if tool.Missing() {
					missing = append(missing, tool.Sdk+" "+tool.Required+" ✕")
				} else {
					there = append(there, tool.Sdk+" "+tool.Current)
				}
			}
			tools := append(missing, there...)
			ref := entry.Ref
			items = append(items, kit.ListItemSpec{
				ID: "project:" + ref.Path, Title: ref.Name(), Subtitle: summary(tools, " · "),
				Name:     ref.Name() + ", " + strings.Join(tools, " · "),
				Leading:  func(func() kit.Color) { projectTile(k, ref.Name(), 40) },
				Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
				OnClick:  func() { a.showProject(ref.Path) },
			})
		}
		return items
	}
	mui.Show(func() bool { return len(projectItems()) > 0 }, func() {
		kit.ListGroup(k, projectItems).Style(s.Margin(gapS, 0, 0, 0))
	})
}

// toolsNamed is how many tools of a project a row names before it counts the
// rest.
const toolsNamed = 3

// summary joins the first tools of a row that names many with separator, and counts
// the others (core.Summarize).
func summary(tools []string, separator string) string {
	named, more := core.Summarize(tools, toolsNamed)
	text := strings.Join(named, separator)
	if more > 0 {
		text += " +" + itoa(more)
	}
	return text
}

// wideItems tells whether the items of a page of the whole width keep the buttons at their end beside their text, which
// a binding follows.
func (a *App) wideItems() bool { return a.pageWidth() >= a.wrapItemWidth() }

// attentionSection is what needs attention: the projects that miss versions, and
// what vfox finds wrong with itself and the installed SDKs.
func (a *App) attentionSection(k kit.Ctx, model *state.EnvModel) {
	em := a.mirror.env(model)
	ready := func() bool { return em.vfox.Get().Availability == state.VfoxReady }
	// The SDKs of the system that vfox does not manage yet are worth a look, whenever there is something to look for
	// while the overview shows them (state.SystemSDKs.Wanted): once vfox is ready, and again as what was found goes or is
	// out of date while vfox stays ready, as when another configuration of it answers, which tells the overview nothing
	// else. Each change of what is known asks again, and the look starts only what is wanted. A vfox that is ready is
	// asked what it finds wrong, the first time that the overview shows it.
	mui.WatchFunc(func() bool { return ready() && em.system.Get().Wanted }, func(wanted, _ bool) {
		if wanted {
			model.System.Ensure()
		}
	}, nil)
	mui.Watch(func() bool {
		doctor := em.doctor.Get()
		return ready() && !doctor.Has && doctor.Err == nil && !doctor.Loading
	}, func(load, _ bool) {
		if load {
			model.Doctor.EnsureLoaded()
		}
	})
	// shownFindings are the findings of vfox that the section lists, nil while it lists none.
	shownFindings := func() []vfox.DoctorFinding {
		doctor := em.doctor.Get()
		if !ready() || doctor.Loading && !doctor.Has || doctor.Err != nil {
			return nil
		}
		attention := doctor.Value.Attention()
		if len(attention) > doctorShown && !a.pages.allFindings.Get() {
			attention = attention[:doctorShown]
		}
		return attention
	}
	// The first action of the section is the one that matters most, as the projects that miss versions come first, and it
	// is the filled button of the page: the others are tonal. Which one it is changes as the projects and the findings
	// load, after their rows were made: each button follows it.
	first := mui.NewMemo(func() string {
		for _, entry := range em.projects.Get().Projects {
			if project := entry.Status.Value; project.Missing() > 0 && len(pageProject(project).Installable()) > 0 {
				return "install:" + entry.Ref.Path
			}
		}
		for _, finding := range shownFindings() {
			if _, run := a.findingAction(model, finding); run != nil {
				return "fix:" + findingID(finding)
			}
		}
		return ""
	})
	action := func(id string) kit.ButtonKind {
		if first.Get() == id {
			return kit.FilledButton
		}
		return kit.TonalButton
	}
	items := func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		wrap := !a.wideItems()
		for _, entry := range em.projects.Get().Projects {
			project := entry.Status.Value
			if project.Missing() == 0 {
				continue
			}
			var missing []string
			for _, tool := range project.Tools {
				if tool.Missing() {
					missing = append(missing, tool.Sdk+" "+tool.Required)
				}
			}
			ref := entry.Ref
			title := a.T("overviewMissing", "name", ref.Name(), "count", len(missing))
			// What is missing is what is wrong: the row is in the colours of errors, and its title in the emphasized weight.
			emphasized := kit.Emph(kit.BodyLarge)
			item := kit.ListItemSpec{
				ID: "missing:" + ref.Path, Wrap: wrap, Tone: kit.ToneError,
				Title: title, TitleStyle: &emphasized, Subtitle: summary(missing, ", "), Name: title + ", " + strings.Join(missing, ", "),
				Leading: func(func() kit.Color) {
					projectTileMarked(k, ref.Name(), 40, kit.SeverityError, kit.ToneError.Ground())
				},
				OnClick: func() { a.showProject(ref.Path) },
			}
			// The button installs what the button of the page of the project does.
			if len(pageProject(project).Installable()) > 0 {
				item.Trailing = func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "install:" + ref.Path, Kind: action("install:" + ref.Path), Icon: "install", Label: a.T("overviewInstall"),
							OnClick: func() { a.installMissing(pageProject(a.projectNow(model, ref.Path))) },
						}
					})
				}
			}
			items = append(items, item)
		}
		if !ready() {
			return items
		}
		if n := em.system.Get().Found(); n > 0 {
			items = append(items, kit.ListItemSpec{
				ID: "system-found", Title: a.T("systemOverview", "count", n), Wrap: wrap,
				Leading: icon(k, "detect"), OnClick: a.showSystem,
				Trailing: func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "system-view", Kind: kit.TonalButton, Label: a.T("systemView"), OnClick: a.showSystem}
					})
				},
			})
		}
		doctor := em.doctor.Get()
		switch {
		case doctor.Loading && !doctor.Has:
			items = append(items, kit.ListItemSpec{
				ID: "doctor-loading", Title: a.T("doctorCheck"), Leading: icon(k, "health"),
				Trailing: func() { kit.LoadingIndicator(k, kit.LoadingSpec{ID: "doctor-loading", Size: 24}) },
			})
		case doctor.Err != nil:
			items = append(items, kit.ListItemSpec{
				ID: "doctor-error", Title: a.T("doctorCheck"), Subtitle: describeError(doctor.Err),
				Leading: icon(k, "health"),
				Trailing: func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "doctor-retry", Kind: kit.TonalButton, Label: a.T("doctorCheck"), OnClick: func() { model.Doctor.Load() },
						}
					})
				},
			})
		default:
			for _, finding := range shownFindings() {
				items = append(items, a.findingItem(k, model, finding, action, wrap))
			}
			if len(items) == 0 {
				items = append(items, kit.ListItemSpec{
					ID: "doctor-ok", Title: a.T("doctorNoProblems"), Leading: icon(k, "health"),
					Trailing: func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "doctor-check", Kind: kit.TextButton, Label: a.T("doctorCheck"), OnClick: func() { model.Doctor.Load() },
							}
						})
					},
				})
			}
		}
		return items
	}
	findings := func() int {
		doctor := em.doctor.Get()
		if !ready() || doctor.Err != nil || !doctor.Has && doctor.Loading {
			return 0
		}
		return len(doctor.Value.Attention())
	}
	// A vfox that is too old has no `doctor --json`: the section has a header of its own while there is something to say.
	mui.Show(func() bool { return ready() || len(items()) > 0 }, func() {
		kit.SectionHeader(k, func() string { return a.T("overviewAttention") }, func() {
			mui.Show(func() bool { return ready() && !em.doctor.Get().Loading }, func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "doctor-refresh", Icon: "health", Tooltip: a.T("doctorCheck"), OnClick: func() { model.Doctor.Load() },
					}
				})
			})
		})
		kit.ListGroup(k, items)
	})
	mui.Show(func() bool { return findings() > doctorShown }, func() {
		mui.Row().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				label, icon := a.T("findingsShowAll", "count", findings()), "expandMore"
				if a.pages.allFindings.Get() {
					label, icon = a.T("findingsShowFewer"), "expandLess"
				}
				return kit.ButtonSpec{
					ID: "findings-all", Kind: kit.TextButton, Icon: icon, Label: label,
					OnClick: func() { a.pages.allFindings.Set(!a.pages.allFindings.Peek()) },
				}
			})
		})
	}, func() {
		mui.Show(func() bool { return findings() > 0 }, func() {
			kit.Label(k, func() string { return a.T("doctorProblems", "count", findings()) }, kit.Type(kit.BodySmall),
				k.Colors().OnSurfaceVariant).Style(s.Margin(gapS, 0, 0, gapL))
		})
	})
}

// projectNow is what vfox says now of the project in folder of the environment of model, for a handler.
func (a *App) projectNow(model *state.EnvModel, folder string) state.Project {
	for _, entry := range a.mirror.env(model).projects.Peek().Projects {
		if entry.Ref.Path == folder {
			return entry.Status.Value
		}
	}
	return state.Project{Path: folder}
}

// findingsOf are the findings of vfox about a version of sdk, which a binding follows.
func (a *App) findingsOf(model *state.EnvModel, sdk, version string) []vfox.DoctorFinding {
	return a.mirror.env(model).doctor.Get().Value.Of(sdk, version)
}
