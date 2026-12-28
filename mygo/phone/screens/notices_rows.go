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

// The rows of the notices: what the overview lists of those that are new, with what each is for (the button that installs what a
// project misses, the one that shows the SDKs of the system, the one that puts a finding right), and what the page lists of all of
// them, which says when each came and opens what it is about. What a row says is said by the pages that the desktop shares
// (pages.Title, pages.Detail, pages.When), so that the phone and the desktop say a notice in the same words.

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// doctorFindingOf is the finding that a notice carries, as the pages of the phone that act on one read it: the computer says what can be done
// about it (Action), which the phone no longer works out from what vfox says.
func doctorFindingOf(n notice.Notice) remote.DoctorFinding {
	if n.Finding == nil {
		return remote.DoctorFinding{}
	}
	f := n.Finding
	return remote.DoctorFinding{
		ID: f.ID, Severity: f.Severity, Sdk: f.Sdk, Version: f.Version, Message: f.Message, Detail: f.Detail, Hints: f.Hints, Fix: f.Fix,
		Ignored: f.Ignored, Action: string(f.Action), Alias: f.Alias,
	}
}

// noticeLook is what decides how the visual of a row is drawn: what the notice is about, the plugin that a finding names, and where it stands.
type noticeLook struct {
	kind  notice.Kind
	sdk   string
	state notice.State
}

// noticeLeading draws what a notice is about, before its text: the project that misses versions in the colour of what is wrong, and quietly once
// it was read; the global versions that are not installed, in the same way; the SDKs of the system; the plugin of a finding, or the sign of
// health for a finding that is about none. A notice that does not need attention any more has the mark of what was put right in place of it. A
// binding follows the notice, as the part is made once.
func (r *Root) noticeLeading(k kit.Ctx, at func() notice.Notice) func(foreground func() kit.Color) {
	cs := k.Colors()
	return func(foreground func() kit.Color) {
		ui.DynamicOn(func() noticeLook {
			n := at()
			look := noticeLook{kind: n.Kind, state: n.State}
			if n.Finding != nil {
				look.sdk = n.Finding.Sdk
			}
			return look
		}, func(look noticeLook) {
			switch {
			case look.state == notice.StateResolved:
				kit.Icon(k, "succeeded", 24, cs.Primary, 1)
			case look.kind == notice.KindProject && look.state == notice.StateRead:
				kit.Icon(k, "projects", 24, foreground, 0)
			case look.kind == notice.KindProject:
				kit.Icon(k, "projects", 24, cs.Error, 0)
			case look.kind == notice.KindMissing && look.state == notice.StateRead:
				kit.Icon(k, "missingVersion", 24, foreground, 0)
			case look.kind == notice.KindMissing:
				kit.Icon(k, "missingVersion", 24, cs.Error, 0)
			case look.kind == notice.KindSystem:
				kit.Icon(k, "detect", 24, foreground, 0)
			case look.sdk != "":
				sdkAvatar(k, look.sdk, 40)
			default:
				kit.Icon(k, "health", 24, foreground, 0)
			}
		})
	}
}

// noticeLine is the second line of a row of the page: what the notice says, and when it came.
func noticeLine(detail, when string) string {
	if detail == "" {
		return when
	}
	return detail + " · " + when
}

// noticeTitleCount is the number that the title of a notice says where it says no more than that, and whether it does: the SDKs of the system that
// vfox could manage, and the global versions that are not installed, are told by their count alone (pages.Title). The title of a project holds its
// name too, which the number is found among by its value, and that of a finding is its own words: they roll nothing.
func noticeTitleCount(n notice.Notice) (count int, rolls bool) {
	switch n.Kind {
	case notice.KindSystem:
		return n.Found, true
	case notice.KindMissing:
		return len(n.Missing), true
	}
	return 0, false
}

// rollTitle has the title of the item of the notice n roll its number as the notice at gives it, where it says one: as the computer finds
// another SDK, or one of the versions is installed, while the notice is watched.
func rollTitle(item *kit.ListItemSpec, n notice.Notice, at func() notice.Notice) {
	if _, rolls := noticeTitleCount(n); rolls {
		item.TitleCount = func() int { count, _ := noticeTitleCount(at()); return count }
	}
}

