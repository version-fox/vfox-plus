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

import (
	"reflect"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The tabs of the page of an SDK.
const (
	sdkTabVersions = "versions"
	sdkTabOptions  = "options"
)

// sdkData is what the parts of the page of an SDK read, each a function that a binding
// follows: the environments, the inventory and the profile of the plugin.
type sdkData struct {
	name      string
	view      func() environmentView
	inventory func() app.Resource[remote.Inventory]
	profile   func() app.Resource[*remote.Profile]
	// arrival numbers the rows of the page that come in on their turns, and side is where those of the tab that is shown come from: the
	// end, where the page comes from, or the start for the tab that is before the one that was shown.
	arrival *pages.Arrival
	side    float32
	// visit counts the times that a tab was shown, which is the key of the arrival: a tab that comes back is a list that is shown anew.
	visit int
}

// installed is the plugin of the page among those installed, which a binding follows.
func (d sdkData) installed() (remote.InstalledSdk, bool) {
	inv, _ := d.inventory().Value()
	return sdkFindInstalled(inv.Installed.Value, d.name)
}

// supports reports whether the computer has feature (remote.Inventory.Supports), which a binding follows.
func (d sdkData) supports(feature string) bool {
	inv, _ := d.inventory().Value()
	return inv.Supports(feature)
}

// sdkPage is the page of an SDK: its header, the button that adds a version, and the
// versions that are installed, or, in a second tab, the options of the plugin, which
// only a plugin with a profile has. This file holds the page, its header and the
// button; the tabs are in page_sdk_versions.go, page_sdk_options.go and
// page_sdk_dialogs.go, and what the plugin finds on the computer is in
// page_sdk_detect.go. The name and the way back are the bar of the page (pageScreen
// in pages.go).
func (r *Root) sdkPage(k kit.Ctx, page app.Page) {
	data := sdkData{
		name: page.Name, view: r.environments(k), inventory: r.src.inventory.use(k, one{}).Get,
		profile: r.src.profile.use(k, page.Name).Get,
	}
	tab := ui.NewSignal(sdkTabVersions)
	options := func() bool { return sdkHasOptions(data.profile()) }
	// The options tab goes back to the versions as the plugin has options no longer.
	ui.Watch(options, func(on, _ bool) {
		if !on {
			tab.Set(sdkTabVersions)
		}
	})
	shown := func() string {
		if !options() {
			return sdkTabVersions
		}
		return tab.Get()
	}
	data.arrival = &pages.Arrival{}
	side, first, visit := float32(1), true, 0
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		r.sdkHeader(k, data)
		r.sdkMissing(k, data)
		r.sdkAddButton(k, data)
		r.sdkTabs(k, data, tab, options)
		ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			ui.DynamicOn(shown, func(shown string) {
				// What the tab shows comes from the side that the tab is on: from the end for the options, which are after the
				// versions, and from the start for the versions that the options are before.
				if !first {
					side = 1
					if shown != sdkTabOptions {
						side = -1
					}
				}
				first = false
				visit++
				here := data
				here.side, here.visit = side, visit
				// A tab is as tall as the room that the tabs share, whatever it lists, and its lists scroll in it. The tab that goes then
				// collapses from the whole room, drawn as it was and clipped to what is left of it, and the tab that comes is under it
				// and rises into the room as the one above collapses, the tabs and the page staying where they are. A tab that grew with
				// its rows would collapse from the height of all of them, which a list that scrolls has not got in the room, and the
				// tab that comes would start below the end of the window. Where the theme or the system asks for less motion the tab
				// that goes is gone, and the one that comes is in its place, in the frame that the tab is pressed in.
				ui.Column().Style(s.Height(s.Fill), kit.CollapseRoom(k)).Children(func() {
					if shown == sdkTabOptions {
						pages.Slide(k, side, 0, func() { r.sdkOptionsTab(k, here) }).Style(s.Grow(1), s.Shrink(1))
						return
					}
					r.sdkVersionsTab(k, here)
				})
			})
		})
	})
}

