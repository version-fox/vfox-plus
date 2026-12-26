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

// The notices (docs/en/dev/ui-spec.md#notices): what needs the person, and what became of it. The computer decides them
// and the phone draws them (app.Service.Notices): what each says, and what the overview lists of them, is what the pages of the
// desktop say (pages.Title, pages.OverviewOf, pages.Groups…). This file has what the overview and the page of the notices share:
// the states, the marking, and where the keyboard focus goes as a notice leaves its list; the rows are in notices_rows.go, the
// section of the overview in overview_attention.go, and the page here.

import (
	"reflect"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The states of the notices that the computer lists: there are some, there are none, the computer has no route of them
// (it is older than the phone), it could not say them, or it has not said them yet.
const (
	noticesListed = iota
	noticesNone
	noticesOld
	noticesFailed
	noticesLoading
)

// noticesStateOf is where the notices stand: a list that has loaded is shown whatever a later read says, as the other lists are.
// A computer with an older vfox+ answers 404, which says that it decides no notices; the phone works out none of its own.
func noticesStateOf(res app.Resource[notice.Snapshot]) int {
	snapshot, loaded := res.Value()
	switch {
	case loaded && len(snapshot.Notices) > 0:
		return noticesListed
	case loaded:
		return noticesNone
	case app.KindOf(res.Err()) == app.KindNotFound:
		return noticesOld
	case res.Err() != nil:
		return noticesFailed
	}
	return noticesLoading
}

// noticesByID gives the notices of a snapshot by their IDs, which a binding follows: the parts of a row that are made once ask
// for the notice of their row, whose data change as the computer says. A notice that is gone is the zero Notice.
func noticesByID(snapshot func() notice.Snapshot) func(id string) notice.Notice {
	byID := ui.NewMemoFunc(func() map[string]notice.Notice {
		list := snapshot().Notices
		found := make(map[string]notice.Notice, len(list))
		for _, n := range list {
			found[n.ID] = n
		}
		return found
	}, func(a, b map[string]notice.Notice) bool { return reflect.DeepEqual(a, b) })
	return func(id string) notice.Notice { return byID.Get()[id] }
}

// snapshotOf is the notices that the resource has, none while it has loaded none.
func snapshotOf(res func() app.Resource[notice.Snapshot]) func() notice.Snapshot {
	return func() notice.Snapshot {
		snapshot, _ := res().Value()
		return snapshot
	}
}

// markNotices marks notices as read, or makes them new again, in the background: the phone shows it at once (app.Service.MarkNotices),
// and says so in a snack bar once the computer has answered, with the way to put them back, which marks exactly those that the
// computer changed the other way. It never asks first. The mark, and its undo, are made at the place where the person was when
// they pressed.
func (r *Root) markNotices(place app.Place, read bool, ids []string, all bool) {
	r.service.MarkNoticesAt(place, read, ids, all, r.saysMarked(place, read))
}

// saysMarked is what says which notices the computer changed as they were marked read, or new again, at place, with the Undo
// that marks exactly those the other way.
func (r *Root) saysMarked(place app.Place, read bool) func(changed []string) {
	return func(changed []string) {
		if len(changed) == 0 {
			return
		}
		r.later(func() {
			r.offer(place, kit.Snack{
				Text:   pages.Marked(once, read, len(changed)),
				Action: once("actionUndo"),
				// Of the marks of a place, the last is the one that can be undone: it takes the place of the one before it.
				Group: undoGroup(place, "notice-marks"),
				OnAction: func() {
					r.service.UndoMarkNoticesAt(place, !read, changed, r.saysMarked(place, !read))
				},
			})
		})
	}
}

// focusHandle is a button that the keyboard focus can go to: the one that marks a notice, or the one of the header of the overview that opens
// the page of them. The button of a notice that moves from one list to another is made again in the other, before the old one is taken away:
// the handle tells the one that is current.
type focusHandle struct {
	el ui.Element
}

// markKey is the button that marks the notice of id in the page of path, "" for the tabs: a page of the notices that was
// left is kept, hidden, with buttons of the notices that the overview lists too.
type markKey struct{ path, id string }

// markButton is the icon button at the end of the row of a notice that marks it as read, or, on the page of the notices, makes a
// notice that was read new again. Its tooltip says what it does, and its name which notice it is of, which a list of them needs. list
// gives the IDs of the notices of the list that the row is in, in order, for the focus to go to the next button as the row leaves, and
// fallback the button that it goes to where there is none.
func (r *Root) markButton(k kit.Ctx, id string, at func() notice.Notice, read bool, list func() []string, fallback func() *focusHandle) {
	key := markKey{id: id}
	if page, ok := k.Scope.(*pageScope); ok && page != nil {
		key.path = page.path
	}
	handle := &focusHandle{}
	handle.el = kit.IconButton(k, func() kit.IconButtonSpec {
		n := at()
		spec := kit.IconButtonSpec{
			ID: "markRead", Icon: "markRead", Tooltip: tr("noticesMarkRead"), Name: pages.MarkName(tr, true, n),
			OnClick: func() { r.markOne(key, true, list, fallback) },
		}
		if !read {
			spec.ID, spec.Icon, spec.Tooltip, spec.Name = "markUnread", "markUnread", tr("noticesMarkUnread"), pages.MarkName(tr, false, n)
			spec.OnClick = func() { r.markOne(key, false, list, fallback) }
		}
		return spec
	})
	r.markButtons[key] = handle
	ui.OnCleanup(func() {
		if r.markButtons[key] == handle {
			delete(r.markButtons, key)
		}
	})
}

// markOne marks the notice of the button of key as the person pressed it, and has the keyboard focus go on to the next
// notice of its page.
func (r *Root) markOne(key markKey, read bool, list func() []string, fallback func() *focusHandle) {
	ids := list()
	r.markNotices(r.service.Place(), read, []string{key.id}, false)
	r.focusAfter(key, ids, fallback())
}

// focusAfter moves the keyboard focus from the button of key, whose notice leaves the list ids as it is marked, to the
// button of the notice after it in its page, or before it where it is the last, and to fallback where it was the only one:
// the focus does not go to nowhere as the element that holds it goes away.
func (r *Root) focusAfter(key markKey, ids []string, fallback *focusHandle) {
	at := slices.Index(ids, key.id)
	if at >= 0 {
		for _, other := range []int{at + 1, at - 1} {
			if other < 0 || other >= len(ids) {
				continue
			}
			if handle := r.markButtons[markKey{key.path, ids[other]}]; handle != nil && handle.el.Valid() {
				handle.el.Focus()
				return
			}
		}
	}
	if fallback != nil && fallback.el.Valid() {
		fallback.el.Focus()
	}
}

// markAllButton is the icon button that marks every notice that is new as read, in the header of the section of the overview and in that of
// the page of the notices. shown says whether it is there (the section keeps it for two or more that are new, the page for one), and focus gives
// the button that the keyboard focus goes to once there is nothing left to mark, as this one goes away.
func (r *Root) markAllButton(k kit.Ctx, shown func() bool, focus func() *focusHandle) {
	ui.Show(shown, func() {
		kit.IconButton(k, func() kit.IconButtonSpec {
			return kit.IconButtonSpec{
				ID: "markAll", Icon: "markAllRead", Tooltip: tr("noticesMarkAllRead"),
				OnClick: func() {
					r.markNotices(r.service.Place(), true, nil, true)
					if handle := focus(); handle != nil && handle.el.Valid() {
						handle.el.Focus()
					}
				},
			}
		})
	})
}

// noticesActions are the buttons in the bar of the page of the notices: the one that marks every notice that is new as read, while
// there is one, after which the focus is on the way back.
func (r *Root) noticesActions(k kit.Ctx) {
	res := r.src.notices.use(k, one{})
	path := ""
	if page, ok := k.Scope.(*pageScope); ok && page != nil {
		path = page.path
	}
	r.markAllButton(k, func() bool {
		snapshot, _ := res.Get().Value()
		return snapshot.Unread >= 1
	}, func() *focusHandle { return r.backs[path] })
}

// openNotices shows the page of every notice above the page shown.
func (r *Root) openNotices() {
	r.app.Push(app.Page{Kind: app.PageNotices})
}

// minuteClock is the time as the rows of a page say how long ago things were, which it says again each minute, for as long as the page
// shows: a row that said "just now" does not say it for an hour. It is one timer for the page and none for a row. The router keeps the pages
// that were left, hidden, and the timer of one that is hidden would only tick for nobody, so it stops there, and the clock is set right as
// the page shows again. A binding that reads the signal follows it.
func (r *Root) minuteClock(k kit.Ctx) *ui.Signal[time.Time] {
	c := ui.Current()
	now := ui.NewSignal(r.clock())
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	var tick func()
	schedule := func(at time.Time) { cancel = c.After(untilNextMinute(at), tick) }
	tick = func() {
		at := r.clock()
		now.Set(at)
		schedule(at)
	}
	page, _ := k.Scope.(*pageScope)
	ui.Watch(func() bool { return page == nil || r.router.Path() == page.path }, func(shows, _ bool) {
		stop()
		if shows {
			at := r.clock()
			now.Set(at)
			schedule(at)
		}
	})
	ui.OnCleanup(stop)
	return now
}

// untilNextMinute is how long it is from at to the start of the next minute, which is when the least of the times that the rows say changes
// for a notice that appeared at the start of a minute; it is never zero.
func untilNextMinute(at time.Time) time.Duration {
	return at.Truncate(time.Minute).Add(time.Minute).Sub(at)
}

// The groups of the page of the notices, in the order that it lists them in: it makes each once, and shows it while there are notices of its state.
var noticeGroups = []notice.State{notice.StateNew, notice.StateRead, notice.StateResolved}

// noticesPage is the page of every notice that the computer knows of the environment, in the groups of the desktop's page of them
// (pages.Groups): those that are new, those that were marked as read, and those that were put right and are kept for a while, which
// are folded away under their header while there are others. A row opens what its notice is about, where that is still there. It
// says how long ago each notice appeared, was marked or was resolved, and says it again as the minutes pass.
func (r *Root) noticesPage(k kit.Ctx) {
	res := r.src.notices.use(k, one{})
	projects := r.src.projects.use(k, one{})
	inventory := r.src.inventory.use(k, one{})
	view := r.environments(k)
	// The findings that are ignored are listed under the notices, and a notice that was resolved by ignoring is left out.
	doctor := r.src.doctor.followIf(k, func() (doctorKey, bool) { return doctorKey{}, view().ready() })
	ignored := ui.NewMemoFunc(func() []remote.DoctorFinding {
		report, _ := doctor().Value()
		return ignoredOf(report)
	}, func(a, b []remote.DoctorFinding) bool { return reflect.DeepEqual(a, b) })
	ignoredOpen := ui.NewSignal(false)
	all := snapshotOf(res.Get)
	snapshot := func() notice.Snapshot { return withoutIgnored(all(), ignored.Get()) }
	by := noticesByID(snapshot)
	clock := r.minuteClock(k)
	groups := ui.NewMemoFunc(func() []pages.Group {
		return pages.Groups(tr, snapshot())
	}, func(a, b []pages.Group) bool { return reflect.DeepEqual(a, b) })
	state := ui.NewMemo(func() int {
		state := noticesStateOf(res.Get())
		if state == noticesListed && len(snapshot().Notices) == 0 {
			return noticesNone
		}
		return state
	})
	target := noticeTargets{
		projects: func() remote.Projects { list, _ := projects.Get().Value(); return list },
		sdks: func() []remote.InstalledSdk {
			inventory, _ := inventory.Get().Value()
			return inventory.Installed.Value
		},
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(state.Get, func(state int) {
			switch state {
			case noticesListed:
				r.noticeGroupsView(k, groups.Get, by, clock.Get, target, func() { r.ignoredSection(k, ignored.Get, ignoredOpen) })
			case noticesNone:
				// The badge of the message is the small picture that is awake on touch (calmMark).
				title, body := func() string { return tr("noticesEmptyTitle") }, func() string { return tr("noticesEmptyBody") }
				ui.Show(func() bool { return len(ignored.Get()) == 0 }, func() {
					calmStatusView(k, "notices-empty", "notices", shapes.ShapeSunny, title, body)
				}, func() {
					ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Column().Style(s.Padding(0, 16, 24, 16)).Children(func() {
							calmStatus(k, "notices-empty", "notices", shapes.ShapeSunny, title, body)
							r.ignoredSection(k, ignored.Get, ignoredOpen)
						})
					})
				})
			case noticesOld:
				statusView(k, func() kit.StatusSpec { return kit.StatusSpec{Icon: "notices", Title: tr("phoneNoticesOld")} })
			case noticesFailed:
				statusView(k, func() kit.StatusSpec {
					return kit.StatusSpec{
						Icon: "error", IsError: true, Title: tr("noticesLoadError"), Body: noticeText(app.KindOf(res.Get().Err())),
						Actions: []func(){func() { r.retryNoticesButton(k) }},
					}
				})
			default:
				kit.LoadingMessage(k, "", msg("loading"))
			}
		})
	})
}

