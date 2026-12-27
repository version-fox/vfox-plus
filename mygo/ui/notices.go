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

// The notices (docs/en/dev/ui-spec.md#notices): what needs the person in the environment that the pages show, and what became
// of it. The computer decides them once (state.Notices), and the rules of how they are told are shared with the phone
// (package pages); this file draws them: the rows of the overview and of the page of all of them, the button that marks one
// as read, and the badge on the Overview of the navigation.

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// noticeMark is what a press on a button that marks notices does.
type noticeMark int

const (
	// markRead marks the notices that it is given as read, markUnread makes them new again, and markAllRead marks every notice
	// that is new.
	markRead noticeMark = iota
	markUnread
	markAllRead
)

// markNotices marks notices of the environment of model, and says so in a snack bar with Undo, which marks the notices that
// changed the other way: it never asks first, as the marks are put back by it. A newer snack bar of the environment replaces
// the older one, so that Undo takes back what was done there last. It runs on the main thread, as the handler of a button
// does.
func (a *App) markNotices(model *state.EnvModel, mark noticeMark, ids ...string) {
	var changed []string
	switch mark {
	case markRead:
		changed = model.Notices.Read(ids...)
	case markUnread:
		changed = model.Notices.Unread(ids...)
	default:
		changed = model.Notices.ReadAll()
	}
	if len(changed) == 0 {
		return
	}
	em := a.mirror.env(model)
	// The notice leaves its list at once, and the badge counts one less: the state would tell the mirror a frame later.
	em.keepNotices()
	read := mark != markUnread
	// A newer mark takes the place of the one before it: the last is the one that can be undone.
	a.env.ShowSnackbar(kit.Snack{
		Text: pages.Marked(a.T, read, len(changed)), Action: a.T("actionUndo"), Group: "notice-marks:" + model.ID(),
		Where: a.elsewhere(model),
		OnAction: func() {
			if read {
				model.Notices.Unread(changed...)
			} else {
				model.Notices.Read(changed...)
			}
			em.keepNotices()
		},
	})
}

// markOne marks the notice of id, which is among those of order, in the order that they are listed in, and gives the keyboard
// focus to where it goes as the row of the notice leaves its list: the button of the next notice, or of the one before it where
// it was the last, or the element that the page has for it where it was the only one.
func (a *App) markOne(model *state.EnvModel, mark noticeMark, id string, order []string) {
	a.focusBeside(order, id)
	a.markNotices(model, mark, id)
}

// markEvery marks every notice that is new, which leaves nothing listed beside it: the focus goes to the element that the page has for it.
func (a *App) markEvery(model *state.EnvModel) {
	a.focusBeside(nil, "")
	a.markNotices(model, markAllRead)
}

// focusBeside gives the keyboard focus to the button that marks the notice that comes after id in order, or the one before it
// where it is the last, and to the fallback element of the page where there is none: the button that was pressed goes with its
// row, and the focus would be nowhere.
func (a *App) focusBeside(order []string, id string) {
	if i := slices.Index(order, id); i >= 0 {
		near := make([]string, 0, len(order)-1)
		near = append(near, order[i+1:]...)
		for j := i - 1; j >= 0; j-- {
			near = append(near, order[j])
		}
		for _, other := range near {
			if button, ok := a.pages.markButtons[other]; ok && button.Valid() {
				button.Focus()
				return
			}
		}
	}
	if a.pages.markFallback.Valid() {
		a.pages.markFallback.Focus()
	}
}

// keepFallback makes element the one that the keyboard focus goes to where no button of a row is left (focusBeside), while
// the page that made it shows.
func (a *App) keepFallback(element mui.Element) {
	a.pages.markFallback = element
	mui.OnCleanup(func() {
		if a.pages.markFallback == element {
			a.pages.markFallback = mui.Element{}
		}
	})
}

// markButton is the icon button at the end of the row of the notice of id: it marks the notice as read, or, where read says
// that it was, makes it new again. Its tooltip says what it does and its name which notice, for the rows of a list are many
// and their buttons alike. order gives the notices that the list has, in its order, for the focus (markOne).
func (a *App) markButton(k kit.Ctx, model *state.EnvModel, id string, read bool, order func() []string) {
	automation, icon, tooltip, mark := "notice-read:"+id, "markRead", "noticesMarkRead", markRead
	if !read {
		automation, icon, tooltip, mark = "notice-unread:"+id, "markUnread", "noticesMarkUnread", markUnread
	}
	button := kit.IconButton(k, func() kit.IconButtonSpec {
		n, _ := a.noticeGot(model, id)
		return kit.IconButtonSpec{
			ID: automation, Icon: icon, Tooltip: a.T(tooltip), Name: pages.MarkName(a.T, read, n),
			OnClick: func() { a.markOne(model, mark, id, order()) },
		}
	})
	a.pages.markButtons[id] = button
	mui.OnCleanup(func() {
		if a.pages.markButtons[id] == button {
			delete(a.pages.markButtons, id)
		}
	})
}

