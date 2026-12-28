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
	"context"
	"maps"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pageStates is what the pages remember while the user moves between them: signals of the window, which the pages
// follow and their handlers write, and where the lists are scrolled to.
type pageStates struct {
	// projectsQuery is what the search of the projects holds, and readyOpen whether the list of the projects shows those that
	// miss nothing.
	projectsQuery *mui.Signal[string]
	readyOpen     *mui.Signal[bool]
	sdksQuery     *mui.Signal[string]
	sdksList      *mui.ScrollState
	detail        *detailState

	pluginsRequested bool
	pluginsQuery     *mui.Signal[string]
	// planPicked are the plugins that the registry has picked for the plan, by name, separated by spaces.
	planPicked    *mui.Signal[string]
	pluginsFilter *mui.Signal[string]
	pluginsList   *mui.ScrollState

	tasksList *mui.ScrollState
	// openTasks says of each task whether its output shows: the row of a task is made anew as the list scrolls to it.
	openTasks map[int]*mui.Signal[bool]

	// noticesList is where the list of the page of the notices is scrolled to, and resolvedOpen whether that page lists the
	// notices that do not need attention any more, which are folded away under their header while there are others.
	noticesList  *mui.ScrollState
	resolvedOpen *mui.Signal[bool]
	// ignoredOpen says whether the findings that the person ignores are listed.
	ignoredOpen *mui.Signal[bool]
	// chosen are the values of switches and lists of the configuration of vfox that are being saved, by environment and
	// key (see chosenKey), which their controls show meanwhile.
	chosen *mui.Store[map[string]string]
	// installShown is the environment whose installation of vfox a dialog shows, empty for none.
	installShown string
	// advancedOpen says whether the rarely changed settings of vfox are listed.
	advancedOpen *mui.Signal[bool]
	// overviewScroll is where the overview is scrolled to.
	overviewScroll *mui.ScrollState
	// listSearch and detailSearch are the fields that search the page on show, and searchWanted says that the next of them
	// that is made takes the keyboard (App.focusSearch).
	listSearch, detailSearch mui.Element
	searchWanted             bool
	// storage is where vfox installs the versions of the environment that the settings show.
	storage *mui.Signal[storageState]

	// sshDetails is the SSH host whose page shows what ssh said, if one does.
	sshDetails *mui.Signal[string]

	// openShell is the shell whose activation the overview shows, if one is open.
	openShell *mui.Signal[string]
	// moreShells is whether the overview shows the shells that the environment
	// lacks, which are folded away at first.
	moreShells *mui.Signal[bool]
	// allNotices is whether the overview lists every notice that is new, not only the first ones.
	allNotices *mui.Signal[bool]
	// markButtons are the buttons that the pages of the notices have that mark one, by the ID of the notice: the keyboard focus
	// goes to the one of the next notice as the one that was pressed leaves its list, and markFallback is the element of the
	// page where it goes when the list is empty then (the button of the header of the section of the overview that opens the
	// page of all of them, the button back of that page). They are the main thread's.
	markButtons  map[string]mui.Element
	markFallback mui.Element
	// opens are the buttons of the page that open a dialog that the palette opens too, by their keys, and wanted the
	// dialog that waits for its button (openOn). They are the main thread's.
	opens  map[string]mui.Element
	wanted *opening

	// undoing is how many undos of each environment, by its ID, are reading what is there (see undoInBackground): the message
	// that says so of an environment stays while one of it is. It is the main thread's.
	undoing map[string]int

	// systemSelected are the SDKs of the system that are selected, by their key.
	systemSelected *mui.Signal[map[string]bool]
	// systemSource is the source whose installs the page of the SDKs of the system
	// shows, empty for all, and systemAllSources whether its filter shows every
	// source.
	systemSource     *mui.Signal[string]
	systemAllSources *mui.Signal[bool]

	configFields map[string]*configField
	// environmentReady says that environmentText, the text of the field of the environment variables, was filled,
	// environmentStored are the variables that were stored when it was brought up to date last, and environmentError why the
	// last ones could not be saved.
	environmentReady  bool
	environmentStored map[string]string
	environmentText   *mui.Signal[string]
	environmentError  *mui.Signal[string]

	// portText is the text of the field of the port, which portReady says was filled with the port of the settings, which
	// was portSeen.
	portReady bool
	portSeen  int
	portText  *mui.Signal[string]
	// publicAddressText is the text of the field of the public address, which publicAddressReady says was filled with the
	// address of the settings, publicAddressSeen.
	publicAddressReady bool
	publicAddressSeen  string
	publicAddressText  *mui.Signal[string]
	// publishing says that the tunnel program is being downloaded or the
	// tunnel started.
	publishing *mui.Signal[bool]
	// pairing is the link and the code that the dialog of the pairing shows.
	pairing *mui.Signal[*pairingState]

	// updateMirrorText is the text of the field of the mirror of the updates, which updateMirrorReady says was filled with
	// the mirror of the settings, updateMirrorSeen; updateMirrorRefused is set while the field holds what is no address of a
	// mirror, which is not saved; update is where the check of the updates stands.
	updateMirrorReady bool
	updateMirrorSeen  string
	updateMirrorText  *mui.Signal[string]
	// editorText is the text of the field of the editor command, which editorReady says was filled with the command of the
	// settings, editorSeen.
	editorReady         bool
	editorSeen          string
	editorText          *mui.Signal[string]
	updateMirrorRefused *mui.Signal[bool]
	update              *mui.Signal[updateState]

	licenses []string
}

