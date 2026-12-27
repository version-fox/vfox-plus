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
	"cmp"
	"context"
	"os"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The tabs of the details of a plugin.
const (
	tabInstalled = "installed"
	tabOptions   = "options"
)

// narrowHeader is the width in dp below which the header of the details puts its
// buttons on a row of their own.
const narrowHeader = 520

// narrowHeaderWidth and wrapItemWidth are the two widths at the size of the text that the system asks for: text that is
// larger needs the room to be larger, too. A binding follows them.
func (a *App) narrowHeaderWidth() float32 { return narrowHeader * a.env.Theme().TextScale }
func (a *App) wrapItemWidth() float32     { return wrapWidth * a.env.Theme().TextScale }

// wrapWidth is the width in dp of a list item below which the buttons at its end
// move under its text.
const wrapWidth = 560

// detailState is the state of the details of one plugin, and the mirror of its controller.
type detailState struct {
	name string
	// model is the environment of the plugin.
	model      *state.EnvModel
	controller *state.SdkDetailController
	tab        *mui.Signal[string]
	// browsing shows the versions to download in place of the tabs.
	browsing *mui.Signal[bool]
	// view is the controller as the details show it, which the main thread brings up to date as it tells of a change.
	view  *mui.Store[detailView]
	stops []func()
	// scroll is where the list of the details is scrolled to, and places where it was in each of the versions installed,
	// those to download and the options, which it goes back to: restore is what the view that shows them brings it back with, as the tab
	// that it swaps to grows in, and is nil where no view shows them. anchors are the versions installed that were at the top of the
	// view, where the versions are rows of the list: those rows are made anew as they come back, with heights that the list has yet to
	// measure, and the version says where the place was as the distance down the page does not.
	scroll  *mui.ScrollState
	places  map[string]float32
	anchors map[string]versionAnchor
	restore *placeRestore
}

// madeRow is a row of the list of the details that is made: its element, and the handle by which the list tells its index.
type madeRow struct {
	el mui.Element
	lr mui.ListRow
}

// versionAnchor is a place in the list of the details by the version whose row the view starts in, and how far into it.
type versionAnchor struct {
	version string
	off     float32
}

// detailView is what the details show of the controller of a plugin.
type detailView struct {
	Info     resource[core.PluginInfo]
	Files    resource[profile.PluginFiles]
	Aliases  resource[[]vfox.VersionAlias]
	Versions resource[[]core.AvailableVersion]
	Detected resource[[]vfox.DetectedInstall]
	// Query, Filter, Search and Selection are how the versions to download are narrowed, and Groups the filters that they
	// offer.
	Query     string
	Filter    state.VersionFilter
	Search    string
	Selection profile.Selection
	Groups    []profile.Group
	// Profile is what the application knows of the plugin, and Effective what the details show of it.
	Profile, Effective       profile.Profile
	HasProfile, HasEffective bool
	CanDetect                bool
	Skipped                  []vfox.SkippedInstall
}

// detailViewOf reads the controller as it is now.
func detailViewOf(c *state.SdkDetailController) detailView {
	view := detailView{
		Info: resourceOf(c.Info), Files: resourceOf(c.Files), Aliases: resourceOf(c.Aliases), Versions: resourceOf(c.Versions),
		Detected: resourceOf(c.Detected), Query: c.Query(), Filter: c.Filter(), Search: c.Search(), Selection: c.Selection(),
		Groups: c.Groups(), CanDetect: c.CanDetect(), Skipped: c.Skipped(),
	}
	view.Profile, view.HasProfile = c.Profile()
	view.Effective, view.HasEffective = c.EffectiveProfile()
	return view
}

func (d *detailState) dispose() {
	for _, stop := range d.stops {
		stop()
	}
	d.controller.Dispose()
}

// detailFor returns the state of the details of the plugin name. It is created
// when the user selects the plugin, and replaced when they select another.
func (a *App) detailFor(name string) *detailState {
	model := a.model()
	if current := a.pages.detail; current != nil && current.name == name && current.model == model {
		return current
	}
	if a.pages.detail != nil {
		a.pages.detail.dispose()
	}
	controller := model.SdkDetail(name)
	d := &detailState{
		name: name, model: model, controller: controller, tab: mui.NewSignal(tabInstalled), browsing: mui.NewSignal(false),
		scroll: mui.NewScrollState(), places: map[string]float32{}, anchors: map[string]versionAnchor{},
	}
	gone := false
	read := &part{read: func() {
		if !gone {
			d.view.Set(detailViewOf(controller))
		}
	}}
	request := func() { read.request(a.post) }
	d.stops = append(d.stops, func() { gone = true },
		controller.AddListener(request), controller.Info.AddListener(request), controller.Files.AddListener(request),
		controller.Aliases.AddListener(request), controller.Versions.AddListener(request), controller.Detected.AddListener(request),
		model.Tasks.OnFinished(func(task *state.VfoxTask) {
			if task.Command.Sdk == name && task.Command.Operation == vfox.OperationUpdatePlugin {
				controller.Info.Load()
				controller.Files.Load()
			}
			if task.Command.Sdk == name && (task.Command.Operation == vfox.OperationAliasSet || task.Command.Operation == vfox.OperationAliasUnset) {
				controller.Aliases.Load()
			}
		}),
	)
	d.view = mui.NewStore(detailViewOf(controller))
	// The search starts at the choice that the user made before, which is kept in the
	// settings; it does not search until the available versions are asked for. The aliases are asked for
	// now, because the installed versions, which are what opens first, say them.
	controller.Info.Load()
	controller.Files.Load()
	controller.Aliases.Load()
	a.pages.detail = d
	return d
}

func (a *App) showTab(d *detailState, tab string) {
	d.tab.Set(tab)
	d.browsing.Set(false)
	switch tab {
	case tabInstalled:
		d.controller.Aliases.EnsureLoaded()
	case tabOptions:
		d.model.VfoxConfig.EnsureLoaded()
		d.controller.Aliases.EnsureLoaded()
	}
}

// browse shows the versions of the plugin to download.
func (a *App) browse(d *detailState) {
	d.browsing.Set(true)
	d.controller.Versions.EnsureLoaded()
}

// modeOrder is the order of what the list of the details shows, which the rows that come in follow: they come from the end where
// what is shown now comes after what was shown, and from the start where it comes before.
var modeOrder = map[string]int{tabInstalled: 0, tabOptions: 1, modeBrowsing: 2}

// modeBrowsing is what the list of the details shows while it shows the versions to download, in place of the tabs.
const modeBrowsing = "browsing"

// detailRow is a row of the list of the details: of what is above the versions, the tab that is shown (the versions installed or
// the options), a version installed of a plugin that has many, a version to download, or the room at the end.
type detailRow struct {
	kind string
	key  string
}

