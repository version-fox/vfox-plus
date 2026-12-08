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
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// inUbuntu is a phone that shows the distribution Ubuntu of a computer with several
// environments, whose vfox runs and has rust.
func inUbuntu(t *testing.T) (*pairDesktop, *Root, *ui.Tester) {
	t.Helper()
	fd := newPairDesktop(t).withEnvironments()
	fd.inventories[envUbuntu] = envInventory("1.1.0", "ready", "rust")
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitFor(t, tt, "go")
	envClick(t, tt, i18n.TextIn(i18n.English, "environmentSwitch"))
	envClick(t, tt, "Ubuntu")
	pairWaitFor(t, tt, "rust")
	settle(tt)
	return fd, root, tt
}

// loseUbuntu has the computer list its distribution no longer, and the phone look
// again, until it shows the computer.
func loseUbuntu(t *testing.T, fd *pairDesktop, root *Root, tt *ui.Tester) {
	t.Helper()
	fd.mu.Lock()
	fd.environments = []remote.Environment{{ID: remote.LocalEnvironment, Kind: remote.EnvironmentLocal, Running: true}}
	fd.mu.Unlock()
	root.Service().Refresh()
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneEnvGone"))
	settle(tt)
}

// pressDialog presses every button named name that a dialog still offers, as a person
// who can, and reports whether there was one.
func pressDialog(t testing.TB, root *Root, tt *ui.Tester, name string) bool {
	t.Helper()
	found := false
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleButton && n.Name == name && n.Modal && n.Enabled && n.Visible() {
			found = true
			clickNode(t, tt, n)
			settle(tt)
			break
		}
	}
	return found
}

// waitAMoment gives a request that should not be made the time to arrive.
func waitAMoment(tt *ui.Tester) {
	for range 40 {
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
}

// A confirmation that was opened for an environment that the computer lists no
// longer closes, as what was over the pages does, and does not act on the computer.
func TestAnUninstallAskedOfAGoneEnvironmentNeverReachesTheComputer(t *testing.T) {
	fd, root, tt := inUbuntu(t)
	root.App().SelectTab(app.TabToolchain)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "rust"})
	settle(tt)
	root.sdkConfirmUninstall("rust", "1.0.0")
	settle(tt)
	if !root.env.HasDialog() {
		t.Fatalf("no dialog asks to uninstall; the frame shows %q", tt.Texts())
	}
	loseUbuntu(t, fd, root, tt)
	if root.env.HasDialog() {
		t.Errorf("the dialog of the environment that is gone stays: %q", tt.Texts())
	}
	if pressDialog(t, root, tt, i18n.TextIn(i18n.English, "versionUninstall")) {
		t.Errorf("the dialog still offers to uninstall: %q", tt.Texts())
		waitAMoment(tt)
	}
	if started := fd.tasksStarted(); len(started) != 0 {
		t.Errorf("tasks reached the computer: %+v", started)
	}
}

