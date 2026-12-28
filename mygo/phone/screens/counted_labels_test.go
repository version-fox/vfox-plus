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

// The number in the label of a button, or of a tab, of the phone rolls as it changes while the page is watched, as the number of a line of a
// list does (docs/en/dev/design-system.md#the-primitives-of-motion): the kit's buttons and the segments of its groups take the number of their
// label (ButtonSpec.Count, Segment.Count). The control is named, and found by the people and the scenarios that use the phone, by the whole
// label, whatever the number does; a label that says no number is a plain text; and where the system asks for less motion the new number is in
// its place in the frame that it changes in. The tests drive each control as the person does, or as the computer does, in the two languages.

import (
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// countedShape is how the census holds the label that says a number that rolls (kit.Node.Counted).
type countedShape int

const (
	// countedText is a label that is one text, whole, with a counter in it: the label of a button or of a chip, the title of an item of a list and
	// the title of a group. The text is the label, as the text of a plain label is, and its Counted is the number that the counter shows.
	countedText countedShape = iota
	// countedPieces is a label of pieces, the words before the number, the number and the words after it, each a text of its own, none of which
	// has a counter inside it: the label of a segment of a group, and a line that kit.Counted makes.
	countedPieces
)

// countedPlace is where a frame draws the label of a case, and what the label is found by.
type countedPlace int

const (
	// inAControl is a button, a chip or a segment: the control is named by the whole label, and the texts drawn inside it are the label.
	inAControl countedPlace = iota
	// asTheTitleOfAnItem is the title of an item of a list: the item is named by the whole title, and the title is the one text inside it that
	// says it.
	asTheTitleOfAnItem
	// asAHeading is the title of a group: the one text that is marked as a heading and says the whole title.
	asAHeading
	// asALine is a line of the page or of a row, which no control or item is named by alone: the texts that follow one another and say it.
	asALine
)

// countedCase is a control of the phone whose label says a number that changes while the page that has it is watched.
type countedCase struct {
	name string
	// shape is how the census holds the label; the zero value is one text with its number (countedText).
	shape countedShape
	// place is where the label is drawn; the zero value is a control (inAControl).
	place countedPlace
	// say is the whole label of the control that says n, in the language of the screens.
	say func(n int) string
	// from and to are the numbers that the control says before and after the change that the case makes.
	from, to int
	// open shows the control, saying from, as the person finds it, in a window of the size, the text scale and the language of window,
	// where reduced has the system ask for less motion, and returns change, which brings the number to to as it changes on the computer or
	// in the phone. It runs on the goroutine of the test.
	open func(t *testing.T, window phoneWindow, reduced bool) (root *Root, tt *ui.Tester, change func())
	// none, where it is not nil, brings the number to the state in which the label says no number, and returns the label that it says.
	none func(root *Root, tt *ui.Tester) string
	// pressed says that the change is a press of a finger, which draws the layer that any press draws (kit.paintPress), as the roll does not.
	pressed bool
}

// countedWindow is the tester of a phone, in the language and the size of window, whose system asks for less motion where reduced says so.
func countedWindow(t *testing.T, root *Root, window phoneWindow, reduced bool) *ui.Tester {
	t.Helper()
	i18n.SetLanguage(window.language)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	return newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
		ReduceMotion: reduced, Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: reduced}, Dark: window.dark,
	})
}

