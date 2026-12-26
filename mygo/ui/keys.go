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

// The keys of the window (docs/en/dev/ui-spec.md#keyboard): the command palette, the pages by number, the search of the
// page, the way back and refreshing, which the navigation names beside its destinations.

package ui

import (
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// paletteMods and paletteKey open the command palette.
var (
	paletteMods = mui.Cmd
	paletteKey  = mui.KeyK
)

// groupMods and groupKey make a group of projects, on the page of the projects.
var (
	groupMods = mui.Alt
	groupKey  = mui.KeyG
)

// The keys of the actions of a page, which the tooltip of its button names (shortcutTip): the plugin to add on the toolchain, the
// version to add on the details of a plugin, and the notices to mark as read on the overview and on their page.
var (
	addPluginMods  = mui.Alt
	addPluginKey   = mui.KeyN
	addVersionMods = mui.Alt
	addVersionKey  = mui.KeyV
	readAllMods    = mui.Alt
	readAllKey     = mui.KeyR
)

// shortcutTip is the tooltip of a button that has a key: its name, and the key beside it.
func (a *App) shortcutTip(name string, mods mui.Modifiers, key mui.Key) string {
	return a.T("navShortcut", "label", name, "keys", keysText(mods, key))
}

// keyed are the pages that Ctrl and a digit open, from 1 on: the destinations of the navigation, and the tasks.
var keyed = []destination{destOverview, destProjects, destToolchain, destSettings, destTasks}

// keys makes the keys of the window, for as long as it lasts. A dialog that is open holds them, as it holds the page.
func (a *App) keys(k kit.Ctx) {
	mui.Shortcut(paletteMods, paletteKey, a.openPalette)
	for i, page := range keyed {
		mui.Shortcut(mui.Cmd, digitKeys[i], func() { a.navigate(page) })
	}
	mui.Shortcut(mui.Cmd, mui.KeyComma, func() { a.navigate(destSettings) })
	mui.Shortcut(groupMods, groupKey, a.newGroupHere)
	mui.Shortcut(editorMods, editorKey, a.openSelectedInEditor)
	mui.Shortcut(planMods, planKey, a.planHere)
	mui.Show(func() bool {
		key := a.page()
		return key.destination == destToolchain && !key.registry && !key.system && !key.unavailable
	}, func() {
		mui.Shortcut(addPluginMods, addPluginKey, a.showRegistry)
	})
	mui.Show(a.canAddVersion, func() {
		mui.Shortcut(addVersionMods, addVersionKey, func() {
			if d := a.pages.detail; d != nil {
				a.browse(d)
			}
		})
	})
	mui.Show(func() bool {
		key := a.page()
		return (key.destination == destOverview || key.destination == destNotices) && !key.unavailable
	}, func() {
		mui.Shortcut(readAllMods, readAllKey, func() {
			if model := a.model(); model.Notices.Snapshot().Unread > 0 {
				a.markEvery(model)
			}
		})
	})
	mui.Shortcut(mui.Cmd, mui.KeyF, a.focusSearch)
	mui.Shortcut(0, mui.KeyF5, a.refresh)
	mui.Shortcut(mui.Cmd, mui.KeyR, a.refresh)
	// mygo leaves the shortcut of a key that types, as the slash, to a field that takes what is typed.
	// Escape types nothing; mygo beta.12 keeps the focus in that field when nothing handles it.
	mui.Shortcut(0, mui.KeySlash, a.focusSearch)
	mui.Show(func() bool { return !k.Env.Typing() && a.way() != nil }, func() { mui.Shortcut(0, mui.KeyEscape, a.goBack) })
	mui.Show(func() bool { return a.way() != nil }, func() { mui.Shortcut(mui.Alt, mui.KeyLeft, a.goBack) })
}

// canAddVersion tells whether the page on show is the versions of a plugin that can have one added, which a binding follows.
func (a *App) canAddVersion() bool {
	key := a.page()
	d := a.pages.detail
	return key.destination == destToolchain && !key.registry && !key.system && !key.unavailable && d != nil &&
		d.name == a.selectedSdk() && !d.browsing.Get() && d.tab.Get() == tabInstalled && !a.readOnly(d.model)
}

// way is the way back from the page on show, nil where there is none: where the back button of a page leads, from a page
// that was opened from another to that one, from a page over another to what it is over, and from the details of a narrow
// window to their list. A binding follows it.
func (a *App) way() func() {
	sh := a.shell
	origin := func() func() {
		if from := sh.origin.Get(); from != destNone {
			return func() { a.returnTo(from) }
		}
		return nil
	}
	switch sh.destination.Get() {
	case destTasks:
		return a.leaveTasks
	case destNotices:
		return a.leaveNotices
	case destToolchain:
		// The registry and the SDKs of the system are below the toolchain, wherever they were opened from.
		switch {
		case sh.system.Get():
			return a.leaveSystem
		case sh.registry.Get():
			return a.leaveRegistry
		}
		name := a.selectedSdk()
		if d := a.pages.detail; d != nil && name != "" && d.name == name && d.browsing.Get() {
			return func() { a.showTab(d, tabInstalled) }
		}
		if back := origin(); back != nil {
			return back
		}
		if !a.twoPanes() && name != "" {
			return func() { a.showSdk("") }
		}
	case destProjects:
		if back := origin(); back != nil {
			return back
		}
		if !a.twoPanes() && sh.selectedProject.Get() != "" {
			return func() { a.showProject("") }
		}
	}
	return nil
}

// leaveSystem goes back from the SDKs of the system, and leaveRegistry from the registry of the plugins, as their back
// buttons do.
func (a *App) leaveSystem() { a.showSdk("") }

func (a *App) leaveRegistry() { a.showSdk(a.shell.selectedSdk.Peek()) }

// leaveTasks goes back from the list of the tasks, as its back button does.
func (a *App) leaveTasks() { a.returnTo(a.shell.back.Peek()) }

// goBack goes back from the page on show, where there is a way.
func (a *App) goBack() {
	if back := a.way(); back != nil {
		back()
	}
}

// returnToOrigin goes back to the page that the one on show was opened from.
func (a *App) returnToOrigin() {
	if from := a.shell.origin.Peek(); from != destNone {
		a.returnTo(from)
	}
}

// leaveDetails is what leaves the details of a plugin or of a project, and whether they offer to: onBack, which a narrow
// window gives them, or the way to the page that they were opened from; the latter goes first where both do.
func (a *App) leaveDetails(onBack func()) (leave func(), offered func() bool) {
	if onBack == nil {
		return a.returnToOrigin, a.hasOrigin
	}
	return func() {
		if a.shell.origin.Peek() != destNone {
			a.returnToOrigin()
			return
		}
		onBack()
	}, func() bool { return true }
}

// hasOrigin reports whether the page on show was opened from another one, which a binding follows.
func (a *App) hasOrigin() bool { return a.shell.origin.Get() != destNone }

// keepOrigin remembers where the pages were as one of target is opened from what another shows, for the way back to lead
// there.
func (a *App) keepOrigin(target destination) {
	switch current := a.shell.destination.Peek(); current {
	case target:
	case destSettings, destTasks:
		a.shell.origin.Set(destNone)
	default:
		a.shell.origin.Set(current)
	}
}

// keepSearch makes input the field that searches the page, in slot, for as long as it is in the window; a field that was
// looked for takes the keyboard as it is made.
func (a *App) keepSearch(slot *mui.Element, input mui.Element) {
	*slot = input
	mui.OnCleanup(func() {
		if *slot == input {
			*slot = mui.Element{}
		}
	})
	if a.pages.searchWanted {
		a.pages.searchWanted = false
		input.Focus()
	}
}

// The keys of the buttons of the pages that open a dialog that a command of the palette opens too (openOn).
const (
	openerProject = "add-project"
	openerSource  = "add-from-source"
)

// openerDetails is the key of the first button of the details of the project in folder.
func openerDetails(folder string) string { return "project:" + folder }

// opening is a dialog that opens once the button of key is on the page.
type opening struct {
	key  string
	open func()
}

// keepOpener makes button the one of key on the page, for as long as it is in the window. A dialog that waited for it
// opens with the keyboard on it, once the page has been made.
func (a *App) keepOpener(key string, button mui.Element) {
	a.pages.opens[key] = button
	mui.OnCleanup(func() {
		if a.pages.opens[key] == button {
			delete(a.pages.opens, key)
		}
	})
	if wanted := a.pages.wanted; wanted != nil && wanted.key == key {
		a.pages.wanted = nil
		button.Focus()
		if wanted.open != nil {
			a.post(wanted.open)
		}
	}
}

// openOn gives the keyboard to the button of key on the page on show, at once where the page shows it, else once it does,
// and then, where open is not nil, opens the dialog that the button opens too, which gives the keyboard back to it as it
// closes. A page that cannot show the button, as where vfox is unavailable, opens the dialog at once.
func (a *App) openOn(key string, open func()) {
	button, ok := a.pages.opens[key]
	switch {
	case ok && button.Valid():
		button.Focus()
	case !a.page().unavailable:
		a.pages.wanted = &opening{key, open}
		return
	}
	if open != nil {
		open()
	}
}

// searchList is the list of the page on show whose search field scrolls with it, nil for none.
func (a *App) searchList() *mui.ScrollState {
	switch key := a.page(); {
	case key.unavailable:
	case key.destination == destToolchain && key.registry:
		return a.pages.pluginsList
	case key.destination == destToolchain && !key.system:
		// The versions to download have their field once they are listed, and the installed SDKs while there are some: a
		// page without one would keep the wish for it, which the field of another page would grant later.
		if d := a.pages.detail; d != nil && d.name == a.selectedSdk() && d.browsing.Peek() && d.view.Peek().Versions.Has {
			return d.scroll
		}
		if (a.twoPanes() || a.selectedSdk() == "") && len(a.installedSdks()) > 0 {
			return a.pages.sdksList
		}
	}
	return nil
}

// focusSearch gives the keyboard to the field that searches the page: that of the versions to download before that of the
// list beside them; the command palette where the page has none.
func (a *App) focusSearch() {
	for _, field := range []mui.Element{a.pages.detailSearch, a.pages.listSearch} {
		if field.Valid() {
			field.Focus()
			return
		}
	}
	if list := a.searchList(); list != nil {
		a.pages.searchWanted = true
		list.ScrollTo(0, 0)
		return
	}
	a.openPalette()
}

// refresh reads again what the page on show reads, as its refresh button does.
func (a *App) refresh() {
	model := a.model()
	switch key := a.page(); {
	case key.unavailable:
		go model.Vfox.Check()
	case key.destination == destOverview:
		a.refreshOverview(model)
	case key.destination == destProjects:
		for _, project := range model.Projects.List() {
			model.Projects.Status(project.Path).Load()
		}
	case key.destination == destToolchain && key.registry:
		model.Registry.Load()
	case key.destination == destToolchain && key.system:
		model.System.Rescan()
	case key.destination == destToolchain:
		model.Installed.Load()
		if d := a.pages.detail; d != nil && d.name == a.selectedSdk() && d.browsing.Peek() {
			d.controller.Versions.Load()
		}
	case key.destination == destSettings:
		go model.Vfox.Check()
		model.VfoxConfig.Load()
	case key.destination == destNotices:
		a.retryNoticeSources(model)
	}
}

// digitKeys are the keys of the digits that open the pages of keyed, in their order.
var digitKeys = [...]mui.Key{mui.Key1, mui.Key2, mui.Key3, mui.Key4, mui.Key5}

// keysText writes the keys as the platform writes them in its menus: ⌘1 on macOS, and Ctrl+1 elsewhere.
func keysText(mods mui.Modifiers, key mui.Key) string {
	name := ""
	switch {
	case key >= mui.Key0 && key <= mui.Key9:
		name = string(rune('0' + key - mui.Key0))
	case key >= mui.KeyA && key <= mui.KeyZ:
		name = string(rune('A' + key - mui.KeyA))
	case key == mui.KeyComma:
		name = ","
	}
	if mods == mui.Alt {
		if mui.Cmd == mui.Super {
			return "⌥" + name
		}
		return "Alt+" + name
	}
	if mods == mui.Cmd && mui.Cmd == mui.Super {
		return "⌘" + name
	}
	return "Ctrl+" + name
}
