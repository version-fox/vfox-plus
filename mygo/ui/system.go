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

// The page of the SDKs of the system: the SDKs besides those of vfox, by SDK,
// which the plugins find or other tools installed, to be linked one at a time or
// several at once, adding their plugins first where they are not added; and the
// plugins that could be added for the commands that are there
// (docs/en/dev/ui-spec.md#sdks-of-the-system).

import (
	"errors"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/installs"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// foundSDK is an SDK besides those of vfox, of the plugin that is added under
// plugin or that `vfox add` would add as it.
type foundSDK struct {
	plugin  string
	added   bool
	install state.OutsideInstall
}

// key tells the SDKs found apart.
func (f foundSDK) key() string { return f.plugin + "\x00" + f.install.Path }

// request links the SDK under the name proposed, or the next that vfox takes.
func (f foundSDK) request() state.LinkRequest {
	return state.LinkRequest{Names: f.install.LinkNames(), Path: f.install.Path}
}

// pick is the SDK as the pages plan the linking of a batch (pages.PlanLinks).
func (f foundSDK) pick() pages.LinkPick {
	return pages.LinkPick{Plugin: f.plugin, Added: f.added, Name: f.name(), Version: f.install.Version, Path: f.install.Path}
}

// name is the name that linking the SDK proposes first, empty where it has none.
func (f foundSDK) name() string {
	if names := f.request().Names; len(names) > 0 {
		return names[0]
	}
	return ""
}

// found are the SDKs that vfox can link, by SDK.
func found(snapshot state.SystemSDKs) []foundSDK {
	var list []foundSDK
	for _, sdk := range snapshot.Outside {
		for _, install := range sdk.Installs {
			if install.Linkable() {
				list = append(list, foundSDK{plugin: sdk.Plugin, added: sdk.Added, install: install})
			}
		}
	}
	return list
}

// systemPage is the page of the SDKs of the system.
func (a *App) systemPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	system := em.system
	// The plugins look, and the places that other tools install SDKs in are looked in, whenever there is something to look
	// for while the page shows what they find (state.SystemSDKs.Wanted), as on the overview: as the page opens, and again as
	// what was found goes or is out of date while vfox stays ready, as when another configuration of it answers. Each change
	// of what is known asks again, and the look starts only what is wanted. The view of the page runs once: what it asked for
	// as it opened alone left it empty once what was found went.
	mui.WatchFunc(func() bool { return em.vfox.Get().Availability == state.VfoxReady && system.Get().Wanted }, func(wanted, _ bool) {
		if wanted {
			model.System.Ensure()
		}
	}, nil)
	selected := func() []foundSDK { return a.selectedFound(found(system.Get())) }
	// The parts of the page settle in one after another as it is shown (pages.Arrival): the first eight, from below, and the others are
	// where they are. What comes after the page was shown, as the look of a plugin ends, is in its place at once.
	arrival := &pages.Arrival{Heavy: true}
	kit.Pane(k, func() {
		mui.ScrollView().Style(s.Grow(1)).Children(func() {
			back := func() {
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{ID: "back", Icon: "back", Tooltip: a.T("actionBack"), OnClick: a.leaveSystem}
				})
			}
			scanning := func() {
				mui.Show(func() bool { return system.Get().Scanning }, func() {
					kit.LoadingIndicator(k, func() kit.LoadingSpec {
						return kit.LoadingSpec{ID: "system-scanning", Size: 40, Label: a.T("systemScanning")}
					})
				}, func() {
					a.refreshButton(k, "system-refresh", func() bool { return false }, func() { model.System.Rescan() })
				})
			}
			kit.PageHeader(k, func() string { return a.T("systemTitle") }, "", back, scanning)
			kit.ContentWidth(k, 840, func() {
				mui.Column().Style(s.Padding(0, gapXL, gapXXL, gapXL)).Children(func() { a.systemBody(k, model, arrival) })
			})
		})
		mui.Show(func() bool { return len(selected()) > 0 }, func() { a.selectionBar(k, model, selected) })
	}).Style(s.Grow(1))
}

// selectionBar is the toolbar at the foot of the page while SDKs are selected,
// which links them however far the list is scrolled.
func (a *App) selectionBar(k kit.Ctx, model *state.EnvModel, selected func() []foundSDK) {
	cs := k.Colors()
	bar := mui.Row().Style(s.Justify(s.Center), s.Padding(gapS, gapXL, gapM, gapXL), s.NoShrink(true))
	// The snack bars keep above the toolbar, whose buttons they would cover, as long as it is there: it is the room that
	// they leave at the bottom of the window (kit.Env.SnackbarRoom). Its height, the dock under it and the size of the
	// window move it, and the layout that they made places it.
	env, root, size := a.env, mui.Current().Root(), bar.Size()
	mui.Watch(func() float32 {
		_, _ = env.Dock.Get(), a.size.Get()
		if size.Get().Height == 0 {
			return 0
		}
		return root.LayoutBounds().H - bar.LayoutBounds().Y
	}, func(room, _ float32) { env.SnackbarRoom.Set(room) })
	mui.OnCleanup(func() { env.SnackbarRoom.Set(0) })
	bar.Children(func() {
		mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS), s.Align(s.Center), s.Justify(s.Center), s.Shrink(1), s.Padding(gapS, gapM),
			s.Radius(kit.CornerExtraLarge), k.Background(cs.SurfaceContainerHigh), k.Elevation(2)).Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "system-clear", Kind: kit.TextButton, Label: a.T("systemSelectNone"), OnClick: func() {
					a.pages.systemSelected.Set(nil)
				}}
			})
			kit.Button(k, func() kit.ButtonSpec {
				chosen := len(selected())
				return kit.ButtonSpec{
					ID: "system-link", Kind: kit.FilledButton, Icon: "link", Label: a.T("systemLinkSelected", "count", chosen),
					Count: func() int { return chosen }, Disabled: a.readOnly(model),
					OnClick: func() { a.askLinkSelected(model, mui.Untrack(selected)) },
				}
			})
		})
	})
}

