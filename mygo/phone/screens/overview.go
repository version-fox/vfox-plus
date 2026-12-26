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

// The overview tab: what runs now, what needs the person, the versions in use, the
// shells of the computer, and what ran lately. What needs the person is in
// overview_attention.go, the pictures of what runs and of what is in use in
// overview_pictures.go, and the shells in overview_shell.go.

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// overviewRecent is how many finished tasks the overview lists while nothing runs.
const overviewRecent = 3

// overviewData is what the parts of the overview read, each a function that a binding
// follows: the environments, the inventory, the pictures, the projects, the shells, the
// health of a vfox that runs, the SDKs of the system, which are read only where vfox is
// known and not too old, and the notices, which the computer decides from what the
// projects, the SDKs of the system and the health say.
type overviewData struct {
	view      func() environmentView
	inventory func() app.Resource[remote.Inventory]
	scene     func() app.Resource[scene.Scene]
	projects  func() app.Resource[remote.Projects]
	shells    func() app.Resource[remote.Shells]
	doctor    func() app.Resource[remote.DoctorReport]
	system    func() app.Resource[remote.System]
	notices   func() app.Resource[notice.Snapshot]
	// known says that the computer has said how vfox is, or could not say.
	known func() bool
}

// overviewTab is the overview tab. Each part reads its resource, which loads what it
// needs. The tasks are those of every environment, so they stay while vfox cannot run
// in the chosen one, which the tab then says in place of the rest.
func (r *Root) overviewTab(k kit.Ctx) {
	view := r.environments(k)
	inventory := r.src.inventory.use(k, one{})
	known := func() bool { return view().vfox != nil || inventory.Get().Err() != nil }
	data := overviewData{
		view: view, inventory: inventory.Get, scene: r.src.scene.use(k, one{}).Get, projects: r.src.projects.use(k, one{}).Get,
		shells: r.src.shells.use(k, one{}).Get, notices: r.src.notices.use(k, one{}).Get,
		// A vfox that does not run is not asked about its health, nor an outdated one,
		// which is not asked about the SDKs of the system either.
		doctor: r.src.doctor.followIf(k, func() (doctorKey, bool) { return doctorKey{}, view().ready() }),
		system: r.src.system.followIf(k, func() (one, bool) { return one{}, known() && !view().outdated() }),
		known:  known,
	}
	shell := newShellState()
	down := r.downFor(k, view)
	tasks := ui.NewMemoFunc(func() overviewTasks { return overviewTasksOf(r.tasks.Get().Tasks) }, func(a, b overviewTasks) bool {
		return reflect.DeepEqual(a, b)
	})
	// The parts of the page come in one after another, in the order that they are made in (kit.Arrivals).
	in := &kit.Arrivals{}
	// The refresh icon and the indicator of a pull turn while what the page shows loads, and only while the page shows: a page that covers
	// it keeps it, hidden, where they would turn unseen, asking the window for frames. A load need not end there: the computer may look for
	// its shells for as long as two minutes, and its word that it looks stays in a copy that no sync reads again while the page is covered
	// (source.sync).
	scope := k.Scope
	busy := func() bool { return r.showing(scope) && r.overviewLoading(data) }
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		r.overviewHeader(k, data, busy, down, in)
		// A finger pulls the page down to read everything again, as the button of its title does, and the indicator spins while it is read.
		refreshable(ui.ScrollView().Style(s.Grow(1), s.Shrink(1)), busy, func() { r.refreshOverview(ui.Untrack(data.view)) }).Children(func() {
			ui.Column().Style(s.Padding(0, 16, 24, 16)).Children(func() {
				r.overviewActivity(k, data, tasks.Get, in)
				ui.Show(down, func() {
					// The overview scrolls already.
					r.environmentMessage(k, view, func(spec func() kit.StatusSpec) { kit.StatusMessage(k, spec) })
				}, func() {
					r.overviewAttention(k, data, in)
					r.overviewInUse(k, data, in)
					r.overviewTerminals(k, data, shell)
				})
				ui.Show(func() bool { t := tasks.Get(); return len(t.active) == 0 && len(t.recent) > 0 }, func() {
					r.overviewTasks(k, in, "recent", msg("overviewRecent"), func() []int { return tasks.Get().recent })
				})
			})
		})
	})
}

// overviewTasks are the tasks that the overview lists, by their IDs: those that wait
// or run, the newest first, those of them that it lists with how many more wait, their
// places in line, and the last ones that ended.
type overviewTasks struct {
	active, listed, recent []int
	more                   int
	places                 map[int]int
}

