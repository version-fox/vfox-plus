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
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// drifted is the finding of the health check of vfox that the SDK sdk changed since it was installed, which says what puts it right.
func drifted(sdk, severity string) remote.DoctorFinding {
	return remote.DoctorFinding{
		ID: vfox.FindingDrift, Severity: severity, Sdk: sdk, Version: "1.0.0", Message: sdk + " changed",
		Fix: []string{"vfox install --reinstall " + sdk + "@1.0.0"}, Hints: []string{},
	}
}

// reportOf is the body of a health report with findings.
func reportOf(t *testing.T, findings ...remote.DoctorFinding) string {
	t.Helper()
	if findings == nil {
		findings = []remote.DoctorFinding{}
	}
	return systemJSON(t, remote.DoctorReport{OK: len(findings) == 0, Findings: findings})
}

// setReport changes the health report of the computer, which tells the notices that the report changed.
func (fd *pairDesktop) setReport(t *testing.T, findings ...remote.DoctorFinding) {
	t.Helper()
	body := reportOf(t, findings...)
	fd.mu.Lock()
	fd.doctor = body
	fd.mu.Unlock()
	fd.desk.ask("doctor")
}

// noticesPaired returns the window of a phone that is paired with fd, on the overview, and its root.
func noticesPaired(t *testing.T, fd *pairDesktop) (*Root, *ui.Tester) {
	t.Helper()
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	return root, tt
}

// gone waits until the frame no longer shows text.
func gone(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	pairWaitUntil(t, tt, text+" to go", func() bool { return !hasText(tt, text) })
}

