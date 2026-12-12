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

package notice_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

var start = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

// at is a moment that many minutes after the start of the tests.
func at(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }

func project(folder string, missing ...string) notice.Item {
	var versions []notice.Missing
	for _, m := range missing {
		sdk, required, _ := strings.Cut(m, " ")
		versions = append(versions, notice.Missing{Sdk: sdk, Required: required})
	}
	return notice.ProjectItem(folder, folder[strings.LastIndex(folder, "/")+1:], versions)
}

func finding(id, sdk, version, severity, message string) notice.Item {
	return notice.FindingItem(vfox.DoctorFinding{ID: id, Sdk: sdk, Version: version, Severity: severity, Message: message})
}

// states lists the notices of the snapshot as `id=state`.
func states(j *notice.Journal) []string {
	var listed []string
	for _, n := range j.Snapshot().Notices {
		listed = append(listed, fmt.Sprintf("%s=%s", n.ID, n.State))
	}
	return listed
}

func nobody(notice.Entry) bool { return false }

// A notice that appears is new, from the moment that a source lists it; the same thing listed again changes nothing.
func TestANoticeAppearsOnceAndStaysNew(t *testing.T) {
	j := notice.NewJournal(nil)
	if got := j.Snapshot(); len(got.Notices) != 0 || got.Unread != 0 {
		t.Fatalf("an empty journal has %+v", got)
	}
	changes := j.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22")}, nobody)
	if !changes.Shown || !changes.Stored {
		t.Errorf("a new notice changes what is shown and kept: %+v", changes)
	}
	snapshot := j.Snapshot()
	if snapshot.Unread != 1 || len(snapshot.Notices) != 1 {
		t.Fatalf("%+v", snapshot)
	}
	one := snapshot.Notices[0]
	if one.State != notice.StateNew || !one.First.Equal(at(0)) || one.Name != "api" || one.Severity != notice.SeverityError {
		t.Errorf("%+v", one)
	}
	if again := j.Observe(at(5), []notice.Item{project("/p/api", "nodejs 22")}, nobody); again.Shown || again.Stored {
		t.Errorf("the same notice again changes nothing: %+v", again)
	}
	if first := j.Snapshot().Notices[0].First; !first.Equal(at(0)) {
		t.Errorf("it appeared at %v", first)
	}
}

