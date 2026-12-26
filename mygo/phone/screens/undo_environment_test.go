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

package screens

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// twoPlaces gives the computer of fake a distribution besides its own environment.
func twoPlaces(fake *sdkFake) {
	fake.Environments = &remote.Environments{Environments: []remote.Environment{
		{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true},
		{ID: envUbuntu, Kind: remote.EnvironmentWSL, Name: "Ubuntu", Running: true},
	}}
}

// elsewhere is what the computer was asked of the distribution to write.
func elsewhere(fake *sdkFake) []sdkCall {
	var calls []sdkCall
	for _, what := range []struct{ method, path string }{
		{"POST", "/tasks"}, {"PUT", "/config"}, {"POST", "/projects"},
	} {
		calls = append(calls, fake.Requests(what.method, "/api/environments/"+envUbuntu+what.path)...)
	}
	return calls
}

// staysUntilClosed checks that the bar that says said is there a minute on, and that the person closes it.
func staysUntilClosed(t *testing.T, tt *ui.Tester, said string) {
	t.Helper()
	sdkWaitText(t, tt, said)
	tt.Advance(time.Minute)
	tt.Frame()
	if !sdkHasText(tt, said) {
		t.Fatalf("the bar went by itself; the frame shows %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("closing the bar: %v; the frame shows %q", err, tt.Texts())
	}
	sdkSettle(tt)
	if sdkHasText(tt, said) {
		t.Errorf("the bar is there after it was closed; the frame shows %q", tt.Texts())
	}
}

// An Undo pressed once the phone shows another environment goes on where the action was done: it reads and writes there, and where it
// leaves what was taken away, it says what that is, with that environment, until it is dismissed.
func TestAnUndoPressedOnAnotherEnvironmentGoesOnWhereTheActionWasDone(t *testing.T) {
	// stopped stops using go on the computer, as the task of which did says what it wrote, and then has the phone show the
	// distribution.
	stopped := func(t *testing.T, did func(*sdkFake)) (*sdkFake, *ui.Tester) {
		t.Helper()
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		root, tt := sdkActionsPage(t, fake)
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		acted(t, tt, fake, func() {
			finished(fake)
			goGone(fake)
			did(fake)
		})
		root.Service().SelectEnvironment(envUbuntu)
		sdkSettle(tt)
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		return fake, tt
	}

	t.Run("nothing changed there", func(t *testing.T) {
		fake, tt := stopped(t, func(*sdkFake) {})
		sdkWait(t, tt, "the version is not set again", func() bool { return len(sdkTaskRequests(t, fake)) > 1 })
		sdkSettle(tt)
		want := remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.22.0", Scope: remote.ScopeGlobal}
		if got := sdkTaskRequests(t, fake)[1:]; !slices.Equal(got, []remote.TaskRequest{want}) {
			t.Errorf("the Undo queued %+v, want %+v", got, want)
		}
		if got := elsewhere(fake); len(got) != 0 {
			t.Errorf("the Undo wrote in the environment that the phone shows: %+v", got)
		}
		if saysLeft(tt, undoUnread) || saysLeft(tt, undoKept) {
			t.Errorf("a message of something left: %q", tt.Texts())
		}
	})

	t.Run("changed there since", func(t *testing.T) {
		fake, tt := stopped(t, func(fake *sdkFake) {
			fake.Inventory.Installed.Value[0].Current, fake.Inventory.Installed.Value[0].HasCurrent = "1.21.0", true
		})
		staysUntilClosed(t, tt, "This computer: "+leftAs(globalGo, undoKept))
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the Undo wrote over what was changed since: %+v", got[1:])
		}
		if got := elsewhere(fake); len(got) != 0 {
			t.Errorf("the Undo wrote in the environment that the phone shows: %+v", got)
		}
	})

	t.Run("a tool of a project", func(t *testing.T) {
		fake := projectFake(t)
		twoPlaces(fake)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		if err := tt.Click("Actions: nodejs"); err != nil {
			t.Fatalf("Click(Actions: nodejs): %v", err)
		}
		sdkSettle(tt)
		if err := tt.Click("Remove from project"); err != nil {
			t.Fatalf("Click(Remove from project): %v", err)
		}
		acted(t, tt, fake, func() {
			finished(fake)
			fake.Projects.Projects[0].Tools[0] = remote.ProjectTool{Sdk: "nodejs", Required: "20.19.5", Current: "20.19.5", Plugin: true}
		})
		root.Service().SelectEnvironment(envUbuntu)
		sdkSettle(tt)
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		staysUntilClosed(t, tt, "This computer: "+leftAs(nodejsApp, undoKept))
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the Undo wrote over what was changed since: %+v", got[1:])
		}
	})

	t.Run("a project", func(t *testing.T) {
		fake := projectFake(t)
		twoPlaces(fake)
		root, tt := projectWindow(t, fake)
		projectOpen(t, root, tt, "/home/me/app")
		sdkWaitText(t, tt, "nodejs 22")
		root.removeProject("/home/me/app")
		sdkWaitText(t, tt, "Undo")
		root.Service().SelectEnvironment(envUbuntu)
		sdkSettle(tt)
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWait(t, tt, "the project is not put back", func() bool { return len(fake.Requests("POST", "/api/projects")) == 1 })
		if got := elsewhere(fake); len(got) != 0 {
			t.Errorf("the Undo wrote in the environment that the phone shows: %+v", got)
		}
	})

	// An Undo that was pressed before the phone left the computer writes nothing more, and says so. The offer of one that was
	// not pressed goes with the computer (TestTheOffersOfAComputerThatThePhoneLeftGo).
	t.Run("the phone leaves the computer as the Undo reads", func(t *testing.T) {
		fake := sdkDetailFake(t)
		twoPlaces(fake)
		root, tt := sdkActionsPage(t, fake)
		versionMenu(t, root, tt, "1.22.0")
		if err := tt.Click("Stop using"); err != nil {
			t.Fatalf("Click(Stop using): %v", err)
		}
		acted(t, tt, fake, func() {
			finished(fake)
			goGone(fake)
		})
		// The Undo reads the task first, which the computer answers once the phone has left it.
		read := "/api/tasks/" + strconv.Itoa(fake.Tasks[len(fake.Tasks)-1].ID)
		release := fake.HoldPath(read)
		if err := tt.Click("Undo"); err != nil {
			t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
		}
		sdkWait(t, tt, "the task is not read", func() bool { return len(fake.Requests("GET", read)) > 0 })
		if err := root.Service().Disconnect(); err != nil {
			t.Fatal(err)
		}
		sdkSettle(tt)
		release()
		staysUntilClosed(t, tt, "fake: "+leftAs(globalGo, undoUnread))
		if got := sdkTaskRequests(t, fake); len(got) != 1 {
			t.Errorf("the Undo wrote: %+v", got[1:])
		}
	})
}
