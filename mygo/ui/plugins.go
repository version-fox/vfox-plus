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
	"math"
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The filters of the plugin registry.
const (
	filterAll       = "all"
	filterOfficial  = "official"
	filterCommunity = "community"
)

// The cards of the registry are at most 340 dp wide and 152 dp high.
const (
	cardMaxWidth = 340
	cardHeight   = 152
	// cardTextLines is the height in dp of the two lines of text of a card, which grow with the text.
	cardTextLines = 40
	cardGap       = gapM
	registryInset = gapXL
)

// registryRow is a row of the list of the registry: its header, its toolbar, a row of cards, or the message that says why
// there is none.
type registryRow struct {
	kind string
	// names are the plugins of a row of cards, joined by spaces, and per the number of columns that it has room for,
	// which a window that is resized changes also where the names stay.
	names string
	per   int
}

// pluginsPage lists the plugins of the registry, to add them.
func (a *App) pluginsPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	if !a.pages.pluginsRequested {
		a.pages.pluginsRequested = true
		model.Registry.EnsureLoaded()
	}
	query, filter := a.pages.pluginsQuery, a.pages.pluginsFilter
	visible := mui.NewMemoFunc(func() []core.AvailablePlugin {
		needle := strings.ToLower(strings.TrimSpace(query.Get()))
		chosen := filter.Get()
		var visible []core.AvailablePlugin
		for _, plugin := range em.registry.Get().Value {
			matches := chosen == filterAll || chosen == "" || chosen == filterOfficial && plugin.Official ||
				chosen == filterCommunity && !plugin.Official
			if matches && (needle == "" || strings.Contains(strings.ToLower(plugin.Name), needle) || strings.Contains(strings.ToLower(plugin.Homepage), needle)) {
				visible = append(visible, plugin)
			}
		}
		return visible
	}, nil)
	plugin := func(name string) core.AvailablePlugin {
		for _, plugin := range em.registry.Get().Value {
			if plugin.Name == name {
				return plugin
			}
		}
		return core.AvailablePlugin{Name: name}
	}
	back := func() {
		kit.IconButton(k, func() kit.IconButtonSpec {
			return kit.IconButtonSpec{ID: "back", Icon: "back", Tooltip: a.T("actionBack"), OnClick: a.leaveRegistry}
		})
	}
	header := func() {
		kit.PageHeader(k, func() string { return a.T("pluginsTitle") }, "", back,
			func() {
				a.refreshButton(k, "refresh", func() bool { return em.registry.Get().Loading }, func() { model.Registry.Load() })
			},
			func() {
				kit.Tip(k, kit.Button(k, func() kit.ButtonSpec {
					label, picked := a.T("planOpen"), len(a.planNames())
					if picked > 0 {
						label = a.T("planOpenPicked", "count", picked)
					}
					// The number of the plugins that are picked rolls as the person picks and unpicks them; with none the label says no number.
					return kit.ButtonSpec{
						ID: "plan", Kind: kit.TonalButton, Icon: "plan", Label: label, Count: func() int { return picked },
						OnClick: func() { a.askPlan(model) },
					}
				}), func() string {
					return a.T("navShortcut", "label", a.T("planTitle"), "keys", keysText(planMods, planKey))
				})
			},
			func() {
				a.keepOpener(openerSource, kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "custom", Kind: kit.TonalButton, Icon: "add", Label: a.T("pluginsAddCustom"), Disabled: a.readOnly(model),
						OnClick: a.askCustomPlugin,
					}
				}))
			},
		)
	}
	toolbar := func() {
		mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapM), s.Margin(0, registryInset, gapL, registryInset)).Children(func() {
			kit.SearchBar(k, func() kit.SearchBarSpec {
				return kit.SearchBarSpec{
					ID: "search", Hint: a.T("pluginsSearchHint"), Text: query, ClearTooltip: a.T("actionClose"),
					Ready: func(input mui.Element) { a.keepSearch(&a.pages.listSearch, input) },
				}
			}).Style(s.Width(func() float32 { return min(scaled(k, 420), a.pageWidth()-2*registryInset) }))
			kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
				selected := filter.Get()
				if selected == "" {
					selected = filterAll
				}
				return kit.ButtonGroupSpec{
					ID: "filter", Selected: selected, OnSelect: filter.Set,
					Segments: []kit.Segment{
						{Value: filterAll, Label: a.T("pluginsFilterAll")},
						{Value: filterOfficial, Label: a.T("pluginsFilterOfficial"), Icon: "verified"},
						{Value: filterCommunity, Label: a.T("pluginsFilterCommunity")},
					},
					MaxWidth: a.pageWidth() - 2*registryInset, Collapse: true,
				}
			})
		})
	}
	// The grid: as many columns as fit, each at most 340 dp wide, or as wide as text that is larger needs.
	columns := func() int {
		available := a.pageWidth() - 2*registryInset
		return max(1, int(math.Ceil(float64(available)/float64(scaled(k, cardMaxWidth)+cardGap))))
	}
	// The header and the toolbar are the first two rows of the list, whatever it holds below them: the grid, or the one row
	// that says why there is none, while the registry loads, when it failed to load and when nothing matches. A search field
	// that is made in another place is a new one, which has not the keyboard focus, so a query that matches nothing, or one
	// that is typed while the registry loads, would take it from the user.
	rows := mui.NewMemoFunc(func() []registryRow {
		list := []registryRow{{kind: "header"}, {kind: "toolbar"}}
		shown := visible.Get()
		switch {
		case !em.registry.Get().Has:
			return append(list, registryRow{kind: "loading"})
		case len(shown) == 0:
			return append(list, registryRow{kind: "empty"})
		}
		per := columns()
		for start := 0; start < len(shown); start += per {
			var names []string
			for _, plugin := range shown[start:min(start+per, len(shown))] {
				names = append(names, plugin.Name)
			}
			list = append(list, registryRow{kind: "cards", names: strings.Join(names, " "), per: per})
		}
		return list
	}, sameRows)
	kit.Pane(k, func() {
		// The cards settle in one row after another as the registry is shown (pages.Arrival): the first eight rows, which are rows of
		// cards, as large as the window is: where the processor draws it they are in their places at once.
		arrival := pages.Arrival{Heavy: true}
		var width listWidth
		width.sized(mui.List(rows, func(row registryRow) string {
			if row.kind == "cards" {
				return "row:" + strings.Fields(row.names)[0]
			}
			return row.kind
		}, func(row registryRow, _ mui.ListRow) {
			width.wide(func() {
				switch row.kind {
				case "header":
					header()
				case "toolbar":
					toolbar()
				case "loading":
					a.loadingOrError(k, func() string { return a.T("pluginsLoadError") }, func() error { return em.registry.Get().Err },
						func() { model.Registry.Load() })
				case "empty":
					kit.StatusMessage(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "notFound", Title: a.T("pluginsNoMatch")} })
				default:
					names, per := strings.Fields(row.names), row.per
					arrival.Hold(k, "cards", 0, func() {
						mui.Row().Style(s.Gap(cardGap), s.Align(s.Stretch), s.Margin(0, registryInset, cardGap, registryInset)).Children(func() {
							for column := range per {
								if column >= len(names) {
									mui.Box().Style(s.Grow(1), s.Basis(0))
									continue
								}
								name := names[column]
								a.pluginCard(k, model, func() core.AvailablePlugin { return plugin(name) }).
									Style(s.Grow(1), s.Basis(0), s.Height(func() float32 { return cardHeight + cardTextLines*(k.TextScale()-1) }))
							}
						})
					})
				}
			})
		}).Style(s.Grow(1)).TrackScroll(a.pages.pluginsList))
	}).Style(s.Grow(1))
}

