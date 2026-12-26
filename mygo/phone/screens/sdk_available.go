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
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// availState is what the list of the versions to download keeps while its page
// shows: the search, the kind of version, the filters that are on and how many versions
// the list shows.
type availState struct {
	query  *ui.Signal[string]
	kind   *ui.Signal[string]
	limit  *ui.Signal[int]
	chosen *ui.Signal[availChosen]
	// picked is the choice of search that the person made, which lists at once, until the computer says it.
	picked *ui.Signal[asked[string]]
	// search is the choice of search that the filters and the limit were set for. Only
	// the main thread reads it.
	search string
}

// downloadPage is the page of the versions of a plugin that can be downloaded,
// which opens searched for the search of the page, if it has one.
func (r *Root) downloadPage(k kit.Ctx, page app.Page) {
	st := &availState{
		query: ui.NewSignal(page.Search), kind: ui.NewSignal(availKindAll), limit: ui.NewSignal(availPageSize),
		chosen: ui.NewSignalFunc(availChosen{}, nil), picked: ui.NewSignal(asked[string]{}),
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
	followComputer(st.picked, func() (string, uint64, bool) {
		answer := profile.Get().Answer()
		shown := prof.Get()
		return availSearchValue(shown), answer, shown != nil
	})
	searchValue := func() string { return chosenValue(st.picked, availSearchValue(prof.Get())) }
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
	view := r.environments(k)
	readOnly := func() bool { return view().outdated() }
	ui.Row().Style(s.Padding(8, 16, 8, 16), s.Gap(12), s.GapY(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
		sdkAvatar(k, name, 32)
		kit.Label(k, name, kit.Type(kit.TitleMedium), k.Colors().OnSurface, kit.Monospace(), kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
		ui.Show(func() bool { return prof.Get() != nil && prof.Get().Search != nil }, func() {
			r.availChoiceButton(k, name, prof.Get, st.picked)
		})
		// Installing by name needs no list: it stays while the list cannot be read.
		ui.Show(func() bool { return !readOnly() }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "installByName", Kind: kit.TextButton, Icon: "terminal", Label: tr("availableInstallByName"),
					OnClick: func() { r.availOpenInstallName(k.Env, name, ui.Untrack(prof.Get), "") },
				}
			})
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
				r.availList(k, name, st, prof.Get, list.Get, installed, readOnly)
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

// availList makes the list of the versions: the search above it, and below, scrolling with the list, the kinds, the filters
// and the count, then the first versions of the list that match, which the "show more" adds to. A version that the computer
// has installed is marked, and has no install action, as none has where vfox is only read.
func (r *Root) availList(k kit.Ctx, name string, st *availState, prof func() *remote.Profile, versions func() []remote.AvailableVersion,
	installed func() map[string]bool, readOnly func() bool,
) {
	cs := k.Colors()
	showSource := func() bool {
		var search *remote.ProfileSearch
		if p := prof(); p != nil {
			search = p.Search
		}
		current, _ := availChoiceOf(search, chosenValue(st.picked, availSearchValue(prof())))
		return current.Everything
	}
	rows := ui.NewMemoFunc(func() []remote.AvailableVersion {
		return availRows(versions(), strings.ToLower(st.query.Get()), st.chosen.Get(), st.kind.Get(), installed())
	}, func(a, b []remote.AvailableVersion) bool { return reflect.DeepEqual(a, b) })
	// The projects that miss each version, which its row names.
	projects := r.src.projects.use(k, one{})
	needed := ui.NewMemoFunc(func() map[string][]string {
		listed, _ := projects.Get().Value()
		return projectsMissing(listed, name)
	}, func(a, b map[string][]string) bool { return maps.EqualFunc(a, b, slices.Equal) })
	// The versions that a task installs. The rows are made again only as this set changes,
	// and not at each step of the progress of a task. It notes when a version leaves the set,
	// which is when its work ended (worked), as the row of the desktop does for itself: a row
	// here is made again with the set, and does not keep it.
	was, worked := map[string]bool{}, map[string]time.Time{}
	busy := ui.NewMemoFunc(func() map[string]bool {
		set := installingVersions(r.tasks.Get().Tasks, r.place.Get().Environment, name)
		now := ui.Current().Now()
		for version := range was {
			if !set[version] {
				worked[version] = now
			}
		}
		for version, ended := range worked {
			if now.Sub(ended) >= pages.CheckWindow {
				delete(worked, version)
			}
		}
		was = set
		return set
	}, maps.Equal[map[string]bool, map[string]bool])
	groups := ui.NewMemoFunc(func() []availFacet {
		return availFacets(prof(), versions())
	}, func(a, b []availFacet) bool { return reflect.DeepEqual(a, b) })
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
	rest := func() int { return len(rows.Get()) - min(len(rows.Get()), st.limit.Get()) }
	// The versions rise one after another as they are listed (pages.Arrival).
	var arrival pages.Arrival
	// The check of a version that is installed is stamped on as it comes where its work is on, or ended a moment ago (pages.CheckWindow),
	// as the desktop does it. A row that is made at any other time has its check as it is: the rows that a filter, a search and "show
	// more" make are not the end of any work. It first brings busy up to date, so that it does not matter which of the tasks and the
	// installed versions the phone has read first.
	stamped := func(version string) bool {
		if ui.Untrack(busy.Get)[version] {
			return true
		}
		ended, ok := worked[version]
		return ok && ui.Current().Now().Sub(ended) < pages.CheckWindow
	}
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 16, 16), s.Gap(12)).Children(func() {
			availKinds(k, st)
			availFacetRows(k, st, groups.Get)
			// The number rolls as the search, the filter or the kind of version changes what the list shows, and as the registry brings more.
			// A plugin that lists no version at all has no count, as in the web interface.
			none := func() bool { return len(versions()) == 0 }
			ui.Show(func() bool { return !none() }, func() {
				kit.Counted(k, func() string { return versionCount(len(rows.Get())) }, func() int { return len(rows.Get()) },
					kit.Type(kit.LabelLarge), cs.OnSurfaceVariant)
			})
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				r.availNothing(k, name, st, prof, none, readOnly)
			}, func() {
				arrival.Group(k, "available", 0, func() []kit.ListItemSpec {
					shown := rows.Get()
					if len(shown) > st.limit.Get() {
						shown = shown[:st.limit.Get()]
					}
					items := make([]kit.ListItemSpec, 0, len(shown))
					for _, version := range shown {
						now := itemOf(rows.Get, availVersion, version.Version)
						neededBy := func() []string { return needed.Get()[version.Version] }
						items = append(items, r.availRowItem(k, name, version, now, showSource, installed, neededBy, readOnly, busy.Get()[version.Version],
							func() bool { return stamped(version.Version) }))
					}
					return items
				})
				ui.Show(func() bool { return rest() > 0 }, func() {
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
	})
}

// availNothing says that no version matches, or, in the words of the web interface, that the plugin lists none (none), and offers,
// while what is searched can name a version, to install it by its name, as the list may not name it.
func (r *Root) availNothing(k kit.Ctx, name string, st *availState, prof func() *remote.Profile, none, readOnly func() bool) {
	kit.StatusMessage(k, func() kit.StatusSpec {
		spec := kit.StatusSpec{Icon: "notFound", Title: tr("availableEmpty")}
		if none() {
			spec.Title = tr("availableNone")
		}
		spec.NoActions = !availValidSpec(availTrim(st.query.Get())) || readOnly()
		spec.Actions = []func(){func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "installNamed", Kind: kit.TonalButton, Icon: "terminal",
					Label:   tr("phoneInstallNamed", "query", availTrim(st.query.Get())),
					OnClick: func() { r.availOpenInstallName(k.Env, name, ui.Untrack(prof), availTrim(st.query.Peek())) },
				}
			})
		}}
		return spec
	})
}

