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
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The notices of the desktop (docs/en/dev/ui-spec.md#notices): the machine of every official plugin gives the overview twelve of
// them that are new (a project that misses versions, the SDKs of the system, and ten findings of the health check), and the
// tests drive the notices of the environment themselves: what is marked, and what the fake vfox says of the health, which
// resolves the findings that it leaves out.

const (
	noticeLost    = "java@17-system lost its folder"
	noticeEmpty   = "php@8.3.28 has no commands"
	noticeChanged = "flutter@3.47.7-x64 changed"
	noticeSystem  = "5 SDKs not managed by vfox"
)

// noticesWindowHeight is the height of the window of the tests of the notices, as tall as the page needs.
const noticesWindowHeight = 2400

// officialNoticesApp is the machine of every official plugin, with its projects, in a window of that width and as tall as the page needs:
// its twelve notices are known.
func officialNoticesApp(t *testing.T, width int) *testApp {
	t.Helper()
	preferences := settings.DefaultSettings()
	preferences.Projects = officialFolders(t)
	goos := "linux"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}
	ta := newTestAppOn(t, goos, testsupport.OfficialRunner(), width, noticesWindowHeight, settings.NewMemorySettingsStore(preferences))
	ta.start()
	ta.officialReady()
	return ta
}

// noticeTitled is the notice of the environment of the application that the interface calls title.
func (ta *testApp) noticeTitled(title string) notice.Notice {
	ta.t.Helper()
	for _, n := range ta.app.model().Notices.Snapshot().Notices {
		if pages.Title(ta.app.T, n) == title {
			return n
		}
	}
	ta.t.Fatalf("no notice called %q (%v)", title, ta.app.model().Notices.Snapshot().Notices)
	return notice.Notice{}
}

// doctorWithout is what `vfox doctor --json` says of the machine of every official plugin without the findings whose messages
// drop gives up: the notices of the findings that it leaves out are resolved once the health is checked again.
func doctorWithout(t *testing.T, drop func(message string) bool) core.ProcessOutput {
	t.Helper()
	report, ok := vfox.ParseDoctorReport(testsupport.FixtureOutput("doctor-json-official-not-activated", 1).Stdout)
	if !ok {
		t.Fatal("the report of the fixture cannot be read")
	}
	kept := []vfox.DoctorFinding{}
	for _, finding := range report.Findings {
		if !drop(finding.Message) {
			kept = append(kept, finding)
		}
	}
	data, err := json.Marshal(struct {
		OK       bool                 `json:"ok"`
		Findings []vfox.DoctorFinding `json:"findings"`
	}{OK: false, Findings: kept})
	if err != nil {
		t.Fatal(err)
	}
	return core.ProcessOutput{ExitCode: 1, Stdout: string(data)}
}

// checkHealthAgain has the fake vfox say report, and has the application read the health of vfox again, which the notices see.
func (ta *testApp) checkHealthAgain(report core.ProcessOutput) {
	ta.t.Helper()
	ta.runner.On("doctor --json", report)
	<-ta.app.model().RefreshDoctor()
	ta.app.model().Notices.Refresh()
	ta.settle()
}

// threeGroups gives the notices of the application the three states that the page groups them by: two that were read, two that
// are resolved, and the rest, which are new.
func (ta *testApp) threeGroups() {
	ta.t.Helper()
	model := ta.app.model()
	model.Notices.Read(ta.noticeTitled(noticeLost).ID, ta.noticeTitled(noticeEmpty).ID)
	ta.checkHealthAgain(doctorWithout(ta.t, func(message string) bool {
		return message == "flutter@3.47.7-x64 has changed since vfox installed it (head: 9e4f1c0a6b7d… -> 7c1a2f9d0e8b…)." ||
			message == "flutter@3.44.9-x64 was installed before vfox kept receipts, so changes made to it cannot be detected."
	}))
}

// openNotices opens the page of all the notices from the button of the section that needs attention, as a person does, and takes the
// pointer away from where the button was.
func (ta *testApp) openNotices() {
	ta.t.Helper()
	ta.reveal(kit.RoleButton, "All notices")
	ta.button("All notices")
	ta.tester.MoveTo(mui.Point{X: -1, Y: -1})
	ta.settle()
}

// showAllNew asks the overview for every notice that is new, and takes the pointer away from where the button was.
func (ta *testApp) showAllNew(count string) {
	ta.t.Helper()
	ta.reveal(kit.RoleButton, "Show all "+count+" new")
	ta.button("Show all " + count + " new")
	ta.tester.MoveTo(mui.Point{X: -1, Y: -1})
	ta.settle()
}

