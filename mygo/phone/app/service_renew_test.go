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
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// renewPath is the route that renews a session.
const renewPath = "/api/session/renew"

// renewSessions makes the computer one that renews sessions; the others are older than the phone and do not.
func (d *desktop) renewSessions() {
	d.mu.Lock()
	d.renews = true
	d.mu.Unlock()
}

// replacement is the session that a renewal made in place of another, and until when the computer accepts the other.
type replacement struct {
	by    string
	until time.Time
}

// renewSession answers a renewal as the server of the application does (mygo/pair, and docs/en/dev/remote-protocol.md#devices):
// a new session takes the place of the one of the request, which is still accepted for the grace, pair.DefaultRenewGrace, on
// every route; a renewal that carries it is answered with the session that replaced it, and changes nothing; and a renewal
// with the newer session ends the older at once. A request that a phone sent with the replaced session, while it saved the
// new one, is answered, as the computer answers it. A computer that does not renew is older than the phone, and has no such
// route.
func (d *desktop) renewSession(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	renews := d.renews
	d.mu.Unlock()
	if !renews {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such route " + r.URL.Path})
		return
	}
	cookie, _ := r.Cookie(sessionCookie)
	d.mu.Lock()
	session := ""
	if replaced, ok := d.replaced[cookie.Value]; ok {
		session = replaced.by
	} else {
		d.renewed++
		session = fmt.Sprintf("renewed-%d", d.renewed)
		delete(d.sessions, cookie.Value)
		for older, replaced := range d.replaced {
			if replaced.by == cookie.Value {
				delete(d.replaced, older)
			}
		}
		d.replaced[cookie.Value] = replacement{by: session, until: time.Now().Add(pair.DefaultRenewGrace)}
		d.sessions[session] = true
	}
	d.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: session, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

// accepts says whether the computer accepts the session: one that it made, or one that a renewal replaced, for the grace.
func (d *desktop) accepts(session string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.acceptsLocked(session)
}

// acceptsLocked is accepts; the caller holds d.mu. A replaced session ends with the one that replaced it, as when the
// computer revokes the phone.
func (d *desktop) acceptsLocked(session string) bool {
	if d.sessions[session] {
		return true
	}
	replaced, ok := d.replaced[session]
	return ok && time.Now().Before(replaced.until) && d.sessions[replaced.by]
}

// renewingService is a service over the stores, which retries in 10 ms, with the options besides.
func renewingService(t *testing.T, servers store.ServerStore, sessions store.SessionStore, options Options) *Service {
	t.Helper()
	options.Servers, options.Sessions, options.RetryDelay = servers, sessions, 10*time.Millisecond
	svc, err := NewService(options)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// savedSession is the session that the store keeps.
func savedSession(t *testing.T, sessions store.SessionStore) string {
	t.Helper()
	session, err := sessions.Load()
	if err != nil {
		t.Fatalf("the session that is saved: %v", err)
	}
	return session
}

// A phone that runs renews its session before it opens the event stream, and keeps what the computer gave it: the stream
// opens once, with the new session, the old session is of no use any more, and what the phone reads it reads with the new
// one. A phone that never renewed would have to pair again once the session of 24 hours ended.
func TestAPhoneThatRunsRenewsItsSessionBeforeItOpensTheStream(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{})
	startRun(t, svc)
	waitFor(t, "the phone to be paired", func() bool { return svc.Status().Session == Paired })
	waitFor(t, "the stream to open", func() bool { return d.openStreams() == 1 })

	if got := d.countOf(http.MethodPost, renewPath); got != 1 {
		t.Errorf("the session was renewed %d times, want once", got)
	}
	saved := savedSession(t, sessions)
	if saved == "saved-session" || !d.accepts(saved) {
		t.Errorf("the session that is saved is %q: want the one that the computer gave, which it accepts", saved)
	}
	if got := d.openedStreams(); got != 1 {
		t.Errorf("%d event streams were opened, want one: the stream is opened with the session that was renewed, and not before", got)
	}
	loaded(t, svc.Inventory)
	if got := d.count("/api/events"); got != 1 {
		t.Errorf("the events were asked for %d times, want once", got)
	}
	// The computer accepts the session that the renewal replaced for its grace, as the server of the application does: what
	// the phone sent says that it uses the new one.
	for _, path := range []string{"/api/settings", "/api/events", "/api/inventory"} {
		if got := d.sessionsOf(http.MethodGet, path); len(got) == 0 || slices.ContainsFunc(got, func(session string) bool { return session != saved }) {
			t.Errorf("GET %s carried the sessions %q, want the one that the renewal gave, %q", path, got, saved)
		}
	}
}

// A phone that comes back to the foreground renews its session before it opens the stream again, and one that is in the
// background renews nothing.
func TestAPhoneRenewsItsSessionEveryTimeItComesBackToTheForeground(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{})
	startRun(t, svc)
	waitFor(t, "the phone to be paired", func() bool { return svc.Status().Session == Paired })
	// The phone says that it is paired before it opens the stream: going to the background in between ends a stream that
	// never reached the computer, and the stream that opens after it would be the first.
	waitFor(t, "the stream to open", func() bool { return d.openedStreams() == 1 })
	first := savedSession(t, sessions)

	svc.Suspend()
	waitFor(t, "the stream to end", func() bool { return d.openStreams() == 0 })
	time.Sleep(100 * time.Millisecond)
	if got := d.countOf(http.MethodPost, renewPath); got != 1 {
		t.Errorf("the session was renewed in the background: %d renewals, want 1", got)
	}

	svc.Resume()
	waitFor(t, "the second renewal", func() bool { return d.countOf(http.MethodPost, renewPath) == 2 })
	waitFor(t, "the stream to open again", func() bool { return d.openStreams() == 1 && d.openedStreams() == 2 })
	second := savedSession(t, sessions)
	if second == first || !d.accepts(second) {
		t.Errorf("the sessions: %q then %q, want a new one that the computer accepts", first, second)
	}
	// The second renewal carried the session that the first gave, which ended the one before it at once, and the stream of
	// the phone that came back was opened with what the second gave.
	if got := d.sessionsOf(http.MethodPost, renewPath); !slices.Equal(got, []string{"saved-session", first}) {
		t.Errorf("the renewals carried %q, want %q", got, []string{"saved-session", first})
	}
	if d.accepts("saved-session") {
		t.Error("the computer accepts the session of before the first renewal, which the second ended")
	}
	if got := d.sessionsOf(http.MethodGet, "/api/events"); !slices.Equal(got, []string{first, second}) {
		t.Errorf("the streams were opened with %q, want %q", got, []string{first, second})
	}
	if svc.Status().Session != Paired {
		t.Errorf("the phone is %v after it came back", svc.Status().Session)
	}
	loaded(t, svc.Inventory)
}