// sourceOf is the repository of a plugin as owner/name, from its homepage.
func sourceOf(homepage string) string {
	parsed, err := url.Parse(homepage)
	if err != nil {
		return homepage
	}
	var segments []string
	for _, segment := range strings.Split(parsed.Path, "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	if len(segments) == 0 {
		return homepage
	}
	return strings.Join(segments, "/")
}

// pluginCard is a plugin of the registry, with the button that adds it.
func (a *App) pluginCard(k kit.Ctx, model *state.EnvModel, plugin func() core.AvailablePlugin) mui.Element {
	cs := k.Colors()
	first := mui.Untrack(plugin)
	name := first.Name
	installed := func() bool {
		for _, sdk := range a.mirror.env(model).installed.Get().Value {
			if sdk.Name == name {
				return true
			}
		}
		return false
	}
	adding := func() bool { return a.activeTask(model.ID(), vfox.OperationAddPlugin, name, "") != nil }
	children := func() {
		mui.Column().Style(s.Grow(1), s.Padding(gapL)).Children(func() {
			mui.Row().Style(s.Gap(gapM)).Children(func() {
				avatar(k, name, 44)
				mui.Column().Style(s.Grow(1), s.Shrink(1), s.Align(s.Start)).Children(func() {
					mui.Row().Style(s.Gap(gapXS)).Children(func() {
						kit.Line(k, name, kit.Emph(kit.TitleMedium), cs.OnSurface).Style(s.Shrink(1))
						mui.Show(func() bool { return plugin().Official }, func() {
							kit.Tip(k, kit.Icon(k, "verified", 18, cs.Primary, 1), func() string { return a.T("pluginsOfficial") })
						})
					})
					// The repository of a plugin of the community says whose it is; the official ones say it by their mark.
					mui.Show(func() bool { return !plugin().Official }, func() {
						kit.Line(k, func() string { return sourceOf(plugin().Homepage) }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant)
					})
				})
			})
			mui.Spacer()
			mui.Row().Children(func() {
				// Every card has these buttons: the tooltip of each says what it does, and its name which plugin it is of.
				kit.IconButton(k, func() kit.IconButtonSpec {
					tooltip := a.T("actionOpenHomepage")
					return kit.IconButtonSpec{
						ID: "homepage", Icon: "openInNew", Tooltip: tooltip, Name: tooltip + " " + name, Disabled: plugin().Homepage == "",
						OnClick: func() { a.openURL(plugin().Homepage) },
					}
				})
				kit.IconButton(k, func() kit.IconButtonSpec {
					picked := slices.Contains(a.planNames(), name)
					label := a.T("planPick")
					if picked {
						label = a.T("planUnpick")
					}
					return kit.IconButtonSpec{ID: "plan-pick", Icon: "plan", Tooltip: label, Name: label + " " + name, Selected: picked, OnClick: func() { a.togglePlan(name) }}
				})
				mui.Spacer()
				type button int
				before := button(-1)
				mui.DynamicOn(func() button {
					switch {
					case adding():
						return 1
					case installed():
						return 2
					}
					return 0
				}, func(b button) {
					was := before
					before = b
					switch b {
					case 1:
						kit.LoadingIndicator(k, func() kit.LoadingSpec {
							return kit.LoadingSpec{ID: "adding", Size: 40, Label: a.T("loading")}
						})
					case 2:
						// A check, which says that it is there; a press opens it. It is stamped on where the work ends in it.
						check := func() {
							kit.IconButton(k, func() kit.IconButtonSpec {
								tooltip := a.T("pluginsAdded")
								return kit.IconButtonSpec{
									ID: "added", Icon: "check", Tooltip: tooltip, Name: tooltip + " " + name,
									OnClick: func() { a.showSdk(name) },
								}
							})
						}
						if was == 1 {
							pages.Stamp(k, check)
						} else {
							check()
						}
					default:
						kit.IconButton(k, func() kit.IconButtonSpec {
							tooltip := a.T("pluginsAdd")
							return kit.IconButtonSpec{
								ID: "add", Icon: "add", Tooltip: tooltip, Name: tooltip + " " + name, Disabled: a.readOnly(model),
								OnClick: func() { a.queueIn(model)(model.Cli.AddPlugin(name, "", "")) },
							}
						})
					}
				})
			})
		})
	}
	return kit.Card(k, func() kit.CardSpec {
		background := cs.SurfaceContainer
		if installed() {
			background = cs.SurfaceContainerHighest
		}
		return kit.CardSpec{ID: "plugin:" + name, Color: background, Radius: kit.CornerLargeInc, Children: children}
	})
}
