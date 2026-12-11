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
	"strconv"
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

// A call that an action makes for a place, the computer and the environment that the phone showed when it
// started, goes there or nowhere: once the phone shows another environment or another computer, or none, it is
// refused before anything is sent, also where the other place would take the call.
func TestACallForAPlaceIsRefusedOnceThePhoneShowsAnother(t *testing.T) {
	d := twoEnvironments(t)
	svc := paired(t, d)
	ctx := t.Context()
	here := svc.Place()
	install := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "nodejs", Version: "20.19.0"}
	links := []remote.LinkedInstall{{Version: "1.23.4", Path: "/usr/local/go"}}
	inDistribution := "/api/environments/" + outdatedBox + "/tasks"

	// Where the phone shows the place, the calls are those that StartTask and AddAndLink make.
	if _, err := svc.StartTaskAt(ctx, here, install); err != nil {
		t.Fatalf("StartTaskAt: %v", err)
	}
	if _, err := svc.AddAndLinkAt(ctx, here, "golang", links); err != nil {
		t.Fatalf("AddAndLinkAt: %v", err)
	}
	if got := d.linkedPlugins(); len(got) != 1 || got[0].path != "/api/tasks" {
		t.Errorf("the computer was asked to add %+v", got)
	}

	// Another environment: nothing is sent to it, nor to the computer.
	svc.SelectEnvironment(outdatedBox)
	_, taskErr := svc.StartTaskAt(ctx, here, install)
	_, linkErr := svc.AddAndLinkAt(ctx, here, "golang", links)
	for name, err := range map[string]error{"a task": taskErr, "an addition": linkErr} {
		if !errors.Is(err, ErrPlaceChanged) || KindOf(err) != KindPlaceChanged {
			t.Errorf("%s of the computer, while the phone shows a distribution: %v, want ErrPlaceChanged", name, err)
		}
	}
	if n := d.countOf(http.MethodPost, inDistribution); n != 0 {
		t.Errorf("%d requests went to the distribution that the call was not made for", n)
	}
	if n := d.countOf(http.MethodPost, "/api/tasks"); n != 2 {
		t.Errorf("%d requests went to the computer, want the two that were made while it was shown", n)
	}

	// The place of the distribution is where its own calls go, and the place of before, shown again, is the place again.
	there := svc.Place()
	if _, err := svc.StartTaskAt(ctx, there, install); err != nil {
		t.Fatalf("StartTaskAt in the distribution: %v", err)
	}
	if n := d.countOf(http.MethodPost, inDistribution); n != 1 {
		t.Errorf("%d requests went to the distribution, want its own call", n)
	}
	svc.SelectEnvironment(remote.LocalEnvironment)
	if _, err := svc.StartTaskAt(ctx, here, install); err != nil {
		t.Errorf("a call for the computer, shown again: %v", err)
	}
	if _, err := svc.StartTaskAt(ctx, there, install); !errors.Is(err, ErrPlaceChanged) {
		t.Errorf("a call for the distribution, while the computer is shown: %v, want ErrPlaceChanged", err)
	}

	// Another computer, as a new pairing is, and none, as a disconnection leaves.
	pairedWith(t, svc, d)
	if _, err := svc.StartTaskAt(ctx, here, install); !errors.Is(err, ErrPlaceChanged) {
		t.Errorf("a call for the computer before a new pairing: %v, want ErrPlaceChanged", err)
	}
	if err := svc.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartTaskAt(ctx, here, install); KindOf(err) != KindUnpaired {
		t.Errorf("a call of a phone that is paired with none: %v, want it to be unpaired", err)
	}
}

// A call that waits for the computer is not moved by a person who switches meanwhile: it goes where it was made,
// and the calls of the same action that follow are refused, which is what the links of a selection are.
func TestACallThatWaitsStaysWhereItWasMadeAndTheNextOnesAreRefused(t *testing.T) {
	d := twoEnvironments(t)
	svc := paired(t, d)
	here := svc.Place()
	install := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "nodejs", Version: "20.19.0"}
	release := d.hold(http.MethodPost, "/api/tasks")
	first := make(chan error, 1)
	go func() {
		_, err := svc.StartTaskAt(t.Context(), here, install)
		first <- err
	}()
	waitFor(t, "the first call to arrive", func() bool { return d.countOf(http.MethodPost, "/api/tasks") == 1 })
	svc.SelectEnvironment(outdatedBox)
	release()
	if err := <-first; err != nil {
		t.Fatalf("the call that was on its way: %v", err)
	}
	if _, err := svc.StartTaskAt(t.Context(), here, install); !errors.Is(err, ErrPlaceChanged) {
		t.Errorf("the next call of the action: %v, want ErrPlaceChanged", err)
	}
	if n := d.countOf(http.MethodPost, "/api/environments/"+outdatedBox+"/tasks"); n != 0 {
		t.Errorf("%d requests went to the distribution that was switched to", n)
	}
	if n := d.countOf(http.MethodPost, "/api/tasks"); n != 1 {
		t.Errorf("%d requests went to the computer, want the one that was on its way", n)
	}
}

