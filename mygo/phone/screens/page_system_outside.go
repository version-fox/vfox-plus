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

// The SDKs of the system as the computer lists them, by SDK (remote.System.Outside):
// the installs that other tools made, which a chip for each source narrows, each with
// the button that links or replaces it, and the plugins to add for the commands that
// are there.

import (
	"cmp"
	"reflect"
	"slices"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// systemChoice is what the person chose on the page of the SDKs of the system, which
// the page keeps while it is open: the source whose installs it shows, "" for those
// of every source, whether it shows the chips of every source, how many installs it
// shows at the least, and those that are selected.
type systemChoice struct {
	source     *ui.Signal[string]
	allSources *ui.Signal[bool]
	limit      *ui.Signal[int]
	selected   *ui.Set[systemKey]
}

// newSystemChoice is the choice of a page that shows every source and selects nothing.
func newSystemChoice() *systemChoice {
	return &systemChoice{
		source: ui.NewSignal(""), allSources: ui.NewSignal(false), limit: ui.NewSignal(sdkPageSize), selected: ui.NewSet[systemKey](),
	}
}

// systemKey tells the installs apart: the plugin and the folder.
type systemKey struct{ plugin, path string }

// systemGroup are the installs of an SDK that the page shows.
type systemGroup struct {
	sdk      remote.OutsideSDK
	installs []remote.OutsideInstall
}

// systemSource is what installed SDKs of the system, with its name and how many it
// installed.
type systemSource struct {
	id, label string
	count     int
}

// systemBusy is what the tasks of the chosen environment do already with the SDKs of
// the system: the plugins that they add, and the versions that they link, whose
// buttons wait meanwhile.
type systemBusy struct{ adds, links map[string]bool }

// A page with more sources than systemSourcesMost shows the chips of the first
// systemSourcesFirst of them, and of the chosen one, until the others are asked for.
const (
	systemSourcesMost  = 6
	systemSourcesFirst = 5
)

// systemOutside lists the SDKs of the system by SDK: under the subtitle, the chips of
// their sources where there are several, the installs of each SDK, the plugins to add
// for the commands of the SDKs without an install, and what cannot be looked for or
// linked; the toolbar that links the selected installs is docked at the bottom.
func (r *Root) systemOutside(k kit.Ctx, value func() remote.System) {
	// A vfox that is too old shows what is found and links none of it.
	readOnly := r.readOnly(k)
	problems := func() systemProblems { return r.systemProblemsOf(k, value().Plugins, readOnly()) }
	nothing := func() bool {
		v := value()
		return len(v.Outside) == 0 && !v.Scanning && len(problems().failed) == 0
	}
	empty := func() bool {
		p := problems()
		return nothing() && len(p.unsupported)+len(p.skipped) == 0
	}
	ui.Show(empty, func() {
		statusView(k, func() kit.StatusSpec { return r.systemNothing(k, value()) })
	}, func() {
		r.systemListed(k, value, problems, nothing, readOnly)
	})
}

// systemListed is the page of the SDKs of the system that lists something (see
// systemOutside).
func (r *Root) systemListed(
	k kit.Ctx, value func() remote.System, problems func() systemProblems, nothing, readOnly func() bool,
) {
	choice := newSystemChoice()
	cs := k.Colors()
	sources := func() []systemSource { return systemSources(value().Outside) }
	// The installs are those of the chosen source while there are several sources and it
	// is among them, and of every source else.
	source := func() string {
		source := choice.source.Get()
		if all := sources(); len(all) < 2 || !slices.ContainsFunc(all, func(s systemSource) bool { return s.id == source }) {
			return ""
		}
		return source
	}
	ui.Watch(source, func(source, _ string) {
		if source == "" {
			choice.source.Set("")
		}
	})
	type shownGroups struct {
		groups []systemGroup
		rest   int
	}
	shown := ui.NewMemoFunc(func() shownGroups {
		groups, rest := systemShown(systemGroupsOf(value().Outside, source()), choice.limit.Get())
		return shownGroups{groups: groups, rest: rest}
	}, func(a, b shownGroups) bool { return reflect.DeepEqual(a, b) })
	groups := func() []systemGroup { return shown.Get().groups }
	busy := r.systemBusyNow
	// The parts of the page settle in one after another as it is shown (pages.Arrival): the first eight, from below, and the others are
	// where they are. What comes after the page was shown, as the look of a plugin ends, is in its place at once.
	arrival := &pages.Arrival{}
	ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1)).Children(func() {
		ui.ScrollView().Style(mygostyle.Grow(1), mygostyle.Shrink(1)).Children(func() {
			ui.Column().Style(mygostyle.Padding(0, 16, 24, 16), mygostyle.Gap(8)).Children(func() {
				comesIn(k, arrival, func() {
					kit.Label(k, msg("systemSubtitle"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(mygostyle.Margin(0, 16))
				})
				ui.Show(func() bool { return len(sources()) > 1 }, func() {
					comesIn(k, arrival, func() { systemChips(k, sources, source, choice) })
				})
				looking := func() []string { return problems().looking }
				systemLookingLine(k, looking, arrival)
				ui.Show(func() bool { return value().Scanning && len(value().Outside) == 0 && len(looking()) == 0 }, func() {
					comesIn(k, arrival, func() { systemStillLooking(k) })
				})
				ui.Show(nothing, func() {
					comesIn(k, arrival, func() {
						kit.StatusMessage(k, func() kit.StatusSpec { return r.systemNothing(k, value()) }).Style(mygostyle.Margin(16, 0))
					})
				})
				ui.Show(func() bool {
					return slices.ContainsFunc(groups(), func(group systemGroup) bool { return hasShared(group.installs) })
				}, func() {
					comesIn(k, arrival, func() { systemSharedNote(k) })
				})
				systemReady(k, groups, choice, readOnly, arrival)
				ui.For(func() []string {
					var plugins []string
					for _, group := range groups() {
						plugins = append(plugins, group.sdk.Plugin)
					}
					return plugins
				}, func(plugin string) string { return plugin }, func(plugin string) {
					group := itemOf(groups, func(g systemGroup) string { return g.sdk.Plugin }, plugin)
					comesIn(k, arrival, func() { r.systemGroupView(k, group, choice, busy, readOnly) })
				})
				rest := func() int { return shown.Get().rest }
				ui.Show(func() bool { return rest() > 0 }, func() {
					sdkShowMore(k, "systemInstalls", rest, choice.limit)
				})
				r.systemToAdd(k, func() []remote.OutsideSDK { return value().Outside }, busy, readOnly, arrival)
				systemGroups(k, problems, arrival)
			})
		})
		picks := func() []systemPick {
			if readOnly() {
				return nil
			}
			return systemSelected(value().Outside, choice.selected)
		}
		// The system's back gives up the selection first, and leaves the page once nothing
		// is selected. The shortcut is made while installs are selected, which has it take
		// the key before the page's way back does.
		ui.Show(func() bool { return len(picks()) > 0 }, func() {
			ui.Shortcut(0, ui.KeyBack, func() { choice.selected.Clear() })
		})
		r.systemToolbar(k, choice, picks)
	})
}

// systemNothing says that nothing besides the SDKs of vfox was found, with the way
// to add a plugin while none is added.
func (r *Root) systemNothing(k kit.Ctx, value remote.System) kit.StatusSpec {
	spec := kit.StatusSpec{Icon: "detect", Shape: shapes.ShapeClover4, Title: tr("systemNothing"), Body: tr("systemWhere")}
	if len(value.Plugins) == 0 {
		spec.Actions = []func(){func() { r.addPluginButton(k, "systemAddPlugin") }}
	}
	return spec
}

// systemStillLooking says that the computer looks, while it has found nothing and
// names no plugin that looks.
func systemStillLooking(k kit.Ctx) {
	ui.Row().Style(mygostyle.Gap(12), mygostyle.Padding(8, 16), mygostyle.Align(mygostyle.Center)).Children(func() {
		kit.LoadingIndicator(k, func() kit.LoadingSpec {
			return kit.LoadingSpec{ID: "systemLooking", Size: 32, Label: tr("phoneDetecting")}
		})
		kit.Label(k, msg("phoneDetecting"), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant, kit.Breakable()).Style(mygostyle.Shrink(1))
	})
}

// systemChips narrow the installs to those of one source: a chip for all of them, and
// one for each source with how many it installed, the most first. A press on the chip
// that is on shows all of them again. Where the sources are many, those that follow
// the first ones fold away behind a button that shows them. source is the source
// whose installs show.
func systemChips(k kit.Ctx, sources func() []systemSource, source func() string, choice *systemChoice) {
	choose := func(source string) {
		choice.source.Set(source)
		choice.limit.Set(sdkPageSize)
	}
	folds := func() bool { return len(sources()) > systemSourcesMost }
	shown := func() []systemSource {
		all := sources()
		if !folds() || choice.allSources.Get() {
			return all
		}
		shown := slices.Clone(all[:systemSourcesFirst])
		for _, s := range all[systemSourcesFirst:] {
			if s.id == source() {
				shown = append(shown, s)
			}
		}
		return shown
	}
	ui.Row().Key("sources").Style(mygostyle.Wrap(true), mygostyle.Gap(8), mygostyle.GapY(8), mygostyle.Padding(8, 0, 0, 0), mygostyle.Align(mygostyle.Center)).Children(func() {
		kit.FilterChip(k, func() kit.ChipSpec {
			return kit.ChipSpec{ID: "all", Label: tr("systemAllSources"), Selected: source() == "", OnClick: func() { choose("") }}
		})
		ui.For(func() []string {
			var ids []string
			for _, s := range shown() {
				ids = append(ids, s.id)
			}
			return ids
		}, func(id string) string { return id }, func(id string) {
			at := itemOf(sources, func(s systemSource) string { return s.id }, id)
			kit.FilterChip(k, func() kit.ChipSpec {
				s := at()
				return kit.ChipSpec{
					// The number rolls as the scan finds another install that the source made. The name is the source's own and may hold digits,
					// as `jdk21` does: where it writes the count too, the words cannot tell which number is the count, and the chip is a plain
					// label (kit.SplitNumber).
					ID: "source/" + id, Label: tr("systemSourceChip", "name", s.label, "count", s.count), Count: func() int { return at().count },
					Selected: source() == id,
					OnClick: func() {
						if ui.Untrack(source) == id {
							choose("")
							return
						}
						choose(id)
					},
				}
			})
		})
		ui.Show(folds, func() {
			kit.Button(k, func() kit.ButtonSpec {
				hidden := func() int { return len(sources()) - len(shown()) }
				label, icon := tr("systemMoreSources", "count", hidden()), "expandMore"
				if choice.allSources.Get() {
					label, icon = tr("systemFewerSources"), "expandLess"
				}
				return kit.ButtonSpec{
					// The number rolls as the scan finds another source; the label that says fewer says no number, and is a plain label.
					ID: "sourcesFold", Kind: kit.TextButton, Icon: icon, Label: label, Count: hidden,
					OnClick: func() { choice.allSources.Set(!choice.allSources.Peek()) },
				}
			})
		})
	})
}

// systemSharedNote says once, above the installs in folders that hold other programs
// besides their SDK, why vfox does not link them.
func systemSharedNote(k kit.Ctx) {
	cs := k.Colors()
	ui.Row().Key("sharedNote").Style(mygostyle.Gap(12), mygostyle.Padding(12, 16), mygostyle.Radius(kit.CornerMedium),
		k.Background(cs.SurfaceContainerHigh), mygostyle.Align(mygostyle.Start)).Children(func() {
		kit.Icon(k, "info", 20, cs.Tertiary, 0)
		kit.Label(k, msg("systemSharedNote"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(mygostyle.Shrink(1))
	})
}

// hasShared reports whether any of installs is in a folder that holds other programs
// besides the SDK.
func hasShared(installs []remote.OutsideInstall) bool {
	return slices.ContainsFunc(installs, func(install remote.OutsideInstall) bool { return install.Shared })
}

// systemReady is the title above the installs that can be linked, with the button
// that selects all of those shown, or clears them once all are selected, where vfox
// is not too old to link them.
func systemReady(k kit.Ctx, shown func() []systemGroup, choice *systemChoice, readOnly func() bool, arrival *pages.Arrival) {
	linkable := func() []systemPick {
		var linkable []systemPick
		for _, group := range shown() {
			linkable = append(linkable, linkablePicks(group.sdk, group.installs)...)
		}
		return linkable
	}
	all := func() bool {
		return !slices.ContainsFunc(linkable(), func(pick systemPick) bool { return !choice.selected.Has(pick.key()) })
	}
	ui.Show(func() bool { return len(linkable()) > 0 }, func() {
		comesIn(k, arrival, func() {
			kit.GroupHeader(k, msg("systemFound"), func() {
				ui.Show(func() bool { return !readOnly() }, func() {
					kit.Button(k, func() kit.ButtonSpec {
						label := tr("systemSelectAll")
						if all() {
							label = tr("systemSelectNone")
						}
						return kit.ButtonSpec{ID: "systemSelectAll", Kind: kit.TextButton, Label: label, OnClick: func() {
							every := all()
							for _, pick := range linkable() {
								choice.selected.Set(pick.key(), !every)
							}
						}}
					})
				})
			})
		})
	})
}

// systemGroupView is the installs of an SDK under its title, which group gives.
func (r *Root) systemGroupView(
	k kit.Ctx, group func() systemGroup, choice *systemChoice, busy func() systemBusy, readOnly func() bool,
) {
	ui.Column().Key("sdk/" + ui.Untrack(group).sdk.Plugin).Children(func() {
		r.systemGroupHeader(k, group, choice, busy, readOnly)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			g, only := group(), readOnly()
			items := make([]kit.ListItemSpec, len(g.installs))
			for i, install := range g.installs {
				at := func() remote.OutsideInstall {
					return itemOf(func() []remote.OutsideInstall { return group().installs }, outsidePath, install.Path)()
				}
				items[i] = r.systemInstall(k, g.sdk, install, at, func() bool { return group().sdk.Added }, choice, busy, only)
			}
			return items
		})
	})
}

// systemGroupHeader is the title of the installs of an SDK: the name of its plugin,
// that the plugin is not added where it is not, and the button of what can be done
// with all of them at its end, which goes under the title where there is no room
// beside it.
func (r *Root) systemGroupHeader(
	k kit.Ctx, group func() systemGroup, choice *systemChoice, busy func() systemBusy, readOnly func() bool,
) {
	cs := k.Colors()
	sdk := func() remote.OutsideSDK { return group().sdk }
	// The title asks for the width of its line, so that the button goes under it
	// before it is squeezed; the tag has 20 dp of padding.
	natural := func() float32 {
		scale := k.TextScale()
		natural, _ := k.Measure(sdk().Plugin, kit.Type(kit.TitleMedium), scale, 0)
		if !sdk().Added {
			tag, _ := k.Measure(tr("systemNotAdded"), kit.Type(kit.LabelMedium), scale, 0)
			natural += 8 + tag + 20
		}
		return natural
	}
	action := func() (kit.ButtonSpec, bool) {
		g := group()
		return r.systemHeaderAction(k.Env, g.sdk, linkablePicks(g.sdk, g.installs), choice, busy())
	}
	ui.Row().Style(mygostyle.Wrap(true), mygostyle.Gap(8), mygostyle.GapY(4), mygostyle.Align(mygostyle.Center), mygostyle.Padding(16, 4, 4, 16)).Children(func() {
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.Basis(natural), mygostyle.MinWidth(0), mygostyle.Wrap(true), mygostyle.Gap(8), mygostyle.GapY(4), mygostyle.Align(mygostyle.Center)).Children(func() {
			kit.Label(k, func() string { return sdk().Plugin }, kit.Type(kit.TitleMedium), cs.OnSurface, kit.Breakable(), kit.Heading()).Role(ui.RoleHeading).Level(2)
			ui.Show(func() bool { return !sdk().Added }, func() {
				kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: tr("systemNotAdded")} })
			})
		})
		ui.Show(func() bool { _, ok := action(); return ok && !readOnly() }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				spec, _ := action()
				return spec
			}).Style(mygostyle.NoShrink(true), mygostyle.Margin(mygostyle.Pad(0, 0, 0, mygostyle.AutoMargin).Logical()))
		})
	})
}