// The kinds of the rows of the details. The tab that is shown is one row, and not a row for each version or option: a row that
// leaves a virtual list is gone at once, whereas what is inside a row, a part that goes with its room collapsing
// (kit.CollapseRoom), is there until it has collapsed (detailTab). The versions of a plugin that has more than versionsInTheTab
// of them are rows of their own all the same, after the row of the tab, since a row holds all of what is inside it.
const (
	rowHeader       = "header"
	rowAdd          = "add"
	rowTabs         = "tabs"
	rowDownload     = "download"
	rowTab          = "tab"
	rowInstalled    = "installed"
	rowActions      = "actions"
	rowStatus       = "status"
	rowToolbar      = "toolbar"
	rowNoneMatching = "no-match"
	rowAvailable    = "available"
	rowEnd          = "end"
)

// smallestVersionRow is the height, in dp, that a row of a version is not lower than: how many rows may show in the list.
const smallestVersionRow = 70

// versionsInTheTab is how many versions installed the row of the tab holds, each coming in on its turn; a plugin that has more of them
// lists each as a row of the list of the details, which makes only the rows near what shows, keeps the height of each as it is measured,
// and scrolls over them without moving what shows: each row holds about 70 KB once made, and a column in one row would have to guess the
// heights of the rows that it did not make. It is about as many as a window of 800 dp shows of them and makes beyond what shows, so that a
// row of the tab that holds them all costs no memory that the list would save.
const versionsInTheTab = 12

// sdkOf is the plugin of the details as the environment has it installed, which a binding follows.
func (a *App) sdkOf(d *detailState) core.InstalledSdk {
	for _, sdk := range a.mirror.env(d.model).installed.Get().Value {
		if sdk.Name == d.name {
			return sdk
		}
	}
	return core.InstalledSdk{Name: d.name}
}

// installedSet are the versions of the plugin that are installed, which a binding follows.
func (a *App) installedSet(d *detailState) map[string]bool {
	sdk := a.sdkOf(d)
	installed := make(map[string]bool, len(sdk.Versions))
	for _, version := range sdk.Versions {
		installed[version] = true
	}
	return installed
}

