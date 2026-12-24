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

// The toolchain tab: the plugins that are installed, with the version each has in
// use, and the way to the plugin registry, where plugins are added. The page of a
// plugin is in page_sdk.go and its files.

import (
	"reflect"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// toolchainTab is the toolchain tab, which lists the plugins that are installed, with
// a search over their names, under the actions that refresh them, update every
// plugin and open the registry. A tap on a plugin opens its page. The list reads the
// installed plugins of the inventory; the registry is the page of the plugins.
func (r *Root) toolchainTab(k kit.Ctx) {
	inventory := r.src.inventory.use(k, one{})
	readOnly := r.readOnly(k)
	none := func() bool {
		inv, _ := inventory.Get().Value()
		return len(inv.Installed.Value) == 0
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		kit.PageHeader(k, func() string { return tabTitle(app.TabToolchain) }, "", nil,
			func() { r.paletteButton(k) },
			func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID:      "sdkRefresh",
						Icon:    "refresh",
						Tooltip: tr("actionRefresh"),
						OnClick: r.service.Refresh,
					}
				})
			},
			func() {
				updating := func() (remote.Task, bool) { return r.activeTaskOf("", remote.OperationUpdateAllPlugins) }
				ui.Show(func() bool { return !readOnly() }, func() {
					whileTask(k, "updatingAll", updating, func() {
						kit.IconButton(k, func() kit.IconButtonSpec {
							return kit.IconButtonSpec{
								ID:       "updateAll",
								Icon:     "update",
								Tooltip:  tr("phoneUpdateAll"),
								Disabled: none(),
								OnClick:  func() { r.runTask(remote.TaskRequest{Operation: remote.RequestUpdate}) },
							}
						})
					})
				})
			},
			func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{ID: "system", Icon: "detect", Tooltip: tr("phoneSystemTitle"), OnClick: r.openSystem}
				})
			},
			func() { r.addPluginButton(k, "navAddPlugin") },
		)
		r.sdkListBody(k, inventory.Get)
	})
}

// addPluginButton opens the plugin registry, where a plugin is added.
func (r *Root) addPluginButton(k kit.Ctx, id string) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID:      id,
			Kind:    kit.TonalButton,
			Icon:    "add",
			Label:   tr("navAddPlugin"),
			OnClick: func() { r.app.Push(app.Page{Kind: app.PagePlugins}) },
		}
	})
}

// sdkListBody is the body of the tab: the state of the inventory while it loads or
// fails, the search and the list of plugins once it has them. The search text and the
// number of rows shown are kept on the tab while it shows.
func (r *Root) sdkListBody(k kit.Ctx, inventory func() app.Resource[remote.Inventory]) {
	query := ui.NewSignal("")
	limit := ui.NewSignal(sdkPageSize)
	ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		r.sdkInventory(k, inventory, func(inv func() remote.Inventory) {
			installed := func() []remote.InstalledSdk { return inv().Installed.Value }
			ui.Show(func() bool { return len(installed()) == 0 }, func() {
				r.sdkNoPlugins(k, func() bool { return inventory().Loading() })
			}, func() {
				ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Column().Style(s.Padding(12, 16, 4, 16)).Children(func() {
						kit.SearchBar(k, func() kit.SearchBarSpec {
							return kit.SearchBarSpec{
								ID:           "sdkSearch",
								Hint:         tr("phoneSearchSdks"),
								Text:         query,
								ClearTooltip: tr("phoneClearSearch"),
							}
						})
					})
					matches := ui.NewMemoFunc(func() []remote.InstalledSdk { return sdkMatching(installed(), query.Get()) },
						func(a, b []remote.InstalledSdk) bool { return reflect.DeepEqual(a, b) })
					ui.Show(func() bool { return len(matches.Get()) == 0 }, func() {
						// What no installed plugin matches may be in the registry.
						kit.StatusMessage(k, func() kit.StatusSpec {
							searched := strings.TrimSpace(query.Get())
							return kit.StatusSpec{Icon: "search", Title: tr("phoneNoSdkMatch"), Actions: []func(){func() {
								kit.Button(k, func() kit.ButtonSpec {
									return kit.ButtonSpec{
										ID: "findInRegistry", Kind: kit.TonalButton, Icon: "plugins",
										Label:   tr("phoneFindInRegistry", "query", searched),
										OnClick: func() { r.app.Push(app.Page{Kind: app.PagePlugins, Search: strings.TrimSpace(query.Peek())}) },
									}
								})
							}}}
						})
					}, func() {
						r.sdkRows(k, matches.Get, limit, func() bool { return inventory().Loading() })
					})
				})
			})
		})
	})
}