// systemHeaderAction is the button of the title of an SDK, for the installs shown of
// it that can be linked: adding a plugin that is not added and linking all of them,
// or adding it where there is none to link, and linking all of those of an added one
// once the person agreed. It reports false where each install has the button that
// does the same.
func (r *Root) systemHeaderAction(env *kit.Env, sdk remote.OutsideSDK, linkable []systemPick, choice *systemChoice, busy systemBusy) (kit.ButtonSpec, bool) {
	leave := func() {
		for _, pick := range linkable {
			choice.selected.Delete(pick.key())
		}
	}
	spec := kit.ButtonSpec{ID: "systemHeader", Kind: kit.TextButton}
	switch {
	case !sdk.Added && len(linkable) > 1:
		spec.Icon, spec.Label = "add", tr("systemAddAndLinkAll")
		spec.OnClick = func() {
			leave()
			r.linkPicks(linkable, "phoneStatusQueued")
		}
		spec.Disabled = busy.adds[sdk.Plugin]
	case !sdk.Added && len(linkable) == 0:
		spec.Icon, spec.Label, spec.OnClick = "add", tr("systemAddPlugin"), func() { r.addPlugin(sdk.Plugin) }
		spec.Disabled = busy.adds[sdk.Plugin]
	case sdk.Added && len(linkable) > 1:
		spec.Icon, spec.Label = "link", tr("systemLinkAll")
		spec.OnClick = func() { r.confirmLinkSelected(env, linkable, leave) }
		spec.Disabled = !slices.ContainsFunc(linkable, func(pick systemPick) bool { return !busy.linking(pick) })
	default:
		return kit.ButtonSpec{}, false
	}
	return spec, true
}

