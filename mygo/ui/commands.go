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

// The command palette (docs/en/dev/ui-spec.md#keyboard): the commands of the pages, the installed SDKs, the projects and
// the plugins of the registry, and what words such as "use go" or "install java 21" ask for (package palette), in the
// environment that the pages show.

package ui

import (
	"context"
	"slices"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/state"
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

// command is an entry of the palette with how it looks and what it does.
type command struct {
	palette.Entry
	icon, avatar string
	run          func()
}

// commands are the entries of the palette, in the order that they are found in.
type commands struct{ list []command }

// add lists an entry, unless one with its ID is listed: what the words ask for is listed once.
func (c *commands) add(entry command) {
	if !slices.ContainsFunc(c.list, func(each command) bool { return each.ID == entry.ID }) {
		c.list = append(c.list, entry)
	}
}

// openPalette opens the command palette over the pages of the environment that they show.
func (a *App) openPalette() {
	model := a.model()
	if model.Vfox.Availability().Usable() {
		// The plugins that can be added are looked for among those of the registry.
		model.Registry.EnsureLoaded()
	}
	english := i18n.NewLocalizations(i18n.English, a.english, a.english)
	// The entries are of the page and the environment that it opens over: it closes as either is left. That vfox of the
	// page is found, or lost, leaves neither: the entries follow it.
	place := func() pageKey {
		key := a.page()
		key.unavailable = false
		return key
	}
	page, environment := place(), a.shell.environment.Peek()
	a.env.ShowPalette(kit.PaletteSpec{
		Left:  func() bool { return place() != page || a.shell.environment.Get() != environment },
		Title: a.says("paletteTitle"), Hint: a.says("paletteHint"), Keys: a.says("paletteKeys"),
		Rows:  func(query string) []kit.PaletteRow { return a.paletteRows(model, english, query) },
		Empty: func(query string) string { return a.T("paletteNothing", "query", query) },
		Mods:  paletteMods, Key: paletteKey,
	})
}

// paletteRows are the rows of the palette that answer query, which a binding follows.
func (a *App) paletteRows(model *state.EnvModel, english *i18n.Localizations, query string) []kit.PaletteRow {
	entries := a.paletteEntries(model, english, query)
	byID := make(map[string]command, len(entries))
	listed := make([]palette.Entry, len(entries))
	for i, entry := range entries {
		byID[entry.ID] = entry
		listed[i] = entry.Entry
	}
	limits := map[palette.Group]int{palette.GroupSdks: paletteSdks, palette.GroupProjects: paletteProjects, palette.GroupPlugins: palettePlugins}
	headings := map[palette.Group]string{
		palette.GroupCommands: a.T("paletteGroupCommands"), palette.GroupSdks: a.T("paletteGroupSdks"),
		palette.GroupProjects: a.T("paletteGroupProjects"), palette.GroupPlugins: a.T("paletteGroupPlugins"),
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

// paletteEntries are all the entries of the palette, which those that answer the query are taken from: what its words ask
// for, the commands, the installed SDKs, the projects and the plugins of the registry.
func (a *App) paletteEntries(model *state.EnvModel, english *i18n.Localizations, query string) []command {
	var entries commands
	em := a.mirror.env(model)
	readOnly := a.readOnly(model)
	ready := em.vfox.Get().Availability == state.VfoxReady
	installed := em.installed.Get().Value
	projects := model.Projects.List()
	em.projects.Get()
	var plugins []core.AvailablePlugin
	for _, plugin := range em.registry.Get().Value {
		if !slices.ContainsFunc(installed, func(sdk core.InstalledSdk) bool { return sdk.Name == plugin.Name }) {
			plugins = append(plugins, plugin)
		}
	}
	a.askedEntries(&entries, model, english, palette.Parse(query), installed, plugins, projects, readOnly)
	a.commandEntries(&entries, model, english, ready, readOnly, len(installed) > 0)
	for _, sdk := range installed {
		name := sdk.Name
		subtitle := a.T("sdksNoCurrent")
		if sdk.HasCurrent {
			subtitle = a.T("sdksCurrent", "version", sdk.Current)
		}
		entries.add(command{
			Entry:  palette.Entry{ID: "open-sdk:" + name, Group: palette.GroupSdks, Title: a.T("paletteOpenItem", "name", name), Subtitle: subtitle, Words: sdkWords(name)},
			avatar: name, run: func() { a.showSdk(name) },
		})
	}
	// A version is switched to once the query names it or its plugin.
	if strings.TrimSpace(query) != "" && !readOnly {
		for _, sdk := range installed {
			for _, version := range sdk.Versions {
				if sdk.HasCurrent && version == sdk.Current {
					continue
				}
				entries.add(a.useEntry(model, sdk.Name, version, palette.GroupSdks))
			}
		}
	}
	for _, project := range projects {
		entries.add(a.openProjectEntry(project, palette.GroupProjects))
	}
	if strings.TrimSpace(query) != "" && !readOnly {
		for _, plugin := range plugins {
			entries.add(a.addEntry(model, plugin, palette.GroupPlugins))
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

// useEntry makes version of the plugin the global one.
func (a *App) useEntry(model *state.EnvModel, name, version string, group palette.Group) command {
	return command{
		Entry:  palette.Entry{ID: "use:" + name + "@" + version, Group: group, Title: a.T("paletteUse", "name", name, "version", version), Words: append(sdkWords(name), version)},
		avatar: name, run: func() { a.queueIn(model)(model.Cli.Use(name, version, core.UseScopeGlobal, "")) },
	}
}

// openProjectEntry opens the project.
func (a *App) openProjectEntry(project state.ProjectRef, group palette.Group) command {
	path := project.Path
	return command{
		Entry: palette.Entry{ID: "open-project:" + path, Group: group, Title: a.T("paletteOpenItem", "name", project.Name()), Subtitle: path, Words: []string{project.Name(), path}},
		icon:  "projects", run: func() { a.showProject(path) },
	}
}

// addEntry adds the plugin of the registry.
func (a *App) addEntry(model *state.EnvModel, plugin core.AvailablePlugin, group palette.Group) command {
	name := plugin.Name
	return command{
		Entry:  palette.Entry{ID: "add:" + name, Group: group, Title: a.T("paletteAddPlugin", "name", name), Subtitle: sourceOf(plugin.Homepage), Words: sdkWords(name)},
		avatar: name, run: func() { a.queueIn(model)(model.Cli.AddPlugin(name, "", "")) },
	}
}

// askedEntries are what the words of the query ask for (palette.Parse): a version to use, one to install, a page, a
// project or a plugin to open, or a plugin to add.
func (a *App) askedEntries(
	entries *commands, model *state.EnvModel, english *i18n.Localizations, intent palette.Intent, installed []core.InstalledSdk,
	plugins []core.AvailablePlugin, projects []state.ProjectRef, readOnly bool,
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
	matches := first(palette.MatchNames(intent.Subject, names), paletteMatches)
	missing := first(palette.MatchNames(intent.Subject, added), paletteMatches)
	open := func(names []string) {
		for _, name := range names {
			subtitle := ""
			if i := slices.IndexFunc(installed, func(sdk core.InstalledSdk) bool { return sdk.Name == name }); i >= 0 && installed[i].HasCurrent {
				subtitle = a.T("sdksCurrent", "version", installed[i].Current)
			}
			entries.add(command{
				Entry:  palette.Entry{ID: "open-sdk:" + name, Group: palette.GroupAsked, Title: a.T("paletteOpenItem", "name", name), Subtitle: subtitle},
				avatar: name, run: func() { a.showSdk(name) },
			})
		}
	}
	// A vfox that is read only switches to nothing and installs nothing: what the words name is opened instead.
	if readOnly && intent.Verb != palette.VerbOpen && intent.Verb != palette.VerbAdd {
		open(matches)
		return
	}
	switch intent.Verb {
	case palette.VerbOpen:
		// A page that is named in full goes before the projects and the plugins that the words name, and one that they only
		// start after them.
		pages, full := a.pagesNamed(english, intent.Subject)
		if full {
			for _, page := range pages {
				entries.add(page)
			}
		}
		for _, project := range projects {
			if strings.Contains(strings.ToLower(project.Name()), strings.ToLower(intent.Subject)) {
				entries.add(a.openProjectEntry(project, palette.GroupAsked))
			}
		}
		open(matches)
		for _, page := range pages {
			entries.add(page)
		}
	case palette.VerbAdd:
		if !readOnly {
			for _, plugin := range plugins {
				if slices.Contains(missing, plugin.Name) {
					entries.add(a.addEntry(model, plugin, palette.GroupAsked))
				}
			}
		}
	case palette.VerbNone, palette.VerbUse:
		var uses []command
		// named says that an installed version starts with the numbers that were typed, not only that one holds them, and
		// inUse are the plugins whose version in use is one of those.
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
			for _, version := range first(versions, paletteVersions) {
				if sdk.HasCurrent && version == sdk.Current {
					continue
				}
				uses = append(uses, a.useEntry(model, sdk.Name, version, palette.GroupAsked))
			}
		}
		// A version that is named and not installed is looked for among those to download, which goes before the installed
		// versions that only hold what was typed, as 18 does 20.18.1.
		if intent.Version != "" && !named {
			a.installEntries(entries, model, intent.Version, matches, missing)
		}
		for _, use := range uses {
			entries.add(use)
		}
		// What is named is in use already: there is nothing to switch to, and its plugin shows it.
		if len(uses) == 0 {
			open(inUse)
		}
	case palette.VerbInstall:
		a.installEntries(entries, model, intent.Version, matches, missing)
	}
}

// installEntries install a version: from the list of those to download, which the version filters, and by its name, as
// of a plugin that vfox adds with it.
func (a *App) installEntries(entries *commands, model *state.EnvModel, version string, matches, missing []string) {
	for _, name := range matches {
		title := a.T("paletteVersions", "name", name)
		if version != "" {
			title = a.T("paletteInstall", "name", name, "version", version)
		}
		entries.add(command{
			Entry:  palette.Entry{ID: "install:" + name + ":" + version, Group: palette.GroupAsked, Title: title},
			avatar: name, run: func() { a.showVersions(name, version) },
		})
	}
	if version == "" {
		return
	}
	for _, name := range append(slices.Clone(matches), missing...) {
		entries.add(command{
			Entry: palette.Entry{ID: "install-by-name:" + name + "@" + version, Group: palette.GroupAsked, Title: a.T("paletteInstallByName", "name", name, "version", version)},
			icon:  "terminal", run: func() {
				controller := model.SdkDetail(name)
				known, has := controller.Profile()
				controller.Dispose()
				a.askInstallName(name, known, has, version)
			},
		})
	}
}

// showVersions shows the versions of the plugin to download, filtered by what was typed.
func (a *App) showVersions(name, version string) {
	a.showSdk(name)
	d := a.detailFor(name)
	a.browse(d)
	d.controller.SetQuery(version)
}

// commandEntries are the commands of the pages: where to go, and what to do there.
func (a *App) commandEntries(entries *commands, model *state.EnvModel, english *i18n.Localizations, ready, readOnly, hasSdks bool) {
	add := func(id, key, icon string, run func()) {
		entries.add(command{
			Entry: palette.Entry{ID: id, Group: palette.GroupCommands, Title: a.T(key), Words: []string{english.T(key, nil)}},
			icon:  icon, run: run,
		})
	}
	for _, page := range palettePages {
		entries.add(a.goEntry(english, page, palette.GroupCommands))
	}
	if ready {
		add("health", "doctorCheck", "health", func() {
			a.navigate(destOverview)
			model.Doctor.Load()
		})
	}
	add("refresh", "actionRefresh", "refresh", a.refresh)
	if !readOnly && hasSdks {
		add("update-all", "pluginsUpdateAll", "update", func() { a.run(model.Cli.UpdateAllPlugins(), nil) })
	}
	if slices.ContainsFunc(a.mirror.tasks.Get(), func(task taskView) bool { return !task.Status.IsActive() }) {
		add("clear-tasks", "tasksClearFinished", "succeeded", a.clearTasks)
	}
	if a.mirror.env(model).notices.Get().Snapshot.Unread > 0 {
		add("mark-all-read", "noticesMarkAllRead", "markAllRead", func() { a.markEvery(model) })
	}
	if a.environmentsShown() {
		add("switch-environment", "environmentSwitch", "envSwitch", a.openEnvironments)
	}
	if ready {
		add("add-plugin", "navAddPlugin", "add", a.findPlugins)
		add("add-from-source", "pluginsAddCustom", "plugins", func() {
			a.showRegistry()
			a.openOn(openerSource, a.askCustomPlugin)
		})
		add("system", "systemTitle", "detect", a.showSystem)
		add("migrate", "storageMigrateTitle", "moveVersions", func() { a.moveVersions(model) })
	}
	// The projects are read in vfox: without one that works, there is no page of them.
	if em := a.mirror.env(model); em.vfox.Get().Availability.Usable() {
		add("add-project", "projectsAdd", "addProject", func() {
			a.showProject("")
			a.openOn(openerProject, func() { a.askProject(model) })
		})
	}
}

// palettePage is a page that the palette goes to, with the message of its name and its icon.
type palettePage struct {
	page      destination
	key, icon string
}

// palettePages are the pages that the palette goes to, in the order that it lists them in.
var palettePages = []palettePage{
	{destOverview, "navOverview", "overview"}, {destProjects, "navProjects", "projects"},
	{destToolchain, "navToolchain", "toolchain"}, {destSettings, "navSettings", "settings"},
	{destTasks, "navTasks", "tasks"}, {destNotices, "noticesTitle", "notices"},
}

// goEntry goes to the page, which its name finds in the language of the window and in English.
func (a *App) goEntry(english *i18n.Localizations, page palettePage, group palette.Group) command {
	name, other := a.T(page.key), english.T(page.key, nil)
	entry := command{
		Entry: palette.Entry{ID: "go:" + other, Group: group, Title: a.T("paletteGoTo", "page", name), Words: []string{name, other}},
		icon:  page.icon, run: func() { a.navigate(page.page) },
	}
	if i := slices.Index(keyed, page.page); i >= 0 {
		entry.Subtitle = keysText(paletteMods, digitKeys[i])
	}
	return entry
}

// pagesNamed are the entries of the pages that subject names, in the language of the window or in English, and whether
// it names them in full.
func (a *App) pagesNamed(english *i18n.Localizations, subject string) (pages []command, full bool) {
	var names []string
	for _, page := range palettePages {
		names = append(names, a.T(page.key), english.T(page.key, nil))
	}
	matched := palette.MatchNames(subject, names)
	for _, page := range palettePages {
		if slices.Contains(matched, a.T(page.key)) || slices.Contains(matched, english.T(page.key, nil)) {
			pages = append(pages, a.goEntry(english, page, palette.GroupAsked))
		}
	}
	return pages, len(matched) > 0 && strings.EqualFold(matched[0], strings.TrimSpace(subject))
}

// findPlugins opens the registry of the plugins with the keyboard on its search, which is where the person goes on to.
func (a *App) findPlugins() {
	shown := a.shell.destination.Peek() == destToolchain && a.shell.registry.Peek()
	a.showRegistry()
	if shown {
		a.focusSearch()
		return
	}
	a.pages.searchWanted = true
}

// moveVersions asks for the folder to move the installed versions of the environment of model to, once vfox has said
// where they are, and while the person is still where they asked: elsewhere, the question would come over what they went
// to. Why vfox could not say is said wherever they are.
func (a *App) moveVersions(model *state.EnvModel) {
	page, environment := a.page(), a.shell.environment.Peek()
	go func() {
		found, err := model.Storage(context.Background())
		a.post(func() {
			switch {
			case err != nil:
				a.notify(a.describeError(err))
			case a.page() == page && a.shell.environment.Peek() == environment:
				a.askMigrate(model, found.Path)
			}
		})
	}()
}

// first are the first n of list, or all of them where there are fewer.
func first(list []string, n int) []string { return list[:min(n, len(list))] }