// overviewTasksOf is what the overview lists of tasks.
func overviewTasksOf(tasks []remote.Task) overviewTasks {
	active := activeTasks(tasks)
	listed, more := core.AtWork(active, taskStatus)
	return overviewTasks{
		active: idsOf(active), listed: idsOf(listed), recent: idsOf(recentTasks(tasks)), more: more,
		places: waitingPlaces(core.OrderTasks(active, taskStatus)),
	}
}

// idsOf are the IDs of tasks, in their order.
func idsOf(tasks []remote.Task) []int {
	ids := make([]int, len(tasks))
	for i, task := range tasks {
		ids[i] = task.ID
	}
	return ids
}

// overviewHeader is the title of the overview, with the version of vfox under it, and
// the button that refreshes everything, whose icon turns while busy says that the overview
// loads (iconTurn). It is the first part of the page to come in.
func (r *Root) overviewHeader(k kit.Ctx, data overviewData, busy, down func() bool, in *kit.Arrivals) {
	version := func() string {
		if down() {
			return ""
		}
		return versionLine(data.inventory())
	}
	in.Rise(k, kit.PageHeader(k, func() string { return tabTitle(app.TabOverview) }, version, nil, func() { r.paletteButton(k) }, func() {
		turn := iconTurn(k, busy)
		kit.IconButton(k, func() kit.IconButtonSpec {
			return kit.IconButtonSpec{
				ID:       "refresh",
				Icon:     "refresh",
				Tooltip:  tr("actionRefresh"),
				OnClick:  func() { r.refreshOverview(ui.Untrack(data.view)) },
				Rotation: turn.Get(),
			}
		})
	}))
}

// refreshOverview reads everything again, and has the computer check again a vfox
// that does not run, which an older vfox+ does only when asked for what needs
// vfox, as its health.
func (r *Root) refreshOverview(view environmentView) {
	r.service.Refresh()
	if view.vfox == nil || view.vfox.Availability != remote.AvailabilityNotFound && view.vfox.Availability != remote.AvailabilityBroken {
		return
	}
	r.service.Do(func(ctx context.Context) error {
		// The screen says how vfox is, and a notice would say no more.
		_ = r.service.CheckVfox(ctx)
		return nil
	})
}

// versionLine returns the line under the title of the overview: the version of vfox,
// or the message that vfox is missing. A failed inventory leaves the line empty: the
// parts below say why nothing is listed.
func versionLine(inventory app.Resource[remote.Inventory]) string {
	value, loaded := inventory.Value()
	switch {
	case loaded && value.Vfox.Version != "":
		return tr("homeSubtitle", "version", value.Vfox.Version)
	case loaded:
		return tr("phoneVfoxMissing")
	case inventory.Err() != nil:
		return ""
	}
	return tr("loading")
}

// overviewTerminals is the shells of the environment, scrolled into view where the
// person asked to see them, once nothing above them is loading, so that they stay
// where they are scrolled to.
func (r *Root) overviewTerminals(k kit.Ctx, data overviewData, state *shellState) {
	section := ui.Column().Key("shells").Children(func() { r.terminals(k, data, state) })
	ui.Watch(func() bool { return r.terminalsAsked.Get() && !r.overviewLoading(data) }, func(scroll, _ bool) {
		if scroll {
			r.terminalsAsked.Set(false)
			section.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		}
	})
}

// overviewLoading reports whether what the overview shows, up to the shells, is
// loading, which a binding follows.
func (r *Root) overviewLoading(data overviewData) bool {
	shells := data.shells()
	found, loaded := shells.Value()
	if shells.Loading() || loaded && found.Loading || data.inventory().Loading() || data.scene().Loading() || data.projects().Loading() {
		return true
	}
	return data.doctor().Loading() || data.system().Loading()
}

// activeTasks returns the tasks that wait or run, the newest first.
func activeTasks(tasks []remote.Task) []remote.Task {
	newest, _ := newestTasks(tasks)
	return slices.DeleteFunc(newest, func(task remote.Task) bool { return !taskActive(task.Status) })
}

// recentTasks returns the last tasks that ended, the latest first: at most
// overviewRecent of them. The times are written as RFC 3339 in UTC, so they sort as
// texts; tasks that ended at the same time, or do not say when, are in the order of
// their IDs.
func recentTasks(tasks []remote.Task) []remote.Task {
	ended := slices.DeleteFunc(slices.Clone(tasks), func(task remote.Task) bool { return taskActive(task.Status) })
	slices.SortFunc(ended, func(a, b remote.Task) int {
		return cmp.Or(strings.Compare(b.FinishedAt, a.FinishedAt), cmp.Compare(b.ID, a.ID))
	})
	return ended[:min(len(ended), overviewRecent)]
}

