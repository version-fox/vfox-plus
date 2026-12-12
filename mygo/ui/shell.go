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
	"maps"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The window opens with this size in dp, unless the end-to-end tests ask for another.
const defaultWidth, defaultHeight = 1280, 820

// compactWidth is the width in dp below which the navigation moves to the bottom
// (docs/en/dev/ui-spec.md#window-and-navigation).
const compactWidth = 600

// The gaps between elements, on a grid of 4 dp.
const (
	hairline float32 = 2
	gapXS    float32 = 4
	gapS     float32 = 8
	gapM     float32 = 12
	gapL     float32 = 16
	gapXL    float32 = 24
	gapXXL   float32 = 32
)

// destination is a top-level page of the navigation.
type destination int

const (
	destOverview destination = iota
	destProjects
	destToolchain
	destSettings
	// destTasks is the list of the tasks, which the dock and the overview open: no
	// destination of the navigation.
	destTasks
	// destNotices is the page of all the notices of the environment that the pages show, which the overview and the command
	// palette open: no destination of the navigation either, and over the page that it was opened from, as the list of the
	// tasks is.
	destNotices
	// destNone is no page.
	destNone destination = -1
)

// shellState is where the user is: signals of the window, which the views follow and the handlers write.
type shellState struct {
	destination *mui.Signal[destination]
	// environment is the ID of the environment that the pages show, empty for the
	// machine of the application.
	environment *mui.Signal[string]
	// selectedSdk is the plugin whose versions the toolchain shows.
	selectedSdk *mui.Signal[string]
	// registry shows the plugin registry in place of the installed plugins of the
	// toolchain, and system the SDKs of the system.
	registry, system *mui.Signal[bool]
	// selectedProject is the folder of the project that the projects page shows.
	selectedProject *mui.Signal[string]
	// back is where the list of the tasks was opened from.
	back *mui.Signal[destination]
	// noticesFrom is the page that the page of the notices was opened over, which it leads back to as it was, and whose
	// destination stays selected in the navigation.
	noticesFrom *mui.Signal[pagePlace]
	// origin is the page that the one on show was opened from, such as the overview that a project was opened from, which
	// the way back leads to; destNone where the navigation opened it.
	origin *mui.Signal[destination]
	// seenFailures are the failed tasks that were seen, by ID, in the list of the
	// tasks or by dismissing the dock: other failures are news. Tasks of other
	// environments can fail after ones with greater IDs.
	seenFailures *mui.Signal[map[int]bool]
}

// pagePlace is a page that another one is opened over: its destination, and the way back from it.
type pagePlace struct{ destination, origin destination }

// newShellState is where a window that opens starts: the overview of the machine of the application.
func newShellState() shellState {
	return shellState{
		destination: mui.NewSignal(destOverview), environment: mui.NewSignal(""), selectedSdk: mui.NewSignal(""),
		registry: mui.NewSignal(false), system: mui.NewSignal(false), selectedProject: mui.NewSignal(""),
		back: mui.NewSignal(destOverview), noticesFrom: mui.NewSignal(pagePlace{destOverview, destNone}), origin: mui.NewSignal(destNone),
		seenFailures: mui.NewSignalFunc[map[int]bool](nil, maps.Equal),
	}
}

// navigate opens a page of the navigation, or the list of the tasks, from nowhere: the way back leads nowhere else. The
// page of the notices opens over the page that is shown, which it leads back to.
func (a *App) navigate(d destination) {
	if d == destNotices {
		a.showNotices()
		return
	}
	a.shell.origin.Set(destNone)
	if d == destTasks {
		a.showTasks()
		return
	}
	sh := a.shell
	if sh.destination.Peek() != d || (sh.registry.Peek() || sh.system.Peek()) && d == destToolchain {
		sh.destination.Set(d)
		sh.registry.Set(false)
		sh.system.Set(false)
	}
}

// showSdk opens the toolchain with the plugin selected, or without any.
func (a *App) showSdk(name string) {
	sh := a.shell
	a.keepOrigin(destToolchain)
	sh.destination.Set(destToolchain)
	sh.selectedSdk.Set(name)
	sh.registry.Set(false)
	sh.system.Set(false)
	// Choosing a plugin shows its versions, also when the ones to download were open.
	if d := a.pages.detail; d != nil && d.name == name {
		d.browsing.Set(false)
	}
}

// showRegistry opens the registry of the plugins in the toolchain.
func (a *App) showRegistry() {
	sh := a.shell
	sh.destination.Set(destToolchain)
	sh.registry.Set(true)
	sh.system.Set(false)
}

// showSystem opens the SDKs of the system in the toolchain.
func (a *App) showSystem() {
	sh := a.shell
	a.keepOrigin(destToolchain)
	sh.destination.Set(destToolchain)
	sh.registry.Set(false)
	sh.system.Set(true)
}

// showProject opens the projects with the project in folder selected, or without
// any.
func (a *App) showProject(folder string) {
	a.keepOrigin(destProjects)
	a.shell.destination.Set(destProjects)
	a.shell.selectedProject.Set(folder)
}

