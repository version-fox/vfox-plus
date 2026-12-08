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

// The versions of an SDK that can be downloaded, which the page that the "Add
// version" button of the SDK opens lists. The rules of what the list keeps are in
// sdk_available_rules.go; the choice of the search source is in
// sdk_available_choice.go.

import (
	"maps"
	"reflect"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// availState is what the list of the versions to download keeps while its page
// shows: the search, the filters that are on and how many versions the list shows.
type availState struct {
	query  *ui.Signal[string]
	limit  *ui.Signal[int]
	chosen *ui.Signal[availChosen]
	// search is the choice of search that the filters and the limit were set for. Only
	// the main thread reads it.
	search string
}

// downloadPage is the page of the versions of a plugin that can be downloaded,
// which opens searched for the search of the page, if it has one.
func (r *Root) downloadPage(k kit.Ctx, page app.Page) {
	st := &availState{
		query: ui.NewSignal(page.Search), limit: ui.NewSignal(availPageSize),
		chosen: ui.NewSignalFunc(availChosen{}, nil),
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		r.availBody(k, page.Name, st)
	})
}

// The states of the page of the versions to download.
const (
	availProfileWaiting = iota
	availVersionsWaiting
	availListed
)

// availBody makes the page: the plugin, with the choice of its search, above, and the
// versions below. The versions wait while the plugin's profile and the versions load,
// and show their failure, with a retry, when they fail.
func (r *Root) availBody(k kit.Ctx, name string, st *availState) {
	profile := r.src.profile.use(k, name)
	inventory := r.src.inventory.use(k, one{})
	prof := profile.SelectFunc(func(res *app.Resource[*remote.Profile]) *remote.Profile {
		value, _ := res.Value()
		return value
	}, func(a, b *remote.Profile) bool { return reflect.DeepEqual(a, b) })
	loaded := func() bool {
		_, loaded := profile.Get().Value()
		return loaded
	}
	searchValue := func() string { return availSearchValue(prof.Get()) }
	// A new choice of search lists other versions, which the filters of the last ones may
	// match none of: as the web does, the filters and the page are cleared.
	ui.Watch(func() wanted[string] { return wanted[string]{key: searchValue(), on: loaded()} }, func(w, _ wanted[string]) {
		if w.on && w.key != st.search {
			st.search = w.key
			st.chosen.Set(availChosen{})
			st.limit.Set(availPageSize)
		}
	})
	versions := r.src.versions.followIf(k, func() (versionsKey, bool) {
		return versionsKey{name: name, search: searchValue()}, loaded()
	})
	installed := func() map[string]bool {
		inv, _ := inventory.Get().Value()
		return availInstalled(inv, name)
	}
	ui.Row().Style(s.Padding(8, 16, 8, 16), s.Gap(12), s.GapY(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
		sdkAvatar(k, name, 32)
		kit.Label(k, name, kit.Type(kit.TitleMedium), k.Colors().OnSurface, kit.Monospace(), kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
		ui.Show(func() bool { return prof.Get() != nil && prof.Get().Search != nil }, func() {
			r.availChoiceButton(k, name, prof.Get)
		})
	})
	state := func() int {
		switch {
		case !loaded():
			return availProfileWaiting
		case partOf(versions()) != partReady:
			return availVersionsWaiting
		}
		return availListed
	}
	ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.DynamicOn(state, func(state int) {
			switch state {
			case availProfileWaiting:
				availStatus(k, r.service, profile.Get, msg("loading"))
			case availVersionsWaiting:
				availStatus(k, r.service, versions, msg("availableLoading"))
			default:
				list := ui.NewMemoFunc(func() []remote.AvailableVersion {
					list, _ := versions().Value()
					return list
				}, func(a, b []remote.AvailableVersion) bool { return reflect.DeepEqual(a, b) })
				r.availList(k, name, st, prof.Get, list.Get, installed)
			}
		})
	})
}