// sdkHasOptions reports whether the page has an options tab, which a plugin with a
// profile has. While the profile loads the tab is not there yet. When the computer
// could not answer, the tab is there, so that it can say so and ask again.
func sdkHasOptions(profile app.Resource[*remote.Profile]) bool {
	value, loaded := profile.Value()
	if loaded {
		return value != nil
	}
	return profile.Err() != nil
}

// The states of what the header of the page of an SDK says of the version in use.
const (
	headerWaiting = iota
	headerInUse
	headerNone
)

// sdkHeader is the top of the page: the version in use, the description of the
// plugin, the button that updates the plugin, its homepage when it has one, and the
// menu, which holds the homepage and the removal of the plugin. The menu's removal
// asks first.
func (r *Root) sdkHeader(k kit.Ctx, data sdkData) {
	cs := k.Colors()
	name := data.name
	info := r.src.info.use(k, name)
	about := info.SelectFunc(func(res *app.Resource[remote.PluginInfo]) remote.PluginInfo {
		value, _ := res.Value()
		return value
	}, func(a, b remote.PluginInfo) bool { return reflect.DeepEqual(a, b) })
	homepage := func() string { return about.Get().Homepage }
	c := ui.Current()
	openHomepage := func() { r.sdkOpenLink(c, ui.Untrack(homepage)) }
	using := func() int {
		if _, loaded := data.inventory().Value(); !loaded {
			return headerWaiting
		}
		if sdk, installed := data.installed(); installed && sdk.HasCurrent {
			return headerInUse
		}
		return headerNone
	}
	ui.Column().Style(s.Padding(12, 16, 0, 16), s.Gap(8)).Children(func() {
		headerRow(k, func() {
			sdkAvatar(k, name, 44)
			headerText(k, "", func() {
				ui.Row().Style(s.Gap(8), s.GapY(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.DynamicOn(using, func(using int) {
						switch using {
						case headerInUse:
							kit.Label(k, msg("phoneInUse"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
							kit.Tag(k, func() kit.TagSpec {
								sdk, _ := data.installed()
								return kit.TagSpec{Label: sdk.Current, Emphasized: true}
							})
						case headerNone:
							kit.Label(k, msg("homeActiveEmpty"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
						}
					})
				})
			})
			headerActions(k, func() {
				updating := func() (remote.Task, bool) {
					if task, busy := r.activeTaskOf(name, remote.OperationUpdatePlugin); busy {
						return task, true
					}
					return r.activeTaskOf("", remote.OperationUpdateAllPlugins)
				}
				// A vfox that is too old changes neither the plugin nor its versions.
				ui.Show(func() bool { return !data.view().outdated() }, func() {
					whileTask(k, "updating", updating, func() {
						kit.IconButton(k, func() kit.IconButtonSpec {
							return kit.IconButtonSpec{
								ID:      "sdkUpdate",
								Icon:    "update",
								Tooltip: tr("phoneUpdate"),
								OnClick: func() { r.runTask(remote.TaskRequest{Operation: remote.RequestUpdate, Sdk: name}) },
							}
						})
					})
				})
				ui.Show(func() bool { return homepage() != "" }, func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID:      "sdkHomepage",
							Icon:    "openInNew",
							Tooltip: tr("phoneHomepage"),
							OnClick: openHomepage,
						}
					})
				})
				kit.IconButton(k, func() kit.IconButtonSpec {
					var menu []kit.MenuItem
					if homepage() != "" {
						menu = append(menu, kit.MenuItem{Label: tr("phoneHomepage"), Icon: "openInNew", OnClick: openHomepage})
					}
					if !data.view().outdated() {
						menu = append(menu, kit.MenuItem{
							Label:   tr("phoneSdkRemove"),
							Icon:    "removePlugin",
							Danger:  true,
							OnClick: func() { r.sdkConfirmRemove(name) },
						})
					}
					return kit.IconButtonSpec{
						ID:       "sdkMenu",
						Icon:     "more",
						Tooltip:  tr("phoneActions"),
						Menu:     menu,
						Disabled: len(menu) == 0,
					}
				})
			})
		})
		description := func() string { return about.Get().Description }
		ui.Show(func() bool { return description() != "" }, func() {
			kit.Label(k, description, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Lines(3), kit.Breakable())
		})
	})
}