// A phone that stays in the foreground renews its session now and then, and the stream that was open is opened again with the
// new one, without the phone showing that the computer is unreachable.
func TestAPhoneRenewsItsSessionWhileItStaysInTheForeground(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{RenewEvery: 60 * time.Millisecond, RenewRetry: 20 * time.Millisecond})
	startRun(t, svc)
	unreachable := make(chan struct{}, 1)
	svc.SetNotify(func() {
		if svc.Status().Session == Unreachable {
			select {
			case unreachable <- struct{}{}:
			default:
			}
		}
	})
	// The first renewal comes before the first stream, and each of the others opens the stream again, so a stream is
	// opened after every renewal, and none without one.
	waitFor(t, "four streams", func() bool { return d.openedStreams() >= 4 })
	waitFor(t, "the phone to be paired", func() bool { return svc.Status().Session == Paired })
	if opened, renewed := d.openedStreams(), d.countOf(http.MethodPost, renewPath); opened > renewed {
		t.Errorf("%d streams were opened for %d renewals: a stream is opened with a session that was renewed first", opened, renewed)
	}
	select {
	case <-unreachable:
		t.Error("the phone showed that the computer was unreachable, as a renewal opened the stream again")
	default:
	}
	// What the phone has saved is what the computer accepts now, of the sessions that it has made.
	loaded(t, svc.Inventory)
	if saved := savedSession(t, sessions); !d.accepts(saved) {
		// A renewal may have been made since the session was read: look again.
		time.Sleep(50 * time.Millisecond)
		if saved = savedSession(t, sessions); !d.accepts(saved) {
			t.Errorf("the session that is saved, %q, is not one that the computer accepts", saved)
		}
	}
}

// A renewal that gets no usable answer says nothing of what the computer did: the phone goes on with the session that it has,
// which the computer still accepts, and asks again.
func TestARenewalThatFailsKeepsTheSessionAndIsAskedAgain(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	d.fail(http.MethodPost, renewPath, http.StatusBadGateway)
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{RenewRetry: 10 * time.Millisecond})
	startRun(t, svc)
	waitFor(t, "the phone to be paired with the session that it has", func() bool { return svc.Status().Session == Paired })
	waitFor(t, "three tries", func() bool { return d.countOf(http.MethodPost, renewPath) >= 3 })
	if got := savedSession(t, sessions); got != "saved-session" {
		t.Errorf("a renewal that failed changed the session to %q", got)
	}
	if svc.Status().Session != Paired {
		t.Errorf("the phone is %v while the computer answers everything but the renewal", svc.Status().Session)
	}

	d.fail(http.MethodPost, renewPath, 0)
	waitFor(t, "the renewal that works", func() bool { return savedSession(t, sessions) != "saved-session" })
	saved := savedSession(t, sessions)
	// The phone saves the session before it puts it to use, and the stream of the session that it had is open until then:
	// the phone has the new session once the stream opens again with it.
	waitFor(t, "the stream to open again with the new session", func() bool {
		streams := d.sessionsOf(http.MethodGet, "/api/events")
		return len(streams) >= 2 && streams[len(streams)-1] == saved && d.openStreams() == 1
	})
	if !d.accepts(saved) {
		t.Errorf("the session that is saved, %q, is not accepted", saved)
	}
	loaded(t, svc.Inventory)
}