// Marking a notice takes its row out of the overview at once, says so in a snack bar, and Undo puts it back where it was.
func TestAMarkTakesTheNoticeOutOfTheOverviewAndUndoPutsItBack(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	model := ta.app.model()
	if got := model.Notices.Snapshot().Unread; got != 12 {
		t.Fatalf("%d notices are new, want 12", got)
	}
	ta.mustText("Show all 12 new")
	ta.mustText(missingRow)
	ta.click(kit.RoleButton, "Mark polyglot-monorepo as read")
	if ta.text(missingRow) {
		t.Errorf("the row of the notice that was marked stays: %q", ta.texts())
	}
	ta.mustText("Marked as read")
	ta.mustText("Show all 11 new")
	if got := model.Notices.Snapshot().Unread; got != 11 {
		t.Errorf("%d notices are new after the mark, want 11", got)
	}
	// The row that was hidden takes its place: the section lists five.
	ta.mustText(changedRowTitle(ta))
	ta.button("Undo")
	ta.mustText(missingRow)
	ta.mustText("Show all 12 new")
	if got := model.Notices.Snapshot().Unread; got != 12 {
		t.Errorf("%d notices are new after Undo, want 12", got)
	}
}

// changedRowTitle is the title of the fifth row that the overview lists once the project was marked: the next of the notices.
func changedRowTitle(ta *testApp) string {
	list := pages.OverviewOf(ta.app.model().Notices.Snapshot(), false)
	return pages.Title(ta.app.T, list.Shown[len(list.Shown)-1])
}

// A row that is marked collapses where the person looked, on a spring, and the row after it follows, which a list that jumped would
// not do; and that draws no layer, which is what the desktop does without transitions for (docs/en/dev/memory.md): the
// tests of the other pages let the springs jump, this one lets them move.
func TestMarkingANoticeCollapsesItsRowOnASpringAndMakesNoLayer(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.settle()
	// The place of a row is that of its item, whose title is not at the same height in a row that has a line under it and in one
	// that has none.
	top := func(title string) float32 {
		if n, ok := ta.findIn(ta.nodes(), kit.RoleListItem, title); ok {
			return n.Rect.Y
		}
		return -1
	}
	first, second := top(missingRow), top(noticeLost)
	if first < 0 || second <= first {
		t.Fatalf("the rows are at %.1f and %.1f", first, second)
	}
	layers := ta.tester.Stats().Layers
	name := "Mark polyglot-monorepo as read"
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, kit.RoleButton, name) }) {
		t.Fatalf("no button %q", name)
	}
	var path []float32
	for range 40 {
		ta.tester.Advance(16 * time.Millisecond)
		path = append(path, top(noticeLost))
	}
	ta.settle()
	if end := top(noticeLost); end < first-0.5 || end > first+0.5 {
		t.Errorf("the row after the one that was marked ends at %.1f, where the marked one was at %.1f", end, first)
	}
	between := 0
	for _, y := range path {
		if y > first+0.5 && y < second-0.5 {
			between++
		}
	}
	if between < 2 {
		t.Errorf("the row after the one that was marked was seen between its places in %d frames: %.1f", between, path)
	}
	if got := ta.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("marking a notice made %d layers", got)
	}
}

// Marking all of them is one press with one snack bar, which counts them, and Undo puts back what it marked.
func TestMarkingEveryNoticeAsReadSaysSoOnceAndUndoPutsThemBack(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.click(kit.RoleButton, "Mark all as read")
	ta.mustText("12 marked as read")
	ta.mustText("Nothing new. 12 notices that you marked as read still need attention.")
	ta.mustButton("Check health")
	if got := ta.app.model().Notices.Snapshot().Unread; got != 0 {
		t.Errorf("%d notices are new, want none", got)
	}
	ta.button("Undo")
	ta.mustText("Show all 12 new")
	if got := ta.app.model().Notices.Snapshot().Unread; got != 12 {
		t.Errorf("%d notices are new after Undo, want 12", got)
	}
	// With one to mark there is nothing to mark all of: the button of each row is the way.
	ta.app.model().Notices.ReadAll()
	ta.app.model().Notices.Unread(ta.noticeTitled(noticeSystem).ID)
	ta.settle()
	if _, ok := ta.find(kit.RoleButton, "Mark all as read"); ok {
		t.Error("the section offers to mark all as read where one is new")
	}
}

