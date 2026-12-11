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

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pageScreen makes a page above the tabs, once, as the router first shows it: the bar
// with its title, its way back and its actions, the body of the page under it, and the
// dock of the tasks at the bottom of a page that has it.
func (r *Root) pageScreen(k kit.Ctx, page app.Page) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		kit.PageHeader(k, func() string { return pageTitle(page) }, func() string { return pageSubtitle(page) }, func() {
			r.backButton(k)
		}, r.pageActions(k, page)...)
		if readOnlyApplies(page.Kind) {
			r.readOnlyBanner(k)
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			r.pageBody(k, page)
		})
		r.taskDock(k, func() bool { return pageHasDock(page.Kind) }, 16)
	})
}

// pageActions returns the actions of the bar of a page.
func (r *Root) pageActions(k kit.Ctx, page app.Page) []func() {
	switch page.Kind {
	case app.PagePlugins:
		return r.pluginsActions(k)
	case app.PageTasks:
		return []func(){func() { r.taskClearButton(k) }}
	case app.PageSystem:
		return r.systemActions(k)
	case app.PageNotices:
		return []func(){func() { r.noticesActions(k) }}
	}
	return nil
}

// pageBody makes what a page shows under its bar. Each kind of page is made in the
// file of its group.
func (r *Root) pageBody(k kit.Ctx, page app.Page) {
	switch page.Kind {
	case app.PageSDK:
		r.sdkPage(k, page)
	case app.PageDownload:
		r.downloadPage(k, page)
	case app.PagePlugins:
		r.pluginsPage(k, page)
	case app.PageProject:
		r.projectPage(k, page)
	case app.PageTasks:
		r.tasksPage(k)
	case app.PageTask:
		r.taskPage(k, page)
	case app.PageLog:
		r.logPage(k, page)
	case app.PagePair:
		r.pairPage(k)
	case app.PageSystem:
		r.systemPage(k)
	case app.PageNotices:
		r.noticesPage(k)
	}
}

// largeText is the scale of the text from which a message of a whole view scrolls, as
// the room above the dock may not hold it.
const largeText = 1.3

// statusView is a message that takes the whole of a view, in its middle, which
// scrolls where the text is large. spec is a value, or a function that it follows.
func statusView[M kit.StatusValue](k kit.Ctx, spec M) {
	ui.DynamicOn(func() bool { return k.TextScale() <= largeText }, func(small bool) {
		if small {
			kit.StatusMessage(k, spec)
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			kit.StatusMessage(k, spec)
		})
	})
}

// headerRoom is the room in ems that the text of the header of a page of one thing
// asks for before its buttons may sit beside it, and headerBeside what the page, the
// mark and the gap take of the width of the window beside the text.
const (
	headerRoom   = 6
	headerBeside = 32 + 44 + 12
)

// headerRow is the header of a page of one thing, an SDK or a project: its mark, its
// text (headerText) and its buttons (headerActions), which go under the text where
// there is no room beside it, as at a large size of text.
func headerRow(_ kit.Ctx, content func()) {
	ui.Row().Style(s.Wrap(true), s.Gap(12), s.GapY(4), s.Align(s.Center)).Children(content)
}

// headerText is the text of a headerRow, which takes the room that the buttons
// leave. It asks for headerRoom ems at the least, and for the width of its title, up
// to the width of a line beside the mark, so that the buttons go under it before a
// word of the title is broken; title is "" for a header without one. It follows the
// size of the text and the width of the window.
func headerText(k kit.Ctx, title string, content func()) {
	size := ui.Current().Size()
	room := func() float32 {
		scale := k.TextScale()
		room := headerRoom * kit.Type(kit.BodyLarge).Size * scale
		if title != "" {
			natural, _ := k.Measure(title, kit.Type(kit.TitleLarge), scale, 0)
			room = max(room, min(natural, size.Get().Width-headerBeside))
		}
		return room
	}
	ui.Column().Style(s.Grow(100), s.Shrink(1), s.Basis(room), s.MinWidth(0), s.Gap(2)).Children(content)
}

// headerActions are the buttons of a headerRow, at its end.
func headerActions(_ kit.Ctx, content func()) {
	ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Gap(4)).Children(content)
}

// backButton is the way back from the page shown, to the one before it. The page remembers it, for the keyboard focus to go to it
// where the page has nothing else left to hold it.
func (r *Root) backButton(k kit.Ctx) {
	handle := &focusHandle{}
	handle.el = kit.IconButton(k, func() kit.IconButtonSpec {
		return kit.IconButtonSpec{
			ID:      "back",
			Icon:    "back",
			Tooltip: tr("actionBack"),
			OnClick: func() {
				r.app.Pop()
			},
		}
	})
	page, ok := k.Scope.(*pageScope)
	if !ok || page == nil {
		return
	}
	r.backs[page.path] = handle
	ui.OnCleanup(func() {
		if r.backs[page.path] == handle {
			delete(r.backs, page.path)
		}
	})
}

// pageTitle is the title of a page above the tabs: the name of an SDK for its page,
// the name of a project for its page, and the title of the other kinds of page in the
// messages.
func pageTitle(page app.Page) string {
	switch page.Kind {
	case app.PageSDK:
		return page.Name
	case app.PageDownload:
		return tr("toolchainDownloadTitle")
	case app.PagePlugins:
		return tr("pluginsTitle")
	case app.PageProject:
		return folderName(page.Name)
	case app.PageTasks, app.PageTask:
		return tr("navTasks")
	case app.PageLog:
		return tr("phoneLog")
	case app.PagePair:
		return tr("phonePair")
	case app.PageSystem:
		return tr("phoneSystemTitle")
	case app.PageNotices:
		return tr("noticesTitle")
	}
	return ""
}

// pageSubtitle is the line under the title of a page above the tabs, which most have none of.
func pageSubtitle(page app.Page) string {
	if page.Kind == app.PageNotices {
		return tr("noticesSubtitle")
	}
	return ""
}

// showsTasks reports whether a page shows the tasks, the list of them or one of
// them: it is where the person sees which of them failed, and it has no dock.
func showsTasks(kind app.PageKind) bool {
	return kind == app.PageTasks || kind == app.PageTask || kind == app.PageLog
}

// pageHasDock reports whether a page has the dock of the tasks at its bottom.
func pageHasDock(kind app.PageKind) bool {
	return !showsTasks(kind)
}

// tabHasDock reports whether a tab has the dock of the tasks above the bar of the
// tabs: every one but the overview, whose activity says what runs.
func tabHasDock(tab app.Tab) bool {
	return tab != app.TabOverview
}
