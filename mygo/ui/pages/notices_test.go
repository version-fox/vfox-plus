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

package pages_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

var noticeNow = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

// snapshotOf makes a snapshot of notices, which the journal of the computer orders: the new ones first.
func snapshotOf(states ...notice.State) notice.Snapshot {
	var snapshot notice.Snapshot
	for i, state := range states {
		n := notice.Notice{ID: fmt.Sprintf("project:/p/%d", i), Kind: notice.KindProject, Severity: notice.SeverityError,
			Path: fmt.Sprintf("/p/%d", i), Name: fmt.Sprintf("p%d", i), Missing: []notice.Missing{{Sdk: "nodejs", Required: "22"}},
			State: state, First: noticeNow.Add(-time.Duration(i+1) * time.Hour)}
		switch state {
		case notice.StateNew:
			snapshot.Unread++
		case notice.StateRead:
			n.Read = noticeNow.Add(-time.Minute)
		case notice.StateResolved:
			n.Resolved = noticeNow.Add(-48 * time.Hour)
		}
		snapshot.Notices = append(snapshot.Notices, n)
	}
	return snapshot
}

// The overview lists the first of the notices that are new, all of them where the person asks, and none that were read or
// are resolved, which are on the page of the notices.
func TestTheOverviewListsTheNoticesThatAreNew(t *testing.T) {
	states := make([]notice.State, 0, 12)
	for range 7 {
		states = append(states, notice.StateNew)
	}
	states = append(states, notice.StateRead, notice.StateRead, notice.StateResolved)
	snapshot := snapshotOf(states...)

	list := pages.OverviewOf(snapshot, false)
	if len(list.Shown) != pages.OverviewShown || list.Unread != 7 || list.Hidden != 2 || list.Read != 2 || list.Resolved != 1 {
		t.Fatalf("%+v", list)
	}
	for i, n := range list.Shown {
		if n.State != notice.StateNew || n.ID != snapshot.Notices[i].ID {
			t.Errorf("%d: %+v", i, n)
		}
	}
	all := pages.OverviewOf(snapshot, true)
	if len(all.Shown) != 7 || all.Hidden != 0 || all.Unread != 7 {
		t.Errorf("%+v", all)
	}
	if few := pages.OverviewOf(snapshotOf(notice.StateNew, notice.StateNew), false); len(few.Shown) != 2 || few.Hidden != 0 {
		t.Errorf("%+v", few)
	}
}

