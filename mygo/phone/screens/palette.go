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

// The command palette of the phone (docs/en/dev/ui-spec.md#phone-app): the one of the desktop application and of the web
// interface, which finds the pages, the installed SDKs and their versions, the projects and the plugins of the registry, and
// reads the words that ask for an action, such as "use go", "install java 21" or "add zig". It opens from the search button
// in the header of each tab, and from Ctrl+K on a keyboard that is attached. The matching is the desktop's (package
// palette); the entries are of the computer that the phone shows, and an action is the task that the computer runs.

import (
	"slices"
	"strings"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/palette"
)

// How many entries of a group the palette lists, and how many of the things that the words name it answers with.
const (
	paletteSdks     = 8
	paletteProjects = 6
	palettePlugins  = 6
	paletteMatches  = 3
	paletteVersions = 5
)

// paletteMods and paletteKeyCode are the keys that open the palette, which are those of the desktop.
var (
	paletteMods    = mui.Cmd
	paletteKeyCode = mui.KeyK
)

// paletteCommand is an entry of the palette with how it looks and what it does.
type paletteCommand struct {
	palette.Entry
	icon, avatar string
	run          func()
}

// paletteList is the entries of the palette, in the order that they are found in.
type paletteList struct{ list []paletteCommand }

// add lists an entry, unless one with its ID is listed: what the words ask for is listed once.
func (l *paletteList) add(entry paletteCommand) {
	if !slices.ContainsFunc(l.list, func(each paletteCommand) bool { return each.ID == entry.ID }) {
		l.list = append(l.list, entry)
	}
}

// paletteShows reports whether the palette can open: a phone that shows the tabs, or a page above them, has a computer to
// search; the pairing screen has none.
func (r *Root) paletteShows() bool { return r.app.Screen() == app.ScreenTabs }

// OpenPalette opens the command palette over the screen, which closes as the page under it or the environment is left.
func (r *Root) OpenPalette() {
	if !r.paletteShows() {
		return
	}
	// Ctrl+K opens and closes the palette, as on the desktop: the dialog takes the key too, so this runs only while none is
	// open (a dialog holds the keys of the window).
	environment := r.place.Peek().Environment
	r.env.ShowPalette(kit.PaletteSpec{
		Left: func() bool {
			return r.place.Get().Environment != environment || r.screen.Get() != app.ScreenTabs
		},
		Title: msg("paletteTitle"), Hint: msg("paletteHint"), Keys: msg("phonePaletteKeys"),
		Rows:  func(query string) []kit.PaletteRow { return r.paletteRows(query) },
		Empty: func(query string) string { return tr("paletteNothing", "query", query) },
		Mods:  paletteMods, Key: paletteKeyCode,
	})
}

// paletteButton is the button of a header that opens the palette.
func (r *Root) paletteButton(k kit.Ctx) {
	kit.IconButton(k, func() kit.IconButtonSpec {
		return kit.IconButtonSpec{ID: "palette", Icon: "search", Tooltip: tr("paletteOpen"), OnClick: r.OpenPalette}
	})
}

// paletteRows are the rows of the palette that answer query. They follow what they read: the tasks, which change what the
// computer has installed, the place, and the status of the connection.
func (r *Root) paletteRows(query string) []kit.PaletteRow {
	r.status.Get()
	r.tasks.Get()
	place := r.place.Get()
	entries := r.paletteEntries(place, query)
	byID := make(map[string]paletteCommand, len(entries))
	listed := make([]palette.Entry, len(entries))
	for i, entry := range entries {
		byID[entry.ID] = entry
		listed[i] = entry.Entry
	}
	limits := map[palette.Group]int{palette.GroupSdks: paletteSdks, palette.GroupProjects: paletteProjects, palette.GroupPlugins: palettePlugins}
	headings := map[palette.Group]string{
		palette.GroupCommands: tr("paletteGroupCommands"), palette.GroupSdks: tr("paletteGroupSdks"),
		palette.GroupProjects: tr("paletteGroupProjects"), palette.GroupPlugins: tr("paletteGroupPlugins"),
	}
	var rows []kit.PaletteRow
	last := palette.GroupAsked
	for _, entry := range palette.Filter(query, listed, limits) {
		found := byID[entry.ID]
		heading := ""
		if entry.Group != last {
			heading, last = headings[entry.Group], entry.Group
		}
		rows = append(rows, kit.PaletteRow{
			ID: entry.ID, Heading: heading, Title: entry.Title, Subtitle: entry.Subtitle, Icon: found.icon, Avatar: found.avatar,
			Run: found.run,
		})
	}
	return rows
}