// fakeClock is the time of a test, which it moves by hand.
type fakeClock struct {
	mu sync.Mutex
	at time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{at: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.mu.Unlock()
}

// The overview lists what is new, each with the button that marks it as read, and marking never asks: the row leaves at once, a snack
// bar says so, and its Undo puts the notice back by the IDs that the computer changed.
func TestTheOverviewMarksANoticeAsReadAtOnceAndOffersToUndoIt(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	for _, text := range []string{"Needs attention", "Mark zig@1.0.0 changed as read", "Mark all as read", "All notices", "Reinstall", "Error"} {
		if !hasText(tt, text) {
			t.Errorf("the overview has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	pairSavePicture(t, tt, "overview-notices")

	envClick(t, tt, "Mark zig@1.0.0 changed as read")
	pairWaitFor(t, tt, "Marked as read")
	if !hasText(tt, "Undo") || hasText(tt, "zig@1.0.0 changed") {
		t.Errorf("the notice is still listed, or the snack bar has no Undo; the frame shows %q", tt.Texts())
	}
	if marks := fd.desk.marked(); len(marks) != 1 || marks[0] != "read false finding:sdk.drift:zig@1.0.0" {
		t.Errorf("the phone marked %q", marks)
	}
	// The others stay, and the header has what it has for two.
	for _, text := range []string{"deno@1.0.0 changed", "clang@1.0.0 changed", "Mark all as read"} {
		if !hasText(tt, text) {
			t.Errorf("the overview lost %q; the frame shows %q", text, tt.Texts())
		}
	}

	envClick(t, tt, "Undo")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	pairWaitFor(t, tt, "Marked as unread")
	if marks := fd.desk.marked(); len(marks) != 2 || marks[1] != "unread false finding:sdk.drift:zig@1.0.0" {
		t.Errorf("the phone put back %q", marks)
	}
	// What the computer says is what is shown: the notice is the worst again.
	if got := fd.desk.snapshot(); got.Unread != 3 || got.Notices[0].ID != "finding:sdk.drift:zig@1.0.0" {
		t.Errorf("the computer has %+v", got)
	}
}

// Marking all is one request and one snack bar, and what is read still needs attention: the section says so, and the check
// of the health stays where it was. Undo makes them new again.
func TestTheOverviewMarksEveryNewNoticeAsReadInOneGo(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Mark all as read")
	pairWaitFor(t, tt, "3 marked as read")
	pairWaitFor(t, tt, "Nothing new. 3 notices that you marked as read still need attention.")
	for _, text := range []string{"zig@1.0.0 changed", "deno@1.0.0 changed", "Mark all as read"} {
		if hasText(tt, text) {
			t.Errorf("the overview still has %q", text)
		}
	}
	for _, text := range []string{"Check health", "All notices", "Undo"} {
		if !hasText(tt, text) {
			t.Errorf("the overview has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	if marks := fd.desk.marked(); len(marks) != 1 || marks[0] != "read true " {
		t.Errorf("the phone marked %q, want one request for all", marks)
	}
	// The button that marked them is gone with what it marked: the focus is on the way to the page of them.
	if !tt.Focused("All notices") {
		t.Errorf("the focus is not on the way to all the notices")
	}
	pairSavePicture(t, tt, "overview-notices-read")
	envClick(t, tt, "Undo")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	if got := fd.desk.snapshot(); got.Unread != 3 {
		t.Errorf("the computer has %d notices that are new after the undo, want 3", got.Unread)
	}
}

// The header offers to mark all only while two are new, and there is no more than the first five of those that are new on the
// overview, with the way to the rest.
func TestTheOverviewHasMarkAllWhileTwoAreNew(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	if !hasText(tt, "Mark all as read") {
		t.Fatalf("two that are new have no way to be marked at once; the frame shows %q", tt.Texts())
	}
	envClick(t, tt, "Mark zig@1.0.0 changed as read")
	gone(t, tt, "zig@1.0.0 changed")
	if hasText(tt, "Mark all as read") {
		t.Errorf("one that is new has a way to mark all; the frame shows %q", tt.Texts())
	}
	if !hasText(tt, "Mark deno@1.0.0 changed as read") {
		t.Errorf("the one that is new has no button; the frame shows %q", tt.Texts())
	}
}

// A notice that was read still needs attention and comes back new on news: what the computer says is what the overview lists, whoever
// marked it, so a mark of another device, which the computer tells, takes the row away.
func TestTheOverviewFollowsTheMarksOfOtherDevices(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	fd.desk.mu.Lock()
	fd.desk.journal.Read(time.Now(), "finding:sdk.drift:zig@1.0.0")
	fd.desk.mu.Unlock()
	fd.tellNotices()
	gone(t, tt, "zig@1.0.0 changed")
	if !hasText(tt, "deno@1.0.0 changed") {
		t.Errorf("the other notice is gone too; the frame shows %q", tt.Texts())
	}
}

// A computer that is older than the phone has no notices to give, and the phone says so, and does not work them out of the health
// check that it reads: nothing is listed, and there is no page of them to open.
func TestAnOlderComputerHasNoNoticesOnTheOverview(t *testing.T) {
	fd := newPairDesktop(t)
	fd.desk.setOlder()
	fd.doctor = reportOf(t, drifted("zig", "error"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneNoticesOld"))
	for _, text := range []string{"zig@1.0.0 changed", "All notices", "Mark all as read", "Nothing needs attention."} {
		if hasText(tt, text) {
			t.Errorf("an older computer has %q on the overview", text)
		}
	}
	pairSavePicture(t, tt, "overview-notices-old")
}

// A computer that did not give the notices says why and offers to ask again, and the section shows them once it can.
func TestTheOverviewOffersToAskForTheNoticesAgain(t *testing.T) {
	fd := newPairDesktop(t)
	fd.desk.fail(http502)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "noticesLoadError"))
	pairWaitFor(t, tt, noticeText(app.KindUnavailable))
	if hasText(tt, "All notices") {
		t.Errorf("the overview has the page of the notices while it has none; the frame shows %q", tt.Texts())
	}
	pairSavePicture(t, tt, "overview-notices-failed")
	fd.desk.fail(0)
	envClick(t, tt, "Retry")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
}

// http502 is the status that a computer answers when vfox did not answer it.
const http502 = 502

// The tab of the overview says how many notices are new, to the eye and to assistive technology, whichever tab is shown.
func TestTheTabOfTheOverviewCountsTheNoticesThatAreNew(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	badge := func() (string, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == "Overview" {
				return info.Description, true
			}
		}
		return "", false
	}
	if got, ok := badge(); !ok || got != "2 new notices" {
		t.Errorf("the tab of the overview is described as %q (%v)", got, ok)
	}
	if !hasText(tt, "2") {
		t.Errorf("the tab shows no count; the frame shows %q", tt.Texts())
	}
	// Read on the other tab: the count follows.
	root.App().SelectTab(app.TabProjects)
	settle(tt)
	if !hasText(tt, "2") {
		t.Errorf("the count is gone with the overview; the frame shows %q", tt.Texts())
	}
	root.markNotices(root.service.Place(), true, nil, true)
	pairWaitUntil(t, tt, "the count to go", func() bool { got, ok := badge(); return ok && got == "" })
}

// The page of the notices lists all of them in three groups, those that are new, those that were read and those that are resolved,
// which is folded away under its header while there are others; a row says when it came, opens what it is about, and has the button
// that marks it as read or makes it new again, with the same Undo.
func TestThePageOfTheNoticesListsEveryNoticeInItsGroup(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Mark deno@1.0.0 changed as read")
	pairWaitFor(t, tt, "Marked as read")
	// clang is put right.
	fd.setReport(t, drifted("zig", "error"), drifted("deno", "warn"))
	gone(t, tt, "clang@1.0.0 changed")
	envClick(t, tt, "All notices")
	settle(tt)
	if top, ok := root.App().Top(); !ok || top.Kind != app.PageNotices {
		t.Fatalf("the page is %v (%v), want that of the notices", top, ok)
	}
	for _, text := range []string{
		"Notices", "What needed your attention, and what became of it.", "New · 1", "Read · 1", "Resolved · 1",
		"You marked these as read. They turn new again when there is news about them.",
		"zig@1.0.0 changed", "Error · First seen just now", "deno@1.0.0 changed", "Warning · Read just now",
		"Mark zig@1.0.0 changed as read", "Mark deno@1.0.0 changed as unread", "Mark all as read", "Back",
	} {
		if !hasText(tt, text) {
			t.Errorf("the page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	// What is resolved is folded away under its header, with its note.
	for _, text := range []string{"clang@1.0.0 changed", "These no longer need attention. They are kept for 30 days."} {
		if hasText(tt, text) {
			t.Errorf("the page shows %q before the group of what is resolved is opened", text)
		}
	}
	// Assistive technology is told that the header opens something, and whether it is open.
	if info, ok := tt.AccessByRole(ui.RoleButton, "Resolved · 1"); !ok || info.Expanded {
		t.Errorf("the header of what is resolved is %+v (%v) before it is opened", info, ok)
	}
	foldSays(t, tt, "Resolved · 1", "Collapsed") // TalkBack reads no expanded state.
	envClick(t, tt, "Resolved · 1")
	pairWaitFor(t, tt, "clang@1.0.0 changed")
	if info, ok := tt.AccessByRole(ui.RoleButton, "Resolved · 1"); !ok || !info.Expanded {
		t.Errorf("the header of what is resolved is %+v (%v) once it is opened", info, ok)
	}
	foldSays(t, tt, "Resolved · 1", "Expanded")
	for _, text := range []string{"These no longer need attention. They are kept for 30 days.", "Notice · Resolved just now"} {
		if !hasText(tt, text) {
			t.Errorf("the page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	for _, text := range []string{"Mark clang@1.0.0 changed as read", "Mark clang@1.0.0 changed as unread"} {
		if hasText(tt, text) {
			t.Errorf("a notice that is resolved has the button %q", text)
		}
	}
	pairSavePicture(t, tt, "notices-page")

	// A notice that was read is new again at the end of its row, and the one that is new is read.
	envClick(t, tt, "Mark deno@1.0.0 changed as unread")
	pairWaitFor(t, tt, "Marked as unread")
	pairWaitFor(t, tt, "New · 2")
	if hasText(tt, "Read · 1") {
		t.Errorf("the group of what was read stays with nothing in it; the frame shows %q", tt.Texts())
	}
	envClick(t, tt, "Undo")
	pairWaitFor(t, tt, "Read · 1")
	envClick(t, tt, "Mark all as read")
	pairWaitFor(t, tt, "Marked as read")
	pairWaitFor(t, tt, "Read · 2")
	if hasText(tt, "Mark all as read") {
		t.Errorf("the page offers to mark all with nothing that is new; the frame shows %q", tt.Texts())
	}
	// The button that marked them went with what it marked: the focus is on the way back.
	if !tt.Focused("Back") {
		t.Errorf("the focus is not on the way back of the page")
	}
}

// A row opens what its notice is about, as the overview does: the details of a finding with its fix. One whose target is gone does not.
func TestARowOfThePageOpensWhatItIsAbout(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	root.App().Push(app.Page{Kind: app.PageNotices})
	settle(tt)
	envClick(t, tt, "zig@1.0.0 changed")
	pairWaitFor(t, tt, "Close")
	// The details have what puts the finding right, in the words of the language of the phone, and the title that names what it is about.
	for _, text := range []string{"zig@1.0.0", "Reinstall"} {
		if !hasText(tt, text) {
			t.Errorf("the details of the finding have no %q; the frame shows %q", text, tt.Texts())
		}
	}
	speak(tt, i18n.Chinese)
	if !hasText(tt, i18n.TextIn(i18n.Chinese, "versionReinstall")) {
		t.Errorf("the button of the details does not follow the language; the frame shows %q", tt.Texts())
	}
	checkLeftovers(t, tt, i18n.English)
	speak(tt, i18n.English)
	envClick(t, tt, "Close")
	// The SDK is gone from vfox and the finding with it: nothing is there to open for the notice that is resolved.
	fd.setReport(t)
	pairWaitFor(t, tt, "Resolved · 1")
	if err := tt.Click("zig@1.0.0 changed"); err == nil && hasText(tt, "Close") {
		t.Errorf("a notice whose target is gone opened something; the frame shows %q", tt.Texts())
	}
}

// The back of the system, and Escape, close the page of the notices one page at a time, as they close the others.
func TestThePageOfTheNoticesGoesBackWithTheBack(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "All notices")
	settle(tt)
	if top, ok := root.App().Top(); !ok || top.Kind != app.PageNotices {
		t.Fatalf("the page is %v (%v)", top, ok)
	}
	systemBack(root, tt)
	settle(tt)
	if _, ok := root.App().Top(); ok {
		t.Errorf("the page of the notices stays after the back of the system: %v", root.App().Pages())
	}
	root.openNotices()
	settle(tt)
	envClick(t, tt, "Back")
	settle(tt)
	if _, ok := root.App().Top(); ok || !hasText(tt, "Needs attention") {
		t.Errorf("the way back of the page leaves %v; the frame shows %q", root.App().Pages(), tt.Texts())
	}
}

// What a row of the page says of when it came follows the clock: a notice that was just now does not stay so for an hour. The page
// has one clock for all its rows, which says it again each minute.
func TestTheTimesOfTheNoticesFollowTheClockOfThePage(t *testing.T) {
	clock := newFakeClock()
	fd := newPairDesktop(t)
	fd.desk.clock = clock.Now
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	root.clock = clock.Now
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	root.openNotices()
	settle(tt)
	pairWaitFor(t, tt, "Error · First seen just now")
	timers := tt.Timers()
	for _, c := range []struct {
		add  time.Duration
		want string
	}{
		{30 * time.Second, "Error · First seen just now"},
		{30 * time.Second, "Error · First seen a minute ago"},
		{58 * time.Minute, "Error · First seen 59 minutes ago"},
		{time.Minute, "Error · First seen an hour ago"},
		{47 * time.Hour, "Error · First seen 2 days ago"},
	} {
		clock.Add(c.add)
		tt.Advance(time.Minute)
		if !hasText(tt, c.want) {
			t.Errorf("after %v the page does not say %q; the frame shows %q", c.add, c.want, tt.Texts())
		}
	}
	// One timer for the page, not one for each row.
	if got := tt.Timers(); got > timers {
		t.Errorf("the timers of the window grew from %d to %d as the clock went on", timers, got)
	}
	// The page that was left is kept, hidden, by the router, and its clock stops there, and goes on as the page shows again.
	root.App().Pop()
	settle(tt)
	if got := tt.Timers(); got >= timers {
		t.Errorf("the timer of the page lasts while it is hidden: %d timers, %d with the page", got, timers)
	}
	clock.Add(2 * time.Hour)
	root.openNotices()
	settle(tt)
	if !hasText(tt, "Error · First seen 2 days ago") {
		t.Errorf("the clock is not right as the page shows again; the frame shows %q", tt.Texts())
	}
	if got := tt.Timers(); got != timers {
		t.Errorf("%d timers as the page shows again, want %d", got, timers)
	}
}

// Each state that the page can be in says so: it has nothing to show yet, the computer did not give the notices, the computer is
// older than the phone, nothing has needed attention, and only what is resolved.
func TestThePageOfTheNoticesSaysWhereItStands(t *testing.T) {
	text := func(key string, pairs ...any) string { return i18n.TextIn(i18n.English, key, pairs...) }
	for name, c := range map[string]struct {
		set   func(fd *pairDesktop)
		wants []string
	}{
		"nothing ever": {
			func(fd *pairDesktop) {},
			[]string{text("noticesEmptyTitle"), text("noticesEmptyBody")},
		},
		"a computer that could not say": {
			func(fd *pairDesktop) { fd.desk.fail(http502) },
			[]string{text("noticesLoadError"), noticeText(app.KindUnavailable), "Retry"},
		},
		"a computer that is older": {
			func(fd *pairDesktop) { fd.desk.setOlder() },
			[]string{text("phoneNoticesOld")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			fd := newPairDesktop(t)
			c.set(fd)
			root, tt := noticesPaired(t, fd)
			root.openNotices()
			settle(tt)
			for _, want := range c.wants {
				pairWaitFor(t, tt, want)
			}
			if hasText(tt, "New · 1") || hasText(tt, "Resolved · 1") {
				t.Errorf("a page with no notices lists a group; the frame shows %q", tt.Texts())
			}
			pairSavePicture(t, tt, "notices-page-"+name)
		})
	}
}

// The page does not say that nothing has needed attention before the computer has said it, and a computer that answers
// late is waited for with a sign of it.
func TestThePageOfTheNoticesWaitsForTheComputer(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	release := fd.desk.holdReads()
	t.Cleanup(release)
	root, tt := noticesPaired(t, fd)
	root.openNotices()
	settle(tt)
	pairWaitFor(t, tt, "Loading…")
	if hasText(tt, i18n.TextIn(i18n.English, "noticesEmptyTitle")) {
		t.Errorf("the page says that there is nothing before the computer answered; the frame shows %q", tt.Texts())
	}
	pairSavePicture(t, tt, "notices-page-loading")
	release()
	pairWaitFor(t, tt, "zig@1.0.0 changed")
}

// A page of what is resolved only is open, since it has no other group to give way to.
func TestThePageOfTheNoticesOpensWhatIsResolvedWhenItIsAlone(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	fd.setReport(t)
	gone(t, tt, "zig@1.0.0 changed")
	root.openNotices()
	settle(tt)
	pairWaitFor(t, tt, "Resolved · 1")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	pairWaitFor(t, tt, "These no longer need attention. They are kept for 30 days.")
}

// As a notice leaves the list of the overview, the keyboard focus goes to the button of the next one, and where it was the last, to the
// one before it, and once none is left to the button that opens the page of them: it does not go to nowhere.
func TestTheFocusGoesOnAsANoticeLeavesTheOverview(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Mark zig@1.0.0 changed as read")
	gone(t, tt, "zig@1.0.0 changed")
	if !tt.Focused("Mark deno@1.0.0 changed as read") {
		t.Errorf("the focus is not on the next notice")
	}
	envClick(t, tt, "Mark clang@1.0.0 changed as read")
	gone(t, tt, "clang@1.0.0 changed")
	if !tt.Focused("Mark deno@1.0.0 changed as read") {
		t.Errorf("the focus is not on the notice before the one that was the last")
	}
	envClick(t, tt, "Mark deno@1.0.0 changed as read")
	pairWaitFor(t, tt, "Nothing new. 3 notices that you marked as read still need attention.")
	if !tt.Focused("All notices") {
		t.Errorf("the focus is not on the way to all the notices, which the list that is empty leaves it to")
	}
}

// What the phone says of notices is said again in another language in place, on the overview and on the page, and what the page
// holds (the group of what is resolved, opened) stays: nothing of what it said before is left.
func TestTheNoticesAreSaidInTheLanguageOfThePhone(t *testing.T) {
	zh := func(key string, pairs ...any) string { return i18n.TextIn(i18n.Chinese, key, pairs...) }
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	// The overview, in Chinese.
	speak(tt, i18n.Chinese)
	for _, want := range []string{zh("overviewAttention"), zh("noticesMarkAllRead"), zh("noticesAll")} {
		if !hasText(tt, want) {
			t.Errorf("the overview does not say %q in Chinese; the frame shows %q", want, tt.Texts())
		}
	}
	checkLeftovers(t, tt, i18n.English)
	speak(tt, i18n.English)
	envClick(t, tt, "Mark deno@1.0.0 changed as read")
	pairWaitFor(t, tt, "Marked as read")
	fd.setReport(t, drifted("zig", "error"), drifted("deno", "warn"))
	gone(t, tt, "clang@1.0.0 changed")
	root.openNotices()
	settle(tt)
	pairWaitFor(t, tt, "Resolved · 1")
	envClick(t, tt, "Resolved · 1")
	pairWaitFor(t, tt, "clang@1.0.0 changed")

	speak(tt, i18n.Chinese)
	for _, want := range []string{
		zh("noticesTitle"), zh("noticesSubtitle"), zh("noticesGroupNew", "count", 1), zh("noticesGroupRead", "count", 1),
		zh("noticesGroupResolved", "count", 1), zh("noticesNoteRead"), zh("noticesNoteResolved", "days", 30), zh("noticesMarkAllRead"),
		noticeLine(zh("findingSeverityError"), zh("noticesSeen", "when", zh("noticesAgoNow"))),
		noticeLine(zh("findingSeverityWarning"), zh("noticesReadAt", "when", zh("noticesAgoNow"))),
		noticeLine(zh("findingSeverityNotice"), zh("noticesResolvedAt", "when", zh("noticesAgoNow"))),
	} {
		if !hasText(tt, want) {
			t.Errorf("the page does not say %q in Chinese; the frame shows %q", want, tt.Texts())
		}
	}
	checkLeftovers(t, tt, i18n.English)
	speak(tt, i18n.English)
	for _, want := range []string{"Notices", "New · 1", "Read · 1", "Resolved · 1", "clang@1.0.0 changed"} {
		if !hasText(tt, want) {
			t.Errorf("the page does not say %q in English again; the frame shows %q", want, tt.Texts())
		}
	}
}

// A notice that is marked collapses out of the list on a spring, and the rows after it follow it, a step at a time to their places,
// which draws no layer: the toolkit makes a layer for each transition that a theme draws, and the phone does without (Theme.Transitions).
// Where the system asks for less motion it is gone at once.
func TestAMarkedNoticeCollapsesOutOfTheListAndMakesNoLayer(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "clang@1.0.0 changed")
	// The rows come in one after another as the page is shown, which fades them in (kit.Entrance): the collapse is what is counted.
	tt.Advance(2 * time.Second)
	top := func(text string) float32 {
		box, ok := tt.Find(text)
		if !ok {
			return -1
		}
		return box.Y
	}
	start, layers := top("clang@1.0.0 changed"), tt.Stats().Layers
	if err := tt.Click("Mark zig@1.0.0 changed as read"); err != nil {
		t.Fatal(err)
	}
	var path []float32
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		path = append(path, top("clang@1.0.0 changed"))
	}
	end := path[len(path)-1]
	if end >= start || end < 0 {
		t.Fatalf("the row after the notice that was marked is at %.1f, from %.1f: it did not follow", end, start)
	}
	moving := 0
	for i, y := range path {
		if y > start+0.5 || y < end-0.5 {
			t.Errorf("frame %d: the row is at %.1f, outside its way from %.1f to %.1f", i, y, start, end)
		}
		if y > end+0.5 && y < start-0.5 {
			moving++
		}
		if i > 0 && y > path[i-1]+0.5 {
			t.Errorf("frame %d: the row went back, from %.1f to %.1f", i, path[i-1], y)
		}
	}
	if moving < 2 {
		t.Errorf("the row was seen between its places in %d frames only: %.1f", moving, path)
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the collapse made %d layers, and none may be made", got)
	}
	if hasText(tt, "zig@1.0.0 changed") {
		t.Error("the notice that was marked is still listed once the spring came to rest")
	}
}

func TestAMarkedNoticeGoesAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	if err := tt.Click("Mark zig@1.0.0 changed as read"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if hasText(tt, "zig@1.0.0 changed") {
		t.Errorf("the row stays where nothing moves; the frame shows %q", tt.Texts())
	}
}

// What the notices of the page are about, and what the state of the notices is, and how a line of the page is put together.
func TestWhatTheNoticesAreAboutIsDecidedByTheirData(t *testing.T) {
	snapshot := func(n ...notice.Notice) app.Resource[notice.Snapshot] {
		var res app.Resource[notice.Snapshot]
		res.Succeed(notice.Snapshot{Notices: n})
		return res
	}
	var loading, old, failed app.Resource[notice.Snapshot]
	loading.Begin()
	old.Fail(&remote.APIError{Status: 404})
	failed.Fail(&remote.APIError{Status: 502})
	for name, c := range map[string]struct {
		res  app.Resource[notice.Snapshot]
		want int
	}{
		"some":                     {snapshot(notice.Notice{ID: "system"}), noticesListed},
		"none":                     {snapshot(), noticesNone},
		"a computer that is older": {old, noticesOld},
		"a computer that failed":   {failed, noticesFailed},
		"not read yet":             {loading, noticesLoading},
		"not asked yet":            {app.Resource[notice.Snapshot]{}, noticesLoading},
	} {
		if got := noticesStateOf(c.res); got != c.want {
			t.Errorf("%s: the state is %d, want %d", name, got, c.want)
		}
	}
	// A list that was read is kept where a later read fails.
	kept := snapshot(notice.Notice{ID: "system"})
	kept.Fail(&remote.APIError{Status: 404})
	if got := noticesStateOf(kept); got != noticesListed {
		t.Errorf("a list that was read and then not found is %d, want it kept", got)
	}

	if got := noticeLine("", "Read an hour ago"); got != "Read an hour ago" {
		t.Errorf("%q", got)
	}
	if got := noticeLine("Warning", "First seen just now"); got != "Warning · First seen just now" {
		t.Errorf("%q", got)
	}

	for in, want := range map[time.Time]time.Duration{
		time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC):            time.Minute,
		time.Date(2026, 12, 9, 10, 0, 59, 0, time.UTC):           time.Second,
		time.Date(2026, 12, 9, 10, 0, 30, 500_000_000, time.UTC): 29*time.Second + 500*time.Millisecond,
	} {
		if got := untilNextMinute(in); got != want {
			t.Errorf("from %v the next minute is in %v, want %v", in, got, want)
		}
	}

	finding := notice.Notice{Kind: notice.KindFinding, Finding: &notice.Finding{DoctorFinding: vfox.DoctorFinding{
		ID: vfox.FindingDrift, Sdk: "zig", Version: "1.0.0", Severity: "warn", Message: "m", Fix: []string{"vfox install --reinstall zig@1.0.0"}, Ignored: true,
	}, Action: vfox.ActionReinstall, Alias: "lts"}}
	got := doctorFindingOf(finding)
	if got.Action != remote.ActionReinstall || got.Alias != "lts" || got.Sdk != "zig" || !got.Ignored || len(got.Fix) != 1 {
		t.Errorf("the finding of a notice is %+v", got)
	}
	if request, ok := got.Request(); !ok || request.Operation != remote.RequestInstall || !request.Reinstall {
		t.Errorf("what the finding of a notice runs is %+v (%v)", request, ok)
	}
	if got := doctorFindingOf(notice.Notice{Kind: notice.KindSystem}); got.ID != "" {
		t.Errorf("a notice without a finding has %+v", got)
	}

	targets := noticeTargets{
		projects: func() remote.Projects { return remote.Projects{Projects: []remote.Project{{Path: "/work/app"}}} },
		sdks:     func() []remote.InstalledSdk { return []remote.InstalledSdk{{Name: "Zig"}} },
	}
	finding.State = notice.StateResolved
	for name, c := range map[string]struct {
		n    notice.Notice
		want bool
	}{
		"a project that is listed":          {notice.Notice{Kind: notice.KindProject, Path: "/work/app"}, true},
		"a project that is gone":            {notice.Notice{Kind: notice.KindProject, Path: "/work/gone", State: notice.StateResolved}, false},
		"the SDKs of the system":            {notice.Notice{Kind: notice.KindSystem, State: notice.StateResolved}, true},
		"a finding that needs attention":    {notice.Notice{Kind: notice.KindFinding, State: notice.StateNew, Finding: finding.Finding}, true},
		"a finding of an SDK that is there": {finding, true},
		"a finding of an SDK that is gone": {notice.Notice{Kind: notice.KindFinding, State: notice.StateResolved, Finding: &notice.Finding{
			DoctorFinding: vfox.DoctorFinding{Sdk: "bun"}}}, false},
		"a finding of no SDK that is resolved": {notice.Notice{Kind: notice.KindFinding, State: notice.StateResolved, Finding: &notice.Finding{
			DoctorFinding: vfox.DoctorFinding{ID: "vfox.path"}}}, false},
		"a finding that was lost": {notice.Notice{Kind: notice.KindFinding}, false},
	} {
		if got := targets.opens(c.n); got != c.want {
			t.Errorf("%s: opens %v, want %v", name, got, c.want)
		}
	}

	// The bar of the tabs has the count on the overview and only there, and says what it counts.
	for _, c := range []struct {
		unread int
		badge  int
	}{{0, 0}, {3, 3}} {
		destinations := destinations(c.unread)
		if len(destinations) != 4 || destinations[0].Badge != c.badge || (c.badge > 0) != (destinations[0].BadgeName != "") {
			t.Errorf("the destinations for %d new notices: %+v", c.unread, destinations)
		}
		for _, other := range destinations[1:] {
			if other.Badge != 0 || other.BadgeName != "" {
				t.Errorf("a tab other than the overview has a badge: %+v", other)
			}
		}
	}
	if got := destinations(3)[0].BadgeName; got != "3 new notices" {
		t.Errorf("the badge is named %q", got)
	}
	if pageTitle(app.Page{Kind: app.PageNotices}) != "Notices" || pageSubtitle(app.Page{Kind: app.PageNotices}) == "" || pageSubtitle(app.Page{Kind: app.PageTasks}) != "" {
		t.Errorf("the page of the notices has the title %q and the line %q", pageTitle(app.Page{Kind: app.PageNotices}), pageSubtitle(app.Page{Kind: app.PageNotices}))
	}
}

// The focus goes on to the next notice on the overview also after a visit of the page of the notices, which is kept, hidden,
// with buttons of the same notices.
func TestTheFocusGoesOnOnTheOverviewAfterThePageOfTheNotices(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"), drifted("clang", "info"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "All notices")
	settle(tt)
	envClick(t, tt, "Back")
	settle(tt)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Mark zig@1.0.0 changed as read")
	gone(t, tt, "zig@1.0.0 changed")
	if !tt.Focused("Mark deno@1.0.0 changed as read") {
		t.Error("the focus is not on the button of the next notice")
	}
}
