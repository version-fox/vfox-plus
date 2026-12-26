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
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// Suspend cancels the context of the calls, and leaves that of an Undo, which has a time to end in all the same.
func TestTheContextOfAnUndoOutlivesTheAppGoingToTheBackground(t *testing.T) {
	servers, sessions := stores(t)
	svc := newTestService(t, servers, sessions)
	contexts, release := make(chan context.Context), make(chan struct{})
	t.Cleanup(func() { close(release) })
	wait := func(ctx context.Context) error {
		contexts <- ctx
		<-release
		return nil
	}
	svc.Do(wait)
	call := <-contexts
	svc.DoUndo(wait)
	undo := <-contexts
	svc.Suspend()
	if !errors.Is(call.Err(), context.Canceled) {
		t.Errorf("a call goes on in the background: %v", call.Err())
	}
	if err := undo.Err(); err != nil {
		t.Errorf("an Undo is cancelled as the app goes to the background: %v", err)
	}
	if deadline, set := undo.Deadline(); !set || time.Until(deadline) > undoTimeout {
		t.Errorf("the time of an Undo: %v %t", deadline, set)
	}
}

// The undo of a mark is sent while the app is in the background: behind a mark that going there cancelled, and in an environment
// that the phone no longer shows.
func TestTheUndoOfAMarkIsMadeWhileTheAppIsInTheBackground(t *testing.T) {
	marks := func(d *desktop) int { return d.countOf("POST", "/api/notices") }

	t.Run("behind a mark that is under way", func(t *testing.T) {
		d, svc := threeNotices(t)
		ids := noticeIDs(loaded(t, svc.Notices).Notices)[:1]
		place := svc.Place()
		release := d.hold("POST", "/api/notices")
		t.Cleanup(release)
		svc.MarkNoticesAt(place, true, ids, false, nil)
		waitFor(t, "the mark to arrive", func() bool { return marks(d) == 1 })
		svc.UndoMarkNoticesAt(place, false, ids, nil)
		svc.Suspend()
		waitFor(t, "the undo to be sent", func() bool { return marks(d) == 2 })
	})

	// The sender of the marks outlives a stay in the background while it sends an Undo: what waits behind it is sent with the
	// context of the calls of when it was made, and not with the cancelled one of before.
	t.Run("then a mark made once the app is back", func(t *testing.T) {
		d, svc := threeNotices(t)
		ids := noticeIDs(loaded(t, svc.Notices).Notices)[:2]
		place := svc.Place()
		release := d.hold("POST", "/api/notices")
		t.Cleanup(release)
		svc.UndoMarkNoticesAt(place, false, ids[:1], nil)
		waitFor(t, "the undo to arrive", func() bool { return marks(d) == 1 })
		svc.Suspend()
		svc.Resume()
		changed := make(chan []string, 1)
		svc.MarkNoticesAt(place, true, ids[1:], false, func(got []string) { changed <- got })
		release()
		select {
		case got := <-changed:
			if !slices.Equal(got, ids[1:]) {
				t.Errorf("the mark changed %v, want %v", got, ids[1:])
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the mark is not made: %d marks, %+v", marks(d), svc.TakeNotices())
		}
	})

	t.Run("in an environment that is not shown", func(t *testing.T) {
		d, svc := threeNotices(t)
		ids := noticeIDs(loaded(t, svc.Notices).Notices)[:1]
		place := svc.Place()
		changed := make(chan []string, 1)
		svc.MarkNoticesAt(place, true, ids, false, func(got []string) { changed <- got })
		<-changed
		svc.SelectEnvironment("container:0123456789ab")
		svc.Suspend()
		svc.UndoMarkNoticesAt(place, false, ids, func(got []string) { changed <- got })
		select {
		case got := <-changed:
			if !slices.Equal(got, ids) || marks(d) != 2 {
				t.Errorf("the undo changed %v with %d marks, want %v with 2", got, marks(d), ids)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the undo is not made: %d marks, %+v", marks(d), svc.TakeNotices())
		}
	})
}