// systemInstall is the item of an install of an SDK on the page: what it is, the
// button that links or replaces it, and, for one that can be linked, a press that
// selects it, which turns its avatar into a check mark. An install in a shared folder
// of a plugin that is not added has no button: the title of its SDK adds the plugin.
// install is the install as a binding makes the item, and now gives it as it is, which
// the parts of the item follow; added says whether the plugin is added now, which it
// may come to be while the item stays, as by the button of another of its installs. Where
// vfox is too old (readOnly), the item says what is there only.
func (r *Root) systemInstall(k kit.Ctx, sdk remote.OutsideSDK, install remote.OutsideInstall, now func() remote.OutsideInstall,
	added func() bool, choice *systemChoice, busy func() systemBusy, readOnly bool,
) kit.ListItemSpec {
	pick := systemPick{plugin: sdk.Plugin, added: sdk.Added, install: install}
	key := pick.key()
	chosen := func() bool { return !now().Shared && choice.selected.Has(key) }
	item := outsideItem(k, install)
	item.ID = "install/" + key.plugin + "/" + key.path
	item.Name = sdk.Plugin + " " + item.Name
	item.Leading = func(func() kit.Color) { systemMark(k, sdk.Plugin, chosen) }
	item.Wrap = true
	if readOnly {
		return item
	}
	if sdk.Added || !install.Shared {
		item.Trailing = func() {
			current := func() systemPick { return systemPick{plugin: sdk.Plugin, added: added(), install: now()} }
			r.outsideAction(k, current, busy, func() {
				choice.selected.Delete(key)
				r.linkPicks([]systemPick{ui.Untrack(current)}, "phoneStatusQueued")
			}, nil)
		}
	}
	if !install.Shared {
		item.Selected = chosen()
		item.OnClick = func() { choice.selected.Toggle(key) }
	}
	return item
}