// selectedFound are the SDKs of list that the person selected, which a binding follows.
func (a *App) selectedFound(list []foundSDK) []foundSDK {
	var selected []foundSDK
	chosen := a.pages.systemSelected.Get()
	for _, f := range list {
		if chosen[f.key()] {
			selected = append(selected, f)
		}
	}
	return selected
}

// selectFound selects or leaves the SDK of key.
func (a *App) selectFound(key string, chosen bool) {
	selected := maps.Clone(a.pages.systemSelected.Peek())
	if selected == nil {
		selected = map[string]bool{}
	}
	selected[key] = chosen
	a.pages.systemSelected.Set(selected)
}

// unselect leaves the SDKs of keys.
func (a *App) unselect(keys ...string) {
	selected := maps.Clone(a.pages.systemSelected.Peek())
	for _, key := range keys {
		delete(selected, key)
	}
	a.pages.systemSelected.Set(selected)
}

// systemBody is what the page of the SDKs of the system holds.
func (a *App) systemBody(k kit.Ctx, model *state.EnvModel, arrival *pages.Arrival) {
	cs := k.Colors()
	system := a.mirror.env(model).system
	mui.Show(func() bool { return system.Get().Err != nil }, func() {
		arrival.Hold(k, "system", 0, func() {
			kit.ListGroup(k, func() []kit.ListItemSpec {
				return []kit.ListItemSpec{{
					ID: "system-error", Title: a.T("sdksLoadError"), Subtitle: a.errorText(system.Get().Err), SubtitleLines: 3, Leading: icon(k, "error"),
					Trailing: func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "system-retry", Kind: kit.TonalButton, Label: a.T("actionRetry"), OnClick: func() { model.System.Rescan() }}
						})
					},
				}}
			})
		})
	}, func() {
		looking := func() ([]string, bool) {
			snapshot := system.Get()
			var looking []string
			troubled := false
			for _, plugin := range snapshot.Plugins {
				switch plugin.State {
				case state.DetectionRunning, state.DetectionPending:
					looking = append(looking, plugin.Plugin)
				case state.DetectionUnsupported, state.DetectionFailed:
					troubled = true
				}
				troubled = troubled || len(plugin.Skipped) > 0
			}
			return looking, troubled
		}
		mui.Show(func() bool {
			names, _ := looking()
			snapshot := system.Get()
			return len(names) > 0 || snapshot.Scanning && len(snapshot.Outside) == 0
		}, func() {
			arrival.Hold(k, "system", 0, func() {
				kit.Label(k, func() string {
					names, _ := looking()
					if len(names) > 0 && len(names) <= 4 {
						return a.T("systemScanningPlugins", "names", strings.Join(names, ", "))
					}
					return a.T("systemScanning")
				}, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(s.Margin(0, gapL, gapS, gapL))
			})
		})
		mui.Show(func() bool { snapshot := system.Get(); return len(snapshot.Outside) == 0 && !snapshot.Scanning }, func() {
			none := func() bool { return len(system.Get().Plugins) == 0 }
			arrival.Hold(k, "system", 0, func() {
				kit.StatusMessage(k, func() kit.StatusSpec {
					spec := kit.StatusSpec{Icon: "detect", Shape: shapes.ShapeClover4, Title: a.T("systemNothing")}
					if none() {
						spec.Actions = []func(){func() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{ID: "system-add", Kind: kit.FilledButton, Icon: "add", Label: a.T("navAddPlugin"), OnClick: a.showRegistry}
							})
						}}
					}
					return spec
				}).Style(s.Margin(func() s.Edges {
					if _, troubled := looking(); troubled {
						return s.Pad(gapS, 0)
					}
					return s.Pad(gapXL, 0)
				}))
			})
		})
		a.systemFound(k, model, arrival)
		a.systemSuggestions(k, model, arrival)
		a.systemWithoutLook(k, model, arrival)
		a.systemSkipped(k, model, arrival)
	})
}

// systemSources are the sources of the installs and how many each has, in the
// order in which they first appear.
func systemSources(outside []state.OutsideSDK) (ids []string, counts map[string]int) {
	counts = map[string]int{}
	for _, sdk := range outside {
		for _, install := range sdk.Installs {
			for _, id := range install.Sources {
				if counts[id] == 0 {
					ids = append(ids, id)
				}
				counts[id]++
			}
		}
	}
	return ids, counts
}

