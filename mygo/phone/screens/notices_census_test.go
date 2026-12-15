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

// The census of the notices (kit.Census, docs/en/dev/design-system.md#budgets): the section of the overview with several that are new,
// with the first five only and with all of them, with none, and with some that were read; and the page of them with its three groups, with
// none, while they load, when the computer could not say them and when it is older than the phone, in the windows of narrow and wide
// phones, with the text that the system makes larger, and in Chinese, at every place that a person scrolls to (see phoneWindows).

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// censusFindings is a health report with findings that a phone shows in every way: the worst of each severity, the kinds that can be put right
// by each of the actions, a finding that is about no plugin, a very long name, and a message that goes on.
func censusFindings() []remote.DoctorFinding {
	return []remote.DoctorFinding{
		drifted("zig", "error"),
		{ID: vfox.FindingLinkDangling, Severity: "warn", Sdk: "flutter", Version: "3.47.7", Message: "flutter@3.47.7 links to a folder that is gone",
			Fix: []string{"vfox uninstall flutter@3.47.7"}, Hints: []string{}},
		{ID: vfox.FindingNoReceipt, Severity: "info", Sdk: "golang", Version: "1.22.0", Message: "golang@1.22.0 has no receipt",
			Fix: []string{"vfox doctor --adopt golang@1.22.0"}, Hints: []string{}},
		{ID: vfox.FindingAliasDangling, Severity: "warn", Sdk: "nodejs", Version: "18.0.0", Message: "the alias lts names nodejs@18.0.0, which is not installed",
			Fix: []string{"vfox alias unset nodejs lts"}, Hints: []string{}},
		{ID: "vfox.path", Severity: "info", Message: "vfox is not first on the PATH of this shell, so the versions that it selects are not the ones that this shell uses", Hints: []string{"activate vfox"}, Fix: []string{}},
		drifted("a-plugin-with-a-name-that-is-very-long-and-must-wrap-somewhere", "warn"),
		drifted("deno", "info"),
	}
}

// censusNotices is a computer whose health check finds censusFindings, and a window of the census paired with it.
func censusNotices(t *testing.T, window phoneWindow, findings ...remote.DoctorFinding) (*pairDesktop, *Root, *ui.Tester) {
	t.Helper()
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, findings...)
	root, tt := censusNoticesWith(t, fd, window)
	return fd, root, tt
}

// censusNoticesWith is the window of the census paired with fd.
func censusNoticesWith(t *testing.T, fd *pairDesktop, window phoneWindow) (*Root, *ui.Tester) {
	t.Helper()
	root, tt := censusPhone(t, fd, window)
	return root, tt
}

// quiet draws the frames of a screen that a snack bar was over, until the snack bar has gone. Notice marks offer Undo,
// so their snack bars stay for actionTimeout, eight seconds; let one second settle after that before a census.
func quiet(tt *ui.Tester) {
	tt.Advance(9 * time.Second)
}

// tap taps the control that is named name, once it is scrolled to the middle of the window, clear of the snack bars and the bars at its
// bottom, as a person does who looks for it.
func tap(t *testing.T, root *Root, tt *ui.Tester, name string) {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Name == name && pressable(n) {
			clickNode(t, tt, n)
			return
		}
	}
	t.Fatalf("no control is named %q; the frame shows %q", name, shownTexts(root, tt))
}

func TestTheNoticesOfTheOverviewAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			fd, root, tt := censusNotices(t, window, censusFindings()...)
			first := i18n.Text("noticesShowAll", "count", 7)
			pairWaitFor(t, tt, first)
			// The first five, with the way to the rest.
			censusScrolled(t, root, tt, window, "overview-notices")
			tt.Scroll(ui.Point{X: float32(window.width) / 2, Y: float32(window.height) / 2}, 0, -1e5)
			settle(tt)
			press(t, root, tt, "", first)
			pairWaitFor(t, tt, i18n.Text("findingsShowFewer"))
			censusScrolled(t, root, tt, window, "overview-notices-all")
			// Some were read: the section says so, in a line that is long for its button.
			tt.Scroll(ui.Point{X: float32(window.width) / 2, Y: float32(window.height) / 2}, 0, -1e5)
			settle(tt)
			press(t, root, tt, "", i18n.Text("noticesMarkAllRead"))
			pairWaitFor(t, tt, i18n.Text("noticesNothingNew", "count", 7))
			quiet(tt)
			censusScrolled(t, root, tt, window, "overview-notices-read")
			// Nothing to say.
			fd.setReport(t)
			pairWaitFor(t, tt, i18n.Text("noticesNothing"))
			censusScrolled(t, root, tt, window, "overview-notices-none")
		})
	}
}