// availStatus shows what a read that has no value yet shows, which res gives: its
// failure, or the label of its loading.
func availStatus[T any](k kit.Ctx, svc *app.Service, res func() app.Resource[T], loading func() string) {
	ui.DynamicOn(func() bool { return res().Phase() == app.Failed }, func(failed bool) {
		if failed {
			availFailed(k, svc, func() string { return noticeText(app.KindOf(res().Err())) })
			return
		}
		kit.LoadingMessage(k, loading, msg("loading"))
	})
}

// availFailed shows a failure of a read, with the text of its cause, which it follows,
// and a retry that reads everything again.
func availFailed(k kit.Ctx, svc *app.Service, cause func() string) {
	kit.StatusMessage(k, func() kit.StatusSpec {
		return kit.StatusSpec{
			Icon:    "error",
			IsError: true,
			Title:   tr("phoneFailed"),
			Body:    cause(),
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "retry", Kind: kit.TonalButton, Label: tr("actionRetry"), Icon: "retry", OnClick: svc.Refresh,
					}
				})
			}},
		}
	})
}

// availFilter is a value of a filter of the list, by which its chip is kept.
type availFilter struct {
	facet, value string
}

// availList makes the list of the versions: the search, the filters and the count
// above it, and below them the first versions of the list that match, which the "show
// more" adds to. A version that the computer has installed is marked, and has no
// install action.
func (r *Root) availList(k kit.Ctx, name string, st *availState, prof func() *remote.Profile, versions func() []remote.AvailableVersion,
	installed func() map[string]bool,
) {
	cs := k.Colors()
	showSource := func() bool {
		var search *remote.ProfileSearch
		if p := prof(); p != nil {
			search = p.Search
		}
		current, _ := availChoiceOf(search, availSearchValue(prof()))
		return current.Everything
	}
	rows := ui.NewMemoFunc(func() []remote.AvailableVersion {
		return availRows(versions(), strings.ToLower(st.query.Get()), st.chosen.Get())
	}, func(a, b []remote.AvailableVersion) bool { return reflect.DeepEqual(a, b) })
	filters := func() []availFilter {
		var filters []availFilter
		for _, facet := range availFacets(prof(), versions()) {
			for _, value := range facet.Values {
				filters = append(filters, availFilter{facet: facet.ID, value: value})
			}
		}
		return filters
	}
	ui.Column().Style(s.Padding(0, 16, 8, 16)).Children(func() {
		kit.SearchBar(k, func() kit.SearchBarSpec {
			return kit.SearchBarSpec{
				ID:           "search",
				Hint:         tr("phoneSearch"),
				Text:         st.query,
				ClearTooltip: tr("phoneClearSearch"),
				OnChange:     func(string) { st.limit.Set(availPageSize) },
			}
		})
	})
	ui.Show(func() bool { return len(filters()) > 0 }, func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(8), s.Padding(0, 16, 8, 16)).Children(func() {
			ui.For(filters, func(f availFilter) availFilter { return f }, func(f availFilter) {
				kit.FilterChip(k, func() kit.ChipSpec {
					return kit.ChipSpec{
						ID:       f.facet + ":" + f.value,
						Label:    f.value,
						Selected: st.chosen.Get()[f.facet][f.value],
						OnClick: func() {
							chosen := availCopy(st.chosen.Peek())
							availToggle(chosen, f.facet, f.value)
							st.chosen.Set(chosen)
							st.limit.Set(availPageSize)
						},
					}
				})
			})
		})
	})
	ui.Column().Style(s.Padding(0, 16, 8, 16)).Children(func() {
		kit.Label(k, func() string { return versionCount(len(rows.Get())) }, kit.Type(kit.LabelLarge), cs.OnSurfaceVariant)
	})
	ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
		kit.StatusMessage(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "notFound", Title: tr("availableEmpty")} })
	}, func() {
		rest := func() int { return len(rows.Get()) - min(len(rows.Get()), st.limit.Get()) }
		kit.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Padding(0, 16, 16, 16), s.Gap(12)).Children(func() {
				kit.ListGroup(k, func() []kit.ListItemSpec {
					shown := rows.Get()
					if len(shown) > st.limit.Get() {
						shown = shown[:st.limit.Get()]
					}
					items := make([]kit.ListItemSpec, 0, len(shown))
					for _, version := range shown {
						now := itemOf(rows.Get, availVersion, version.Version)
						items = append(items, r.availRowItem(k, name, version, now, showSource, installed))
					}
					return items
				})
				ui.Show(func() bool { return rest() > 0 }, func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:      "showMore",
							Kind:    kit.TonalButton,
							Label:   tr("phoneShowMore", "count", rest()),
							OnClick: func() { st.limit.Set(st.limit.Peek() + availPageStep) },
						}
					})
				})
			})
		})
	})
}