// sourceName is the name of a source of installs in the language of the
// application.
func (a *App) sourceName(id string) string {
	if name, ok := installs.SourceName(id); ok {
		return name
	}
	switch id {
	case installs.SourceSystem:
		return a.T("sourceSystem")
	case installs.SourceManual:
		return a.T("sourceManual")
	case installs.SourceInstaller:
		return a.T("sourceInstaller")
	}
	return a.T("sourcePlugin")
}

// shownSources is how many chips of sources the filter shows before it folds the
// rest away.
const shownSources = 5

// sourceFilter is the row of chips that narrows the installs to those of one
// source, where they have several: those of the most installs first, and the rest
// once the person asks for them.
func (a *App) sourceFilter(k kit.Ctx, model *state.EnvModel) {
	system := a.mirror.env(model).system
	sources := func() ([]string, map[string]int) {
		ids, counts := systemSources(system.Get().Outside)
		slices.SortStableFunc(ids, func(x, y string) int { return counts[y] - counts[x] })
		return ids, counts
	}
	shown := func() []string {
		ids, _ := sources()
		chosen := a.chosenSource(model)
		shown := ids
		// One more chip than those folded away would save no room.
		if folds := len(ids) > shownSources+1; folds && !a.pages.systemAllSources.Get() {
			shown = ids[:shownSources]
			if chosen != "" && !slices.Contains(shown, chosen) {
				shown = append(slices.Clone(shown), chosen)
			}
		}
		return shown
	}
	mui.Show(func() bool { ids, _ := sources(); return len(ids) >= 2 }, func() {
		mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapS), s.Margin(0, 0, gapS, 0)).Role(mui.RoleGroup).
			Label(func() string { return a.T("systemSourceFilter") }).Children(func() {
			kit.FilterChip(k, func() kit.ChipSpec {
				return kit.ChipSpec{
					ID: "source-all", Label: a.T("systemAllSources"), Selected: a.chosenSource(model) == "",
					OnClick: func() { a.pages.systemSource.Set("") },
				}
			})
			mui.For(shown, func(id string) string { return id }, func(id string) {
				kit.FilterChip(k, func() kit.ChipSpec {
					_, counts := sources()
					name := a.sourceName(id)
					return kit.ChipSpec{
						// The number of the installs of the source rolls as the scan finds more or fewer. The label says it as every counted
						// label does, through the message, so that a thousand reads "1,234" in the language of the window. A name with a
						// digit in it, as the id of a source of a profile of the person may have, holds a number of its own: the kit takes the
						// count to be the one number of the label that writes it, so that where the name writes it too ("jdk8 8") the label
						// is a line of words until the count is another.
						ID: "source:" + id, Label: a.T("systemSourceChip", "name", name, "count", counts[id]),
						Count: func() int { return counts[id] }, Selected: a.chosenSource(model) == id,
						OnClick: func() {
							if a.pages.systemSource.Peek() == id {
								a.pages.systemSource.Set("")
								return
							}
							a.pages.systemSource.Set(id)
						},
					}
				})
			})
			mui.Show(func() bool { ids, _ := sources(); return len(ids) > shownSources+1 }, func() {
				kit.Button(k, func() kit.ButtonSpec {
					ids, _ := sources()
					// The number of the sources that are not shown rolls as sources are found; the label that folds them again says none.
					label, more := a.T("systemFewerSources"), -1
					if !a.pages.systemAllSources.Get() {
						more = len(ids) - len(shown())
						label = a.T("systemMoreSources", "count", more)
					}
					return kit.ButtonSpec{ID: "source-more", Kind: kit.TextButton, Label: label, Count: func() int { return more }, OnClick: func() {
						a.pages.systemAllSources.Set(!a.pages.systemAllSources.Peek())
					}}
				})
			})
		})
	})
}

// chosenSource is the source whose installs the page shows, empty for all, which a binding follows.
func (a *App) chosenSource(model *state.EnvModel) string {
	_, counts := systemSources(a.mirror.env(model).system.Get().Outside)
	if chosen := a.pages.systemSource.Get(); counts[chosen] > 0 {
		return chosen
	}
	return ""
}

// shownOutside are the SDKs whose installs the page shows, each with those of the source chosen, which a binding follows.
func (a *App) shownOutside(model *state.EnvModel) []state.OutsideSDK {
	source := a.chosenSource(model)
	var shown []state.OutsideSDK
	for _, sdk := range a.mirror.env(model).system.Get().Outside {
		kept := sdk
		kept.Installs = slices.DeleteFunc(slices.Clone(sdk.Installs), func(install state.OutsideInstall) bool {
			return source != "" && !slices.Contains(install.Sources, source)
		})
		if len(kept.Installs) > 0 {
			shown = append(shown, kept)
		}
	}
	return shown
}