// noticeButtons are the buttons at the end of the row of a notice on the page of the notices: the one that marks it, and
// the one that ignores the finding that it is about.
func (a *App) noticeButtons(k kit.Ctx, model *state.EnvModel, n notice.Notice, read bool, order func() []string) {
	mui.Row().Style(s.Gap(gapXS), s.Align(s.Center)).Children(func() {
		a.markButton(k, model, n.ID, read, order)
		a.ignoreNoticeButton(k, model, n, order)
	})
}

// ignoreNoticeButton ignores the finding of the notice, where it is about one; the keyboard focus goes to the next row.
func (a *App) ignoreNoticeButton(k kit.Ctx, model *state.EnvModel, n notice.Notice, order func() []string) {
	if n.Kind == notice.KindFinding && n.Finding != nil {
		a.ignoreButton(k, model, n.Finding.DoctorFinding, func() { a.focusBeside(order(), n.ID) })
	}
}

// noticeGot is the notice of id as it is, which a binding follows.
func (a *App) noticeGot(model *state.EnvModel, id string) (notice.Notice, bool) {
	for _, n := range a.mirror.env(model).notices.Get().Snapshot.Notices {
		if n.ID == id {
			return n, true
		}
	}
	return notice.Notice{}, false
}

// overviewDestination is the Overview of the navigation: with the badge that counts the notices that are new, in the
// environment that the pages show, which assistive technology reads after its name.
func (a *App) overviewDestination() kit.NavDestination {
	destination := kit.NavDestination{Icon: "overview", Label: a.T("navOverview")}
	snapshot := a.mirror.env(a.shownModel()).notices.Get().Snapshot
	if count := pages.BadgeCount(snapshot); count > 0 {
		destination.Badge, destination.BadgeName = count, a.T("noticesBadgeName", "count", snapshot.Unread)
	}
	return destination
}

// followNoticeSources has the sources of the notices of the environment of model read, as the pages that show them need: the
// notices only observe what the pages load (state.Notices). The SDKs of the system that vfox does not manage yet are worth a
// look whenever there is something to look for while the page shows them (state.SystemSDKs.Wanted): once vfox is ready, and
// again as what was found goes or is out of date while vfox stays ready, as when another configuration of it answers, which
// tells the page nothing else. Each change of what is known asks again, and the look starts only what is wanted. A vfox that
// is ready is asked what it finds wrong, the first time that a page shows it.
func (a *App) followNoticeSources(model *state.EnvModel) {
	em := a.mirror.env(model)
	ready := func() bool { return em.vfox.Get().Availability == state.VfoxReady }
	mui.WatchFunc(func() bool { return ready() && em.system.Get().Wanted }, func(wanted, _ bool) {
		if wanted {
			model.System.Ensure()
		}
	}, nil)
	mui.Watch(func() bool {
		doctor := em.doctor.Get()
		return ready() && !doctor.Has && doctor.Err == nil && !doctor.Loading
	}, func(load, _ bool) {
		if load {
			model.Doctor.EnsureLoaded()
		}
	})
}

// retryNoticeSources reads again the sources of the notices that failed, which the page that has none to show offers.
func (a *App) retryNoticeSources(model *state.EnvModel) {
	if model.Doctor.Error() != nil {
		model.Doctor.Load()
	}
	if model.System.Snapshot().Err != nil {
		model.System.Rescan()
	}
	for _, ref := range model.Projects.List() {
		if status := model.Projects.Status(ref.Path); status.Error() != nil {
			status.Load()
		}
	}
}

// noticeSourceError is why the first of the sources of the notices that failed did, which a binding follows.
func (a *App) noticeSourceError(model *state.EnvModel) error {
	em := a.mirror.env(model)
	if err := em.doctor.Get().Err; err != nil {
		return err
	}
	if err := em.system.Get().Err; err != nil {
		return err
	}
	for _, entry := range em.projects.Get().Projects {
		if err := entry.Status.Err; err != nil {
			return err
		}
	}
	return nil
}