// A computer that does not accept the session says so to the renewal, which comes before anything else: the phone needs
// pairing, as a call that was refused would say.
func TestAComputerThatDoesNotAcceptTheSessionToRenewNeedsPairing(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	servers, sessions := savedComputer(t, d)
	d.revoke()
	svc := renewingService(t, servers, sessions, Options{})
	startRun(t, svc)
	waitFor(t, "the phone to need pairing", func() bool { return svc.Status().Session == NeedsPairing })
	if got := d.countOf(http.MethodPost, renewPath); got != 1 {
		t.Errorf("%d renewals, want one", got)
	}
	if got := d.count("/api/settings"); got != 0 {
		t.Errorf("the phone checked a session that the renewal found out was no good: %d requests for the settings", got)
	}
	if d.openedStreams() != 0 {
		t.Error("a stream was opened with a session that was refused")
	}
}

// A computer that has no route to renew a session is older than the phone: the phone goes on with the session that it has,
// does not ask again, and works as it did.
func TestAComputerThatCannotRenewIsLeftAlone(t *testing.T) {
	d := newDesktop(t) // It renews nothing: it is the computer of the other tests.
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{RenewEvery: 20 * time.Millisecond, RenewRetry: 20 * time.Millisecond})
	startRun(t, svc)
	waitFor(t, "the phone to be paired", func() bool { return svc.Status().Session == Paired })
	// The phone says that it is paired before it opens the stream: going to the background in between ends a stream that
	// never reached the computer, and the stream that opens after it would be the first.
	waitFor(t, "the stream to open", func() bool { return d.openedStreams() == 1 })
	svc.Suspend()
	svc.Resume()
	waitFor(t, "the stream to open again", func() bool { return d.openedStreams() == 2 })
	time.Sleep(150 * time.Millisecond)
	if got := d.countOf(http.MethodPost, renewPath); got != 1 {
		t.Errorf("%d renewals asked of a computer that has no such route, want one", got)
	}
	if got := savedSession(t, sessions); got != "saved-session" {
		t.Errorf("the session is %q, want the one that was saved", got)
	}
	loaded(t, svc.Inventory)
}

// A phone that is paired with a computer again while a renewal of the session of the one before is under way keeps the new
// pairing: the answer of the renewal is not for it, and what it saved is not overwritten.
func TestARenewalThatEndsAfterAPairingChangesNothing(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{})
	release := d.hold(http.MethodPost, renewPath)
	startRun(t, svc)
	waitFor(t, "the renewal to be asked for", func() bool { return d.countOf(http.MethodPost, renewPath) == 1 })

	link := d.issueLink()
	candidate := loaded(t, func() Resource[Candidate] { return svc.Probe(link) })
	if err := svc.Pair(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}
	paired := savedSession(t, sessions)
	release()
	// The renewal that was under way answers now, with a session that it made for the one that the phone left.
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		if got := savedSession(t, sessions); got != paired {
			t.Fatalf("the session is %q, want the one that the pairing saved, %q: a renewal of the session that was left overwrote it", got, paired)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if svc.Status().Session != Paired {
		t.Errorf("the phone is %v", svc.Status().Session)
	}
	loaded(t, svc.Inventory)
}

// A renewal that the end of the app cancels changes nothing: nothing is known of what the computer did, and the app that
// starts again renews the session that is saved. Here the computer saw the request end before it was let go, and never
// handled it; one that handled it is TestARenewalThatTheEndOfTheAppCutShortIsAnsweredAgainWhenTheAppStarts. (Going to the
// background does not end a renewal: see service_renew_computer_test.go.)
func TestARenewalThatTheEndOfTheAppCancelsChangesNothing(t *testing.T) {
	d := newDesktop(t)
	d.renewSessions()
	servers, sessions := savedComputer(t, d)
	svc := renewingService(t, servers, sessions, Options{})
	release := d.hold(http.MethodPost, renewPath)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		svc.Run(ctx)
	}()
	waitFor(t, "the renewal to be asked for", func() bool { return d.countOf(http.MethodPost, renewPath) == 1 })

	cancel()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the app did not end while a renewal was under way")
	}
	// The request is let go once the computer has seen it end: it handles nothing then.
	waitFor(t, "the computer to see the renewal end", func() bool { return d.abandonedOf(http.MethodPost, renewPath) == 1 })
	release()
	if got := savedSession(t, sessions); got != "saved-session" {
		t.Errorf("a renewal that the end of the app cancelled changed the session to %q", got)
	}

	again := renewingService(t, servers, sessions, Options{})
	startRun(t, again)
	waitFor(t, "the phone to be paired", func() bool { return again.Status().Session == Paired })
	if got := savedSession(t, sessions); got == "saved-session" || !d.accepts(got) {
		t.Errorf("after the app started again the session is %q, want a new one that the computer accepts", got)
	}
	loaded(t, again.Inventory)
}
