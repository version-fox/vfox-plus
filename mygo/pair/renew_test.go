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

package pair_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// accepted says whether the server takes the session as a paired device's, by asking for the list of the devices.
func accepted(t *testing.T, server *pair.Server, session string) bool {
	t.Helper()
	status, body := webGet(t, server.BaseURL()+"/api/devices", session)
	switch status {
	case http.StatusOK:
		return true
	case http.StatusUnauthorized:
		if !strings.Contains(body, pair.CodeNotPaired) {
			t.Errorf("a session that is refused is told %s", body)
		}
		return false
	}
	t.Fatalf("the list of the devices answered %d: %s", status, body)
	return false
}

// A renewal whose answer was lost is sent again with the session that the device has: that session is accepted for the
// grace of the server, and the renewal that it asks for again is answered with the session that the first request made.
// Sending the request again does what sending it once did, and the device ends up with a session that it knows.
func TestARenewalThatIsAskedAgainIsAnsweredWithTheSameSession(t *testing.T) {
	server := ownServer(t, pair.Options{SessionTTL: time.Hour})
	first := webSession(t, server)
	status, second := renew(t, server, first)
	if status != http.StatusNoContent || second == "" || second == first {
		t.Fatalf("got %d, %q", status, second)
	}
	// The answer was lost, and the device asks again with the session that it has.
	for range 3 {
		if status, again := renew(t, server, first); status != http.StatusNoContent || again != second {
			t.Fatalf("asking again with the session before the renewal: %d, %q, want 204 and the session of the first answer %q", status, again, second)
		}
	}
	// It does not make another device or another session: the one that it was told is the one that the device has.
	if devices := listedDevices(t, server, second); len(devices) != 1 {
		t.Errorf("a renewal that was asked again made a device: %+v", devices)
	}
	// It goes on with the session that it was told, which renews in its turn, and the one before that is gone for good.
	status, third := renew(t, server, second)
	if status != http.StatusNoContent || third == second || third == first {
		t.Fatalf("renewing with the session that the answer gave: %d, %q", status, third)
	}
	if status, _ := renew(t, server, first); status != http.StatusUnauthorized {
		t.Errorf("a session that two renewals replaced renews nothing: %d", status)
	}
	if accepted(t, server, first) {
		t.Error("a session that two renewals replaced is accepted")
	}
	// The one before the last renewal is accepted still, and asking again with it gives the last session.
	if status, again := renew(t, server, second); status != http.StatusNoContent || again != third {
		t.Errorf("asking again with the session before the last renewal: %d, %q, want 204 and %q", status, again, third)
	}
}

// The session that a renewal replaced is accepted for the grace of the server, whatever it is asked for, and no longer: a
// device that did not get the answer goes on with it, and a copy of it ends soon after the device has a new one.
func TestTheSessionThatARenewalReplacedIsAcceptedForTheGraceAndNoLonger(t *testing.T) {
	const grace = 500 * time.Millisecond
	server := ownServer(t, pair.Options{SessionTTL: time.Hour, RenewGrace: grace})
	first := webSession(t, server)
	id := currentDevice(t, server, first).ID
	_, second := renew(t, server, first)
	renewed := time.Now()
	if !accepted(t, server, second) {
		t.Fatal("the session that the renewal made is not accepted")
	}
	if !accepted(t, server, first) {
		t.Fatal("the session that the renewal replaced is not accepted while the server keeps it")
	}
	if got := currentDevice(t, server, first).ID; got != id {
		t.Errorf("the session before the renewal is of the device %s, want %s", got, id)
	}
	if status, _ := send(t, http.MethodGet, server.BaseURL()+"/api/token", first, "", ""); status != http.StatusOK {
		t.Errorf("the session before the renewal asks for a link: %d", status)
	}

	time.Sleep(time.Until(renewed.Add(grace + 150*time.Millisecond)))
	if accepted(t, server, first) {
		t.Error("the session that the renewal replaced is accepted after the grace")
	}
	if status, _ := renew(t, server, first); status != http.StatusUnauthorized {
		t.Errorf("renewing with the session that was replaced, after the grace: %d, want 401", status)
	}
	if !accepted(t, server, second) {
		t.Error("the session that the renewal made ended with the one that it replaced")
	}
}

// A session that a renewal replaced does not outlast what it would have lasted anyway: the grace is for the answers that
// got lost, and not a way to keep a session that has expired.
func TestAReplacedSessionDoesNotOutlastItsOwnExpiry(t *testing.T) {
	const ttl = 2 * time.Second
	server := ownServer(t, pair.Options{SessionTTL: ttl, RenewGrace: time.Hour})
	paired := time.Now()
	first := webSession(t, server)
	time.Sleep(ttl / 3)
	_, second := renew(t, server, first)
	if !accepted(t, server, first) {
		t.Fatal("the session before the renewal is not accepted within its time")
	}
	time.Sleep(time.Until(paired.Add(ttl + 300*time.Millisecond)))
	if accepted(t, server, first) {
		t.Error("a session that was replaced is accepted past its own expiry, because the grace is longer")
	}
	if status, _ := renew(t, server, first); status != http.StatusUnauthorized {
		t.Errorf("renewing with a session that expired: %d, want 401", status)
	}
	if !accepted(t, server, second) {
		t.Error("the session that the renewal made ended at the expiry of the one that it replaced")
	}
}

// Revoking a device ends the session that its renewal replaced as well, at once, whatever time is left of the grace.
func TestRevokingADeviceEndsTheSessionItsRenewalReplacedToo(t *testing.T) {
	server := ownServer(t, pair.Options{SessionTTL: time.Hour})
	other := webSession(t, server)
	first := webSession(t, server)
	id := currentDevice(t, server, first).ID
	_, second := renew(t, server, first)
	if !accepted(t, server, first) || !accepted(t, server, second) {
		t.Fatal("both sessions of the device are accepted before it is revoked")
	}
	if revoked := server.Revoke(id); len(revoked) != 1 {
		t.Fatalf("revoked %v", revoked)
	}
	for name, session := range map[string]string{"the session that the renewal made": second, "the session that it replaced": first} {
		if accepted(t, server, session) {
			t.Errorf("%s is accepted after its device was revoked", name)
		}
	}
	if status, _ := renew(t, server, first); status != http.StatusUnauthorized {
		t.Errorf("a revoked device renews with the session that it had: %d, want 401", status)
	}
	if !accepted(t, server, other) {
		t.Error("another device lost its session")
	}
}