// noticeLook is how the row of a notice looks by where the notice stands: one that is new is as loud as what it is about is (the
// error container for what is wrong, the title in the emphasized weight, the badge of its severity), one that was read is the
// same quieter (no container, the regular weight, the badge still, as it still needs attention), and one that is resolved has
// the mark of what was put right where the badge is.
type noticeLook struct {
	tone  kit.Tone
	badge kit.Severity
	title kit.TextStyle
}

// noticeLookOf is the look of the row of n.
func noticeLookOf(n notice.Notice) noticeLook {
	badge := findingBadge(n.Severity)
	look := noticeLook{tone: kit.ToneNeutral, badge: badge, title: kit.Emph(kit.BodyLarge)}
	if n.Kind == notice.KindSystem {
		// The SDKs of the system are no fault: their icon says what they are.
		look.badge = kit.SeverityNone
	}
	switch n.State {
	case notice.StateRead:
		look.title = kit.Type(kit.BodyLarge)
	case notice.StateResolved:
		look.badge, look.title = kit.SeverityResolved, kit.Type(kit.BodyLarge)
	default:
		// What is wrong is in the colours of errors; a notice is as the other rows, and its title is not emphasized.
		if badge == kit.SeverityError {
			look.tone = kit.ToneError
		}
		if badge == kit.SeverityNotice || n.Kind == notice.KindSystem {
			look.title = kit.Type(kit.BodyLarge)
		}
	}
	return look
}

// noticeLeading is what the row of n starts with: the tile of its project, the icon of the SDKs of the system, or the avatar of
// the plugin that a finding is about, each with the badge that the look has.
func (a *App) noticeLeading(k kit.Ctx, n notice.Notice, look noticeLook) func(func() kit.Color) {
	ground := look.tone.Ground()
	switch n.Kind {
	case notice.KindProject:
		return func(func() kit.Color) { projectTileMarked(k, n.Name, 40, look.badge, ground) }
	case notice.KindSystem:
		return noticeGlyph(k, "detect", look, ground)
	case notice.KindMissing:
		return noticeGlyph(k, "missingVersion", look, ground)
	}
	avatar := kit.AvatarSpec{Name: n.ID, Icon: "health", Size: 40, Status: look.badge, Ground: ground}
	if n.Finding != nil && n.Finding.Sdk != "" {
		avatar = kit.AvatarSpec{Name: n.Finding.Sdk, Size: 40, Status: look.badge, Ground: ground}
	} else if n.Finding != nil {
		avatar.Name = n.Finding.ID
	}
	return func(func() kit.Color) { kit.Avatar(k, avatar) }
}

