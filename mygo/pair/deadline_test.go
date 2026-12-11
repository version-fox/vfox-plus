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
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// slowServer is a server whose requests wait for vfox for no more than load, and one of an environment that takes margin
// more to start, with a vfox whose commands whose arguments begin with the keys of slow take as long as their values.
func slowServer(t *testing.T, load, margin time.Duration, slow map[string]time.Duration, environments ...env.Environment) (*pair.Server, string) {
	t.Helper()
	t.Cleanup(pair.SetPatience(load, margin))
	runner := testsupport.FixtureRunner()
	for prefix, d := range slow {
		runner.SlowDown(prefix, d)
	}
	model := testModel(t, runner, environments...)
	server := webServer(t, model)
	return server, webSession(t, server)
}

// timed is the answer of a GET, and how long it took.
func timed(t *testing.T, method, url, session, body string) (int, string, time.Duration) {
	t.Helper()
	started := time.Now()
	status, answer := send(t, method, url, session, body, "")
	return status, answer, time.Since(started)
}

// A request waits for vfox for one deadline, whatever the number of the things that it waits for: the lists of the
// inventory that arrive, each in less time than it is given, together in more, are not waited for in turn.
func TestAnInventoryAnswersWhatItHasWhenItsDeadlineComes(t *testing.T) {
	server, session := slowServer(t, 600*time.Millisecond, time.Second, map[string]time.Duration{
		"list": 500 * time.Millisecond, "available": time.Second, "config": 1500 * time.Millisecond,
	})
	status, body, took := timed(t, http.MethodGet, server.BaseURL()+"/api/inventory?refresh=installed&refresh=registry", session, "")
	if status != http.StatusOK || !strings.Contains(body, `"complete":false`) {
		t.Errorf("what is not there at the deadline is not waited for: %d %s", status, body)
	}
	if took > 1100*time.Millisecond {
		t.Errorf("the request waited for each list in turn: %v", took)
	}
}

func TestTheVersionsOfAPluginAreTimedOutOnceAndNotForEachThingTheyNeed(t *testing.T) {
	server, session := slowServer(t, 800*time.Millisecond, time.Second, map[string]time.Duration{
		"info nodejs": 600 * time.Millisecond, "search nodejs": 5 * time.Second, "alias list nodejs": 5 * time.Second,
	})
	for _, path := range []string{"/api/sdks/nodejs/versions", "/api/sdks/nodejs/aliases"} {
		status, body, took := timed(t, http.MethodGet, server.BaseURL()+path, session, "")
		var refusal pair.Refusal
		decodeJSON(t, body, &refusal)
		if status != http.StatusGatewayTimeout || refusal.Code != pair.CodeTimeout {
			t.Errorf("%s: got %d %s", path, status, body)
		}
		if took > 1200*time.Millisecond {
			t.Errorf("%s: the request waited for the metadata, then for the files, then for the versions: %v", path, took)
		}
	}
}

// Every request has the deadline, the doctor among them, which waited for as long as vfox took.
func TestTheDoctorIsTimedOut(t *testing.T) {
	server, session := slowServer(t, 500*time.Millisecond, time.Second, map[string]time.Duration{"doctor": 4 * time.Second})
	for _, path := range []string{"/api/doctor", "/api/doctor?sdk=nodejs"} {
		status, body, took := timed(t, http.MethodGet, server.BaseURL()+path, session, "")
		var refusal pair.Refusal
		decodeJSON(t, body, &refusal)
		if status != http.StatusGatewayTimeout || refusal.Code != pair.CodeTimeout || took > 2*time.Second {
			t.Errorf("%s: got %d %s after %v", path, status, body, took)
		}
	}
}

// The wait for the report of the whole environment ends with the deadline, as the wait of the request for it does, and either is
// seen first. When the request sees the end of the work first, which a loaded machine makes it do now and then (CI saw it in one run
// of the test above), the work has ended with the error of the deadline, and the answer is the timeout all the same, and not a 502
// that says "context deadline exceeded".
func TestTheDoctorSaysItTimedOutWhenTheEndOfTheWorkIsSeenFirst(t *testing.T) {
	server, session := slowServer(t, 300*time.Millisecond, time.Second, map[string]time.Duration{"doctor": time.Minute})
	t.Cleanup(pair.SeeTheWorkEndFirst())
	status, body, took := timed(t, http.MethodGet, server.BaseURL()+"/api/doctor", session, "")
	var refusal pair.Refusal
	decodeJSON(t, body, &refusal)
	if status != http.StatusGatewayTimeout || refusal.Code != pair.CodeTimeout || took > 2*time.Second {
		t.Errorf("got %d %s after %v", status, body, took)
	}
}