// What the section says where it lists nothing tells nothing new from what is read and still needs attention.
func TestTheOverviewSaysWhyItListsNothing(t *testing.T) {
	text := textIn(t, i18n.English)
	for name, c := range map[string]struct {
		snapshot notice.Snapshot
		want     string
	}{
		"nothing at all":          {notice.Snapshot{}, "Nothing needs attention."},
		"only what is resolved":   {snapshotOf(notice.StateResolved, notice.StateResolved), "Nothing needs attention."},
		"one that was read":       {snapshotOf(notice.StateRead), "Nothing new. 1 notice that you marked as read still needs attention."},
		"some that were read":     {snapshotOf(notice.StateRead, notice.StateRead, notice.StateResolved), "Nothing new. 2 notices that you marked as read still need attention."},
		"one that is new, and it": {snapshotOf(notice.StateNew, notice.StateRead), ""},
	} {
		if got := pages.OverviewOf(c.snapshot, false).Empty(text); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	zh := textIn(t, i18n.SimplifiedChinese)
	if got := pages.OverviewOf(snapshotOf(notice.StateRead, notice.StateRead), false).Empty(zh); got != "没有新事项。你标为已读的 2 项仍需处理。" {
		t.Errorf("%q", got)
	}
}

// The page groups the notices by where they stand, in this order, and says how a notice gets into each and out of it.
func TestThePageGroupsTheNotices(t *testing.T) {
	text := textIn(t, i18n.English)
	groups := pages.Groups(text, snapshotOf(notice.StateNew, notice.StateNew, notice.StateRead, notice.StateResolved, notice.StateResolved, notice.StateResolved))
	if len(groups) != 3 {
		t.Fatalf("%+v", groups)
	}
	want := []struct {
		state       notice.State
		title, note string
		count       int
	}{
		{notice.StateNew, "New · 2", "", 2},
		{notice.StateRead, "Read · 1", "You marked these as read. They turn new again when there is news about them.", 1},
		{notice.StateResolved, "Resolved · 3", "These no longer need attention. They are kept for 30 days.", 3},
	}
	for i, w := range want {
		if g := groups[i]; g.State != w.state || g.Title != w.title || g.Note != w.note || len(g.Notices) != w.count {
			t.Errorf("%d: %+v", i, g)
		}
	}
	// A group that has none is not there.
	groups = pages.Groups(text, snapshotOf(notice.StateResolved))
	if len(groups) != 1 || groups[0].State != notice.StateResolved {
		t.Errorf("%+v", groups)
	}
	if got := pages.Groups(text, notice.Snapshot{}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// Each kind of notice says what it is about, in the words of the catalogues.
func TestEachKindOfNoticeSaysWhatItIsAbout(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	missing := []notice.Missing{{Sdk: "nodejs", Required: "22"}, {Sdk: "maven", Required: "3.9.16"}, {Sdk: "go", Required: "1.27"}, {Sdk: "java", Required: "21"}, {Sdk: "zig", Required: "0.16"}}
	project := notice.Notice{Kind: notice.KindProject, Name: "api", Missing: missing}
	system := notice.Notice{Kind: notice.KindSystem, Found: 3}
	drift := notice.Notice{Kind: notice.KindFinding, Severity: "warn", Finding: &notice.Finding{DoctorFinding: vfox.DoctorFinding{
		ID: vfox.FindingDrift, Sdk: "flutter", Version: "3.47.7", Severity: "warn", Message: "flutter changed"}}}
	unknown := notice.Notice{Kind: notice.KindFinding, Severity: "error", Finding: &notice.Finding{DoctorFinding: vfox.DoctorFinding{
		ID: "something.new", Severity: "error", Message: "vfox says so"}}}
	bare := notice.Notice{Kind: notice.KindFinding, Severity: "info", Finding: &notice.Finding{DoctorFinding: vfox.DoctorFinding{ID: "something.else", Severity: "info"}}}
	for name, c := range map[string]struct {
		n                           notice.Notice
		title, detail, zhTitle, zhD string
	}{
		"a project":               {project, "api: 5 versions are missing", "nodejs 22, maven 3.9.16, go 1.27 +2", "api 缺少 5 个版本", "nodejs 22、maven 3.9.16、go 1.27 +2"},
		"the SDKs of the system":  {system, "3 SDKs not managed by vfox", "", "3 个 SDK 未由 vfox 管理", ""},
		"a finding of a check":    {drift, "flutter@3.47.7 changed", "Warning", "flutter@3.47.7 有改动", "警告"},
		"a check without words":   {unknown, "vfox says so", "Error", "vfox says so", "错误"},
		"a finding with no words": {bare, "something.else", "Notice", "something.else", "提示"},
	} {
		if got := pages.Title(en, c.n); got != c.title {
			t.Errorf("%s: title %q, want %q", name, got, c.title)
		}
		if got := pages.Detail(en, c.n); got != c.detail {
			t.Errorf("%s: detail %q, want %q", name, got, c.detail)
		}
		if got := pages.Title(zh, c.n); got != c.zhTitle {
			t.Errorf("%s: 标题 %q, want %q", name, got, c.zhTitle)
		}
		if got := pages.Detail(zh, c.n); got != c.zhD {
			t.Errorf("%s: 详情 %q, want %q", name, got, c.zhD)
		}
	}
	// Few versions are named all, and one more is no "+1": the row names it too.
	four := notice.Notice{Kind: notice.KindProject, Name: "a", Missing: missing[:4]}
	if got := pages.Detail(en, four); got != "nodejs 22, maven 3.9.16, go 1.27, java 21" {
		t.Errorf("%q", got)
	}
}

// How long ago something was, as the page says it, and the line of each state.
func TestTheTimesOfTheNoticesAreSaidAsHowLongAgo(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	for _, c := range []struct {
		ago      time.Duration
		en, zhCN string
	}{
		{-time.Hour, "just now", "刚刚"},
		{0, "just now", "刚刚"},
		{59 * time.Second, "just now", "刚刚"},
		{time.Minute, "a minute ago", "1 分钟前"},
		{59 * time.Minute, "59 minutes ago", "59 分钟前"},
		{time.Hour, "an hour ago", "1 小时前"},
		{23*time.Hour + 59*time.Minute, "23 hours ago", "23 小时前"},
		{24 * time.Hour, "yesterday", "昨天"},
		{47 * time.Hour, "yesterday", "昨天"},
		{48 * time.Hour, "2 days ago", "2 天前"},
		{400 * 24 * time.Hour, "400 days ago", "400 天前"},
	} {
		if got := pages.Ago(en, noticeNow, noticeNow.Add(-c.ago)); got != c.en {
			t.Errorf("%v: %q, want %q", c.ago, got, c.en)
		}
		if got := pages.Ago(zh, noticeNow, noticeNow.Add(-c.ago)); got != c.zhCN {
			t.Errorf("%v: %q, want %q", c.ago, got, c.zhCN)
		}
	}
	snapshot := snapshotOf(notice.StateNew, notice.StateRead, notice.StateResolved)
	for i, want := range []string{"First seen an hour ago", "Read a minute ago", "Resolved 2 days ago"} {
		if got := pages.When(en, noticeNow, snapshot.Notices[i]); got != want {
			t.Errorf("%d: %q, want %q", i, got, want)
		}
	}
	if got := pages.When(zh, noticeNow, snapshot.Notices[2]); got != "2 天前已解决" {
		t.Errorf("%q", got)
	}
}

// What the snack bar says after notices were marked, and what the button that marks one is called.
func TestWhatMarkingNoticesSays(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	for _, c := range []struct {
		read     bool
		count    int
		en, zhCN string
	}{
		{true, 1, "Marked as read", "已标为已读"},
		{true, 4, "4 marked as read", "已将 4 项标为已读"},
		{false, 1, "Marked as unread", "已标为未读"},
		{false, 3, "3 marked as unread", "已将 3 项标为未读"},
	} {
		if got := pages.Marked(en, c.read, c.count); got != c.en {
			t.Errorf("%v %d: %q", c.read, c.count, got)
		}
		if got := pages.Marked(zh, c.read, c.count); got != c.zhCN {
			t.Errorf("%v %d: %q", c.read, c.count, got)
		}
	}
	project := snapshotOf(notice.StateNew).Notices[0]
	if got := pages.MarkName(en, true, project); got != "Mark p0 as read" {
		t.Errorf("%q", got)
	}
	if got := pages.MarkName(zh, false, project); got != "将 p0 标为未读" {
		t.Errorf("%q", got)
	}
	// A notice that has no name of its own is called by what it says.
	system := notice.Notice{Kind: notice.KindSystem, Found: 2}
	if got := pages.MarkName(en, true, system); got != "Mark 2 SDKs not managed by vfox as read" {
		t.Errorf("%q", got)
	}
	for count, want := range map[int]int{0: 0, 7: 7, 99: 99, 100: 99, 5000: 99} {
		if got := pages.BadgeCount(notice.Snapshot{Unread: count}); got != want {
			t.Errorf("%d unread: badge %d, want %d", count, got, want)
		}
	}
}