// showTasks opens the list of the tasks, to come back from to where it was opened. The snack bars that say how tasks
// ended go: the list says it.
func (a *App) showTasks() {
	a.env.DismissSnackbars(snackTask)
	sh := a.shell
	if current := sh.destination.Peek(); current != destTasks {
		// The page of the notices that was opened over the list keeps the way back of the list.
		if current != destNotices || sh.noticesFrom.Peek().destination != destTasks {
			sh.back.Set(current)
		}
		sh.destination.Set(destTasks)
	}
	a.seeTasks()
}

// showNotices opens the page of all the notices of the environment that the pages show, over the page that is shown, such
// as the overview, whose section opens it, which it leads back to.
func (a *App) showNotices() {
	sh := a.shell
	current := sh.destination.Peek()
	if current == destNotices {
		return
	}
	// The list of the tasks that was opened over the page of the notices keeps what that page was opened over.
	if current != destTasks || sh.back.Peek() != destNotices {
		sh.noticesFrom.Set(pagePlace{current, sh.origin.Peek()})
	}
	sh.origin.Set(destNone)
	sh.destination.Set(destNotices)
}

// leaveNotices goes back from the page of the notices, to the page that it was opened over as that page was.
func (a *App) leaveNotices() {
	sh := a.shell
	from := sh.noticesFrom.Peek()
	sh.origin.Set(from.origin)
	sh.destination.Set(from.destination)
	if from.destination == destTasks {
		a.seeTasks()
	}
}

// returnTo goes back to the page of destination d, which the one that is shown was opened from: the page of the notices as
// it was, over the page that it was opened over.
func (a *App) returnTo(d destination) {
	if d == destNotices {
		a.shell.origin.Set(destNone)
		a.shell.destination.Set(destNotices)
		return
	}
	a.navigate(d)
}

// pageKey tells pages apart: the shell makes a page anew for another key.
type pageKey struct {
	destination destination
	unavailable bool
	// environment is that of the pages that are of one.
	environment string
	// registry shows the registry of the plugins in the toolchain, and system the
	// SDKs of the system.
	registry, system bool
}

// page is the key of the page that the window shows, which a binding follows.
func (a *App) page() pageKey {
	current := a.shell.destination.Get()
	key := pageKey{destination: current}
	// The tasks are those of every environment; the other pages are of the one that is shown.
	if current == destTasks {
		return key
	}
	model := a.shownModel()
	key.environment = model.ID()
	if current != destSettings {
		key.unavailable = !a.mirror.env(model).vfox.Get().Availability.Usable()
	}
	if current == destToolchain {
		key.registry, key.system = a.shell.registry.Get(), a.shell.system.Get()
	}
	return key
}

// shownModel is the model of the environment that the pages show, which a binding follows.
func (a *App) shownModel() *state.EnvModel {
	if model, ok := a.workspace.Model(a.shell.environment.Get()); ok && a.shell.environment.Peek() != "" {
		return model
	}
	return a.workspace.Local
}

// followShell does what the pages that show need of the state: the model of an environment starts without probing vfox,
// and the first page that needs vfox probes it, off the main thread; Settings opens without it, and probes for its version
// and the section of its configuration. The list of the tasks sees what fails while it is open.
func (a *App) followShell() {
	type probe struct {
		model *state.EnvModel
		ask   bool
	}
	mui.Watch(func() probe {
		current := a.shell.destination.Get()
		model := a.shownModel()
		availability := a.mirror.env(model).vfox.Get().Availability
		return probe{model: model, ask: current != destTasks && availability == state.VfoxUnknown}
	}, func(p, _ probe) {
		if p.ask {
			go p.model.Vfox.EnsureChecked()
		}
	})
	failures := a.mirror.tasks.SelectFunc(func(tasks *[]taskView) []int {
		var failed []int
		for _, task := range *tasks {
			if task.Status == state.TaskFailed {
				failed = append(failed, task.ID)
			}
		}
		return failed
	}, sameInts)
	mui.WatchFunc(func() []int {
		failed := failures.Get()
		if a.shell.destination.Get() != destTasks {
			return nil
		}
		return failed
	}, func(failed, _ []int) {
		if len(failed) > 0 {
			a.seeTasks()
		}
	}, sameInts)
}

// sameInts reports whether two lists of numbers are the same.
func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// railWidth is the width in dp of the navigation rail once it has settled, which a binding follows.
func (a *App) railWidth() float32 {
	if a.env.Compact.Get() {
		return 0
	}
	if a.mirror.settings.Get().RailExpanded {
		return 240
	}
	return 96
}

// windowWidth is the width in dp of the window, which a binding follows.
func (a *App) windowWidth() float32 { return a.size.Get().Width }

// pageWidth is the width in dp that a page is laid out in: the window without the navigation rail and the space around
// the page. A binding follows it.
func (a *App) pageWidth() float32 {
	width := a.windowWidth()
	if a.env.Compact.Get() {
		return width
	}
	return width - a.railWidth() - gapL
}