// activityShown is what the activity of the overview shows: whether there is work to
// picture, and whether tasks wait or run.
type activityShown struct {
	pictured, active bool
}

// overviewActivity is the work that the computer runs, in its picture (that of the
// family of the task that it shows), and the tasks that wait or run; nothing without
// either.
func (r *Root) overviewActivity(k kit.Ctx, data overviewData, tasks func() overviewTasks, in *kit.Arrivals) {
	// What the computer says of the work, as the picture shows it: a computer that has no picture says an empty scene.
	pictured := ui.NewMemoFunc(func() scene.Picture {
		shown, _ := data.scene().Value()
		return shown.Picture()
	}, func(a, b scene.Picture) bool { return reflect.DeepEqual(a, b) })
	shown := func() activityShown {
		_, loaded := data.scene().Value()
		return activityShown{pictured: loaded && pictured.Get().Family != scene.FamilyNone, active: len(tasks().active) > 0}
	}
	ui.DynamicOn(shown, func(shown activityShown) {
		switch {
		case !shown.pictured && shown.active:
			ui.Column().Key("activity").Children(func() {
				r.tasksHeader(k, in, msg("overviewActivity"))
				in.Rise(k, r.atWork(k, tasks))
			})
		case shown.pictured:
			ui.Column().Key("activity").Children(func() {
				r.activityHeader(k, in)
				r.activity(k, in, pictured.Get)
				if shown.active {
					in.Rise(k, r.atWork(k, tasks).Style(s.Margin(12, 0, 0, 0)))
				}
			})
		}
	})
}

// atWork is the list of the tasks that run and the first of those that wait, with
// how many more wait (core.AtWork).
func (r *Root) atWork(k kit.Ctx, tasks func() overviewTasks) ui.Element {
	return r.taskRowsAndMore(k, func() []int { return tasks().listed }, func() int { return tasks().more },
		func() map[int]int { return tasks().places })
}

// overviewTasks is a group of the overview that lists tasks, as the list of tasks
// does, with the button that shows all of them.
func (r *Root) overviewTasks(k kit.Ctx, in *kit.Arrivals, id string, title func() string, ids func() []int) {
	ui.Column().Key(id).Children(func() {
		r.tasksHeader(k, in, title)
		in.Rise(k, r.taskRowsAndMore(k, ids, func() int { return 0 }, func() map[int]int { return nil }))
	})
}

// tasksHeader is the title of a group of tasks, with the button that shows all of
// them.
func (r *Root) tasksHeader(k kit.Ctx, in *kit.Arrivals, title func() string) {
	in.Rise(k, kit.GroupHeader(k, title, func() { r.allTasksButton(k) }).Style(s.Align(s.Center)))
}

// allTasksButton is the button that shows all tasks.
func (r *Root) allTasksButton(k kit.Ctx) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{ID: "allTasks", Kind: kit.TextButton, Label: tr("tasksAll"), OnClick: r.openTasks}
	})
}

// The states of what is in use on the overview.
const (
	inUseFailed = iota
	inUseLoading
	inUseBroken
	inUseMap
	inUseLists
)

