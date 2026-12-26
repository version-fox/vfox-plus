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
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The links that the user interface opens.
const (
	linkVfoxInstall = "https://vfox.dev/guides/quick-start.html"
	linkVfoxDocs    = "https://vfox.dev/"
	linkRepository  = "https://github.com/version-fox/vfox-plus"
)

// overviewTasks is how many finished tasks the overview shows when none runs.
const overviewTasks = 3

// refreshOverview reads again what the overview shows of the environment of model.
func (a *App) refreshOverview(model *state.EnvModel) {
	model.Installed.Load()
	model.RefreshDoctor()
	model.RefreshShells()
	for _, project := range model.Projects.List() {
		model.Projects.Status(project.Path).Load()
	}
}

// overviewPage is what the environment does and uses, drawn and in words, what
// needs attention, and its shells with what activates vfox in them.
func (a *App) overviewPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	a.askAboutProjects(model)
	has := em.installed.Select(func(r *resource[[]core.InstalledSdk]) bool { return r.Has })
	// The parts of the page come in one after another, in the order that they are made in (overview_motion.go).
	in := &kit.Arrivals{}
	kit.Pane(k, func() {
		mui.Show(has, func() {
			mui.ScrollView().Style(s.Grow(1)).TrackScroll(a.pages.overviewScroll).Children(func() {
				in.Rise(k, kit.PageHeader(k, func() string { return a.T("navOverview") }, "", nil, func() {
					a.overviewRefresh(k, "refresh", func() bool { return em.installed.Get().Loading }, func() { a.refreshOverview(model) })
				}))
				kit.ContentWidth(k, 1080, func() {
					mui.Column().Style(s.Padding(0, gapXL, gapXL, gapXL)).Children(func() {
						a.activitySection(k, in)
						a.attentionSection(k, model, in)
						a.inUseSection(k, model, in)
						a.terminalsSection(k, model)
						mui.Show(func() bool { return len(a.activeTasks()) == 0 }, func() {
							a.taskSection(k, in, "recent", func() string { return a.T("overviewRecent") }, a.recentTasks)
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

// activitySection is the work that the application runs, in its picture (that of the family of the task that it shows), and the
// tasks that run and wait; none without either.
func (a *App) activitySection(k kit.Ctx, in *kit.Arrivals) {
	type shape struct{ picture, active bool }
	mui.DynamicOn(func() shape {
		return shape{picture: a.hasPicture(), active: len(a.activeTasks()) > 0}
	}, func(now shape) {
		switch {
		case now.picture:
			mui.Column().Key("activity").Children(func() {
				a.activityHeader(k, in)
				a.activityCard(k, in)
				if now.active {
					in.Rise(k, a.atWork(k).Style(s.Margin(gapM, 0, 0, 0)))
				}
			})
		case now.active:
			mui.Column().Key("activity").Children(func() {
				a.tasksHeader(k, in, func() string { return a.T("overviewActivity") })
				in.Rise(k, a.atWork(k))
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
func (a *App) taskSection(k kit.Ctx, in *kit.Arrivals, id string, title func() string, tasks func() []taskView) {
	mui.Show(func() bool { return len(tasks()) > 0 }, func() {
		mui.Column().Key(id).Children(func() {
			a.tasksHeader(k, in, title)
			in.Rise(k, a.taskList(k, tasks))
		})
	})
}

// tasksHeader is the title of a group of tasks, with the way to all of them.
func (a *App) tasksHeader(k kit.Ctx, in *kit.Arrivals, title func() string) {
	in.Rise(k, kit.SectionHeader(k, title, func() { a.allTasksButton(k) }))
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
					ID: "queued-more", Position: position(entry), Title: a.T("tasksMoreQueued", "count", more.Get()), TitleCount: more.Get,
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
			if len(project.Tools) == 0 {
				continue
			}
			// What is missing comes first, as a row of many tools names only the first
			// of them.
			var missing, there, said []string
			for _, tool := range project.Tools {
				if tool.Missing() {
					missing = append(missing, tool.Sdk+" "+tool.Required+" ✕")
					// The cross is a picture: assistive technology is told in words.
					said = append(said, tool.Sdk+" "+tool.Required+" "+a.T("projectsNotInstalled"))
				} else {
					there = append(there, tool.Sdk+" "+tool.Current)
				}
			}
			tools := append(missing, there...)
			ref := entry.Ref
			items = append(items, kit.ListItemSpec{
				ID: "project:" + ref.Path, Title: ref.Name(), Subtitle: summary(tools, " · "),
				Name:     ref.Name() + ", " + strings.Join(append(said, there...), " · "),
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

// attentionSection is what needs attention: the notices that are new (docs/en/dev/ui-spec.md#notices), which the computer decided
// from what the pages load: the projects that miss versions, the SDKs of the system that vfox could link, and what vfox finds
// wrong with itself and the installed SDKs. It lists the first pages.OverviewShown of them, and the rest on request. Each has the
// button of what puts it right, and one that marks it as read, which says so in a snack bar that can be undone; the page of all of
// them, with those that were read and those that are resolved, is one press away.
func (a *App) attentionSection(k kit.Ctx, model *state.EnvModel, in *kit.Arrivals) {
	em := a.mirror.env(model)
	ready := func() bool { return em.vfox.Get().Availability == state.VfoxReady }
	a.followNoticeSources(model)
	list := func() pages.OverviewList {
		return pages.OverviewOf(em.notices.Get().Snapshot, a.pages.allNotices.Get())
	}
	// order is what the section lists, in its order, which the keyboard focus goes along as one of the notices is marked.
	order := func() []string {
		shown := pages.OverviewOf(em.notices.Peek().Snapshot, a.pages.allNotices.Peek()).Shown
		ids := make([]string, len(shown))
		for i, n := range shown {
			ids[i] = n.ID
		}
		return ids
	}
	// The first action of the section is the one that matters most, as the projects that miss versions come first, and it
	// is the filled button of the page: the others are tonal. Which one it is changes as the projects and the findings
	// load, after their rows were made: each button follows it.
	first := mui.NewMemo(func() string {
		for _, n := range list().Shown {
			switch {
			case n.Kind == notice.KindProject && len(pageProject(a.projectGot(model, n.Path)).Installable()) > 0:
				return "install:" + n.Path
			case n.Kind == notice.KindMissing && !a.readOnly(model):
				return "install-missing"
			case n.Kind == notice.KindFinding && n.Finding != nil:
				if _, run := a.findingAction(model, n.Finding.DoctorFinding); run != nil {
					return "fix:" + findingID(n.Finding.DoctorFinding)
				}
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
		for _, n := range list().Shown {
			items = append(items, a.overviewItem(k, model, n, order, action, wrap))
		}
		// What is not a notice, because it is not known yet or could not be: the health check being read for the first time, and
		// one that failed. A vfox that is too old has no health check to ask.
		if ready() {
			switch doctor := em.doctor.Get(); {
			case doctor.Loading && !doctor.Has:
				items = append(items, kit.ListItemSpec{
					ID: "doctor-loading", Title: a.T("doctorCheck"), Leading: icon(k, "health"),
					Trailing: func() {
						kit.LoadingIndicator(k, func() kit.LoadingSpec {
							return kit.LoadingSpec{ID: "doctor-loading", Size: 24, Label: a.T("loading")}
						})
					},
				})
			case doctor.Err != nil:
				items = append(items, kit.ListItemSpec{
					ID: "doctor-error", Title: a.T("doctorCheck"), Subtitle: a.describeError(doctor.Err),
					Leading: icon(k, "health"),
					Trailing: func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "doctor-retry", Kind: kit.TonalButton, Label: a.T("doctorCheck"), OnClick: func() { model.Doctor.Load() },
							}
						})
					},
				})
			}
		}
		// Where nothing is listed, one row says why: nothing needs attention, or nothing is new while what was read still does.
		// Nothing is not said to need no attention before the sources of the notices have said: a project that vfox is still
		// asked about may, and one that could not be read.
		switch view := em.notices.Get(); {
		case len(items) > 0:
		case list().Read == 0 && !view.Loaded:
			items = append(items, kit.ListItemSpec{
				ID: "notices-loading", Title: a.T("loading"), Leading: icon(k, "health"),
				Trailing: func() {
					kit.LoadingIndicator(k, func() kit.LoadingSpec {
						return kit.LoadingSpec{ID: "notices-loading", Size: 24, Label: a.T("loading")}
					})
				},
			})
		case list().Read == 0 && view.Failed:
			items = append(items, kit.ListItemSpec{
				ID: "notices-error", Title: a.T("noticesLoadError"), Subtitle: a.describeError(a.noticeSourceError(model)),
				Leading: icon(k, "health"),
				Trailing: func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "notices-retry", Kind: kit.TonalButton, Label: a.T("actionRetry"), OnClick: func() { a.retryNoticeSources(model) }}
					})
				},
			})
		case list().Read > 0:
			// What was read still needs it: the row says how many, and leads to them.
			items = append(items, kit.ListItemSpec{ID: "doctor-ok", Title: list().Empty(a.T), TitleCount: func() int { return list().Read }, Leading: icon(k, "health"), OnClick: a.showNotices})
		}
		return items
	}
	// A vfox that is too old has no `doctor --json`: the section has a header of its own while something needs attention,
	// new or read, which is where the page of the notices is reached from.
	// Where nothing needs attention and nothing was read, the section is its title with a check beside it, and no row.
	calm := func() bool {
		l := list()
		view := em.notices.Get()
		return len(l.Shown) == 0 && l.Read == 0 && view.Loaded && !view.Failed && !em.doctor.Get().Loading && em.doctor.Get().Err == nil
	}
	mui.Show(func() bool { l := list(); return ready() || len(l.Shown) > 0 || l.Read > 0 }, func() {
		// The title keeps its words whole, and the buttons go under it where the window is too narrow for both.
		in.Rise(k, kit.SectionHeader(k, func() string { return a.T("overviewAttention") }, func() {
			a.attentionActions(k, model, ready, func() int { return list().Unread })
		}, kit.WrapTrailing(), kit.Beside(func() {
			// The check is a small picture of a shape that breathes while it is touched (calmMark).
			mui.Show(calm, func() {
				cs := k.Colors()
				mark := calmMark(k, "attention-calm", calmMarkSize, calmMarkIcon, shapes.ShapeSunny, "current", cs.PrimaryContainer, cs.OnPrimaryContainer)
				kit.Tip(k, mark, func() string { return list().Empty(a.T) }).Key("attention-calm")
			})
		})))
		// The notices come in one after another, a notice that is marked collapses out of the list and the rows after it follow, and
		// Undo has it grow back.
		mui.Show(func() bool { return len(items()) > 0 }, func() {
			arrivingList(k, in, items)
		})
	})
	mui.Show(func() bool { return list().Unread > pages.OverviewShown }, func() {
		in.Rise(k, mui.Row().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				// The number of the notices that are new rolls as they come and are read; the label that folds the list again says none.
				unread := list().Unread
				label, icon, count := a.T("noticesShowAll", "count", unread), "expandMore", unread
				if a.pages.allNotices.Get() {
					label, icon, count = a.T("findingsShowFewer"), "expandLess", -1
				}
				return kit.ButtonSpec{
					ID: "findings-all", Kind: kit.TextButton, Icon: icon, Label: label, Count: func() int { return count },
					OnClick: func() { a.pages.allNotices.Set(!a.pages.allNotices.Peek()) },
				}
			})
		}))
	})
	a.ignoredSection(k, model)
}

// attentionActions are the buttons in the header of the section that needs attention: the one that opens the page of all the
// notices, which is there as long as the section is, the one that marks every notice that is new as read, which is there while
// there are two or more to mark, and the one that has vfox check its health again.
func (a *App) attentionActions(k kit.Ctx, model *state.EnvModel, ready func() bool, unread func() int) {
	em := a.mirror.env(model)
	// They wrap together, as one: the header is as wide as the section, and they are the least of it.
	mui.Row().Style(s.Gap(gapXS), s.Align(s.Center), s.Wrap(true), s.MaxWidth(s.Percent(100))).Children(func() {
		all := kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{ID: "notices-all", Kind: kit.TextButton, Label: a.T("noticesAll"), OnClick: a.showNotices}
		})
		// The focus goes to it where the list is empty after a notice was marked.
		a.keepFallback(all)
		mui.Show(func() bool { return unread() >= 2 }, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "notices-read-all", Icon: "markAllRead", Tooltip: a.shortcutTip(a.T("noticesMarkAllRead"), readAllMods, readAllKey),
					Name: a.T("noticesMarkAllRead"), OnClick: func() { a.markEvery(model) },
				}
			})
		})
		mui.Show(func() bool { return ready() && !em.doctor.Get().Loading }, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "doctor-refresh", Icon: "health", Tooltip: a.T("doctorCheck"), OnClick: func() { model.Doctor.Load() },
				}
			})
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
