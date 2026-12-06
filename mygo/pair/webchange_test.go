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
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// Turning the access of other devices off ends the connection that asked for it: the answer, which says how things
// are then, comes whole before it does.
func TestTurningOtherDevicesOffIsAnsweredBeforeItIsApplied(t *testing.T) {
	f, port, session := remoteHost(t)
	for attempt := range 10 {
		status, body := tlsRequest(t, http.MethodPut, loopback(port)+"/api/web", session, `{"remote":false}`)
		if status != http.StatusOK {
			t.Fatalf("attempt %d: %d %s", attempt, status, body)
		}
		var dto pair.WebDTO
		decodeJSON(t, body, &dto)
		if dto.Remote || dto.Listening || len(dto.Addresses) != 0 || dto.Fingerprint != "" {
			t.Fatalf("attempt %d: the answer says how things are then: %s", attempt, body)
		}
		waitForStatus(t, f, "the server to stop", func(status pair.Status) bool { return !status.Remote })
		f.set(func(s *settings.AppSettings) { s.WebRemote = true })
		session = deviceOf(t, f, port)
	}
}

// A new port is listened on before the old server ends: the answer, which names it, comes whole, and the devices pair
// again there.
func TestAnotherPortIsAnsweredBeforeTheServerMoves(t *testing.T) {
	f, port, session := remoteHost(t)
	for attempt := range 5 {
		next := testsupport.FreePort(t)
		status, body := tlsRequest(t, http.MethodPut, loopback(port)+"/api/web", session, `{"port":`+strconv.Itoa(next)+`}`)
		if status != http.StatusOK {
			t.Fatalf("attempt %d: %d %s", attempt, status, body)
		}
		var dto pair.WebDTO
		decodeJSON(t, body, &dto)
		if !dto.Remote || dto.Port != next || !dto.Listening || dto.Fingerprint == "" || len(dto.Addresses) != 1 {
			t.Fatalf("attempt %d: the answer says how things are then: %s", attempt, body)
		}
		waitForStatus(t, f, "the server to move", func(status pair.Status) bool { return status.Remote && status.Port == next })
		// The session was of the server that ended.
		if status, _ := tlsRequest(t, http.MethodGet, loopback(next)+"/api/web", session, ""); status != http.StatusUnauthorized {
			t.Errorf("attempt %d: got %d", attempt, status)
		}
		if conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second); err == nil {
			_ = conn.Close()
			t.Errorf("attempt %d: the old port answers still", attempt)
		}
		port, session = next, deviceOf(t, f, next)
	}
}

// A port that cannot be listened on is refused, and nothing of the request is saved: the devices keep their connection.
func TestAPortThatCannotBeListenedOnChangesNothing(t *testing.T) {
	f, port, session := remoteHost(t)
	taken, err := net.Listen("tcp", "0.0.0.0:0") //nolint:gosec // The test takes the port that the server for other devices is to move to.
	if err != nil {
		t.Skipf("no interface to take a port on: %v", err)
	}
	defer func() { _ = taken.Close() }()
	busy := taken.Addr().(*net.TCPAddr).Port
	if !settings.ValidWebPort(busy) {
		t.Skipf("the system gave the port %d, which the settings do not accept", busy)
	}
	status, body := tlsRequest(t, http.MethodPut, loopback(port)+"/api/web", session, `{"port":`+strconv.Itoa(busy)+`,"lightweight":true}`)
	var refusal pair.Refusal
	decodeJSON(t, body, &refusal)
	if status != http.StatusConflict || refusal.Code != pair.CodePortUnavailable || refusal.Params["port"] != strconv.Itoa(busy) || refusal.Params["reason"] == "" {
		t.Fatalf("got %d: %s", status, body)
	}
	if current := f.model.Settings.Settings(); current.WebPort != port || current.Lightweight {
		t.Errorf("something was saved: %+v", current)
	}
	f.host.Apply()
	if status := f.host.Status(); !status.Remote || status.Port != port || status.RemoteError != "" {
		t.Errorf("the server stays: %v", status)
	}
	if status, body := tlsRequest(t, http.MethodGet, loopback(port)+"/api/web", session, ""); status != http.StatusOK {
		t.Errorf("the session stays: %d %s", status, body)
	}
}

// A change that leaves the connections as they are is applied before it is answered.
func TestAChangeThatEndsNoConnectionIsAppliedAtOnce(t *testing.T) {
	f, port, session := remoteHost(t)
	status, body := tlsRequest(t, http.MethodPut, loopback(port)+"/api/web", session, `{"lightweight":true,"remote":true,"port":`+strconv.Itoa(port)+`}`)
	if status != http.StatusOK || !strings.Contains(body, `"lightweight":true`) || !strings.Contains(body, `"listening":true`) {
		t.Fatalf("got %d: %s", status, body)
	}
	if !f.model.Settings.Settings().Lightweight {
		t.Error("not saved")
	}
}

// A host that is closed while a change waits to be applied leaves no server behind on the new port.
func TestAHostClosedBeforeItAppliedAChangeFreesTheNewPort(t *testing.T) {
	f, port, session := remoteHost(t)
	next := testsupport.FreePort(t)
	if status, body := tlsRequest(t, http.MethodPut, loopback(port)+"/api/web", session, `{"port":`+strconv.Itoa(next)+`}`); status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	f.host.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		listener, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.Itoa(next))) //nolint:gosec // The test looks whether the port is free.
		if err == nil {
			_ = listener.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the new port is still taken: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