// noticeGlyph is what the row of a notice that is about no one thing starts with: its icon, with the badge of the look.
func noticeGlyph(k kit.Ctx, name string, look noticeLook, ground kit.Color) func(func() kit.Color) {
	return func(foreground func() kit.Color) {
		box := mui.Box().Style(s.Width(40), s.Height(40), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
		kit.Badge(k, box, look.badge, 40, ground)
		box.Children(func() { kit.Icon(k, name, 24, foreground, 0) })
	}
}

// noticeLine is the line under the title of a notice on the desktop: the versions that are missed, which the title does not say,
// and nothing for the rest, whose title and badge say what they are and how bad. The sentence that the phone adds under the
// global versions that are not installed is not said: the row leads to the page that does.
func (a *App) noticeLine(n notice.Notice) string {
	if n.Kind == notice.KindProject || n.Kind == notice.KindMissing {
		return pages.MissingSummary(a.T, n.Missing)
	}
	return ""
}

// noticeTime is how long ago a notice came into the state that its group is of: nothing for what is just now, as the row that
// came or was marked a moment ago is the one that the person is looking at.
func (a *App) noticeTime(n notice.Notice, now time.Time) string {
	at := n.First
	switch n.State {
	case notice.StateRead:
		at = n.Read
	case notice.StateResolved:
		at = n.Resolved
	}
	if now.Sub(at) < time.Minute {
		return ""
	}
	return pages.Ago(a.T, now, at)
}

// noticeCount is the number that the title of the row of n says where it is a count that changes while the row is watched, which rolls as
// it does (ListItemSpec.TitleCount): how many SDKs of the system vfox does not manage, and how many global versions are not installed.
// It is nil for the title that says none, and for the others: a project's title holds its name beside its count (`overviewMissing`),
// whose digits could be taken for the number, and a finding's title is what vfox found.
func noticeCount(n notice.Notice) func() int {
	var count int
	switch n.Kind {
	case notice.KindSystem:
		count = n.Found
	case notice.KindMissing:
		count = len(n.Missing)
	default:
		return nil
	}
	return func() int { return count }
}

// noticeItem is the row of a notice, as the overview and the page of the notices have it: what it is about and how bad it is
// by its leading visual, its title, and the line under it. What a press on it opens, and what the end of the row holds, are the
// page's to say.
func (a *App) noticeItem(k kit.Ctx, n notice.Notice) kit.ListItemSpec {
	look := noticeLookOf(n)
	title := pages.Title(a.T, n)
	style := look.title
	item := kit.ListItemSpec{
		ID: n.ID, Title: title, TitleCount: noticeCount(n), TitleStyle: &style, Subtitle: a.noticeLine(n), Tone: look.tone,
		Leading: a.noticeLeading(k, n, look),
	}
	item.Name = a.noticeName(n)
	return item
}

// noticeName is the name that assistive technology reads of the row of n, where the title alone is not all of it: how bad a finding
// is, which the badge of the row shows, and every version that a project or the global versions miss, which the line under the title
// shortens. It is nothing for the rest, whose title is the name, and rolls its count as it changes.
func (a *App) noticeName(n notice.Notice) string {
	title := pages.Title(a.T, n)
	switch n.Kind {
	case notice.KindFinding:
		return title + ", " + pages.SeverityLabel(a.T, n.Severity)
	case notice.KindProject, notice.KindMissing:
		missing := make([]string, len(n.Missing))
		for i, version := range n.Missing {
			missing[i] = version.Sdk + " " + version.Required
		}
		return title + ", " + strings.Join(missing, a.T("listSeparator"))
	}
	return ""
}

// overviewID is the ID that the row of n has for the automation of the end-to-end tests: the overview keeps the IDs that its
// rows had before the notices, which the scenarios press.
func overviewID(n notice.Notice) string {
	switch {
	case n.Kind == notice.KindProject:
		return "missing:" + n.Path
	case n.Kind == notice.KindSystem:
		return "system-found"
	case n.Finding != nil:
		return "doctor:" + findingID(n.Finding.DoctorFinding)
	}
	return n.ID
}

// overviewItem is the row of a notice that is new in the section of the overview that needs attention: the row of its kind with
// the button of what puts it right (a project that misses versions: Install, filled where it is the first action of the
// section, and the SDKs of the system: View; a finding of vfox: the button of its action, which asks first where it removes
// something), and at its end the button that marks it as read. A press on the row shows what it is about. action says the kind of
// the button of what puts it right by its ID, in a binding that follows which is the first. A binding makes the item.
func (a *App) overviewItem(k kit.Ctx, model *state.EnvModel, n notice.Notice, order func() []string, action func(id string) kit.ButtonKind, wrap bool) kit.ListItemSpec {
	item := a.noticeItem(k, n)
	item.ID = overviewID(n)
	// puts builds the button of what puts the notice right, and offered says, where it may change while the row stays,
	// whether there is one now.
	var puts func()
	var offered func() bool
	switch n.Kind {
	case notice.KindProject:
		path := n.Path
		item.OnClick = func() { a.showProject(path) }
		// The button installs what the button of the page of the project does, is there while there is something that
		// installing puts right, and waits as that one does while the tasks that do it run.
		project := func() pages.Project { return pageProject(a.projectGot(model, path)) }
		offered = func() bool { return !a.readOnly(model) && len(project().Installable()) > 0 }
		puts = func() {
			kit.Button(k, func() kit.ButtonSpec {
				state := project().InstallStateOf(func(tool pages.Tool) bool { return a.installs(model, tool) })
				return kit.ButtonSpec{
					ID: "install:" + path, Kind: action("install:" + path), Icon: "install", Label: a.T("overviewInstall"),
					Disabled: state.Idle(), OnClick: func() { a.installMissing(pageProject(a.projectNow(model, path))) },
				}
			})
		}
	case notice.KindMissing:
		id := n.ID
		missing := func() []notice.Missing {
			now, _ := a.noticeGot(model, id)
			return now.Missing
		}
		item.OnClick = func() { a.showMissing(missing()) }
		offered = func() bool { return !a.readOnly(model) }
		puts = func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "install-missing", Kind: action("install-missing"), Icon: "install", Label: a.T("overviewInstall"),
					Disabled: a.installingAll(model, missing()), OnClick: func() { a.installVersions(model, missing()) },
				}
			})
		}
	case notice.KindSystem:
		item.OnClick = a.showSystem
		puts = func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "system-view", Kind: kit.TonalButton, Label: a.T("systemView"), OnClick: a.showSystem}
			})
		}
	default:
		if n.Finding == nil {
			break
		}
		finding := n.Finding.DoctorFinding
		item.OnClick = func() { a.showFinding(model, finding) }
		// On the overview, the line under the title is what vfox suggests first, where it suggests anything, whose start it
		// shows: the details of the finding have it in full. How bad the finding is, which the badge of the row shows, is said to
		// assistive technology with it.
		if len(finding.Hints) > 0 {
			id, shown := n.ID, finding.Hints[0]
			item.Name = strings.Join(nonEmpty(item.Title, pages.SeverityLabel(a.T, n.Severity), item.Subtitle, shown), ", ")
			item.Subtitle = ""
			item.SubtitleWidget = func(foreground func() kit.Color) {
				kit.Label(k, func() string {
					if now, ok := a.noticeGot(model, id); ok && now.Finding != nil && len(now.Finding.Hints) > 0 {
						shown = now.Finding.Hints[0]
					}
					return shown
				}, kit.Type(kit.BodyMedium), foreground, kit.Lines(1), kit.Excerpt())
			}
		}
		if _, run := a.findingAction(model, finding); run != nil {
			id := "fix:" + findingID(finding)
			puts = func() {
				kit.Button(k, func() kit.ButtonSpec {
					label, run := a.findingAction(model, finding)
					return kit.ButtonSpec{ID: id, Kind: action(id), Label: label, OnClick: run}
				})
			}
		}
	}
	// The button at the end keeps beside the text, where it is alone: the one that puts right goes under it where there is no room.
	item.Wrap = wrap && puts != nil && (offered == nil || offered())
	item.Trailing = func() {
		mui.Row().Style(s.Gap(gapXS), s.Align(s.Center)).Children(func() {
			switch {
			case offered != nil:
				mui.Show(offered, puts)
			case puts != nil:
				puts()
			}
			a.markButton(k, model, n.ID, true, order)
			a.ignoreNoticeButton(k, model, n, order)
		})
	}
	return item
}