// availKinds are the kinds of version that the list can be narrowed to: all of them, those with a note such as LTS, and those
// that are installed.
func availKinds(k kit.Ctx, st *availState) {
	size := ui.Current().Size()
	ui.Row().Children(func() {
		kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
			return kit.ButtonGroupSpec{
				ID: "availKind",
				Segments: []kit.Segment{
					{Value: availKindAll, Label: tr("availableFilterAll")},
					{Value: availKindTagged, Label: tr("availableFilterTagged")},
					{Value: availKindInstalled, Label: tr("availableFilterInstalled")},
				},
				Selected: st.kind.Get(),
				OnSelect: func(kind string) {
					st.kind.Set(kind)
					st.limit.Set(availPageSize)
				},
				MaxWidth: size.Get().Width - 32,
			}
		})
	})
}

// availFacetRows is a row of chips for each facet of the profile that some listed version has a value of, with the label of the
// facet in front, and the button that clears them while one is on. The chips of one facet are alternatives, and the facets narrow
// each other.
func availFacetRows(k kit.Ctx, st *availState, groups func() []availFacet) {
	cs := k.Colors()
	ui.For(groups, func(f availFacet) string { return f.ID }, func(first availFacet) {
		id := first.ID
		group := func() availFacet {
			all := groups()
			if i := slices.IndexFunc(all, func(g availFacet) bool { return g.ID == id }); i >= 0 {
				return all[i]
			}
			return availFacet{ID: id}
		}
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(8), s.Align(s.Center)).Children(func() {
			kit.Label(k, func() string { return group().Label.In(availChinese()) }, kit.Type(kit.LabelLarge), cs.OnSurfaceVariant)
			ui.For(func() []string { return group().Values }, func(value string) string { return value }, func(value string) {
				kit.FilterChip(k, func() kit.ChipSpec {
					return kit.ChipSpec{
						ID:       id + ":" + value,
						Label:    value,
						Selected: st.chosen.Get()[id][value],
						OnClick: func() {
							chosen := availCopy(st.chosen.Peek())
							availToggle(chosen, id, value)
							st.chosen.Set(chosen)
							st.limit.Set(availPageSize)
						},
					}
				})
			})
		})
	})
	ui.Show(func() bool { return len(st.chosen.Get()) > 0 }, func() {
		ui.Row().Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "clearFilters", Kind: kit.TextButton, Icon: "close", Label: tr("availableClearFilters"),
					OnClick: func() {
						st.chosen.Set(availChosen{})
						st.limit.Set(availPageSize)
					},
				}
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
// its note, its installation and the projects that miss it, and its additions below. A version that is not
// installed has the install button, and the menu of installing and using it; while it
// is installed, or reinstalled, its row says how far it has come. version is the version
// as a binding makes the row, and now gives it as it is, which the parts of the row
// follow.
func (r *Root) availRowItem(k kit.Ctx, name string, version remote.AvailableVersion, now func() remote.AvailableVersion,
	showSource func() bool, installed func() map[string]bool, neededBy func() []string, readOnly func() bool, busy bool, stamped func() bool,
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
					for _, project := range neededBy() {
						tags = append(tags, kit.TagSpec{Label: tr("versionNeededBy", "project", project), Icon: "projects"})
					}
					return tags
				}
				ui.For(func() []indexedTag { return indexTags(tags()) }, func(tag indexedTag) indexedTag { return tag }, func(tag indexedTag) {
					// The check of the version that the work ended in is stamped on where the progress was, and is there at once where the
					// row is made with it.
					if tag.tag.Icon == "check" && stamped() {
						pages.Stamp(k, func() { kit.Tag(k, tag.tag) })
						return
					}
					kit.Tag(k, tag.tag)
				})
			})
		},
		Subtitle: availAdditions(version.Additions),
	}
	if !busy && (isInstalled() || readOnly()) {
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
				// The buttons give way to the progress, which comes in from the end.
				pages.Slide(k, 1, 0, func() {
					pages.TaskProgress(k, tr, func() pages.TaskInfo { return taskInfo(task()) }, func() { r.taskCancel(ui.Untrack(task).ID) })
				})
				return
			}
			ui.Show(func() bool { return !isInstalled() && !readOnly() }, func() {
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
