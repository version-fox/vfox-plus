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

// The page of the SDKs of the system that vfox does not manage yet, which the
// desktop has too (docs/en/dev/ui-spec.md#sdks-of-the-system): the SDKs that other
// tools installed and those that the plugins find, which can be linked one at a time
// or several at once, the plugins that could be added, and what cannot be looked for
// or linked. The computer lists them by SDK (remote.System.Outside; see
// page_system_outside.go). One with an older vfox+ lists what its plugins find and
// the plugins that could be added, which this file shows. What links them is in
// page_system_link.go.

import (
	"context"
	"reflect"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// foundOf are the links that link what the plugins find.
func foundOf(system remote.System) []remote.TaskRequest {
	var links []remote.TaskRequest
	for _, plugin := range system.Plugins {
		for _, install := range plugin.Found {
			links = append(links, remote.TaskRequest{
				Operation: remote.RequestLink, Sdk: plugin.Plugin, Version: install.Version, Path: install.Path,
			})
		}
	}
	return links
}

// unmanaged counts the SDKs of the system that vfox does not manage yet and can
// link: the installs that the computer lists by SDK, but for those whose folder
// holds other programs, or, from a computer with an older vfox+, what its plugins
// find.
func unmanaged(system remote.System) int {
	if system.Outside == nil {
		return len(foundOf(system))
	}
	count := 0
	for _, sdk := range system.Outside {
		count += len(linkablePicks(sdk, sdk.Installs))
	}
	return count
}

// openSystem opens the page of the SDKs of the system.
func (r *Root) openSystem() { r.app.Push(app.Page{Kind: app.PageSystem}) }

// systemActions are the buttons of the bar of the page: looking again, or the spinner
// while the computer looks.
func (r *Root) systemActions(k kit.Ctx) []func() {
	resource := r.src.system.use(k, one{})
	scanning := func() bool {
		res := resource.Get()
		value, loaded := res.Value()
		return res.Loading() || loaded && value.Scanning
	}
	return []func(){func() {
		ui.DynamicOn(scanning, func(scanning bool) {
			if scanning {
				kit.LoadingIndicator(k, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "systemScanning", Size: 40, Label: tr("systemScanning")}
				})
				return
			}
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{ID: "systemRefresh", Icon: "refresh", Tooltip: tr("actionRefresh"), OnClick: r.service.RescanSystem}
			})
		})
	}}
}

// The states of the page of the SDKs of the system.
const (
	systemFailed = iota
	systemLoading
	systemBroken
	systemBySDK
	systemNone
	systemOlderList
)

// systemPage lists the SDKs of the system: by SDK where the computer lists them so,
// and what the plugins of an older one find.
func (r *Root) systemPage(k kit.Ctx) {
	resource := r.src.system.use(k, one{})
	value := resource.SelectFunc(func(res *app.Resource[remote.System]) remote.System {
		value, _ := res.Value()
		return value
	}, func(a, b remote.System) bool { return reflect.DeepEqual(a, b) })
	state := func() int {
		res := resource.Get()
		value, loaded := res.Value()
		switch {
		case !loaded && res.Err() != nil:
			return systemFailed
		case !loaded:
			return systemLoading
		case value.Error != "":
			return systemBroken
		case value.Outside != nil:
			return systemBySDK
		case len(value.Plugins) == 0 && len(value.Suggestions) == 0 && !value.Scanning:
			return systemNone
		}
		return systemOlderList
	}
	ui.DynamicOn(state, func(state int) {
		switch state {
		case systemFailed:
			statusView(k, func() kit.StatusSpec {
				return kit.StatusSpec{
					Icon: "error", IsError: true, Title: noticeText(app.KindOf(resource.Get().Err())),
					Actions: []func(){func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "systemRetry", Kind: kit.TonalButton, Label: tr("actionRetry"), OnClick: r.service.RescanSystem}
						})
					}},
				}
			})
		case systemLoading:
			sdkLoading(k)
		case systemBroken:
			statusView(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "error", IsError: true, Title: value.Get().Error} })
		case systemBySDK:
			r.systemOutside(k, value.Get)
		case systemNone:
			statusView(k, func() kit.StatusSpec {
				return kit.StatusSpec{Icon: "detect", Shape: shapes.ShapeClover4, Title: tr("phoneSystemNoPlugins")}
			})
		default:
			r.systemOlder(k, value.Get)
		}
	})
}