// projectGot is what vfox says of the project in folder of the environment of model, which a binding follows.
func (a *App) projectGot(model *state.EnvModel, folder string) state.Project {
	for _, entry := range a.mirror.env(model).projects.Get().Projects {
		if entry.Ref.Path == folder {
			return entry.Status.Value
		}
	}
	return state.Project{Path: folder}
}

// noticeEntryKind is what a row of the list of the page of the notices is.
type noticeEntryKind int

const (
	// entryHeader is the header of the page, which scrolls with the list.
	entryHeader noticeEntryKind = iota
	// entryGroup is the title of a group of notices, which has an icon that says how a notice gets into the group and out of it,
	// and entryNotice a notice of it.
	entryGroup
	entryNotice
	// entryIgnored is the findings that the person ignores, folded, at the end of the list.
	entryIgnored
)

// noticeEntry is a row of the list of the page of the notices, which the list knows it by: a notice that was read is another
// row than the one that was new, in another group.
type noticeEntry struct {
	kind  noticeEntryKind
	state notice.State
	id    string
}

// noticeEntries are the rows of the list of the page of the notices, which are a group at a time in the order of the groups
// (pages.Groups): its title, the line under it, and its notices. The group of the notices that are resolved is folded away
// under its title while there are others, and open where it is the only one (docs/en/dev/ui-spec.md#notices).
func (a *App) noticeEntries(snapshot notice.Snapshot, resolvedOpen bool) []noticeEntry {
	groups := pages.Groups(a.T, snapshot)
	entries := []noticeEntry{{kind: entryHeader}}
	for _, group := range groups {
		entries = append(entries, noticeEntry{kind: entryGroup, state: group.State})
		if group.State == notice.StateResolved && len(groups) > 1 && !resolvedOpen {
			continue
		}
		for _, n := range group.Notices {
			entries = append(entries, noticeEntry{kind: entryNotice, state: group.State, id: n.ID})
		}
	}
	return entries
}

// noticesShown says what the page of the notices shows.
type noticesShown int

const (
	// noticesLoading is the page that waits for the sources of the notices, which are read for the first time, and noticesFailed the page
	// that says that a source could not be read and nothing is known; noticesEmpty says that there has been nothing, and noticesListed
	// lists the notices.
	noticesLoading noticesShown = iota
	noticesFailed
	noticesEmpty
	noticesListed
)