// systemFound lists the installs besides those of vfox, by SDK; a press selects
// one that can be linked.
func (a *App) systemFound(k kit.Ctx, model *state.EnvModel, arrival *pages.Arrival) {
	system := a.mirror.env(model).system
	linkable := func() []foundSDK {
		var linkable []foundSDK
		for _, sdk := range a.shownOutside(model) {
			for _, install := range sdk.Installs {
				if install.Linkable() {
					linkable = append(linkable, foundSDK{plugin: sdk.Plugin, added: sdk.Added, install: install})
				}
			}
		}
		return linkable
	}
	all := func() bool { list := linkable(); return len(list) > 0 && len(a.selectedFound(list)) == len(list) }
	mui.Show(func() bool {
		return slices.ContainsFunc(system.Get().Outside, func(sdk state.OutsideSDK) bool { return len(sdk.Installs) > 0 })
	}, func() {
		// The filter and the title of the group come in as one part, and each SDK, with its title and its installs, as another.
		arrival.Hold(k, "system", 0, func() {
			a.sourceFilter(k, model)
			kit.GroupHeader(k, func() string { return a.T("systemFound") }, func() {
				// Said once, for every SDK in such a folder, where it is looked for.
				mui.Show(func() bool {
					return slices.ContainsFunc(a.shownOutside(model), func(sdk state.OutsideSDK) bool {
						return slices.ContainsFunc(sdk.Installs, func(install state.OutsideInstall) bool { return install.Shared })
					})
				}, func() {
					kit.Tip(k, kit.Icon(k, "info", 24, k.Colors().OnSurfaceVariant, 0), func() string { return a.T("systemSharedNote") }).
						Style(s.Margin(0, gapS, 0, 0))
				})
				mui.Show(func() bool { return len(linkable()) > 0 }, func() {
					kit.Button(k, func() kit.ButtonSpec {
						label := a.T("systemSelectAll")
						if all() {
							label = a.T("systemSelectNone")
						}
						return kit.ButtonSpec{ID: "system-select-all", Kind: kit.TextButton, Label: label, OnClick: func() {
							every := mui.Untrack(all)
							for _, f := range mui.Untrack(linkable) {
								a.selectFound(f.key(), !every)
							}
						}}
					})
				})
			})
		})
		plugins := func() []string {
			var names []string
			for _, sdk := range a.shownOutside(model) {
				names = append(names, sdk.Plugin)
			}
			return names
		}
		mui.For(plugins, func(plugin string) string { return plugin }, func(plugin string) {
			arrival.Hold(k, "system", 0, func() {
				a.systemSDK(k, model, func() state.OutsideSDK {
					for _, sdk := range a.shownOutside(model) {
						if sdk.Plugin == plugin {
							return sdk
						}
					}
					return state.OutsideSDK{Plugin: plugin}
				})
			})
		})
	})
}

// systemSDK lists the installs of an SDK under its plugin, with what adds it and
// links them all.
func (a *App) systemSDK(k kit.Ctx, model *state.EnvModel, sdk func() state.OutsideSDK) {
	plugin := mui.Untrack(sdk).Plugin
	linkable := func() []foundSDK {
		now := sdk()
		var linkable []foundSDK
		for _, install := range now.Installs {
			if install.Linkable() {
				linkable = append(linkable, foundSDK{plugin: now.Plugin, added: now.Added, install: install})
			}
		}
		return linkable
	}
	adding := func() bool { return a.activeTask(model.ID(), vfox.OperationAddPlugin, plugin, "") != nil }
	// What acts on the SDK as a whole; each install has its own button.
	type act int
	const (
		none act = iota
		busy
		addAll
		addHeader
		linkAll
	)
	action := func() {
		mui.DynamicOn(func() act {
			now, count := sdk(), len(linkable())
			switch {
			case adding():
				return busy
			case !now.Added && count > 1:
				return addAll
			case !now.Added && count == 0:
				return addHeader
			case now.Added && count > 1:
				return linkAll
			}
			return none
		}, func(now act) {
			switch now {
			case busy:
				kit.LoadingIndicator(k, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "adding:" + plugin, Size: 40, Label: a.T("systemAdding", "name", plugin)}
				})
			case addAll:
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "add-all:" + plugin, Kind: kit.TextButton, Icon: "add", Label: a.T("systemAddAndLinkAll"),
						OnClick: func() { a.addAndLink(model, plugin, mui.Untrack(linkable)) },
					}
				})
			case addHeader:
				a.addPluginButton(k, model, "add-header:"+plugin, plugin, kit.TextButton)
			case linkAll:
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "link-all:" + plugin, Kind: kit.TextButton, Icon: "link", Label: a.T("systemLinkAll"), Disabled: a.readOnly(model),
						OnClick: func() { a.askLinkSelected(model, mui.Untrack(linkable)) },
					}
				})
			}
		})
	}
	a.sdkHeader(k, func() string {
		title := plugin
		if !sdk().Added {
			title += " · " + a.T("systemNotAdded")
		}
		return title
	}, action)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		now := sdk()
		items := make([]kit.ListItemSpec, len(now.Installs))
		for i, install := range now.Installs {
			items[i] = a.installItem(k, model, foundSDK{plugin: now.Plugin, added: now.Added, install: install}, adding, true, nil)
		}
		return items
	})
}