// systemOlder lists what the plugins of a computer with an older vfox+ find, the
// plugins that could be added, and what cannot be looked for or linked.
func (r *Root) systemOlder(k kit.Ctx, value func() remote.System) {
	cs := k.Colors()
	links := func() []remote.TaskRequest { return foundOf(value()) }
	readOnly := r.readOnly(k)
	problems := func() systemProblems { return r.systemProblemsOf(k, value().Plugins, readOnly()) }
	// The parts of the page settle in one after another as it is shown (pages.Arrival), as those of the page by SDK do.
	arrival := &pages.Arrival{}
	ui.ScrollView().Style(style.Grow(1), style.Shrink(1)).Children(func() {
		ui.Column().Style(style.Padding(0, 16, 24, 16), style.Gap(8)).Children(func() {
			comesIn(k, arrival, func() {
				kit.Label(k, msg("systemSubtitle"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(style.Margin(0, 16))
			})
			systemLookingLine(k, func() []string { return problems().looking }, arrival)
			ui.Show(func() bool { return len(links()) > 0 }, func() {
				comesIn(k, arrival, func() { r.systemFound(k, value, links, readOnly) })
			}, func() {
				ui.Show(func() bool { return !value().Scanning && len(value().Plugins) > 0 }, func() {
					comesIn(k, arrival, func() {
						kit.Label(k, msg("phoneSystemNone"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Style(style.Margin(8, 16))
					})
				})
			})
			r.systemSuggestions(k, func() []remote.Suggestion { return value().Suggestions }, readOnly, arrival)
			systemGroups(k, problems, arrival)
		})
	})
}

// systemProblems is what the plugins say besides what they find: those that still
// look, and the items of those that failed, of those that cannot look, and of what
// vfox leaves out.
type systemProblems struct {
	looking                      []string
	failed, unsupported, skipped []kit.ListItemSpec
}

// systemProblemsOf reads what the plugins say besides what they find. A plugin
// that cannot look, or whose look failed, has its folder linked by hand, unless vfox
// is too old to change anything (readOnly).
func (r *Root) systemProblemsOf(k kit.Ctx, plugins []remote.PluginDetection, readOnly bool) systemProblems {
	var problems systemProblems
	for _, plugin := range plugins {
		name := plugin.Plugin
		manual := func() {
			if readOnly {
				return
			}
			env := k.Env
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "manual/" + name, Kind: kit.TextButton, Icon: "folder", Label: tr("systemLinkFolder"),
					OnClick: func() { r.availOpenLink(env, name) },
				}
			})
		}
		switch plugin.State {
		case remote.DetectionRunning, remote.DetectionPending:
			problems.looking = append(problems.looking, name)
		case remote.DetectionUnsupported:
			problems.unsupported = append(problems.unsupported, kit.ListItemSpec{
				ID: "unsupported/" + name, Title: name, Subtitle: tr("phoneSystemCannotLook"), Wrap: true,
				Leading: func(func() kit.Color) { sdkAvatar(k, name, 40) }, Trailing: manual,
			})
		case remote.DetectionFailed:
			trailing := func() {
				// The buttons go one under the other where both do not fit a line.
				if readOnly {
					return
				}
				ui.Row().Style(style.Wrap(true), style.Gap(4), style.GapY(4), style.Align(style.Center), style.MaxWidth(style.Percent(100)), style.MinWidth(0)).Children(func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID: "retry/" + name, Icon: "refresh", Tooltip: tr("actionRetry"), OnClick: func() { r.detectAgain(name) },
						}
					})
					manual()
				})
			}
			problems.failed = append(problems.failed, kit.ListItemSpec{
				ID: "failed/" + name, Title: name, Subtitle: plugin.Error, SubtitleLines: 3, Wrap: true,
				Leading: func(func() kit.Color) { sdkAvatar(k, name, 40) }, Trailing: trailing,
			})
		}
		for _, s := range plugin.Skipped {
			problems.skipped = append(problems.skipped, skippedItem(k, name, s))
		}
	}
	return problems
}