// A newer snack bar replaces the older one, so that Undo takes back what was done last.
func TestTheLastMarkIsTheOneThatUndoTakesBack(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.click(kit.RoleButton, "Mark polyglot-monorepo as read")
	ta.click(kit.RoleButton, "Mark "+noticeLost+" as read")
	ta.mustText("Marked as read")
	ta.button("Undo")
	snapshot := ta.app.model().Notices.Snapshot()
	states := map[string]notice.State{}
	for _, n := range snapshot.Notices {
		states[pages.Title(ta.app.T, n)] = n.State
	}
	if states[missingRow] != notice.StateRead || states[noticeLost] != notice.StateNew {
		t.Errorf("after Undo: the project is %q, the finding %q, want read and new", states[missingRow], states[noticeLost])
	}
}

// The keyboard focus is not lost with the button that was pressed: it goes to the button of the next row, and to the button that
// opens the page of all the notices where none is left.
func TestTheFocusGoesOnWhenTheNoticeThatHadItIsMarked(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	if err := ta.tester.Focus("Mark polyglot-monorepo as read"); err != nil {
		t.Fatal(err)
	}
	ta.tester.Key(0, mui.KeyEnter)
	ta.settle()
	if got := ta.app.model().Notices.Snapshot().Unread; got != 11 {
		t.Fatalf("the key did not mark: %d are new", got)
	}
	if !ta.tester.Focused("Mark " + noticeLost + " as read") {
		t.Errorf("the focus is not on the button of the next row (%q)", ta.texts())
	}

	// A list of one: the notice that is last has nothing after it, and the list becomes empty.
	only := newTestAppOn(t, "linux", projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.AppSettings{
		Projects: []string{censusProject(t)},
	}))
	only.start()
	only.until("the notice", func() bool {
		only.app.model().Notices.Refresh()
		return only.app.model().Notices.Snapshot().Unread == 1
	})
	only.settle()
	if err := only.tester.Focus("Mark my-app as read"); err != nil {
		t.Fatal(err)
	}
	only.tester.Key(0, mui.KeyEnter)
	only.settle()
	if !only.tester.Focused("All notices") {
		t.Errorf("the focus is not on the button that opens the page of the notices, where the list is empty (%q)", only.texts())
	}
}

// The badge on the Overview of the navigation counts the notices that are new, up to what a badge writes, and says so to
// assistive technology, after the name of the destination: the name of the button stays what the other tests find it by.
func TestTheOverviewOfTheNavigationHasTheBadgeOfTheNoticesThatAreNew(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.mustText("12")
	info, ok := ta.tester.AccessByRole(mui.RoleButton, "Overview")
	if !ok || info.Description != "12 new notices" {
		t.Fatalf("the destination of the overview is %+v (found %t), want it described as 12 new notices", info, ok)
	}
	ta.app.model().Notices.ReadAll()
	ta.settle()
	info, _ = ta.tester.AccessByRole(mui.RoleButton, "Overview")
	if info.Description != "" || ta.text("12") {
		t.Errorf("the badge stays with no notice new: %q, %q", info.Description, ta.texts())
	}
	ta.app.model().Notices.Unread(ta.noticeTitled(missingRow).ID)
	ta.settle()
	if info, _ = ta.tester.AccessByRole(mui.RoleButton, "Overview"); info.Description != "1 new notice" {
		t.Errorf("one notice is described as %q", info.Description)
	}
	// The bar of a narrow window has it too.
	narrow := officialNoticesApp(t, 400)
	if info, ok = narrow.tester.AccessByRole(mui.RoleButton, "Overview"); !ok || info.Description != "12 new notices" {
		t.Errorf("the bar of a narrow window describes the overview as %q (found %t)", info.Description, ok)
	}
}

// The page of all the notices has the three groups, the one of those that are resolved folded away under its title while there
// are others, and the way back leads to the overview, which the navigation says is where it is.
func TestThePageOfTheNoticesGroupsThemAndFoldsTheResolvedOnes(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.threeGroups()
	ta.button("All notices")
	if ta.app.shell.destination.Peek() != destNotices {
		t.Fatalf("the page is %v, want the notices", ta.app.shell.destination.Peek())
	}
	for _, text := range []string{
		"Notices", "New · 8", "Read · 2", noticeLost, noticeEmpty,
	} {
		ta.mustText(text)
	}
	// How a notice gets into a group and out of it is the tip of an icon beside its title.
	ta.mustNamed("You marked these as read. They turn new again when there is news about them.")
	// The resolved are under their title, which is a button.
	if ta.text(noticeChanged) {
		t.Errorf("the notices that are resolved are listed before their group is opened: %q", ta.texts())
	}
	ta.button("Resolved · 2")
	ta.mustNamed("These no longer need attention. They are kept for 30 days.")
	ta.mustText(noticeChanged)
	// A resolved row has no button; one that is new has the button that marks it, and one that was read has that which makes it new.
	if _, ok := ta.find(kit.RoleButton, "Mark "+noticeChanged+" as read"); ok {
		t.Error("the row of a notice that is resolved has a button that marks it")
	}
	if _, ok := ta.find(kit.RoleButton, "Mark "+noticeLost+" as unread"); !ok {
		t.Errorf("the row of a notice that was read has no button that makes it new again (%q)", ta.texts())
	}
	ta.button("Resolved · 2")
	if ta.text(noticeChanged) {
		t.Error("the resolved notices stay after the group is folded")
	}
	// The way back, and the navigation, which says that it is the overview.
	ta.click(kit.RoleButton, "Back")
	if ta.app.shell.destination.Peek() != destOverview {
		t.Errorf("the page after back is %v, want the overview", ta.app.shell.destination.Peek())
	}
}