// narrowPage tells whether a page of the whole width is narrower than an item that keeps its buttons beside its text,
// which a binding follows.
func (a *App) narrowPage() bool { return a.pageWidth() < a.wrapItemWidth() }

// sdkHeader is the header of the installs of an SDK, whose action moves below the
// title in a narrow page, where its items wrap, too.
func (a *App) sdkHeader(k kit.Ctx, title func() string, action func()) {
	cs := k.Colors()
	mui.DynamicOn(a.narrowPage, func(narrow bool) {
		header := mui.Row().Style(s.Align(s.Center))
		if narrow {
			header = mui.Column().Style(s.Align(s.Start))
		}
		header.Style(s.Gap(gapS), s.Padding(gapXL, gapXS, gapS, gapL)).Children(func() {
			label := kit.Label(k, title, kit.Type(kit.TitleSmall), cs.Primary, kit.Breakable(), kit.Heading()).Role(mui.RoleHeading).Level(2)
			if !narrow {
				label.Style(s.Grow(1), s.Shrink(1))
			}
			if action != nil {
				action()
			}
		})
	})
}

// foundNow is f as snapshot has it, or f where it has it no more.
func foundNow(snapshot state.SystemSDKs, f foundSDK) foundSDK {
	for _, sdk := range snapshot.Outside {
		if sdk.Plugin != f.plugin {
			continue
		}
		for _, install := range sdk.Installs {
			if install.Path == f.install.Path {
				return foundSDK{plugin: sdk.Plugin, added: sdk.Added, install: install}
			}
		}
	}
	return f
}

// installItem is an install besides those of vfox, with what links it, or, for
// one in a folder of other programs, what installs its version with vfox. adding,
// if set, says that its plugin is being added, which the button follows, as the
// page says it. One that is selectable is selected by a press; chosen, if set, runs
// before what its button does. A binding makes it.
func (a *App) installItem(k kit.Ctx, model *state.EnvModel, f foundSDK, adding func() bool, selectable bool, chosen func()) kit.ListItemSpec {
	cs := k.Colors()
	// The install as it is now: its plugin may come to be added while the row stays, as by the button of another of its
	// installs.
	system := a.mirror.env(model).system
	now := func() foundSDK { return foundNow(system.Get(), f) }
	version := f.install.Version
	if version == "" {
		version = a.T("systemUnknownVersion")
	}
	title := f.plugin + " " + version
	// The plugin that finds an install is the usual source and says nothing: the others are named.
	var sources []string
	for _, id := range f.install.Sources {
		if id != installs.SourcePlugin {
			sources = append(sources, a.sourceName(id))
		}
	}
	parts := []string{f.install.Path}
	if len(sources) > 0 {
		parts = append(parts, strings.Join(sources, a.T("listSeparator")))
	}
	if f.install.Note != "" {
		parts = append(parts, f.install.Note)
	}
	if f.install.Shared {
		parts = append(parts, a.T("systemSharedFolder"))
	}
	subtitle := strings.Join(parts, " · ")
	wrap := a.narrowPage() || !selectable && a.itemWraps()
	act := func(do func()) func() {
		return func() {
			if chosen != nil {
				chosen()
			}
			do()
		}
	}
	if f.install.Shared {
		item := kit.ListItemSpec{
			ID: "shared:" + f.key(), Title: title, Subtitle: subtitle, SubtitleLines: 4, Wrap: wrap,
			Leading: func(func() kit.Color) { kit.Icon(k, "info", 24, cs.OnSurfaceVariant, 0) },
		}
		// Where the plugin is not added, the header of its SDK adds it.
		if f.added {
			item.Trailing = func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "install-with-vfox:" + f.key(), Kind: kit.TextButton, Icon: "install", Label: a.T("systemInstallWithVfox"),
						OnClick: act(func() { a.installWithVfox(f.plugin, f.install.Version) }),
					}
				})
			}
		}
		return item
	}
	selected := func() bool { return selectable && a.pages.systemSelected.Get()[f.key()] }
	key := f.key()
	// What stands at the end: the button that links the install, the one that adds its plugin first, or nothing while the
	// plugin is being added.
	type button int
	const (
		none button = iota
		link
		addAndLink
	)
	end := func() button {
		switch {
		case now().added:
			return link
		case adding == nil || !adding():
			return addAndLink
		}
		return none
	}
	item := kit.ListItemSpec{
		ID: "system:" + key, Title: title, Subtitle: subtitle, SubtitleLines: 4, Selected: selected(), Wrap: wrap,
		Leading: func(func() kit.Color) {
			mui.Show(selected, func() {
				kit.Icon(k, "current", 40, cs.Primary, 1)
			}, func() { avatar(k, f.plugin, 40) })
		},
	}
	if end() != none {
		item.Trailing = func() {
			mui.DynamicOn(end, func(b button) {
				switch b {
				case link:
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "link:" + key, Kind: kit.TonalButton, Icon: "link", Label: a.T("detectLink"), Disabled: a.readOnly(model),
							OnClick: act(func() { a.linkOne(model, mui.Untrack(now)) }),
						}
					})
				case addAndLink:
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "add-link:" + key, Kind: kit.TonalButton, Icon: "add", Label: a.T("systemAddAndLink"), Disabled: a.readOnly(model),
							OnClick: act(func() { a.addAndLink(model, f.plugin, []foundSDK{mui.Untrack(now)}) }),
						}
					})
				}
			})
		}
	}
	if selectable {
		item.Name = a.T("systemSelect", "name", title) + ", " + subtitle
		item.OnClick = func() { a.selectFound(key, !mui.Untrack(selected)) }
	}
	return item
}