// detectAgain has the computer look again with the plugin name, whose look failed.
func (r *Root) detectAgain(name string) {
	r.Do(func(ctx context.Context) error { return r.service.Detect(ctx, name) }, "")
}

// systemGroups lists the plugins that failed, those that cannot look and what vfox
// leaves out, each under its title, as problems gives them.
func systemGroups(k kit.Ctx, problems func() systemProblems, arrival *pages.Arrival) {
	group := func(title string, items func() []kit.ListItemSpec) {
		ui.Show(func() bool { return len(items()) > 0 }, func() {
			comesIn(k, arrival, func() {
				kit.GroupHeader(k, msg(title), nil)
				kit.ListGroup(k, items)
			})
		})
	}
	group("systemFailed", func() []kit.ListItemSpec { return problems().failed })
	group("systemUnsupported", func() []kit.ListItemSpec { return problems().unsupported })
	group("systemSkipped", func() []kit.ListItemSpec { return problems().skipped })
}

// systemLookingLine says which plugins still look, by name where they are few.
func systemLookingLine(k kit.Ctx, looking func() []string, arrival *pages.Arrival) {
	ui.Show(func() bool { return len(looking()) > 0 }, func() {
		text := func() string {
			if names := looking(); len(names) <= 4 {
				return tr("systemScanningPlugins", "names", strings.Join(names, ", "))
			}
			return tr("systemScanning")
		}
		comesIn(k, arrival, func() {
			kit.Label(k, text, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant, kit.Breakable()).Style(style.Margin(0, 16))
		})
	})
}

// comesIn makes a part of a page that lists, in the column that has it come in on its turn among the parts that the page is made of
// (pages.Arrival): the first eight rise into their places one after another, as the rows of the lists of the plugins do, and the others
// are in theirs from the start. Where the page has no arrival, a screen that makes the part for another page, it is made as it is.
func comesIn(k kit.Ctx, arrival *pages.Arrival, build func()) ui.Element {
	if arrival == nil {
		return ui.Column().Children(build)
	}
	return arrival.Hold(k, arrivalKey, 0, build)
}

// arrivalKey is the key of the one list that a page that comes in on its turns has (pages.Arrival.Next): its parts are numbered in the
// order that they are made in, whichever they are.
const arrivalKey = "page"

// systemFound lists what can be linked, each with its button, and one for them all.
func (r *Root) systemFound(
	k kit.Ctx, value func() remote.System, links func() []remote.TaskRequest, readOnly func() bool,
) {
	env := k.Env
	kit.GroupHeader(k, msg("systemFound"), func() {
		ui.Show(func() bool { return !readOnly() && len(links()) >= 2 }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					// The number rolls as an install is linked, or the computer finds another.
					ID: "linkAll", Kind: kit.TextButton, Label: tr("phoneSystemLinkAllCounted", "count", len(links())),
					Count:   func() int { return len(links()) },
					OnClick: func() { r.confirmLinkAll(env, links()) },
				}
			})
		})
	})
	kit.ListGroup(k, func() []kit.ListItemSpec {
		notes := map[string]string{}
		for _, plugin := range value().Plugins {
			for _, install := range plugin.Found {
				notes[plugin.Plugin+"\x00"+install.Path] = install.Note
			}
		}
		only := readOnly()
		all := links()
		items := make([]kit.ListItemSpec, len(all))
		for i, link := range all {
			// The row and its button are those of the install, not of its place in the
			// list, which a later look changes.
			at := itemOf(links, foundKey, foundKey(link))
			items[i] = kit.ListItemSpec{
				ID:       "found/" + foundKey(link),
				Title:    link.Sdk + " " + link.Version,
				Subtitle: sdkJoin(" · ", link.Path, notes[link.Sdk+"\x00"+link.Path]), SubtitleLines: 3, Wrap: true,
				Leading: func(func() kit.Color) { sdkAvatar(k, link.Sdk, 40) },
			}
			if !only {
				items[i].Trailing = func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "link/" + foundKey(link), Kind: kit.TonalButton, Icon: "link", Label: tr("detectLink"),
							OnClick: func() { r.queueTask(at()) },
						}
					})
				}
			}
		}
		return items
	})
}