// overviewRow is the row of a notice that is new, on the overview: what it is about and the button that does what it is for, which is
// under its text, and the button that marks it as read at its end. A press opens what it is about. at is the notice as it is now, which
// what is made once follows; ids are those of the rows that are listed, for the focus.
func (r *Root) overviewRow(k kit.Ctx, n notice.Notice, by func(string) notice.Notice, ids func() []string, projects func() remote.Projects,
	readOnly bool,
) kit.ListItemSpec {
	toHeader := func() *focusHandle { return r.noticesAll }
	id, env := n.ID, k.Env
	at := func() notice.Notice { return by(id) }
	item := kit.ListItemSpec{
		ID:       id,
		Name:     pages.Title(tr, n),
		Title:    pages.Title(tr, n),
		Subtitle: pages.Detail(tr, n),
		Leading:  r.noticeLeading(k, at),
		OnClick:  func() { r.openNotice(env, at()) },
		Trailing: func() { r.noticeButtons(k, n, at, true, ids, toHeader) },
	}
	rollTitle(&item, n, at)
	if action := r.noticeAction(k, env, n, at, projects, readOnly); action != nil {
		item.Subtitle = ""
		item.SubtitleWidget = func(foreground func() kit.Color) {
			ui.Column().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
				ui.Show(func() bool { return pages.Detail(tr, at()) != "" }, func() {
					kit.Label(k, func() string { return pages.Detail(tr, at()) }, kit.Type(kit.BodyMedium), foreground, kit.Breakable())
				})
				action()
			})
		}
	}
	return item
}

// noticeAction is what builds the button that does what a notice is for, and nil for one that has none now: the project that misses versions has
// the button that installs those that only installing puts right, the global versions that are not installed the one that installs them, the SDKs
// of the system the one that shows them, and a finding that the application can do something about the one that does it. A vfox that is only
// read (readOnly) is offered nothing that changes it.
func (r *Root) noticeAction(k kit.Ctx, env *kit.Env, n notice.Notice, at func() notice.Notice, projects func() remote.Projects, readOnly bool) func() {
	if readOnly && n.Kind != notice.KindSystem {
		return nil
	}
	switch n.Kind {
	case notice.KindProject:
		project, listed := projects().Find(n.Path)
		if !listed || !r.installState(project).Offered() {
			return nil
		}
		return func() { r.installButton(k, n.Path, projects) }
	case notice.KindSystem:
		return func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "systemView", Kind: kit.TonalButton, Label: tr("systemView"), OnClick: r.openSystem}
			})
		}
	case notice.KindMissing:
		return func() { r.installMissingButton(k, at) }
	case notice.KindFinding:
		if r.findingRun(env, doctorFindingOf(n)) == nil {
			return nil
		}
		return func() { r.findingButton(k, env, at) }
	}
	return nil
}

// installButton is the button of a project that misses versions that installs those that only installing puts right. It waits while the tasks
// that do it run. A binding follows the project, which its tools and the tasks change.
func (r *Root) installButton(k kit.Ctx, path string, projects func() remote.Projects) {
	kit.Button(k, func() kit.ButtonSpec {
		project, _ := projects().Find(path)
		return kit.ButtonSpec{
			ID:       "fill",
			Kind:     kit.TonalButton,
			Label:    tr("overviewInstall"),
			Disabled: r.installState(project).Idle(),
			OnClick: func() {
				project, _ := projects().Find(path)
				r.installProject(project, "phoneStatusQueued")
			},
		}
	})
}

// findingButton is the button of a finding that does what vfox says puts it right, which asks first where it removes something.
func (r *Root) findingButton(k kit.Ctx, env *kit.Env, at func() notice.Notice) {
	kit.Button(k, func() kit.ButtonSpec {
		finding := doctorFindingOf(at())
		return kit.ButtonSpec{ID: "fix", Kind: kit.TonalButton, Label: findingLabel(finding), Disabled: r.installingFinding(finding),
			OnClick: func() {
				if run := r.findingRun(env, doctorFindingOf(at())); run != nil {
					run()
				}
			}}
	})
}

// openNotice shows what a notice is about: the page of its project, the SDKs of the system that vfox could link, or what vfox says of its
// finding; and, for a finding that was put right, the page of the SDK that it was about.
func (r *Root) openNotice(env *kit.Env, n notice.Notice) {
	switch {
	case n.Kind == notice.KindProject:
		r.openProject(n.Path)()
	case n.Kind == notice.KindSystem:
		r.openSystem()
	case n.Kind == notice.KindMissing:
		r.openMissing(n.Missing)
	case n.Kind == notice.KindFinding && n.Finding != nil && n.State == notice.StateResolved:
		r.app.Push(app.Page{Kind: app.PageSDK, Name: n.Finding.Sdk})
	case n.Kind == notice.KindFinding && n.Finding != nil:
		r.showFinding(env, doctorFindingOf(n))
	}
}