// Every dialog about vfox, and about the computer from the settings, closes with the
// environment that it was opened for; the one that chooses the environment stays.
func TestEveryDialogClosesWithItsEnvironment(t *testing.T) {
	variable := remote.Variable{
		Key: "RUST_MIRROR", Label: remote.Text{EN: "Mirror"}, Kind: remote.VariableText,
		Presets: []remote.Preset{{Value: "x", Name: remote.Text{EN: "X"}}}, Unvetted: []string{"x"},
	}
	pick := systemPick{plugin: "rust", added: true, install: remote.OutsideInstall{Version: "1.80.0", Name: "1.80.0", Path: "/usr/local/rust"}}
	openers := map[string]func(r *Root){
		"uninstall":       func(r *Root) { r.sdkConfirmUninstall("rust", "1.0.0") },
		"remove plugin":   func(r *Root) { r.sdkConfirmRemove("rust") },
		"alias":           func(r *Root) { r.sdkOpenAlias("rust", "1.0.0") },
		"variable":        func(r *Root) { r.sdkOpenVariable("rust", variable) },
		"confirmed value": func(r *Root) { r.sdkChangeVariable(r.env, "rust", variable, "x") },
		"install by name": func(r *Root) { r.availOpenInstallName(r.env, "rust", nil, "") },
		"link":            func(r *Root) { r.availOpenLink(r.env, "rust") },
		"search choice": func(r *Root) {
			r.availOpenChooser(r.env, "rust", remote.ProfileSearch{Choices: []remote.Choice{{Value: "a"}}}, "")
		},
		"plugin source": func(r *Root) { r.pluginsOpenAdd(r.env) },
		"add project":   func(r *Root) { r.openAddProject() },
		"remove project": func(r *Root) {
			r.confirmRemoveProject("/work/app")
		},
		"add tool": func(r *Root) { r.openAddTool("/work/app") },
		"link selected": func(r *Root) {
			r.confirmLinkSelected(r.env, []systemPick{pick}, func() {})
		},
		"link all": func(r *Root) {
			r.confirmLinkAll(r.env, []remote.TaskRequest{{Operation: remote.RequestLink, Sdk: "rust", Version: "1.80.0", Path: "/usr/local/rust"}})
		},
		"finding": func(r *Root) { r.showFinding(r.env, remote.DoctorFinding{ID: "sdk.drift", Sdk: "rust"}) },
		"vfox config": func(r *Root) {
			r.settingsEditConfig(kit.Ctx{Env: r.env}, "proxy.enable", "false")
		},
		"install vfox": func(r *Root) { r.openInstallVfox(envUbuntu, false) },
		"quit": func(r *Root) {
			r.settingsConfirm(kit.Ctx{Env: r.env}, "set-quit", "quit", msg("webQuitConfirmTitle"), msg("phoneWebQuitBody"), msg("webQuitAction"), true, r.settingsQuit)
		},
		"disconnect": func(r *Root) { r.phoneDisconnectDialog() },
	}
	for _, name := range slices.Sorted(maps.Keys(openers)) {
		t.Run(name, func(t *testing.T) {
			fd, root, tt := inUbuntu(t)
			openers[name](root)
			settle(tt)
			if !root.env.HasDialog() {
				t.Fatalf("no dialog opened; the frame shows %q", tt.Texts())
			}
			loseUbuntu(t, fd, root, tt)
			if root.env.HasDialog() {
				t.Errorf("the dialog stays: %q", tt.Texts())
			}
			if started := fd.tasksStarted(); len(started) != 0 {
				t.Errorf("tasks reached the computer: %+v", started)
			}
		})
	}
	t.Run("environments", func(t *testing.T) {
		fd, root, tt := inUbuntu(t)
		root.openEnvironments()
		settle(tt)
		loseUbuntu(t, fd, root, tt)
		if !root.env.HasDialog() || !hasText(tt, i18n.TextIn(i18n.English, "environmentLocal")) {
			t.Errorf("the choice of the environment closes: %q", tt.Texts())
		}
	})
}

// A new pairing made while a dialog is open closes it: it was about the computer of
// before.
func TestADialogOfTheComputerPairedBeforeClosesAtANewPairing(t *testing.T) {
	before := newPairDesktop(t)
	after := newPairDesktop(t)
	root := pairSavedRoot(t, before.server.URL, before.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitFor(t, tt, "go")
	root.sdkConfirmUninstall("go", "1.22.0")
	root.OpenURL(after.deepLink())
	pairWaitFor(t, tt, "Trust and pair")
	press(t, root, tt, "", "Trust and pair")
	pairWaitUntil(t, tt, "the pairing with the new computer", func() bool {
		return root.Service().Status().Server.Base == after.server.URL
	})
	settle(tt)
	if root.env.HasDialog() {
		t.Errorf("a dialog stays after the pairing: %q", tt.Texts())
	}
	if pressDialog(t, root, tt, i18n.TextIn(i18n.English, "versionUninstall")) {
		t.Errorf("the dialog of the computer before still offers to uninstall")
		waitAMoment(tt)
	}
	if started := append(before.tasksStarted(), after.tasksStarted()...); len(started) != 0 {
		t.Errorf("tasks reached a computer: %+v", started)
	}
}

// A computer that no longer accepts the phone closes what was open about it.
func TestADialogClosesWithTheSession(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitFor(t, tt, "go")
	root.sdkConfirmRemove("go")
	settle(tt)
	fd.mu.Lock()
	fd.inventoryStatus = http.StatusUnauthorized
	fd.mu.Unlock()
	root.Service().Refresh()
	pairWaitUntil(t, tt, "the end of the session", func() bool { return root.Service().Status().Session == app.NeedsPairing })
	settle(tt)
	if root.env.HasDialog() {
		t.Errorf("the dialog stays over the pairing: %q", tt.Texts())
	}
}

// A link that the computer refused before the phone showed another environment or
// computer is only said: the dialog that links by hand would link in the one shown.
func TestARefusalOfAnotherPlaceIsOnlySaid(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitFor(t, tt, "go")
	place := root.Service().Place()
	place.Computer--
	root.refuse(linkRefusal{
		place: place, reason: "go already has a version 1.22.0 installed",
		pick: systemPick{plugin: "go", added: true, install: remote.OutsideInstall{Name: "1.22.0", Path: "/usr/local/go"}},
	})
	pairWaitFor(t, tt, "go already has a version 1.22.0 installed")
	if root.env.HasDialog() {
		t.Errorf("a dialog offers to link in another place: %q", tt.Texts())
	}
}