// countedCases are the controls of the phone that roll the number of their label.
func countedCases() []countedCase {
	return []countedCase{
		{
			name: "the button of the plan", from: 2, to: 3,
			say: func(n int) string { return i18n.Text("planOpenPicked", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				f := availNewComputer(t)
				f.inventory = pluginRegistry()
				root := availRoot(t, f)
				tt := countedWindow(t, root, window, reduced)
				pluginOpenPage(t, root, tt)
				root.planPicked.Set("rust zig")
				return root, tt, func() { root.planPicked.Set("rust zig go") }
			},
			none: func(root *Root, tt *ui.Tester) string {
				root.planPicked.Set("")
				return i18n.Text("planOpen")
			},
		},
		{
			name: "the button that installs what a project misses", from: 2, to: 1,
			say: func(n int) string { return i18n.Text("projectsInstallMissing", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fake := projectFake(t)
				root := sdkRoot(t, fake)
				root.App().SelectTab(app.TabProjects)
				tt := countedWindow(t, root, window, reduced)
				projectOpen(t, root, tt, "/home/me/app")
				// The tool of golang is installed on the computer, and the phone reads the projects again.
				return root, tt, func() {
					fake.mu.Lock()
					fake.Projects.Projects[0].Tools[1].Current = "1.28.1"
					fake.mu.Unlock()
					root.service.RefreshProjects()
				}
			},
		},
		{
			// A segment of a group is made of pieces, and keeps them: the number is a text of its own (Segment.Count).
			name: "the tab of the versions of a plugin", from: 2, to: 3, shape: countedPieces,
			say: func(n int) string { return i18n.Text("sdkTabVersions", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fake := sdkDetailFake(t)
				root := sdkRoot(t, fake)
				tt := countedWindow(t, root, window, reduced)
				root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
				// A version of go is installed on the computer, and the phone reads the plugins again.
				return root, tt, func() {
					fake.mu.Lock()
					fake.Inventory.Installed.Value[0].Versions = append(fake.Inventory.Installed.Value[0].Versions, "1.23.0")
					fake.mu.Unlock()
					root.service.Refresh()
				}
			},
		},
		{
			// A plugin without options has no tabs to choose between, and its versions have a title in place of the tab: the title says the number that the tab says,
			// and rolls it as the tab does (kit.TitleCount). The plugin java of the fake has no profile, and so no options.
			name: "the heading of the versions of a plugin that has no options", from: 2, to: 3, place: asAHeading,
			say: func(n int) string { return i18n.Text("sdkTabVersions", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fake := sdkDetailFake(t)
				fake.Inventory.Installed.Value[1].Versions = []string{"21.0.1", "17.0.2"}
				root := sdkRoot(t, fake)
				tt := countedWindow(t, root, window, reduced)
				root.App().Push(app.Page{Kind: app.PageSDK, Name: "java"})
				// A version of java is installed on the computer, and the phone reads the plugins again.
				return root, tt, func() {
					fake.mu.Lock()
					fake.Inventory.Installed.Value[1].Versions = append(fake.Inventory.Installed.Value[1].Versions, "11.0.2")
					fake.mu.Unlock()
					root.service.Refresh()
				}
			},
		},
		{
			name: "the button that links every SDK that the computer found", from: 2, to: 3,
			say: func(n int) string { return i18n.Text("phoneSystemLinkAllCounted", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := systemDesktop(t)
				root, tt := countedSystem(t, fd, window, reduced)
				// The computer finds the install of another SDK, and the phone reads the system again.
				return root, tt, func() {
					countedRescan(t, root, fd, func(system *remote.System) {
						system.Plugins[2] = remote.PluginDetection{
							Plugin: "mvn2", State: remote.DetectionDone, Found: []remote.Detected{{Version: "3.9.9", Path: "/opt/maven"}},
						}
					})
				}
			},
		},
		{
			name: "the button that links the installs that are picked", from: 1, to: 2,
			say: func(n int) string { return i18n.Text("systemLinkSelected", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := systemDesktopWith(t, outsideSystem())
				root, tt := countedSystem(t, fd, window, reduced)
				settle(tt)
				// An install is picked, as a press on its row does, and another one is picked.
				press(t, root, tt, "", rowNode22)
				return root, tt, func() { countedPress(t, root, tt, rowPyenv) }
			},
			pressed: true,
		},
		{
			// The notices that come after the first ones are not listed, so that the button stays where it is as the number rolls.
			name: "the button that lists every notice that is new", from: 7, to: 8,
			say: func(n int) string { return i18n.Text("noticesShowAll", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.doctor = reportOf(t, countedNotices(7)...)
				root, tt := countedPaired(t, fd, window, reduced)
				return root, tt, func() { fd.setReport(t, countedNotices(8)...) }
			},
		},
		{
			// A source that installed one SDK comes after those that installed more, and is folded away with the others.
			name: "the button that shows the sources that are folded away", from: 2, to: 3,
			say: func(n int) string { return i18n.Text("systemMoreSources", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := systemDesktopWith(t, outsideSystem())
				root, tt := countedSystem(t, fd, window, reduced)
				// The scan finds an install of python that asdf made, which is the eighth source.
				return root, tt, func() {
					countedRescan(t, root, fd, func(system *remote.System) { countedInstall(system, "python", "3.10.1", "asdf") })
				}
			},
		},
		{
			// The chips of the sources come in the order of how many installs each made, and the chip of nvm, which made two, is the first.
			name: "the chip of a source of the installs that the computer found", from: 2, to: 3,
			say: func(n int) string { return i18n.Text("systemSourceChip", "name", "nvm", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := systemDesktopWith(t, outsideSystem())
				root, tt := countedSystem(t, fd, window, reduced)
				// The scan finds an install of nodejs that nvm made.
				return root, tt, func() {
					countedRescan(t, root, fd, func(system *remote.System) { countedInstall(system, "nodejs", "20.18.0", "nvm") })
				}
			},
		},
		{
			// The registry knows 1,234 versions of go, and 987 of them have a note such as LTS: the number is of a thousand and more, and keeps
			// the separator of its group as it rolls down to one that has none. The kind of version that the person picks narrows the list.
			name: "the line that says how many versions the page of a plugin lists", from: 1234, to: 987, shape: countedPieces, place: asALine,
			say: func(n int) string { return i18n.Text("availableCount", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				f := availNewComputer(t)
				f.profiles["go"] = availGoProfile()
				var versions []remote.AvailableVersion
				for i := range 1234 {
					versions = append(versions, remote.AvailableVersion{Version: fmt.Sprintf("2.%d.0", i), HasNote: i < 987})
				}
				f.versions["go"] = versions
				f.inventory = availGoInventory()
				root := availRoot(t, f)
				tt := countedWindow(t, root, window, reduced)
				root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
				return root, tt, func() { countedPress(t, root, tt, i18n.Text("availableFilterTagged")) }
			},
			pressed: true,
		},
		{
			// The line of a project that misses tools says how many, in the colour of a problem, as they are installed on the computer.
			name: "the line of a project that says how many tools it misses", from: 3, to: 2, shape: countedPieces, place: asALine,
			say: func(n int) string { return i18n.Text("projectsMissing", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fake := projectFake(t)
				root := sdkRoot(t, fake)
				root.App().SelectTab(app.TabProjects)
				tt := countedWindow(t, root, window, reduced)
				// A tool of the project is installed on the computer, and the phone reads the projects again.
				return root, tt, func() {
					fake.mu.Lock()
					fake.Projects.Projects[0].Missing = 2
					fake.mu.Unlock()
					root.service.RefreshProjects()
				}
			},
		},
		{
			// A project that misses nothing says how many tools its file names, which changes as the file does.
			name: "the line of a project that says how many tools its file names", from: 4, to: 5, shape: countedPieces, place: asALine,
			say: func(n int) string { return i18n.Text("projectsTools", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fake := projectFake(t)
				fake.Projects.Projects[0].Missing = 0
				root := sdkRoot(t, fake)
				root.App().SelectTab(app.TabProjects)
				tt := countedWindow(t, root, window, reduced)
				// The file of the project names another tool, and the phone reads the projects again.
				return root, tt, func() {
					fake.mu.Lock()
					project := &fake.Projects.Projects[0]
					project.Tools = append(project.Tools, remote.ProjectTool{Sdk: "deno", Required: "2", Plugin: true})
					fake.mu.Unlock()
					root.service.RefreshProjects()
				}
			},
		},
		{
			// The page of the notices has those that are new under a title that counts them, and the computer finds another.
			name: "the title of the group of the notices that are new", from: 7, to: 8, place: asAHeading,
			say: func(n int) string { return i18n.Text("noticesGroupNew", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.doctor = reportOf(t, countedNotices(7)...)
				root, tt := countedNoticesPage(t, fd, window, reduced)
				return root, tt, func() { fd.setReport(t, countedNotices(8)...) }
			},
		},
		{
			// The notices that were read are the first group of the page while none is new, and the title of the group does not move as the
			// computer puts right one of them.
			name: "the title of the group of the notices that were read", from: 2, to: 1, place: asAHeading,
			say: func(n int) string { return i18n.Text("noticesGroupRead", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.doctor = reportOf(t, countedNotices(2)...)
				root, tt := countedNoticesPage(t, fd, window, reduced)
				pairWaitUntil(t, tt, "the notices", func() bool { return hasText(tt, i18n.Text("noticesGroupNew", "count", 2)) })
				for read := 1; read <= 2; read++ {
					countedMark(t, root)
					pairWaitUntil(t, tt, "the notice to be read", func() bool { return hasText(tt, i18n.Text("noticesGroupRead", "count", read)) })
				}
				return root, tt, func() { fd.setReport(t, countedNotices(1)...) }
			},
		},
		{
			// The group of what was put right is folded under a button while there is another, and the computer puts right a notice, and finds
			// another, at once: the group of those that are new keeps its height, and the button stays where it is as its number rolls.
			name: "the button that opens the group of the notices that are resolved", from: 1, to: 2,
			say: func(n int) string { return i18n.Text("noticesGroupResolved", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.doctor = reportOf(t, countedNotices(3)...)
				root, tt := countedNoticesPage(t, fd, window, reduced)
				pairWaitUntil(t, tt, "the notices", func() bool { return hasText(tt, i18n.Text("noticesGroupNew", "count", 3)) })
				fd.setReport(t, countedNotices(2)...)
				return root, tt, func() { fd.setReport(t, drifted("zig", "error"), drifted("cmake", "info")) }
			},
		},
		{
			// A notice that was read and that the health report no longer finds leaves the row of the overview that says that nothing is new, which
			// counts one fewer.
			name: "the title of the row that says that nothing is new while what was read still needs attention", from: 3, to: 2, place: asTheTitleOfAnItem,
			say: func(n int) string { return i18n.Text("noticesNothingNew", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.doctor = reportOf(t, censusFindings()[:3]...)
				root, tt := countedPairedAt(t, fd, window, reduced, newFakeClock())
				markAll := i18n.Text("noticesMarkAllRead")
				pairWaitUntil(t, tt, "the button that marks all as read", func() bool {
					for _, n := range nodes(root, tt) {
						if n.Name == markAll && pressable(n) && n.Enabled {
							return true
						}
					}
					return false
				})
				countedPress(t, root, tt, markAll)
				pairWaitFor(t, tt, i18n.Text("noticesNothingNew", "count", 3))
				quiet(tt) // until the snack bar that offers to undo is gone
				return root, tt, func() { fd.setReport(t, censusFindings()[:2]...) }
			},
		},
		{
			// The global settings ask for versions that are not installed, and the title of the notice of them is how many.
			name: "the title of the notice of the global versions that are not installed", from: 2, to: 3, place: asTheTitleOfAnItem,
			say: func(n int) string { return i18n.Text("noticeMissingTitle", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.inventory = countedInventory(t, 2)
				root, tt := countedNoticesPage(t, fd, window, reduced)
				// The settings ask for a version of another SDK that is not installed, and the phone reads the inventory again.
				return root, tt, func() {
					fd.mu.Lock()
					fd.inventory = countedInventory(t, 3)
					fd.mu.Unlock()
					root.Service().Refresh()
				}
			},
		},
		{
			// The computer has SDKs that other tools installed, and the title of the notice of them is how many vfox could link.
			name: "the title of the notice of the SDKs that vfox does not manage", from: 7, to: 8, place: asTheTitleOfAnItem,
			say: func(n int) string { return i18n.Text("systemOverview", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := systemDesktopWith(t, outsideSystem())
				// The notices say of the SDKs of the system once the phone has asked for them: the page of them is opened first.
				root, tt := countedPairedAt(t, fd, window, reduced, newFakeClock())
				root.App().Push(app.Page{Kind: app.PageSystem})
				pairWaitUntil(t, tt, "the SDKs of the system", func() bool {
					_, loaded := root.Service().System().Value()
					return loaded
				})
				root.App().Push(app.Page{Kind: app.PageNotices})
				return root, tt, func() {
					countedRescan(t, root, fd, func(system *remote.System) { countedInstall(system, "python", "3.10.1", "asdf") })
				}
			},
		},
		{
			// The overview lists the first two of the tasks that wait, and says how many more wait, as the title of an item.
			name: "the title of the item that says how many more tasks wait", from: 2, to: 3, place: asTheTitleOfAnItem,
			say: func(n int) string { return i18n.Text("tasksMoreQueued", "count", n) },
			open: func(t *testing.T, window phoneWindow, reduced bool) (*Root, *ui.Tester, func()) {
				fd := newPairDesktop(t)
				fd.taskList = countedTasks(t, 4)
				root, tt := countedPaired(t, fd, window, reduced)
				// Another task is queued on the computer, and the phone reads the tasks again.
				return root, tt, func() {
					fd.mu.Lock()
					fd.taskList = countedTasks(t, 5)
					fd.mu.Unlock()
					root.Service().Refresh()
				}
			},
		},
	}
}

// countedNoticesPage is the page of the notices of the computer fd, which says what the health report has found, in a window of the size and the
// language of window, on a clock that stands still.
func countedNoticesPage(t *testing.T, fd *pairDesktop, window phoneWindow, reduced bool) (*Root, *ui.Tester) {
	t.Helper()
	root, tt := countedPairedAt(t, fd, window, reduced, newFakeClock())
	root.App().Push(app.Page{Kind: app.PageNotices})
	return root, tt
}

// countedMark marks the first of the notices that are new as read, as the computer is told when a person presses the button of a notice, and says
// nothing of it in a snack bar, which a window that is at rest has closed: what the test looks at is the title of the group that it goes to.
func countedMark(t *testing.T, root *Root) {
	t.Helper()
	snapshot, _ := root.service.Notices().Value()
	fresh := snapshot.Of(notice.StateNew)
	if len(fresh) == 0 {
		t.Fatalf("no notice is new: %+v", snapshot.Notices)
	}
	root.service.MarkNoticesAt(root.service.Place(), true, []string{fresh[0].ID}, false, func([]string) {})
}

// countedInventory is what a computer answers to the inventory where the global settings ask for versions that are not installed, of missing of
// its SDKs.
func countedInventory(t *testing.T, missing int) string {
	t.Helper()
	var inventory remote.Inventory
	if err := json.Unmarshal([]byte(pairTestInventory), &inventory); err != nil {
		t.Fatal(err)
	}
	inventory.Installed.Value = nil
	for i, name := range []string{"go", "node", "java", "ruby", "zig"}[:missing] {
		inventory.Installed.Value = append(inventory.Installed.Value, remote.InstalledSdk{Name: name, Missing: fmt.Sprintf("%d.0.0", i+2)})
	}
	return systemJSON(t, inventory)
}

// countedTasks is what the computer answers to the list of its tasks where queued of them wait. None runs, as the indicator of a task that runs
// moves for as long as it does, and the window is at rest where the tasks only wait.
func countedTasks(t *testing.T, queued int) string {
	t.Helper()
	var tasks []remote.Task
	for i := range queued {
		tasks = append(tasks, tsTask(i+1, remote.OperationInstall, "nodejs", fmt.Sprintf("2%d", i), remote.TaskQueued))
	}
	body, err := json.Marshal(tasks)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// countedSystem is the page of the SDKs of the system of the computer fd, loaded, in a window of the size and the language of window.
func countedSystem(t *testing.T, fd *pairDesktop, window phoneWindow, reduced bool) (*Root, *ui.Tester) {
	t.Helper()
	root, tt := countedPaired(t, fd, window, reduced)
	root.App().Push(app.Page{Kind: app.PageSystem})
	pairWaitUntil(t, tt, "the SDKs of the system", func() bool {
		_, loaded := root.Service().System().Value()
		return loaded
	})
	return root, tt
}

// countedRescan is the computer finding something else outside vfox: edit changes what it answers for the system, and the phone reads the system
// again.
func countedRescan(t *testing.T, root *Root, fd *pairDesktop, edit func(system *remote.System)) {
	t.Helper()
	var system remote.System
	fd.mu.Lock()
	if err := json.Unmarshal([]byte(fd.system), &system); err != nil {
		fd.mu.Unlock()
		t.Fatal(err)
	}
	edit(&system)
	fd.system = systemJSON(t, system)
	fd.mu.Unlock()
	root.Service().Refresh()
}

// countedInstall adds to system an install of version of the plugin that the source made, in a folder of its own.
func countedInstall(system *remote.System, plugin, version, source string) {
	for i := range system.Outside {
		if system.Outside[i].Plugin == plugin {
			system.Outside[i].Installs = append(system.Outside[i].Installs, remote.OutsideInstall{
				Version: version, Name: version, Path: "/home/u/." + source + "/installs/" + plugin + "/" + version,
				Sources: []remote.InstallSource{{ID: source, Name: source}},
			})
		}
	}
}

// countedNotices are n notices that are new: the first of them is an error, the second a warning, and the others tell something, in the order
// in which the page lists them, so that the one that comes last is not among those that it lists first.
func countedNotices(n int) []remote.DoctorFinding {
	sdks := []string{"zig", "deno", "clang", "cmake", "dart", "dotnet", "elixir", "fortran", "gleam"}
	severities := []string{"error", "warn"}
	var findings []remote.DoctorFinding
	for i := range n {
		severity := "info"
		if i < len(severities) {
			severity = severities[i]
		}
		findings = append(findings, drifted(sdks[i], severity))
	}
	return findings
}

// countedPaired is the window of a phone that is paired with the computer fd, in the language and the size of window.
func countedPaired(t *testing.T, fd *pairDesktop, window phoneWindow, reduced bool) (*Root, *ui.Tester) {
	t.Helper()
	return countedPairedAt(t, fd, window, reduced, nil)
}

// countedPairedAt is countedPaired where the phone and the computer keep the time of clock, which stands still unless the test moves it, and the
// time of the machine where it is nil. The page of the notices says how long ago each notice came, and says it again each minute that its clock
// passes, redrawing the rows: a window of it is at rest only where that clock does not move.
func countedPairedAt(t *testing.T, fd *pairDesktop, window phoneWindow, reduced bool, clock *fakeClock) (*Root, *ui.Tester) {
	t.Helper()
	if clock != nil {
		fd.desk.clock = clock.Now
	}
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	if clock != nil {
		root.clock = clock.Now
	}
	pairStartService(t, root)
	tt := countedWindow(t, root, window, reduced)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	return root, tt
}

// countedPress presses the control named name, as a finger does, and draws the frame of the press and no more: what follows is what the
// test looks at.
func countedPress(t *testing.T, root *Root, tt *ui.Tester, name string) {
	t.Helper()
	for _, n := range nodes(root, tt) {
		// A row that is scrolled out of view is scrolled to first, as a person does (clickNode).
		if n.Name == name && pressable(n) && n.Enabled && n.El.Valid() {
			clickNode(t, tt, n)
			return
		}
	}
	t.Fatalf("no control named %q; the window shows %q", name, tt.Texts())
}

// countedShown is what a frame draws of a label that says a number.
type countedShown struct {
	// holder is what the label is found by: the control or the item that is named by it, the heading, and the first text of a line.
	holder *kit.Node
	// texts are the texts that draw the label, in the order that they are read, which is the order that the registry lists them in: the order
	// that the widgets are drawn in, and the pieces of a line follow one another in it as the line says them, wrapped or not.
	texts []*kit.Node
}

// strings are the texts of the label as the census reads them.
func (s *countedShown) strings() []string {
	out := make([]string, len(s.texts))
	for i, text := range s.texts {
		out[i] = text.Text
	}
	return out
}

// drawn says that the window shows the label: its holder and every text of it.
func (s *countedShown) drawn() bool {
	if len(s.texts) == 0 || !s.holder.Visible() {
		return false
	}
	for _, text := range s.texts {
		if !text.Visible() {
			return false
		}
	}
	return true
}

// area is where the label is drawn: the smallest rectangle that holds its texts.
func (s *countedShown) area() ui.Rect {
	area := s.texts[0].Rect
	for _, text := range s.texts[1:] {
		r := text.Rect
		x0, y0 := min(area.X, r.X), min(area.Y, r.Y)
		x1, y1 := max(area.X+area.W, r.X+r.W), max(area.Y+area.H, r.Y+r.H)
		area = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	return area
}

// insideTexts are the texts that the frame draws inside the node, in the order that the registry lists them in. The initial of the name of an
// avatar is no copy (Node.Initial): the avatar of a row that comes in passes through the box of what it comes in beside.
func insideTexts(shown []*kit.Node, holder *kit.Node) []*kit.Node {
	var texts []*kit.Node
	for _, n := range shown {
		if n.Role == kit.RoleText && !n.Initial && n.Visible() && n.Inside(holder) {
			texts = append(texts, n)
		}
	}
	return texts
}

// find is the label in the nodes of a frame, drawn or not: nil where the frame has no such label.
func (p countedPlace) find(shown []*kit.Node, label string) *countedShown {
	switch p {
	case inAControl:
		for _, n := range shown {
			if n.Role == kit.RoleButton && n.Name == label {
				return &countedShown{holder: n, texts: insideTexts(shown, n)}
			}
		}
	case asTheTitleOfAnItem:
		for _, n := range shown {
			if n.Role != kit.RoleListItem || n.Name != label {
				continue
			}
			var titles []*kit.Node
			for _, text := range insideTexts(shown, n) {
				if text.Text == label {
					titles = append(titles, text)
				}
			}
			return &countedShown{holder: n, texts: titles}
		}
	case asAHeading:
		for _, n := range shown {
			if n.Role == kit.RoleText && n.Heading && n.Text == label {
				return &countedShown{holder: n, texts: []*kit.Node{n}}
			}
		}
	case asALine:
		var texts []*kit.Node
		for _, n := range shown {
			if n.Role == kit.RoleText {
				texts = append(texts, n)
			}
		}
		for i := range texts {
			for j, said := i, ""; j < len(texts); j++ {
				said += texts[j].Text
				if said == label {
					return &countedShown{holder: texts[i], texts: texts[i : j+1]}
				}
				if !strings.HasPrefix(label, said) {
					break
				}
			}
		}
	}
	return nil
}

// countedRead draws a frame and reads the label that the frame draws, whole: nil where the frame does not draw it.
func countedRead(root *Root, tt *ui.Tester, place countedPlace, label string) *countedShown {
	if found := place.find(nodes(root, tt), label); found != nil && found.drawn() {
		return found
	}
	return nil
}

// countedWait draws frames until the window draws the label, and returns it; it fails after a few seconds. A label that the page has and the
// window does not show, as one at the end of a long page, is scrolled to, as a person does.
func countedWait(t *testing.T, root *Root, tt *ui.Tester, place countedPlace, label string) *countedShown {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		found := place.find(nodes(root, tt), label)
		if found != nil && found.drawn() {
			return found
		}
		if found != nil && !found.holder.Visible() && found.holder.El.Valid() {
			found.holder.El.ScrollIntoView(ui.ScrollIntoViewOptions{Align: mygostyle.Center})
			settle(tt)
			if shown := countedRead(root, tt, place, label); shown != nil {
				return shown
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the window does not draw %q; it shows %q", label, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// countedPicture is what the last frame drew in region, as pixels.
func countedPicture(tt *ui.Tester, region image.Rectangle) *image.RGBA {
	img := tt.Image()
	region = region.Intersect(img.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, region.Dx(), region.Dy()))
	for y := range region.Dy() {
		for x := range region.Dx() {
			out.SetRGBA(x, y, img.RGBAAt(region.Min.X+x, region.Min.Y+y))
		}
	}
	return out
}

// countedRegion is the part of the window that a label takes, and a little more at each side, where its number may grow a place.
func countedRegion(label ui.Rect, window phoneWindow) image.Rectangle {
	more := int(16 * window.scale)
	return image.Rect(int(label.X)-more, int(label.Y)-2, int(label.X+label.W)+more+1, int(label.Y+label.H)+3)
}

// grouped is the number n as the catalogues write it: its digits with a comma after each group of three, counted from the right, where it has
// a thousand or more (`1,234`), in either language. It is not the kit's, so that the number that the census tells is held to the number that
// a person reads, and not to what the kit cuts out of the label.
func grouped(n int) string {
	digits := strconv.Itoa(n)
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	return digits
}

// countedSaid fails where the census does not hold the label as the shape says: a label that is one text is the label whole, and the number
// that its counter shows is the one that the label says (Node.Counted), as the number of the label of a button, a chip, the title of an item or
// of a group is; the pieces of a label that is made of them are the label whole, cut in the words before the number, the number and the words
// after it, which a label that starts or ends with the number has fewer of, with the number as a text of its own and none of them rolling a
// number inside it.
func countedSaid(t *testing.T, what string, shape countedShape, shown *countedShown, label string, n int) {
	t.Helper()
	texts, number := shown.strings(), grouped(n)
	switch shape {
	case countedText:
		if !slices.Equal(texts, []string{label}) {
			t.Errorf("%s: the texts of the label are %q, want the label %q as one text", what, texts, label)
			return
		}
		if got := shown.texts[0].Counted; got != number {
			t.Errorf("%s: the text of %q rolls the number %q, want %q", what, label, got, number)
		}
	case countedPieces:
		if got := strings.Join(texts, ""); got != label {
			t.Errorf("%s: the pieces of the label are %q, which say %q and not the label %q", what, texts, got, label)
		}
		if !slices.Contains(texts, number) {
			t.Errorf("%s: the number %q is not a piece of its own in %q", what, number, texts)
		}
		for _, text := range shown.texts {
			if text.Counted != "" {
				t.Errorf("%s: the piece %q rolls the number %q inside it, and the number is a piece of its own", what, text.Text, text.Counted)
			}
		}
	}
}

// countedPlain fails where the census does not hold the label as the plain text that a label that says no number is: one text, the label,
// that rolls nothing.
func countedPlain(t *testing.T, what string, shown *countedShown, label string) {
	t.Helper()
	if texts := shown.strings(); !slices.Equal(texts, []string{label}) {
		t.Errorf("%s: the texts of the label are %q, want the label %q as one text", what, texts, label)
		return
	}
	if got := shown.texts[0].Counted; got != "" {
		t.Errorf("%s: the plain text %q rolls the number %q, and a text that says no number rolls none", what, label, got)
	}
}

// countedRests fails where the window asks for frames, draws any in a minute, or has made a layer since layers were counted. The page reads
// what else it shows in the background, and what comes of it moves in as it comes, so that the window is given a few seconds to be at rest.
func countedRests(t *testing.T, tt *ui.Tester, what string, layers int) {
	t.Helper()
	settle(tt)
	for deadline := time.Now().Add(5 * time.Second); (tt.Animating() || tt.FrameRequested()) && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
		settle(tt)
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("%s: the window asks for frames at rest (animating %v, frame requested %v)", what, tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(time.Minute)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made, and none may be made", what, got)
	}
}

// The number of the label of a control rolls as it changes: the label is named by the whole of it, with the number that it has, from the frame
// that it changes in, the number changes in picture over at least six frames and ends on the new one in place, and the window asks for no frame
// once it has rolled, nor makes a layer.
func TestTheNumberInTheLabelOfAControlOfThePhoneRollsAsItChanges(t *testing.T) {
	for _, c := range countedCases() {
		for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
			t.Run(c.name+"/"+string(language), func(t *testing.T) {
				window := phoneWindow{360, 780, 1, language, false}
				root, tt, change := c.open(t, window, false)
				before, after := c.say(c.from), c.say(c.to)
				countedWait(t, root, tt, c.place, before)
				settle(tt)
				countedSaid(t, "at rest", c.shape, countedWait(t, root, tt, c.place, before), before, c.from)
				layers := tt.Stats().Layers

				change()
				// The label is that of the number that it has as soon as the page has it, and the number then rolls to it.
				shown := countedWait(t, root, tt, c.place, after)
				first := shown.area()
				// What is looked at is the box that the label took, and a little more at each side, at the place where the label is.
				look := func(area ui.Rect) *image.RGBA {
					return countedPicture(tt, countedRegion(ui.Rect{X: area.X, Y: area.Y, W: first.W, H: first.H}, window))
				}
				where, last := first, look(first)
				changed := 0
				for i := range 40 {
					if shown = countedRead(root, tt, c.place, after); shown == nil {
						t.Fatalf("the window does not draw %q while its number rolls; it shows %q", after, tt.Texts())
					}
					countedSaid(t, fmt.Sprintf("frame %d of the roll", i), c.shape, shown, after, c.to)
					area := shown.area()
					picture := look(area)
					// A label that is carried off as its number changes, as one is when the rows above it give way, is no proof of a roll, which the
					// frames in which it is where it was before are.
					if area.X == where.X && area.Y == where.Y && differs(picture, last) {
						changed++
					}
					where, last = area, picture
				}
				if changed < 6 {
					t.Errorf("the number rolled over %d frames at the place where the label rests, six at the least", changed)
				}
				countedSaid(t, "after the roll", c.shape, countedWait(t, root, tt, c.place, after), after, c.to)
				if c.pressed {
					layers = tt.Stats().Layers
				}
				countedRests(t, tt, "after the roll", layers)
			})
		}
	}
}

// Where the system asks for less motion the new number is in its place in the frame that it changes in, and nothing moves.
func TestTheNumberInTheLabelOfAControlOfThePhoneIsInPlaceAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	for _, c := range countedCases() {
		for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
			t.Run(c.name+"/"+string(language), func(t *testing.T) {
				window := phoneWindow{360, 780, 1, language, false}
				root, tt, change := c.open(t, window, true)
				before, after := c.say(c.from), c.say(c.to)
				countedWait(t, root, tt, c.place, before)
				settle(tt)
				layers := tt.Stats().Layers

				change()
				shown := countedWait(t, root, tt, c.place, after)
				countedSaid(t, "in the frame that the number changes in", c.shape, shown, after, c.to)
				if tt.Animating() {
					t.Errorf("a spring is on its way where the system asks for less motion")
				}
				region := countedRegion(shown.area(), window)
				last := countedPicture(tt, region)
				for i := range 10 {
					if shown = countedRead(root, tt, c.place, after); shown == nil {
						t.Fatalf("frame %d: the window does not draw %q; it shows %q", i, after, tt.Texts())
					}
					countedSaid(t, fmt.Sprintf("frame %d", i), c.shape, shown, after, c.to)
					if picture := countedPicture(tt, region); differs(picture, last) {
						t.Errorf("frame %d: the label moved where the system asks for less motion", i)
						last = picture
					}
				}
				countedRests(t, tt, "where the system asks for less motion", layers)
			})
		}
	}
}

// A label that says no number is a text, as it was: the control has one text, which is the label, and rolls nothing, and a number that comes to
// be said is a line of its own.
func TestTheLabelOfAControlOfThePhoneThatSaysNoNumberIsAPlainText(t *testing.T) {
	for _, c := range countedCases() {
		if c.none == nil {
			continue
		}
		for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
			t.Run(c.name+"/"+string(language), func(t *testing.T) {
				window := phoneWindow{360, 780, 1, language, false}
				root, tt, change := c.open(t, window, false)
				countedWait(t, root, tt, c.place, c.say(c.from))
				layers := tt.Stats().Layers
				plain := c.none(root, tt)
				countedPlain(t, "with no number", countedWait(t, root, tt, c.place, plain), plain)
				countedRests(t, tt, "with no number", layers)

				// It says a number again: the line that has the number is made for the one that is now.
				change()
				countedSaid(t, "with a number again", c.shape, countedWait(t, root, tt, c.place, c.say(c.to)), c.say(c.to), c.to)
			})
		}
	}
}

// countedFits fails where the label that says n is not drawn whole, inside its control and the window, over nothing and cut by nothing, in
// the window of the size that window says.
func countedFits(t *testing.T, root *Root, tt *ui.Tester, window phoneWindow, place countedPlace, shape countedShape, label string, n int) {
	t.Helper()
	shown := countedWait(t, root, tt, place, label)
	settle(tt)
	// The label is scrolled to the middle of the window, as a person scrolls to it, and not to its edge, where the bar of the navigation covers
	// part of it, and its place is read again.
	if el := shown.holder.El; el.Valid() {
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: mygostyle.Center})
		settle(tt)
	}
	if shown = countedRead(root, tt, place, label); shown == nil {
		t.Fatalf("the window does not draw %q once it is scrolled to; it shows %q", label, tt.Texts())
	}
	countedSaid(t, label, shape, shown, label, n)
	size := ui.Rect{W: float32(window.width), H: float32(window.height)}
	for _, n := range append([]*kit.Node{shown.holder}, shown.texts...) {
		if r := n.Rect; r.X < 0 || r.X+r.W > size.W+0.5 {
			t.Errorf("%q is drawn at %.1f and %.1f dp wide, which is not inside the window of %.0f dp", n.Text, r.X, r.W, size.W)
		}
	}
	census := kit.TakeCensus(nodes(root, tt), size, tt.Image())
	if census.Overflow {
		t.Errorf("something is drawn across an edge of the window: %q", census.Overflowing)
	}
	for _, bad := range slices.Concat(census.Cut, census.Outside) {
		if bad == label || slices.Contains(shown.strings(), bad) {
			t.Errorf("%q is cut short, or drawn beyond its control: cut %q, outside %q", label, census.Cut, census.Outside)
			break
		}
	}
}

// The label of a control that says a number is drawn whole, inside the control and the window, over nothing and cut by nothing, in the narrowest
// window at the largest text, in either language, before the number rolls and after.
func TestTheLabelOfAControlOfThePhoneThatSaysANumberFitsTheNarrowestWindowAtLargeText(t *testing.T) {
	for _, c := range countedCases() {
		for _, window := range censusWindows(narrowestWindow, phoneWindow{360, 780, 2, i18n.Chinese, false}) {
			t.Run(c.name+"/"+window.String(), func(t *testing.T) {
				root, tt, change := c.open(t, window, true)
				countedFits(t, root, tt, window, c.place, c.shape, c.say(c.from), c.from)
				change()
				countedFits(t, root, tt, window, c.place, c.shape, c.say(c.to), c.to)
			})
		}
	}
}

// wiredCase is a control of the phone that says a number whose roll cannot be watched in a window of a test: the rows that the change adds
// come in above it, and it moves as its number does. It is held to what it is as it stands, which the roll of the others shows to be what
// rolls: the label is one text with the number that rolls in it, as the Count of the control makes it.
type wiredCase struct {
	name string
	// say is the whole label of the control that says n, in the language of the screens, and n the number that it says as it is shown.
	say func(n int) string
	n   int
	// open shows the page that has the control, in a window of the size, the text scale and the language of window.
	open func(t *testing.T, window phoneWindow) (*Root, *ui.Tester)
}

// wiredCases are the controls of the phone that say a number that rolls, and are not watched while it does.
func wiredCases() []wiredCase {
	more := func(n int) string { return i18n.Text("phoneShowMore", "count", n) }
	return []wiredCase{
		{
			name: "the button that shows more plugins of the registry", say: more, n: 50,
			open: func(t *testing.T, window phoneWindow) (*Root, *ui.Tester) {
				f := availNewComputer(t)
				var plugins []remote.AvailablePlugin
				for i := range 250 {
					plugins = append(plugins, remote.AvailablePlugin{Name: fmt.Sprintf("plugin-%03d", i)})
				}
				f.inventory = remote.Inventory{Registry: remote.Section[[]remote.AvailablePlugin]{Value: plugins}}
				root := availRoot(t, f)
				tt := countedWindow(t, root, window, true)
				root.App().Push(app.Page{Kind: app.PagePlugins})
				return root, tt
			},
		},
		{
			name: "the button that shows more versions of a plugin", say: more, n: 800,
			open: func(t *testing.T, window phoneWindow) (*Root, *ui.Tester) {
				f := availNewComputer(t)
				f.profiles["go"] = availGoProfile()
				var versions []remote.AvailableVersion
				for i := range 1000 {
					versions = append(versions, remote.AvailableVersion{Version: fmt.Sprintf("2.%d.0", i)})
				}
				f.versions["go"] = versions
				f.inventory = availGoInventory()
				root := availRoot(t, f)
				tt := countedWindow(t, root, window, true)
				root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
				return root, tt
			},
		},
		{
			name: "the button that shows more of the plugins that are installed", say: more, n: 50,
			open: func(t *testing.T, window phoneWindow) (*Root, *ui.Tester) {
				fake := newSDKFake(t)
				var plugins []remote.InstalledSdk
				for i := range 120 {
					plugins = append(plugins, remote.InstalledSdk{Name: fmt.Sprintf("plugin-%03d", i), Versions: []string{"1"}})
				}
				fake.Inventory = remote.Inventory{Installed: remote.Section[[]remote.InstalledSdk]{Value: plugins}, Complete: true}
				root := sdkRoot(t, fake)
				root.App().SelectTab(app.TabToolchain)
				return root, countedWindow(t, root, window, true)
			},
		},
		{
			name: "the fold of the findings that are ignored", n: 1,
			say: func(n int) string { return i18n.Text("findingsIgnored", "count", n) },
			open: func(t *testing.T, window phoneWindow) (*Root, *ui.Tester) {
				fd := newPairDesktop(t)
				one := drifted("zig", "error")
				one.Ignored, one.Rule = true, "sdk.drift:zig@1.0.0"
				fd.doctor = reportOf(t, one, drifted("deno", "warn"))
				return countedPaired(t, fd, window, true)
			},
		},
	}
}

// The label of a control that rolls its number, and that is not watched while it does, is one text with the number that rolls in it, as it is
// where the roll is watched, and it is drawn whole in the narrowest window at the largest text, in either language.
func TestTheLabelOfTheOtherControlsOfThePhoneThatSayANumberIsOneTextThatRollsIt(t *testing.T) {
	for _, c := range wiredCases() {
		for _, window := range censusWindows(phoneWindow{360, 780, 1, i18n.English, false}, narrowestWindow, phoneWindow{360, 780, 2, i18n.Chinese, false}) {
			t.Run(c.name+"/"+window.String(), func(t *testing.T) {
				root, tt := c.open(t, window)
				countedFits(t, root, tt, window, inAControl, countedText, c.say(c.n), c.n)
			})
		}
	}
}