// overviewInUse is what is in use, as the map of the environment or as lists,
// which the header chooses between: the global version of each SDK, which opens the
// SDK, and then each project with the versions that its .vfox.toml puts in effect,
// which opens the project. Where there is nothing to draw, the lists are shown
// without the choice.
func (r *Root) overviewInUse(k kit.Ctx, data overviewData, in *kit.Arrivals) {
	cs := k.Colors()
	// A map of nothing says less than the list, which says that nothing is in use.
	drawable := func() bool {
		pictured, drawn := data.scene().Value()
		return drawn && len(pictured.Map.Links) > 0
	}
	view := func() string {
		if drawable() && !r.prefersList() {
			return viewMap
		}
		return viewList
	}
	state := func() int {
		inventory := data.inventory()
		value, loaded := inventory.Value()
		_, drawn := data.scene().Value()
		// The map that the person chose comes with the pictures: no list shows in its
		// place while they are read.
		waiting := !drawn && data.scene().Err() == nil && !r.prefersList()
		switch {
		case !loaded && inventory.Err() != nil:
			return inUseFailed
		case !loaded:
			return inUseLoading
		case value.Installed.Error != "":
			return inUseBroken
		case waiting:
			return inUseLoading
		case view() == viewMap:
			return inUseMap
		}
		return inUseLists
	}
	ui.Column().Key("inUse").Style(s.Gap(8)).Children(func() {
		in.Rise(k, kit.GroupHeader(k, msg("overviewInUse"), func() {
			ui.Show(drawable, func() { r.viewChoice(k, view) })
		}))
		// What is in use comes in on its turn, and the view that the choice picks rises into its place as the one that was there goes.
		in.Block(k, func() {
			switchView(k, state, func(state int) {
				switch state {
				case inUseFailed:
					kit.Label(k, func() string { return noticeText(app.KindOf(data.inventory().Err())) }, kit.Type(kit.BodyMedium), cs.Error).
						Style(s.Margin(0, 16))
				case inUseLoading:
					kit.Label(k, msg("loading"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).Style(s.Margin(0, 16))
				case inUseBroken:
					kit.Label(k, func() string {
						value, _ := data.inventory().Value()
						return value.Installed.Error
					}, kit.Type(kit.BodyMedium), cs.Error).Style(s.Margin(0, 16))
				case inUseMap:
					r.mapCard(k, func() scene.Map {
						pictured, _ := data.scene().Value()
						return pictured.Map
					})
				default:
					r.inUseLists(k, data)
				}
			})
		})
	})
}

// inUseLists are the lists of what is in use: the global versions, and the projects
// whose .vfox.toml puts versions in effect.
func (r *Root) inUseLists(k kit.Ctx, data overviewData) {
	cs := k.Colors()
	global := func() []kit.ListItemSpec {
		value, _ := data.inventory().Value()
		var global []kit.ListItemSpec
		for _, sdk := range value.Installed.Value {
			if sdk.HasCurrent {
				global = append(global, r.inUseSdk(k, sdk))
			}
		}
		return global
	}
	used := func() []kit.ListItemSpec {
		projects, _ := data.projects().Value()
		var used []kit.ListItemSpec
		for _, project := range projects.Projects {
			if asksForTools(project) {
				used = append(used, r.inUseProject(k, project))
			}
		}
		return used
	}
	ui.Show(func() bool { return len(global()) == 0 }, func() {
		kit.Label(k, msg("homeActiveEmpty"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).Style(s.Margin(0, 16))
	}, func() {
		kit.ListGroup(k, global)
	})
	ui.Show(func() bool { return len(used()) > 0 }, func() {
		kit.ListGroup(k, used)
	})
}

// inUseSdk is the item of the global version of an SDK, which opens the SDK.
func (r *Root) inUseSdk(k kit.Ctx, sdk remote.InstalledSdk) kit.ListItemSpec {
	name := sdk.Name
	return kit.ListItemSpec{
		ID:       "sdk/" + name,
		Name:     name,
		Leading:  func(func() kit.Color) { sdkAvatar(k, name, 40) },
		Title:    name,
		Subtitle: sdk.Current,
		Trailing: func() { kit.Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
		OnClick:  func() { r.app.Push(app.Page{Kind: app.PageSDK, Name: name}) },
	}
}

// inUseProject is the item of the versions that a project uses, which opens the
// project.
func (r *Root) inUseProject(k kit.Ctx, project remote.Project) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID:       "project/" + project.Path,
		Name:     project.Name,
		Leading:  func(func() kit.Color) { projectBadge(k, project.Name, 40) },
		Title:    project.Name,
		Subtitle: toolsInUse(project),
		Trailing: func() { kit.Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0) },
		OnClick:  r.openProject(project.Path),
	}
}

// toolsInUse names the versions that a project asks for, as vfox answers it: the
// versions that are missing first, marked with a cross, then those in effect; with
// many, the first of them and how many more.
func toolsInUse(project remote.Project) string {
	var missing, there []string
	for _, tool := range project.Tools {
		if tool.Missing() {
			missing = append(missing, unbroken(tool.Sdk, tool.Required, "✕"))
		} else {
			there = append(there, unbroken(tool.Sdk, tool.Current))
		}
	}
	// A line breaks after a dot between two tools, and not before it.
	return summary(append(missing, there...), "\u00a0· ")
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
		text += "\u00a0+" + strconv.Itoa(more)
	}
	return text
}

// unbroken joins words with spaces at which a line does not break, so that a version
// stays on the line of its plugin.
func unbroken(words ...string) string {
	return strings.Join(words, " ")
}
