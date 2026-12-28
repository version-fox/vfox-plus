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

// The registry of the plugins under the bar of its page: the search and the filter,
// and the cards of the plugins that match them, or what the registry shows while it
// loads, when it fails, or when no plugin matches.

import (
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The states of the registry under its search and its filter.
const (
	registryWaiting = iota
	registryFailed
	registryLoading
	registryNone
	registryListed
)

// pluginsBody makes the search and the filter of the registry, and below them the
// registry: its loading or failure, or the cards of the plugins that match.
func (r *Root) pluginsBody(k kit.Ctx, st *pluginsState) {
	svc := r.Service()
	inventory := r.src.inventory.use(k, one{})
	inv := func() remote.Inventory {
		inv, _ := inventory.Get().Value()
		return inv
	}
	ui.Column().Style(s.Padding(0, 16, 8, 16)).Children(func() {
		kit.SearchBar(k, func() kit.SearchBarSpec {
			return kit.SearchBarSpec{
				ID:           "pluginSearch",
				Hint:         tr("phoneSearchPlugins"),
				Text:         st.query,
				ClearTooltip: tr("phoneClearSearch"),
				OnChange:     func(string) { st.limit.Set(availPageSize) },
			}
		})
	})
	ui.Column().Style(s.Padding(0, 16, 8, 16)).Children(func() {
		kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
			return kit.ButtonGroupSpec{
				ID: "pluginFilter",
				Segments: []kit.Segment{
					{Value: pluginFilterAll, Label: tr("pluginsFilterAll")},
					{Value: pluginFilterOfficial, Label: tr("pluginsFilterOfficial")},
					{Value: pluginFilterCommunity, Label: tr("pluginsFilterCommunity")},
				},
				Selected: st.filter.Get(),
				OnSelect: func(value string) {
					st.filter.Set(value)
					st.limit.Set(availPageSize)
				},
				Expand: true,
			}
		})
	})
	shown := ui.NewMemoFunc(func() []remote.AvailablePlugin {
		query := strings.ToLower(st.query.Get())
		var shown []remote.AvailablePlugin
		for _, plugin := range inv().Registry.Value {
			if pluginMatches(plugin, st.filter.Get(), query) {
				shown = append(shown, plugin)
			}
		}
		return shown
	}, func(a, b []remote.AvailablePlugin) bool { return reflect.DeepEqual(a, b) })
	state := func() int {
		if _, loaded := inventory.Get().Value(); !loaded {
			return registryWaiting
		}
		section := inv().Registry
		switch {
		case len(section.Value) == 0 && section.Error != "":
			return registryFailed
		case len(section.Value) == 0 && section.Loading:
			return registryLoading
		case len(shown.Get()) == 0:
			return registryNone
		}
		return registryListed
	}
	ui.DynamicOn(state, func(state int) {
		switch state {
		case registryWaiting:
			availStatus(k, svc, inventory.Get, msg("loading"))
		case registryFailed:
			availFailed(k, svc, func() string { return inv().Registry.Error })
		case registryLoading:
			kit.LoadingMessage(k, msg("loading"), msg("loading"))
		case registryNone:
			// A plugin that the registry does not list can still be added from its source.
			readOnly := r.readOnly(k)
			// A search that finds nothing says what it searched for and offers to clear it.
			kit.StatusMessage(k, func() kit.StatusSpec {
				spec := kit.StatusSpec{Icon: "notFound", Title: tr("phoneNoPlugins")}
				searched := strings.TrimSpace(st.query.Get())
				if searched != "" {
					spec.Title = tr("phoneNoPluginsFor", "query", searched)
					spec.Actions = append(spec.Actions, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "clearSearch", Kind: kit.TonalButton, Icon: "close", Label: tr("phoneClearSearch"),
								OnClick: func() { st.query.Set(""); st.limit.Set(availPageSize) },
							}
						})
					})
				}
				if !readOnly() {
					spec.Actions = append(spec.Actions, func() {
						env := k.Env
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "addFromSourceHere", Kind: kit.TonalButton, Icon: "add", Label: tr("phoneAddFromSource"),
								OnClick: func() { r.pluginsOpenAdd(env) },
							}
						})
					})
				}
				return spec
			})
		default:
			r.pluginsList(k, st, shown.Get, func() map[string]bool { return pluginInstalled(inv().Installed.Value) })
		}
	})
}

