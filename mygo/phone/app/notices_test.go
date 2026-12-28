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

package app

import (
	"slices"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// noticeIDs are the IDs of notices, in their order.
func noticeIDs(list []notice.Notice) []string {
	ids := make([]string, len(list))
	for i, n := range list {
		ids[i] = n.ID
	}
	return ids
}

// statesOf are the states of notices, in their order.
func statesOf(list []notice.Notice) []notice.State {
	states := make([]notice.State, len(list))
	for i, n := range list {
		states[i] = n.State
	}
	return states
}

// driftOf is the finding that an SDK drifted, as the health check of vfox says it.
func driftOf(sdk, severity string) notice.Item {
	return notice.FindingItem(vfox.DoctorFinding{
		ID: vfox.FindingDrift, Sdk: sdk, Version: "1.0.0", Severity: severity, Message: sdk + " changed",
		Fix: []string{"vfox install --reinstall " + sdk + "@1.0.0"},
	})
}

// threeNotices makes a computer that has a project that misses a version, which is the worst, and two findings, and a phone
// that follows its events, once the hello of the stream, which has everything read again, has been told.
func threeNotices(t *testing.T) (*desktop, *Service) {
	t.Helper()
	d := newDesktop(t)
	d.observeNotices("", projectNotice("/work/app", notice.Missing{Sdk: "golang", Required: "1.27.0"}), driftOf("nodejs", "warn"), driftOf("maven", "info"))
	svc := paired(t, d)
	startRun(t, svc)
	waitFor(t, "the stream of the events", func() bool { return svc.Status().Session == Paired && d.openStreams() == 1 })
	eventsTold(t, d, svc)
	return d, svc
}

// eventsTold waits until the events that were sent are told to the service, in their order: the event that it sends last makes the
// environments be read again.
func eventsTold(t *testing.T, d *desktop, svc *Service) {
	t.Helper()
	loaded(t, svc.Environments)
	before := d.count("/api/environments")
	d.emit("environments")
	waitFor(t, "the events to be told", func() bool {
		svc.Environments()
		return d.count("/api/environments") > before
	})
}

// outOfDate reports whether the notices of the service wait to be asked for again.
func outOfDate(svc *Service) bool {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	return svc.journal.dirty
}

// marksOf collects the notices that the service made of its failed calls, as the window takes them.
func marksOf(svc *Service, into *[]Notice) func() bool {
	return func() bool {
		*into = append(*into, svc.TakeNotices()...)
		return len(*into) > 0
	}
}

func TestTheNoticesAreReadOnceAndFollowTheirEvents(t *testing.T) {
	d, svc := threeNotices(t)
	list := loaded(t, svc.Notices)
	ids := noticeIDs(list.Notices)
	if list.Unread != 3 || len(ids) != 3 || ids[0] != "project:/work/app" || ids[1] != "finding:sdk.drift:nodejs@1.0.0" {
		t.Fatalf("the notices are %+v", list)
	}
	// Reading again asks the computer nothing new.
	loaded(t, svc.Notices)
	if n := d.count("/api/notices"); n != 1 {
		t.Errorf("%d reads of the notices, want 1", n)
	}
	// What the computer says changed is asked for again: the project is put right, and its notice is resolved.
	d.observeNotices("", driftOf("nodejs", "warn"), driftOf("maven", "info"))
	waitFor(t, "another read of the notices", func() bool {
		svc.Notices()
		return d.count("/api/notices") == 2
	})
	list = loaded(t, svc.Notices)
	if list.Unread != 2 || list.Notices[2].ID != "project:/work/app" || list.Notices[2].State != notice.StateResolved {
		t.Errorf("the notices after the project was put right: %+v", list)
	}
}

func TestTheNoticesOfAnEnvironmentAreItsOwn(t *testing.T) {
	d, svc := threeNotices(t)
	const box = "container:0123456789ab"
	d.observeNotices(box, driftOf("flutter", "error"))
	loaded(t, svc.Notices)
	svc.SelectEnvironment(box)
	list := loaded(t, svc.Notices)
	if len(list.Notices) != 1 || list.Notices[0].ID != "finding:sdk.drift:flutter@1.0.0" {
		t.Fatalf("the notices of the container are %+v", list)
	}
	path := "/api/environments/" + box + "/notices"
	reads := d.count(path)
	// The events of the machine are not those of the container, and its own make the notices read again.
	d.emitFor("notices", "")
	d.emitFor("notices", "wsl:Other")
	eventsTold(t, d, svc)
	svc.Notices()
	if got := d.count(path); got != reads {
		t.Errorf("%d reads of the notices of the container after the events of other environments", got-reads)
	}
	d.observeNotices(box)
	waitFor(t, "another read of the notices of the container", func() bool {
		svc.Notices()
		return d.count(path) > reads
	})
	if list := loaded(t, svc.Notices); list.Unread != 0 || len(list.Notices) != 1 || list.Notices[0].State != notice.StateResolved {
		t.Errorf("the notices of the container after it was put right: %+v", list)
	}
}

// A computer with an older vfox+ has no route of the notices: the phone says so, and works out none.
func TestAnOlderComputerHasNoNotices(t *testing.T) {
	d := newDesktop(t)
	d.fail("GET", "/api/notices", 404)
	svc := paired(t, d)
	got := settle(t, svc.Notices)
	if _, has := got.Value(); has || got.Phase() != Failed || KindOf(got.Err()) != KindNotFound {
		t.Fatalf("the notices of an older computer are %v, %v", got.Phase(), got.Err())
	}
	// A failed load is not made again by reading, and is by a refresh.
	svc.Notices()
	svc.Notices()
	if n := d.count("/api/notices"); n != 1 {
		t.Errorf("%d reads of a route that is not there, want 1", n)
	}
	d.fail("GET", "/api/notices", 0)
	svc.Refresh()
	if list := loaded(t, svc.Notices); len(list.Notices) != 0 {
		t.Errorf("the notices after the computer was updated: %+v", list)
	}
}

// A mark is shown at once, before the computer answers, and the answer is what the notices are then. The computer is not asked
// for the list while the mark waits, whatever the events say, since what it would answer is older than the mark: the events
// leave the list out of date, which is read once the mark is answered. The mark is told what the computer changed.
func TestAMarkIsShownAtOnceAndItsAnswerIsAdopted(t *testing.T) {
	d, svc := threeNotices(t)
	ids := noticeIDs(loaded(t, svc.Notices).Notices)
	release := d.hold("POST", "/api/notices")
	told := make(chan []string, 1)
	svc.MarkNotices(true, []string{ids[0], "no-such-notice"}, false, func(changed []string) { told <- changed })

	shown, has := svc.Notices().Value()
	if !has || shown.Unread != 2 || !slices.Equal(noticeIDs(shown.Notices), []string{ids[1], ids[2], ids[0]}) ||
		!slices.Equal(statesOf(shown.Notices), []notice.State{notice.StateNew, notice.StateNew, notice.StateRead}) || shown.Notices[2].Read.IsZero() {
		t.Fatalf("what the phone shows while the computer has not answered: %+v", shown)
	}
	waitFor(t, "the request of the mark", func() bool { return d.countOf("POST", "/api/notices") == 1 })
	// The computer says the notices changed, as it does when a device marks them, and the list is not asked for.
	d.emitFor("notices", "")
	waitFor(t, "the event to leave the notices out of date", func() bool { return outOfDate(svc) })
	if svc.Notices(); d.count("/api/notices") != 1 {
		t.Fatalf("%d reads of the notices while a mark waits, want 1", d.count("/api/notices"))
	}
	release()
	select {
	case changed := <-told:
		if !slices.Equal(changed, []string{ids[0]}) {
			t.Errorf("the mark changed %q, want the project", changed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the mark was not answered")
	}
	// What the computer says is what is shown, and the notices are read again as the events said.
	waitFor(t, "the notices to be read again", func() bool {
		svc.Notices()
		return d.count("/api/notices") == 2
	})
	after := settle(t, svc.Notices)
	if value, _ := after.Value(); value.Unread != 2 || value.Notices[2].ID != ids[0] || value.Notices[2].State != notice.StateRead {
		t.Errorf("the notices after the mark was answered and they were read: %+v", value)
	}
}

// A mark that the computer did not take is taken back, the notices are asked for again, and the call says why as the others do.
func TestAMarkThatFailsIsTakenBackAndSaysWhy(t *testing.T) {
	d, svc := threeNotices(t)
	ids := noticeIDs(loaded(t, svc.Notices).Notices)
	d.fail("POST", "/api/notices", 500)
	told := make(chan []string, 1)
	svc.MarkNotices(true, nil, true, func(changed []string) { told <- changed })
	var said []Notice
	waitFor(t, "the failure to be said", marksOf(svc, &said))
	if len(said) != 1 || said[0].Kind != KindServer {
		t.Errorf("the failure is said as %+v, want a failure of the computer", said)
	}
	waitFor(t, "the notices to be read again", func() bool {
		svc.Notices()
		return d.count("/api/notices") == 2
	})
	list := loaded(t, svc.Notices)
	if list.Unread != 3 || !slices.Equal(noticeIDs(list.Notices), ids) {
		t.Errorf("the notices after the failure are %+v, want them as they were", list)
	}
	select {
	case changed := <-told:
		t.Errorf("a mark that failed was told to have changed %q", changed)
	default:
	}
}

// The computer is sent the marks one at a time, in the order in which they were made, so that the undo of a mark does not
// overtake it, and what the phone shows follows each of them as it is made.
func TestMarksGoToTheComputerOneAtATimeInOrder(t *testing.T) {
	d, svc := threeNotices(t)
	ids := noticeIDs(loaded(t, svc.Notices).Notices)
	release := d.hold("POST", "/api/notices")
	svc.MarkNotices(true, []string{ids[1]}, false, nil)
	svc.MarkNotices(false, []string{ids[1]}, false, nil)
	svc.MarkNotices(true, nil, true, nil)
	waitFor(t, "the first mark to arrive", func() bool { return d.countOf("POST", "/api/notices") == 1 })
	time.Sleep(20 * time.Millisecond)
	if n := d.countOf("POST", "/api/notices"); n != 1 {
		t.Fatalf("%d marks arrived while the first waits, want 1", n)
	}
	// Each mark was laid over the one before: the last one read all that were new.
	shown, _ := svc.Notices().Value()
	if shown.Unread != 0 || !slices.Equal(statesOf(shown.Notices), []notice.State{notice.StateRead, notice.StateRead, notice.StateRead}) {
		t.Errorf("what the phone shows after three marks: %+v", shown)
	}
	release()
	waitFor(t, "the three marks to arrive", func() bool { return len(d.markedNotices()) == 3 })
	want := []string{"read false " + ids[1], "unread false " + ids[1], "read true "}
	if got := d.markedNotices(); !slices.Equal(got, want) {
		t.Errorf("the marks arrived as %q, want %q", got, want)
	}
	waitFor(t, "the marks to be answered", func() bool {
		list, _ := svc.Notices().Value()
		return list.Unread == 0 && !svc.Notices().Loading()
	})
	if got := d.noticesOf(""); got.Unread != 0 {
		t.Errorf("the computer has %d notices that are new", got.Unread)
	}
}

// What was asked of the computer before a mark, and answers while the mark waits, is older than the mark, and does not put back
// what the person took away.
func TestAnOlderReadDoesNotPutBackWhatWasMarked(t *testing.T) {
	d, svc := threeNotices(t)
	ids := noticeIDs(loaded(t, svc.Notices).Notices)
	// A read of the notices begins and is held, and the computer answers it when the mark has been made and not yet taken.
	releaseRead := d.hold("GET", "/api/notices")
	d.emitFor("notices", "")
	waitFor(t, "the read to begin", func() bool {
		svc.Notices()
		return d.count("/api/notices") == 2
	})
	releaseMark := d.hold("POST", "/api/notices")
	svc.MarkNotices(true, []string{ids[0]}, false, nil)
	waitFor(t, "the mark to arrive", func() bool { return d.countOf("POST", "/api/notices") == 1 })
	releaseRead()
	// The answer of the read says the project is new, as it was; it is not what is shown.
	time.Sleep(50 * time.Millisecond)
	if shown, _ := svc.Notices().Value(); shown.Unread != 2 || shown.Notices[2].ID != ids[0] || shown.Notices[2].State != notice.StateRead {
		t.Fatalf("an older answer put back what was marked: %+v", shown)
	}
	releaseMark()
	waitFor(t, "the mark to be answered", func() bool {
		svc.mu.Lock()
		defer svc.mu.Unlock()
		return len(svc.book.marks) == 0
	})
	if shown, _ := svc.Notices().Value(); shown.Unread != 2 {
		t.Errorf("the notices after the mark was answered: %+v", shown)
	}
}

// An undo that is pressed once the phone shows another environment marks the notices in the environment where the mark was made, and
// tells what it changed there; what the phone shows of the environment that it shows is left alone.
func TestAMarkOfAnotherEnvironmentIsMadeThere(t *testing.T) {
	d, svc := threeNotices(t)
	ids := noticeIDs(loaded(t, svc.Notices).Notices)[:1]
	place := svc.Place()
	changed := make(chan []string, 1)
	told := func(ids []string) { changed <- ids }
	wait := func(what string) []string {
		t.Helper()
		select {
		case ids := <-changed:
			return ids
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %s", what)
			return nil
		}
	}
	svc.MarkNoticesAt(place, true, ids, false, told)
	wait("the mark")
	svc.SelectEnvironment("container:0123456789ab")
	svc.MarkNoticesAt(place, false, ids, false, told)
	if got := wait("the undo"); !slices.Equal(got, ids) {
		t.Errorf("the undo changed %v, want %v", got, ids)
	}
	if n := d.countOf("POST", "/api/notices"); n != 2 {
		t.Errorf("the computer was asked for %d marks of its own notices, want the mark and its undo", n)
	}
	if n := d.countOf("POST", "/api/environments/container:0123456789ab/notices"); n != 0 {
		t.Errorf("%d marks were made in the environment that the phone shows", n)
	}
	if said := svc.TakeNotices(); len(said) != 0 {
		t.Errorf("the phone says %+v", said)
	}
	svc.SelectEnvironment(remote.LocalEnvironment)
	for _, n := range loaded(t, svc.Notices).Notices {
		if n.ID == ids[0] && n.State != notice.StateNew {
			t.Errorf("the notice is %q after the undo, want it new again", n.State)
		}
	}
}

// An undo that is pressed once the phone shows another computer goes nowhere, and says so.
func TestAMarkOfAnotherComputerIsNotMade(t *testing.T) {
	d, svc := threeNotices(t)
	ids := noticeIDs(loaded(t, svc.Notices).Notices)
	place := svc.Place()
	pairedWith(t, svc, d)
	svc.TakeNotices()
	svc.MarkNoticesAt(place, false, ids, false, func([]string) { t.Error("a mark that was not made was told") })
	var said []Notice
	waitFor(t, "the refusal to be said", marksOf(svc, &said))
	if len(said) != 1 || said[0].Kind != KindPlaceChanged {
		t.Errorf("the refusal is %+v, want a change of place", said)
	}
	if n := d.countOf("POST", "/api/notices"); n != 0 {
		t.Errorf("%d marks were made for a computer that the phone left", n)
	}
}

// A phone that is not paired has nothing to mark, and says it as its other calls do.
func TestAMarkOfAPhoneThatIsNotPairedSaysSo(t *testing.T) {
	servers, sessions := stores(t)
	svc := newTestService(t, servers, sessions)
	svc.MarkNotices(true, []string{"system"}, false, func([]string) { t.Error("a mark that was not made was told") })
	var said []Notice
	waitFor(t, "the refusal to be said", marksOf(svc, &said))
	if len(said) != 1 || said[0].Kind != KindUnpaired {
		t.Errorf("the refusal is %+v, want an unpaired phone", said)
	}
}

// The notices of the computer are asked for again by what asks for everything: a refresh, and the phone coming back.
func TestTheNoticesAreReadAgainByARefreshAndByTheFirstReadAfterResume(t *testing.T) {
	d, svc := threeNotices(t)
	loaded(t, svc.Notices)
	svc.Refresh()
	waitFor(t, "a refresh to read the notices again", func() bool {
		svc.Notices()
		return d.count("/api/notices") >= 2
	})
	settle(t, svc.Notices)
	reads := d.count("/api/notices")
	svc.Suspend()
	svc.Resume()
	waitFor(t, "the notices to be read after the phone came back", func() bool {
		svc.Notices()
		return d.count("/api/notices") > reads
	})
}

// marked is what a mark makes of the notices before the computer says: the notices that it names are read, or new again, in
// the order that the computer gives, and the notices that it was given are left as they were.
func TestWhatAMarkMakesOfTheNoticesBeforeTheComputerSays(t *testing.T) {
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	first := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	n := func(id string, severity string, state notice.State) notice.Notice {
		return notice.Notice{ID: id, Kind: notice.KindFinding, Severity: severity, State: state, First: first}
	}
	before := notice.Snapshot{Unread: 3, Notices: []notice.Notice{
		n("error", notice.SeverityError, notice.StateNew),
		n("warn", notice.SeverityWarning, notice.StateNew),
		n("info", notice.SeverityNotice, notice.StateNew),
		n("old-warn", notice.SeverityWarning, notice.StateRead),
		n("gone", notice.SeverityError, notice.StateResolved),
		n("gone-too", notice.SeverityNotice, notice.StateResolved),
	}}
	got := func(snapshot notice.Snapshot) []string {
		out := make([]string, len(snapshot.Notices))
		for i, one := range snapshot.Notices {
			out[i] = one.ID + ":" + string(one.State)
		}
		return out
	}
	asRead := marked(before, &noticeMark{read: true, ids: []string{"error", "info", "gone", "nothing"}, at: at})
	if want := []string{"warn:new", "error:read", "old-warn:read", "info:read", "gone:resolved", "gone-too:resolved"}; !slices.Equal(got(asRead), want) || asRead.Unread != 1 {
		t.Errorf("after two were read: %q (%d new), want %q", got(asRead), asRead.Unread, want)
	}
	if one := asRead.Notices[1]; !one.Read.Equal(at) || !one.First.Equal(first) {
		t.Errorf("the notice that was read has its times as %+v", one)
	}
	// Those that are resolved are not read, and keep their order.
	if resolved := asRead.Notices[4:]; resolved[0].ID != "gone" || resolved[0].State != notice.StateResolved || !resolved[0].Read.IsZero() {
		t.Errorf("a notice that is resolved was marked: %+v", resolved)
	}
	all := marked(before, &noticeMark{read: true, all: true, at: at})
	if want := []string{"error:read", "warn:read", "old-warn:read", "info:read", "gone:resolved", "gone-too:resolved"}; !slices.Equal(got(all), want) || all.Unread != 0 {
		t.Errorf("after all were read: %q (%d new), want %q", got(all), all.Unread, want)
	}
	// New again: the notice goes back among those that are new, where its severity puts it, and a notice that is new stays.
	back := marked(all, &noticeMark{read: false, ids: []string{"old-warn", "error", "gone"}})
	if want := []string{"error:new", "old-warn:new", "warn:read", "info:read", "gone:resolved", "gone-too:resolved"}; !slices.Equal(got(back), want) || back.Unread != 2 {
		t.Errorf("after two were new again: %q (%d new), want %q", got(back), back.Unread, want)
	}
	if !back.Notices[0].Read.IsZero() {
		t.Errorf("a notice that is new again still says when it was read: %+v", back.Notices[0])
	}
	// What was given is left as it was, and so is what a mark names that is in no list.
	if before.Unread != 3 || before.Notices[0].State != notice.StateNew || !before.Notices[0].Read.IsZero() || before.Notices[3].ID != "old-warn" {
		t.Errorf("the notices that were given changed: %+v", before)
	}
	if none := marked(notice.Snapshot{}, &noticeMark{read: true, all: true, at: at}); len(none.Notices) != 0 || none.Unread != 0 {
		t.Errorf("a mark of no notices made %+v", none)
	}
}