// detailView shows the versions of an installed plugin, and installs more.
// onBack, when it is not nil, adds a button that leaves the details.
func (a *App) detailView(k kit.Ctx, name string, onBack func()) {
	d := a.detailFor(name)
	// The projects say which version they use.
	a.askAboutProjects(d.model)
	visible := mui.NewMemoFunc(func() []core.AvailableVersion {
		d.view.Get()
		return d.controller.VisibleVersions(a.installedSet(d))
	}, nil)
	// inList says whether the versions installed are rows of the list of the details (versionsInTheTab) and not of the row of the tab. It is
	// settled as the versions come to be shown and holds while they are: a version that is installed or removed may take the count past the
	// line, and must not make every row anew.
	settled, many := false, false
	inList := mui.NewMemoFunc(func() bool {
		count := len(a.sdkOf(d).Versions)
		switch {
		case d.browsing.Get() || d.tab.Get() == tabOptions:
			// What goes keeps the rows that it had.
			settled = false
		case count == 0:
			settled, many = false, false
		case !settled:
			settled, many = true, count > versionsInTheTab
		}
		return many
	}, nil)
	// leave are the rows of the versions that collapse as the tab goes, where they are rows of the list.
	leave := newVersionsLeaving(k)
	rows := mui.NewMemoFunc(func() []detailRow {
		view := d.view.Get()
		// Read in every case, so that it sees the tabs swap and the versions to download come.
		rowsOfTheList := inList.Get()
		list := []detailRow{{kind: rowHeader}}
		switch {
		case d.browsing.Get():
			list = append(list, detailRow{kind: rowDownload})
			if view.HasProfile && view.Profile.Search != nil {
				list = append(list, detailRow{kind: rowActions})
			}
			switch shown := visible.Get(); {
			case !view.Versions.Has:
				// The buttons stay: the user may choose another search while this one loads, or when it fails.
				list = append(list, detailRow{kind: rowStatus})
			case len(shown) == 0:
				list = append(list, detailRow{kind: rowToolbar}, detailRow{kind: rowNoneMatching})
			default:
				list = append(list, detailRow{kind: rowToolbar})
				for _, version := range shown {
					list = append(list, detailRow{kind: rowAvailable, key: availableKey(version)})
				}
			}
		default:
			list = append(list, detailRow{kind: rowAdd})
			if view.HasEffective {
				list = append(list, detailRow{kind: rowTabs})
			}
			// The rows of the versions that leave are above the row of the tab, where the options grow in under them; those that came back
			// before they had gone stay above it, where the options collapse under them (versionsLeaving).
			kept, all := leave.above(d.tab.Get())
			switch {
			case kept && rowsOfTheList:
				for _, version := range leave.versions {
					list = append(list, detailRow{kind: rowInstalled, key: version})
				}
			case all && rowsOfTheList:
				for _, version := range a.sdkOf(d).Versions {
					list = append(list, detailRow{kind: rowInstalled, key: version})
				}
			}
			list = append(list, detailRow{kind: rowTab})
			if rowsOfTheList && d.tab.Get() != tabOptions && !kept && !all {
				for _, version := range a.sdkOf(d).Versions {
					list = append(list, detailRow{kind: rowInstalled, key: version})
				}
			}
		}
		return append(list, detailRow{kind: rowEnd})
	}, sameRows)
	// The place of a version among those of its kind, for the corners of its row.
	position := func(row detailRow) kit.Position {
		list := rows.Get()
		first, count, at := -1, 0, 0
		for i, other := range list {
			if other.kind != row.kind {
				continue
			}
			if first < 0 {
				first = i
			}
			if other == row {
				at = count
			}
			count++
		}
		return kit.PositionOf(at, count)
	}
	// The versions installed, those to download and the options are each where they were left.
	mode := func() string {
		if d.browsing.Get() {
			return modeBrowsing
		}
		return d.tab.Get()
	}
	// The rows come in as the page does: one after another, from the end, where the page comes from; the rows of another tab come
	// from the side that the tab is on (the versions installed, the options, the versions to download, in that order), as the
	// tabs lead the way: those of the tab after come from the end, those of the tab before from the start.
	arrival := pages.Arrival{Wide: true}
	side := float32(1)
	// The place of the list is put back as the tab comes: while the tab grows in, it is asked for in each frame (placeRestore.begin), as the
	// page that the list holds is not as tall as it will be until the room has grown; the versions to download, and the tab that comes back
	// from them, are there with all their rows in the first frame, and it is asked for once.
	restore := newPlaceRestore(d.scroll)
	d.restore = restore
	// The details stay as the page is left: what they kept of the view would hold on to its list.
	mui.OnCleanup(func() {
		if d.restore == restore {
			d.restore = nil
		}
	})
	var width listWidth
	var list *mui.ListElement[detailRow, detailRow]
	// made are the rows of the versions installed that the list has made, by which the version at the top of the view is told, and the
	// neighbours of the row that has the focus.
	made := map[string]madeRow{}
	madeRows := func(visit func(version string, row madeRow) bool) {
		for version, row := range made {
			switch {
			case !row.el.Valid():
				delete(made, version)
			case !visit(version, row):
				return
			}
		}
	}
	atTop := func() (at versionAnchor, ok bool) {
		top := list.LayoutBounds().Y
		madeRows(func(version string, row madeRow) bool {
			if bounds := row.el.LayoutBounds(); bounds.Y <= top && top < bounds.Y+bounds.H {
				at, ok = versionAnchor{version: version, off: top - bounds.Y}, true
			}
			return !ok
		})
		return at, ok
	}
	// besideTheFocus are the rows of the versions on either side of the one that has the focus, which are made wherever the list is scrolled
	// to, as that one is, so that Tab goes on from it to the next, which the list then scrolls to.
	besideTheFocus := func() (kept []int) {
		madeRows(func(_ string, row madeRow) bool {
			if row.el.FocusWithin() {
				kept = []int{row.lr.Index() - 1, row.lr.Index() + 1}
			}
			return kept == nil
		})
		return kept
	}
	// tabRow is the row of the tab that is made, which is empty but for the part of the options that goes where the versions are rows of the
	// list.
	var tabRow mui.Element
	// underTheTabs are the rows of the versions that come into the view as the part of the options that goes collapses above them, while the
	// view starts above them. They are made in the frame that the tab of the versions comes in: made as they move up into the view, one by
	// one, they would be made in the frames of the motion.
	underTheTabs := func() (kept []int) {
		first, _ := list.Visible()
		from := slices.IndexFunc(rows.Get(), func(row detailRow) bool { return row.kind == rowInstalled })
		if from < 0 || first >= from || !tabRow.Valid() || tabRow.LayoutBounds().H == 0 {
			return nil
		}
		for i := range int(list.LayoutBounds().H/smallestVersionRow) + 1 {
			kept = append(kept, from+i)
		}
		return kept
	}
	// toAnchor shows the row of the version of at where at says, and tells whether there is one: the version may be gone.
	toAnchor := func(at versionAnchor) bool {
		i := slices.IndexFunc(rows.Get(), func(row detailRow) bool { return row.kind == rowInstalled && row.key == at.version })
		if i < 0 {
			return false
		}
		restore.stop()
		list.Reveal(i, at.off, list.LayoutBounds().H)
		return true
	}
	// inView are the rows of the versions in view, from the first: none where the view starts further down, past the tabs.
	inView := func() (rows []leavingRow) {
		top := list.LayoutBounds().Y
		bottom := top + list.LayoutBounds().H
		for i, version := range a.sdkOf(d).Versions {
			row, ok := made[version]
			if !ok || !row.el.Valid() {
				break
			}
			bounds := row.el.LayoutBounds()
			if bounds.Y >= bottom || i == 0 && bounds.Y+bounds.H <= top {
				break
			}
			rows = append(rows, leavingRow{version: version, el: row.el})
		}
		return rows
	}
	mui.Watch(mode, func(now, before string) {
		if before == "" {
			return
		}
		// The rows of the versions in view collapse as the options come in their place, and grow back as the person comes back before
		// they have gone; any other change of the view ends that.
		switch {
		case before == tabInstalled && now == tabOptions:
			rows := inView()
			// Where the options were left scrolled down past where the rows start, the rows go above the view as that place is put
			// back. The list keeps what shows where it is as what is above it gets lower, so the options would be left off their
			// place by what was there of the rows as it was reached: they do not collapse there.
			if len(rows) > 0 && d.places[now] > rows[0].el.LayoutBounds().Y-list.LayoutBounds().Y+d.scroll.Y() {
				leave.stop()
				break
			}
			leave.start(rows)
		case before == tabOptions && now == tabInstalled && leave.on.Peek():
			leave.reverse()
		default:
			leave.stop()
		}
		side = 1
		if modeOrder[now] < modeOrder[before] {
			side = -1
		}
		d.places[before] = restore.place()
		delete(d.anchors, before)
		if at, ok := atTop(); ok && before == tabInstalled && !restore.pending() {
			d.anchors[before] = at
		}
		switch at, ok := d.anchors[now]; {
		case ok && toAnchor(at):
		case now == modeBrowsing || before == modeBrowsing:
			restore.once(d.places[now])
		default:
			restore.begin(d.places[now])
		}
	})
	list = mui.List(rows, func(row detailRow) detailRow { return row }, func(row detailRow, lr mui.ListRow) {
		// The wheel, a touchpad or a finger over a row takes the place of the list from the restore. A list is a scroll container, which takes
		// the wheel itself and cannot be given a handler for it, so the rows hear it first; the keys and the presses are heard below.
		lr.Element().OnScroll(restore.scrolled)
		width.wide(func() {
			switch row.kind {
			case rowHeader:
				a.detailHeader(k, d, onBack)
			case rowAdd:
				a.addVersionRow(k, d)
			case rowTabs:
				a.detailTabs(k, d)
			case rowDownload:
				a.downloadHeader(k, d)
			case rowTab:
				tabRow = lr.Element()
				a.detailTab(k, d, &arrival, mode, func() float32 { return side }, inList.Get)
			case rowInstalled:
				// The element is taken now: what a row's handle gives later is the element that has its place by then.
				made[row.key] = madeRow{el: lr.Element(), lr: lr}
				leave.clip(lr.Element(), row.key)
				a.installedRow(k, d, &arrival, mode, func() float32 { return side }, row.key)
				// The row is of the list, and says its place among the versions, not among all the rows of the list.
				a.saysItsPlace(d, lr.Element(), row.key)
			case rowActions:
				a.availableActions(k, d)
			case rowStatus:
				a.versionsStatus(k, d)
			case rowToolbar:
				a.availableToolbar(k, d, func() int { return len(visible.Get()) })
			case rowNoneMatching:
				a.noMatchingVersion(k, d)
			case rowAvailable:
				version := func() core.AvailableVersion {
					for _, version := range visible.Get() {
						if availableKey(version) == row.key {
							return version
						}
					}
					return core.AvailableVersion{}
				}
				// The versions to download rise as they are listed, and not from a side: they are not on a tab, and come where the
				// list does.
				arrival.Hold(k, mui.Untrack(mode), 0, func() {
					a.availableVersionRow(k, d, version, func() kit.Position { return position(row) }).
						Style(s.Margin(0, gapXL, hairline, gapXL))
				})
			default:
				kit.Gap(k, 0, gapXL)
			}
		})
	}).Style(s.Grow(1)).Keep(func() []int { return append(besideTheFocus(), underTheTabs()...) })
	// How tall the rows are together tells how far the room of the tab has grown, as how far the list scrolls does not while they are not as
	// tall as its window; and a key that scrolls it, or a press that may start the drag of its bar, takes the place from the restore too.
	restore.content = list.ContentHeight
	width.sized(list.TrackScroll(d.scroll).OnKey(restore.keyed).OnPressInside(restore.pressed))
}