// The list of the tasks opened over the page of the notices leads back to it, and from it to the overview, and the navigation says
// that it is the overview all the way: the page of the notices is no destination of its own.
func TestTheListOfTasksOpenedOverTheNoticesLeadsBackToThem(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	selected := func() bool {
		n, ok := ta.find(kit.RoleButton, "Overview")
		return ok && n.Selected
	}
	if !selected() {
		t.Fatal("the overview is not the destination that is selected")
	}
	ta.openNotices()
	if ta.app.shell.destination.Peek() != destNotices || !selected() {
		t.Fatalf("the page of the notices is %v, the overview selected: %t", ta.app.shell.destination.Peek(), selected())
	}
	ta.app.showTasks()
	ta.settle()
	if ta.app.shell.destination.Peek() != destTasks || !selected() {
		t.Fatalf("the tasks are %v, the overview selected: %t", ta.app.shell.destination.Peek(), selected())
	}
	ta.click(kit.RoleButton, "Back")
	if ta.app.shell.destination.Peek() != destNotices || !selected() {
		t.Fatalf("back from the tasks is %v, the overview selected: %t", ta.app.shell.destination.Peek(), selected())
	}
	ta.mustText("New · 12")
	ta.click(kit.RoleButton, "Back")
	if ta.app.shell.destination.Peek() != destOverview || !selected() {
		t.Fatalf("back from the notices is %v, the overview selected: %t", ta.app.shell.destination.Peek(), selected())
	}
	// A press on the destination itself leaves the page.
	ta.openNotices()
	ta.click(kit.RoleButton, "Overview")
	if ta.app.shell.destination.Peek() != destOverview {
		t.Errorf("a press on the overview leaves the page of the notices for %v", ta.app.shell.destination.Peek())
	}
}

// What is resolved is the only group of a page of nothing else, and is not folded: there is nothing for it to be below, and the
// title of the group is no button.
func TestTheResolvedGroupIsOpenWhenItIsTheOnlyOne(t *testing.T) {
	folder := censusProject(t)
	ta := newTestAppOn(t, "linux", projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.AppSettings{
		Projects: []string{folder},
	}))
	ta.start()
	model := ta.app.model()
	ta.until("the notice", func() bool { model.Notices.Refresh(); return model.Notices.Snapshot().Unread == 1 })
	// The project is taken away, and what it asked for is no longer missing anything: its notice is all there is, and it is resolved.
	model.Projects.Remove(folder)
	model.Notices.Refresh()
	if fresh, read, resolved := model.Notices.Snapshot().Counts(); fresh != 0 || read != 0 || resolved != 1 {
		t.Fatalf("new %d, read %d, resolved %d", fresh, read, resolved)
	}
	ta.app.showNotices()
	ta.settle()
	ta.mustText("Resolved · 1")
	ta.mustNamed("These no longer need attention. They are kept for 30 days.")
	ta.mustText("my-app: 2 versions are missing")
	if _, ok := ta.find(kit.RoleButton, "Resolved · 1"); ok {
		t.Error("the title of the only group is a button that folds it")
	}
}

// A mark made on the page moves the row to its group, and Undo moves it back.
func TestAMarkOnThePageMovesTheRowToItsGroupAndUndoMovesItBack(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.app.showNotices()
	ta.settle()
	ta.mustText("New · 12")
	ta.click(kit.RoleButton, "Mark "+noticeLost+" as read")
	ta.mustText("New · 11")
	ta.mustText("Read · 1")
	ta.mustText("Marked as read")
	ta.click(kit.RoleButton, "Mark "+noticeLost+" as unread")
	ta.mustText("New · 12")
	if ta.text("Read · 1") {
		t.Errorf("the group of what was read stays with nothing in it: %q", ta.texts())
	}
	ta.mustText("Marked as unread")
	ta.button("Undo")
	ta.mustText("Read · 1")
	// The header of the page marks them all, once, and the snack bar says how many.
	ta.click(kit.RoleButton, "Mark all as read")
	ta.mustText("11 marked as read")
	if _, ok := ta.find(kit.RoleButton, "Mark all as read"); ok {
		t.Error("the page offers to mark all as read where none is new")
	}
}

