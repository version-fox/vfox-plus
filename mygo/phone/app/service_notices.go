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

// The notices of the chosen environment: what needs the person there, and what became of it (docs/en/dev/ui-spec.md#notices).
// The computer decides them, from what the pages of the environment load, and the phone draws them: it works out nothing of
// them itself, and a computer with an older vfox+, which has no such route, has none to show.
//
// The phone marks a notice as read, or new again, as the person presses a button, and does not wait for the computer to
// show it: the row leaves the list, or comes back to it, at once. What it shows is what the computer last said, with the
// marks that it has sent and that the computer has not answered laid over it, in the order in which they were made. The
// computer is sent one mark at a time, in that order, so that a mark that undoes another never overtakes it. Each answer is
// what the computer says now, so the phone takes it in place of what it guessed; a mark that fails is taken out of what is
// shown, and says why, as the other calls of the phone do, and the notices are asked for again.
//
// While a mark waits, the list is not asked for: an answer to that would be older than the mark, and would put back, for a
// moment, what the person has just taken away. What was asked for before the mark, and answers while it waits, is dropped. The
// events that tell of a change meanwhile leave the list out of date, which is asked for once the marks are answered.

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// noticeMark is a mark that the phone made, and that the computer has not answered yet.
type noticeMark struct {
	// read says that the notices are marked as read, and not as new again.
	read bool
	// ids are the notices that it marks, none for all of those that are new.
	ids []string
	all bool
	// at is when the phone made it, which is when the notices shown were read until the computer says when.
	at time.Time
	// done is told what the computer changed, on the goroutine that sent the mark; it is nil when nobody asks.
	done func(changed []string)
}

// noticeBook is what the service keeps of the marks of the notices of one environment. The service guards it with its mutex.
type noticeBook struct {
	// confirmed is the notices as the computer last said them, which the marks that wait are laid over (see marked), and known
	// says that it has said them: a list that has not been read is not guessed at.
	confirmed notice.Snapshot
	known     bool
	// marks are the marks that the computer has not answered, the one that is being sent first.
	marks []*noticeMark
	// sending says that a goroutine sends them.
	sending bool
}

// Notices returns what needs attention in the chosen environment, and what stopped to, as the computer lists it, with the
// marks that the phone sent and the computer has not answered yet. A computer with an older vfox+ has no such route, which is
// a failed resource whose error is ErrNotFound (KindNotFound). An event of the notices marks it out of date; the computer
// decides them from what the pages of the environment load, so what it says is what the health, the projects and the SDKs of
// the system were when it looked.
func (s *Service) Notices() Resource[notice.Snapshot] {
	s.mu.Lock()
	defer s.mu.Unlock()
	// What the computer answers while a mark waits is older than the mark.
	if c := s.client; c != nil && len(s.book.marks) == 0 {
		scoped := s.scopedLocked()
		load(s, c, s.journal, func(ctx context.Context) (notice.Snapshot, error) {
			answer, err := scoped.Notices(ctx)
			return answer.Snapshot, err
		})
	}
	return s.journal.res
}

// MarkNotices marks notices of the chosen environment as read, or new again, and returns at once: the notices that the
// phone shows are changed now, and a goroutine of the service has the computer make the mark, after the marks that were made
// before. ids are the notices, and all, for a mark as read, every notice that is new. done, when it is not nil, is told the IDs
// that the computer changed, which the opposite mark takes to put them back; it is not told of a mark that failed, which is
// reported as the calls that Do runs are (TakeNotices).
func (s *Service) MarkNotices(read bool, ids []string, all bool, done func(changed []string)) {
	s.markNotices(nil, read, ids, all, done)
}

// MarkNoticesAt is MarkNotices for a mark that was offered at place, the computer and the environment that the phone showed
// then, such as the undo of a mark, which the person may press once the phone shows another: it makes none, and reports
// ErrPlaceChanged, when it does.
func (s *Service) MarkNoticesAt(place Place, read bool, ids []string, all bool, done func(changed []string)) {
	s.markNotices(&place, read, ids, all, done)
}