// sdkNoPlugins says that no plugin is installed, and offers the plugin registry,
// where one is added. A finger pulls the message down as it does the list, to read
// the plugins again, and the indicator spins while busy says that they are read: one
// may have been installed on the computer since.
func (r *Root) sdkNoPlugins(k kit.Ctx, busy func() bool) {
	pullableStatus(k, func() kit.StatusSpec {
		return kit.StatusSpec{
			Icon:    "toolchain",
			Title:   tr("phoneNoSdks"),
			Actions: []func(){func() { r.addPluginButton(k, "sdkAddPlugin") }},
		}
	}, busy, r.service.Refresh)
}

// sdkMatching returns the plugins whose names contain query, without regard to case.
// An empty query matches every plugin, as the web interface's search does.
func sdkMatching(installed []remote.InstalledSdk, query string) []remote.InstalledSdk {
	needle := strings.ToLower(query)
	var matches []remote.InstalledSdk
	for _, sdk := range installed {
		if needle == "" || strings.Contains(strings.ToLower(sdk.Name), needle) {
			matches = append(matches, sdk)
		}
	}
	return matches
}

// sdkRows makes the rows of the plugins that match, the first page of them at once,
// with the button that shows the next page, in a scrolling list. It follows plugins. A finger pulls the list down to read the plugins
// again, as the button of the title does, and the indicator spins while busy says that they are read.
func (r *Root) sdkRows(k kit.Ctx, plugins func() []remote.InstalledSdk, limit *ui.Signal[int], busy func() bool) {
	// The plugins settle in one after another as the page is shown (pages.Arrival): the first eight, and the others where they are.
	var arrival pages.Arrival
	refreshable(ui.ScrollView().Style(s.Grow(1), s.Shrink(1)), busy, r.service.Refresh).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 16, 16)).Children(func() {
			arrival.Group(k, "sdks", 0, func() []kit.ListItemSpec {
				all := plugins()
				shown := min(limit.Get(), len(all))
				rows := make([]kit.ListItemSpec, 0, shown)
				for _, sdk := range all[:shown] {
					rows = append(rows, r.sdkRow(k, sdk.Name, plugins))
				}
				return rows
			})
			remaining := func() int { return len(plugins()) - min(limit.Get(), len(plugins())) }
			ui.Show(func() bool { return remaining() > 0 }, func() {
				sdkShowMore(k, "sdkPlugins", remaining, limit)
			})
		})
	})
}

// installedNamed returns the plugin called name among those that plugins gives, which
// a binding follows.
func installedNamed(plugins func() []remote.InstalledSdk, name string) func() remote.InstalledSdk {
	return func() remote.InstalledSdk {
		sdk, _ := sdkFindInstalled(plugins(), name)
		return sdk
	}
}

// sdkRow is the row of the plugin called name among plugins: its avatar, its name, how
// many versions it has, the version in use, and a tap that opens its page.
func (r *Root) sdkRow(k kit.Ctx, name string, plugins func() []remote.InstalledSdk) kit.ListItemSpec {
	sdk := installedNamed(plugins, name)
	return kit.ListItemSpec{
		ID:   name,
		Name: name,
		Leading: func(func() kit.Color) {
			sdkAvatar(k, name, 40)
		},
		TitleWidget: func(foreground func() kit.Color) {
			ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(4), s.Align(s.Center)).Children(func() {
				kit.Label(k, name, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
				// The version that the global settings ask for is not installed.
				ui.Show(func() bool { return sdk().Missing != "" }, func() {
					kit.Tag(k, func() kit.TagSpec {
						return kit.TagSpec{Label: tr("sdkMissingTag", "version", sdk().Missing), Icon: "missingVersion"}
					})
				})
			})
		},
		// The number of versions rolls as one is installed or removed while the list is watched.
		SubtitleWidget: func(func() kit.Color) {
			pages.Counted(k, func() string { return versionCount(len(sdk().Versions)) }, func() int { return len(sdk().Versions) },
				kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
		},
		Trailing: func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Show(func() bool { return sdk().HasCurrent }, func() {
					kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: sdk().Current, Emphasized: true} })
				})
				kit.Icon(k, "chevronRight", 24, k.Colors().OnSurfaceVariant, 0)
			})
		},
		OnClick: func() {
			r.app.Push(app.Page{Kind: app.PageSDK, Name: name})
		},
	}
}
