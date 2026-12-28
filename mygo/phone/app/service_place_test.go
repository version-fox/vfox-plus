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
		// A screen names the environment that it was for before its words.
		var about *remote.EnvironmentError
		if !errors.As(err, &about) || about.Environment != here.Environment || about.Computer != here.Computer {
			t.Errorf("%s that was not sent does not say what environment it was for: %+v", name, about)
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
	_, goneErr := svc.StartTaskAt(ctx, here, install)
	if !errors.Is(goneErr, ErrPlaceChanged) {
		t.Errorf("a call for the computer before a new pairing: %v, want ErrPlaceChanged", goneErr)
	}
	// A screen names the computer that the phone left, by what it counted, and the environment there.
	var about *remote.EnvironmentError
	if !errors.As(goneErr, &about) || about.Environment != here.Environment || about.Computer != here.Computer {
		t.Errorf("a call for the computer before a new pairing does not say which computer and environment: %+v", about)
	}
	if err := svc.Disconnect(); err != nil {
		t.Fatal(err)
	}
	_, noneErr := svc.StartTaskAt(ctx, here, install)
	// Nothing was sent for a person who disconnected, which is not said to be the computer's refusal.
	if KindOf(noneErr) != KindPlaceChanged {
		t.Errorf("a call of a phone that the person disconnected: %v, want it to be left undone", noneErr)
	}
	about = nil
	if !errors.As(noneErr, &about) || about.Computer != here.Computer {
		t.Errorf("a call of a phone that is paired with none does not say which computer it was for: %+v", about)
	}
}

// What was still to be sent when the phone came to have no computer is not sent, and says why it has none: it was left undone where
// the person disconnected, and what the computer did where that one let the phone go, as by revoking its pairing. It says so for
// what was asked at a place and for what was asked of none, names the computer that was lost, and does not take what another
// computer did for that of one that the person had left before.
func TestWhatIsNotSentWithoutAComputerSaysWhyThereIsNone(t *testing.T) {
	install := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "nodejs", Version: "20.19.0"}
	disconnect := func(t *testing.T, svc *Service) {
		t.Helper()
		if err := svc.Disconnect(); err != nil {
			t.Fatal(err)
		}
	}
	revoke := func(t *testing.T, d *desktop, svc *Service) {
		t.Helper()
		d.revoke()
		if err := svc.Quit(t.Context()); KindOf(err) != KindUnpaired {
			t.Fatalf("the answer of a computer that revoked the pairing: %v", err)
		}
	}
	for _, c := range []struct {
		name string
		// lose pairs a service and takes its computer away, and returns the place that the phone showed with it.
		lose func(t *testing.T) (*Service, Place)
		// at is what is said of what was still to be sent to that place, now of what is asked of no place.
		at, now Kind
	}{
		{"the person disconnected", func(t *testing.T) (*Service, Place) {
			svc := paired(t, newDesktop(t))
			here := svc.Place()
			disconnect(t, svc)
			return svc, here
		}, KindPlaceChanged, KindPlaceChanged},
		{"the computer revoked the pairing", func(t *testing.T) (*Service, Place) {
			d := newDesktop(t)
			svc := paired(t, d)
			here := svc.Place()
			revoke(t, d, svc)
			return svc, here
		}, KindUnpaired, KindUnpaired},
		{"the computer presents another certificate", func(t *testing.T) (*Service, Place) {
			d := newDesktop(t)
			servers, sessions := stores(t)
			if err := servers.Save(anotherRecord(t, d)); err != nil {
				t.Fatal(err)
			}
			if err := sessions.Save(d.issueSession("a-session")); err != nil {
				t.Fatal(err)
			}
			svc := newTestService(t, servers, sessions)
			here := svc.Place()
			startRun(t, svc)
			waitFor(t, "the certificate to be reported", func() bool { return svc.Status().Session == CertificateChanged })
			return svc, here
		}, KindCertificateChanged, KindCertificateChanged},
		{"the person disconnected, and the next computer revoked its pairing", func(t *testing.T) (*Service, Place) {
			d := newDesktop(t)
			svc := paired(t, d)
			here := svc.Place()
			disconnect(t, svc)
			pairedWith(t, svc, d)
			revoke(t, d, svc)
			return svc, here
		}, KindPlaceChanged, KindUnpaired},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, here := c.lose(t)
			ctx := t.Context()
			_, task := svc.StartTaskAt(ctx, here, install)
			undo := svc.AddProjectAt(ctx, here, "/home/you/project")
			svc.MarkNoticesAt(here, true, []string{"system"}, false, func([]string) { t.Error("a mark that was not made was told") })
			var said []Notice
			waitFor(t, "the mark to say why", marksOf(svc, &said))
			for what, err := range map[string]error{"a task": task, "an undo": undo, "a mark": said[0].Err} {
				var about *remote.EnvironmentError
				if named := errors.As(err, &about); KindOf(err) != c.at || !named || about.Computer != here.Computer || about.Environment != here.Environment {
					t.Errorf("%s: %v of kind %v about %+v, want kind %v about %+v", what, err, KindOf(err), about, c.at, here)
				}
			}
			lost := svc.Place().Computer - 1
			err := svc.Quit(ctx)
			var about *remote.EnvironmentError
			if named := errors.As(err, &about); KindOf(err) != c.now || !named || about.Computer != lost || about.Environment != "" {
				t.Errorf("quitting: %v of kind %v about %+v, want kind %v about computer %d", err, KindOf(err), about, c.now, lost)
			}
		})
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