// activeAdding reports whether the plugin is being added to the environment of model, which a binding follows.
func (a *App) activeAdding(model *state.EnvModel, plugin string) bool {
	return a.activeTask(model.ID(), vfox.OperationAddPlugin, plugin, "") != nil
}

// addPluginButton adds the plugin of the registry called plugin, and shows that
// it is being added meanwhile.
func (a *App) addPluginButton(k kit.Ctx, model *state.EnvModel, id, plugin string, kind kit.ButtonKind) {
	mui.Show(func() bool { return a.activeAdding(model, plugin) }, func() {
		kit.LoadingIndicator(k, func() kit.LoadingSpec {
			return kit.LoadingSpec{ID: id, Size: 40, Label: a.T("systemAdding", "name", plugin)}
		})
	}, func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: id, Kind: kind, Icon: "add", Label: a.T("systemAddPlugin"), Disabled: a.readOnly(model),
				OnClick: func() {
					command, err := model.Cli.AddPlugin(plugin, "", "")
					a.runIn(model, command, err)
				},
			}
		})
	})
}

// installWithVfox shows the versions of plugin that vfox can install, those that
// version names.
func (a *App) installWithVfox(plugin, version string) {
	a.showSdk(plugin)
	d := a.detailFor(plugin)
	d.controller.SetQuery(version)
	a.browse(d)
}

// systemSuggestions lists the plugins that could be added for the commands that
// are there, of which no install was found.
func (a *App) systemSuggestions(k kit.Ctx, model *state.EnvModel, arrival *pages.Arrival) {
	system := a.mirror.env(model).system
	items := func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for _, sdk := range system.Get().Outside {
			if sdk.Added || len(sdk.Installs) > 0 {
				continue
			}
			commands := make([]string, len(sdk.Commands))
			for i, c := range sdk.Commands {
				commands[i] = c.Name + " (" + c.Path + ")"
			}
			plugin := sdk.Plugin
			items = append(items, kit.ListItemSpec{
				ID: "suggestion:" + plugin, Title: plugin, Wrap: a.narrowPage(),
				Subtitle: a.T("systemSuggestion", "commands", strings.Join(commands, ", ")), SubtitleLines: 3,
				Leading:  func(func() kit.Color) { avatar(k, plugin, 40) },
				Trailing: func() { a.addPluginButton(k, model, "add:"+plugin, plugin, kit.TonalButton) },
			})
		}
		return items
	}
	mui.Show(func() bool { return len(items()) > 0 }, func() {
		arrival.Hold(k, "system", 0, func() {
			kit.GroupHeader(k, func() string { return a.T("systemSuggestions") }, nil)
			kit.ListGroup(k, items)
		})
	})
}

// systemWithoutLook lists the plugins that cannot look, whose SDKs are linked by
// hand, and those whose look failed.
func (a *App) systemWithoutLook(k kit.Ctx, model *state.EnvModel, arrival *pages.Arrival) {
	system := a.mirror.env(model).system
	manual := func(name string) func() {
		return func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "manual:" + name, Kind: kit.TextButton, Icon: "folder", Label: a.T("systemLinkFolder"), Disabled: a.readOnly(model),
					OnClick: func() { a.askLinkPath(name) },
				}
			})
		}
	}
	items := func(wanted state.DetectionState) []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for _, plugin := range system.Get().Plugins {
			if plugin.State != wanted {
				continue
			}
			name := plugin.Plugin
			switch wanted {
			case state.DetectionUnsupported:
				items = append(items, kit.ListItemSpec{
					ID: "unsupported:" + name, Title: name, Wrap: a.narrowPage(),
					Leading: func(func() kit.Color) { avatar(k, name, 40) }, Trailing: manual(name),
				})
			}
		}
		return items
	}
	// The plugins whose look failed are told together: one card for each message that they share, with the names under it, and one
	// retry for all, as the same command that vfox could not run fails for all of them.
	failedAll := func() []state.PluginDetection {
		var failed []state.PluginDetection
		for _, plugin := range system.Get().Plugins {
			if plugin.State == state.DetectionFailed {
				failed = append(failed, plugin)
			}
		}
		return failed
	}
	failed := func() []kit.ListItemSpec {
		var messages []string
		names := map[string][]string{}
		for _, plugin := range failedAll() {
			message := a.vfoxDetectError(plugin.Err)
			if _, seen := names[message]; !seen {
				messages = append(messages, message)
			}
			names[message] = append(names[message], plugin.Plugin)
		}
		var items []kit.ListItemSpec
		for _, message := range messages {
			items = append(items, kit.ListItemSpec{
				ID: "failed:" + message, Title: strings.Join(names[message], ", "), Subtitle: message, SubtitleLines: 3, Tone: kit.ToneError,
				Leading: icon(k, "error"),
			})
		}
		return items
	}
	unsupported := func() []kit.ListItemSpec { return items(state.DetectionUnsupported) }
	mui.Show(func() bool { return len(failed()) > 0 }, func() {
		arrival.Hold(k, "system", 0, func() {
			kit.GroupHeader(k, func() string { return a.T("systemFailed") }, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "retry-failed", Kind: kit.TonalButton, Icon: "retry", Label: a.T("actionRetry"),
						OnClick: func() {
							for _, plugin := range failedAll() {
								name := plugin.Plugin
								go func() { _, _ = model.System.Detect(name) }()
							}
						},
					}
				})
			})
			kit.ListGroup(k, failed)
		})
	})
	mui.Show(func() bool { return len(unsupported()) > 0 }, func() {
		arrival.Hold(k, "system", 0, func() {
			kit.GroupHeader(k, func() string { return a.T("systemUnsupported") }, nil)
			kit.ListGroup(k, unsupported)
		})
	})
}