// retryNoticesButton asks the computer for what it could not say again.
func (r *Root) retryNoticesButton(k kit.Ctx) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{ID: "retry", Kind: kit.TonalButton, Label: tr("actionRetry"), Icon: "retry", OnClick: r.service.Refresh}
	})
}

// noticeGroupsView is the groups of the notices, in a list that scrolls: each has a header, and the notices under it in the order that the
// computer gives them. The group of what was put right is folded away under its header unless it is the only one. after builds what follows
// the groups.
func (r *Root) noticeGroupsView(k kit.Ctx, groups func() []pages.Group, by func(string) notice.Notice, now func() time.Time, target noticeTargets,
	after func(),
) {
	resolvedOpen := ui.NewSignal(false)
	// The notices of every group, in the order that they are listed in, which the focus goes through as one is marked.
	ids := func() []string {
		var ids []string
		for _, g := range groups() {
			for _, n := range g.Notices {
				ids = append(ids, n.ID)
			}
		}
		return ids
	}
	path := ""
	if page, ok := k.Scope.(*pageScope); ok && page != nil {
		path = page.path
	}
	back := func() *focusHandle { return r.backs[path] }
	group := func(state notice.State) (pages.Group, bool) {
		for _, g := range groups() {
			if g.State == state {
				return g, true
			}
		}
		return pages.Group{}, false
	}
	// The titles of the groups and the notices settle in one after another as the page is shown (pages.Arrival): the first eight, from
	// below, and the others are where they are. A row that is made after the page was shown, as one is when a notice is marked and
	// grows into another group, is in its place at once.
	arrival := &pages.Arrival{}
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 24, 16)).Children(func() {
			for _, state := range noticeGroups {
				ui.Show(func() bool { _, has := group(state); return has }, func() {
					ui.Column().Key("group/" + string(state)).Style(s.Gap(2)).Children(func() {
						// The title and the line under it come in as one part, 2 dp apart as they are in the group.
						comesIn(k, arrival, func() {
							r.noticeGroupHeader(k, state, group, resolvedOpen, func() bool { return len(groups()) == 1 })
						}).Style(s.Gap(2))
						ui.Show(func() bool { return state != notice.StateResolved || resolvedOpen.Get() || len(groups()) == 1 }, func() {
							r.noticeGroupRows(k, state, group, by, now, target, ids, back, arrival)
						})
					})
				})
			}
			after()
		})
	})
}