// What an Undo reads and writes goes to the environment where the action was done, whichever the phone shows by then, but for the
// tasks, which are the computer's. Once the phone shows another computer, nothing is sent.
func TestWhatAnUndoReadsAndWritesGoesWhereTheActionWasDone(t *testing.T) {
	d := twoEnvironments(t)
	svc := paired(t, d)
	ctx := t.Context()
	svc.SelectEnvironment(outdatedBox)
	there := svc.Place()
	svc.SelectEnvironment(remote.LocalEnvironment)

	box := "/api/environments/" + outdatedBox
	use := remote.TaskRequest{Operation: remote.RequestUse, Sdk: "nodejs", Version: "20.19.0", Scope: remote.ScopeGlobal}
	calls := []struct {
		name, method, path string
		call               func() error
	}{
		{"InventoryAt", http.MethodGet, box + "/inventory", func() error { _, err := svc.InventoryAt(ctx, there); return err }},
		{"AliasesAt", http.MethodGet, box + "/sdks/nodejs/aliases", func() error { _, err := svc.AliasesAt(ctx, there, "nodejs"); return err }},
		{"ProjectsAt", http.MethodGet, box + "/projects", func() error { _, err := svc.ProjectsAt(ctx, there); return err }},
		{"UndoTaskAt", http.MethodPost, box + "/tasks", func() error { _, err := svc.UndoTaskAt(ctx, there, use); return err }},
		{"PutConfigAt", http.MethodPut, box + "/config", func() error { return svc.PutConfigAt(ctx, there, "proxy.url", "http://proxy.example") }},
		{"AddProjectAt", http.MethodPost, box + "/projects", func() error { return svc.AddProjectAt(ctx, there, "/work/app") }},
		{"RestoreFindingAt", http.MethodDelete, box + "/doctor/ignore", func() error { return svc.RestoreFindingAt(ctx, there, "sdk.drift:java@21") }},
		{"UndoPlanAt", http.MethodPost, box + "/plan/undo", func() error { _, err := svc.UndoPlanAt(ctx, there, "1"); return err }},
		{"TaskAt", http.MethodGet, "/api/tasks/1", func() error { _, err := svc.TaskAt(ctx, there, 1); return err }},
		{"TaskAtAfterTaken", http.MethodGet, "/api/tasks/1", func() error { _, err := svc.TaskAtAfterTaken(ctx, there, 1); return err }},
		{"TasksAt", http.MethodGet, "/api/tasks", func() error { _, err := svc.TasksAt(ctx, there); return err }},
		{"RestoreClearedAt", http.MethodPost, "/api/tasks/finished/restore", func() error { _, err := svc.RestoreClearedAt(ctx, there, 1); return err }},
	}
	for _, c := range calls {
		before := d.countOf(c.method, c.path)
		// The computer of the test answers not every one of them, which is no matter: they are asked there.
		if err := c.call(); errors.Is(err, ErrPlaceChanged) {
			t.Errorf("%s: %v", c.name, err)
		}
		if got := d.countOf(c.method, c.path) - before; got != 1 {
			t.Errorf("%s asked %s %s %d times, want once", c.name, c.method, c.path, got)
		}
	}

	// The environment that the phone shows and knows to be outdated refuses a change itself.
	svc.SelectEnvironment(outdatedBox)
	loaded(t, svc.Inventory)
	before := d.countOf(http.MethodPost, box+"/tasks")
	if _, err := svc.UndoTaskAt(ctx, there, use); !errors.Is(err, ErrReadOnly) {
		t.Errorf("an undo where vfox is outdated: %v, want ErrReadOnly", err)
	}
	if got := d.countOf(http.MethodPost, box+"/tasks"); got != before {
		t.Errorf("the computer was asked for a task %d times where vfox is outdated", got-before)
	}

	// Another computer: nothing goes anywhere.
	pairedWith(t, svc, d)
	for _, c := range calls {
		before := d.countOf(c.method, c.path)
		if err := c.call(); !errors.Is(err, ErrPlaceChanged) {
			t.Errorf("%s once the phone shows another computer: %v, want ErrPlaceChanged", c.name, err)
		}
		if got := d.countOf(c.method, c.path) - before; got != 0 {
			t.Errorf("%s asked the computer %d times once the phone shows another one", c.name, got)
		}
	}
}