// Marking a notice as read takes it from what is new, and the notice stays where it was while it needs attention.
func TestAReadNoticeIsNoLongerNew(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22"), finding("sdk.drift", "go", "1.27.0", "warn", "changed")}, nobody)
	if got := j.Read(at(1), "project:/p/api", "no-such-notice"); !slices.Equal(got, []string{"project:/p/api"}) {
		t.Fatalf("it marked %q", got)
	}
	want := []string{"finding:sdk.drift:go@1.27.0=new", "project:/p/api=read"}
	if got := states(j); !slices.Equal(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
	snapshot := j.Snapshot()
	if snapshot.Unread != 1 || !snapshot.Notices[1].Read.Equal(at(1)) {
		t.Errorf("%+v", snapshot)
	}
	// What was read is not read twice, and what is not there cannot be read.
	if got := j.Read(at(2), "project:/p/api"); len(got) != 0 {
		t.Errorf("read twice: %q", got)
	}
	if got := j.Unread("finding:sdk.drift:go@1.27.0"); len(got) != 0 {
		t.Errorf("a notice that is new is no read one: %q", got)
	}
	// Putting it back is what undoes the mark.
	if got := j.Unread("project:/p/api"); !slices.Equal(got, []string{"project:/p/api"}) {
		t.Fatalf("it put back %q", got)
	}
	if j.Snapshot().Unread != 2 {
		t.Errorf("%+v", j.Snapshot())
	}
}

// Every notice that is new is read at once by ReadAll, and the IDs that it gives are those that Unread puts back.
func TestReadAllAndItsUndo(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/a", "go 1.27"), project("/p/b", "go 1.26"), notice.SystemItem(2)}, nobody)
	j.Read(at(1), "project:/p/b")
	marked := j.ReadAll(at(2))
	if !slices.Equal(marked, []string{"project:/p/a", "system"}) {
		t.Fatalf("it marked %q, but not the one that was read before", marked)
	}
	if j.Snapshot().Unread != 0 {
		t.Errorf("%+v", j.Snapshot())
	}
	j.Unread(marked...)
	want := []string{"project:/p/a=new", "system=new", "project:/p/b=read"}
	if got := states(j); !slices.Equal(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
}

// A notice that was read is new again when it says something that it did not say then, and not when it says less.
func TestAReadNoticeIsNewAgainOnlyForNews(t *testing.T) {
	t.Run("the versions that a project misses", func(t *testing.T) {
		j := notice.NewJournal(nil)
		j.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22", "go 1.27")}, nobody)
		j.Read(at(1), "project:/p/api")
		// One of them is installed: less is no news, and the notice says it now.
		j.Observe(at(2), []notice.Item{project("/p/api", "nodejs 22")}, nobody)
		if got := j.Snapshot().Notices[0]; got.State != notice.StateRead || len(got.Missing) != 1 || got.Missing[0].Sdk != "nodejs" {
			t.Errorf("%+v", got)
		}
		// Another one goes missing: that is news.
		j.Observe(at(3), []notice.Item{project("/p/api", "nodejs 22", "python 3.14")}, nobody)
		if got := j.Snapshot().Notices[0]; got.State != notice.StateNew || !got.Read.IsZero() || !got.First.Equal(at(0)) {
			t.Errorf("%+v", got)
		}
	})
	t.Run("the SDKs of the system", func(t *testing.T) {
		j := notice.NewJournal(nil)
		j.Observe(at(0), []notice.Item{notice.SystemItem(3)}, nobody)
		j.Read(at(1), "system")
		j.Observe(at(2), []notice.Item{notice.SystemItem(2)}, nobody)
		if got := j.Snapshot().Notices[0]; got.State != notice.StateRead || got.Found != 2 {
			t.Errorf("fewer: %+v", got)
		}
		j.Observe(at(3), []notice.Item{notice.SystemItem(4)}, nobody)
		if got := j.Snapshot().Notices[0]; got.State != notice.StateNew || got.Found != 4 {
			t.Errorf("more: %+v", got)
		}
	})
	t.Run("how bad a finding is", func(t *testing.T) {
		j := notice.NewJournal(nil)
		j.Observe(at(0), []notice.Item{finding("path.shadowed", "", "", "error", "shadowed")}, nobody)
		id := "finding:path.shadowed:@"
		j.Read(at(1), id)
		j.Observe(at(2), []notice.Item{finding("path.shadowed", "", "", "warn", "shadowed")}, nobody)
		if got := j.Snapshot().Notices[0]; got.State != notice.StateRead || got.Severity != "warn" {
			t.Errorf("a finding that is less severe is no news: %+v", got)
		}
		j.Unread(id)
		j.Read(at(3), id)
		j.Observe(at(4), []notice.Item{finding("path.shadowed", "", "", "error", "shadowed")}, nobody)
		if got := j.Snapshot().Notices[0]; got.State != notice.StateNew {
			t.Errorf("one that is worse is news: %+v", got)
		}
	})
	t.Run("what a finding says", func(t *testing.T) {
		j := notice.NewJournal(nil)
		j.Observe(at(0), []notice.Item{finding("sdk.drift", "flutter", "3.30.0", "warn", "head changed")}, nobody)
		id := "finding:sdk.drift:flutter@3.30.0"
		j.Read(at(1), id)
		j.Observe(at(2), []notice.Item{finding("sdk.drift", "flutter", "3.30.0", "warn", "head changed")}, nobody)
		if got := j.Snapshot().Notices[0].State; got != notice.StateRead {
			t.Errorf("the same finding: %v", got)
		}
		j.Observe(at(3), []notice.Item{finding("sdk.drift", "flutter", "3.30.0", "warn", "head and channel changed")}, nobody)
		if got := j.Snapshot().Notices[0].State; got != notice.StateNew {
			t.Errorf("another message: %v", got)
		}
	})
}

// A notice that no source lists any more is resolved, and stays in the journal for a while; one that is resolved is no longer
// to be read, and counts for no unread notice.
func TestANoticeThatNoSourceListsIsResolved(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22"), project("/p/web", "go 1.27")}, nobody)
	j.Read(at(1), "project:/p/web")
	changes := j.Observe(at(10), []notice.Item{project("/p/api", "nodejs 22")}, nobody)
	if !changes.Shown || !changes.Stored {
		t.Errorf("resolving changes what is shown and kept: %+v", changes)
	}
	want := []string{"project:/p/api=new", "project:/p/web=resolved"}
	if got := states(j); !slices.Equal(got, want) {
		t.Fatalf("states %q, want %q", got, want)
	}
	gone := j.Snapshot().Notices[1]
	if !gone.Resolved.Equal(at(10)) || !gone.Read.Equal(at(1)) || j.Snapshot().Unread != 1 {
		t.Errorf("%+v", j.Snapshot())
	}
	if got := j.Read(at(11), "project:/p/web"); len(got) != 0 {
		t.Errorf("a resolved notice was read: %q", got)
	}
	// What does not need attention any more is not resolved again.
	if again := j.Observe(at(20), []notice.Item{project("/p/api", "nodejs 22")}, nobody); again.Shown || again.Stored {
		t.Errorf("%+v", again)
	}
}

// A source that has not said what it finds, such as a health check that is read again, leaves what it listed as it is.
func TestANoticeOfASourceThatHasNotSaidIsLeftAlone(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{finding("sdk.drift", "go", "1.27.0", "warn", "changed"), project("/p/api", "nodejs 22")}, nobody)
	findings := func(e notice.Entry) bool { return e.Kind == notice.KindFinding }
	if changes := j.Observe(at(5), []notice.Item{project("/p/api", "nodejs 22")}, findings); changes.Shown || changes.Stored {
		t.Errorf("the finding is left as it is: %+v", changes)
	}
	want := []string{"project:/p/api=new", "finding:sdk.drift:go@1.27.0=new"}
	if got := states(j); !slices.Equal(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
	// Once the source says that it finds nothing, it is resolved.
	j.Observe(at(6), []notice.Item{project("/p/api", "nodejs 22")}, nobody)
	if got := j.Snapshot().Notices[1]; got.State != notice.StateResolved || !got.Resolved.Equal(at(6)) {
		t.Errorf("%+v", got)
	}
}

// What stopped to need attention and comes back is another occurrence: it is new, and what was read of the one before is
// not read of it.
func TestANoticeThatComesBackIsNew(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22")}, nobody)
	j.Read(at(1), "project:/p/api")
	j.Observe(at(2), nil, nobody)
	j.Observe(at(30), []notice.Item{project("/p/api", "nodejs 22")}, nobody)
	got := j.Snapshot().Notices
	if len(got) != 1 || got[0].State != notice.StateNew || !got[0].First.Equal(at(30)) || !got[0].Read.IsZero() || !got[0].Resolved.IsZero() {
		t.Errorf("%+v", got)
	}
}

// What an earlier run kept is not shown until a source lists it, or says that it does not: a problem that the person put
// right while the application did not run is resolved and does not need attention; one that is still there is where it was, as
// read as it was, with the time that it appeared at.
func TestWhatAnEarlierRunKeptIsCheckedBeforeItShows(t *testing.T) {
	first := notice.NewJournal(nil)
	first.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22"), project("/p/web", "go 1.27"), finding("sdk.drift", "go", "1.27.0", "warn", "changed")}, nobody)
	first.Read(at(1), "project:/p/api")

	j := notice.NewJournal(first.Entries())
	if got := j.Snapshot(); len(got.Notices) != 0 || got.Unread != 0 {
		t.Fatalf("what was kept shows before a source says it: %+v", got)
	}
	// The projects are read; the health check is not yet.
	findings := func(e notice.Entry) bool { return e.Kind == notice.KindFinding }
	j.Observe(at(100), []notice.Item{project("/p/api", "nodejs 22")}, findings)
	want := []string{"project:/p/api=read", "project:/p/web=resolved"}
	if got := states(j); !slices.Equal(got, want) {
		t.Fatalf("states %q, want %q", got, want)
	}
	if got := j.Snapshot().Notices[0]; !got.First.Equal(at(0)) || !got.Read.Equal(at(1)) {
		t.Errorf("%+v", got)
	}
	if got := j.Snapshot().Notices[1]; !got.Resolved.Equal(at(100)) {
		t.Errorf("%+v", got)
	}
	// The health check says that it finds it still.
	j.Observe(at(101), []notice.Item{project("/p/api", "nodejs 22"), finding("sdk.drift", "go", "1.27.0", "warn", "changed")}, nobody)
	if got := states(j); !slices.Contains(got, "finding:sdk.drift:go@1.27.0=new") {
		t.Errorf("states %q", got)
	}
}

// The notices that need attention come before those that stopped to, the new before the read, the worst first and the order in
// which the sources listed them within a severity; the resolved ones come newest first.
func TestTheOrderOfTheNotices(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/old", "go 1"), finding("a", "x", "1", "info", "m")}, nobody)
	j.Observe(at(1), nil, nobody)
	j.Observe(at(2), []notice.Item{
		project("/p/a", "go 1.27"),
		notice.SystemItem(1),
		finding("sdk.drift", "go", "1", "warn", "w"),
		finding("sdk.no-receipt", "node", "2", "error", "e"),
		finding("alias.dangling", "node", "", "info", "i"),
		project("/p/b", "node 1"),
	}, nobody)
	j.Read(at(3), "project:/p/a")
	want := []string{
		"finding:sdk.no-receipt:node@2=new", "project:/p/b=new", "finding:sdk.drift:go@1=new", "system=new",
		"finding:alias.dangling:node@=new",
		"project:/p/a=read",
		"finding:a:x@1=resolved", "project:/p/old=resolved",
	}
	if got := states(j); !slices.Equal(got, want) {
		t.Errorf("states\n%q, want\n%q", got, want)
	}
	// What went later comes first among those that went; those that went together by their IDs.
	j.Observe(at(4), []notice.Item{project("/p/a", "go 1.27")}, nobody)
	want = []string{
		"project:/p/a=read",
		"finding:alias.dangling:node@=resolved", "finding:sdk.drift:go@1=resolved", "finding:sdk.no-receipt:node@2=resolved",
		"project:/p/b=resolved", "system=resolved",
		"finding:a:x@1=resolved", "project:/p/old=resolved",
	}
	if got := states(j); !slices.Equal(got, want) {
		t.Errorf("states\n%q, want\n%q", got, want)
	}
}

// The notices that stopped to need attention are kept for a month, and no more than the journal keeps; the ones that need
// attention are never dropped.
func TestTheJournalDropsWhatIsOld(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/old", "go 1"), project("/p/new", "go 2"), project("/p/live", "go 3")}, nobody)
	j.Observe(at(1), []notice.Item{project("/p/live", "go 3")}, nobody)
	month := notice.KeepResolved
	if changes := j.Observe(at(1).Add(month), []notice.Item{project("/p/live", "go 3")}, nobody); changes.Stored {
		t.Errorf("a notice that is exactly a month old is kept: %+v", changes)
	}
	changes := j.Observe(at(2).Add(month), []notice.Item{project("/p/live", "go 3")}, nobody)
	if !changes.Stored || !changes.Shown {
		t.Errorf("dropping changes what is kept: %+v", changes)
	}
	if got := states(j); !slices.Equal(got, []string{"project:/p/live=new"}) {
		t.Errorf("states %q", got)
	}

	// No more than the journal keeps, the oldest first, and the notices that need attention stay whatever their number.
	many := notice.NewJournal(nil)
	var items []notice.Item
	for i := range notice.MaxEntries + 20 {
		items = append(items, project(fmt.Sprintf("/p/%03d", i), "go 1"))
	}
	many.Observe(at(0), items, nobody)
	if len(many.Snapshot().Notices) != len(items) {
		t.Fatalf("the notices that need attention were dropped: %d", len(many.Snapshot().Notices))
	}
	for i := range 40 {
		many.Observe(at(1+i), items[:len(items)-1-i], nobody)
	}
	got := many.Snapshot().Notices
	if len(got) > notice.MaxEntries || got[len(got)-1].State != notice.StateResolved {
		t.Errorf("%d notices kept, the last of them %v", len(got), got[len(got)-1].State)
	}
	var oldest time.Time
	for _, n := range got {
		if n.State == notice.StateResolved && (oldest.IsZero() || n.Resolved.Before(oldest)) {
			oldest = n.Resolved
		}
	}
	if !oldest.After(at(1)) {
		t.Errorf("the oldest of what was resolved was not dropped first: %v", oldest)
	}
}

// A check that tells of each folder by itself has findings of one version that are alike but for it: each keeps its own
// mark, whichever of them goes.
func TestTheFindingsOfTwoFoldersAreToldApart(t *testing.T) {
	shadowed := func(directory string) notice.Item {
		return notice.FindingItem(vfox.DoctorFinding{ID: vfox.FindingPathShadowed, Severity: "warn", Sdk: "java", Version: "21",
			Message: directory + " runs instead", Detail: map[string]string{"directory": directory}})
	}
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{shadowed("/opt/a"), shadowed("/opt/b")}, nobody)
	j.Read(at(1), shadowed("/opt/a").ID, shadowed("/opt/b").ID)
	j.Observe(at(2), []notice.Item{shadowed("/opt/b")}, nobody)
	states := map[string]notice.State{}
	for _, n := range j.Snapshot().Notices {
		states[n.ID] = n.State
	}
	want := map[string]notice.State{
		"finding:path.shadowed:java@21:/opt/a": notice.StateResolved,
		"finding:path.shadowed:java@21:/opt/b": notice.StateRead,
	}
	if !maps.Equal(states, want) {
		t.Errorf("%v, want %v", states, want)
	}
}

// Two that are alike keep their version in the ID that tells them apart.
func TestTheIDOfASecondFindingThatIsAlikeKeepsItsVersion(t *testing.T) {
	one := finding("sdk.drift", "nodejs", "22.1.1", "warn", "head changed")
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{one, one}, nobody)
	var ids []string
	for _, n := range j.Snapshot().Notices {
		ids = append(ids, n.ID)
	}
	slices.Sort(ids)
	if want := []string{"finding:sdk.drift:nodejs@22.1.1", "finding:sdk.drift:nodejs@22.1.1#2"}; !slices.Equal(ids, want) {
		t.Errorf("%q, want %q", ids, want)
	}
}

// What the person ignores leaves the journal, and is not resolved: nothing was put right.
func TestForgottenNoticesAreDroppedNotResolved(t *testing.T) {
	j := notice.NewJournal(nil)
	j.Observe(at(0), []notice.Item{project("/p/api", "nodejs 22"), project("/p/web", "go 1.27")}, nobody)
	if !j.Forget(map[string]bool{"project:/p/web": true}) || j.Forget(map[string]bool{"project:/p/web": true}) {
		t.Error("it does not report what it dropped")
	}
	if got, want := states(j), []string{"project:/p/api=new"}; !slices.Equal(got, want) {
		t.Errorf("states %q, want %q", got, want)
	}
}