// updateState is where the check for a new release of the application stands.
type updateState struct {
	checking, checked bool
	err               string
	release           update.Release
	hasRelease        bool
	downloading       bool
	progress          float64
	path              string
	// cancel ends the download that runs, which says nothing then.
	cancel context.CancelFunc
}

// newPageStates is what the pages of a window that opens remember: nothing yet.
func newPageStates() pageStates {
	return pageStates{
		sdksQuery: mui.NewSignal(""), sdksList: mui.NewScrollState(),
		projectsQuery: mui.NewSignal(""), readyOpen: mui.NewSignal(false),
		pluginsQuery: mui.NewSignal(""), planPicked: mui.NewSignal(""), pluginsFilter: mui.NewSignal(""), pluginsList: mui.NewScrollState(),
		tasksList: mui.NewScrollState(), openTasks: map[int]*mui.Signal[bool]{}, sshDetails: mui.NewSignal(""),
		noticesList: mui.NewScrollState(), resolvedOpen: mui.NewSignal(false), ignoredOpen: mui.NewSignal(false),
		storage: mui.NewSignalFunc(storageState{}, nil), overviewScroll: mui.NewScrollState(), chosen: mui.NewStore(map[string]string{}),
		advancedOpen: mui.NewSignal(false),
		markButtons:  map[string]mui.Element{}, opens: map[string]mui.Element{}, undoing: map[string]int{},
		openShell: mui.NewSignal(""), moreShells: mui.NewSignal(false), allNotices: mui.NewSignal(false),
		systemSelected: mui.NewSignalFunc[map[string]bool](nil, maps.Equal), systemSource: mui.NewSignal(""),
		systemAllSources: mui.NewSignal(false),
		environmentText:  mui.NewSignal(""), environmentError: mui.NewSignal(""),
		portText: mui.NewSignal(""), publicAddressText: mui.NewSignal(""), publishing: mui.NewSignal(false),
		pairing: mui.NewSignal[*pairingState](nil), updateMirrorText: mui.NewSignal(""), editorText: mui.NewSignal(""), updateMirrorRefused: mui.NewSignal(false),
		update: mui.NewSignalFunc(updateState{progress: -1}, nil),
	}
}

// resetEnvironmentPages forgets what the pages remember of the environment that
// they showed: another one has other plugins, configuration and shells.
func (a *App) resetEnvironmentPages() {
	if a.pages.detail != nil {
		a.pages.detail.dispose()
		a.pages.detail = nil
	}
	p := &a.pages
	p.sdksQuery.Set("")
	p.projectsQuery.Set("")
	p.readyOpen.Set(false)
	p.sdksList = mui.NewScrollState()
	a.shell.selectedProject.Set("")
	p.pluginsRequested = false
	p.pluginsQuery.Set("")
	p.planPicked.Set("")
	p.pluginsFilter.Set("")
	p.pluginsList = mui.NewScrollState()
	p.openShell.Set("")
	p.moreShells.Set(false)
	// The notices are those of the environment: the other has its own, which it lists from the top.
	p.allNotices.Set(false)
	p.resolvedOpen.Set(false)
	p.ignoredOpen.Set(false)
	p.storage.Set(storageState{})
	p.chosen.Update(func(chosen *map[string]string) { clear(*chosen) })
	p.noticesList = mui.NewScrollState()
	p.overviewScroll = mui.NewScrollState()
	p.systemSelected.Set(nil)
	p.systemSource.Set("")
	p.systemAllSources.Set(false)
	p.sshDetails.Set("")
	p.configFields = nil
	p.environmentReady, p.environmentStored = false, nil
	p.environmentText.Set("")
	p.environmentError.Set("")
}

// licenseChunk is how many lines of the licenses are one item of the list that
// shows them.
const licenseChunk = 40

// licensesWidth is the widest that the dialog of the licenses gets, in dp, which their lines are wider than.
const licensesWidth = 760

// showLicenses opens the licenses of everything the application is built from.
func (a *App) showLicenses() {
	if a.pages.licenses == nil {
		content, err := assets.Files.ReadFile("licenses.txt")
		if err != nil {
			a.notify(a.describeError(err))
			return
		}
		lines := strings.Split(strings.ReplaceAll(string(content), "\r", ""), "\n")
		for start := 0; start < len(lines); start += licenseChunk {
			end := min(start+licenseChunk, len(lines))
			a.pages.licenses = append(a.pages.licenses, strings.Join(lines[start:end], "\n"))
		}
	}
	chunks := make([]int, len(a.pages.licenses))
	for i := range chunks {
		chunks[i] = i
	}
	texts := a.pages.licenses
	a.env.ShowDialog("licenses", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		style := kit.Type(kit.BodySmall)
		return kit.DialogSpec{
			TitleFunc: a.says("aboutLicenses"), MaxWidth: licensesWidth, Tall: true,
			Content: func() {
				// The lines of the licenses are wider than the dialog can be, which is as wide as it can be, as it was with mygo
				// 0.11: a List of mygo 1.0 gives the dialog no width of its own, which left it at its least.
				var width listWidth
				width.sized(mui.List(chunks, func(i int) int { return i }, func(i int, _ mui.ListRow) {
					width.wide(func() {
						kit.Label(k, texts[i], style, cs.OnSurfaceVariant, kit.Selectable(), kit.Monospace())
					})
				}).Style(s.Grow(1), s.Width(func() float32 { return kit.DialogContentWidth(k, licensesWidth) })))
			},
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: a.T("actionClose"), OnClick: closeDialog}
				})
			}},
		}
	})
}