// sdkAddButton is the main action of the page, adding a version: it opens the versions
// that can be downloaded, and its menu offers that, linking an SDK that is on the
// computer already, and installing a version by its name. Where vfox is only read, which
// adds none, it browses the versions instead.
func (r *Root) sdkAddButton(k kit.Ctx, data sdkData) {
	env := k.Env
	name := data.name
	// Linking an SDK that is on the computer lists the installs that the computer
	// finds besides those of vfox, which are read for the menu to open with, for a
	// plugin that cannot look itself.
	r.src.system.followIf(k, func() (one, bool) {
		value, loaded := data.profile().Value()
		return one{}, loaded && !canDetectIn(data.view(), value)
	})
	download := func() { r.openDownload(name) }
	ui.Row().Style(s.Padding(8, 16, 4, 16)).Children(func() {
		ui.Show(func() bool { return data.view().outdated() }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "browseVersions", Kind: kit.TonalButton, Icon: "install", Label: tr("sdkBrowseVersions"), OnClick: download}
			})
		}, func() {
			kit.SplitButton(k, func() kit.SplitButtonSpec {
				return kit.SplitButtonSpec{
					ID:          "addVersion",
					Label:       tr("toolchainAddVersion"),
					Icon:        "add",
					Filled:      true,
					OnClick:     download,
					MenuTooltip: tr("availableMoreWays"),
					Items: []kit.MenuItem{
						{Label: tr("toolchainDownload"), Icon: "install", OnClick: download},
						{Label: tr("toolchainLinkExisting"), Icon: "link", OnClick: func() { r.openLinkDialog(name) }},
						{Label: tr("availableInstallByName"), Icon: "terminal", OnClick: func() {
							value, _ := data.profile().Value()
							r.availOpenInstallName(env, name, value, "")
						}},
					},
				}
			})
		})
	})
}

// openDownload shows the versions of the plugin name that can be downloaded, above the
// page shown.
func (r *Root) openDownload(name string) {
	r.app.Push(app.Page{Kind: app.PageDownload, Name: name})
}

// sdkTabs is the choice of the tab. The tab of the versions counts those that are
// installed, once the computer has answered; the options tab is there when the plugin
// has options. A plugin without options has no choice, and its versions have a title.
func (r *Root) sdkTabs(k kit.Ctx, data sdkData, tab *ui.Signal[string], options func() bool) {
	// count is how many versions are installed once the computer has answered, which the tab says and rolls as one is installed or
	// removed, and below none before: the label says no number then, and is a plain label (kit.Segment.Count).
	count := func() int {
		if _, loaded := data.inventory().Value(); loaded {
			sdk, _ := data.installed()
			return len(sdk.Versions)
		}
		return -1
	}
	label := func() string {
		if n := count(); n >= 0 {
			return tr("sdkTabVersions", "count", n)
		}
		return tr("phoneVersionsTab")
	}
	size := ui.Current().Size()
	ui.DynamicOn(options, func(options bool) {
		if !options {
			// The title says the same number that the tab does, and rolls it as a version is installed or removed on this page, as the tab does; before the
			// computer has answered it says no number, and is the plain heading (kit.TitleCount).
			ui.Column().Style(s.Padding(0, 16, 0, 16)).Children(func() {
				kit.GroupHeader(k, label, nil, kit.TitleCount(count))
			})
			return
		}
		ui.Row().Style(s.Padding(4, 16, 8, 16)).Children(func() {
			kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
				return kit.ButtonGroupSpec{
					ID: "sdkTabs",
					Segments: []kit.Segment{
						{Value: sdkTabVersions, Label: label(), Count: count, Icon: "storage"},
						{Value: sdkTabOptions, Label: tr("sdkTabOptions"), Icon: "options"},
					},
					Selected: tab.Get(),
					OnSelect: tab.Set,
					MaxWidth: size.Get().Width - 32,
					Collapse: true,
				}
			})
		})
	})
}