// paletteEntries are all the entries of the palette, which those that answer the query are taken from: what its words ask for,
// the commands, the installed SDKs, the projects and the plugins of the registry that are not installed.
func (r *Root) paletteEntries(place app.Place, query string) []paletteCommand {
	var entries paletteList
	inventory, _ := r.service.Inventory().Value()
	projects, _ := r.service.Projects().Value()
	readOnly := environmentsOf(r.service.Environments(), place.Environment, r.service.Inventory()).outdated()
	ready := inventory.Vfox.Availability == remote.AvailabilityReady
	installed := inventory.Installed.Value
	var plugins []remote.AvailablePlugin
	for _, plugin := range inventory.Registry.Value {
		if !slices.ContainsFunc(installed, func(sdk remote.InstalledSdk) bool { return sdk.Name == plugin.Name }) {
			plugins = append(plugins, plugin)
		}
	}
	r.askedEntries(&entries, palette.Parse(query), installed, plugins, projects.Projects, readOnly)
	r.commandEntries(&entries, ready, readOnly, len(installed) > 0)
	for _, sdk := range installed {
		entries.add(r.openSdkEntry(sdk, palette.GroupSdks))
	}
	// A version is switched to once the query names it or its plugin.
	if strings.TrimSpace(query) != "" && !readOnly {
		for _, sdk := range installed {
			for _, version := range sdk.Versions {
				if sdk.HasCurrent && version == sdk.Current {
					continue
				}
				entries.add(r.useEntry(sdk.Name, version, palette.GroupSdks))
			}
		}
	}
	for _, project := range projects.Projects {
		entries.add(r.openProjectEntry(project, palette.GroupProjects))
	}
	if strings.TrimSpace(query) != "" && !readOnly {
		for _, plugin := range plugins {
			entries.add(r.addPluginEntry(plugin, palette.GroupPlugins))
		}
	}
	return entries.list
}

// sdkWords are the words that find the entries of a plugin: its name, and the names that people give it besides.
func sdkWords(name string) []string {
	words := []string{name}
	for _, short := range []string{"node", "go", "py", "jdk", "js"} {
		if slices.Contains(palette.MatchNames(short, []string{name}), name) {
			words = append(words, short)
		}
	}
	return words
}

// openSdkEntry opens the page of an installed SDK.
func (r *Root) openSdkEntry(sdk remote.InstalledSdk, group palette.Group) paletteCommand {
	name := sdk.Name
	subtitle := tr("sdksNoCurrent")
	if sdk.HasCurrent {
		subtitle = tr("sdksCurrent", "version", sdk.Current)
	}
	return paletteCommand{
		Entry:  palette.Entry{ID: "open-sdk:" + name, Group: group, Title: tr("paletteOpenItem", "name", name), Subtitle: subtitle, Words: sdkWords(name)},
		avatar: name, run: func() { r.app.Push(app.Page{Kind: app.PageSDK, Name: name}) },
	}
}

// useEntry makes version of the plugin the global one.
func (r *Root) useEntry(name, version string, group palette.Group) paletteCommand {
	return paletteCommand{
		Entry:  palette.Entry{ID: "use:" + name + "@" + version, Group: group, Title: tr("paletteUse", "name", name, "version", version), Words: append(sdkWords(name), version)},
		avatar: name,
		run: func() {
			r.runTask(remote.TaskRequest{Operation: remote.RequestUse, Sdk: name, Version: version, Scope: remote.ScopeGlobal})
		},
	}
}

// openProjectEntry opens the page of the project.
func (r *Root) openProjectEntry(project remote.Project, group palette.Group) paletteCommand {
	path := project.Path
	return paletteCommand{
		Entry: palette.Entry{ID: "open-project:" + path, Group: group, Title: tr("paletteOpenItem", "name", project.Name), Subtitle: path, Words: []string{project.Name, path}},
		icon:  "projects", run: r.openProject(path),
	}
}

// addPluginEntry adds the plugin of the registry.
func (r *Root) addPluginEntry(plugin remote.AvailablePlugin, group palette.Group) paletteCommand {
	name := plugin.Name
	return paletteCommand{
		Entry:  palette.Entry{ID: "add:" + name, Group: group, Title: tr("paletteAddPlugin", "name", name), Words: sdkWords(name)},
		avatar: name, run: func() { r.runTask(remote.TaskRequest{Operation: remote.RequestAdd, Source: name}) },
	}
}