// layoutShell makes the navigation and the page.
func (a *App) layoutShell(k kit.Ctx) {
	destinations := func() []kit.NavDestination {
		list := []kit.NavDestination{
			a.overviewDestination(),
			{Icon: "projects", Label: a.T("navProjects")},
			{Icon: "toolchain", Label: a.T("navToolchain")},
			{Icon: "settings", Label: a.T("navSettings")},
		}
		// Each says the keys that open it.
		for i := range list {
			list[i].Mods, list[i].Key = mui.Cmd, mui.Key1+mui.Key(i)
			list[i].Tooltip = a.T("navShortcut", "label", list[i].Label, "keys", keysText(mui.Cmd, mui.Key1+mui.Key(i)))
		}
		return list
	}
	onSelect := func(index int) { a.navigate(destination(index)) }
	selected := func() int {
		// The list of the tasks and the page of the notices are over the page that they were opened from, which stays
		// selected.
		current := a.shell.destination.Get()
		switch current {
		case destTasks:
			if current = a.shell.back.Get(); current == destNotices {
				current = a.shell.noticesFrom.Get().destination
			}
		case destNotices:
			if current = a.shell.noticesFrom.Get().destination; current == destTasks {
				current = a.shell.back.Get()
			}
		}
		return int(current)
	}
	page := func() {
		kit.SwitchView(k, kit.FadeThrough, nil, a.page, func(key pageKey) { a.pageView(k, key) }).Style(s.Grow(1), s.Shrink(1))
	}
	a.keys(k)
	// A window that crosses the width of the compact layout is laid out anew: the navigation goes to the other side.
	mui.DynamicOn(a.env.Compact.Get, func(compact bool) {
		if compact {
			mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				kit.Collapsible(k, "environments", func() bool {
					return a.shell.destination.Get() != destTasks && a.environmentsShown()
				}, func() { a.environmentStrip(k) })
				page()
				a.taskDock(k, gapS)
				kit.NavBar(k, func() kit.NavBarSpec {
					return kit.NavBarSpec{ID: "bar", Destinations: destinations(), Selected: selected(), OnSelect: onSelect}
				})
			})
			return
		}
		mui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			kit.NavRail(k, func() kit.NavRailSpec {
				rail := kit.NavRailSpec{
					ID: "rail", Destinations: destinations(), Selected: selected(), OnSelect: onSelect,
					Expanded: a.mirror.settings.Get().RailExpanded,
					OnExpandedChange: func(expanded bool) {
						a.updateSettings(func(s *settings.AppSettings) { s.RailExpanded = expanded })
					},
					ExpandTooltip: a.T("navExpand"), CollapseTooltip: a.T("navCollapse"),
					FABIcon: "search", FABLabel: a.T("paletteOpen"), FABTooltip: a.T("navShortcut", "label", a.T("paletteOpen"), "keys", keysText(paletteMods, paletteKey)),
					FABMods: paletteMods, FABKey: paletteKey, OnFAB: a.openPalette,
				}
				if a.environmentsShown() {
					rail.Switcher = a.environmentSwitcher()
				}
				return rail
			})
			mui.Column().Style(s.Grow(1), s.Shrink(1), s.Padding(gapL, gapL, gapL, 0)).Children(func() {
				page()
				a.taskDock(k, 0)
			})
		})
	})
}

// pageView makes the page of key, under the banner that says that vfox is only read where it is.
func (a *App) pageView(k kit.Ctx, key pageKey) {
	body := func() {
		if key.unavailable {
			a.unavailablePage(k)
			return
		}
		switch key.destination {
		case destOverview:
			a.overviewPage(k)
		case destProjects:
			a.projectsPage(k)
		case destToolchain:
			switch {
			case key.registry:
				a.pluginsPage(k)
			case key.system:
				a.systemPage(k)
			default:
				a.toolchainPage(k)
			}
		case destTasks:
			a.tasksPage(k)
		case destNotices:
			a.noticesPage(k)
		default:
			a.settingsPage(k)
		}
	}
	if key.destination == destTasks {
		body()
		return
	}
	model := a.model()
	vfox := a.mirror.env(model).vfox.Select(func(v *vfoxView) bool { return v.Availability == state.VfoxOutdated })
	mui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(gapS)).Children(func() {
		mui.Show(vfox, func() {
			// A narrow window has no rail beside the pages, whose margins the banner takes.
			a.readOnlyBanner(k).Style(s.Margin(func() s.Edges {
				if a.env.Compact.Get() {
					return s.Pad(gapS, gapL, 0, gapL)
				}
				return s.Pad(0)
			}))
		})
		mui.Column().Style(s.Grow(1), s.Shrink(1)).Children(body)
	})
}

// headerAndBody puts a header above a body that takes the rest of the space, for
// pages that show a message instead of their content.
func headerAndBody(header, body func()) {
	header()
	mui.Column().Style(s.Grow(1), s.Shrink(1)).Children(body)
}
