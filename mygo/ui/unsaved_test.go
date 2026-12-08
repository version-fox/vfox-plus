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

package ui

import (
	"errors"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// refusingAppWith is the application with runner, whose settings are saved until ready has run, and cannot be saved
// from then on.
func refusingAppWith(t *testing.T, runner *testsupport.FakeProcessRunner, height int, ready func(ta *testApp)) (*testApp, *refusingStore) {
	t.Helper()
	store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
	ta := newTestApp(t, runner, windowWidth, height, store)
	ta.start()
	if ready != nil {
		ready(ta)
	}
	store.refuse(errors.New("the disk is full"))
	return ta, store
}

// waitOutTheSnackBar lets the snack bar that shows go, so that the next one is the one that a test reads.
func (ta *testApp) waitOutTheSnackBar() {
	ta.t.Helper()
	ta.tester.Advance(time.Minute)
	ta.settle()
	if ta.text(notSaved) {
		ta.t.Fatalf("the snack bar stays: %q", ta.texts())
	}
}

// The changes of the settings that the pages make besides those of the settings page say that the settings were not
// saved, and why, where they could not be: the labels of the rail, the vfox that is chosen, a project that is added or
// forgotten, the distribution of a plugin that is listed, the port of other devices and the vfox that is installed.
// Each was only written to the log, and the change was gone after a restart.
func TestTheOtherChangesOfTheSettingsSayWhenTheyAreNotSaved(t *testing.T) {
	t.Run("the labels of the navigation rail", func(t *testing.T) {
		ta, _ := refusingAppWith(t, testsupport.FixtureRunner(), windowHeight, nil)
		ta.button("Show labels")
		ta.mustText(notSaved)
		if !ta.app.workspace.Settings.Settings().RailExpanded {
			t.Error("the rail that was not saved does not show its labels")
		}
	})

	t.Run("the vfox that is chosen", func(t *testing.T) {
		ta, store := refusingAppWith(t, testsupport.FixtureRunner(), 3000, nil)
		ta.button("Settings")
		ta.desktop.choose("/opt/vfox/vfox")
		ta.button("Browse…")
		ta.until("the executable", func() bool { return ta.app.model().Preference().VfoxExecutable == "/opt/vfox/vfox" })
		ta.settle()
		ta.mustText(notSaved)
		if got := store.Load().Environment(ta.app.model().ID()).VfoxExecutable; got != "" {
			t.Errorf("the store holds %q", got)
		}
		ta.waitOutTheSnackBar()
		ta.untilVfoxChecked()
		ta.button("Detect automatically")
		ta.mustText(notSaved)
		if got := ta.app.model().Preference().VfoxExecutable; got != "" {
			t.Errorf("the vfox in use is %q", got)
		}
	})

	t.Run("a project that is added, and forgotten", func(t *testing.T) {
		folder := projectFolder(t, "[tools]\nmaven = \"3.9.16\"\n")
		ta, _ := refusingAppWith(t, projectRunner(), windowHeight, nil)
		ta.button("Projects")
		ta.addProject(folder)
		ta.mustText(notSaved)
		if projects := ta.app.model().Preference().Projects; !slices.Equal(projects, []string{folder}) {
			t.Fatalf("the projects in use are %q", projects)
		}
		ta.waitOutTheSnackBar()
		ta.click(kit.RoleButton, "More actions")
		ta.click(kit.RoleMenuItem, "Remove from list")
		ta.mustText(notSaved)
		if projects := ta.app.model().Preference().Projects; len(projects) != 0 {
			t.Errorf("the projects in use are %q", projects)
		}
	})

	t.Run("the distribution of a plugin that is listed", func(t *testing.T) {
		ta, _ := refusingAppWith(t, javaRunner(), windowHeight, nil)
		ta.openAvailable("java")
		ta.button("Distribution: OpenJDK")
		field, ok := ta.find(kit.RoleTextField, "Search by name or short name")
		if !ok {
			t.Fatalf("no field of the distributions: %q", ta.texts())
		}
		ta.fill(field, "tem", false)
		ta.item("Temurin")
		ta.mustText(notSaved)
		if got := ta.app.workspace.RememberedSearch("java"); got != "tem" {
			t.Errorf("the distribution in use is %q", got)
		}
	})

	t.Run("the port of other devices", func(t *testing.T) {
		ta, store := refusingAppWith(t, testsupport.FixtureRunner(), 3000, func(ta *testApp) {
			ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, testsupport.FreePort(t) })
			ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
		})
		ta.button("Settings")
		field, ok := ta.fieldIn("Port")
		if !ok {
			t.Fatalf("no field for the port: %q", ta.texts())
		}
		port := testsupport.FreePort(t)
		ta.fill(field, itoa(port), true)
		ta.mustText(notSaved)
		if got := ta.app.workspace.Settings.Settings().WebPort; got != port || store.Load().WebPort == port {
			t.Errorf("the port in use is %d, and the store holds %d", got, store.Load().WebPort)
		}
	})

	t.Run("the vfox that is installed", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the program of the test is a script")
		}
		runner := testsupport.FixtureRunner()
		runner.SetMissingExecutable(true)
		store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
		ta := newTestApp(t, runner, windowWidth, windowHeight, store)
		ta.serveReleases(nil)
		ta.app.workspace.Start()
		ta.until("vfox to be missing", func() bool { return ta.app.model().Vfox.Availability() == state.VfoxNotFound })
		ta.settle()
		store.refuse(errors.New("the disk is full"))
		ta.openInstall()
		ta.runner.SetMissingExecutable(false)
		ta.button("Install")
		ta.until("the install", func() bool { return !ta.app.model().Installer.State().Phase.Busy() })
		ta.settle()
		got := ta.app.model().Installer.State()
		if got.Phase != state.InstallFailed || ta.app.model().Vfox.Availability() != state.VfoxReady {
			t.Fatalf("%v %v, vfox is %v", got.Phase, got.Err, ta.app.model().Vfox.Availability())
		}
		ta.mustContain("vfox 1.1.0 is installed at ")
		ta.mustText(notSaved)
		// Tried again once the disk has room, it saves the vfox that it chose.
		store.refuse(nil)
		ta.button("Retry")
		ta.until("the install again", func() bool { return ta.app.model().Installer.State().Phase == state.InstallDone })
		if got, want := store.Load().Environment(ta.app.model().ID()).VfoxExecutable, ta.app.model().Preference().VfoxExecutable; got != want || got == "" {
			t.Errorf("the store holds %q, the settings %q", got, want)
		}
	})
}