// outsideItem is the item of an install besides those of vfox: its version, then
// where it is, what installed it, what its plugin says of it, and whether its folder
// holds other programs besides the SDK. Its name, for assistive technology, is the
// version and the folder.
func outsideItem(k kit.Ctx, install remote.OutsideInstall) kit.ListItemSpec {
	title := cmp.Or(install.Version, tr("systemUnknownVersion"))
	item := kit.ListItemSpec{Name: title + ", " + install.Path, Subtitle: outsideDetails(install)}
	if install.Version == "" {
		item.Title = title
	} else {
		item.TitleWidget = func(foreground func() kit.Color) {
			kit.Label(k, title, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
		}
	}
	return item
}

// outsideDetails says where an install is, what installed it, what its plugin says
// of it, and that its folder is shared where it is.
func outsideDetails(install remote.OutsideInstall) string {
	texts := []string{install.Path}
	for _, source := range install.Sources {
		texts = append(texts, sourceLabel(source))
	}
	texts = append(texts, install.Note)
	if install.Shared {
		texts = append(texts, tr("systemSharedFolder"))
	}
	return sdkJoin(" · ", texts...)
}

// sourceLabel is the name of what installed an SDK: its name, which is the same in
// every language, or the words of the application for those without one.
func sourceLabel(source remote.InstallSource) string {
	if source.Name != "" {
		return source.Name
	}
	switch source.ID {
	case "system":
		return tr("sourceSystem")
	case "manual":
		return tr("sourceManual")
	case "installer":
		return tr("sourceInstaller")
	case sourcePlugin:
		return tr("sourcePlugin")
	}
	return source.ID
}

// systemMark is what an install starts with: the avatar of its plugin, which turns
// into a check mark on a spring while chosen reports that the install is selected.
func systemMark(k kit.Ctx, plugin string, chosen func() bool) {
	selection := k.Animate(func() float32 { return kit.Flag(chosen()) }, kit.FastSpatial)
	ui.Box().Style(mygostyle.Width(40), mygostyle.Height(40), mygostyle.NoShrink(true)).Children(func() {
		ui.Show(func() bool { return selection.Get() < 1 }, func() {
			ui.Box().Style(mygostyle.Opacity(func() float32 { return max(0, 1-selection.Get()) })).Children(func() { sdkAvatar(k, plugin, 40) })
		})
		ui.Show(func() bool { return selection.Get() > 0 }, func() {
			// The spring overshoots, so that the mark grows a little beyond its size.
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0),
				mygostyle.Opacity(func() float32 { return min(selection.Get(), 1) }), mygostyle.Scale(selection.Get)).Children(func() {
				kit.Icon(k, "current", 40, k.Colors().Primary, 1)
			})
		})
	})
}