// detailTab is the tab that is shown, the versions installed or the options: one row of the list of the details, with each tab in a
// part of its own that takes the room of its content. The tab that goes collapses out, drawn as it was and clipped to what is left of
// its room, as the tab that comes grows in, the rows after them following, so that the page does not jump as the tabs swap
// (kit.CollapseRoom). The list drops a row that goes at once, as it does a row of the versions to download, whatever the row says
// of its exit, which is why each tab is not a row of its own; the rows of the tab come in on their turns, from the side that the tab
// is on (pages.Arrival). Where the versions are rows of the list (versionsInTheTab) the tab of the versions is empty, and the rows in
// view collapse above it in the same way as the options come (versionsLeaving).
func (a *App) detailTab(k kit.Ctx, d *detailState, arrival *pages.Arrival, mode func() string, side func() float32, inList func() bool) {
	mui.Column().Children(func() {
		mui.Show(func() bool { return d.tab.Get() != tabOptions }, func() {
			mui.Column().Style(kit.CollapseRoom(k)).Children(func() { a.installedTab(k, d, arrival, mode, side, inList) })
		})
		mui.Show(func() bool { return d.tab.Get() == tabOptions }, func() {
			mui.Column().Style(kit.CollapseRoom(k)).Children(func() {
				arrival.Hold(k, mui.Untrack(mode), side(), func() { a.optionsBody(k, d) })
			})
		})
	})
}

// installedTab is the tab of the versions installed: what the plugin finds on the computer and the button that downloads a version
// where there is none, or the versions, each with the corners that its place among them gives it.
//
// The tab is one row of the list of the details (detailTab), so that it collapses and grows as a whole. Where the plugin has more than
// versionsInTheTab versions, they are rows of the list after it instead, and the tab holds none (inList).
func (a *App) installedTab(k kit.Ctx, d *detailState, arrival *pages.Arrival, mode func() string, side func() float32, inList func() bool) {
	versions := func() []string { return a.sdkOf(d).Versions }
	mui.Show(func() bool { return len(versions()) == 0 }, func() {
		mui.Column().Children(func() {
			a.detectedSection(k, d)
			kit.StatusMessage(k, func() kit.StatusSpec {
				return kit.StatusSpec{
					Icon: "install", Shape: shapes.ShapePill, Title: a.T("sdkInstalledEmpty"),
					Actions: []func(){func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "browse", Kind: kit.FilledButton, Icon: "install", Label: a.T("sdkBrowseVersions"),
								OnClick: func() { a.browse(d) },
							}
						})
					}},
				}
			}).Style(s.MinHeight(300))
		})
	})
	mui.Show(func() bool { return !inList() }, func() {
		mui.For(versions, func(version string) string { return version }, func(version string) {
			a.saysItsPlace(d, a.installedRow(k, d, arrival, mode, side, version), version)
		})
	})
}

// installedRow is the row of a version installed, in the tab of the versions or in the list of the details: it comes in on its turn, from the
// side that the tab is on (pages.Arrival). It returns the item of the version.
func (a *App) installedRow(k kit.Ctx, d *detailState, arrival *pages.Arrival, mode func() string, side func() float32, version string) (item mui.Element) {
	position := func() kit.Position {
		list := a.sdkOf(d).Versions
		return kit.PositionOf(max(slices.Index(list, version), 0), len(list))
	}
	// The row is laid out at its height, whatever is left of it as it leaves, which its row of the list clips (versionsLeaving).
	mui.Column().Style(s.Padding(0, gapXL, hairline, gapXL), s.NoShrink(true)).Children(func() {
		arrival.Hold(k, mui.Untrack(mode), side(), func() {
			item = a.installedVersionRow(k, d, version, position, func() bool { return !arrival.Open() })
		})
	})
	return item
}

// saysItsPlace has el say to assistive technology that it is an item of a list, and which of how many versions installed it is, as the versions
// come and go.
func (a *App) saysItsPlace(d *detailState, el mui.Element, version string) {
	el.Role(mui.RoleListItem)
	mui.Effect(func() {
		list := a.sdkOf(d).Versions
		if i := slices.Index(list, version); i >= 0 {
			el.PositionInSet(i+1, len(list))
		}
	})
}

// noMatchingVersion is what the versions to download say where none shows: that none matches, or, in the words of the web interface, that
// the plugin lists none, and, while a name is typed, the way to install it as it is, which a version that the list does not show may be.
func (a *App) noMatchingVersion(k kit.Ctx, d *detailState) {
	query := func() string { return strings.TrimSpace(d.view.Get().Query) }
	kit.StatusMessage(k, func() kit.StatusSpec {
		spec := kit.StatusSpec{Icon: "notFound", Title: a.T("availableEmpty")}
		if len(d.view.Get().Versions.Value) == 0 {
			spec.Title = a.T("availableNone")
		}
		spec.NoActions = query() == "" || a.readOnly(d.model)
		spec.Actions = []func(){func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "install-by-name", Kind: kit.TonalButton, Icon: "install", Label: a.T("availableInstallNamed", "name", query()),
					OnClick: func() {
						known, hasKnown := d.controller.Profile()
						a.askInstallName(d.name, known, hasKnown, query())
					},
				}
			})
		}}
		return spec
	}).Style(s.Height(320))
}

// detailTabs are the tabs of the details: the versions, and the options.
func (a *App) detailTabs(k kit.Ctx, d *detailState) {
	kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
		// The number of the versions rolls as one is installed or removed.
		versions := len(a.sdkOf(d).Versions)
		return kit.ButtonGroupSpec{
			ID: "tabs", Selected: d.tab.Get(), OnSelect: func(tab string) { a.showTab(d, tab) },
			Segments: []kit.Segment{
				{
					Value: tabInstalled, Label: a.T("sdkTabVersions", "count", versions), Icon: "versions",
					Count: func() int { return versions },
				},
				{Value: tabOptions, Label: a.T("sdkTabOptions"), Icon: "options"},
			},
			MaxWidth: a.detailWidth() - 2*gapXL, Collapse: true,
		}
	}).Style(s.AlignSelf(s.Start), s.Margin(0, gapXL, gapL, gapXL))
}

// addVersionRow is the button that adds a version, the main action of a plugin:
// a version to download, one that is on the machine already, or one by its name.
func (a *App) addVersionRow(k kit.Ctx, d *detailState) {
	browse := func() { a.browse(d) }
	mui.Row().Style(s.Margin(0, gapXL, gapL, gapXL)).Children(func() {
		// Where vfox is read only, there is nothing to add: the versions to download are browsed.
		mui.Show(func() bool { return a.readOnly(d.model) }, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "browse-versions", Kind: kit.TonalButton, Label: a.T("sdkBrowseVersions"), Icon: "install", OnClick: browse}
			})
		}, func() { a.addVersionButton(k, d, browse) })
	})
}

// addVersionButton is the split button that adds a version in the ways that there are.
func (a *App) addVersionButton(k kit.Ctx, d *detailState, browse func()) {
	kit.SplitButton(k, func() kit.SplitButtonSpec {
		return kit.SplitButtonSpec{
			ID: "add-version", Label: a.T("toolchainAddVersion"), Icon: "add", Filled: true, Wrap: true, OnClick: browse,
			Tooltip:     a.shortcutTip(a.T("toolchainAddVersion"), addVersionMods, addVersionKey),
			MenuTooltip: a.T("availableMoreWays"),
			Items: []kit.MenuItem{
				{Label: a.T("toolchainDownload"), Icon: "install", OnClick: browse},
				{Label: a.T("toolchainLinkExisting"), Icon: "link", OnClick: func() { a.askLinkExisting(d) }},
				{Label: a.T("availableInstallByName"), Icon: "terminal", OnClick: func() {
					known, hasKnown := d.controller.Profile()
					a.askInstallName(d.name, known, hasKnown, "")
				}},
			},
		}
	})
}