// markNotices is MarkNotices and MarkNoticesAt.
func (s *Service) markNotices(place *Place, read bool, ids []string, all bool, done func(changed []string)) {
	s.mu.Lock()
	client := s.client
	switch {
	case client == nil:
		s.mu.Unlock()
		s.report(remote.ErrUnpaired)
		return
	case s.movedLocked(place):
		s.mu.Unlock()
		s.report(ErrPlaceChanged)
		return
	}
	book, shown := s.book, s.journal
	if len(book.marks) == 0 {
		// Nothing waits: what the phone shows is what the computer last said.
		book.confirmed, book.known = shown.res.Value()
	}
	book.marks = append(book.marks, &noticeMark{read: read, ids: slices.Clone(ids), all: all, at: time.Now(), done: done})
	s.showNoticesLocked(shown, book)
	start := !book.sending
	book.sending = true
	scoped, ctx := s.scopedLocked(), s.reqCtx
	s.mu.Unlock()
	s.notify()
	if start {
		go s.sendMarks(ctx, client, scoped, shown, book)
	}
}

// showNoticesLocked shows the notices that the computer last said with the marks that wait laid over them. What a load that
// began before is going to say is older, so it is dropped (see entry.gen); that the notices are out of date is left as it was:
// the events that said so, and the failure of a mark, ask for them again. The caller holds s.mu.
func (s *Service) showNoticesLocked(e *entry[notice.Snapshot], book *noticeBook) {
	if !book.known {
		return
	}
	shown := book.confirmed
	for _, mark := range book.marks {
		shown = marked(shown, mark)
	}
	e.res.Succeed(shown)
	e.gen++
}

// sendMarks has the computer make the marks of book, one at a time and in the order in which they were made, until none waits.
// client is the connection of the service that made them, and scoped the one of their environment.
func (s *Service) sendMarks(ctx context.Context, client, scoped *remote.Client, e *entry[notice.Snapshot], book *noticeBook) {
	for {
		s.mu.Lock()
		if len(book.marks) == 0 {
			book.sending = false
			s.mu.Unlock()
			return
		}
		mark := book.marks[0]
		s.mu.Unlock()

		action := remote.MarkUnread
		if mark.read {
			action = remote.MarkRead
		}
		answer, err := scoped.MarkNotices(ctx, action, mark.ids, mark.all)

		s.mu.Lock()
		book.marks[0], book.marks = nil, book.marks[1:]
		if err == nil {
			// What the computer says now is what the notices are, with the marks that wait over it.
			book.confirmed, book.known = answer.Snapshot, true
		} else {
			// The mark is no longer shown, and the notices are asked for again: what the computer did with it is not known.
			e.dirty = true
			s.observeLocked(client, err)
		}
		s.showNoticesLocked(e, book)
		s.mu.Unlock()
		s.notify()
		switch {
		case err != nil:
			s.report(err)
		case mark.done != nil:
			mark.done(slices.Clone(answer.Changed))
		}
	}
}

// marked is the notices as they stand once the computer has made mark: the notices that mark names that it changes are read, or
// new again, and the list is in the order of the computer: those that are new first, then those that were read, the worst first
// in each, and those that are resolved last. The order within a severity is that of the list before, which the computer's own
// answer replaces. snapshot is not changed.
func marked(snapshot notice.Snapshot, mark *noticeMark) notice.Snapshot {
	list := slices.Clone(snapshot.Notices)
	for i := range list {
		n := &list[i]
		named := mark.all || slices.Contains(mark.ids, n.ID)
		switch {
		case mark.read && n.State == notice.StateNew && named:
			n.State, n.Read = notice.StateRead, mark.at
		case !mark.read && n.State == notice.StateRead && slices.Contains(mark.ids, n.ID):
			n.State, n.Read = notice.StateNew, time.Time{}
		}
	}
	slices.SortStableFunc(list, func(a, b notice.Notice) int {
		return cmp.Or(
			cmp.Compare(stateRank(a.State), stateRank(b.State)),
			cmp.Compare(severityOf(a), severityOf(b)),
		)
	})
	out := notice.Snapshot{Notices: list}
	for _, n := range list {
		if n.State == notice.StateNew {
			out.Unread++
		}
	}
	return out
}

// stateRank orders the states of a list: new, read, resolved.
func stateRank(state notice.State) int {
	switch state {
	case notice.StateNew:
		return 0
	case notice.StateRead:
		return 1
	}
	return 2
}

// severityOf ranks how bad a notice is, the worst first, for the notices that need attention: those that are resolved keep
// the order that the computer gave them, which is the time that they were resolved at.
func severityOf(n notice.Notice) int {
	if n.State == notice.StateResolved {
		return 0
	}
	return notice.SeverityRank(n.Severity)
}
