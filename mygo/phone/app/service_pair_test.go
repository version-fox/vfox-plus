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
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// brokenSessions is the store of the session of a phone whose keystore does not work: while it is
// broken, it saves nothing.
type brokenSessions struct {
	store.SessionStore
	broken atomic.Bool
}

func (b *brokenSessions) Save(session string) error {
	if b.broken.Load() {
		return errors.New("the keystore is locked")
	}
	return b.SessionStore.Save(session)
}

// brokenServers is the store of the computer of a phone whose storage does not work: while it is
// broken, it saves nothing.
type brokenServers struct {
	store.ServerStore
	broken atomic.Bool
}

func (b *brokenServers) Save(record store.Record) error {
	if b.broken.Load() {
		return errors.New("the storage is full")
	}
	return b.ServerStore.Save(record)
}

// pairedWith pairs svc with d.
func pairedWith(t *testing.T, svc *Service, d *desktop) {
	t.Helper()
	link := d.issueLink()
	candidate := loaded(t, func() Resource[Candidate] { return svc.Probe(link) })
	if err := svc.Pair(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}
}

// failedPairingWith pairs svc with d, which must fail.
func failedPairingWith(t *testing.T, svc *Service, d *desktop) {
	t.Helper()
	link := d.issueLink()
	candidate := loaded(t, func() Resource[Candidate] { return svc.Probe(link) })
	if err := svc.Pair(t.Context(), candidate); err == nil {
		t.Fatal("a pairing that cannot be saved paired the phone")
	}
}

// wantPairedWith checks that what the phone saved and what it shows is the computer d with the
// session that it had, and that a phone that starts again is paired with it, as before.
func wantPairedWith(t *testing.T, d *desktop, svc *Service, servers store.ServerStore, sessions store.SessionStore, session string) {
	t.Helper()
	if record, err := servers.Load(); err != nil || record != d.pairedRecord() {
		t.Errorf("the saved computer is %+v, %v; want the one that was paired before: %+v", record, err, d.pairedRecord())
	}
	if saved, err := sessions.Load(); err != nil || saved != session {
		t.Errorf("the saved session is %q, %v; want the one that was saved before: %q", saved, err, session)
	}
	if got := svc.Status(); got.Session != Paired || got.Server != d.pairedRecord() {
		t.Errorf("the phone shows %+v after the pairing that failed, want the computer that it was paired with", got)
	}
	if again := newTestService(t, servers, sessions); again.Status().Session != Connecting || again.Status().Server != d.pairedRecord() {
		t.Errorf("after a restart the phone is %+v, want it to find the computer that it was paired with", again.Status())
	}
}

// A pairing whose session cannot be saved, as with a keystore that is locked, leaves the computer
// that the phone was paired with, and its session, as they were: the record of the first computer
// was replaced by the second one's before the session was saved, and gone after that failed, so
// that the phone was unpaired after a restart.
func TestAPairingWhoseSessionCannotBeSavedLeavesThePairedComputerAsItWas(t *testing.T) {
	first, second := newDesktop(t), newDesktop(t)
	servers, files := stores(t)
	sessions := &brokenSessions{SessionStore: files}
	svc := newTestService(t, servers, sessions)
	pairedWith(t, svc, first)
	session, err := files.Load()
	if err != nil {
		t.Fatal(err)
	}
	place := svc.Place()

	sessions.broken.Store(true)
	failedPairingWith(t, svc, second)
	sessions.broken.Store(false)

	wantPairedWith(t, first, svc, servers, files, session)
	if svc.Place() != place {
		t.Errorf("the place is %+v after the pairing that failed, was %+v", svc.Place(), place)
	}
}

// A pairing whose computer cannot be saved leaves the session of the computer that the phone was
// paired with where it was, though the session of the new one was saved before.
func TestAPairingWhoseComputerCannotBeSavedLeavesTheSessionAsItWas(t *testing.T) {
	first, second := newDesktop(t), newDesktop(t)
	files, sessions := stores(t)
	servers := &brokenServers{ServerStore: files}
	svc := newTestService(t, servers, sessions)
	pairedWith(t, svc, first)
	session, err := sessions.Load()
	if err != nil {
		t.Fatal(err)
	}

	servers.broken.Store(true)
	failedPairingWith(t, svc, second)
	servers.broken.Store(false)

	wantPairedWith(t, first, svc, files, sessions, session)
}

// A phone that is paired with none, and cannot save the pairing, has nothing saved afterwards: the
// session that was saved first does not stay without its computer.
func TestAPairingThatCannotBeSavedLeavesAPhoneWithNoComputerWithNone(t *testing.T) {
	d := newDesktop(t)
	files, sessions := stores(t)
	servers := &brokenServers{ServerStore: files}
	svc := newTestService(t, servers, sessions)
	servers.broken.Store(true)
	failedPairingWith(t, svc, d)
	if _, err := sessions.Load(); !errors.Is(err, store.ErrNoSession) {
		t.Errorf("a session is saved without its computer: %v", err)
	}
	if _, err := files.Load(); !errors.Is(err, store.ErrNoRecord) {
		t.Errorf("a computer is saved: %v", err)
	}
	if got := svc.Status().Session; got != Unpaired {
		t.Errorf("the phone is %v after the pairing that failed, want unpaired", got)
	}
}

// unreadableSessions is the store of a session that it cannot read, as the keystore of a phone that
// is locked: it holds one, and cannot say which, or take another.
type unreadableSessions struct {
	forgets atomic.Int32
}

func (u *unreadableSessions) Load() (string, error) {
	return "", fmt.Errorf("%w: the keystore is locked", store.ErrCorrupt)
}
func (u *unreadableSessions) Save(string) error { return errors.New("the keystore is locked") }
func (u *unreadableSessions) Forget() error     { u.forgets.Add(1); return nil }

// A session that cannot be read is not the phone's to remove: it may be that of the computer that
// the phone is paired with, which the keystore gives back when it works again.
func TestAPairingThatCannotBeSavedDoesNotRemoveASessionThatCannotBeRead(t *testing.T) {
	first, second := newDesktop(t), newDesktop(t)
	servers, _ := stores(t)
	if err := servers.Save(first.pairedRecord()); err != nil {
		t.Fatal(err)
	}
	sessions := &unreadableSessions{}
	svc := newTestService(t, servers, sessions)
	failedPairingWith(t, svc, second)
	if n := sessions.forgets.Load(); n != 0 {
		t.Errorf("the session that could not be read was removed %d times", n)
	}
	if record, err := servers.Load(); err != nil || record != first.pairedRecord() {
		t.Errorf("the saved computer is %+v, %v; want the first one", record, err)
	}
}

// A pairing goes on while the app is in the background, as a renewal does: its link works once, and a call that was cut after the
// computer took it would leave the link used and the phone unpaired.
func TestAPairingGoesOnWhileTheAppIsInTheBackground(t *testing.T) {
	d := newDesktop(t)
	servers, sessions := stores(t)
	svc := newTestService(t, servers, sessions)
	link := d.issueLink()
	candidate := loaded(t, func() Resource[Candidate] { return svc.Probe(link) })
	path := "/auth/connect/" + link.Token
	release := d.hold(http.MethodPost, path)
	done := make(chan error, 1)
	svc.Do(func(ctx context.Context) error {
		err := svc.Pair(ctx, candidate)
		done <- err
		return err
	})
	waitFor(t, "the request", func() bool { return d.countOf(http.MethodPost, path) == 1 })
	svc.Suspend()
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the pairing: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the pairing did not end")
	}
	if got := svc.Status().Session; got != Paired {
		t.Errorf("the phone is %v, want it paired", got)
	}
}