// downloadHeader leads back from the versions to download to the versions of
// the plugin.
func (a *App) downloadHeader(k kit.Ctx, d *detailState) {
	mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapS), s.Align(s.Center), s.Margin(0, gapXL, gapM, gapL)).Children(func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "versions", Kind: kit.TextButton, Icon: "back", Label: a.T("sdkVersions"),
				OnClick: func() { a.showTab(d, tabInstalled) },
			}
		})
	})
}

// availableKey identifies a row of the available list. A plugin may list one
// version more than once: vfox-dart lists it once for every channel it is
// published on, with the channel as the note. Rows with the same key share one
// state, so that the pointer, the focus and the scrolling meant for one go to
// the other; the note is part of the key to keep such rows apart. They still
// install the same name, as vfox cannot be told which of them is meant.
func availableKey(version core.AvailableVersion) string {
	if version.HasNote {
		return "av:" + version.Version + "\x1f" + version.Note
	}
	return "av:" + version.Version
}

// searchesEverything reports whether the search of the plugin lists every distribution, which takes a while and says
// which one a version is of. A binding follows it.
func (a *App) searchesEverything(d *detailState) bool {
	view := d.view.Get()
	if !view.HasProfile || view.Profile.Search == nil {
		return false
	}
	choice, ok := view.Profile.Search.Choice(view.Search)
	return ok && choice.Everything
}

// versionsStatus says that the versions to download load, or why they could not be listed.
func (a *App) versionsStatus(k kit.Ctx, d *detailState) {
	mui.Column().Style(s.Height(320)).Children(func() {
		mui.Show(func() bool { return d.view.Get().Versions.Err != nil }, func() {
			a.errorView(k, func() string { return a.T("availableError", "name", d.name) }, func() error { return d.view.Get().Versions.Err },
				func() { d.controller.Versions.Load() })
		}, func() {
			// The rows that load are blocks under a progress: what a search of every distribution takes is shown by the wave, not said.
			a.loadingView(k, func() string { return "" })
		})
	})
}

// availableToolbar is what narrows the versions to download, a field that searches them, the filters and the chips of the facets, and under
// them, as in the web interface, how many versions show: a status that rolls its number place by place as they are narrowed. A plugin that
// lists no version at all has no count, which would say that there is something to narrow.
func (a *App) availableToolbar(k kit.Ctx, d *detailState, count func() int) {
	controller := d.controller
	cs := k.Colors()
	mui.Column().Children(func() {
		mui.Row().Style(s.Wrap(true), s.Gap(gapM), s.GapY(gapS), s.Margin(0, gapXL, gapM, gapXL)).Children(func() {
			kit.TextField(k, func() kit.TextFieldSpec {
				return kit.TextFieldSpec{
					ID: "filter", Hint: a.T("availableSearchHint"), LeadingIcon: "search", Dense: true,
					Value: d.view.Get().Query, OnChange: controller.SetQuery,
					Ready: func(input mui.Element) { a.keepSearch(&a.pages.detailSearch, input) },
				}
			}).Style(s.Width(func() float32 { return min(scaled(k, 280), a.detailWidth()-2*gapXL) }))
			kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
				return kit.ButtonGroupSpec{
					ID: "filters", Selected: string(d.view.Get().Filter),
					OnSelect: func(value string) { controller.SetFilter(state.VersionFilter(value)) },
					Segments: []kit.Segment{
						{Value: string(state.VersionFilterAll), Label: a.T("availableFilterAll")},
						{Value: string(state.VersionFilterWithNote), Label: a.T("availableFilterTagged")},
						{Value: string(state.VersionFilterInstalled), Label: a.T("availableFilterInstalled")},
					},
					MaxWidth: a.detailWidth() - 2*gapXL, Collapse: true,
				}
			})
		})
		a.facetRow(k, d)
		mui.Show(func() bool { return len(d.view.Get().Versions.Value) > 0 }, func() {
			say := func() string { return a.T("availableCount", "count", count()) }
			kit.Counted(k, say, count, kit.Type(kit.LabelLarge), cs.OnSurfaceVariant).
				Role(mui.RoleStatus).Style(s.Margin(0, gapXL, gapM, gapXL))
		})
	})
}

// detailHeader shows the name of the plugin, what it is and the buttons that act
// on the plugin as a whole.
func (a *App) detailHeader(k kit.Ctx, d *detailState, onBack func()) {
	cs := k.Colors()
	name := d.name
	info := func() (core.PluginInfo, bool) {
		r := d.view.Get().Info
		return r.Value, r.Has
	}
	textColumn := func() {
		// The column is a flex item of the row, and as wide as the longest word in it unless it is told MinWidth(0): the address in the
		// description would make the header wider than the window.
		mui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Start)).Children(func() {
			// The name of the page is the name of the SDK, and goes on as many lines as it needs: at 225 % "nodejs" wants 258 dp of the 256
			// that the column of a pane of a phone has, and was cut by an ellipsis.
			kit.Label(k, name, kit.Emph(kit.HeadlineMedium), cs.OnSurface, kit.Breakable())
			mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapXS), s.Margin(gapXS, 0, 0, 0)).Children(func() {
				tagRow(k, func() []kit.TagSpec {
					sdk := a.sdkOf(d)
					tags := []kit.TagSpec{{Label: a.T("sdksNoCurrent")}}
					if sdk.HasCurrent {
						tags = []kit.TagSpec{{Label: a.T("sdksCurrent", "version", sdk.Current), Icon: "current", Emphasized: true}}
					}
					return tags
				})
			})
			a.whichLine(k, d)
			a.missingBanner(k, d, func() string { return a.sdkOf(d).Missing })
		})
	}
	updating := func() bool { return a.activeTask(d.model.ID(), vfox.OperationUpdatePlugin, name, "") != nil }
	actions := func() {
		mui.Show(updating, func() {
			kit.LoadingIndicator(k, func() kit.LoadingSpec {
				return kit.LoadingSpec{ID: "updating", Size: 40, Label: a.T("loading")}
			}).Style(s.Margin(gapXS))
		}, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID: "update", Icon: "update", Tooltip: a.T("sdkUpdatePlugin"), Disabled: a.readOnly(d.model),
					OnClick: func() { a.queueIn(d.model)(d.model.Cli.UpdatePlugin(name)) },
				}
			})
		})
		kit.IconButton(k, func() kit.IconButtonSpec {
			var menu []kit.MenuItem
			if plugin, ok := info(); ok && plugin.Homepage != "" {
				homepage := plugin.Homepage
				menu = append(menu, kit.MenuItem{Label: a.T("actionOpenHomepage"), Icon: "openInNew", OnClick: func() { a.openURL(homepage) }})
			}
			if !a.readOnly(d.model) {
				menu = append(menu, kit.MenuItem{
					Label: a.T("sdkRemovePlugin"), Icon: "removePlugin", Danger: true, OnClick: func() { a.confirmRemovePlugin(d) },
				})
			}
			return kit.IconButtonSpec{
				ID: "more", Icon: "more", Tooltip: a.T("sdkMoreActions"), Menu: menu, MenuAlignEnd: true, Disabled: len(menu) == 0,
			}
		})
	}
	leave, leaving := a.leaveDetails(onBack)
	back := func() {
		mui.Show(leaving, func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{ID: "back", Icon: "back", Tooltip: a.T("actionBack"), OnClick: leave}
			})
		})
	}
	// Narrow panes put the buttons on their own row above the name.
	mui.DynamicOn(func() bool { return a.detailWidth() < a.narrowHeaderWidth() }, func(narrow bool) {
		if narrow {
			mui.Column().Style(s.Padding(gapXL, gapL, gapXL, gapL), s.Gap(gapS)).Children(func() {
				mui.Row().Children(func() {
					back()
					mui.Spacer()
					actions()
				})
				mui.Row().Style(s.Gap(gapL), s.Align(s.Start)).Children(func() {
					avatar(k, name, 56)
					textColumn()
				})
			})
			return
		}
		mui.Row().Style(s.Padding(gapXL, gapL, gapXL, gapL), s.Align(s.Start)).Children(func() {
			back()
			mui.Show(leaving, func() { kit.Gap(k, gapXS, 0) }, func() { kit.Gap(k, gapS, 0) })
			avatar(k, name, 72)
			kit.Gap(k, gapL, 0)
			textColumn()
			kit.Gap(k, gapS, 0)
			actions()
		})
	})
}