// paletteGo is a page that the palette goes to, with the message of its name and its icon.
type paletteGo struct {
	id, key, icon string
	run           func(r *Root)
}

// paletteGoes are the pages that the palette goes to, in the order that it lists them in: the four tabs, and the pages above
// them that the desktop lists as destinations.
var paletteGoes = []paletteGo{
	{"overview", "navOverview", "overview", func(r *Root) { r.app.SelectTab(app.TabOverview) }},
	{"projects", "navProjects", "projects", func(r *Root) { r.app.SelectTab(app.TabProjects) }},
	{"toolchain", "navToolchain", "toolchain", func(r *Root) { r.app.SelectTab(app.TabToolchain) }},
	{"settings", "navSettings", "settings", func(r *Root) { r.app.SelectTab(app.TabSettings) }},
	{"tasks", "navTasks", "tasks", func(r *Root) { r.app.Push(app.Page{Kind: app.PageTasks}) }},
	{"notices", "noticesTitle", "notices", func(r *Root) { r.app.Push(app.Page{Kind: app.PageNotices}) }},
}

// goEntry goes to a page, which its name finds in the language of the screens and in English.
func (r *Root) goEntry(page paletteGo, group palette.Group) paletteCommand {
	name := tr(page.key)
	other := englishOf(page.key)
	return paletteCommand{
		Entry: palette.Entry{ID: "go:" + page.id, Group: group, Title: tr("paletteGoTo", "page", name), Words: []string{name, other}},
		icon:  page.icon, run: func() { page.run(r) },
	}
}

// commandEntries are the commands of the pages: where to go, and what to do there.
func (r *Root) commandEntries(entries *paletteList, ready, readOnly, hasSdks bool) {
	add := func(id, key, icon string, run func()) {
		entries.add(paletteCommand{
			Entry: palette.Entry{ID: id, Group: palette.GroupCommands, Title: tr(key), Words: []string{englishOf(key)}},
			icon:  icon, run: run,
		})
	}
	for _, page := range paletteGoes {
		entries.add(r.goEntry(page, palette.GroupCommands))
	}
	if ready {
		add("health", "doctorCheck", "health", func() {
			r.app.SelectTab(app.TabOverview)
			r.service.RefreshDoctor()
		})
	}
	add("refresh", "actionRefresh", "refresh", r.service.Refresh)
	if !readOnly && hasSdks {
		add("update-all", "pluginsUpdateAll", "update", func() { r.runTask(remote.TaskRequest{Operation: remote.RequestUpdate}) })
	}
	if finishedTasks(r.tasks.Get().Tasks) > 0 {
		add("clear-tasks", "tasksClearFinished", "succeeded", r.taskClearFinished)
	}
	if snapshot, _ := r.service.Notices().Value(); snapshot.Unread > 0 {
		add("mark-all-read", "noticesMarkAllRead", "markAllRead", func() { r.markNotices(r.service.Place(), true, nil, true) })
	}
	if list, _ := r.service.Environments().Value(); len(list.Environments) > 1 || r.place.Get().Environment != remote.LocalEnvironment {
		add("switch-environment", "environmentSwitch", "envSwitch", r.openEnvironments)
	}
	if ready {
		add("add-plugin", "navAddPlugin", "add", func() { r.app.Push(app.Page{Kind: app.PagePlugins}) })
		if !readOnly {
			add("add-from-source", "pluginsAddCustom", "plugins", func() { r.pluginsOpenAdd(r.env) })
		}
		add("plan", "planTitle", "plan", func() { r.openPlan(nil) })
		add("add-project", "projectsAdd", "addProject", r.openAddProject)
		add("system", "phoneSystemTitle", "detect", r.openSystem)
	}
	add("pair", "phonePair", "qrCode", func() { r.app.Push(app.Page{Kind: app.PagePair}) })
}