// outsideAction is the button of an install besides those of vfox: linking it, which
// adds its plugin first where it is not added, and, for a folder that holds other
// programs besides the SDK, installing its version with vfox instead, which the
// plugin has to be added for. link links it, and leave, if there is one, runs before
// the versions to download are shown. pick gives the install, and busy what the tasks
// do, which the button follows.
func (r *Root) outsideAction(k kit.Ctx, pick func() systemPick, busy func() systemBusy, link, leave func()) {
	kit.Button(k, func() kit.ButtonSpec {
		pick := pick()
		spec := kit.ButtonSpec{ID: "outsideAction", Kind: kit.TonalButton}
		switch {
		case pick.install.Shared:
			spec.Icon, spec.Label = "install", tr("systemInstallWithVfox")
			spec.OnClick = func() {
				if leave != nil {
					leave()
				}
				r.app.Push(app.Page{Kind: app.PageDownload, Name: pick.plugin, Search: pick.install.Version})
			}
		case pick.added:
			spec.Icon, spec.Label, spec.OnClick = "link", tr("detectLink"), link
			spec.Disabled = busy().linking(pick)
		default:
			spec.Icon, spec.Label, spec.OnClick = "link", tr("systemAddAndLink"), link
			spec.Disabled = busy().adds[pick.plugin]
		}
		return spec
	})
}