// tagRow shows the tags that tags gives, which it follows. Tags that say the same, as those of two projects of one name,
// are each shown: they are told apart by their turn among the others like them.
func tagRow(k kit.Ctx, tags func() []kit.TagSpec) {
	type turn struct {
		tag kit.TagSpec
		n   int
	}
	turns := func() []turn {
		list := tags()
		seen := map[kit.TagSpec]int{}
		keyed := make([]turn, len(list))
		for i, tag := range list {
			keyed[i] = turn{tag, seen[tag]}
			seen[tag]++
		}
		return keyed
	}
	mui.For(turns, func(t turn) turn { return t }, func(t turn) { kit.Tag(k, t.tag) })
}

// titleWithTags is the title of an item with its tags after it, in the colour of the content of the item, which follow
// what title and tags give.
func titleWithTags(k kit.Ctx, title func() string, style kit.TextStyle, foreground func() kit.Color, tags func() []kit.TagSpec) {
	mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.GapY(gapXS), s.Align(s.Center)).Children(func() {
		kit.Label(k, title, style, foreground, kit.Breakable())
		tagRow(k, tags)
	})
}

func (a *App) confirmRemovePlugin(d *detailState) {
	sdk := a.sdkOf(d)
	a.confirm("remove-plugin", confirmation{
		Title:        a.says("sdkRemoveTitle", "name", sdk.Name),
		Body:         a.usedBy(a.says("sdkRemoveBody", "count", len(sdk.Versions)), a.projectsUsing(d.model, sdk.Name, "")),
		ConfirmLabel: a.says("sdkRemoveConfirm"), Icon: "removePlugin", Destructive: true,
		OnConfirm: func() {
			if a.queueIn(d.model)(d.model.Cli.RemovePlugin(sdk.Name)) {
				a.showSdk("")
			}
		},
	})
}

// itemWraps tells whether the buttons at the end of the items of the details
// move under their text. A binding follows it.
func (a *App) itemWraps() bool { return a.detailWidth()-2*gapXL < a.wrapItemWidth() }