// pluginsList is the list of the cards of the plugins that match, which shown gives: the
// first of them, as the versions do, and "show more" adds to them.
func (r *Root) pluginsList(k kit.Ctx, st *pluginsState, shown func() []remote.AvailablePlugin, installed func() map[string]bool) {
	names := func() []string {
		all := shown()
		var names []string
		for _, plugin := range all[:min(len(all), st.limit.Get())] {
			names = append(names, plugin.Name)
		}
		return names
	}
	rest := func() int { return len(shown()) - min(len(shown()), st.limit.Get()) }
	readOnly := r.readOnly(k)
	// The cards settle in one after another as the registry is shown (pages.Arrival): the first eight, and the others where they are.
	var arrival pages.Arrival
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 16, 16), s.Gap(12)).Children(func() {
			ui.For(names, func(name string) string { return name }, func(name string) {
				plugin := itemOf(shown, func(p remote.AvailablePlugin) string { return p.Name }, name)
				arrival.Hold(k, "cards", 0, func() {
					r.pluginCard(k, plugin, func() bool { return installed()[name] }, readOnly)
				})
			})
			kit.Collapsible(k, "showMoreRow", func() bool { return rest() > 0 }, func() {
				// The number rolls as the list is shown further, or the search or the filter changes what it lists.
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:      "showMore",
						Kind:    kit.TonalButton,
						Label:   tr("phoneShowMore", "count", rest()),
						Count:   rest,
						OnClick: func() { st.limit.Set(st.limit.Peek() + availPageStep) },
					}
				})
			})
		})
	})
}

// pluginCard is the card of a plugin of the registry, which plugin gives: its avatar,
// its name with the mark of the official plugins, its source, and its homepage. Its
// action opens the plugin when it is installed, and installs it from the registry when
// it is not, unless vfox is too old to add it.
func (r *Root) pluginCard(k kit.Ctx, plugin func() remote.AvailablePlugin, installed, readOnly func() bool) {
	cs := k.Colors()
	name := ui.Untrack(plugin).Name
	kit.Card(k, func() kit.CardSpec {
		return kit.CardSpec{
			ID:      name,
			Name:    name,
			Color:   cs.SurfaceContainerLow,
			Radius:  kit.CornerLarge,
			Content: cs.OnSurface,
			Children: func() {
				ui.Column().Style(s.Padding(16), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						sdkAvatar(k, name, 40)
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(4), s.Align(s.Center)).Children(func() {
								kit.Label(k, name, kit.Type(kit.TitleMedium), cs.OnSurface, kit.Monospace(), kit.Breakable())
								ui.Show(func() bool { return plugin().Official }, func() {
									kit.Tag(k, func() kit.TagSpec {
										return kit.TagSpec{Label: tr("phonePluginOfficial"), Icon: "verified", Emphasized: true}
									})
								})
							})
							source := func() string { return pluginShortSource(plugin().Homepage) }
							ui.Show(func() bool { return source() != "" }, func() {
								kit.Label(k, source, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
							})
						})
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Show(func() bool { return plugin().Homepage != "" }, func() {
							pluginHomepage(k, plugin)
						})
						kit.IconButton(k, func() kit.IconButtonSpec {
							picked := slices.Contains(strings.Fields(r.planPicked.Get()), name)
							label := tr("planPick")
							if picked {
								label = tr("planUnpick")
							}
							return kit.IconButtonSpec{ID: "plan-pick", Icon: "plan", Tooltip: label, Name: label + " " + name, Selected: picked, OnClick: func() { planPickToggle(r.planPicked, name) }}
						})
						kit.Spacer(k)
						ui.DynamicOn(installed, func(installed bool) {
							if installed {
								r.pluginAction(k, name, true)
								return
							}
							ui.Show(func() bool { return !readOnly() }, func() { r.pluginAction(k, name, false) })
						})
					})
				})
			},
		}
	})
}

// pluginHomepage is the button that opens the homepage of a plugin in the browser. A
// homepage that is not a web address is refused with a message, as the web refuses it.
func pluginHomepage(k kit.Ctx, plugin func() remote.AvailablePlugin) {
	c := ui.Current()
	env := k.Env
	kit.IconButton(k, func() kit.IconButtonSpec {
		return kit.IconButtonSpec{
			ID:      "homepage",
			Icon:    "openInNew",
			Tooltip: tr("phoneHomepage"),
			OnClick: func() {
				address, ok := pluginWebAddress(plugin().Homepage)
				if !ok {
					env.ShowSnackbar(kit.Snack{Text: once("openLinkRefused")})
					return
				}
				c.OpenURL(address)
			},
		}
	})
}

// pluginAction is the action of a card: the plugin's SDK is opened when the plugin is
// added, and the plugin is added from the registry, by its name, when it is not.
func (r *Root) pluginAction(k kit.Ctx, name string, installed bool) {
	if installed {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID:    "open",
				Kind:  kit.TonalButton,
				Label: tr("phonePluginOpen"),
				OnClick: func() {
					r.App().Push(app.Page{Kind: app.PageSDK, Name: name})
				},
			}
		})
		return
	}
	whileTask(k, "adding", func() (remote.Task, bool) { return r.activeTaskOf(name, remote.OperationAddPlugin) }, func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID:    "add",
				Kind:  kit.TonalButton,
				Label: tr("pluginsAdd"),
				Icon:  "add",
				OnClick: func() {
					r.runTask(remote.TaskRequest{Operation: remote.RequestAdd, Source: name})
				},
			}
		})
	})
}