// The rows of the page open what they are about, as the rows of the overview do; a row whose target is gone does not react.
func TestARowOfThePageOpensWhatItIsAbout(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.app.showNotices()
	ta.settle()
	ta.item(noticeLost)
	ta.mustText("Close")
	ta.button("Close")
	ta.item(missingRow)
	if ta.app.shell.destination.Peek() != destProjects {
		t.Errorf("a press on the project leads to %v, want the projects", ta.app.shell.destination.Peek())
	}
	ta.app.showNotices()
	ta.settle()
	ta.item(noticeSystem)
	if ta.app.shell.destination.Peek() != destToolchain {
		t.Errorf("a press on the SDKs of the system leads to %v, want the toolchain", ta.app.shell.destination.Peek())
	}
}

// The page of the notices says how long ago each appeared and keeps saying it as time goes, where it stays open: it must not say
// "just now" for an hour.
func TestTheTimesOnThePageOfTheNoticesMoveOnWhileItIsOpen(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	var offset atomic.Int64
	ta.app.clock = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	ta.app.showNotices()
	ta.settle()
	// Just now says nothing: the time is a line once it is a minute old.
	if ta.text("just now") || ta.text("First seen just now") {
		t.Fatalf("the page says just now: %q", ta.texts())
	}
	offset.Store(int64(3*time.Hour + 5*time.Minute))
	ta.tester.Advance(time.Minute)
	ta.settle()
	ta.mustText("3 hours ago")
	if ta.text("First seen just now") {
		t.Errorf("the times of the notices did not move: %q", ta.texts())
	}
	// The page that is left has no timer that goes on.
	ta.click(kit.RoleButton, "Back")
	offset.Store(int64(30 * time.Hour))
	ta.tester.Advance(time.Minute)
	ta.settle()
}