// systemToAdd lists the plugins to add for the commands that are on the computer, of
// the SDKs of which it has no install.
func (r *Root) systemToAdd(k kit.Ctx, outside func() []remote.OutsideSDK, busy func() systemBusy, readOnly func() bool, arrival *pages.Arrival) {
	items := func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		for _, sdk := range outside() {
			if !sdk.Added && len(sdk.Installs) == 0 {
				plugin := sdk.Plugin
				items = append(items, r.suggestionItem(k, plugin, sdk.Commands, func() bool { return busy().adds[plugin] }, readOnly()))
			}
		}
		return items
	}
	ui.Show(func() bool { return len(items()) > 0 }, func() {
		comesIn(k, arrival, func() {
			kit.GroupHeader(k, msg("systemSuggestions"), nil)
			kit.ListGroup(k, items)
		})
	})
}

// The floating toolbar keeps toolbarMargin dp from the sides of the window, and has
// toolbarPadding dp around its buttons, which are toolbarGap dp apart.
const (
	toolbarMargin  = 16
	toolbarPadding = 12
	toolbarGap     = 8
)

// systemToolbar is the floating toolbar docked at the bottom of the page while
// installs are selected, so that it is at hand wherever the list is scrolled: the
// button that clears the selection, an icon where its words do not fit beside the
// other, and the one that links the installs once the person agreed. The snack bars
// stay above it. picks are the installs selected.
func (r *Root) systemToolbar(k kit.Ctx, choice *systemChoice, picks func() []systemPick) {
	// How many installs the toolbar said last, which it says while it closes.
	said := 0
	count := ui.NewMemo(func() int {
		if n := len(picks()); n > 0 {
			said = n
		}
		return said
	})
	env := k.Env
	size := ui.Current().Size()
	unselect := func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "systemClear", Kind: kit.TextButton, Label: tr("systemSelectNone"), Disabled: len(picks()) == 0,
			OnClick: func() { choice.selected.Clear() },
		}
	}
	link := func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "systemLinkSelected", Kind: kit.FilledButton, Icon: "link",
			// The number rolls as an install is picked or put back, and keeps what it said while the toolbar closes (count).
			Label: tr("systemLinkSelected", "count", count.Get()), Count: count.Get, Disabled: len(picks()) == 0,
			OnClick: func() {
				r.confirmLinkSelected(env, picks(), func() { choice.selected.Clear() })
			},
		}
	}
	tight := func() bool {
		return kit.ButtonWidth(k, unselect())+toolbarGap+kit.ButtonWidth(k, link()) > size.Get().Width-2*(toolbarMargin+toolbarPadding)
	}
	r.bottomRoom(k, func() {
		kit.Collapsible(k, "systemSelection", func() bool { return len(picks()) > 0 }, func() {
			ui.Column().Style(mygostyle.Padding(8, toolbarMargin, 8, toolbarMargin), mygostyle.Align(mygostyle.Center)).Children(func() {
				// As high as a floating toolbar of Material 3 Expressive, 64 dp, and
				// fully round, where its buttons are a line high.
				ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(toolbarGap), mygostyle.Padding(toolbarPadding), mygostyle.MaxWidth(mygostyle.Percent(100)),
					mygostyle.Radius(kit.CornerExtraLargeInc), k.Background(k.Colors().SurfaceContainerHigh), k.Elevation(3)).Children(func() {
					ui.DynamicOn(tight, func(tight bool) {
						if tight {
							kit.IconButton(k, func() kit.IconButtonSpec {
								u := unselect()
								return kit.IconButtonSpec{ID: u.ID, Icon: "close", Tooltip: u.Label, Disabled: u.Disabled, OnClick: u.OnClick}
							})
							return
						}
						kit.Button(k, unselect)
					})
					kit.Button(k, link).Style(mygostyle.Shrink(1))
				})
			})
		})
	})
}