// Installing what a project misses is one call for the folder of a project of an environment, which the button of
// its page makes for the place where the person pressed it: once the phone shows another environment or another
// computer, nothing is sent, where the folder would be another one, or none.
func TestInstallingWhatAProjectMissesGoesToThePlaceWhereItWasAskedFor(t *testing.T) {
	d := twoEnvironments(t)
	svc := paired(t, d)
	ctx := t.Context()
	here := svc.Place()
	tasks, err := svc.InstallProjectAt(ctx, here, "/work/app")
	if err != nil {
		t.Fatalf("InstallProjectAt: %v", err)
	}
	if len(tasks) != 1 || tasks[0].Sdk != "golang" || tasks[0].Version != "1.27.0" {
		t.Errorf("the installation queued %+v", tasks)
	}
	svc.SelectEnvironment(outdatedBox)
	if _, err := svc.InstallProjectAt(ctx, here, "/work/app"); !errors.Is(err, ErrPlaceChanged) {
		t.Errorf("an installation for the computer, while the phone shows a distribution: %v, want ErrPlaceChanged", err)
	}
	svc.SelectEnvironment(remote.LocalEnvironment)
	pairedWith(t, svc, d)
	if _, err := svc.InstallProjectAt(ctx, here, "/work/app"); !errors.Is(err, ErrPlaceChanged) {
		t.Errorf("an installation for the computer before a new pairing: %v, want ErrPlaceChanged", err)
	}
	if n := d.countOf(http.MethodPost, "/api/environments/"+outdatedBox+"/projects/install"); n != 0 {
		t.Errorf("%d installations went to the distribution that the call was not made for", n)
	}
	if n := d.countOf(http.MethodPost, "/api/projects/install"); n != 1 {
		t.Errorf("%d installations went to the computer, want the one that was made while it was shown", n)
	}
}

// An answer that comes once the phone shows another computer is not put among what it shows of that one: the settings of the
// connection, the environments and where installing vfox stands of the computer before stay with it. Connecting an SSH host can
// take minutes, while the computer waits for its password, and looking for the environments again as long.
func TestAnAnswerOfTheComputerBeforeIsNotShownForTheNewOne(t *testing.T) {
	port := 9000
	other := func(t *testing.T) *desktop {
		d := twoEnvironments(t)
		d.web.Port = 7000
		d.environments[1].Name = "other"
		d.setInstaller(remote.LocalEnvironment, plannedInstall("1.2.0"))
		return d
	}
	web := func(t *testing.T, svc *Service) string {
		value, _ := svc.Web().Value()
		return strconv.Itoa(value.Port)
	}
	environments := func(t *testing.T, svc *Service) string {
		value, _ := svc.Environments().Value()
		if len(value.Environments) < 2 {
			return fmt.Sprintf("%v", value.Environments)
		}
		return value.Environments[1].Name
	}
	installer := func(t *testing.T, svc *Service) string {
		value, ok := svc.Installer(remote.LocalEnvironment).Value()
		if !ok || value.Plan == nil {
			return "none"
		}
		return value.Plan.Version + " " + value.Phase
	}
	for name, c := range map[string]struct {
		method, path string
		call         func(ctx context.Context, svc *Service) error
		read         func(t *testing.T, svc *Service) string
		want         string
	}{
		"the connection": {
			http.MethodPut, "/api/web",
			func(ctx context.Context, svc *Service) error {
				_, err := svc.PutWeb(ctx, remote.WebPatch{Port: &port})
				return err
			},
			web, "7000",
		},
		"a started environment": {
			http.MethodPost, "/api/environments/" + stoppedBox + "/start",
			func(ctx context.Context, svc *Service) error { return svc.StartEnvironment(ctx, stoppedBox) },
			environments, "other",
		},
		"the environments looked for again": {
			http.MethodPost, "/api/environments/refresh",
			func(ctx context.Context, svc *Service) error { return svc.RefreshEnvironments(ctx) },
			environments, "other",
		},
		"an install of vfox": {
			http.MethodPost, "/api/vfox/installer",
			func(ctx context.Context, svc *Service) error {
				return svc.InstallVfox(ctx, remote.LocalEnvironment, "1.1.0")
			},
			installer, "1.2.0 " + remote.InstallPlanned,
		},
	} {
		t.Run(name, func(t *testing.T) {
			before, after := twoEnvironments(t), other(t)
			before.setInstaller(remote.LocalEnvironment, plannedInstall("1.1.0"))
			svc := paired(t, before)
			release := before.hold(c.method, c.path)
			done := make(chan error, 1)
			go func() { done <- c.call(context.Background(), svc) }()
			waitFor(t, "the request", func() bool { return before.countOf(c.method, c.path) == 1 })

			pairedWith(t, svc, after)
			loaded(t, svc.Web)
			loaded(t, svc.Environments)
			loaded(t, func() Resource[remote.Installer] { return svc.Installer(remote.LocalEnvironment) })
			release()
			if err := <-done; err != nil {
				t.Fatalf("the call: %v", err)
			}
			if got := c.read(t, svc); got != c.want {
				t.Errorf("the phone shows %q of the new computer, want %q", got, c.want)
			}
		})
	}
}