func TestTheEndOfTheDeadlineIsTheEndOfTheWait(t *testing.T) {
	expired, cancelExpired := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancelExpired()
	<-expired.Done()
	alive, cancelAlive := context.WithCancel(context.Background())
	defer cancelAlive()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for name, c := range map[string]struct {
		ctx  context.Context
		err  error
		want bool
	}{
		"the deadline, and what waited for it":    {expired, context.DeadlineExceeded, true},
		"the deadline, in a wrapped error":        {expired, fmt.Errorf("checking: %w", context.DeadlineExceeded), true},
		"a request that the client gave up":       {canceled, context.Canceled, true},
		"a deadline that did not come":            {alive, context.DeadlineExceeded, false},
		"another error, once the deadline came":   {expired, errors.New("vfox is broken"), false},
		"a wait that did not end with an error":   {expired, nil, false},
		"the deadline of another wait, canceled":  {canceled, context.DeadlineExceeded, false},
		"a client that gave up, but not an error": {canceled, nil, false},
	} {
		if got := pair.EndedWithTheDeadline(c.ctx, c.err); got != c.want {
			t.Errorf("%s: EndedWithTheDeadline = %t, want %t", name, got, c.want)
		}
	}
}

// What changes something has the deadline too: it says so when vfox does not answer in time, and that the change may
// still be made.
func TestWhatChangesSomethingIsTimedOutToo(t *testing.T) {
	server, session := slowServer(t, 500*time.Millisecond, time.Second, map[string]time.Duration{
		"config": 4 * time.Second, "alias list": 4 * time.Second,
	})
	for name, call := range map[string]func() (int, string, time.Duration){
		"a configuration key": func() (int, string, time.Duration) {
			return timed(t, http.MethodPut, server.BaseURL()+"/api/config", session, `{"key":"proxy.enable","value":"true"}`)
		},
		"a link, whose name is asked of vfox": func() (int, string, time.Duration) {
			return timed(t, http.MethodPost, server.BaseURL()+"/api/tasks", session, `{"operation":"link","sdk":"nodejs","version":"system","path":"/usr/local"}`)
		},
	} {
		status, body, took := call()
		var refusal pair.Refusal
		decodeJSON(t, body, &refusal)
		if status != http.StatusGatewayTimeout || refusal.Code != pair.CodeTimeout || took > 2*time.Second {
			t.Errorf("%s: got %d %s after %v", name, status, body, took)
		}
	}
}

// slowStart is an environment that takes as long to start as it is let.
type slowStart struct {
	*testsupport.FakeEnvironment
	release chan struct{}
}

func (s slowStart) Start(ctx context.Context) error {
	select {
	case <-s.release:
		return s.FakeEnvironment.Start(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Starting an environment has the deadline and a margin for the connection that asks a person a question.
func TestStartingAnEnvironmentIsTimedOut(t *testing.T) {
	place := slowStart{
		FakeEnvironment: testsupport.NewFakeEnvironment(env.Info{ID: "wsl:Ubuntu", Kind: env.KindWSL, Name: "Ubuntu"}, testsupport.FixtureRunner(), t.TempDir()),
		release:         make(chan struct{}),
	}
	t.Cleanup(func() { close(place.release) })
	server, session := slowServer(t, 400*time.Millisecond, 200*time.Millisecond, nil, place)
	status, body, took := timed(t, http.MethodPost, server.BaseURL()+"/api/environments/"+"wsl:Ubuntu"+"/start", session, "")
	var refusal pair.Refusal
	decodeJSON(t, body, &refusal)
	if status != http.StatusGatewayTimeout || refusal.Code != pair.CodeTimeout {
		t.Fatalf("got %d %s", status, body)
	}
	if took < 500*time.Millisecond || took > 2*time.Second {
		t.Errorf("the start has the deadline and its margin: %v", took)
	}
}