// The page of the notices that are none says so, with what they are, and what keeps it from saying so before it knows is the
// sources that it loads: a first look that has not been answered shows a loading indicator, and one that failed says that
// it did, with the way to try again.
func TestThePageOfNoNoticesSaysWhatItKnowsAndNoMore(t *testing.T) {
	// Loading: the health check answers slowly, which the page waits for.
	runner := testsupport.FixtureRunner()
	runner.SlowDown("doctor --json", 400*time.Millisecond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.app.showNotices()
	ta.settle()
	if ta.text("Nothing has needed your attention yet") {
		t.Fatalf("the page says that there is nothing before the health check was read: %q", ta.texts())
	}
	ta.until("the health check", func() bool { return ta.app.model().Doctor.HasValue() })
	ta.app.model().Notices.Refresh()
	ta.settle()
	ta.mustText("Nothing has needed your attention yet")

	// Failed: the health check does not answer, and there is nothing else to say.
	failing := testsupport.FixtureRunner().On("doctor --json", core.ProcessOutput{ExitCode: 2, Stderr: "doctor: it broke"})
	bad := newTestApp(t, failing, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	bad.start()
	bad.app.showNotices()
	bad.until("the failure", func() bool { return bad.app.model().Doctor.Error() != nil })
	bad.settle()
	bad.mustText("Could not load the notices.")
	failing.On("doctor --json", testsupport.FixtureOutput("doctor-json", 0))
	bad.button("Retry")
	bad.until("the report", func() bool { return bad.app.model().Doctor.HasValue() })
	bad.app.model().Notices.Refresh()
	bad.settle()
	bad.mustText("Nothing has needed your attention yet")
}

// The notices are those of the environment that the pages show: what the page keeps of the other is not carried over.
func TestTheRowsOfTheNoticesLeaveWhenTheProjectIsRemoved(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.app.showNotices()
	ta.settle()
	ta.mustText(missingRow)
	model := ta.app.model()
	folder := ta.noticeTitled(missingRow).Path
	model.Projects.Remove(folder)
	model.Notices.Refresh()
	ta.settle()
	ta.mustText("Resolved · 1")
	// The group is folded under its title while there are others: opened, its row is there to look back on, and does not react: the
	// project that it was about is gone.
	if ta.text(missingRow) {
		t.Errorf("the notice that is resolved is listed before its group is opened: %q", ta.texts())
	}
	ta.button("Resolved · 1")
	row, ok := ta.find(kit.RoleListItem, missingRow)
	if !ok {
		t.Fatalf("the notice of the project that was removed is not listed to look back on (%q)", ta.texts())
	}
	before := ta.app.shell.destination.Peek()
	ta.pressNode(row)
	ta.settle()
	if after := ta.app.shell.destination.Peek(); after != before {
		t.Errorf("a press on the row of a project that was removed leads to %v", after)
	}
}

// The groups of the page, in order, with the group of what is resolved folded under its title while there are others.
func TestTheEntriesOfThePageOfTheNoticesFoldTheResolvedGroup(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	snapshot := notice.Snapshot{Notices: []notice.Notice{
		{ID: "a", State: notice.StateNew}, {ID: "b", State: notice.StateRead}, {ID: "c", State: notice.StateResolved}, {ID: "d", State: notice.StateResolved},
	}, Unread: 1}
	got := ta.app.noticeEntries(snapshot, false)
	want := []noticeEntry{
		{kind: entryHeader},
		{kind: entryGroup, state: notice.StateNew}, {kind: entryNotice, state: notice.StateNew, id: "a"},
		{kind: entryGroup, state: notice.StateRead}, {kind: entryNotice, state: notice.StateRead, id: "b"},
		{kind: entryGroup, state: notice.StateResolved},
	}
	if !slices.Equal(got, want) {
		t.Errorf("folded:\n%v\nwant\n%v", got, want)
	}
	open := ta.app.noticeEntries(snapshot, true)
	if len(open) != len(want)+2 || open[len(open)-1] != (noticeEntry{kind: entryNotice, state: notice.StateResolved, id: "d"}) ||
		open[len(want)] != (noticeEntry{kind: entryNotice, state: notice.StateResolved, id: "c"}) {
		t.Errorf("open:\n%v", open)
	}
	only := ta.app.noticeEntries(notice.Snapshot{Notices: snapshot.Notices[2:]}, false)
	if len(only) != 4 || only[1].kind != entryGroup || only[2].id != "c" {
		t.Errorf("a group of resolved notices that is alone is folded: %v", only)
	}
	if got := ta.app.noticeEntries(notice.Snapshot{}, false); !slices.Equal(got, []noticeEntry{{kind: entryHeader}}) {
		t.Errorf("no notice: %v", got)
	}
}

// What the page shows is decided by what is known: the notices where there are some, and else the sources that have not said, one
// that failed, or that nothing needed attention.
func TestWhatThePageOfTheNoticesShowsFollowsWhatIsKnown(t *testing.T) {
	listed := noticesView{Snapshot: notice.Snapshot{Notices: []notice.Notice{{ID: "a"}}}}
	for name, c := range map[string]struct {
		view noticesView
		want noticesShown
	}{
		"notices, whatever the sources say": {listed, noticesListed},
		"sources that have not said":        {noticesView{}, noticesLoading},
		"one of them failed, the rest said": {noticesView{Loaded: true, Failed: true}, noticesFailed},
		"one failed and others are loading": {noticesView{Failed: true}, noticesLoading},
		"all said and nothing":              {noticesView{Loaded: true}, noticesEmpty},
	} {
		if got := noticesShownOf(&c.view); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// The look of a row is how loud what it is about is while it needs attention, and quieter once it was read, and the mark of what is
// put right stands where its badge was once it is resolved.
func TestTheLookOfARowFollowsWhereItsNoticeStands(t *testing.T) {
	project := notice.Notice{Kind: notice.KindProject, Severity: notice.SeverityError}
	warning := notice.Notice{Kind: notice.KindFinding, Severity: notice.SeverityWarning}
	info := notice.Notice{Kind: notice.KindFinding, Severity: notice.SeverityNotice}
	system := notice.Notice{Kind: notice.KindSystem, Severity: notice.SeverityNotice}
	emphasized, regular := kit.Emph(kit.BodyLarge), kit.Type(kit.BodyLarge)
	for name, c := range map[string]struct {
		n    notice.Notice
		want noticeLook
	}{
		"a project that misses versions":  {project, noticeLook{kit.ToneError, kit.SeverityError, emphasized}},
		"a warning":                       {warning, noticeLook{kit.ToneNeutral, kit.SeverityWarning, emphasized}},
		"a finding that is only a notice": {info, noticeLook{kit.ToneNeutral, kit.SeverityNotice, regular}},
		"the SDKs of the system":          {system, noticeLook{kit.ToneNeutral, kit.SeverityNone, regular}},
	} {
		c.n.State = notice.StateNew
		if got := noticeLookOf(c.n); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
		c.n.State = notice.StateRead
		if got := noticeLookOf(c.n); got.tone != kit.ToneNeutral || got.title != regular || got.badge != c.want.badge {
			t.Errorf("%s, read: %+v: it is quieter, and keeps its badge", name, got)
		}
		c.n.State = notice.StateResolved
		if got := noticeLookOf(c.n); got.tone != kit.ToneNeutral || got.title != regular || got.badge != kit.SeverityResolved {
			t.Errorf("%s, resolved: %+v: it has the mark of what is put right", name, got)
		}
	}
}

// The overview keeps the automation IDs that its rows had before the notices, which the scenarios of the end-to-end tests press.
func TestTheRowsOfTheOverviewKeepTheirAutomationIDs(t *testing.T) {
	finding := vfox.DoctorFinding{ID: vfox.FindingDrift, Sdk: "flutter", Version: "3.47.7-x64", Message: "changed"}
	for name, c := range map[string]struct {
		n    notice.Notice
		want string
	}{
		"a project":   {notice.Notice{Kind: notice.KindProject, Path: "/work/app"}, "missing:/work/app"},
		"the system":  {notice.Notice{Kind: notice.KindSystem}, "system-found"},
		"a finding":   {notice.Notice{Kind: notice.KindFinding, Finding: &notice.Finding{DoctorFinding: finding}}, "doctor:" + findingID(finding)},
		"one unknown": {notice.Notice{ID: "other"}, "other"},
	} {
		if got := overviewID(c.n); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The sources of the notices say what they hold before an empty snapshot may say that nothing needs attention, and say that they
// failed apart from that.
func TestTheMirrorSaysWhetherTheSourcesOfTheNoticesHaveSaid(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.SlowDown("doctor --json", 300*time.Millisecond)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	model := ta.app.model()
	if view := noticesViewOf(model); view.Loaded {
		t.Errorf("the notices are loaded before the health check was read: %+v", view)
	}
	model.Doctor.EnsureLoaded()
	ta.until("the report", func() bool { return model.Doctor.HasValue() })
	ta.until("the system", func() bool { snapshot := model.System.Snapshot(); return !snapshot.Scanning && !snapshot.Wanted })
	if view := noticesViewOf(model); !view.Loaded || view.Failed {
		t.Errorf("the notices are not loaded after the sources said: %+v", view)
	}
}

// The language of the page follows the settings: the groups, the lines and the times say themselves in Chinese.
func TestThePageOfTheNoticesSpeaksChinese(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	ta.threeGroups()
	ta.app.showNotices()
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.settle()
	zh := func(key string, pairs ...any) string {
		catalogue, err := readCatalogue(i18n.SimplifiedChinese)
		if err != nil {
			t.Fatal(err)
		}
		return i18n.NewLocalizations(i18n.SimplifiedChinese, catalogue, ta.app.english).T(key, i18n.Arguments(pairs...))
	}
	ta.mustText(zh("noticesTitle"))
	ta.mustText(zh("noticesGroupNew", "count", 8))
	ta.mustText(zh("noticesGroupRead", "count", 2))
	ta.mustNamed(zh("noticesNoteRead"))
}

// The button of a project that misses versions on the overview follows the project, as its row stays: it waits while the
// installations that it queued run, goes once nothing is left that installing puts right, and is there again once
// something is.
func TestTheInstallButtonOfTheOverviewFollowsTheProject(t *testing.T) {
	runner := projectRunner()
	folder := censusProject(t) // nodejs "22", which 22.21.0 stands for, maven 3.9.16 and golang 1.27.0, which is not installed.
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes golang@1.27.0", func() *testsupport.FakeRunningProcess { return process })
	ta := newTestAppOn(t, "linux", runner, windowWidth, 2000, settings.NewMemorySettingsStore(settings.AppSettings{Projects: []string{folder}}))
	ta.start()
	model := ta.app.model()
	install := func() (*kit.Node, bool) { return ta.find(kit.RoleButton, "Install") }
	read := func(missing int) {
		t.Helper()
		ta.until("the project", func() bool {
			model.Notices.Refresh()
			for _, n := range model.Notices.Snapshot().Notices {
				if n.Path == folder {
					return len(n.Missing) == missing
				}
			}
			return false
		})
		ta.settle()
	}
	read(2)
	ta.until("the button", func() bool { _, ok := install(); return ok })
	ta.button("Install")
	ta.until("the installation", func() bool { return len(runner.Calls("install --yes golang@1.27.0")) == 1 })
	ta.settle()
	if button, ok := install(); !ok || button.Enabled {
		t.Errorf("while it is installed, the button is there: %v, and enabled: %v", ok, ok && button.Enabled)
	}
	// golang 1.27.0 is installed: what is left is nodejs 22, which an installed version stands for.
	runner.On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n├─┬nodejs\n│ ├──24.11.1\n│ └──22.21.0\n├─┬maven\n│ └──3.9.16\n└─┬golang\n  └──1.27.0\n"})
	runner.On("current", core.ProcessOutput{Stdout: "nodejs -> N/A \nmaven -> 3.9.16\ngolang -> 1.27.0\n"})
	process.Exit(0)
	read(1)
	if _, ok := install(); ok {
		t.Errorf("the button stays with nothing left to install: %q", ta.texts())
	}
	// 22.21.0 goes: only installing puts nodejs 22 right now.
	runner.On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n├─┬nodejs\n│ └──24.11.1\n├─┬maven\n│ └──3.9.16\n└─┬golang\n  └──1.27.0\n"})
	model.Installed.Load()
	model.Projects.Status(folder).Load()
	ta.until("the button again", func() bool {
		model.Notices.Refresh()
		_, ok := install()
		return ok
	})
}

// With a vfox that is only read, the section of what needs attention stays while a notice does, new or read, as the page of
// the notices is reached from it, and offers no health check, which such a vfox has none of.
func TestAnOutdatedVfoxKeepsTheNoticesThatWereReadReachable(t *testing.T) {
	runner := projectRunner().On("--version", core.ProcessOutput{Stdout: "vfox version 1.0.13\n"})
	folder := censusProject(t)
	ta := newTestAppOn(t, "linux", runner, windowWidth, 2000, settings.NewMemorySettingsStore(settings.AppSettings{Projects: []string{folder}}))
	ta.start()
	model := ta.app.model()
	ta.until("the notice", func() bool { model.Notices.Refresh(); return model.Notices.Snapshot().Unread >= 1 })
	ta.settle()
	model.Notices.Read("project:" + folder)
	ta.settle()
	ta.mustText(ta.app.T("noticesNothingNew", "count", 1))
	if _, ok := ta.find(kit.RoleButton, "Check health"); ok {
		t.Errorf("a health check of a vfox that has none: %q", ta.texts())
	}
	ta.button("All notices")
	ta.mustText("my-app: 2 versions are missing")
}

// The overview does not say that nothing needs attention before vfox has said what the projects miss.
func TestTheOverviewWaitsForTheProjectsBeforeSayingThatNothingNeedsAttention(t *testing.T) {
	runner := projectRunner()
	runner.SlowDown("current", 1500*time.Millisecond)
	folder := censusProject(t)
	ta := newTestAppOn(t, "linux", runner, windowWidth, 2000, settings.NewMemorySettingsStore(settings.AppSettings{Projects: []string{folder}}))
	ta.start()
	model := ta.app.model()
	ta.until("the report of the health", func() bool { return model.Doctor.HasValue() })
	ta.until("the system scan", func() bool { s := model.System.Snapshot(); return !s.Scanning && !s.Wanted })
	ta.settle()
	if status := model.Projects.Status(folder); !status.IsLoading() && status.HasValue() {
		t.Skip("vfox said what the project misses before the page was looked at")
	}
	if ta.text(ta.app.T("noticesNothing")) || !ta.text(ta.app.T("loading")) {
		t.Errorf("while the project is asked about, the overview says %q", ta.texts())
	}
	ta.until("the notice", func() bool { return ta.text("my-app: 2 versions are missing") })
}

// On the page of the notices the focus goes on from the last notice that is new to the next one that is listed, which was
// read, and not to the way back while there are notices with buttons.
func TestTheFocusOfThePageOfTheNoticesGoesOnIntoTheNextGroup(t *testing.T) {
	ta := officialNoticesApp(t, 1280)
	model := ta.app.model()
	model.Notices.ReadAll()
	model.Notices.Unread(ta.noticeTitled(noticeLost).ID)
	ta.settle()
	ta.app.showNotices()
	ta.settle()
	if err := ta.tester.Focus("Mark " + noticeLost + " as read"); err != nil {
		t.Fatal(err)
	}
	ta.tester.Key(0, mui.KeyEnter)
	ta.settle()
	if ta.tester.Focused("Back") || !slices.ContainsFunc(ta.nodes(), func(n *kit.Node) bool {
		return n.Role == kit.RoleButton && strings.HasSuffix(n.Name, " as unread") && ta.tester.Focused(n.Name)
	}) {
		t.Errorf("the focus is not on a button of a notice that was read: %q", ta.texts())
	}
}
