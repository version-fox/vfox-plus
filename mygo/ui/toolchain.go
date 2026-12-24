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
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// twoPaneWidth is the width in dp from which a page of a list shows the list and
// the details of the selected item next to each other.
const twoPaneWidth = 840

// listPaneWidth is the width in dp of the list of plugins next to the details.
const listPaneWidth = 360

// installedSdks are the plugins that the environment that the pages show has installed, which a binding follows.
func (a *App) installedSdks() []core.InstalledSdk { return a.here().installed.Get().Value }

// twoPanes tells whether a page of a list shows the details beside it, which a binding follows.
func (a *App) twoPanes() bool { return a.pageWidth() >= twoPaneWidth }

// detailWidth is the width in dp that the details of a plugin or of a project are laid out in: beside the list on a wide
// page, and the whole page on a narrow one. A binding follows it.
func (a *App) detailWidth() float32 {
	if a.twoPanes() {
		return a.pageWidth() - listPaneWidth - gapXL
	}
	return a.pageWidth()
}

// selectedSdk is the plugin whose details the toolchain shows, empty for none: the one that the user chose, and on a
// wide page, where there is always one beside the list, else the one that is in use. A binding follows it.
func (a *App) selectedSdk() string {
	sdks := a.installedSdks()
	chosen := a.shell.selectedSdk.Get()
	for _, sdk := range sdks {
		if sdk.Name == chosen {
			return chosen
		}
	}
	if a.twoPanes() && len(sdks) > 0 {
		return defaultSdk(sdks)
	}
	return ""
}

// toolchainPage lists the installed plugins and shows the versions of the one
// that is selected.
func (a *App) toolchainPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	has := em.installed.Select(func(r *resource[[]core.InstalledSdk]) bool { return r.Has })
	type layout struct{ has, wide bool }
	mui.DynamicOn(func() layout {
		return layout{has: has.Get(), wide: has.Get() && a.twoPanes() && len(a.installedSdks()) > 0}
	}, func(now layout) {
		switch {
		case !now.has:
			kit.Pane(k, func() {
				a.loadingOrError(k, func() string { return a.T("sdksLoadError") }, func() error { return em.installed.Get().Err },
					func() { model.Installed.Load() })
			}).Style(s.Grow(1))
		case now.wide:
			mui.Row().Style(s.Grow(1), s.Align(s.Stretch), s.Gap(gapXL)).Children(func() {
				kit.Pane(k, func() { a.sdkList(k, false) }).Style(s.Width(listPaneWidth), s.NoShrink(true))
				kit.Pane(k, func() {
					kit.SwitchView(k, kit.FadeThrough, nil, a.selectedSdk, func(name string) { a.detailView(k, name, nil) }).Style(s.Grow(1))
				}).Style(s.Grow(1), s.Shrink(1))
			})
		default:
			// One pane at a time: the list, or the plugin that was chosen from it.
			side := func() float32 {
				if a.selectedSdk() != "" {
					return 1
				}
				return -1
			}
			kit.SwitchView(k, kit.SharedAxisX, side, a.selectedSdk, func(name string) {
				kit.Pane(k, func() {
					if name == "" {
						a.sdkList(k, true)
					} else {
						a.detailView(k, name, func() { a.showSdk("") })
					}
				}).Style(s.Grow(1))
			}).Style(s.Grow(1))
		}
	})
}

// updateAllButton updates every plugin, and shows that it does.
func (a *App) updateAllButton(k kit.Ctx) {
	model := a.model()
	updating := func() bool { return a.activeTask(model.ID(), vfox.OperationUpdateAllPlugins, "", "") != nil }
	mui.Show(updating, func() {
		kit.LoadingIndicator(k, func() kit.LoadingSpec {
			return kit.LoadingSpec{ID: "updating-all", Size: 40, Label: a.T("loading")}
		})
	}, func() {
		kit.IconButton(k, func() kit.IconButtonSpec {
			return kit.IconButtonSpec{
				ID: "update-all", Icon: "update", Tooltip: a.T("pluginsUpdateAll"), Disabled: a.readOnly(model),
				OnClick: func() { a.run(model.Cli.UpdateAllPlugins(), nil) },
			}
		})
	})
}

// defaultSdk is the plugin that the details show before the user chooses one: the
// first that has a version in use, or else the first.
func defaultSdk(sdks []core.InstalledSdk) string {
	for _, sdk := range sdks {
		if sdk.HasCurrent {
			return sdk.Name
		}
	}
	return sdks[0].Name
}

// sdkRow is a row of the list of the installed plugins: its header, its search field, a plugin, or the message that none
// matches.
type sdkRow struct {
	kind string
	name string
}

// key is what the row of the list is known by: sdk: and the name of the plugin for the row of one, as its item is, which the
// tools that drive the application scroll the list to, and the kind of the others.
func (row sdkRow) key() string {
	if row.name != "" {
		return "sdk:" + row.name
	}
	return row.kind
}