// systemSkipped lists what the plugins find and vfox leaves out, with why.
func (a *App) systemSkipped(k kit.Ctx, model *state.EnvModel, arrival *pages.Arrival) {
	system := a.mirror.env(model).system
	items := func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for _, plugin := range system.Get().Plugins {
			for _, skipped := range plugin.Skipped {
				items = append(items, a.skippedItem(k, plugin.Plugin, skipped))
			}
		}
		return items
	}
	mui.Show(func() bool { return len(items()) > 0 }, func() {
		arrival.Hold(k, "system", 0, func() {
			kit.GroupHeader(k, func() string { return a.T("systemSkipped") }, nil)
			kit.ListGroup(k, items)
		})
	})
}

// skippedItem is an SDK that vfox leaves out, with why. A binding makes it.
func (a *App) skippedItem(k kit.Ctx, plugin string, skipped vfox.SkippedInstall) kit.ListItemSpec {
	why := skipped.Message
	switch skipped.Reason {
	case vfox.SkipInstalled:
		why = a.T("systemSkippedInstalled", "version", skipped.Existing)
	case vfox.SkipLinked:
		why = a.T("systemSkippedLinked", "version", skipped.Existing)
	case vfox.SkipAlias:
		why = a.T("systemSkippedAlias", "version", skipped.Version)
	}
	// Why is an icon on the row, which says it in words under the pointer, and what is left is where it is.
	reason := "info"
	switch skipped.Reason {
	case vfox.SkipInstalled:
		reason = "current"
	case vfox.SkipLinked:
		reason = "link"
	case vfox.SkipAlias:
		reason = "alias"
	}
	return kit.ListItemSpec{
		ID: "skipped:" + plugin + "@" + skipped.Version + skipped.Path, Title: plugin + " " + skipped.Version, Subtitle: skipped.Path,
		Name: plugin + " " + skipped.Version + ", " + why, Tip: why,
		Leading: func(func() kit.Color) { avatar(k, plugin, 40) },
		Trailing: func() {
			kit.Tip(k, kit.Icon(k, reason, 24, k.Colors().OnSurfaceVariant, 0), func() string { return why })
		},
	}
}

// linkOne links an SDK found under the name proposed, and asks for another name
// where that one cannot be linked, or only says why once the pages show another
// environment; the plugin of one that is not added is added first.
func (a *App) linkOne(model *state.EnvModel, f foundSDK) {
	if model.Vfox.Availability() == state.VfoxOutdated {
		a.notifyOf(model, a.T("environmentReadOnly"))
		return
	}
	if !f.added {
		a.addAndLink(model, f.plugin, []foundSDK{f})
		return
	}
	request := f.request()
	if len(request.Names) == 0 {
		// The person names the version, where no name can be proposed.
		a.askLink(model, f.plugin, "", f.install.Path, a.T("installNameInvalid"))
		return
	}
	name := request.Names[0]
	// Where the name is refused, the next that is asked for is not the version,
	// which is installed where the computer proposed another.
	other := name + "-system"
	if i := slices.IndexFunc(request.Names[1:], func(n string) bool { return n != f.install.Version }); i >= 0 {
		other = request.Names[1+i]
	}
	go func() {
		task, err := model.Link(f.plugin, name, f.install.Path, false)
		a.post(func() {
			var problem *state.LinkNameError
			switch {
			case errors.As(err, &problem) && a.model().ID() != model.ID():
				// The dialog would ask for a link into the environment that the pages have left, over those of another one:
				// why it is not linked is only said.
				a.notifyOf(model, a.linkProblem(problem))
			case errors.As(err, &problem):
				a.askLink(model, f.plugin, other, f.install.Path, a.linkProblem(problem))
			case err != nil:
				a.notifyOf(model, a.describeError(err))
			default:
				a.unselect(f.key())
				if stillGoing(task) {
					a.notify(a.T("systemLinked", "count", 1))
				}
			}
		})
	}()
}