// noticeGroupHeader is the title of a group of the page, with the line under it that says how a notice gets into the group and out of it.
// The header of the group of what was put right is a button that opens and shuts it, with how many there are, while there is another group to
// give way to; alone, it is a title as the others are, and the group is open.
func (r *Root) noticeGroupHeader(k kit.Ctx, state notice.State, group func(notice.State) (pages.Group, bool), open *ui.Signal[bool], only func() bool) {
	title := func() string { g, _ := group(state); return g.Title }
	// The number in the title rolls as a notice is marked, comes or is put right; the group is not shown once it has none.
	count := func() int { g, _ := group(state); return len(g.Notices) }
	folds := func() bool { return state == notice.StateResolved && !only() }
	ui.DynamicOn(folds, func(folds bool) {
		if !folds {
			kit.GroupHeader(k, title, nil, kit.TitleCount(count))
			return
		}
		ui.Row().Style(s.Padding(16, 0, 0, 0)).Children(func() {
			kit.Discloses(kit.Button(k, func() kit.ButtonSpec {
				icon := "expandMore"
				if open.Get() {
					icon = "expandLess"
				}
				return kit.ButtonSpec{
					ID: "resolved", Kind: kit.TextButton, Icon: icon, Label: title(), Count: count,
					OnClick: func() { open.Set(!open.Peek()) },
				}
			}), open.Get, expandedWords)
		})
	})
	ui.Show(func() bool {
		g, _ := group(state)
		return g.Note != "" && (!folds() || open.Get())
	}, func() {
		kit.Label(k, func() string { g, _ := group(state); return g.Note }, kit.Type(kit.BodySmall), k.Colors().OnSurfaceVariant, kit.Breakable()).
			Style(s.Margin(0, 16, 8, 16))
	})
}