// noticesShownOf is what the page shows of the notices: the list where there are any, and else why there are none: the sources
// have not said yet, a source failed, or nothing needed attention. The page does not say that there is nothing before it knows.
func noticesShownOf(v *noticesView) noticesShown {
	switch {
	case len(v.Snapshot.Notices) > 0:
		return noticesListed
	case !v.Loaded:
		return noticesLoading
	case v.Failed:
		return noticesFailed
	}
	return noticesEmpty
}

// pageClock is the time that the page says how long ago things were by. It moves on while the page is open: it is told anew
// each minute, which is as often as the words change (pages.Ago says minutes), so that a notice does not stay "just now" for an
// hour. The timer is the page's own, one for all its rows, and goes with the page.
func (a *App) pageClock() *mui.Signal[time.Time] {
	now := mui.NewSignal(a.clock())
	ctx := mui.Current()
	var cancel func()
	var tick func()
	tick = func() {
		now.Set(a.clock())
		cancel = ctx.After(time.Minute, tick)
	}
	cancel = ctx.After(time.Minute, tick)
	mui.OnCleanup(func() { cancel() })
	return now
}

// noticesPage lists every notice that is known in the environment that the pages show, in groups (docs/en/dev/ui-spec.md#notices):
// those that are new, those that were read and still need attention, and those that do not any more. A press on a row opens what
// it is about, and a button at its end marks it.
func (a *App) noticesPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	a.askAboutProjects(model)
	a.followNoticeSources(model)
	now := a.pageClock()
	shown := em.notices.Select(noticesShownOf)
	kit.Pane(k, func() {
		header := func() {
			kit.PageHeader(k, func() string { return a.T("noticesTitle") }, "", func() {
				back := kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "back", Icon: "back", Tooltip: a.T("actionBack"), OnClick: a.leaveNotices,
					}
				})
				// The focus goes back to it where no row is left to give it to.
				a.keepFallback(back)
			}, func() {
				mui.Show(func() bool { return em.notices.Get().Snapshot.Unread > 0 }, func() {
					kit.IconButton(k, func() kit.IconButtonSpec {
						return kit.IconButtonSpec{
							ID: "notices-read-all", Icon: "markAllRead", Tooltip: a.shortcutTip(a.T("noticesMarkAllRead"), readAllMods, readAllKey),
							Name:    a.T("noticesMarkAllRead"),
							OnClick: func() { a.markEvery(model) },
						}
					})
				})
			})
		}
		listed := func() {
			rows := mui.NewMemoFunc(func() []noticeEntry {
				entries := a.noticeEntries(em.notices.Get().Snapshot, a.pages.resolvedOpen.Get())
				// What the person ignores is listed after the notices, folded.
				if len(a.ignoredFindings(model)) > 0 {
					entries = append(entries, noticeEntry{kind: entryIgnored})
				}
				return entries
			}, func(x, y []noticeEntry) bool { return slices.Equal(x, y) })
			// Where each notice sits in its group, which the corners of its row follow.
			positions := mui.NewMemoFunc(func() map[noticeEntry]kit.Position {
				list := rows.Get()
				counts := map[notice.State]int{}
				for _, e := range list {
					if e.kind == entryNotice {
						counts[e.state]++
					}
				}
				places, seen := make(map[noticeEntry]kit.Position, len(list)), map[notice.State]int{}
				for _, e := range list {
					if e.kind == entryNotice {
						places[e] = kit.PositionOf(seen[e.state], counts[e.state])
						seen[e.state]++
					}
				}
				return places
			}, nil)
			// The notices of the page in the order that it lists them in, which is that of the computer, those that are new
			// first, and which the focus goes along as one is marked, from one group into the next; those that are resolved
			// have no button.
			order := func() []string {
				var ids []string
				for _, n := range em.notices.Peek().Snapshot.Notices {
					ids = append(ids, n.ID)
				}
				return ids
			}
			// The titles of the groups and the notices settle in one after another as the page is shown (pages.Arrival): the first eight,
			// from below, and the others are where they are; the title of the page, which the shell moves in with the page, stays. A row
			// that is made after the page was shown, as one is when a notice is marked and takes its place in another group, is in its
			// place at once.
			arrival := pages.Arrival{Wide: true}
			var width listWidth
			width.sized(mui.List(rows, func(e noticeEntry) noticeEntry { return e }, func(e noticeEntry, _ mui.ListRow) {
				width.wide(func() {
					switch e.kind {
					case entryHeader:
						header()
					case entryGroup:
						arrival.Hold(k, "notices", 0, func() { a.noticeGroupHeader(k, model, e.state) })
					case entryIgnored:
						arrival.Hold(k, "notices", 0, func() {
							mui.Column().Style(s.Margin(0, gapXL, 0, gapXL)).Children(func() { a.ignoredSection(k, model) })
						})
					default:
						arrival.Hold(k, "notices", 0, func() {
							a.noticeRow(k, model, e, func() kit.Position { return positions.Get()[e] }, now.Get, order).
								Style(s.Margin(0, gapXL, hairline, gapXL))
						})
					}
				})
			}).Style(s.Grow(1)).TrackScroll(a.pages.noticesList))
		}
		mui.DynamicOn(shown.Get, func(what noticesShown) {
			switch what {
			case noticesListed:
				listed()
			case noticesLoading:
				headerAndBody(header, func() { a.loadingView(k, func() string { return "" }) })
			case noticesFailed:
				headerAndBody(header, func() {
					a.errorView(k, func() string { return a.T("noticesLoadError") }, func() error { return a.noticeSourceError(model) },
						func() { a.retryNoticeSources(model) })
				})
			default:
				headerAndBody(header, func() {
					// The badge of the message is the small picture that is awake on touch (calmMark).
					a.calmStatus(k, "notices-empty", "notices", shapes.ShapeSunny, func() string { return a.T("noticesEmptyTitle") })
					mui.Column().Style(s.Margin(0, gapXL, gapL, gapXL)).Children(func() { a.ignoredSection(k, model) })
				})
			}
		})
	}).Style(s.Grow(1))
}