// availVersion is the key of a version that can be downloaded.
func availVersion(version remote.AvailableVersion) string { return version.Version }

// availCopy is a copy of the filters that are on, which a change makes anew.
func availCopy(chosen availChosen) availChosen {
	out := availChosen{}
	for facet, values := range chosen {
		out[facet] = maps.Clone(values)
	}
	return out
}

// availRowItem is the row of one version: the version, with the tags of its source,
// its note and its installation, and its additions below. A version that is not
// installed has the install button, and the menu of installing and using it; while it
// is installed, or reinstalled, its row says how far it has come. version is the version
// as a binding makes the row, and now gives it as it is, which the parts of the row
// follow.
func (r *Root) availRowItem(k kit.Ctx, name string, version remote.AvailableVersion, now func() remote.AvailableVersion,
	showSource func() bool, installed func() map[string]bool,
) kit.ListItemSpec {
	isInstalled := func() bool { return installed()[version.Version] }
	installing := func() (remote.Task, bool) {
		return installingTask(r.tasks.Get().Tasks, r.place.Get().Environment, name, version.Version)
	}
	item := kit.ListItemSpec{
		ID:   version.Version,
		Name: version.Version,
		TitleWidget: func(foreground func() kit.Color) {
			ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(4), s.Align(s.Center)).Children(func() {
				kit.Label(k, version.Version, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
				tags := func() []kit.TagSpec {
					var tags []kit.TagSpec
					v := now()
					if source := availSourceName(v); showSource() && source != "" {
						tags = append(tags, kit.TagSpec{Label: source})
					}
					if v.HasNote {
						tags = append(tags, kit.TagSpec{Label: v.Note})
					}
					if isInstalled() {
						tags = append(tags, kit.TagSpec{Label: tr("versionInstalled"), Icon: "check"})
					}
					return tags
				}
				ui.For(func() []indexedTag { return indexTags(tags()) }, func(tag indexedTag) indexedTag { return tag }, func(tag indexedTag) {
					kit.Tag(k, tag.tag)
				})
			})
		},
		Subtitle: availAdditions(version.Additions),
	}
	if _, busy := installing(); !busy && isInstalled() {
		return item
	}
	item.Trailing = func() {
		ui.DynamicOn(func() bool { _, busy := installing(); return busy }, func(busy bool) {
			if busy {
				// While a version is installed, or reinstalled, its row says how far it has come.
				task := func() remote.Task {
					task, _ := installing()
					return task
				}
				pages.TaskProgress(k, tr, func() pages.TaskInfo { return taskInfo(task()) }, func() { r.taskCancel(ui.Untrack(task).ID) })
				return
			}
			ui.Show(func() bool { return !isInstalled() }, func() {
				kit.SplitButton(k, func() kit.SplitButtonSpec {
					return kit.SplitButtonSpec{
						ID:    "install",
						Label: tr("versionInstall"),
						Icon:  "install",
						OnClick: func() {
							r.runTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: version.Version})
						},
						MenuTooltip: tr("phoneActions"),
						Items: []kit.MenuItem{{
							Label: tr("versionInstallUse"),
							Icon:  "check",
							OnClick: func() {
								r.runTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: version.Version, Use: true})
							},
						}},
					}
				})
			})
		})
	}
	return item
}