// foundKey tells apart the installs that the plugins of an older vfox+ find: the plugin and the folder.
func foundKey(link remote.TaskRequest) string { return link.Sdk + "/" + link.Path }

// confirmLinkAll asks whether everything found is to be linked, and queues the
// links.
func (r *Root) confirmLinkAll(env *kit.Env, links []remote.TaskRequest) {
	// Each link is of a plugin that is added, which is why the plan adds none (pages.PlanLinks).
	linking := make([]pages.LinkPick, len(links))
	for i, link := range links {
		linking[i] = pages.LinkPick{Plugin: link.Sdk, Added: true, Name: link.Version, Path: link.Path}
	}
	plan := pages.PlanLinks(linking)
	r.confirmDialog(env, "linkAll", "link", func() string { return plan.Title(tr) },
		func() string { return plan.Body(tr) }, msg("linkConfirm"), false, func() {
			for _, link := range links {
				r.queueTask(link)
			}
		})
}

// systemSuggestions lists the plugins that could be added for the commands that
// are on the computer.
func (r *Root) systemSuggestions(k kit.Ctx, suggestions func() []remote.Suggestion, readOnly func() bool, arrival *pages.Arrival) {
	ui.Show(func() bool { return len(suggestions()) > 0 }, func() {
		comesIn(k, arrival, func() {
			kit.GroupHeader(k, msg("systemSuggestions"), nil)
			kit.ListGroup(k, func() []kit.ListItemSpec {
				all := suggestions()
				items := make([]kit.ListItemSpec, len(all))
				for i, s := range all {
					items[i] = r.suggestionItem(k, s.Plugin, s.Commands, func() bool { return false }, readOnly())
				}
				return items
			})
		})
	})
}

// suggestionItem is the item of a plugin that could be added for the commands that
// are on the computer, with the button that adds it, which waits while adding
// reports that the plugin is being added. Where vfox is too old (readOnly), it has
// none.
func (r *Root) suggestionItem(
	k kit.Ctx, plugin string, commands []remote.Command, adding func() bool, readOnly bool,
) kit.ListItemSpec {
	found := make([]string, len(commands))
	for i, c := range commands {
		found[i] = c.Name + " (" + c.Path + ")"
	}
	item := kit.ListItemSpec{
		ID: "suggestion/" + plugin, Title: plugin, Wrap: true,
		Subtitle: tr("systemSuggestion", "commands", strings.Join(found, ", ")), SubtitleLines: 3,
		Leading: func(func() kit.Color) { sdkAvatar(k, plugin, 40) },
	}
	if readOnly {
		return item
	}
	item.Trailing = func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "add/" + plugin, Kind: kit.TonalButton, Icon: "add", Label: tr("systemAddPlugin"), Disabled: adding(),
				OnClick: func() { r.addPlugin(plugin) },
			}
		})
	}
	return item
}

// addPlugin queues adding the plugin of the registry.
func (r *Root) addPlugin(plugin string) {
	r.queueTask(remote.TaskRequest{Operation: remote.RequestAdd, Source: plugin})
}

// skippedItem is an SDK that vfox leaves out, with why.
func skippedItem(k kit.Ctx, plugin string, skipped remote.Skipped) kit.ListItemSpec {
	why := skipped.Message
	switch skipped.Reason {
	case remote.SkippedInstalled:
		why = tr("systemSkippedInstalled", "version", skipped.Existing)
	case remote.SkippedLinked:
		why = tr("systemSkippedLinked", "version", skipped.Existing)
	case remote.SkippedAlias:
		why = tr("systemSkippedAlias", "version", skipped.Version)
	}
	// Why is said whole, however long its version and its path are.
	return kit.ListItemSpec{
		ID: "skipped/" + plugin + "/" + skipped.Version + skipped.Path, Title: plugin + " " + skipped.Version,
		Subtitle: sdkJoin(" · ", why, skipped.Path),
		Leading:  func(func() kit.Color) { sdkAvatar(k, plugin, 40) },
	}
}