// noticeGroup is the group of the page of the notices in state, as it is, which a binding follows.
func (a *App) noticeGroup(model *state.EnvModel, state notice.State) pages.Group {
	for _, group := range pages.Groups(a.T, a.mirror.env(model).notices.Get().Snapshot) {
		if group.State == state {
			return group
		}
	}
	return pages.Group{State: state}
}

// noticeGroupHeader is the title of a group of the page of the notices, with how many notices it has. That of the notices that are
// resolved is a button that opens and closes the group, while there are other groups: they are kept for a month, and a page that
// lists them all above the rest would lose what needs attention among them.
func (a *App) noticeGroupHeader(k kit.Ctx, model *state.EnvModel, state notice.State) {
	cs := k.Colors()
	title := func() string { return a.noticeGroup(model, state).Title }
	// The number of the notices of the group rolls as they are marked, come and go: the title is the line as it is said for the count that
	// is now (`New · 12`), and the group keeps its row as long as it has a notice.
	count := func() int { return len(a.noticeGroup(model, state).Notices) }
	// How a notice gets into the group and out of it is an icon beside the title, which says it where it is looked for.
	note := func() {
		mui.Show(func() bool { return a.noticeGroup(model, state).Note != "" }, func() {
			kit.Tip(k, kit.Icon(k, "info", 20, cs.OnSurfaceVariant, 0), func() string { return a.noticeGroup(model, state).Note }).
				Key("notices-note:" + string(state))
		})
	}
	if state != notice.StateResolved {
		kit.GroupHeader(k, title, note, kit.TitleCount(count)).Style(s.Margin(0, gapXL, 0, gapXL))
		return
	}
	// With no other group the notices are listed, and the title says only what they are.
	folds := func() bool {
		snapshot := a.mirror.env(model).notices.Get().Snapshot
		fresh, read, _ := snapshot.Counts()
		return fresh+read > 0
	}
	open := func() bool { return !folds() || a.pages.resolvedOpen.Get() }
	turn := k.Animate(func() float32 { return kit.Flag(open()) }, kit.FastSpatial)
	mui.Show(folds, func() {
		mui.Row().Style(s.Margin(gapL, gapXL, gapXS, gapXL), s.Align(s.Center), s.Gap(gapS)).Children(func() {
			// The title of a group, whose room here is the row's: it keeps beside the controls, and does not grow to push them to the end.
			kit.GroupHeader(k, title, nil, kit.TitleCount(count), kit.InRow())
			note()
			kit.Discloses(kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "notices-resolved", Icon: "expandMore", Tooltip: title(), Rotation: 180 * turn.Get(), Selected: open(),
					OnClick: func() { a.pages.resolvedOpen.Set(!a.pages.resolvedOpen.Peek()) },
				}
			}), open, nil)
		})
	}, func() {
		kit.GroupHeader(k, title, note, kit.TitleCount(count)).Style(s.Margin(0, gapXL, 0, gapXL))
	})
}