// addAndLink adds the plugin, then links the SDKs of list as its versions.
func (a *App) addAndLink(model *state.EnvModel, plugin string, list []foundSDK) {
	if model.Vfox.Availability() == state.VfoxOutdated {
		a.notifyOf(model, a.T("environmentReadOnly"))
		return
	}
	requests := make([]state.LinkRequest, len(list))
	for i, f := range list {
		requests[i] = f.request()
	}
	_, err := model.AddAndLink(plugin, requests, func(linked int, queued []*state.VfoxTask, problems []error) {
		a.post(func() { a.sayQueued(model, linked, queued, problems) })
	})
	if err != nil {
		a.notifyOf(model, a.describeError(err))
		return
	}
	for _, f := range list {
		a.unselect(f.key())
	}
	a.notify(a.T("systemAdding", "name", plugin))
}

// stillGoing reports whether task has not ended. That a task was queued is only news until then: said later, it would take the
// place of the snack bar that says how the task ended.
func stillGoing(task *state.VfoxTask) bool {
	status := task.Status()
	return status == state.TaskQueued || status == state.TaskRunning
}

// sayQueued is notifyLinked for the links that tasks do: where all of them have ended and none was refused, their own snack
// bars have said it, and this one would take their place (see stillGoing).
func (a *App) sayQueued(model *state.EnvModel, linked int, tasks []*state.VfoxTask, problems []error) {
	if len(problems) > 0 || slices.ContainsFunc(tasks, stillGoing) {
		a.notifyLinked(model, linked, problems)
	}
}

// notifyLinked says how many links were queued in the environment of model, and why others were not, which is named where
// some were not.
func (a *App) notifyLinked(model *state.EnvModel, linked int, problems []error) {
	if len(problems) == 0 {
		a.notify(a.linkedText(linked, problems))
		return
	}
	a.notifyOf(model, a.linkedText(linked, problems))
}

// linkedText says how many links were queued, and why others were not.
func (a *App) linkedText(linked int, problems []error) string {
	said := a.T("systemLinked", "count", linked)
	for _, err := range problems {
		var problem *state.LinkNameError
		var about *subjectError
		switch {
		case errors.As(err, &problem):
			said += " · " + a.linkProblem(problem)
		case errors.As(err, &about):
			said += " · " + about.subject + ": " + a.describeError(about.err)
		default:
			said += " · " + a.describeError(err)
		}
	}
	return said
}

// subjectError is an error about one of several things that were done at once, which it names.
type subjectError struct {
	subject string
	err     error
}

func (e *subjectError) Error() string { return e.subject + ": " + e.err.Error() }

func (e *subjectError) Unwrap() error { return e.err }

// askLinkSelected asks whether the SDKs selected are to be linked, adding their
// plugins first where they are not added, and links them one at a time.
func (a *App) askLinkSelected(model *state.EnvModel, list []foundSDK) {
	if model.Vfox.Availability() == state.VfoxOutdated {
		a.notifyOf(model, a.T("environmentReadOnly"))
		return
	}
	// What the question says, and which plugins are added first, are what the phone says and does (pages.PlanLinks).
	picks := make([]pages.LinkPick, len(list))
	for i, f := range list {
		picks[i] = f.pick()
	}
	plan := pages.PlanLinks(picks)
	a.confirm("link-selected", confirmation{
		Icon: "link", Title: func() string { return plan.Title(a.T) },
		Body:         func() string { return plan.Body(a.T) },
		ConfirmLabel: a.says("linkConfirm"),
		OnConfirm: func() {
			for _, plugin := range plan.Adding {
				a.addAndLink(model, plugin, slices.DeleteFunc(slices.Clone(list), func(f foundSDK) bool { return f.plugin != plugin }))
			}
			added := slices.DeleteFunc(slices.Clone(list), func(f foundSDK) bool { return !f.added })
			if len(added) == 0 {
				return
			}
			go func() {
				queued := 0
				var problems []error
				var keys []string
				var tasks []*state.VfoxTask
				for _, f := range added {
					task, err := model.LinkFirst(f.plugin, f.request())
					if err != nil {
						var problem *state.LinkNameError
						// What went wrong is said on the main thread, in the language of the window.
						if !errors.As(err, &problem) {
							err = &subjectError{subject: f.plugin + "@" + f.name(), err: err}
						}
						problems = append(problems, err)
						continue
					}
					queued++
					tasks = append(tasks, task)
					keys = append(keys, f.key())
				}
				a.post(func() {
					a.unselect(keys...)
					a.sayQueued(model, queued, tasks, problems)
				})
			}()
		},
	})
}

// linkProblem says why a name cannot be linked.
func (a *App) linkProblem(problem *state.LinkNameError) string {
	name := problem.Sdk + "@" + problem.Name
	switch problem.Problem {
	case state.LinkNameInstalled:
		return a.T("linkProblemInstalled", "name", name)
	case state.LinkNameLinked:
		return a.T("linkProblemLinked", "name", name, "target", problem.Target)
	case state.LinkNameAlias:
		return a.T("linkProblemAlias", "name", problem.Name, "target", problem.Sdk+"@"+problem.Target)
	case state.LinkNameNumber:
		return a.T("copyNameNumber", "name", problem.Name)
	}
	return a.T("installNameInvalid")
}
