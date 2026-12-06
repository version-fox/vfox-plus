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
	"errors"
	"net/http"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// The place of the phone is the computer and the environment that it shows, and each of
// a new pairing, a disconnection, the end of the session and another environment makes
// another one; reading it, and the settings that change nothing of it, make none.
func TestThePlaceChangesWithTheComputerAndTheEnvironment(t *testing.T) {
	d := newDesktop(t)
	svc := paired(t, d)
	first := svc.Place()
	if first.Environment != remote.LocalEnvironment {
		t.Fatalf("the place of a phone that shows the computer is %+v", first)
	}
	if again := svc.Place(); again != first {
		t.Errorf("the place changed by itself: %+v, was %+v", again, first)
	}
	svc.SelectEnvironment("wsl:Ubuntu")
	inside := svc.Place()
	if inside == first || inside.Computer != first.Computer || inside.Environment != "wsl:Ubuntu" {
		t.Errorf("the place in a distribution is %+v, want the same computer and the distribution", inside)
	}
	svc.SelectEnvironment(remote.LocalEnvironment)
	if back := svc.Place(); back != first {
		t.Errorf("the place back on the computer is %+v, want %+v", back, first)
	}

	// The same computer, paired again, is another computer for what was opened for the first.
	link := d.issueLink()
	candidate := loaded(t, func() Resource[Candidate] { return svc.Probe(link) })
	if err := svc.Pair(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}
	pairedAgain := svc.Place()
	if pairedAgain == first || pairedAgain.Computer <= first.Computer {
		t.Errorf("the place after a new pairing is %+v, want another computer than %+v", pairedAgain, first)
	}
	if err := svc.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if gone := svc.Place(); gone.Computer <= pairedAgain.Computer {
		t.Errorf("the place after a disconnection is %+v, want another computer than %+v", gone, pairedAgain)
	}
}

func TestTheEndOfTheSessionIsAnotherPlace(t *testing.T) {
	d := newDesktop(t)
	svc := paired(t, d)
	startRun(t, svc)
	before := svc.Place()
	d.revoke()
	svc.Refresh()
	waitFor(t, "the end of the session", func() bool { return svc.Status().Session == NeedsPairing })
	if after := svc.Place(); after == before {
		t.Errorf("the place is %+v after the computer refused the phone", after)
	}
}

// Another port, and turning other devices off, end every session of the computer, the
// phone's too: the phone forgets its session, needs pairing, and keeps the computer.
func TestAnotherPortAndTurningOtherDevicesOffEndTheSession(t *testing.T) {
	port, off, on := 9000, false, true
	for name, patch := range map[string]remote.WebPatch{
		"another port":           {Port: &port},
		"other devices off":      {Remote: &off},
		"another port and off":   {Port: &port, Remote: &off},
		"another port, still on": {Port: &port, Remote: &on},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesktop(t)
			svc := paired(t, d)
			before := svc.Place()
			state, err := svc.PutWeb(t.Context(), patch)
			if err != nil {
				t.Fatal(err)
			}
			if got := svc.Status(); got.Session != NeedsPairing || got.Server.Base == "" || !errors.Is(got.Cause, remote.ErrUnpaired) {
				t.Errorf("the status after the change is %+v, want a computer that needs pairing", got)
			}
			if _, err := svc.sessions.Load(); !errors.Is(err, store.ErrNoSession) {
				t.Errorf("the session is still saved: %v", err)
			}
			if _, err := svc.servers.Load(); err != nil {
				t.Errorf("the computer is no longer saved: %v", err)
			}
			if after := svc.Place(); after == before {
				t.Errorf("the place did not change with the session")
			}
			if patch.Port != nil && state.Port != *patch.Port {
				t.Errorf("the answer has the port %d", state.Port)
			}
		})
	}
}

// What does not end the sessions leaves the phone paired, and so does a change that the
// computer refuses: it saves nothing.
func TestOtherChangesOfTheConnectionKeepTheSession(t *testing.T) {
	on, light := true, true
	d := newDesktop(t)
	svc := paired(t, d)
	before := svc.Place()
	for name, patch := range map[string]remote.WebPatch{"other devices on": {Remote: &on}, "lightweight": {Lightweight: &light}} {
		if _, err := svc.PutWeb(t.Context(), patch); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := svc.Status().Session; got != Paired {
			t.Errorf("%s: the phone is %v", name, got)
		}
	}
	port := 9000
	d.fail(http.MethodPut, "/api/web", http.StatusConflict)
	_, err := svc.PutWeb(t.Context(), remote.WebPatch{Port: &port})
	if !errors.Is(err, remote.ErrConflict) {
		t.Fatalf("a port that the computer refuses ends with %v, want ErrConflict", err)
	}
	if got := svc.Status().Session; got != Paired {
		t.Errorf("the phone is %v after a port that was refused", got)
	}
	if _, err := svc.sessions.Load(); err != nil {
		t.Errorf("the session was forgotten: %v", err)
	}
	if after := svc.Place(); after != before {
		t.Errorf("the place changed to %+v with changes that end nothing", after)
	}
}

// The list of the tasks comes with the computer that it is of, as Place counts the computers,
// read in one step: the window tells the first list of a computer from a later list of the same one
// by it, and a computer that changes between two reads would be taken for the same.
func TestTheTasksComeWithTheComputerTheyAreOf(t *testing.T) {
	d := newDesktop(t)
	svc := paired(t, d)
	if _, computer := svc.TasksOf(); computer != svc.Place().Computer {
		t.Fatalf("the tasks are of computer %d, the phone shows %d", computer, svc.Place().Computer)
	}
	if got := loaded(t, svc.Tasks); len(got) == 0 {
		t.Fatal("the tasks of the computer did not load")
	}
	_, computer := svc.TasksOf()
	svc.Refresh()
	if _, again := svc.TasksOf(); again != computer {
		t.Errorf("a refresh of the tasks made another computer of it: %d, was %d", again, computer)
	}

	// A new pairing, with the same computer too, is another computer, and its list has not loaded.
	link := d.issueLink()
	candidate := loaded(t, func() Resource[Candidate] { return svc.Probe(link) })
	if err := svc.Pair(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}
	fresh, next := svc.TasksOf()
	if next <= computer || next != svc.Place().Computer {
		t.Errorf("the tasks after a new pairing are of computer %d, was %d, and the phone shows %d", next, computer, svc.Place().Computer)
	}
	if _, shown := fresh.Value(); shown {
		t.Error("the tasks of the computer before are shown for the new one")
	}
	loaded(t, svc.Tasks)
	if err := svc.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if _, gone := svc.TasksOf(); gone <= next {
		t.Errorf("the tasks after a disconnection are of computer %d, was %d", gone, next)
	}
}