// installedVersionRow is an installed version, with the buttons that use it,
// copy its path, reinstall it, name an alias for it and uninstall it.
//
// stamped tells whether a mark that the row gets is stamped on: it is for a change that the page shows after it has arrived, and not
// for the marks that the rows come with.
func (a *App) installedVersionRow(k kit.Ctx, d *detailState, version string, position func() kit.Position, stamped func() bool) mui.Element {
	cs := k.Colors()
	name := d.name
	model := d.model
	current := func() bool { sdk := a.sdkOf(d); return sdk.HasCurrent && sdk.Current == version }
	// without is whether the row has been without the mark: the mark is stamped on where the version becomes the one in use while the row is
	// there, and not where the row is made with it, as one that the list makes as it is scrolled to is.
	without := false
	busy := func() bool { return a.activeTask(model.ID(), "", name, version) != nil }
	// The button that uses the version fills across as it is pressed, and the row shows the work after that.
	wipe := pages.NewWipe(k)
	useGlobally := func() {
		wipe.Play()
		a.queueIn(model)(model.Cli.Use(name, version, core.UseScopeGlobal, ""))
	}
	marks := func() core.VersionMarks { return a.sdkOf(d).Marks[version] }
	tags := func() []kit.TagSpec {
		var tags []kit.TagSpec
		for _, project := range a.projectsUsing(model, name, version) {
			tags = append(tags, kit.TagSpec{Label: a.T("versionInProject", "name", project), Icon: "projects"})
		}
		mark := marks()
		if mark.LinkedTo != "" {
			tags = append(tags, kit.TagSpec{Label: a.T("versionLinked"), Icon: "link"})
		}
		if mark.CopyOf != "" {
			tags = append(tags, kit.TagSpec{Label: a.T("versionCopyOf", "version", mark.CopyOf), Icon: "copy"})
		}
		aliases := slices.Clone(mark.Aliases)
		if values := d.view.Get().Aliases; values.Has {
			for _, alias := range values.Value {
				if alias.Sdk == name && (alias.Target == name+"@"+version || alias.Target == version) &&
					!slices.Contains(aliases, alias.Alias) {
					aliases = append(aliases, alias.Alias)
				}
			}
		}
		for _, alias := range aliases {
			tags = append(tags, kit.TagSpec{Label: "@" + alias})
		}
		return append(tags, a.findingTags(model, name, version)...)
	}
	menu := func() []kit.MenuItem {
		var menu []kit.MenuItem
		inUse := current()
		readOnly := a.readOnly(model)
		if inUse && !readOnly {
			menu = append(menu,
				kit.MenuItem{Label: a.T("versionUseInProject"), Icon: "projectScope", OnClick: func() { a.askProjectDirectory(name, version) }},
				kit.MenuItem{Label: a.T("versionUnuse"), Icon: "unsetGlobal", OnClick: func() {
					command, err := model.Cli.Unuse(name, core.UseScopeGlobal, "")
					a.runUndoably(model, command, err, a.T("versionUnused", "name", name), version, a.T("undoItemGlobal", "name", name), globalVersion(model, name))
				}},
			)
		}
		menu = append(menu, a.findingMenu(model, name, version)...)
		menu = append(menu, kit.MenuItem{Label: a.T("versionCopyPath"), Icon: "copy", OnClick: func() { a.copyInstallPath(model, name, version) }})
		menu = append(menu, kit.MenuItem{Label: a.T("versionCopyExec"), Icon: "terminal", OnClick: func() { a.copyExecCommand(model, name, version) }})
		if model.Local() {
			menu = append(menu, kit.MenuItem{Label: a.T("versionOpenTerminal"), Icon: "terminal", OnClick: func() { a.openTerminal(model, name, version) }})
		}
		// Where the plugin says where the headers and the libraries of a version are, each is copied.
		if a.reportsDirectories(d) {
			menu = append(menu,
				kit.MenuItem{Label: a.T("versionCopyInclude"), Icon: "includeFolder", OnClick: func() {
					a.copyDirectory(model, name, version, func(found state.VersionDirectories) string { return found.Include })
				}},
				kit.MenuItem{Label: a.T("versionCopyLib"), Icon: "libFolder", OnClick: func() {
					a.copyDirectory(model, name, version, func(found state.VersionDirectories) string { return found.Lib })
				}},
			)
		}
		// vfox copies no linked version: what it points to is not vfox's. A copy of a copy is another copy of its source.
		if mark := marks(); mark.LinkedTo == "" && !readOnly {
			source := cmp.Or(mark.CopyOf, version)
			menu = append(menu, kit.MenuItem{Label: a.T("versionInstallCopy"), Icon: "copyVersion", OnClick: func() { a.askInstallCopy(d, source) }})
		}
		// vfox replaces no linked version: what it points to is not vfox's.
		if marks().LinkedTo == "" && !readOnly {
			menu = append(menu, kit.MenuItem{Label: a.T("versionReinstall"), Icon: "reinstall", OnClick: func() {
				a.confirm("reinstall", confirmation{
					Icon: "reinstall", Title: a.says("findingReinstallTitle", "name", name+"@"+version), Body: a.says("findingReinstallBody"),
					ConfirmLabel: a.says("versionReinstall"), Destructive: true,
					OnConfirm: func() {
						command, err := model.Cli.InstallWithOptions(name, version, vfox.InstallOptions{Reinstall: true})
						a.runIn(model, command, err)
					},
				})
			}})
		}
		if readOnly {
			return menu
		}
		return append(menu,
			kit.MenuItem{Label: a.T("aliasSet"), Icon: "alias", OnClick: func() { a.askAliasSetFor(d, version) }},
			kit.MenuItem{Label: a.T("versionUninstall"), Icon: "uninstall", Danger: true, OnClick: func() { a.confirmUninstall(d, version, inUse) }},
		)
	}
	trailing := func() {
		mui.Show(func() bool { return busy() && !wipe.Holding() }, func() {
			kit.LoadingIndicator(k, func() kit.LoadingSpec {
				return kit.LoadingSpec{ID: "busy", Size: 40, Label: a.T("taskStatusRunning")}
			})
		}, func() {
			mui.Row().Style(s.Gap(gapXS)).Children(func() {
				mui.Show(func() bool { return !current() }, func() {
					wipe.Over(func() {
						kit.SplitButton(k, func() kit.SplitButtonSpec {
							return kit.SplitButtonSpec{
								ID: "use", Label: a.T("versionUse"), Icon: "check", MenuTooltip: a.T("versionUseOptions"), OnClick: useGlobally,
								Disabled: a.readOnly(model),
								Items: []kit.MenuItem{
									{Label: a.T("versionUseGlobally"), Icon: "globalScope", OnClick: useGlobally},
									{Label: a.T("versionUseInProject"), Icon: "projectScope", OnClick: func() { a.askProjectDirectory(name, version) }},
								},
							}
						})
					}, cs.Primary, cs.OnPrimary, "check")
				})
				kit.IconButton(k, func() kit.IconButtonSpec {
					return kit.IconButtonSpec{
						ID: "more", Icon: "more", Tooltip: a.T("versionMoreActions", "version", version), Menu: menu(), MenuAlignEnd: true,
					}
				})
			})
		})
	}
	return kit.ListItem(k, func() kit.ListItemSpec {
		inUse := current()
		subtitle := ""
		if view := d.view.Get(); view.HasProfile {
			if parts, ok := view.Profile.Describe(version); ok {
				subtitle = a.partsLine(parts)
			}
		}
		if linked := marks().LinkedTo; linked != "" {
			if subtitle != "" {
				subtitle += " · "
			}
			subtitle += linked
		}
		titleStyle := kit.Type(kit.BodyLarge)
		if inUse {
			titleStyle = kit.Emph(kit.BodyLarge)
		}
		said := version
		if inUse {
			said += ", " + a.T("versionGlobal")
		}
		for _, tag := range tags() {
			said += ", " + tag.Label
		}
		return kit.ListItemSpec{
			ID: "iv:" + version, Title: version, Name: said, Subtitle: subtitle, Position: position(), Trailing: trailing,
			// The menu alone stays beside the version; the buttons that use it go under it where there is no room beside.
			Wrap: a.itemWraps() && !inUse && !busy(),
			// The version in use alone has a mark: the same on every other row would
			// say nothing of them.
			Leading: func(func() kit.Color) {
				mui.Show(current, func() {
					// The mark is the global version, as its tip says: no tag repeats it in words. It is stamped on where the version
					// becomes the one in use, and is there at once where the row is made with it.
					mark := func() {
						kit.Tip(k, kit.Icon(k, "current", 24, cs.Primary, 1), func() string { return a.T("versionGlobal") })
					}
					if without && stamped() {
						pages.Stamp(k, mark)
					} else {
						mark()
					}
				}, func() {
					without = true
					mui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true))
				})
			},
			TitleWidget: func(foreground func() kit.Color) {
				titleWithTags(k, func() string { return version }, titleStyle, foreground, tags)
			},
		}
	})
}