// noticeRow is the row of a notice on the page of them: how it looks by where it stands (noticeLook), the line that says what it
// is and since when, and a button at its end that marks it as read, or makes it new again where it was read; none for a notice that
// is resolved. A press on the row opens what it is about, where that is still there. A binding makes the item.
func (a *App) noticeRow(k kit.Ctx, model *state.EnvModel, e noticeEntry, position func() kit.Position, now func() time.Time, order func() []string) mui.Element {
	// A row that goes may read the notice once more, without it: it keeps the one that it had.
	var last kit.ListItemSpec
	return kit.ListItem(k, func() kit.ListItemSpec {
		n, ok := a.noticeGot(model, e.id)
		if !ok {
			return last
		}
		item := a.noticeItem(k, n)
		item.ID, item.Position = "notice:"+n.ID, position()
		// The name is the one of the overview's row, which says how bad a finding is and every version that is missed, and the time after it.
		name := item.Name
		if name == "" {
			name = item.Title
		}
		item.Name = strings.Join(nonEmpty(name, a.noticeTime(n, now())), ", ")
		// The line under the title is the versions that are missed, where there are any, and how long ago: in two parts, so that the
		// second goes under the first where the row is too narrow for both.
		item.Subtitle = ""
		item.SubtitleWidget = func(secondary func() kit.Color) {
			mui.Row().Style(s.Wrap(true), s.Gap(gapXS)).Children(func() {
				mui.Show(func() bool { return a.noticeLine(n) != "" }, func() {
					kit.Label(k, func() string {
						line := a.noticeDetail(model, e.id)
						if a.noticeWhen(model, e.id, now()) != "" {
							line += " ·"
						}
						return line
					}, kit.Type(kit.BodyMedium), secondary, kit.Breakable())
				})
				mui.Show(func() bool { return a.noticeWhen(model, e.id, now()) != "" }, func() {
					kit.Label(k, func() string { return a.noticeWhen(model, e.id, now()) }, kit.Type(kit.BodyMedium), secondary, kit.Breakable())
				})
			})
		}
		if target := a.noticeTarget(model, n); target != nil {
			item.OnClick = target
		}
		switch n.State {
		case notice.StateNew:
			item.Trailing = func() { a.noticeButtons(k, model, n, true, order) }
		case notice.StateRead:
			item.Trailing = func() { a.noticeButtons(k, model, n, false, order) }
		}
		last = item
		return item
	})
}

// noticeDetail and noticeWhen are the two parts of the line under the title of a notice, as they are, which a binding follows.
func (a *App) noticeDetail(model *state.EnvModel, id string) string {
	n, _ := a.noticeGot(model, id)
	return a.noticeLine(n)
}

func (a *App) noticeWhen(model *state.EnvModel, id string, now time.Time) string {
	n, _ := a.noticeGot(model, id)
	return a.noticeTime(n, now)
}

// nonEmpty are the parts that say something.
func nonEmpty(parts ...string) []string {
	var kept []string
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return kept
}

// noticeTarget is what a press on the row of n on the page of the notices does: it opens what the notice is about, as the row of
// the overview does (the page of the project, that of the SDKs of the system, the details of the finding). None where what it is
// about is gone: a project that was removed, and the plugin of a finding that has been resolved since it was uninstalled: its
// row does not react. A binding follows what is there.
func (a *App) noticeTarget(model *state.EnvModel, n notice.Notice) func() {
	em := a.mirror.env(model)
	switch n.Kind {
	case notice.KindProject:
		for _, entry := range em.projects.Get().Projects {
			if entry.Ref.Path == n.Path {
				path := n.Path
				return func() { a.showProject(path) }
			}
		}
	case notice.KindSystem:
		return a.showSystem
	case notice.KindMissing:
		if n.State != notice.StateResolved {
			return func() { a.showMissing(n.Missing) }
		}
		// What was installed meanwhile is on the page of its plugin.
		if len(n.Missing) == 1 {
			for _, sdk := range em.installed.Get().Value {
				if sdk.Name == n.Missing[0].Sdk {
					return func() { a.showMissing(n.Missing) }
				}
			}
		}
		return nil
	default:
		if n.Finding == nil {
			return nil
		}
		finding := n.Finding.DoctorFinding
		if n.State != notice.StateResolved {
			return func() { a.showFinding(model, finding) }
		}
		// What was wrong with a plugin is resolved: its page is what there is to open, where the plugin is still installed.
		if finding.Sdk == "" {
			return nil
		}
		for _, sdk := range em.installed.Get().Value {
			if sdk.Name == finding.Sdk {
				name := finding.Sdk
				return func() { a.showSdk(name) }
			}
		}
	}
	return nil
}