// sdkList is the list of the installed plugins, with a field that searches it.
func (a *App) sdkList(k kit.Ctx, chevrons bool) {
	model := a.model()
	em := a.mirror.env(model)
	mui.Show(func() bool { return len(a.installedSdks()) == 0 }, func() {
		kit.StatusMessage(k, func() kit.StatusSpec {
			return kit.StatusSpec{
				Icon: "empty", Shape: shapes.ShapeFlower, Title: a.T("sdksEmptyTitle"),
				Actions: []func(){func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "add-plugin", Kind: kit.FilledButton, Icon: "add", Label: a.T("navAddPlugin"), OnClick: a.showRegistry,
							Tooltip: a.shortcutTip(a.T("navAddPlugin"), addPluginMods, addPluginKey),
						}
					})
				}},
			}
		})
	}, func() {
		cs := k.Colors()
		query := a.pages.sdksQuery
		visible := func() []core.InstalledSdk {
			needle := strings.ToLower(strings.TrimSpace(query.Get()))
			var visible []core.InstalledSdk
			for _, sdk := range a.installedSdks() {
				if needle == "" || strings.Contains(strings.ToLower(sdk.Name), needle) {
					visible = append(visible, sdk)
				}
			}
			return visible
		}
		// The header and the search field are the first two rows of the list, whatever it holds below them: a field that is
		// made in another place is a new one, which has not the keyboard focus, so that a query that matches nothing would
		// take it from the user. The message that nothing matches is a row below them.
		rows := mui.NewMemoFunc(func() []sdkRow {
			list := []sdkRow{{kind: "header"}, {kind: "search"}}
			shown := visible()
			if len(shown) == 0 {
				return append(list, sdkRow{kind: "empty"})
			}
			for _, sdk := range shown {
				list = append(list, sdkRow{kind: "sdk", name: sdk.Name})
			}
			return list
		}, sameRows)
		sdk := func(name string) core.InstalledSdk {
			for _, sdk := range a.installedSdks() {
				if sdk.Name == name {
					return sdk
				}
			}
			return core.InstalledSdk{Name: name}
		}
		// The plugins settle in one after another as the page is shown (pages.Arrival): the first eight, and the others where they are.
		var arrival pages.Arrival
		var width listWidth
		width.sized(mui.List(rows, sdkRow.key, func(row sdkRow, _ mui.ListRow) {
			width.wide(func() {
				switch row.kind {
				case "header":
					kit.PageHeader(k, func() string { return a.T("navToolchain") }, "", nil,
						func() {
							a.refreshButton(k, "refresh", func() bool { return em.installed.Get().Loading }, func() { model.Installed.Load() })
						},
						func() { a.updateAllButton(k) },
						func() {
							kit.IconButton(k, func() kit.IconButtonSpec {
								return kit.IconButtonSpec{ID: "system", Icon: "detect", Tooltip: a.T("systemTitle"), OnClick: a.showSystem}
							})
						},
						func() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID: "add-plugin", Kind: kit.TonalButton, Icon: "add", Label: a.T("navAddPlugin"), OnClick: a.showRegistry,
									Tooltip: a.shortcutTip(a.T("navAddPlugin"), addPluginMods, addPluginKey),
								}
							})
						},
					)
				case "search":
					kit.SearchBar(k, func() kit.SearchBarSpec {
						return kit.SearchBarSpec{
							ID: "search", Hint: a.T("sdksSearchHint"), Text: query, ClearTooltip: a.T("actionClose"),
							Ready: func(input mui.Element) { a.keepSearch(&a.pages.listSearch, input) },
						}
					}).Style(s.Margin(0, gapL, gapM, gapL))
				case "empty":
					kit.StatusMessage(k, func() kit.StatusSpec {
						return kit.StatusSpec{Icon: "notFound", Title: a.T("sdksNoMatch", "query", strings.TrimSpace(query.Get()))}
					})
				default:
					name := row.name
					position := func() kit.Position {
						list := rows.Get()
						for i, other := range list {
							if other == row {
								return kit.PositionOf(i-2, len(list)-2)
							}
						}
						return kit.PosSingle
					}
					arrival.Hold(k, "sdks", 0, func() {
						kit.ListItem(k, func() kit.ListItemSpec {
							now := sdk(name)
							// The one line is the version in use; a plugin that has none has a dash, which says so by being empty.
							subtitle := "—"
							if now.HasCurrent {
								subtitle = now.Current
							}
							item := kit.ListItemSpec{
								ID: "sdk:" + name, Title: name, Subtitle: subtitle,
								Name:     name + ", " + map[bool]string{true: now.Current, false: a.T("sdksNoCurrent")}[now.HasCurrent],
								Position: position(), Selected: name == a.selectedSdk(),
								Leading: func(func() kit.Color) { avatar(k, name, 40) },
								// What is chosen in the list is not what was opened from elsewhere.
								OnClick: func() {
									a.shell.origin.Set(destNone)
									a.showSdk(name)
								},
							}
							if chevrons {
								item.Trailing = func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) }
							}
							// A version set globally that is not installed is marked on the row.
							if now.Missing != "" {
								item.Name = name + ", " + a.T("sdkMissingTag", "version", now.Missing)
								item.TitleWidget = func(foreground func() kit.Color) {
									titleWithTags(k, func() string { return name }, kit.Type(kit.BodyLarge), foreground, func() []kit.TagSpec {
										missing := sdk(name).Missing
										if missing == "" {
											return nil
										}
										return []kit.TagSpec{{Label: a.T("sdkMissingTag", "version", missing), Icon: "missingVersion", Emphasized: true}}
									})
								}
							}
							return item
						}).Style(s.Margin(0, gapL, hairline, gapL))
					})
				}
			})
		}).Style(s.Grow(1)).TrackScroll(a.pages.sdksList))
	})
}

// sameRows reports whether two lists of rows are the same.
func sameRows[T comparable](a, b []T) bool {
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

// activeTask is the task that runs or waits in the environment of id for the operation, the plugin and the version that
// it names, any of them where it is empty, as TaskView.ActiveTask finds it; nil for none. A binding follows it.
func (a *App) activeTask(id string, operation vfox.VfoxOperation, sdk, version string) *taskView {
	for _, task := range a.mirror.tasks.Get() {
		if !sameEnvironment(task.Environment, id) || !task.Status.IsActive() {
			continue
		}
		command := task.Command
		if operation != "" && command.Operation != operation || sdk != "" && command.Sdk != sdk || version != "" && command.Version != version {
			continue
		}
		return &task
	}
	return nil
}