// noticeTargets say what is still there of what the notices of the page are about, which a notice opens: a project that was forgotten, and a plugin
// that was removed, leave a notice that there is nothing to open for.
type noticeTargets struct {
	projects func() remote.Projects
	sdks     func() []remote.InstalledSdk
}

// opens reports whether what the notice is about is there to open.
func (t noticeTargets) opens(n notice.Notice) bool {
	switch n.Kind {
	case notice.KindProject:
		_, listed := t.projects().Find(n.Path)
		return listed
	case notice.KindSystem:
		return true
	case notice.KindMissing:
		// What was installed meanwhile is on the page of its plugin.
		return n.State != notice.StateResolved ||
			len(n.Missing) == 1 && slices.ContainsFunc(t.sdks(), func(sdk remote.InstalledSdk) bool { return sdk.Name == n.Missing[0].Sdk })
	case notice.KindFinding:
		if n.Finding == nil {
			return false
		}
		if n.State != notice.StateResolved {
			return true
		}
		return n.Finding.Sdk != "" && slices.ContainsFunc(t.sdks(), func(sdk remote.InstalledSdk) bool { return strings.EqualFold(sdk.Name, n.Finding.Sdk) })
	}
	return false
}

// noticeGroupRows is the rows of the notices of one group of the page, in the order of the computer. Those that are new have the button that
// marks them as read, those that were read the one that makes them new again, and those that were put right none. A row says when it came as the
// minute of now is, which follows the clock of the page.
func (r *Root) noticeGroupRows(k kit.Ctx, state notice.State, group func(notice.State) (pages.Group, bool), by func(string) notice.Notice, now func() time.Time,
	target noticeTargets, ids func() []string, fallback func() *focusHandle, arrival *pages.Arrival) {
	// A notice that moves from one group to another collapses out of the one and grows into the other, on a spring that draws no layer
	// (kit.CollapseRows), and the rows after each follow.
	kit.ListGroup(k, func() []kit.ListItemSpec {
		g, _ := group(state)
		at := now()
		rows := make([]kit.ListItemSpec, 0, len(g.Notices))
		for _, n := range g.Notices {
			rows = append(rows, r.pageRow(k, n, at, by, target, ids, fallback, arrival))
		}
		return rows
	}, kit.CollapseRows())
}

// pageRow is the row of a notice on the page of the notices.
func (r *Root) pageRow(k kit.Ctx, n notice.Notice, now time.Time, by func(string) notice.Notice, target noticeTargets, ids func() []string,
	fallback func() *focusHandle, arrival *pages.Arrival) kit.ListItemSpec {
	id, env := n.ID, k.Env
	at := func() notice.Notice { return by(id) }
	item := kit.ListItemSpec{
		ID:       id,
		Name:     pages.Title(tr, n),
		Title:    pages.Title(tr, n),
		Subtitle: noticeLine(pages.Detail(tr, n), pages.When(tr, now, n)),
		Leading:  r.noticeLeading(k, at),
		// The row comes in on its turn as the page is shown, once, as it is made, among the titles of the groups, which are of the same
		// arrival (comesIn).
		Parts: func() []kit.Part { return arrival.Rise(k, arrivalKey) },
	}
	rollTitle(&item, n, at)
	if target.opens(n) {
		item.OnClick = func() { r.openNotice(env, at()) }
	}
	switch n.State {
	case notice.StateNew:
		item.Trailing = func() { r.noticeButtons(k, n, at, true, ids, fallback) }
	case notice.StateRead:
		item.Trailing = func() { r.noticeButtons(k, n, at, false, ids, fallback) }
	}
	return item
}

// noticeButtons are the buttons at the end of the row of a notice: the one that marks it, and for a finding, under it, the
// one that ignores it, after which the keyboard focus goes to the button of the next notice. One above the other, they leave
// the title of the row the width that one button leaves it.
func (r *Root) noticeButtons(k kit.Ctx, n notice.Notice, at func() notice.Notice, read bool, ids func() []string, fallback func() *focusHandle) {
	if n.Kind != notice.KindFinding {
		r.markButton(k, n.ID, at, read, ids, fallback)
		return
	}
	key := markKey{id: n.ID}
	if page, ok := k.Scope.(*pageScope); ok && page != nil {
		key.path = page.path
	}
	ui.Column().Style(s.Align(s.Center)).Children(func() {
		r.markButton(k, n.ID, at, read, ids, fallback)
		r.ignoreButton(k, func() remote.DoctorFinding { return doctorFindingOf(at()) }, func() { r.focusAfter(key, ids(), fallback()) })
	})
}