// availableVersionRow is a version that can be installed, which version gives as it changes; the row says the distribution
// that it is of, for a search that lists several.
func (a *App) availableVersionRow(k kit.Ctx, d *detailState, version func() core.AvailableVersion, position func() kit.Position) mui.Element {
	name, model := d.name, d.model
	first := mui.Untrack(version)
	task := func() *taskView {
		v := version().Version
		if task := a.activeTask(model.ID(), vfox.OperationInstall, name, v); task != nil {
			return task
		}
		return a.activeTask(model.ID(), vfox.OperationInstallUse, name, v)
	}
	installed := func() bool { return a.installedSet(d)[version().Version] }
	source := func() string {
		view := d.view.Get()
		if !a.searchesEverything(d) || !view.HasProfile {
			return ""
		}
		if parts, ok := view.Profile.Describe(version().Version); ok {
			return a.text(parts.Source)
		}
		return ""
	}
	type state int
	const (
		installable state = iota
		installing
		present
	)
	trailing := func() {
		// The work ends before the list of what is installed is read again, which is a moment in which the buttons that install are
		// back: the check is stamped on where it comes soon after the progress went, and not where the version was always there.
		before, worked := state(-1), time.Time{}
		mui.DynamicOn(func() state {
			switch {
			case task() != nil:
				return installing
			case installed():
				return present
			}
			return installable
		}, func(now state) {
			if before == installing && now != installing {
				worked = mui.Current().Now()
			}
			before = now
			switch now {
			case installing:
				// The buttons give way to the progress, which comes in from the end.
				pages.Slide(k, 1, 0, func() {
					a.installProgress(k, func() taskView {
						if t := task(); t != nil {
							return *t
						}
						return taskView{}
					})
				})
			case present:
				// The progress ends in the check, which is stamped where the progress was: the version that was installed as the row
				// shows it, and not one that is listed as installed.
				installed := func() {
					mui.Row().Style(s.Gap(gapXS), s.Align(s.Center)).Children(func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "installed", Kind: kit.TextButton, Icon: "check", Label: a.T("versionInstalled"), Disabled: true}
						})
						// What is installed is installed again as a copy, unless it links to what vfox does not own.
						mui.Show(func() bool { return !a.readOnly(model) && a.sdkOf(d).Marks[version().Version].LinkedTo == "" }, func() {
							kit.IconButton(k, func() kit.IconButtonSpec {
								return kit.IconButtonSpec{
									ID: "copy-version", Icon: "copyVersion", Tooltip: a.T("versionInstallCopy"),
									Name:    a.T("copyTitle", "name", name, "version", version().Version),
									OnClick: func() { a.askInstallCopy(d, version().Version) },
								}
							})
						})
					})
				}
				// Only a row that was just worked on is stamped. The others keep the row of the buttons as it always was, in the room that
				// the list item gives it: a wrapper around it is a row of its own, which does not give way where the text is wide, and the
				// copy was drawn 6 dp beyond the padding of its row in the narrowest window at the largest text.
				if !worked.IsZero() && mui.Current().Now().Sub(worked) < pages.CheckWindow {
					pages.Stamp(k, installed)
				} else {
					installed()
				}
			default:
				installAndUse := func() {
					command, err := model.Cli.InstallWithOptions(name, version().Version, vfox.InstallOptions{Use: true})
					if err != nil {
						a.notifyOf(model, a.describeError(err))
						return
					}
					a.runIn(model, command, nil)
				}
				// Two icon buttons: the installation, and the menu with the one that uses the version once it is installed.
				mui.Row().Style(s.Gap(gapXS), s.Align(s.Center)).Children(func() {
					// Every version has the buttons: the name says which version each installs.
					kit.IconButton(k, func() kit.IconButtonSpec {
						tooltip := a.T("versionInstall")
						return kit.IconButtonSpec{
							ID: "install", Icon: "install", Tooltip: tooltip, Name: tooltip + " " + name + " " + version().Version,
							Disabled: a.readOnly(model),
							OnClick:  func() { a.queueIn(model)(model.Cli.Install(name, version().Version)) },
						}
					})
					kit.IconButton(k, func() kit.IconButtonSpec {
						tooltip := a.T("versionInstallOptions")
						return kit.IconButtonSpec{
							ID: "install-options", Icon: "more", Tooltip: tooltip, Name: tooltip + " " + name + " " + version().Version,
							Disabled:     a.readOnly(model),
							Menu:         []kit.MenuItem{{Label: a.T("versionInstallUse"), Icon: "check", OnClick: installAndUse}},
							MenuAlignEnd: true,
						}
					})
				})
			}
		})
	}
	return kit.ListItem(k, func() kit.ListItemSpec {
		now := version()
		additions := make([]string, len(now.Additions))
		for i, addition := range now.Additions {
			additions[i] = addition.String()
		}
		return kit.ListItemSpec{
			ID: availableKey(first), Position: position(), Wrap: a.itemWraps(), Padding: []float32{gapS, gapL}, Trailing: trailing,
			// What a version adds, as the checksum or the npm version, is there for those who look: under the pointer or the keyboard.
			Name: now.Version, Tip: strings.Join(additions, " · "),
			TitleWidget: func(foreground func() kit.Color) {
				titleWithTags(k, func() string { return version().Version }, kit.Type(kit.BodyLarge), foreground, func() []kit.TagSpec {
					var tags []kit.TagSpec
					if from := source(); from != "" {
						tags = append(tags, kit.TagSpec{Label: from})
					}
					if v := version(); v.HasNote {
						tags = append(tags, kit.TagSpec{Label: v.Note, Emphasized: true})
					}
					// A version that projects miss says which needs it.
					for _, project := range a.projectsMissing(model, name, version().Version) {
						tags = append(tags, kit.TagSpec{Label: a.T("versionNeededBy", "project", project), Icon: "projects"})
					}
					return tags
				})
			},
		}
	})
}

// installProgress shows how far an installation has come, with a button that
// cancels it, as the rows of the tools of a project and the phone show it
// (pages.TaskProgress). It follows the task.
func (a *App) installProgress(k kit.Ctx, task func() taskView) {
	pages.TaskProgress(k, a.T, func() pages.TaskInfo { return a.taskInfo(task()) }, func() {
		if t := task(); t.Task != nil {
			a.workspace.Tasks.Cancel(t.Task)
		}
	})
}

func (a *App) confirmUninstall(d *detailState, version string, current bool) {
	name, model := d.name, d.model
	body := a.says("versionUninstallBody")
	if current {
		body = a.says("versionUninstallCurrentBody")
	}
	a.confirm("uninstall", confirmation{
		Title:        a.says("versionUninstallTitle", "name", name, "version", version),
		Body:         a.usedBy(body, a.projectsUsing(model, name, version)),
		ConfirmLabel: a.says("versionUninstall"), Icon: "uninstall", Destructive: true,
		OnConfirm: func() { a.queueIn(model)(model.Cli.Uninstall(name, version)) },
	})
}

// copyInstallPath puts the directory a version is installed in on the clipboard.
func (a *App) copyInstallPath(model *state.EnvModel, name, version string) {
	cli := model.Cli
	go func() {
		path, found, err := cli.InstallPath(name, version)
		a.post(func() {
			switch {
			case err != nil:
				a.notifyOf(model, a.describeError(err))
			case found:
				a.copy(path)
				a.notify(a.T("actionCopied"))
			default:
				// vfox knows no such version any more, as one that was uninstalled elsewhere: the list is read again.
				a.notifyOf(model, a.T("versionPathGone", "version", name+"@"+version))
				model.Installed.Load()
			}
		})
	}()
}

// reportsDirectories reports whether the plugin says where the headers and the libraries of its versions are
// (state.SdkDetailController.ReportsDirectories), which a binding follows.
func (a *App) reportsDirectories(d *detailState) bool {
	files := d.view.Get().Files
	return files.Has && files.Value.Paths == profile.CapabilityPresent
}

// copyDirectory copies one of the directories that the plugin reports for a version, which pick takes of them, and says
// so, or why it cannot: the plugin reports none, or vfox did not answer.
func (a *App) copyDirectory(model *state.EnvModel, name, version string, pick func(state.VersionDirectories) string) {
	go func() {
		directories, err := model.SdkDirectories(context.Background(), name, version)
		a.post(func() {
			switch {
			case err != nil:
				a.notifyOf(model, a.describeError(err))
			case pick(directories) == "":
				a.notifyOf(model, a.T("versionNoDirectory"))
			default:
				a.copy(pick(directories))
				a.notify(a.T("actionCopied"))
			}
		})
	}()
}

// isDirectory reports whether path is an existing directory.
func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