// askedEntries are what the words of the query ask for (palette.Parse): a version to use, one to install, a page, a project or
// a plugin to open, or a plugin to add.
func (r *Root) askedEntries(
	entries *paletteList, intent palette.Intent, installed []remote.InstalledSdk, plugins []remote.AvailablePlugin,
	projects []remote.Project, readOnly bool,
) {
	if intent.Subject == "" || intent.Verb == palette.VerbNone && intent.Version == "" {
		return
	}
	var names, added []string
	for _, sdk := range installed {
		names = append(names, sdk.Name)
	}
	for _, plugin := range plugins {
		added = append(added, plugin.Name)
	}
	matches := firstOf(palette.MatchNames(intent.Subject, names), paletteMatches)
	missing := firstOf(palette.MatchNames(intent.Subject, added), paletteMatches)
	open := func(names []string) {
		for _, name := range names {
			if i := slices.IndexFunc(installed, func(sdk remote.InstalledSdk) bool { return sdk.Name == name }); i >= 0 {
				entries.add(r.openSdkEntry(installed[i], palette.GroupAsked))
			}
		}
	}
	// A vfox that is read only switches to nothing and installs nothing: what the words name is opened instead.
	if readOnly && intent.Verb != palette.VerbOpen && intent.Verb != palette.VerbAdd {
		open(matches)
		return
	}
	switch intent.Verb {
	case palette.VerbOpen:
		subject := strings.ToLower(intent.Subject)
		for _, page := range paletteGoes {
			if strings.EqualFold(tr(page.key), intent.Subject) || strings.EqualFold(englishOf(page.key), intent.Subject) {
				entries.add(r.goEntry(page, palette.GroupAsked))
			}
		}
		for _, project := range projects {
			if strings.Contains(strings.ToLower(project.Name), subject) {
				entries.add(r.openProjectEntry(project, palette.GroupAsked))
			}
		}
		open(matches)
		for _, page := range paletteGoes {
			if strings.Contains(strings.ToLower(tr(page.key)), subject) || strings.Contains(strings.ToLower(englishOf(page.key)), subject) {
				entries.add(r.goEntry(page, palette.GroupAsked))
			}
		}
	case palette.VerbAdd:
		if readOnly {
			return
		}
		for _, plugin := range plugins {
			if slices.Contains(missing, plugin.Name) {
				entries.add(r.addPluginEntry(plugin, palette.GroupAsked))
			}
		}
	case palette.VerbNone, palette.VerbUse:
		var uses []paletteCommand
		// named says that an installed version starts with the numbers that were typed, not only that one holds them, and inUse
		// are the plugins whose version in use is one of those.
		named := false
		var inUse []string
		for _, sdk := range installed {
			if !slices.Contains(matches, sdk.Name) {
				continue
			}
			versions, held := palette.MatchVersions(intent.Version, sdk.Versions)
			named = named || !held && len(versions) > 0
			if intent.Version != "" && !held && sdk.HasCurrent && slices.Contains(versions, sdk.Current) {
				inUse = append(inUse, sdk.Name)
			}
			for _, version := range firstOf(versions, paletteVersions) {
				if sdk.HasCurrent && version == sdk.Current {
					continue
				}
				uses = append(uses, r.useEntry(sdk.Name, version, palette.GroupAsked))
			}
		}
		// A version that is named and not installed is looked for among those to download, which goes before the installed
		// versions that only hold what was typed, as 18 does 20.18.1.
		if intent.Version != "" && !named {
			r.installEntries(entries, intent.Version, matches, missing)
		}
		for _, use := range uses {
			entries.add(use)
		}
		// What is named is in use already: there is nothing to switch to, and its plugin shows it.
		if len(uses) == 0 {
			open(inUse)
		}
	case palette.VerbInstall:
		r.installEntries(entries, intent.Version, matches, missing)
	}
}

// installEntries install a version: they open the versions of the plugin to download, searched for the version, and install it
// by its name, as of a plugin that vfox adds with it.
func (r *Root) installEntries(entries *paletteList, version string, matches, missing []string) {
	for _, name := range matches {
		title := tr("paletteVersions", "name", name)
		if version != "" {
			title = tr("paletteInstall", "name", name, "version", version)
		}
		entries.add(paletteCommand{
			Entry:  palette.Entry{ID: "install:" + name + ":" + version, Group: palette.GroupAsked, Title: title},
			avatar: name, run: func() { r.app.Push(app.Page{Kind: app.PageDownload, Name: name, Search: version}) },
		})
	}
	if version == "" {
		return
	}
	for _, name := range append(slices.Clone(matches), missing...) {
		entries.add(paletteCommand{
			Entry: palette.Entry{ID: "install-by-name:" + name + "@" + version, Group: palette.GroupAsked, Title: tr("paletteInstallByName", "name", name, "version", version)},
			icon:  "terminal", run: func() {
				profile, _ := r.service.Profile(name).Value()
				r.availOpenInstallName(r.env, name, profile, version)
			},
		})
	}
}

// englishOf says the message of key in English, whatever the language of the screens: the entries are found by it too.
func englishOf(key string) string { return i18n.TextIn(i18n.English, key) }

// firstOf is the first n of list.
func firstOf[T any](list []T, n int) []T {
	if len(list) > n {
		return list[:n]
	}
	return list
}