// systemBusyNow reads what the tasks of the chosen environment do with the SDKs of the
// system, which a binding that calls it follows.
func (r *Root) systemBusyNow() systemBusy {
	busy := systemBusy{adds: map[string]bool{}, links: map[string]bool{}}
	environment := r.place.Get().Environment
	for _, task := range r.tasks.Get().Tasks {
		if !taskActive(task.Status) || cmp.Or(task.Environment, remote.LocalEnvironment) != environment {
			continue
		}
		switch task.Operation {
		case remote.OperationAddPlugin:
			busy.adds[task.Sdk] = true
		case remote.OperationLink:
			busy.links[task.Sdk+"@"+task.Version] = true
		}
	}
	return busy
}

// linking reports whether a task links the install of pick already, under the name
// that linking it takes.
func (b systemBusy) linking(pick systemPick) bool {
	return b.links[pick.plugin+"@"+pick.install.Name]
}

// systemSources are what installed the installs of outside, each with how many it
// installed, the most first, and those that installed as many in the order in which
// they appear.
func systemSources(outside []remote.OutsideSDK) []systemSource {
	var sources []systemSource
	at := map[string]int{}
	for _, sdk := range outside {
		for _, install := range sdk.Installs {
			seen := map[string]bool{}
			for _, source := range install.Sources {
				if seen[source.ID] {
					continue
				}
				seen[source.ID] = true
				i, ok := at[source.ID]
				if !ok {
					i = len(sources)
					at[source.ID] = i
					sources = append(sources, systemSource{id: source.ID, label: sourceLabel(source)})
				}
				sources[i].count++
			}
		}
	}
	slices.SortStableFunc(sources, func(a, b systemSource) int { return cmp.Compare(b.count, a.count) })
	return sources
}