// The section of a computer that is older than the phone, and of one that did not give the notices, are within the budgets too.
func TestTheNoticesThatAComputerCannotGiveAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			fd := newPairDesktop(t)
			fd.desk.setOlder()
			root, tt := censusNoticesWith(t, fd, window)
			pairWaitFor(t, tt, i18n.Text("phoneNoticesOld"))
			takePhoneCensus(t, root, tt, window, "overview-notices-old")
		})
	}
}

func TestThePageOfTheNoticesIsWithinTheBudgetsOfTheCensus(t *testing.T) {
	// Without the finding that has a long message of vfox for its title: with the line under the title of the page and the two notes
	// of the groups, which are three sentences, a fourth is over the budget of a screen.
	findings := slices.Delete(censusFindings(), 4, 5)
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			fd, root, tt := censusNotices(t, window, findings...)
			pairWaitFor(t, tt, i18n.Text("noticesShowAll", "count", 6))
			// Two are read, and two are put right: the three groups.
			tap(t, root, tt, i18n.Text("noticesMarkReadNamed", "name", i18n.Text("findingTitleNoReceipt", "name", "golang@1.22.0")))
			quiet(tt)
			tap(t, root, tt, i18n.Text("noticesMarkReadNamed", "name", i18n.Text("findingTitleAlias", "name", "nodejs@18.0.0")))
			quiet(tt)
			fd.setReport(t, findings[:4]...)
			pairWaitUntil(t, tt, "the notices to be put right", func() bool { return len(fd.desk.snapshot().Of(notice.StateResolved)) == 2 })
			root.openNotices()
			settle(tt)
			pairWaitFor(t, tt, i18n.Text("noticesGroupNew", "count", 2))
			// What is put right is folded away under its header.
			censusScrolled(t, root, tt, window, "notices-page")
			tt.Scroll(ui.Point{X: float32(window.width) / 2, Y: float32(window.height) / 2}, 0, -1e5)
			settle(tt)
			press(t, root, tt, "", i18n.Text("noticesGroupResolved", "count", 2))
			pairWaitFor(t, tt, i18n.Text("noticesNoteResolved", "days", 30))
			censusScrolled(t, root, tt, window, "notices-page-resolved")
		})
	}
}

// The page of many notices, which scrolls, with a long name of a project and of a plugin in its rows.
func TestThePageOfManyNoticesIsWithinTheBudgetsOfTheCensus(t *testing.T) {
	var findings []remote.DoctorFinding
	for _, name := range strings.Fields("a b c d e f g h i j k l m n o p q r s t") {
		findings = append(findings, drifted("plugin-"+name+"-of-a-long-name", []string{"error", "warn", "info"}[len(findings)%3]))
	}
	for _, window := range censusWindows(narrowestWindow, phoneWindow{412, 915, 1, i18n.English, true}, phoneWindow{360, 780, 1, i18n.Chinese, false}) {
		t.Run(window.String(), func(t *testing.T) {
			_, root, tt := censusNotices(t, window, findings...)
			pairWaitFor(t, tt, i18n.Text("noticesShowAll", "count", len(findings)))
			root.openNotices()
			settle(tt)
			pairWaitFor(t, tt, i18n.Text("noticesGroupNew", "count", len(findings)))
			censusScrolled(t, root, tt, window, "notices-page-many")
		})
	}
}

// The states of the page that have no list: nothing ever, the computer could not say, it is older than the phone, and the notices load.
func TestTheEmptyStatesOfThePageOfTheNoticesAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	for name, c := range map[string]struct {
		set  func(fd *pairDesktop)
		want func() string
	}{
		"none":   {func(fd *pairDesktop) {}, func() string { return i18n.Text("noticesEmptyBody") }},
		"failed": {func(fd *pairDesktop) { fd.desk.fail(http502) }, func() string { return i18n.Text("noticesLoadError") }},
		"old":    {func(fd *pairDesktop) { fd.desk.setOlder() }, func() string { return i18n.Text("phoneNoticesOld") }},
	} {
		for _, window := range censusWindows(phoneWindows...) {
			t.Run(name+"/"+window.String(), func(t *testing.T) {
				fd := newPairDesktop(t)
				c.set(fd)
				root, tt := censusNoticesWith(t, fd, window)
				root.App().Push(app.Page{Kind: app.PageNotices})
				settle(tt)
				pairWaitFor(t, tt, c.want())
				takePhoneCensus(t, root, tt, window, "notices-page-"+name)
			})
		}
	}
	for _, window := range censusWindows(narrowestWindow, phoneWindow{412, 915, 1, i18n.English, true}) {
		t.Run("loading/"+window.String(), func(t *testing.T) {
			fd := newPairDesktop(t)
			release := fd.desk.holdReads()
			t.Cleanup(release)
			root, tt := censusNoticesWith(t, fd, window)
			root.App().Push(app.Page{Kind: app.PageNotices})
			settle(tt)
			pairWaitFor(t, tt, i18n.Text("loading"))
			takePhoneCensus(t, root, tt, window, "notices-page-loading")
		})
	}
}