// systemGroupsOf are the installs of each SDK of outside that source installed, or all
// of them for "", of the SDKs that have any, in their order.
func systemGroupsOf(outside []remote.OutsideSDK, source string) []systemGroup {
	var groups []systemGroup
	for _, sdk := range outside {
		installs := sdk.Installs
		if source != "" {
			installs = nil
			for _, install := range sdk.Installs {
				if slices.ContainsFunc(install.Sources, func(s remote.InstallSource) bool { return s.ID == source }) {
					installs = append(installs, install)
				}
			}
		}
		if len(installs) > 0 {
			groups = append(groups, systemGroup{sdk: sdk, installs: installs})
		}
	}
	return groups
}

// systemShown are the first of groups that hold limit installs at the least, each
// whole, and how many installs the others hold.
func systemShown(groups []systemGroup, limit int) (shown []systemGroup, rest int) {
	count := 0
	for i, group := range groups {
		if count >= limit {
			for _, other := range groups[i:] {
				rest += len(other.installs)
			}
			return groups[:i], rest
		}
		count += len(group.installs)
	}
	return groups, 0
}

// linkablePicks are those of installs, which are of the plugin of sdk, that vfox may
// link.
func linkablePicks(sdk remote.OutsideSDK, installs []remote.OutsideInstall) []systemPick {
	var picks []systemPick
	for _, install := range installs {
		if !install.Shared {
			picks = append(picks, systemPick{plugin: sdk.Plugin, added: sdk.Added, install: install})
		}
	}
	return picks
}

// systemSelected are the installs of outside that can be linked and are selected, in
// their order, which a binding that asks follows.
func systemSelected(outside []remote.OutsideSDK, selected *ui.Set[systemKey]) []systemPick {
	var picks []systemPick
	for _, sdk := range outside {
		for _, pick := range linkablePicks(sdk, sdk.Installs) {
			if selected.Has(pick.key()) {
				picks = append(picks, pick)
			}
		}
	}
	return picks
}
